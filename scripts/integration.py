#!/usr/bin/env python3
"""Real Go/FastAPI integration against an isolated SQLite or PostgreSQL database."""
import contextlib
import hashlib
import hmac
import json
import os
from pathlib import Path
import secrets
import socket
import subprocess
import tempfile
import time
import uuid
import httpx

ROOT=Path(__file__).resolve().parent.parent

def port():
 with socket.socket() as s:
  s.bind(('127.0.0.1',0));return s.getsockname()[1]

class Services:
 def __enter__(self):
  self.temp=tempfile.TemporaryDirectory(prefix='smartconvert-test-')
  self.go_port,self.engine_port=port(),port()
  self.url=f'http://127.0.0.1:{self.go_port}'
  self.engine_url=f'http://127.0.0.1:{self.engine_port}'
  self.secret=secrets.token_hex(32);self.payment_secret=secrets.token_hex(32)
  self.owner_email='owner-'+uuid.uuid4().hex+'@example.test'
  self.owner_password=secrets.token_urlsafe(24)
  self.env={**os.environ,'DATABASE_URL':os.environ.get('SMARTCONVERT_INTEGRATION_DATABASE',str(Path(self.temp.name)/'test.sqlite')),
   'ENGINE_SECRET':self.secret,'ENGINE_URL':self.engine_url,'APP_ORIGIN':self.url,'LISTEN_ADDR':f'127.0.0.1:{self.go_port}',
   'APP_ENV':'development','TEST_PAYMENTS':'true','TEST_PAYMENT_SECRET':self.payment_secret,'WORKERS':'2'}
  self.log=open(Path(self.temp.name)/'services.log','w+')
  subprocess.run([str(ROOT/'bin/smartconvert'),'bootstrap','--email',self.owner_email,'--name','Test owner'],
   input=self.owner_password+'\n',text=True,env=self.env,stdout=self.log,stderr=self.log,check=True,cwd=ROOT)
  self.engine_env={k:v for k,v in self.env.items() if k not in {'DATABASE_URL','TEST_PAYMENT_SECRET'} and not k.endswith(('_API_KEY','_API_ORIGIN'))}
  self.engine_env['PYTHONPATH']=str(ROOT/'engine')
  self.engine=subprocess.Popen([str(ROOT/'.venv/bin/python'),'-m','uvicorn','smartconvert.app:app','--host','127.0.0.1','--port',str(self.engine_port),'--no-access-log'],cwd=ROOT,env=self.engine_env,stdout=self.log,stderr=self.log)
  self.server=None
  try:
   for _ in range(150):
    try:
     if httpx.get(self.engine_url+'/healthz',timeout=.4).status_code==200:break
    except httpx.HTTPError:pass
    time.sleep(.1)
   else:raise RuntimeError('Engine readiness timed out')
   self.start_go()
   return self
  except BaseException:
   self.log.flush();self.log.seek(0)
   print(self.log.read()[-4000:])
   self.__exit__()
   raise
 def start_go(self):
  self.server=subprocess.Popen([str(ROOT/'bin/smartconvert')],cwd=ROOT,env=self.env,stdout=self.log,stderr=self.log)
  for _ in range(300):
   if self.server.poll() is not None or self.engine.poll() is not None:
    raise RuntimeError('A test service failed to start; inspect isolated test logs.')
   try:
    if httpx.get(self.url+'/readyz',timeout=.4).status_code==200:return
   except httpx.HTTPError:pass
   time.sleep(.1)
  raise RuntimeError('Services readiness timed out')
 def stop_go(self):
  self.server.terminate();self.server.wait(timeout=15)
 def __exit__(self,*args):
  for p in (self.server,self.engine):
   if p and p.poll() is None:
    p.terminate()
    try:p.wait(timeout=15)
    except subprocess.TimeoutExpired:p.kill();p.wait()
  self.log.close();self.temp.cleanup()

def checked(client,method,path,status=200,**kwargs):
 res=client.request(method,path,**kwargs)
 assert res.status_code==status,(method,path,res.status_code,res.text)
 return res.json()

def test_integration():
 with Services() as s:
  client=httpx.Client(base_url=s.url,headers={'Origin':s.url},timeout=20)
  assert httpx.get(s.engine_url+'/internal/v1/health').status_code==401
  public=checked(client,'GET','/api/public');assert public['engine_available'] and not public['checkout_enabled']
  assert next(ad for ad in public['adapters'] if ad['id']=='football-com')['status']=='unavailable'
  email='member-'+uuid.uuid4().hex+'@example.test';password=secrets.token_urlsafe(20)
  auth=checked(client,'POST','/api/register',json={'email':email,'name':'Integration member','password':password,'age_confirmed':True})
  client.headers['X-CSRF-Token']=auth['csrf']
  user=checked(client,'GET','/api/account')['user'];assert user['real_credits']==3
  checked(client,'GET','/api/admin/overview',status=403)
  unsupported=checked(client,'POST','/api/conversions',status=422,json={'source':'football-com','code':'XB979957','destinations':['sportybet']},headers={'Idempotency-Key':uuid.uuid4().hex})
  assert unsupported['error']=='ADAPTER_UNAVAILABLE'
  assert len(checked(client,'GET','/api/conversions'))==0
  input={'source':'demo-north','code':'DEMO-NORTH-START','destinations':['demo-south','demo-west','demo-view']};k=uuid.uuid4().hex
  b=checked(client,'POST','/api/conversions',status=201,json=input,headers={'Idempotency-Key':k})
  same=checked(client,'POST','/api/conversions',json=input,headers={'Idempotency-Key':k});assert same['id']==b['id']
  checked(client,'POST','/api/conversions',status=409,json={**input,'code':'changed'},headers={'Idempotency-Key':k})
  assert b['preview']['destinations'][1]['items'][1]['decision']=='non_equivalent'
  assert b['preview']['destinations'][0]['items'][2]['decision']=='review_required'
  selected={'demo-south':['sel-1','sel-2','sel-3'],'demo-west':['sel-1','sel-3'],'demo-view':['sel-1','sel-2','sel-3']}
  receipt={'preview_version':b['preview_version'],'selected':selected,'reviewed':{},'partial_confirmed':True}
  checked(client,'POST',f"/api/conversions/{b['id']}/confirm",status=422,json=receipt,headers={'Idempotency-Key':uuid.uuid4().hex})
  receipt['reviewed']={'demo-south':['sel-3']}
  unsafe={**receipt,'selected':{**selected,'demo-west':['sel-1','sel-2','sel-3']}}
  rejected=checked(client,'POST',f"/api/conversions/{b['id']}/confirm",status=422,json=unsafe,headers={'Idempotency-Key':uuid.uuid4().hex});assert rejected['error']=='MEANING_LOCK'
  confirmation_key=uuid.uuid4().hex
  checked(client,'POST',f"/api/conversions/{b['id']}/confirm",status=202,json=receipt,headers={'Idempotency-Key':confirmation_key})
  checked(client,'POST',f"/api/conversions/{b['id']}/confirm",json=receipt,headers={'Idempotency-Key':confirmation_key})
  for _ in range(100):
   b=checked(client,'GET',f"/api/conversions/{b['id']}")
   if b['status'] not in {'queued','running'}:break
   time.sleep(.1)
  assert b['status']=='complete',b
  for dest,result in b['results'].items():
   assert result['verified']
   if dest=='demo-view':
    assert result['status']=='matched' and result['code']=='' and len(result['selections'])==3
    continue
   assert result['code'].startswith('DEMO-')
   parsed=httpx.post(s.engine_url+'/internal/v1/parse',headers={'Authorization':'Bearer '+s.secret},json={'version':'1','request_id':'round-trip','batch_id':b['id'],'source':dest,'code':result['code']}).json()
   assert len(parsed['selections'])==len(selected[dest])
  assert checked(client,'GET','/api/account')['user']['real_credits']==3
  assert len(checked(client,'GET','/api/conversions'))==1
  notices=checked(client,'GET','/api/notifications');assert len(notices)>=2
  checked(client,'POST','/api/notifications/read',json={})
  checked(client,'PATCH','/api/settings',json={'name':'Renamed member','theme':'dark','region':'demo'})
  checked(client,'POST','/api/logout',json={})
  auth=checked(client,'POST','/api/login',json={'email':email,'password':password});client.headers['X-CSRF-Token']=auth['csrf']
  assert checked(client,'GET','/api/account')['user']['name']=='Renamed member'
  # Go restart preserves receipts and revokes none of the durable, bounded session records.
  s.stop_go();s.start_go()
  persisted=checked(client,'GET',f"/api/conversions/{b['id']}");assert persisted['results']==b['results']
  other=httpx.Client(base_url=s.url,headers={'Origin':s.url},timeout=20)
  other_auth=checked(other,'POST','/api/register',json={'email':'other-'+uuid.uuid4().hex+'@example.test','name':'Other member','password':password,'age_confirmed':True});other.headers['X-CSRF-Token']=other_auth['csrf']
  checked(other,'GET',f"/api/conversions/{b['id']}",status=404)
  owner=httpx.Client(base_url=s.url,headers={'Origin':s.url},timeout=20)
  owner_auth=checked(owner,'POST','/api/login',json={'email':s.owner_email,'password':s.owner_password});owner.headers['X-CSRF-Token']=owner_auth['csrf']
  overview=checked(owner,'GET','/api/admin/overview');assert len(overview['users'])==3
  checked(owner,'POST','/api/admin/adapters',status=422,json={'id':'football-com','enabled':True,'regions':['NG']})
  plan=checked(owner,'POST','/api/admin/plans',status=201,json={'name':'Integration plan','description':'Test fixture, not a real offering','billing_period':'MONTHLY','duration_days':30,'conversions':20,'ngn_minor':100000,'usd_minor':500})
  checked(owner,'POST','/api/admin/prices/publish',json={'plan_id':plan['id'],'ngn_minor':100000,'usd_minor':500,'enabled':True})
  plans=checked(client,'GET','/api/public')['plans'];assert {p['currency'] for p in plans}=={'NGN','USD'}
  sub=checked(owner,'POST','/api/admin/subscriptions',json={'user_id':user['id'],'plan_id':plan['id'],'currency':'NGN','status':'PENDING'})
  event={'id':'evt-'+uuid.uuid4().hex,'subscription_id':sub['id'],'customer_id':user['id'],'plan_id':plan['id'],'currency':'NGN','amount':100000,'type':'paid','occurred_at':int(time.time())}
  def webhook(e,status=200):
   raw=json.dumps(e,separators=(',',':')).encode();ts=str(int(time.time()));sig=hmac.new(s.payment_secret.encode(),ts.encode()+b'.'+raw,hashlib.sha256).hexdigest()
   return checked(client,'POST','/api/payment/webhook',status=status,content=raw,headers={'X-Test-Signature':f't={ts},v1={sig}'})
  webhook(event);assert webhook(event)['status']=='duplicate'
  webhook({**event,'amount':1},422)
  assert checked(client,'GET','/api/account')['subscriptions'][0]['status']=='ACTIVE'
  webhook({**event,'id':'refund-'+uuid.uuid4().hex,'type':'refunded','occurred_at':event['occurred_at']+1})
  webhook({**event,'id':'old-'+uuid.uuid4().hex,'occurred_at':event['occurred_at']-1})
  assert checked(client,'GET','/api/account')['subscriptions'][0]['status']=='CANCELLED'
  checked(owner,'POST','/api/admin/announcements',json={'title':'Test announcement','body':'In-app delivery confirmed.'})
  assert any(n['title']=='Test announcement' for n in checked(client,'GET','/api/notifications'))
  checked(owner,'POST','/api/admin/adapters',json={'id':'demo-west','enabled':False,'regions':['demo']})
  checked(client,'POST','/api/conversions',status=422,json=input,headers={'Idempotency-Key':uuid.uuid4().hex})
  # An engine outage cannot create a fake preview or debit credits.
  s.engine.terminate();s.engine.wait(timeout=10)
  down=checked(client,'POST','/api/conversions',status=503,json={**input,'destinations':['demo-south']},headers={'Idempotency-Key':uuid.uuid4().hex})
  assert down['error']=='ENGINE_UNAVAILABLE'
  assert checked(client,'GET','/api/account')['user']['real_credits']==3
  client.close();other.close();owner.close()
 print('Integration passed: authenticated Go/Python, semantic lock, reviews, partial exports, round trips, credits, restart, ownership, admin, prices, notifications, signed test events, outage.')

if __name__=='__main__':test_integration()
