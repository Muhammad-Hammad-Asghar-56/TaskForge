"""Read-only viewer of TaskForge service and task events."""
from pathlib import Path
from datetime import datetime
from urllib.request import Request, build_opener, ProxyHandler
import json, re, sys, time

runtime = Path(__file__).resolve().parent / '.runtime'
service = runtime / 'launcher.log'
client = build_opener(ProxyHandler({}))
sys.stdout.reconfigure(errors='replace', line_buffering=True)

def snapshot():
    url = (runtime/'session').read_text().strip()
    if not re.fullmatch(r'http://127\.0\.0\.1:8792/#[a-f0-9]{64}',url):
        raise ValueError()
    req = Request('http://127.0.0.1:8792/api/tasks',headers={'Authorization':'Bearer '+url.split('#')[1]})
    with client.open(req, timeout=3) as r:
        return json.load(r)

def display(task, index, event):
    stamp = datetime.fromtimestamp(event['at']/1000).strftime('%Y-%m-%d %H:%M:%S')
    state = event['state']
    action = task['operation']
    if action=='Code':
        pass
    elif task.get('prompt') and index < 2 and state in ('queued','running'):
        action = 'AI plan'
    if state=='running' and action=='EditFile':
        action = 'Apply edit' if task['events'][index-1]['state']=='approved' else 'Preview edit'
    info = {'review':'Waiting for approval','completed':'Verified','recovery':'Check file and backup'}.get(state,'')
    if state in ('failed','recovery'):
        info = task.get('error') or info
    if state=='completed' and action!='Code':
        info += '  '+str(task['receipt']['size'])+' bytes'
    if action=='Code': info=task.get('error') or ''
    text = f"{stamp}  #{task['id'][:8]}  {task.get('source') or 'Local':9} {task['project']:10} {action:13} {state:10} {info}"
    print(''.join(c for c in text if c.isprintable()))

def follow():
    offset = None
    previous = None
    counts = {}
    initial = True
    print('TaskForge  |  Live activity  |  Ctrl+C closes this viewer only')
    while True:
        try:
            with service.open('rb') as f:
                if offset is None or offset > service.stat().st_size:
                    f.seek(max(0,service.stat().st_size-4096))
                    lines = f.readlines()[-3:]
                else:
                    f.seek(offset)
                    lines = f.readlines()
                offset = f.tell()
            for line in lines:
                print('[service]',line.decode(errors='replace').strip())
        except OSError:
            pass
        try:
            data = snapshot()
            status = f"Slack {data.get('slack')}  |  {data.get('provider')}"
            if previous != status:
                print('[status]',status)
            previous = status
            events = []
            for task in reversed(data['tasks']):
                for i,event in enumerate(task['events']):
                    if i >= counts.get(task['id'],0):
                        events.append((event['at'],task,i,event))
            counts = {t['id']:len(t['events']) for t in data['tasks']}
            events.sort(key=lambda row:row[0])
            for _,t,i,e in (events[-16:] if initial else events):
                display(t,i,e)
            if initial:
                print('--- Following new tasks and service changes ---')
            initial = False
        except (OSError,ValueError,KeyError):
            if previous != 'offline':
                print('[status] Local service unavailable. Retrying...')
            previous = 'offline'
        if '--once' in sys.argv:
            return
        time.sleep(1)

if __name__=='__main__':
    try:
        follow()
    except KeyboardInterrupt:
        pass
