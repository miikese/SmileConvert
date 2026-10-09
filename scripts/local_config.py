"""Read local configuration as data, never as shell commands. Never print secrets."""
import os
from pathlib import Path
ROOT=Path(__file__).resolve().parents[1]
def environment():
    env=os.environ.copy()
    path=ROOT/'.env'
    if path.exists():
        for line in path.read_text().splitlines():
            line=line.strip()
            if not line or line.startswith('#') or '=' not in line:continue
            key,value=line.split('=',1)
            if value[:1] in {'"', "'"} and value[-1:]==value[:1]:value=value[1:-1]
            env.setdefault(key.strip(),value.strip())
    return env
