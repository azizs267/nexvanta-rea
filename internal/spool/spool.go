// Package spool provides a bounded, explicit lab replay queue.
// It assumes a private operator-controlled directory and an exclusive writer.
package spool

import (
	"bytes"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"time"
	"unicode/utf8"

	"eop.local/s1lab/internal/ingestion"
	"eop.local/s1lab/internal/storage"
	"eop.local/s1lab/internal/telemetry"
)

const MaxItems=256
const maxRecord=65536
const target="https://127.0.0.1:8444/lab/v2/telemetry"
var idRE=regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)

type Record struct {
	ID string `json:"id"`
	Stream string `json:"stream"`
	Collected time.Time `json:"collected_at"`
	Binding string `json:"certificate_sha256"`
	Payload []byte `json:"payload"`
}
type Queue struct {dir,binding string;closed bool}

func Open(dir string,certDER []byte)(*Queue,error){
	if len(certDER)==0{return nil,errors.New("missing certificate")}
	if e:=os.Mkdir(dir,0700);e!=nil && !os.IsExist(e){return nil,e}
	st,e:=os.Lstat(dir);if e!=nil || !st.IsDir() || st.Mode()&os.ModeSymlink!=0{return nil,errors.New("invalid spool directory")}
	f,e:=os.OpenFile(filepath.Join(dir,"writer.lock"),os.O_CREATE|os.O_EXCL|os.O_WRONLY,0600)
	if e!=nil{return nil,errors.New("spool writer locked")}
	if e=f.Close();e!=nil{_ = os.Remove(filepath.Join(dir,"writer.lock"));return nil,e}
	h:=sha256.Sum256(certDER)
	return &Queue{dir:dir,binding:hex.EncodeToString(h[:])},nil
}
func(q *Queue) Close()error{
	if q.closed{return nil};q.closed=true
	return os.Remove(filepath.Join(q.dir,"writer.lock"))
}
func(q *Queue) names()([]string,error){
	if q.closed{return nil,errors.New("spool closed")}
	items,e:=os.ReadDir(q.dir);if e!=nil{return nil,e}
	out:=[]string{}
	for _,v:=range items{
		if v.Name()=="writer.lock"{continue}
		n:=v.Name()
		if len(n)!=41 || n[36:]!=".json" || !idRE.MatchString(n[:36]) || !v.Type().IsRegular(){return nil,errors.New("unexpected spool entry; operator review required")}
		out=append(out,n)
	}
	if len(out)>MaxItems{return nil,errors.New("spool limit exceeded")}
	sort.Strings(out);return out,nil
}
func(q *Queue) valid(r Record)bool{
	return idRE.MatchString(r.ID) && telemetry.SupportedStream(r.Stream) &&
		!r.Collected.IsZero() && r.Collected.Year()>=1 && r.Collected.Year()<=9999 && r.Collected.Nanosecond()%1000==0 &&
		r.Binding==q.binding && len(r.Payload)>0 && len(r.Payload)<=storage.MaxPayload &&
		utf8.Valid(r.Payload) && ingestion.ValidPayloadObject(r.Payload)
}
func(q *Queue) read(name string)(Record,error){
	var r Record
	f,e:=os.Open(filepath.Join(q.dir,name));if e!=nil{return r,e}
	defer f.Close()
	b,e:=io.ReadAll(io.LimitReader(f,maxRecord+1));if e!=nil || len(b)>maxRecord || json.Unmarshal(b,&r)!=nil{return r,errors.New("invalid spool record")}
	canonical,e:=json.Marshal(r)
	if e!=nil || !bytes.Equal(b,canonical) || !q.valid(r) || name!=r.ID+".json"{return Record{},errors.New("spool record or certificate binding mismatch")}
	return r,nil
}

// Publish a synced new record without replacing any prior record. A crash
// leaving a temporary file fails closed until operator review. Directory
// metadata durability is filesystem-dependent; no power-loss guarantee.
func(q *Queue) Enqueue(id,stream string,at time.Time,payload []byte)error{
	r:=Record{id,stream,at.UTC(),q.binding,payload}
	if !q.valid(r){return errors.New("invalid spool submission")}
	names,e:=q.names();if e!=nil{return e}
	name:=id+".json"
	for _,n:=range names{
		if n==name{
			old,e:=q.read(n);if e!=nil{return e}
			if old.Stream==r.Stream && old.Collected.Equal(r.Collected) && bytes.Equal(old.Payload,r.Payload){return nil}
			return errors.New("submission conflict")
		}
	}
	if len(names)>=MaxItems{return errors.New("spool full; no records discarded")}
	b,e:=json.Marshal(r);if e!=nil{return e}
	f,e:=os.CreateTemp(q.dir,"pending-");if e!=nil{return e}
	defer os.Remove(f.Name())
	if _,e=f.Write(b);e==nil{e=f.Sync()}
	ce:=f.Close();if e==nil{e=ce};if e!=nil{return e}
	return os.Link(f.Name(),filepath.Join(q.dir,name))
}

type receipt struct{
	ID string `json:"receipt_id"`
	Accepted time.Time `json:"accepted_at"`
	Duplicate bool `json:"duplicate"`
	Status string `json:"status"`
}
func validReceipt(b []byte,code int)bool{
	if !utf8.Valid(b) || !ingestion.ValidPayloadObject(b){return false}
	var fields map[string]json.RawMessage
	if json.Unmarshal(b,&fields)!=nil || len(fields)!=4{return false}
	for _,k:=range []string{"receipt_id","accepted_at","duplicate","status"}{v,ok:=fields[k];if !ok || bytes.Equal(bytes.TrimSpace(v),[]byte("null")){return false}}
	var r receipt
	return json.Unmarshal(b,&r)==nil && idRE.MatchString(r.ID) && !r.Accepted.IsZero() && r.Status=="accepted_not_processed" &&
		((code==201 && !r.Duplicate)||(code==200 && r.Duplicate))
}

// Replay at most one entry. No automatic discard or ID regeneration on failure.
func(q *Queue) ReplayOne(ctx context.Context,c *http.Client)(bool,error){
	names,e:=q.names();if e!=nil{return false,e}
	if len(names)==0{return false,nil}
	r,e:=q.read(names[0]);if e!=nil{return false,e}
	if c==nil{return false,errors.New("client unavailable")}
	req,e:=http.NewRequestWithContext(ctx,http.MethodPost,target,bytes.NewReader(r.Payload));if e!=nil{return false,e}
	req.Header.Set("Content-Type","application/json")
	req.Header.Set("X-Submission-ID",r.ID)
	req.Header.Set("X-Telemetry-Stream",r.Stream)
	req.Header.Set("X-Collected-At",r.Collected.Format(time.RFC3339Nano))
	resp,e:=c.Do(req);if e!=nil{return false,errors.New("submission uncertain; retain original")}
	defer resp.Body.Close()
	if resp.StatusCode!=200 && resp.StatusCode!=201{return false,fmt.Errorf("HTTP %d; submission retained",resp.StatusCode)}
	b,e:=io.ReadAll(io.LimitReader(resp.Body,4097))
	if e!=nil || len(b)>4096 || !validReceipt(b,resp.StatusCode){return false,errors.New("invalid receipt; submission retained")}
	if e=os.Remove(filepath.Join(q.dir,names[0]));e!=nil{return false,e}
	return true,nil
}
