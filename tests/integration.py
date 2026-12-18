from pathlib import Path
import tempfile, subprocess, shutil, os, time, json, hashlib, sqlite3
from urllib.request import Request, urlopen
from urllib.error import HTTPError

root = Path(__file__).resolve().parents[1]

def start():
    global base, token, process
    session = work/'.runtime/session'
    session.unlink(missing_ok=True)
    process = subprocess.Popen([root/'bin/taskforge.exe'], cwd=work,
        env=dict(os.environ,V2_PORT='0'), creationflags=getattr(subprocess,'CREATE_NO_WINDOW',0))
    for _ in range(150):
        if session.exists() and '#' in session.read_text():
            base,token = session.read_text().split('/#')
            return
        time.sleep(.05)
    raise RuntimeError('startup failed')

def api(path='', data=None, status=200, auth=True):
    req = Request(base+'/api/tasks'+path, json.dumps(data).encode() if data is not None else None,
        {'Authorization': 'Bearer '+token if auth else '', 'Content-Type':'application/json'})
    try:
        response = urlopen(req,timeout=5)
    except HTTPError as e:
        response = e
    with response:
        raw=response.read()
        assert response.status==status,(response.status,raw)
        return raw if path.endswith('/artifact') else json.loads(raw)

def wait(task,state):
    for _ in range(150):
        current=next(t for t in api()['tasks'] if t['id']==task['id'])
        if current['state']==state:
            return current
        assert current['state'] in ('queued','approved','running'),current
        time.sleep(.05)
    raise TimeoutError(current)

def submit(project='alpha',path='brief.txt',find=''):
    return api('',dict(project=project,path=path,operation='EditFile' if find else 'GetFile',
        find=find,replace='Approved design' if find else ''),202)

def route(t,action):
    return '/'+t['id']+'/'+action

with tempfile.TemporaryDirectory() as directory:
    work=Path(directory)
    for name in ('fixtures','runners'):
        shutil.copytree(root/name,work/name)
    shutil.copy(root/'projects.json',work)
    file=work/'fixtures/alpha/brief.txt'
    original=file.read_bytes()
    try:
        start()
        api(status=401,auth=False)
        jobs=[submit(p) for p in ('alpha','beta')]
        for job in jobs:
            t=wait(job,'completed')
            data=api(route(t,'artifact'))
            assert data==(work/'fixtures'/t['project']/'brief.txt').read_bytes()
            assert t['receipt']['sha256']==hashlib.sha256(data).hexdigest()
        (work/'.runtime/artifacts'/t['id']).write_bytes(b'corrupt')
        api(route(t,'artifact'),status=409)
        api('',dict(project='alpha',operation='GetFile',path='../beta/brief.txt'),400)
        wait(submit(find='- '),'failed')
        def preview():
            return wait(submit(find='Review design'),'review')
        cancelled=preview()
        api(route(cancelled,'cancel'),{})
        wait(cancelled,'cancelled')
        a,b=preview(),preview()
        assert file.read_bytes()==original
        api(route(a,'approve'),dict(digest='wrong'),409)
        for t in (a,b):
            api(route(t,'approve'),dict(digest=t['digest']))
            api(route(t,'approve'),dict(digest=t['digest']),409)
            wait(t,'completed' if t==a else 'failed')
        assert file.read_bytes()==original.replace(b'Review design',b'Approved design')
        assert (work/'.runtime/backups'/a['id']).read_bytes()==original
        process.terminate()
        process.wait()
        with sqlite3.connect(work/'.runtime/v2.sqlite') as db:
            cancelled['state']='running'
            db.execute('UPDATE tasks SET state=?,body=? WHERE id=?',('running',json.dumps(cancelled).encode(),cancelled['id']))
        db.close()
        start()
        wait(a,'completed')
        wait(cancelled,'recovery')
        print('PASS auth, projects, integrity, traversal, ambiguous edits, cancel, approval, replay, stale edit, backup, restart and simulated interruption')
    finally:
        process.terminate()
        process.wait()
