package main

import (
	"context"
	"crypto/tls"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"time"

	"eop.local/s1lab/internal/spool"
	"eop.local/s1lab/internal/storage"
)

// Explicit disposable lab commands. No change to native monitor scheduling.
func spoolLab(args []string) error {
	if len(args)<2{return errors.New("spool-enqueue AGENT STREAM ID COLLECTED_AT JSON_FILE | spool-replay AGENT")}
	dir:=args[1]
	return withCollectionLock(dir,func()error{
		cert,e:=tls.LoadX509KeyPair(filepath.Join(dir,"agent.pem"),filepath.Join(dir,"agent.key"))
		if e!=nil || len(cert.Certificate)==0{return errors.New("lab credential unavailable")}
		q,e:=spool.Open(filepath.Join(dir,"v2-spool"),cert.Certificate[0]);if e!=nil{return e}
		defer q.Close()
		switch args[0]{
		case "spool-enqueue":
			if len(args)!=6{return errors.New("spool-enqueue AGENT STREAM ID COLLECTED_AT JSON_FILE")}
			at,e:=time.Parse(time.RFC3339Nano,args[4]);if e!=nil{return errors.New("invalid collection time")}
			f,e:=os.Open(args[5]);if e!=nil{return errors.New("fixture unavailable")};defer f.Close()
			b,e:=io.ReadAll(io.LimitReader(f,storage.MaxPayload+1));if e!=nil || len(b)>storage.MaxPayload{return errors.New("invalid fixture size")}
			if e=q.Enqueue(args[3],args[2],at,b);e!=nil{return e}
			fmt.Println("Lab submission retained");return nil
		case "spool-replay":
			if len(args)!=2{return errors.New("spool-replay AGENT")}
			c,e:=client(dir,&cert);if e!=nil{return errors.New("lab client unavailable")}
			defer c.CloseIdleConnections()
			ctx,cancel:=context.WithTimeout(context.Background(),10*time.Second);defer cancel()
			ok,e:=q.ReplayOne(ctx,c);if e!=nil{return e}
			if ok{fmt.Println("Durable acceptance acknowledged; one entry removed")}else{fmt.Println("Spool empty")}
			return nil
		default:return errors.New("unknown spool command")
		}
	})
}
