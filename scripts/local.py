#!/usr/bin/env python3
import os,signal,subprocess,sys,time
from pathlib import Path
from local_config import ROOT,environment

def stop():
 path=ROOT/'.runtime/pid'
 if not path.exists():raise SystemExit('No managed SmartConvert launcher PID found.')
 try:
  pid=int(path.read_text());cmd=(Path('/proc')/str(pid)/'cmdline').read_bytes().split(b'\0')
 except (ValueError,OSError):raise SystemExit('Managed launcher is absent; no process changed.')
 if str(ROOT/'scripts/dev.py').encode() not in cmd:raise SystemExit('PID does not belong to this SmartConvert launcher; no process changed.')
 os.kill(pid,signal.SIGTERM)
 for _ in range(150):
  if not (Path('/proc')/str(pid)).exists():path.unlink(missing_ok=True);return
  time.sleep(.1)
 raise SystemExit('Shutdown is still pending. No unrelated process was terminated.')
if __name__=='__main__':
 os.chdir(ROOT);args=sys.argv[1:]
 if args==['--stop']:stop();print('SmartConvert stopped.')
 else:
  if '--restart' in args:stop();args.remove('--restart')
  if any(a!='--detach' for a in args):raise SystemExit('Usage: run-local.sh [--detach | --stop | --restart --detach]')
  subprocess.run([str(ROOT/'.venv/bin/python'),str(ROOT/'scripts/dev.py'),*args],env=environment(),check=True)
