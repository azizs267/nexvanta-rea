package telemetry

import (
 "fmt"
 "testing"
 "time"
)

func TestSevenStreamSemanticBoundaries(t *testing.T){
 n:=time.Now().UTC().Truncate(time.Microsecond)
 stamp:=n.Format(time.RFC3339Nano)
 event:=fmt.Sprintf(`{"provider":"Microsoft-Windows-Kernel-Power","event_id":41,"record_id":1,"at":%q,"bugcheck":0}`,stamp)
 crash:=fmt.Sprintf(`{"provider":"Application Error","event_id":1000,"record_id":2,"at":%q,"app":"app.exe","module":"module.dll","exception":"c0000005"}`,stamp)
 for _,v:=range []struct{stream,body string;valid bool}{
  {"system",`{"source":"windows_system_snapshot","events":[`+event+`],"truncated":false}`,true},
  {"system",`{"source":"synthetic_fixture","events":[`+event+","+event+`],"truncated":true}`,false},
  {"system",`{"source":"windows_application_snapshot","events":[],"truncated":false}`,false},
  {"system",`{"source":"synthetic_fixture","events":[],"truncated":null}`,false},
  {"application",`{"source":"windows_application_snapshot","events":[`+crash+`],"truncated":false}`,true},
  {"application",`{"source":"synthetic_fixture","events":[`+event+`],"truncated":false}`,false},
  {"application",`{"source":"synthetic_fixture","events":null,"truncated":false}`,false},
  {"inventory",`{"source":"windows_inventory_snapshot","process_visible_logical_cpus":4,"os_visible_ram_bytes":1,"os_volume_caller_total_bytes":1}`,true},
  {"inventory",`{"source":"synthetic_fixture","process_visible_logical_cpus":0,"os_visible_ram_bytes":1,"os_volume_caller_total_bytes":1}`,false},
  {"drivers",`{"source":"windows_pnp_driver_snapshot","complete":false,"drivers":[]}`,true},
  {"drivers",`{"source":"synthetic_fixture","complete":true,"drivers":[]}`,false},
  {"drivers",`{"source":"synthetic_fixture","complete":true,"drivers":[{"inf":"oem1.inf","version":"1.2"},{"inf":"oem1.inf","version":"1.2"}]}`,false},
  {"software",`{"source":"windows_machine_software_snapshot","complete":true,"software":[{"name":"App","publisher":"Vendor","version":"1.0"}]}`,true},
  {"software",`{"source":"synthetic_fixture","complete":false,"software":[{"name":"App","publisher":"Vendor","version":null}]}`,false},
  {"software",`{"source":"synthetic_fixture","complete":false,"software":[],"extra":true}`,false},
 }{
  if got:=ValidateStream(v.stream,[]byte(v.body),n)==nil;got!=v.valid{t.Fatal(v.stream,v.body,got)}
 }
}
