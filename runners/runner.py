"""TaskForge local runner. One JSON request on stdin, one bounded receipt on stdout."""
import hashlib
import json
import os
from pathlib import Path
import re
import stat
import sys
import tempfile

BASE = Path(__file__).resolve().parents[1]
LIMIT = 512 * 1024


class Refused(Exception):
    pass


def require(ok, message):
    if not ok:
        raise Refused(message)


def digest(data):
    return hashlib.sha256(data).hexdigest()


def plain(path):
    info = path.lstat()
    require(not stat.S_ISLNK(info.st_mode) and not (getattr(info, 'st_file_attributes', 0) & 0x400),
            'Links and reparse points are not allowed.')


def target(base, project, name):
    registry = json.loads((base / 'projects.json').read_text(encoding='utf-8-sig'))
    local = base/'.runtime/projects.json'
    if local.exists():
        registry.update(json.loads(local.read_text(encoding='utf-8-sig')))
    require(project in registry and re.fullmatch('[a-z][a-z0-9-]{0,31}', project), 'Unknown project.')
    if registry[project] == 'fixtures/' + project:
        root = base/'fixtures'/project
        plain(root.parent)
    else:
        root = Path(registry[project])
        require(root.is_absolute() and root.is_relative_to(Path('D:/Work')) and
                root != Path('D:/Work') and '..' not in root.parts, 'Unexpected project root.')
        for parent in root.parents:
            plain(parent)
    plain(root)
    parts = name.split('/')
    require(len(name) <= 180 and len(parts) <= 8, 'Invalid path length.')
    current = root
    for part in parts:
        require(re.fullmatch(r'[A-Za-z0-9_-][A-Za-z0-9_ .-]*', part)
                and not part.endswith((' ', '.'))
                and not re.match(r'(?i)^(con|prn|aux|nul|com[0-9]|lpt[0-9])(\.|$)', part),
                'Use a relative file inside this project.')
        current = current / part
        plain(current)
    require(current.suffix.lower() in {'.txt', '.md', '.csv', '.json', '.html', '.css', '.js', '.mjs', '.ts', '.tsx', '.py', '.go'}, 'Unsupported file type.')
    require(current.is_file() and current.stat().st_nlink == 1 and
            current.resolve().is_relative_to(root.resolve()), 'Not a regular project file.')
    return current


def read(path):
    with path.open('rb') as stream:
        data = stream.read(LIMIT + 1)
    require(len(data) <= LIMIT, 'File exceeds 512 KiB.')
    return data


def save_once(path, data):
    path.parent.mkdir(parents=True, exist_ok=True)
    with path.open('xb') as stream:
        stream.write(data)
        stream.flush()
        os.fsync(stream.fileno())
    require(digest(read(path)) == digest(data), 'Snapshot verification failed.')


def perform(req, base=BASE):
    require(isinstance(req, dict) and set(req) == {'v','id','project','path','operation','find','replace','expected'},
            'Invalid request fields.')
    require(req['v'] == 1 and all(isinstance(v, str) for k,v in req.items() if k!='v'), 'Invalid protocol.')
    ident, op = req['id'], req['operation']
    require(re.fullmatch('[a-f0-9]{24}', ident), 'Invalid ID.')
    require(op in ('GetFile','PreviewEdit','EditFile'), 'Unknown operation.')
    path = target(base, req['project'], req['path'])
    data = read(path)
    receipt = dict(v=1, id=ident, operation=op, project=req['project'], before=digest(data))
    store = base / '.runtime'
    if op == 'GetFile':
        require(not (req['find'] or req['replace'] or req['expected']), 'Unexpected file arguments.')
        save_once(store / 'artifacts' / ident, data)
        return dict(receipt, sha256=digest(data), size=len(data))
    old,new=req['find'],req['replace']
    require(0 < len(old) <= 2000 and len(new)<=2000 and old!=new, 'Provide distinct text, up to 2000 characters.')
    if op == 'EditFile':
        require(req['expected'] == digest(data), 'File changed since preview. Request a new edit.')
    text=data.decode('utf-8')
    offset=text.find(old)
    require(offset>=0 and text.find(old,offset+1)==-1, 'Search text must match exactly once.')
    updated=text.replace(old,new,1).encode('utf-8')
    require(len(updated)<=LIMIT,'Edited file would exceed 512 KiB.')
    if op == 'EditFile':
        save_once(store / 'backups' / ident, data)
        with tempfile.NamedTemporaryFile(dir=path.parent, delete=False) as tmp:
            tmp.write(updated)
            tmp.flush()
            os.fsync(tmp.fileno())
        try:
            require(target(base, req['project'], req['path'])==path and read(path)==data,'File changed before write.')
            os.replace(tmp.name,path)
        finally:
            Path(tmp.name).unlink(missing_ok=True)
        require(read(path)==updated, 'Post-write check failed. Inspect the backup.')
    return dict(receipt, sha256=digest(updated), size=len(updated), line=text[:offset].count('\n')+1)


if __name__ == '__main__':
    try:
        result=perform(json.loads(sys.stdin.buffer.read(65537)))
    except Refused as exc:
        result={'error':str(exc)}
    except FileNotFoundError:
        result={'error':'Project file not found.'}
    except (ValueError, TypeError, UnicodeError):
        result={'error':'Invalid request or non-UTF-8 text.'}
    except Exception:
        result={'error':'Runner I/O failure. Inspect local state before retrying.'}
    print(json.dumps(result))
