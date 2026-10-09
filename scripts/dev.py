#!/usr/bin/env python3
"""Starts both processes; leaves no orphan engine when Go exits. No DB credentials in Python."""
import os
from pathlib import Path
import signal
import socket
import subprocess
import sys
import time
import urllib.request

ROOT = Path(__file__).resolve().parent.parent
os.chdir(ROOT)
from local_config import environment
env = environment()
if len(env.get('ENGINE_SECRET',''))<32:
 sys.exit('Run ./scripts/setup-dev.sh first: a private ENGINE_SECRET is required.')
runtime=ROOT/'.runtime';runtime.mkdir(mode=0o700,exist_ok=True)
if '--detach' in sys.argv:
 pidfile=runtime/'pid'
 if pidfile.exists():
  try:
   pid=int(pidfile.read_text());command=(Path('/proc')/str(pid)/'cmdline').read_bytes()
   if str(Path(__file__).resolve()).encode() in command:
    response=urllib.request.urlopen(env.get('APP_ORIGIN','http://localhost:8090')+'/readyz',timeout=2)
    if response.status==200:
     print(env.get('APP_ORIGIN','http://localhost:8090')+' (already running)');sys.exit(0)
  except (ValueError,OSError):pass
 log=open(runtime/'dev.log','ab',buffering=0)
 p=subprocess.Popen([str(ROOT/'.venv/bin/python'),str(Path(__file__).resolve())],stdin=subprocess.DEVNULL,stdout=log,stderr=log,start_new_session=True,env=env)
 (runtime/'pid').write_text(str(p.pid))
 for _ in range(60):
  if p.poll() is not None: sys.exit('Startup failed. See .runtime/dev.log.')
  try:
   response=urllib.request.urlopen(env.get('APP_ORIGIN','http://localhost:8090')+'/readyz',timeout=1)
   if response.status==200:
    print(env.get('APP_ORIGIN','http://localhost:8090'));sys.exit(0)
  except Exception: pass
  time.sleep(1)
 sys.exit('Startup readiness timed out. See .runtime/dev.log.')
from urllib.parse import urlparse
engine_url=urlparse(env.get('ENGINE_URL','http://127.0.0.1:8091'))
if engine_url.hostname not in {'127.0.0.1','localhost','::1'}:
 sys.exit('Local launcher requires a loopback ENGINE_URL.')
for host,port in [env.get('LISTEN_ADDR','127.0.0.1:8090').rsplit(':',1),(engine_url.hostname,engine_url.port or 8091)]:
 try:
  with socket.socket(socket.AF_INET6 if ':' in host else socket.AF_INET) as probe:probe.bind((host,int(port)))
 except (OSError,ValueError):sys.exit('Configured SmartConvert port is occupied or invalid. Existing services were preserved.')
subprocess.run(['go','build','-o','bin/smartconvert','./cmd/smartconvert'],env=env,check=True)
engine_env={k:v for k,v in env.items() if k not in {'DATABASE_URL','TEST_PAYMENT_SECRET','POSTGRES_PASSWORD','PAYSTACK_SECRET_KEY','FLUTTERWAVE_SECRET_KEY'}}
server_env={k:v for k,v in env.items() if not k.endswith('_API_KEY') and not k.startswith('SMARTCONVERT_PROVIDER_')}
engine_env['PYTHONPATH']=str(ROOT/'engine')
from urllib.parse import urlparse
engine_url=urlparse(env.get('ENGINE_URL','http://127.0.0.1:8091'))
if engine_url.hostname not in {'127.0.0.1','localhost','::1'}:
 sys.exit('Local launcher requires a loopback ENGINE_URL.')
engine=subprocess.Popen([str(ROOT/'.venv/bin/python'),'-m','uvicorn','smartconvert.app:app','--host',engine_url.hostname,'--port',str(engine_url.port or 8091),'--no-access-log','--limit-concurrency','32'],env=engine_env)
server=None
stopping=False
def stop(*args):
 global stopping
 stopping=True
 for p in (server,engine):
  if p and p.poll() is None:p.terminate()
signal.signal(signal.SIGTERM,stop);signal.signal(signal.SIGINT,stop)
try:
 for _ in range(50):
  if engine.poll() is not None:sys.exit('Engine failed to start.')
  try:
   urllib.request.urlopen(engine_url.geturl()+'/healthz',timeout=1);break
  except Exception:time.sleep(.2)
 else:sys.exit('Engine readiness timed out.')
 server=subprocess.Popen([str(ROOT/'bin/smartconvert')],env=server_env)
 print('SmartConvert: '+env.get('APP_ORIGIN','http://localhost:8090'),flush=True)
 while not stopping:
  if server.poll() is not None or engine.poll() is not None:break
  time.sleep(.5)
finally:
 stop()
 for p in (server,engine):
  if p:
   try:p.wait(timeout=12)
   except subprocess.TimeoutExpired:p.kill();p.wait()
