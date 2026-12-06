package main

import (
 "context"
 "database/sql"
 "encoding/json"
 "errors"
 "os"
 "time"
)

const v2CohortLimit=256
type V2FleetExposure struct {
 TenantID string `json:"tenant_id"`
 SourceClass string `json:"source_class"`
 AsOf time.Time `json:"as_of"`
 Status string `json:"status"`
 BundleRevision int `json:"bundle_revision"`
 BundleSHA256 string `json:"bundle_sha256,omitempty"`
 RegisteredLowerBound int `json:"registered_lower_bound,omitempty"`
 Coverage *ExposureCoverage `json:"coverage,omitempty"`
 Exposure *ExposureSourceReport `json:"exposure,omitempty"`
 Priorities *SecurityPrioritySource `json:"priorities,omitempty"`
 Limitation string `json:"limitation"`
}

// The legacy grouping engine already deduplicates each CVE/product per
// endpoint. Feed it precisely one source class and do not sum source scopes.
func aggregateV2Exposure(s State,source string,now time.Time,out *V2FleetExposure)error{
 if len(s.Devices)>v2CohortLimit{return errors.New("cohort exceeds review bound")}
 exposure:=makeAdvisoryExposure(s,now)
 priority:=securityPrioritiesFromExposure(s,exposure,now)
 out.Coverage=&exposure.Coverage
 for _,v:=range exposure.Sources{if v.Source==source{x:=v;out.Exposure=&x}}
 for _,v:=range priority.Sources{if v.Source==source{x:=v;out.Priorities=&x}}
 if out.Exposure==nil || out.Priorities==nil{return errors.New("cohort source unavailable")}
 c,r:=out.Coverage,out.Exposure
 if c.Registered!=c.Enabled+c.Disabled || c.Enabled!=c.Missing+c.Invalid+c.Stale+c.Incomplete+c.Eligible ||
 c.Eligible!=r.Eligible || r.Eligible!=r.Assessed+r.Unassessed || r.Assessed!=r.MatchingDevices+r.NoMatch{return errors.New("inconsistent cohort coverage")}
 out.Status=exposure.Status
 return nil
}

func readV2FleetExposure(ctx context.Context,db *sql.DB,tenant,class string)(V2FleetExposure,error){
 out:=V2FleetExposure{TenantID:tenant,SourceClass:class,Limitation:"One tenant and asserted source class, at most 256 registered endpoints. Positive exact registration matches only; groups overlap. No match, missing or incomplete inventory and unassessed systems are not safe. No confirmed vulnerability, live feed, automatic incident or remediation. Native and synthetic reports have independent denominators and must not be summed."}
 if !uuidRE.MatchString(tenant)||(class!="native"&&class!="synthetic"){return V2FleetExposure{},errors.New("invalid cohort scope")}
 if e:=diagnosticDBAllowed(ctx,db);e!=nil{return V2FleetExposure{},e}
 tx,e:=db.BeginTx(ctx,&sql.TxOptions{Isolation:sql.LevelRepeatableRead,ReadOnly:true});if e!=nil{return V2FleetExposure{},errors.New("cohort snapshot unavailable")};defer tx.Rollback()
 source:=advisoryCurated;if class=="synthetic"{source=sourceFixture}
 v,e:=loadV2Bundle(ctx,tx,tenant,source);if e!=nil{return V2FleetExposure{},e}
 out.BundleRevision=v.Revision;out.BundleSHA256=v.SHA
 s:=State{Devices:map[string]Device{},AdvisoryCatalogs:map[string]AdvisoryCatalog{},AdvisoryMappings:map[string]AdvisoryMappingSet{},AdvisoryRisk:map[string]AdvisoryRiskSet{}}
 if v.Revision!=0{
  b,e:=decodeV2AdvisoryBundle(v.Raw);if e!=nil{return V2FleetExposure{},e}
  if b.Catalog.Source!=source{return V2FleetExposure{},errors.New("cohort bundle source mismatch")}
  s.AdvisoryCatalogs[source]=b.Catalog;s.AdvisoryMappings[source]=b.Mapping
  if b.Risk!=nil{s.AdvisoryRisk[source]=*b.Risk}
 }
 rows,e:=tx.QueryContext(ctx,`SELECT kind,as_of,device_id::text,enabled,source,coverage,receipt_id::text,collected_at,accepted_at,payload FROM nexvanta.advisory_cohort_evidence($1::uuid,$2)`,tenant,class)
 if e!=nil{return V2FleetExposure{},errors.New("cohort evidence unavailable")};defer rows.Close()
 n:=0;marker:=""
 for rows.Next(){
  n++;var kind string;var now time.Time
  var id,src,cov,receipt sql.NullString;var enabled sql.NullBool;var at,accepted sql.NullTime;var payload []byte
  if e=rows.Scan(&kind,&now,&id,&enabled,&src,&cov,&receipt,&at,&accepted,&payload);e!=nil{return V2FleetExposure{},errors.New("invalid cohort row")}
  if n==1{out.AsOf=now}
  if now.IsZero() || !now.Equal(out.AsOf) || n>v2CohortLimit || marker!=""{return V2FleetExposure{},errors.New("inconsistent cohort rows")}
  if kind=="overflow" || kind=="empty_or_unknown"{
   if n!=1 || id.Valid || enabled.Valid || src.Valid || cov.Valid || receipt.Valid || at.Valid || accepted.Valid || payload!=nil{return V2FleetExposure{},errors.New("invalid cohort marker")}
   marker=kind;continue
  }
  if (kind!="endpoint" && kind!="invalid_projection") || !id.Valid || !uuidRE.MatchString(id.String) || !enabled.Valid{return V2FleetExposure{},errors.New("invalid cohort endpoint")}
  if _,ok:=s.Devices[id.String];ok{return V2FleetExposure{},errors.New("duplicate cohort endpoint")}
  d:=Device{ID:id.String,Disabled:!enabled.Bool}
  if kind=="invalid_projection"{
   if d.Disabled{return V2FleetExposure{},errors.New("disabled projection exposed")}
   d.ID="" // explicit invalid coverage in existing grouping engine
  }else if receipt.Valid{
   if d.Disabled || !src.Valid || !cov.Valid || !at.Valid || !accepted.Valid{return V2FleetExposure{},errors.New("invalid cohort evidence metadata")}
   ref:=V2EvidenceReference{Stream:"software",Source:src.String,Coverage:cov.String,ReceiptID:receipt.String,CollectedAt:at.Time,AcceptedAt:accepted.Time}
   if e=applyV2Evidence(&d,class,ref,payload);e!=nil{d=Device{ID:""}}
  }else if src.Valid || cov.Valid || at.Valid || accepted.Valid || payload!=nil{return V2FleetExposure{},errors.New("invalid missing evidence row")}
  s.Devices[id.String]=d
 }
 if rows.Err()!=nil || n==0{return V2FleetExposure{},errors.New("cohort read failed")}
 if e=rows.Close();e!=nil{return V2FleetExposure{},errors.New("cohort read failed")}
 if e=tx.Commit();e!=nil{return V2FleetExposure{},errors.New("cohort snapshot unavailable")}
 switch marker{
 case "overflow":out.Status="scan_limit_exceeded";out.RegisteredLowerBound=v2CohortLimit+1;return out,nil
 case "empty_or_unknown":out.Status=marker;return out,nil
 }
 if e=aggregateV2Exposure(s,source,out.AsOf,&out);e!=nil{return V2FleetExposure{},e}
 return out,nil
}

func fleetV2AdvisoryLab(tenant,class string)error{
 db,e:=openV2DiagnosticDB();if e!=nil{return e};defer db.Close()
 ctx,cancel:=context.WithTimeout(context.Background(),10*time.Second);defer cancel()
 r,e:=readV2FleetExposure(ctx,db,tenant,class);if e!=nil{return e}
 return json.NewEncoder(os.Stdout).Encode(r)
}
