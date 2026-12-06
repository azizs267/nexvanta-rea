package storage

import (
	"context"
	"database/sql"
	"net/url"
	"os"
	"testing"
	"time"

	_ "github.com/lib/pq"
)

func TestRequireServiceRole(t *testing.T) {
	if RequireServiceRole(context.Background(),nil,"nexvanta_ingest")==nil {t.Fatal("nil database allowed")}
}
func TestPostgresRestrictedServiceLogins(t *testing.T) {
	raw:=os.Getenv("NEXVANTA_TEST_PG_DSN")
	if raw==""{t.Skip("disposable PostgreSQL not configured")}
	ctx,cancel:=context.WithTimeout(context.Background(),15*time.Second);defer cancel()
	for _,v:=range []struct{name,password,role,other string}{
		{"nx_test_ingest","disposable-ingest-only","nexvanta_ingest","nexvanta_worker"},
		{"nx_test_worker","disposable-worker-only","nexvanta_worker","nexvanta_ingest"},
	}{
		u,e:=url.Parse(raw);if e!=nil {t.Fatal("invalid disposable DSN")}
		u.User=url.UserPassword(v.name,v.password)
		db,e:=sql.Open("postgres",u.String());if e!=nil {t.Fatal("database open failed")}
		if e=RequireServiceRole(ctx,db,v.role);e!=nil{db.Close();t.Fatal(v.name,e)}
		if RequireServiceRole(ctx,db,v.other)==nil{db.Close();t.Fatal("wrong service login allowed")}
		db.Close()
	}
	db,e:=sql.Open("postgres",raw);if e!=nil{t.Fatal("database open failed")}
	defer db.Close()
	if RequireServiceRole(ctx,db,"nexvanta_ingest")==nil || RequireServiceRole(ctx,db,"nexvanta_worker")==nil {t.Fatal("privileged owner login allowed")}
}
