// Package managementqueue is a read-only management adapter, not an HTTP server.
// The caller must establish an authenticated tenant-bound database login.
package managementqueue
import("context";"database/sql";"errors";"regexp";"time")
const PageLimit=50
var devicePattern=regexp.MustCompile(`^[0-9a-f]{8}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{4}-[0-9a-f]{12}$`)
type Cursor struct{Device string `json:"device_id"`;Source string `json:"source_class"`}
type Row struct{Cursor;Generation int64 `json:"generation"`;EvaluatedAt *time.Time `json:"evaluated_at,omitempty"`;State string `json:"review_state"`}
type Page struct{Kind string `json:"kind"`;Rows []Row `json:"rows"`;Next *Cursor `json:"next_cursor,omitempty"`;Limitation string `json:"limitation"`}
func validCursor(c Cursor)bool{return devicePattern.MatchString(c.Device)&&(c.Source=="native"||c.Source=="synthetic")}
func after(a,b Cursor)bool{return a.Device>b.Device||(a.Device==b.Device&&a.Source>b.Source)}
func queueSQL(kind string)string{switch kind{case "reliability":return `SELECT q.device_id::text,q.source_class,q.generation,q.evaluated_at,q.review_state FROM nexvanta.review_diagnostic_queue($1::uuid,$2::text) q ORDER BY q.device_id,q.source_class`;case "security":return `SELECT q.device_id::text,q.source_class,q.generation,q.evaluated_at,q.review_state FROM nexvanta.review_security_queue($1::uuid,$2::text) q ORDER BY q.device_id,q.source_class`};return ""}
func validState(kind,state string)bool{switch state{case "device_disabled","evaluating","evaluation_exhausted","evaluation_pending","report_unavailable","report_stale","evaluated_recently":return true;case "catalog_unavailable":return kind=="security"};return false}
func makePage(kind string,cursor *Cursor,rows []Row)(Page,error){
 if queueSQL(kind)==""||(cursor!=nil&&!validCursor(*cursor))||len(rows)>PageLimit{return Page{},errors.New("invalid queue page")}
 p:=Page{Kind:kind,Rows:make([]Row,0,len(rows)),Limitation:"Source-specific review scopes, not distinct endpoint counts or confirmed health. Pages are independent snapshots; a continuation cursor does not guarantee additional rows."}
 prior:=cursor
 for _,r:=range rows{if !validCursor(r.Cursor)||(prior!=nil&&!after(r.Cursor,*prior))||r.Generation<=0||!validState(kind,r.State)||(r.State=="evaluated_recently"&&(r.EvaluatedAt==nil||r.EvaluatedAt.IsZero())){return Page{},errors.New("invalid queue row")};if r.EvaluatedAt!=nil{stamp:=r.EvaluatedAt.UTC();r.EvaluatedAt=&stamp};p.Rows=append(p.Rows,r);c:=r.Cursor;prior=&c}
 if len(p.Rows)==PageLimit{c:=p.Rows[len(p.Rows)-1].Cursor;p.Next=&c};return p,nil
}
const authorizationSQL=`SELECT current_user=session_user AND NOT(r.rolsuper OR r.rolcreaterole OR r.rolcreatedb OR r.rolreplication OR r.rolbypassrls)
 AND coalesce(nexvanta.session_access() IN ('manager','technician'),false) AND nexvanta.session_tenant() IS NOT NULL
 AND NOT EXISTS(SELECT 1 FROM pg_catalog.pg_roles g WHERE g.rolname IN ('nexvanta_executor','nexvanta_ingest','nexvanta_worker','nexvanta_diagnostics','nexvanta_evaluator','nexvanta_notifier','nexvanta_advisory_publisher','nexvanta_viewer') AND pg_has_role(session_user,g.oid,'MEMBER'))
 FROM pg_catalog.pg_roles r WHERE r.rolname=session_user`
// Read uses fixed review functions available in schema 18. No tenant argument,
// raw report JSON, mutation, or shared owner connection is supported.
func Read(ctx context.Context,db *sql.DB,kind string,cursor *Cursor)(Page,error){
 query:=queueSQL(kind);if query==""||(cursor!=nil&&!validCursor(*cursor))||db==nil{return Page{},errors.New("invalid queue scope")}
 ctx,cancel:=context.WithTimeout(ctx,5*time.Second);defer cancel()
 tx,err:=db.BeginTx(ctx,&sql.TxOptions{Isolation:sql.LevelRepeatableRead,ReadOnly:true});if err!=nil{return Page{},errors.New("queue unavailable")};defer tx.Rollback()
 var allowed bool;if err=tx.QueryRowContext(ctx,authorizationSQL).Scan(&allowed);err!=nil||!allowed{return Page{},errors.New("bound manager or technician login required")}
 var device,source any;if cursor!=nil{device,source=cursor.Device,cursor.Source}
 result,err:=tx.QueryContext(ctx,query,device,source);if err!=nil{return Page{},errors.New("queue unavailable")};defer result.Close()
 rows:=make([]Row,0,PageLimit);for result.Next(){if len(rows)>=PageLimit{return Page{},errors.New("queue limit exceeded")};var r Row;var at sql.NullTime;if err=result.Scan(&r.Device,&r.Source,&r.Generation,&at,&r.State);err!=nil{return Page{},errors.New("invalid queue row")};if at.Valid{r.EvaluatedAt=&at.Time};rows=append(rows,r)}
 if result.Err()!=nil||result.Close()!=nil{return Page{},errors.New("queue read failed")};page,err:=makePage(kind,cursor,rows);if err!=nil{return Page{},err};if tx.Commit()!=nil{return Page{},errors.New("queue snapshot unavailable")};return page,nil
}
