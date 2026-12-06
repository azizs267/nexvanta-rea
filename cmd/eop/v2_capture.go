package main

import (
	"crypto/tls"
	"crypto/x509"
	"encoding/json"
	"errors"
	"fmt"
	"path/filepath"
	"time"

	"eop.local/s1lab/internal/spool"
	"eop.local/s1lab/internal/telemetry"
)

// Explicit v2 capture: no automatic scheduling, no v1 submission or dual write.
// For performance, reuse the actual native collector, one observation per receipt.
func captureV2(dir,stream string,collect func()(PerformanceSample,error))error{
	return captureV2WithSource(dir,stream,performanceWindows,collect)
}

func captureV2WithSource(dir,stream,source string,collect func()(PerformanceSample,error))error{
	if stream!="heartbeat" && stream!="performance"{return errors.New("unsupported v2 capture stream")}
	return withCollectionLock(dir,func()error{
		cert,e:=tls.LoadX509KeyPair(filepath.Join(dir,"agent.pem"),filepath.Join(dir,"agent.key"))
		if e!=nil || len(cert.Certificate)==0{return errors.New("lab credential unavailable")}
		id,e:=read(dir,"device-id");if e!=nil{return errors.New("lab device identity unavailable")}
		leaf,e:=x509.ParseCertificate(cert.Certificate[0])
		now:=time.Now().UTC()
		if e!=nil || !uuidRE.MatchString(string(id)) || leaf.Subject.CommonName!=string(id) || now.Before(leaf.NotBefore) || !now.Before(leaf.NotAfter){return errors.New("invalid lab device credential")}
		q,e:=spool.Open(filepath.Join(dir,"v2-spool"),cert.Certificate[0]);if e!=nil{return e}
		defer q.Close()
		at:=now.Truncate(time.Microsecond)
		var payload []byte
		switch stream{
		case "heartbeat":
			// Invocation ID, not authoritative OS boot identity. Reserved fields
			// remain zero in this candidate contract, not live queue depth.
			h:=telemetry.Heartbeat{BootID:uuid(),Version:version,Capabilities:[]string{"heartbeat"},PolicyRevision:0,SpoolDepth:0}
			if e=telemetry.ValidateHeartbeat(h);e!=nil{return e}
			payload,e=json.Marshal(h)
		case "performance":
			if collect==nil{return errors.New("collector unavailable")}
			p,err:=collect();if err!=nil{return err}
			p.At=p.At.UTC().Truncate(time.Microsecond)
			at=p.At
			if at.IsZero() || at.After(time.Now().UTC().Add(2*time.Minute)){return errors.New("invalid collection time")}
			v:=sharedPerformance(source,[]PerformanceSample{p})
			if e=telemetry.ValidatePerformance(v,at);e!=nil{return e}
			payload,e=json.Marshal(v)
		}
		if e!=nil{return e}
		if e=q.Enqueue(uuid(),stream,at,payload);e!=nil{return e}
		fmt.Println("V2 lab observation retained; replay required")
		return nil
	})
}
