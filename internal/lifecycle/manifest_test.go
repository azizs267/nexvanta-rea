package lifecycle

import (
	"bytes"
	"crypto/ed25519"
	"crypto/rand"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"testing"
	"time"
)
const tenant="00000000-0000-0000-0000-000000000001"
const device="00000000-0000-0000-0000-000000000002"

func TestSignedOfferAndArtifact(t *testing.T){
	pub,priv,e:=ed25519.GenerateKey(rand.Reader);if e!=nil{t.Fatal(e)}
	now:=time.Now().UTC()
	data:=[]byte("inert fixture, not executable")
	h:=sha256.Sum256(data)
	m:=Manifest{Revision:2,ReleaseID:device,Version:"2.1.0",Platform:"windows",Architecture:"amd64",Channel:"pilot",SHA256:hex.EncodeToString(h[:]),Size:int64(len(data)),NotBefore:now.Add(-time.Hour),Expires:now.Add(time.Hour),RolloutBP:10000,KeyID:"test"}
	keys:=map[string]ed25519.PublicKey{"test":pub}
	st:=State{HighestRevision:1,InstalledVersion:"2.0.0"}
	sign:=func(m Manifest)([]byte,[]byte){b,e:=json.Marshal(m);if e!=nil{t.Fatal(e)};return b,ed25519.Sign(priv,append([]byte(domain),b...))}
	b,s:=sign(m)
	got,d,e:=Verify(b,s,keys,now,st,tenant,device,"pilot")
	if e!=nil || d!=Eligible || got.Revision!=2{t.Fatal(got,d,e)}
	if VerifyArtifact(bytes.NewReader(data),got)!=nil || VerifyArtifact(bytes.NewReader(append(append([]byte{},data...),1)),got)==nil || VerifyArtifact(bytes.NewReader(bytes.Repeat([]byte("x"),len(data))),got)==nil{t.Fatal("artifact checks")}
	if _,_,e=Verify(append(append([]byte{},b...), ' '),s,keys,now,st,tenant,device,"pilot");e==nil{t.Fatal("tampered offer")}
	if _,_,e=Verify(b,s,keys,now,State{2,"2.0.0"},tenant,device,"pilot");e==nil{t.Fatal("revision replay")}
	if _,_,e=Verify(b,s,keys,now.Add(2*time.Hour),st,tenant,device,"pilot");e==nil{t.Fatal("expired")}
	if _,_,e=Verify(b,s,keys,now,st,tenant,device,"stable");e==nil{t.Fatal("wrong channel")}
	for _,tc:=range []struct{version string;paused bool;bp int;want Decision}{{"2.1.0",true,10000,Paused},{"2.1.0",false,0,OutsideCohort},{"1.9.0",false,10000,NotNewer}}{
		v:=m;v.Version=tc.version;v.Paused=tc.paused;v.RolloutBP=tc.bp
		b,s:=sign(v);_,d,e:=Verify(b,s,keys,now,st,tenant,device,"pilot");if e!=nil || d!=tc.want{t.Fatal(tc,d,e)}
	}
	b,s=sign(m);b=append([]byte("{\"revision\":2,"),b[1:]...);s=ed25519.Sign(priv,append([]byte(domain),b...))
	if _,_,e=Verify(b,s,keys,now,st,tenant,device,"pilot");e==nil{t.Fatal("duplicate field")}
}
