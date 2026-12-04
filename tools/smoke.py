"""Local loopback only. Requires built EOP binary. Uses disposable generated credentials."""
import base64, json, ssl, subprocess, sys, tempfile, time, urllib.request
from pathlib import Path
from make_fixture import fixture
import xml.etree.ElementTree as ET
from datetime import datetime, timedelta, timezone
from make_application_fixture import fixture as application_fixture

binary = str(Path(sys.argv[1]).resolve())
with tempfile.TemporaryDirectory() as temp:
    root=Path(temp); server=root/'server'; agent=root/'agent'; xml=root/'fixture.xml'
    def cli(*args): return subprocess.run([binary,*map(str,args)],check=True,capture_output=True,text=True)
    cli('init',server); tree=ET.fromstring(fixture()); event=ET.SubElement(tree,'Event'); system=ET.SubElement(event,'System'); ET.SubElement(system,'Provider',Name='Microsoft-Windows-WindowsUpdateClient'); ET.SubElement(system,'EventID').text='19'; ET.SubElement(system,'EventRecordID').text='99'; ET.SubElement(system,'Channel').text='System'; ET.SubElement(system,'TimeCreated',SystemTime=(datetime.now(timezone.utc)-timedelta(hours=1,minutes=30)).isoformat()); xml.write_bytes(ET.tostring(tree,encoding='utf-8')); appxml=root/'application.xml'; appxml.write_bytes(application_fixture())
    context=ssl.create_default_context(cafile=str(server/'server-ca.pem'))
    password=(server/'admin-password').read_text()
    header={'Authorization':'Basic '+base64.b64encode(('lab-admin:'+password).encode()).decode()}
    def get(path):
        req=urllib.request.Request('https://127.0.0.1:8443'+path,headers=header)
        with urllib.request.urlopen(req,context=context,timeout=2) as r: return r.read()
    def start():
        p=subprocess.Popen([binary,'serve',str(server)],stdout=subprocess.DEVNULL,stderr=subprocess.DEVNULL)
        try:
            for _ in range(30):
                if p.poll() is not None: raise RuntimeError('server failed to start; verify loopback port free')
                try: get('/lab/assets'); return p
                except OSError: time.sleep(.1)
            raise RuntimeError('server not reachable')
        except BaseException: p.terminate();p.wait();raise
    p=start()
    try:
        cli('enroll',server,agent);cli('heartbeat',agent)
        print(cli('import-reliability-fixture',agent,xml).stdout.strip())
        id=(agent/'device-id').read_text();path='/lab/reliability/'+id
        first=json.loads(get(path)); assert first['event_41_count']==2 and first['root_cause']=='unknown' and first['source']=='synthetic_fixture'
        assert 'repeated_unclean_restart_markers'==first['state']
        assert first['boot_correlation']['unexpected_candidates_24h']==2
        assert first['boot_correlation']['repeated_pattern'] is True
        assert first['boot_correlation']['boot_candidates'][0]['classification']=='bugcheck_associated'
        print('Authenticated report: two boot candidates, repeated pattern, bugcheck association, unknown root cause')
        print(cli('import-application-fixture',agent,appxml).stdout.strip())
        apppath='/lab/application/'+id; appfirst=json.loads(get(apppath))
        assert appfirst['crash_markers']==2 and appfirst['hang_markers']==1 and appfirst['wer_markers']==1
        assert appfirst['root_cause']=='unknown' and appfirst['groups'][0]['repeated_marker_pattern'] is True
        assert appfirst['groups'][0]['app']=='demoerp.exe' and 'SECRET_FIXTURE' not in json.dumps(appfirst)
        print('Application report: matching fault signature, separate WER/hang counts, raw paths excluded')
        changepath='/lab/change/'+id; changefirst=json.loads(get(changepath)); links=changefirst['temporal_associations']; assert changefirst['root_cause']=='unknown' and len(links)==2
        assert all(x['nearest_prior_system_update_record_ids']==[99] for x in links)
        assert any(x['channel']=='Application' and x['earlier_matching_application_record_ids']==[2] for x in links)
        assert b'Change intelligence' in get('/lab/change-report/'+id)
        print('Change report: two temporal associations and earlier matching application evidence; cause unknown')
    finally: p.terminate();p.wait(timeout=10)
    p=start()
    try:
        second=json.loads(get(path));assert first==second
        html=get('/lab/reports/'+id); assert b'synthetic_fixture' in html and b'bugcheck_associated' in html
        assert appfirst==json.loads(get(apppath))
        apphtml=get('/lab/application-report/'+id); assert b'demoerp.exe' in apphtml and b'SECRET_FIXTURE' not in apphtml
        assert changefirst==json.loads(get(changepath))
        print('All three reports reconstructed and accessible after server restart: PASS')
    finally: p.terminate();p.wait(timeout=10)
