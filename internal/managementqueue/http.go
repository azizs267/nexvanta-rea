package managementqueue

import (
 "context"
 "database/sql"
 "encoding/json"
 "errors"
 "net/http"
 "net/url"
)

const QueuePath = "/v2/management/review-queue"

// SessionResolver is an integration boundary, not an authentication system.
// A trusted caller must validate the request's session and return a pool
// exclusively bound to the corresponding principal. Never use request-supplied
// tenant/role/DSN values. Release must relinquish the acquired resource.
type SessionResolver func(context.Context,*http.Request)(*sql.DB,func(),error)

func NewQueueHandler(resolve SessionResolver)(http.Handler,error){
 if resolve==nil{return nil,errors.New("authenticated session resolver required")}
 return http.HandlerFunc(func(w http.ResponseWriter,r *http.Request){
  w.Header().Set("Cache-Control","no-store")
  w.Header().Set("X-Content-Type-Options","nosniff")
  w.Header().Set("Content-Type","application/json")
  fail:=func(status int,code string){w.WriteHeader(status);_ = json.NewEncoder(w).Encode(struct{Error string `json:"error"`}{code})}
  if r.URL.Path!=QueuePath||r.URL.RawPath!=""{fail(http.StatusNotFound,"not_found");return}
  if r.Method!=http.MethodGet{w.Header().Set("Allow","GET");fail(http.StatusMethodNotAllowed,"method_not_allowed");return}
  if r.ContentLength!=0||len(r.TransferEncoding)!=0||len(r.URL.RawQuery)>512{fail(http.StatusBadRequest,"invalid_request");return}
  q,e:=url.ParseQuery(r.URL.RawQuery);if e!=nil{fail(http.StatusBadRequest,"invalid_query");return}
  for k,v:=range q{if (k!="kind"&&k!="after_device"&&k!="after_source")||len(v)!=1||v[0]==""{fail(http.StatusBadRequest,"invalid_query");return}}
  kind:=q.Get("kind")
  if queueSQL(kind)==""{fail(http.StatusBadRequest,"invalid_kind");return}
  var cursor *Cursor
  if q.Has("after_device")||q.Has("after_source"){
   c:=Cursor{q.Get("after_device"),q.Get("after_source")}
   if !validCursor(c){fail(http.StatusBadRequest,"invalid_cursor");return}
   cursor=&c
  }
  db,release,e:=resolve(r.Context(),r)
  if release!=nil{defer release()}
  if e!=nil{fail(http.StatusUnauthorized,"session_required");return}
  if db==nil||release==nil{fail(http.StatusServiceUnavailable,"queue_unavailable");return}
  p,e:=Read(r.Context(),db,kind,cursor)
  if e!=nil{fail(http.StatusServiceUnavailable,"queue_unavailable");return}
  // Encode before committing status; never expose backend errors.
  b,e:=json.Marshal(p);if e!=nil{fail(http.StatusServiceUnavailable,"queue_unavailable");return}
  w.WriteHeader(http.StatusOK);_,_=w.Write(b)
 }),nil
}
