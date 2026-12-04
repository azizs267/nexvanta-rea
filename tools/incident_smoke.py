"""Disposable loopback test. No real endpoint data or Windows execution."""
import base64, json, ssl, subprocess, sys, tempfile, time, urllib.request, urllib.error
from pathlib import Path
from datetime import datetime, timedelta, timezone
import xml.etree.ElementTree as ET
binary=str(Path(sys.argv[1]).resolve())
with tempfile.TemporaryDirectory() as tmp:
    root=Path(tmp); server=root/'server'; agent=root/'agent'
    def cli(*args): return subprocess.run([binary,*map(str,args)],check=True,capture_output=True,text=True)
    cli('init',server)
    ctx=ssl.create_default_context(cafile=str(server/'server-ca.pem'))
    hdr={'Authorization':'Basic '+base64.b64encode(('lab-admin:'+(server/'admin-password').read_text()).encode()).decode()}
    def get(path,auth=True):
        req=urllib.request.Request('https://127.0.0.1:8443'+path,headers=hdr if auth else {})
        with urllib.request.urlopen(req,context=ctx,timeout=2) as r:return r.read()
    def start():
        p=subprocess.Popen([binary,'serve',str(server)],stdout=subprocess.DEVNULL,stderr=subprocess.DEVNULL)
        try:
            for _ in range(30):
                if p.poll() is not None:raise RuntimeError('server startup failed; verify port free')
                try:get('/lab/assets');return p
                except OSError:time.sleep(.1)
            raise RuntimeError('unreachable')
        except BaseException:p.terminate();p.wait();raise
    now=datetime.now(timezone.utc)
    events=ET.Element('Events')
    for i,(name,eid) in enumerate([('Microsoft-Windows-Kernel-General',12),('Microsoft-Windows-Kernel-Power',41)],1):
        event=ET.SubElement(events,'Event'); s=ET.SubElement(event,'System');ET.SubElement(s,'Provider',Name=name);ET.SubElement(s,'EventID').text=str(eid);ET.SubElement(s,'EventRecordID').text=str(i);ET.SubElement(s,'Channel').text='System';ET.SubElement(s,'TimeCreated',SystemTime=(now-timedelta(minutes=10)).isoformat())
    xml=root/'system.xml';xml.write_bytes(ET.tostring(events,encoding='utf-8'))
    perf=root/'performance.json';perf.write_text(json.dumps([{'at':(now-timedelta(minutes=m)).isoformat(),'cpu_bp':cpu,'ram_bp':ram,'os_volume_used_bp':disk} for m,cpu,ram,disk in [(20,9000,9200,8000),(11,9500,9400,8100),(1,4000,6000,8200)]]))
    p=start()
    try:
        cli('enroll',server,agent);cli('heartbeat',agent);cli('import-reliability-fixture',agent,xml);print(cli('import-performance-fixture',agent,perf).stdout.strip());id=(agent/'device-id').read_text();path='/lab/performance/'+id
        first=json.loads(get(path));assert first['status']=='available' and first['root_cause']=='unknown' and len(first['samples'])==3;assert len(first['pre_boot_evidence'])==1 and len(first['pre_boot_evidence'][0]['prior_samples'])==2,first
        assert b'Performance evidence' in get('/lab/performance-report/'+id)
        assert b'Performance report' in get('/')
        capacity_path='/lab/capacity/'+id
        cap=json.loads(get(capacity_path));assert cap['status']=='insufficient_data' and not cap['warning'] and 'days_to_threshold' not in cap,cap
        assert b'Capacity intelligence' in get('/lab/capacity-report/'+id)
        assert b'Capacity forecast' in get('/')
        try:get(capacity_path,False);raise AssertionError('unauthorized capacity report returned')
        except urllib.error.HTTPError as e:assert e.code==401
        assert json.loads(get('/lab/incidents'))['open']==[]
        print('Insufficient history: no incident')
        # Submit a new, fresh snapshot over the same authenticated connection.
        t=datetime.now(timezone.utc)-timedelta(milliseconds=100)
        perf.write_text(json.dumps([{'at':t.isoformat(),'cpu_bp':4000,'ram_bp':6000,'os_volume_used_bp':9700}]))
        cli('import-performance-fixture',agent,perf)
        cap=json.loads(get(capacity_path));assert cap['status']=='threshold_reached' and cap['warning'] and cap['current_bp']==9700,cap
        inc=json.loads(get('/lab/incidents'));assert len(inc['open'])==1 and inc['open'][0]['severity']=='high' and inc['open'][0]['source']=='synthetic_fixture',inc
        incident_id=inc['open'][0]['id']
        assert b'Capacity incidents' in get('/lab/incidents-report') and b'Capacity incidents' in get('/')
        try:get('/lab/incidents',False);raise AssertionError('unauthorized incident list returned')
        except urllib.error.HTTPError as e:assert e.code==401
        t=datetime.now(timezone.utc)-timedelta(milliseconds=1)
        perf.write_text(json.dumps([{'at':t.isoformat(),'cpu_bp':4000,'ram_bp':6000,'os_volume_used_bp':9800}]))
        cli('import-performance-fixture',agent,perf)
        inc=json.loads(get('/lab/incidents'));assert len(inc['open'])==1 and inc['open'][0]['id']==incident_id and inc['open'][0]['last_usage_bp']==9800,inc
        cap=json.loads(get(capacity_path))
        print('Automatic incident opened at 97%; 98% reading retains same incident ID; admin-only UI verified')
        first=json.loads(get(path))
        try:get(path,False);raise AssertionError('unauthorized report returned')
        except urllib.error.HTTPError as e:assert e.code==401
        print('Unauthorized report requests rejected')
    finally:p.terminate();p.wait(timeout=10)
    p=start()
    try:
        assert first==json.loads(get(path));assert cap==json.loads(get(capacity_path));assert json.loads(get('/lab/incidents'))['open'][0]['id']==incident_id;print('Performance, capacity and incident ID survive server restart: PASS')
    finally:p.terminate();p.wait(timeout=10)
