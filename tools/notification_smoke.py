"""Synthetic loopback notification delivery test; never contacts external recipients."""
import base64, json, ssl, subprocess, sys, tempfile, time, urllib.request, urllib.error, threading
from http.server import BaseHTTPRequestHandler, HTTPServer
from pathlib import Path
from datetime import datetime, timedelta, timezone
binary=str(Path(sys.argv[1]).resolve())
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
        def submit(bp):
            t=datetime.now(timezone.utc)-timedelta(milliseconds=1)
            fixture.write_text(json.dumps([{'at':t.isoformat(),'cpu_bp':4000,'ram_bp':6000,'os_volume_used_bp':bp}]))
            cli('import-performance-fixture',agent,fixture)
        p=start()
        try:
            cli('enroll',server,agent);submit(9700);submit(9800)
            q=get('/lab/notifications');assert len(q)==1 and q[0]['status']=='pending' and q[0]['source']=='synthetic_fixture' and not received
            assert q[0]['incident_id']==get('/lab/incidents')['open'][0]['id'];nid=q[0]['id']
            try:get('/lab/notifications',False);raise AssertionError('unauthorized outbox')
            except urllib.error.HTTPError as e:assert e.code==401
            print('Incident and outbox committed together; duplicate reading suppressed; delivery disabled by default; unauthorized access rejected')
        finally:p.terminate();p.wait(timeout=10)
        p=start(True)
        try:
            for _ in range(120):
                q=get('/lab/notifications')
                if q[0]['status']=='delivered':break
                time.sleep(.1)
            assert q[0]['status']=='delivered' and q[0]['attempts']==2 and len(received)==2,q
            assert received[0]==received[1] and received[0][0]==nid and received[0][1]['notification_id']==nid
            print('Restarted with explicit loopback receiver: HTTP 503 then 204; identical payload and idempotency key; 2 attempts persisted')
        finally:p.terminate();p.wait(timeout=10)
        p=start(True)
        try:
            time.sleep(1.2);q=get('/lab/notifications');assert q[0]['status']=='delivered' and len(received)==2
            print('Delivered status survives restart; no resend after recorded success: PASS')
        finally:p.terminate();p.wait(timeout=10)
finally:
    receiver.shutdown();receiver.server_close();thread.join(timeout=2)
