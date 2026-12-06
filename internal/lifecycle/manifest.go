// Package lifecycle validates signed release offers; it does not install or execute packages.
package lifecycle

import (
	"bytes"
	"crypto/ed25519"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io"
	"regexp"
	"time"
)

const MaxPackageBytes=64*1024*1024
const MaxManifestBytes=8192
const domain="NEXVANTA-RELEASE-V1\n"
var versionRE=regexp.MustCompile(`^[0-9]{1,8}\.[0-9]{1,8}\.[0-9]{1,8}$`)
var idRE=regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
var digestRE=regexp.MustCompile(`^[0-9a-f]{64}$`)
var keyRE=regexp.MustCompile(`^[a-zA-Z0-9_-]{1,64}$`)

type Manifest struct {
	Revision uint64 `json:"revision"`
	ReleaseID string `json:"release_id"`
	Version string `json:"version"`
	Platform string `json:"platform"`
	Architecture string `json:"architecture"`
	Channel string `json:"channel"`
	SHA256 string `json:"sha256"`
	Size int64 `json:"size"`
	NotBefore time.Time `json:"not_before"`
	Expires time.Time `json:"expires"`
	RolloutBP int `json:"rollout_bp"`
	Paused bool `json:"paused"`
	KeyID string `json:"key_id"`
}
type State struct {
	HighestRevision uint64
	InstalledVersion string
}
type Decision string
const (
	Eligible Decision="eligible_for_review"
	Paused Decision="rollout_paused"
	OutsideCohort Decision="outside_cohort"
	NotNewer Decision="not_newer"
)

func strictManifest(raw []byte)(Manifest,error){
	var m Manifest
	if len(raw)==0 || len(raw)>MaxManifestBytes{return m,errors.New("invalid manifest size")}
	d:=json.NewDecoder(bytes.NewReader(raw))
	start,e:=d.Token();if e!=nil || start!=json.Delim('{'){return m,errors.New("manifest object required")}
	seen:=map[string]bool{}
	for d.More(){
		k,e:=d.Token();name,ok:=k.(string)
		if e!=nil || !ok || seen[name]{return m,errors.New("duplicate or invalid field")}
		seen[name]=true
		var v json.RawMessage
		if d.Decode(&v)!=nil || bytes.Equal(bytes.TrimSpace(v),[]byte("null")){return m,errors.New("invalid field")}
		switch name{
		case "revision":e=json.Unmarshal(v,&m.Revision)
		case "release_id":e=json.Unmarshal(v,&m.ReleaseID)
		case "version":e=json.Unmarshal(v,&m.Version)
		case "platform":e=json.Unmarshal(v,&m.Platform)
		case "architecture":e=json.Unmarshal(v,&m.Architecture)
		case "channel":e=json.Unmarshal(v,&m.Channel)
		case "sha256":e=json.Unmarshal(v,&m.SHA256)
		case "size":e=json.Unmarshal(v,&m.Size)
		case "not_before":e=json.Unmarshal(v,&m.NotBefore)
		case "expires":e=json.Unmarshal(v,&m.Expires)
		case "rollout_bp":e=json.Unmarshal(v,&m.RolloutBP)
		case "paused":e=json.Unmarshal(v,&m.Paused)
		case "key_id":e=json.Unmarshal(v,&m.KeyID)
		default:return m,errors.New("unknown manifest field")
		}
		if e!=nil{return m,errors.New("invalid manifest field")}
	}
	end,e:=d.Token()
	if e!=nil || end!=json.Delim('}') || len(seen)!=13 || d.Decode(new(any))!=io.EOF{return m,errors.New("incomplete manifest")}
	return m,nil
}

// Verify exact signed bytes, using externally provisioned keys. Revision state
// must be persisted by caller before acting on a newer signed policy.
func Verify(raw,signature []byte,keys map[string]ed25519.PublicKey,now time.Time,st State,tenant,device,channel string)(Manifest,Decision,error){
	m,e:=strictManifest(raw);if e!=nil{return Manifest{},"",e}
	k:=keys[m.KeyID]
	if len(k)!=ed25519.PublicKeySize || len(signature)!=ed25519.SignatureSize || !ed25519.Verify(k,append([]byte(domain),raw...),signature){return Manifest{},"",errors.New("signature verification failed")}
	if m.Revision==0 || m.Revision<=st.HighestRevision || !idRE.MatchString(m.ReleaseID) || !versionRE.MatchString(m.Version) || !versionRE.MatchString(st.InstalledVersion) ||
		m.Platform!="windows" || m.Architecture!="amd64" || (channel!="stable" && channel!="pilot") || m.Channel!=channel || !digestRE.MatchString(m.SHA256) ||
		m.Size<1 || m.Size>MaxPackageBytes || !keyRE.MatchString(m.KeyID) || m.NotBefore.IsZero() || m.Expires.IsZero() || !m.Expires.After(m.NotBefore) || m.Expires.Sub(m.NotBefore)>7*24*time.Hour || now.Before(m.NotBefore) || !now.Before(m.Expires) ||
		m.RolloutBP<0 || m.RolloutBP>10000 || !idRE.MatchString(tenant) || !idRE.MatchString(device){return Manifest{},"",errors.New("release policy rejected")}
	if m.Paused{return m,Paused,nil}
	if !newer(m.Version,st.InstalledVersion){return m,NotNewer,nil}
	h:=sha256.Sum256([]byte("NEXVANTA-COHORT-V1\x00"+tenant+"\x00"+device+"\x00"+m.ReleaseID))
	if int(binary.BigEndian.Uint64(h[:8])%10000)>=m.RolloutBP{return m,OutsideCohort,nil}
	return m,Eligible,nil
}

func newer(a,b string)bool{
	var av,bv [3]uint64
	parse:=func(s string,out *[3]uint64){i:=0;for _,r:=range s{if r=='.'{i++;continue};out[i]=out[i]*10+uint64(r-'0')}}
	parse(a,&av);parse(b,&bv)
	for i:=0;i<3;i++{if av[i]!=bv[i]{return av[i]>bv[i]}}
	return false
}

// Read only a bounded artifact and compare exact size and signed digest.
// The returned result is not permission to execute or replace an executable.
func VerifyArtifact(r io.Reader,m Manifest)error{
	if r==nil || m.Size<1 || m.Size>MaxPackageBytes || !digestRE.MatchString(m.SHA256){return errors.New("invalid artifact metadata")}
	h:=sha256.New()
	n,e:=io.Copy(h,io.LimitReader(r,m.Size+1))
	if e!=nil || n!=m.Size || hex.EncodeToString(h.Sum(nil))!=m.SHA256{return errors.New("artifact mismatch")}
	return nil
}
