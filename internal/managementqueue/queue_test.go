package managementqueue
import("context";"database/sql";"database/sql/driver";"encoding/json";"fmt";"io";"strings";"testing";"time")
func dev(i int)string{return fmt.Sprintf("00000000-0000-0000-0000-%012x",i)}
func TestPageBounds(t *testing.T){
 rows:=[]Row{};for i:=1;i<=25;i++{for _,s:=range []string{"native","synthetic"}{rows=append(rows,Row{Cursor:Cursor{dev(i),s},Generation:1,State:"evaluation_pending"})}}
 p,e:=makePage("reliability",nil,rows);if e!=nil||p.Next==nil||*p.Next!=rows[49].Cursor||len(p.Rows)!=50{t.Fatal(p,e)}
 empty,e:=makePage("security",p.Next,nil);if e!=nil||empty.Next!=nil||empty.Rows==nil{t.Fatal(empty,e)}
 for _,bad:=range [][]Row{append(append([]Row(nil),rows...),rows[49]),{rows[0],rows[0]},{rows[1],rows[0]},{{Cursor:Cursor{dev(1),"mixed"},Generation:1,State:"evaluation_pending"}},{{Cursor:Cursor{dev(1),"native"},Generation:1,State:"evaluated_recently"}},{{Cursor:Cursor{dev(1),"native"},Generation:1,State:"healthy"}}}{if _,e=makePage("reliability",nil,bad);e==nil{t.Fatal("invalid page accepted",bad)}}
 if _,e=makePage("reliability",&rows[0].Cursor,rows[:1]);e==nil{t.Fatal("cursor repeated")};if _,e=makePage("security",&Cursor{dev(1),"bad"},nil);e==nil{t.Fatal("invalid cursor")};if _,e=makePage("other",nil,nil);e==nil{t.Fatal("invalid kind")}
}
type fixture struct{allowed bool;queries int;committed,rolledback bool;args []driver.NamedValue;kind string}
type connector struct{f *fixture}
func(c connector)Connect(context.Context)(driver.Conn,error){return c,nil}
func(c connector)Driver()driver.Driver{return stubDriver{}}
type stubDriver struct{}
func(stubDriver)Open(string)(driver.Conn,error){return nil,fmt.Errorf("unused")}
func(c connector)Prepare(string)(driver.Stmt,error){return nil,fmt.Errorf("unexpected prepare")}
func(c connector)Close()error{return nil}
func(c connector)Begin()(driver.Tx,error){return nil,fmt.Errorf("unexpected begin")}
func(c connector)BeginTx(_ context.Context,o driver.TxOptions)(driver.Tx,error){if !o.ReadOnly||o.Isolation!=driver.IsolationLevel(sql.LevelRepeatableRead){return nil,fmt.Errorf("unsafe transaction")};return c,nil}
func(c connector)Commit()error{c.f.committed=true;return nil}
func(c connector)Rollback()error{c.f.rolledback=true;return nil}
func(c connector)QueryContext(_ context.Context,q string,a []driver.NamedValue)(driver.Rows,error){c.f.queries++;if c.f.queries==1&&q==authorizationSQL{return &stubRows{cols:[]string{"allowed"},values:[][]driver.Value{{c.f.allowed}}},nil};if c.f.queries!=2||q!=queueSQL(c.f.kind){return nil,fmt.Errorf("unexpected query")};c.f.args=a;return &stubRows{cols:[]string{"device","source","generation","at","state"},values:[][]driver.Value{{dev(2),"native",int64(2),time.Date(2026,12,6,1,0,0,0,time.UTC),"evaluated_recently"}}},nil}
type stubRows struct{cols []string;values [][]driver.Value}
func(r *stubRows)Columns()[]string{return r.cols}
func(r *stubRows)Close()error{return nil}
func(r *stubRows)Next(dest []driver.Value)error{if len(r.values)==0{return io.EOF};copy(dest,r.values[0]);r.values=r.values[1:];return nil}
func TestReadContract(t *testing.T){
 for _,kind:=range []string{"reliability","security"}{f:=&fixture{allowed:true,kind:kind};db:=sql.OpenDB(connector{f});p,e:=Read(context.Background(),db,kind,&Cursor{dev(1),"synthetic"});db.Close();if e!=nil||!f.committed||f.rolledback||f.queries!=2||len(p.Rows)!=1||p.Next!=nil||len(f.args)!=2||f.args[0].Value!=dev(1)||f.args[1].Value!="synthetic"{t.Fatal(p,e,f)};b,e:=json.Marshal(p);if e!=nil{t.Fatal(e)};for _,s:=range []string{"tenant_id","lease_token","report_json","receipt_id","assignee"}{if strings.Contains(string(b),s){t.Fatal("unexpected field",s)}}}
 f:=&fixture{allowed:false};db:=sql.OpenDB(connector{f});defer db.Close();if _,e:=Read(context.Background(),db,"reliability",nil);e==nil||f.queries!=1||f.committed||!f.rolledback{t.Fatal("unauthorized query",e,f)};if _,e:=Read(context.Background(),db,"reliability",&Cursor{"invalid","native"});e==nil||f.queries!=1{t.Fatal("invalid cursor queried database")}
}
