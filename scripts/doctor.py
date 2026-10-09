#!/usr/bin/env python3
"""Read-only prerequisite/configuration/integrity diagnostics; no credentials logged."""
import json,os,re,shutil,socket,sqlite3,subprocess,sys
from pathlib import Path
from urllib.parse import urlparse
from local_config import ROOT,environment

def run():
 env=environment();failed=[]
 def check(label,ok,detail=''):
  print(('PASS' if ok else 'FAIL')+' '+label+(' — '+detail if detail else ''))
  if not ok:failed.append(label)
 go=shutil.which('go');python=shutil.which('python3')
 version=subprocess.check_output([go,'version'],text=True).strip() if go else ''
 match=re.search(r'go(\d+)\.(\d+)',version)
 check('Go 1.26+',bool(match and tuple(map(int,match.groups()))>=(1,26)))
 check('Python 3.12+',sys.version_info>=(3,12))
 check('Virtual environment',(ROOT/'.venv/bin/python').is_file(),'Run scripts/setup-local.sh if missing')
 check('Private environment file',(ROOT/'.env').is_file() and (ROOT/'.env').stat().st_mode&0o077==0)
 check('Engine authentication',len(env.get('ENGINE_SECRET',''))>=32 and 'replace-with' not in env.get('ENGINE_SECRET',''))
 origin=urlparse(env.get('APP_ORIGIN','http://localhost:8090'));engine=urlparse(env.get('ENGINE_URL','http://127.0.0.1:8091'))
 check('Exact application origin',origin.scheme in {'http','https'} and bool(origin.hostname) and not origin.username and origin.path in {'','/'} and not origin.query and not origin.fragment)
 check('Local private engine',engine.scheme=='http' and engine.hostname in {'127.0.0.1','localhost','::1'})
 for label,host,port in [('Go',*env.get('LISTEN_ADDR','127.0.0.1:8090').rsplit(':',1)),('Python',engine.hostname,engine.port or 8091)]:
  try:
   with socket.socket(socket.AF_INET6 if ':' in host else socket.AF_INET) as s:s.bind((host,int(port)))
   print('PASS '+label+' port available')
  except (OSError,ValueError):print('INFO '+label+' port occupied or invalid; startup will refuse to replace its service')
 db=env.get('DATABASE_URL','data/smartconvert.sqlite')
 if db.startswith(('postgres://','postgresql://')):print('NOT TESTED PostgreSQL connection — run the app or isolated PostgreSQL tests')
 elif Path(db).exists():
  try:
   c=sqlite3.connect('file:'+str(Path(db).resolve())+'?mode=ro',uri=True);ok=c.execute('PRAGMA quick_check').fetchone()[0]=='ok';c.close();check('Existing SQLite integrity',ok)
  except sqlite3.Error:check('Existing SQLite integrity',False)
 else:print('INFO Database will be created and migrated on first startup')
 for provider in ('BETRELAY','BETLOY','MYBETCODE'):
  print('INFO '+provider+' API key '+('configured' if env.get(provider+'_API_KEY') else 'missing')+'; live verification required')
 print('INFO Live payments remain disabled; local demo requires no paid provider')
 return 1 if failed else 0
if __name__=='__main__':raise SystemExit(run())
