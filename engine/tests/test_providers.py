import json
import os
from pathlib import Path
import httpx
import pytest
from smartconvert.providers import ProviderClient, ProviderError
from smartconvert.authorized import AuthorizedHTTPAdapter
from smartconvert.adapters import fixtures
from smartconvert.matching import match
from smartconvert.models import Selection


def test_catalogue_separates_regions_and_direction_claims():
    client=ProviderClient('betrelay',transport=httpx.MockTransport(lambda req:httpx.Response(200,json={'message':'success','data':[{'name':'stake','input_disabled':False,'output_disabled':True,'countries':[{'code':'global'},{'code':'global'}]}]})))
    rows=client.catalogue();assert len(rows)==1 and rows[0]['import_capable'] and not rows[0]['export_capable']
    assert not rows[0]['readback_capable'];client.close()


def test_provider_keys_and_permissions_are_required_before_writes(monkeypatch):
    monkeypatch.delenv('BETLOY_API_KEY',raising=False)
    client=ProviderClient('betloy');
    with pytest.raises(ProviderError,match='PROVIDER_KEY_REQUIRED'):client.convert('ABC',1,2)
    client.close();monkeypatch.setenv('BETLOY_API_KEY','private-test-token');monkeypatch.delenv('BETLOY_AUTHORIZED',raising=False)
    client=ProviderClient('betloy')
    with pytest.raises(ProviderError,match='PROVIDER_PERMISSION_REQUIRED'):client.convert('ABC',1,2)
    client.close()


def test_documented_betloy_request_is_server_authenticated_and_sandboxed(monkeypatch):
    monkeypatch.setenv('BETLOY_API_KEY','private-test-token');monkeypatch.setenv('BETLOY_AUTHORIZED','true')
    calls=[]
    def handle(req):
        calls.append(req);assert req.headers['Authorization']=='Bearer private-test-token';assert req.url.params['test']=='true'
        assert json.loads(req.content)=={'booking_code':'ABC','from_bookie_id':1,'to_bookie_id':2}
        return httpx.Response(200,json={'data':{'converted_code':'UNVERIFIED-EXAMPLE'}})
    client=ProviderClient('betloy',transport=httpx.MockTransport(handle));result=client.convert('ABC',1,2)
    assert result['data']['converted_code']=='UNVERIFIED-EXAMPLE' and len(calls)==1
    client.close()


def test_generation_timeout_never_retries_or_leaks_provider_errors(monkeypatch):
    monkeypatch.setenv('BETRELAY_API_KEY','br_test_private');monkeypatch.setenv('BETRELAY_AUTHORIZED','true');calls=[]
    def handle(req):calls.append(req);raise httpx.ReadTimeout('sensitive response',request=req)
    client=ProviderClient('betrelay',transport=httpx.MockTransport(handle))
    with pytest.raises(ProviderError,match='^PROVIDER_OUTCOME_UNKNOWN$'):client.convert('ABC','bet9ja','sportybet')
    assert len(calls)==1;client.close()


def test_provider_rate_limit_redirect_and_bad_json_fail_closed():
    for status,body,error in [(429,b'private upstream text','PROVIDER_RATE_LIMITED'),(302,b'','PROVIDER_UNAVAILABLE'),(200,b'<html>','PROVIDER_INVALID_RESPONSE')]:
        client=ProviderClient('betrelay',transport=httpx.MockTransport(lambda req:httpx.Response(status,content=body)))
        with pytest.raises(ProviderError,match=error):client.bookmakers()
        client.close()


def adapter_spec(tmp_path):
    return dict(id='partner-ng',name='Partner',url='https://gateway.example.test/smartconvert',key_env='SMARTCONVERT_PROVIDER_TEST',environment='live',region='ng',authorization_ref='private-contract-ref',evidence_file=str(tmp_path/'evidence.json'),import_capable=True,matching_capable=True,export_capable=True,markets=['1X2'])


def test_authorized_gateway_rejects_changed_readback(monkeypatch,tmp_path):
    monkeypatch.setenv('SMARTCONVERT_PROVIDER_TEST','private-test-token')
    chosen=fixtures()[0].model_copy(update={'provenance':'partner-ng authorized gateway'})
    def handle(req):
        if req.url.path.endswith('/generate'):return httpx.Response(200,json={'version':'1','is_mock':False,'code':'ACTUAL-PROVIDER-RESPONSE'})
        actual=chosen.model_copy(update={'side':'away'})
        return httpx.Response(200,json={'version':'1','is_mock':False,'selections':[actual.model_dump(mode='json')]})
    a=AuthorizedHTTPAdapter(adapter_spec(tmp_path),transport=httpx.MockTransport(handle))
    with pytest.raises(ProviderError,match='VERIFICATION_FAILED'):a.generate_code([chosen],'operation')
    assert a.health_check()['status']=='unavailable';a.client.close()


def test_authorized_gateway_readback_verifies_every_selection(monkeypatch,tmp_path):
    monkeypatch.setenv('SMARTCONVERT_PROVIDER_TEST','private-test-token')
    chosen=fixtures()[0].model_copy(update={'provenance':'partner-ng authorized gateway'})
    calls=[]
    def handle(req):
        calls.append(req.url.path)
        body={'code':'ACTUAL-PROVIDER-RESPONSE'} if req.url.path.endswith('/generate') else {'selections':[chosen.model_dump(mode='json')]}
        return httpx.Response(200,json={'version':'1','is_mock':False,**body})
    a=AuthorizedHTTPAdapter(adapter_spec(tmp_path),transport=httpx.MockTransport(handle))
    assert a.generate_code([chosen],'operation')=='ACTUAL-PROVIDER-RESPONSE'
    assert calls==['/smartconvert/generate','/smartconvert/parse']
    assert not a.health_check()['export_capable'];a.client.close()


def test_expanded_market_locks_keep_player_team_and_counting_identity():
    source=fixtures()[1]
    for market,subject,statistic in [('correct_score','',''),('team_totals','home',''),('corners','','corners'),('cards','','yellow_cards'),('player','Player identity','shots_on_target')]:
        a=source.model_copy(update={'market':market,'subject':subject,'statistic':statistic,'side':'2-1' if market=='correct_score' else source.side})
        a=Selection.model_validate(a.model_dump())
        assert match(a,[a])['decision']=='equivalent'
        bad=a.model_copy(update={'statistic':'different_statistic'})
        assert match(a,[bad])['decision']=='non_equivalent'
    assert match(source,[source])['confidence_band']=='EXACT'
    assert match(source,[])['confidence_band']=='NOT_FOUND'


def test_one_failed_destination_does_not_interrupt_peers(monkeypatch):
    from fastapi.testclient import TestClient
    from smartconvert.app import app
    from smartconvert.adapters import ADAPTERS, DemoAdapter
    class Broken(DemoAdapter):
        def find_candidates(self,selection):raise ProviderError('PROVIDER_UNAVAILABLE')
    monkeypatch.setitem(ADAPTERS,'demo-west',Broken('demo-west'))
    res=TestClient(app).post('/internal/v1/preview',headers={'Authorization':'Bearer test-secret-for-engine-authentication-123456789'},json={'version':'1','request_id':'request','batch_id':'batch','source':'demo-north','code':'DEMO-NORTH-START','destinations':['demo-south','demo-west']})
    assert res.status_code==200
    rows=res.json()['destinations']
    assert rows[0]['items'][0]['decision']=='equivalent'
    assert rows[1]['error']=='DESTINATION_UNAVAILABLE'
    assert all(item['candidate'] is None for item in rows[1]['items'])


def test_signed_evidence_cannot_certify_untested_generation(monkeypatch,tmp_path):
    import hashlib,hmac
    from datetime import datetime,timezone
    monkeypatch.setenv('SMARTCONVERT_PROVIDER_TEST','private-test-token')
    a=AuthorizedHTTPAdapter(adapter_spec(tmp_path))
    evidence={'adapter':a.id,'region':'ng','configuration_hash':a.configuration_hash(),'verified_at':datetime.now(timezone.utc).isoformat(),'verification_passed':True,'readback_verified':False,'import_verified':False,'generation_verified':False,'matching_verified':True}
    evidence['signature']=hmac.new(os.environ['ENGINE_SECRET'].encode(),json.dumps(evidence,sort_keys=True,separators=(',',':')).encode(),hashlib.sha256).hexdigest()
    Path(a.spec['evidence_file']).write_text(json.dumps(evidence))
    caps=a.health_check();assert caps['status']=='live' and caps['matching_capable'] and not caps['export_capable'] and not caps['import_capable']
    evidence['generation_verified']=True;Path(a.spec['evidence_file']).write_text(json.dumps(evidence))
    assert a.health_check()['status']=='unavailable';a.client.close()
