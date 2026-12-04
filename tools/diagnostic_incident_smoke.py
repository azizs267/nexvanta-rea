"""Synthetic restart and application incident delivery test; loopback only."""
import base64, json, ssl, subprocess, sys, tempfile, time, urllib.request, urllib.error, threading
from http.server import BaseHTTPRequestHandler, HTTPServer
from pathlib import Path
from datetime import datetime, timedelta, timezone
binary=str(Path(sys.argv[1]).resolve())
from make_fixture import fixture as system_fixture
from make_application_fixture import fixture as application_fixture
received=[]
class Receiver(BaseHTTPRequestHandler):
    def do_POST(self):
        assert self.path=='/notifications'
        data=json.loads(self.rfile.read(int(self.headers['Content-Length'])))
        received.append((self.headers['Idempotency-Key'],data))
        self.send_response(503 if len(received)==1 else 204);self.end_headers()
    def log_message(self,*args):pass
receiver=HTTPServer(('127.0.0.1',0),Receiver)
thread=threading.Thread(target=receiver.serve_forever,daemon=True);thread.start()
try:
    with tempfile.TemporaryDirectory() as tmp:
        root=Path(tmp);server=root/'server';agent=root/'agent';fixture=root/'perf.json'
        def cli(*args):return subprocess.run([binary,*map(str,args)],check=True,capture_output=True,text=True)
        cli('init',server)
        ctx=ssl.create_default_context(cafile=str(server/'server-ca.pem'))
        hdr={'Authorization':'Basic '+base64.b64encode(('lab-admin:'+(server/'admin-password').read_text()).encode()).decode()}
        def get(path,auth=True):
            req=urllib.request.Request('https://127.0.0.1:8443'+path,headers=hdr if auth else {})
            with urllib.request.urlopen(req,context=ctx,timeout=2) as r:return json.loads(r.read())
        def start(notify=False):
            cmd=[binary,'serve-notify' if notify else 'serve',str(server)]
            if notify:cmd.append(f'http://127.0.0.1:{receiver.server_port}/notifications')
            p=subprocess.Popen(cmd,stdout=subprocess.DEVNULL,stderr=subprocess.DEVNULL)
            try:
                for _ in range(50):
                    if p.poll() is not None:raise RuntimeError('startup failed')
                    try:get('/lab/assets');return p
                    except OSError:time.sleep(.1)
                raise RuntimeError('unreachable')
            except BaseException:p.terminate();p.wait();raise
        p=start()
        try:
            cli('enroll',server,agent)
            system=root/'system.xml'; app=root/'app.xml'
            system.write_bytes(system_fixture());app.write_bytes(application_fixture())
            for _ in range(2):
                cli('import-reliability-fixture',agent,system)
                cli('import-application-fixture',agent,app)
            incidents=get('/lab/diagnostic-incidents');q=get('/lab/notifications')
            assert len(incidents)==2 and len(q)==2 and not received
            assert {x['rule'] for x in incidents}=={'REL-002','REL-003'}
            assert all(x['root_cause']=='unknown' and x['status']=='open' for x in incidents)
            assert all(x['status']=='pending' and x['source']=='synthetic_fixture' for x in q)
            assert {x['incident_id'] for x in q}=={x['id'] for x in incidents}
            ids={x['id'] for x in q}
            req=urllib.request.Request('https://127.0.0.1:8443/lab/diagnostic-incidents-report',headers=hdr)
            with urllib.request.urlopen(req,context=ctx,timeout=2) as page:
                html=page.read().decode();assert 'REL-002' in html and 'REL-003' in html and 'demoerp.exe' in html
            try:get('/lab/diagnostic-incidents',False);raise AssertionError('unauthorized')
            except urllib.error.HTTPError as e:assert e.code==401
            print('Two authenticated incident rules and outbox entries created; repeated snapshots deduplicated; HTML verified; unauthorized access rejected')
        finally:p.terminate();p.wait(timeout=10)
        p=start(True)
        try:
            for _ in range(150):
                q=get('/lab/notifications')
                if all(x['status']=='delivered' for x in q):break
                time.sleep(.1)
            assert all(x['status']=='delivered' for x in q) and len(received)==3,q
            assert sorted(x['attempts'] for x in q)==[1,2]
            assert {x[0] for x in received}==ids
            assert received[0] in received[1:]
            assert all('usage_bp' not in x[1] and 'opening_evidence' not in x[1] for x in received)
            assert len(get('/lab/diagnostic-incidents'))==2
            print('Restart persistence and loopback delivery: one 503 retry, both notifications accepted; minimal payload; stable key: PASS')
        finally:p.terminate();p.wait(timeout=10)
        p=start(True)
        try:
            time.sleep(1.2);assert len(received)==3 and all(x['status']=='delivered' for x in get('/lab/notifications'))
            print('Recorded deliveries not resent on restart: PASS')
        finally:p.terminate();p.wait(timeout=10)
finally:
    receiver.shutdown();receiver.server_close();thread.join(timeout=2)
