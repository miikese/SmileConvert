#!/usr/bin/env python3
"""Explicit live integration verification; creates only non-staking share codes.

Requires written permission, a reviewed normalized gateway and credentials.
Input code comes from stdin; output evidence contains hashes, never booking codes.
"""
import argparse,hashlib,hmac,json,os,sys
from collections import Counter
from datetime import datetime,timezone
from pathlib import Path
from local_config import ROOT,environment
os.environ.update(environment());sys.path.insert(0,str(ROOT/'engine'))
from smartconvert.authorized import load_adapters,fingerprint
from smartconvert.matching import match
p=argparse.ArgumentParser();p.add_argument('--source',required=True);p.add_argument('--destination',required=True);p.add_argument('--code-stdin',action='store_true',required=True);mode=p.add_mutually_exclusive_group(required=True);mode.add_argument('--authorize-code-generation',action='store_true');mode.add_argument('--matching-only',action='store_true')
a=p.parse_args();adapters=load_adapters()
if a.source not in adapters or a.destination not in adapters:sys.exit('FAIL Reviewed source/destination adapters must be configured.')
source,target=adapters[a.source],adapters[a.destination]
code=sys.stdin.readline().strip()
if not code or code.startswith('DEMO-'):sys.exit('FAIL An actual live booking code is required via stdin.')
try:
 original=source.parse_code(code);chosen=[]
 for selection in original:
  result=match(selection,target.find_candidates(selection))
  if result['decision']!='equivalent' or result['mismatched_fields']:sys.exit('PARTIAL An exact destination slip was not established; no generation attempted.')
  from smartconvert.models import Selection
  chosen.append(Selection.model_validate(result['candidate']))
 operation=hashlib.sha256(os.urandom(32)).hexdigest()
 if a.matching_only:
  for selection in chosen:
   result=match(selection,target.find_candidates(selection))
   if result['decision']!='equivalent' or result['mismatched_fields']:sys.exit('FAIL Destination selections changed before verification.')
 else:
  actual_code=target.generate_code(chosen,operation)
  actual=target.parse_code(actual_code)
  if Counter(map(fingerprint,actual))!=Counter(map(fingerprint,chosen)):sys.exit('FAIL Generated code did not preserve the intended slip.')
 for adapter in (source,target):
  evidence={'adapter':adapter.id,'region':adapter.spec['region'],'configuration_hash':adapter.configuration_hash(),'verified_at':datetime.now(timezone.utc).isoformat(),'verification_passed':True,'readback_verified':adapter is source or not a.matching_only,'import_verified':adapter is source or not a.matching_only,'selection_count':len(original),'source_slip_hash':hashlib.sha256(json.dumps([s.model_dump(mode='json') for s in original],sort_keys=True).encode()).hexdigest(),'generation_verified':adapter is target and not a.matching_only,'matching_verified':adapter is target}
  evidence['signature']=hmac.new(os.environ['ENGINE_SECRET'].encode(),json.dumps(evidence,sort_keys=True,separators=(',',':')).encode(),hashlib.sha256).hexdigest()
  dest=Path(adapter.spec['evidence_file']);dest.parent.mkdir(parents=True,exist_ok=True,mode=0o700)
  # Never replace previous verification evidence implicitly.
  with dest.open('x',encoding='utf-8') as f:os.chmod(dest,0o600);json.dump(evidence,f,indent=2);f.write('\n')
 print('PASS Independently verified '+('live matched selections' if a.matching_only else 'the generated live code by read-back')+'. Private signed evidence saved; restart the engine to load configuration.')
except (ValueError,OSError,KeyError):sys.exit('FAIL Integration could not be independently verified. No live capability enabled. Check private configuration and provider support.')
finally:
 for adapter in adapters.values():adapter.client.close()
