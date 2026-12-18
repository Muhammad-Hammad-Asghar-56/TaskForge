"""Open the local pilot using its private session."""
import os, subprocess, time, re, webbrowser, sys, json
from pathlib import Path
from urllib.request import Request, urlopen

root = Path(__file__).resolve().parent
runtime = root/'.runtime'
codex = Path(os.environ['LOCALAPPDATA'])/'Programs/OpenAI/Codex/bin'
os.environ['PATH'] = os.pathsep.join([str(Path(sys.executable).parent),str(codex),os.environ['PATH']])
runtime.mkdir(exist_ok=True)
base = 'http://127.0.0.1:8792/'

def session():
    try:
        url = (runtime/'session').read_text().strip()
        if not re.fullmatch(re.escape(base)+r'#[a-f0-9]{64}',url):
            return
        req = Request(base+'api/tasks',headers={'Authorization':'Bearer '+url.split('#')[1]})
        with urlopen(req,timeout=2) as response:
            if 'projects' in json.load(response):
                return url
    except (OSError, ValueError):
        return

url = session()
if not url:
    with (runtime/'launcher.log').open('ab') as log:
        child = subprocess.Popen([root/'bin/taskforge.exe'],cwd=root,env=dict(os.environ,V2_PORT='8792'),
            creationflags=subprocess.CREATE_NO_WINDOW,stdin=subprocess.DEVNULL,stdout=log,stderr=log)
    for _ in range(60):
        time.sleep(.2)
        url = session()
        if url or child.poll() is not None:
            break
if not url:
    sys.exit('TaskForge unavailable. Check .runtime/launcher.log and port 8792.')
if '--check' in sys.argv:
    print('TaskForge authenticated and ready')
elif not webbrowser.open(url):
    sys.exit('Unable to open default browser.')
