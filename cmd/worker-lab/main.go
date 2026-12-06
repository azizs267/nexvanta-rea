// Disposable loopback worker. No agent installation or external delivery.
package main

import (
	"context"
	"database/sql"
	"encoding/json"
	"errors"
	"flag"
	"log"
	"net/url"
	"os"
	"os/signal"
	"strconv"
	"sync"
	"time"

	"eop.local/s1lab/internal/worker"
	"eop.local/s1lab/internal/storage"
	_ "github.com/lib/pq"
)
func labDSN(raw string) bool {
	u,e:=url.Parse(raw)
	if e!=nil || u.Scheme!="postgres" || u.Hostname()!="127.0.0.1" || u.User==nil || u.Fragment!="" || u.Path!="/nexvanta_test"{return false}
	p,e:=strconv.Atoi(u.Port());if e!=nil || p<1024 || p>65535{return false}
	q,e:=url.ParseQuery(u.RawQuery)
	return e==nil && len(q)==2 && len(q["sslmode"])==1 && q.Get("sslmode")=="disable" && len(q["connect_timeout"])==1 && q.Get("connect_timeout")=="3"
}
func run()error{
	n:=flag.Int("workers",2,"lab concurrent workers (1–4)")
	stats:=flag.Bool("stats",false,"read aggregate queue counts and exit")
	flag.Parse()
	raw:=os.Getenv("NEXVANTA_LAB_DB_DSN")
	if !labDSN(raw) || *n<1 || *n>4 || flag.NArg()!=0{return errors.New("invalid lab configuration")}
	db,e:=sql.Open("postgres",raw);if e!=nil{return errors.New("database unavailable")}
	defer db.Close()
	db.SetMaxOpenConns(*n);db.SetMaxIdleConns(*n)
	ctx,cancel:=context.WithTimeout(context.Background(),3*time.Second)
	var version int
	e=db.QueryRowContext(ctx,"SELECT max(version) FROM nexvanta.schema_version").Scan(&version);cancel()
	if e!=nil || version!=4{return errors.New("expected schema version 4")}
	ctx,cancel=context.WithTimeout(context.Background(),3*time.Second)
	e=storage.RequireServiceRole(ctx,db,"nexvanta_worker");cancel()
	if e!=nil{return e}
	q:=worker.Queue{DB:db}
	if *stats {
		ctx,cancel:=context.WithTimeout(context.Background(),3*time.Second);defer cancel()
		s,e:=q.Stats(ctx);if e!=nil{return errors.New("queue stats unavailable")}
		return json.NewEncoder(os.Stdout).Encode(s)
	}
	ctx,stop:=signal.NotifyContext(context.Background(),os.Interrupt);defer stop()
	var wg sync.WaitGroup
	for i:=0;i<*n;i++ {
		wg.Add(1)
		go func(){defer wg.Done()
			for ctx.Err()==nil {
				c,cancel:=context.WithTimeout(ctx,5*time.Second)
				ok,e:=q.Step(c);cancel()
				if e!=nil {log.Print("worker step unavailable; lease recovery applies")}
				if ok && e==nil{continue}
				select {case <-ctx.Done():return;case <-time.After(time.Second):}
			}
		}()
	}
	wg.Wait()
	return nil
}
func main(){if e:=run();e!=nil{log.Fatal(e)}}
