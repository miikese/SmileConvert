#!/usr/bin/env python3
import getpass,os,subprocess
from pathlib import Path
root=Path(__file__).resolve().parent.parent
os.chdir(root)
env=os.environ.copy()
for line in (root/'.env').read_text().splitlines():
 if line and not line.startswith('#') and '=' in line:
  k,v=line.split('=',1);env.setdefault(k,v)
email=input('Owner email: ').strip()
name=input('Display name: ').strip() or 'Owner'
password=getpass.getpass('Owner password (8–72 UTF-8 bytes): ')
if password!=getpass.getpass('Confirm password: '):raise SystemExit('Passwords do not match.')
subprocess.run([str(root/'bin/smartconvert'),'bootstrap','--email',email,'--name',name],input=password+'\n',text=True,env=env,check=True)
