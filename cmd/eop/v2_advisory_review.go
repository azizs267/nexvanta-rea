package main

import (
 "bytes"
 "context"
 "database/sql"
 "encoding/json"
 "errors"
 "io"
 "os"
 "time"
 "unicode/utf8"

 "eop.local/s1lab/internal/telemetry"
)

// Explicit operator-provided reviewed bundle. This is NOT an upstream feed,
// trusted signature, persistent catalog importer or automatic risk decision.
type V2AdvisoryBundle struct {
 Catalog AdvisoryCatalog `json:"catalog"`
 Mapping AdvisoryMappingSet `json:"mapping"`
 Risk *AdvisoryRiskSet `json:"risk"`
}
type V2AdvisoryReview struct {
 TenantID string `json:"tenant_id"`
 SourceClass string `json:"source_class"`
 BundleSHA256 string `json:"bundle_sha256"`
 Inventory *V2EvidenceReference `json:"inventory_evidence,omitempty"`
 Match AdvisoryMatchReport `json:"match_report"`
 RiskStatus string `json:"risk_metadata_status"`
 Priorities []SecurityPriority `json:"priorities"`
 Limitation string `json:"limitation"`
}
const v2BundleMax=128*1024

func decodeV2AdvisoryBundle(raw []byte)(V2AdvisoryBundle,error){
 var b V2AdvisoryBundle
 if len(raw)==0 || len(raw)>v2BundleMax || !utf8.Valid(raw){return b,errors.New("invalid advisory bundle size")}
 // Use structural duplicate-key checks without admission's telemetry size cap.
 // All nested typed objects additionally reject unknown fields.
 if !telemetry.ValidPayloadObject(raw){return b,errors.New("invalid advisory bundle object")}
 var fields map[string]json.RawMessage
 if json.Unmarshal(raw,&fields)!=nil || len(fields)!=3 || len(fields["catalog"])==0 || len(fields["mapping"])==0 || len(fields["risk"])==0 ||
 bytes.Equal(bytes.TrimSpace(fields["catalog"]),[]byte("null")) || bytes.Equal(bytes.TrimSpace(fields["mapping"]),[]byte("null")){return b,errors.New("invalid advisory bundle fields")}
 exactFields:=func(raw json.RawMessage,keys ...string)bool{
  var m map[string]json.RawMessage
  if json.Unmarshal(raw,&m)!=nil || len(m)!=len(keys){return false}
  for _,k:=range keys{v,ok:=m[k];if !ok || bytes.Equal(bytes.TrimSpace(v),[]byte("null")){return false}}
  return true
 }
 if !exactFields(fields["catalog"],"revision","source","as_of","imported_at","actor","normalized_sha256","advisories") ||
 !exactFields(fields["mapping"],"revision","source","catalog_revision","catalog_sha256","reviewed_at","actor","mappings") ||
 (!bytes.Equal(bytes.TrimSpace(fields["risk"]),[]byte("null")) && !exactFields(fields["risk"],"revision","source","catalog_revision","catalog_sha256","reviewed_at","actor","records")){return b,errors.New("invalid advisory metadata fields")}
 d:=json.NewDecoder(bytes.NewReader(raw));d.DisallowUnknownFields()
 if d.Decode(&b)!=nil || d.Decode(new(any))!=io.EOF{return b,errors.New("invalid advisory bundle JSON")}
 c,m:=b.Catalog,b.Mapping
 if !validAdvisorySource(c.Source) || m.Source!=c.Source || c.Actor!="lab-admin" || m.Actor!="lab-admin" ||
 c.Revision<=0 || m.Revision<=0 || m.Mappings==nil || len(m.Mappings)>advisoryMappingLimit ||
 !validAdvisoryImport(AdvisoryImport{Source:c.Source,AsOf:c.AsOf,Advisories:c.Advisories},c.ImportedAt){return b,errors.New("invalid catalog or mapping assertion")}
 if b.Risk!=nil && (b.Risk.Source!=c.Source || b.Risk.Actor!="lab-admin" || b.Risk.Revision<=0 || b.Risk.Records==nil || len(b.Risk.Records)>advisoryLimit){return b,errors.New("invalid risk assertion")}
 return b,nil
}
func reviewV2Advisories(d Device,now time.Time,class string,b V2AdvisoryBundle)(AdvisoryMatchReport,string,[]SecurityPriority,error){
 source:=advisoryCurated;if class=="synthetic"{source=sourceFixture}else if class!="native"{return AdvisoryMatchReport{},"",nil,errors.New("invalid source class")}
 if b.Catalog.Source!=source || (d.Software!=nil && d.Software.Snapshot.Source!=evidenceSource("software",class)){return AdvisoryMatchReport{},"",nil,errors.New("advisory bundle source mismatch")}
 s:=State{Devices:map[string]Device{d.ID:d},AdvisoryCatalogs:map[string]AdvisoryCatalog{source:b.Catalog},AdvisoryMappings:map[string]AdvisoryMappingSet{source:b.Mapping},AdvisoryRisk:map[string]AdvisoryRiskSet{}}
 if b.Risk!=nil{s.AdvisoryRisk[source]=*b.Risk}
 match:=makeAdvisoryMatchReport(s,d,now)
 if match.Status=="no_exact_mapping_match" && len(b.Mapping.Mappings)==0{match.Status="no_active_reviewed_rules"}
 riskStatus:=advisoryRiskState(s,source,now)
 items:=[]SecurityPriority{}
 if match.Status=="potential_matches_observed"{
  for _,p:=range makeSecurityPriorities(s,now).Sources{if p.Source==source{items=append(items,p.Items...)}}
 }
 return match,riskStatus,items,nil
}
func readV2Advisories(ctx context.Context,db *sql.DB,tenant,device,class string,raw []byte)(V2AdvisoryReview,error){
 var out V2AdvisoryReview
 if !uuidRE.MatchString(tenant)||!uuidRE.MatchString(device)||(class!="native"&&class!="synthetic"){return out,errors.New("invalid advisory scope")}
 bundle,e:=decodeV2AdvisoryBundle(raw);if e!=nil{return out,e}
 if e=diagnosticDBAllowed(ctx,db);e!=nil{return out,e}
 return reviewV2AdvisoryEvidence(ctx,db,tenant,device,class,raw,bundle)
}

type v2AdvisoryQuery interface {
 QueryContext(context.Context,string,...any)(*sql.Rows,error)
}
func reviewV2AdvisoryEvidence(ctx context.Context,db v2AdvisoryQuery,tenant,device,class string,raw []byte,bundle V2AdvisoryBundle)(V2AdvisoryReview,error){
 var out V2AdvisoryReview
 // One statement snapshot. Do not retrieve other streams' raw bodies.
 rows,e:=db.QueryContext(ctx,`SELECT enabled,as_of,stream,source,coverage,receipt_id::text,collected_at,accepted_at,CASE WHEN stream='software' THEN payload END FROM nexvanta.diagnostic_evidence($1::uuid,$2::uuid,$3::text)`,tenant,device,class)
 if e!=nil{return out,errors.New("inventory evidence unavailable")};defer rows.Close()
 d:=Device{ID:device};var now time.Time;var ref *V2EvidenceReference;n:=0
 for rows.Next(){
  n++;var enabled bool;var at time.Time
  var stream,source,coverage,receipt sql.NullString;var collected,accepted sql.NullTime;var payload []byte
  if e=rows.Scan(&enabled,&at,&stream,&source,&coverage,&receipt,&collected,&accepted,&payload);e!=nil{return out,errors.New("invalid inventory row")}
  if n==1{now=at;d.Disabled=!enabled}
  if n>6 || !at.Equal(now) || d.Disabled==enabled || at.IsZero(){return out,errors.New("inconsistent inventory scope")}
  if stream.String!="software"{continue}
  if d.Disabled || ref!=nil || !source.Valid || !coverage.Valid || !receipt.Valid || !collected.Valid || !accepted.Valid{return out,errors.New("invalid software evidence")}
  v:=V2EvidenceReference{Stream:"software",Source:source.String,Coverage:coverage.String,ReceiptID:receipt.String,CollectedAt:collected.Time,AcceptedAt:accepted.Time}
  if e=applyV2Evidence(&d,class,v,payload);e!=nil{return out,e};ref=&v
 }
 if rows.Err()!=nil{return out,errors.New("inventory evidence read failed")}
 if n==0{return out,errors.New("endpoint unavailable")}
 match,status,items,e:=reviewV2Advisories(d,now,class,bundle);if e!=nil{return out,e}
 return V2AdvisoryReview{TenantID:tenant,SourceClass:class,BundleSHA256:digest(raw),Inventory:ref,Match:match,RiskStatus:status,Priorities:items,Limitation:"Local operator-provided catalog assertions and exact registration tuple matches only. No live feed, independent applicability verification, verified exploitability, patch compliance, safety determination, automatic remediation, notification or persistent security incident. No match is not proof of safety."},nil
}
func advisoryV2Lab(tenant,device,class,path string)error{
 f,e:=os.Open(path);if e!=nil{return errors.New("advisory bundle unavailable")};defer f.Close()
 raw,e:=io.ReadAll(io.LimitReader(f,v2BundleMax+1));if e!=nil{return errors.New("advisory bundle read failed")}
 db,e:=openV2DiagnosticDB();if e!=nil{return e};defer db.Close()
 ctx,cancel:=context.WithTimeout(context.Background(),5*time.Second);defer cancel()
 r,e:=readV2Advisories(ctx,db,tenant,device,class,raw);if e!=nil{return e}
 return json.NewEncoder(os.Stdout).Encode(r)
}
