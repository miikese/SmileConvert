#!/usr/bin/env python3
"""Consistent local SQLite snapshot with integrity validation. Destination must be new."""
import argparse,sqlite3,os
from pathlib import Path
p=argparse.ArgumentParser();p.add_argument('source');p.add_argument('destination');args=p.parse_args()
src=Path(args.source).resolve();dst=Path(args.destination).resolve()
if not src.is_file() or dst.exists():raise SystemExit('Source must exist and destination must be new.')
dst.parent.mkdir(mode=0o700,parents=True,exist_ok=True)
fd=os.open(dst,os.O_CREAT|os.O_EXCL|os.O_WRONLY,0o600);os.close(fd)
with sqlite3.connect('file:'+str(src)+'?mode=ro',uri=True) as source,sqlite3.connect(dst) as destination:
 source.backup(destination)
 if destination.execute('PRAGMA integrity_check').fetchone()[0]!='ok':raise SystemExit('Backup integrity check failed.')
print('SQLite snapshot created and integrity checked.')
