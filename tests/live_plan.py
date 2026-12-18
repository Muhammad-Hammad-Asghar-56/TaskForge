"""Opt-in test. Sends one fixture prompt to the configured OpenAI provider."""
from pathlib import Path
from urllib.request import Request,urlopen
import json,time
root=Path(__file__).resolve().parents[1]
url,token=(root/'.runtime/session').read_text().split('#')
def api(path='',data=None):
    r=Request(url+'api/tasks'+path,json.dumps(data).encode() if data is not None else None,{'Authorization':'Bearer '+token,'Content-Type':'application/json'})
    with urlopen(r,timeout=5) as response:
        return json.load(response)
store=api()
print(store['slack'],store['provider'],sorted(store['projects']))
file=root/'fixtures/alpha/brief.txt'
original=file.read_bytes()
t=api('',dict(project='alpha',operation='Plan',prompt='In brief.txt replace the exact text "Review design" with "Review final design".'))
for _ in range(115):
    time.sleep(1)
    item=next(x for x in api()['tasks'] if x['id']==t['id'])
    if item['state'] not in ('queued','running'):
        break
print(item['state'],item['error'])
assert item['state']=='review'
api('/'+item['id']+'/cancel',{})
assert item['find']=='Review design' and item['replace']=='Review final design'
assert original==file.read_bytes()
print('PASS live AI edit preview, cancellation and unchanged source')
