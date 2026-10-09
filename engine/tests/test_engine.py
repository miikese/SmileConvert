import os
os.environ.setdefault('ENGINE_SECRET', 'test-secret-for-engine-authentication-123456789')
from datetime import timedelta
import pytest
from fastapi.testclient import TestClient
from smartconvert.app import app
from smartconvert.adapters import fixtures, adapter
from smartconvert.matching import compare, match, normalize

client = TestClient(app)
headers = {'Authorization': 'Bearer ' + os.environ['ENGINE_SECRET']}

def test_auth_and_contract():
    assert client.get('/internal/v1/health').status_code == 401
    assert client.get('/internal/v1/health', headers=headers).json()['version'] == '1'
    assert client.post('/internal/v1/preview', headers=headers, json={'version': '2'}).status_code == 422

@pytest.mark.parametrize('field,value', [('home','Manchester United U21'), ('home','Manchester United Women'),
    ('home','Manchester United B'), ('line','3.5'), ('period','first_half'), ('side','away'),
    ('settlement',None), ('market','european_handicap')])
def test_semantic_lock(field,value):
    a = fixtures()[0]
    if field == 'line':
        a = fixtures()[1]
    b = a.model_copy(update={field:value})
    assert compare(a,b)['decision'] == 'non_equivalent'

def test_dates_and_orientation():
    a = fixtures()[0]
    assert compare(a,a.model_copy(update={'start':a.start+timedelta(days=1)}))['decision']=='non_equivalent'
    assert compare(a,a.model_copy(update={'home':a.away,'away':a.home}))['decision']=='non_equivalent'

def test_alias_and_exact_decimal():
    a=fixtures()[0]
    assert compare(a,a.model_copy(update={'home':'Man Utd'}))['decision']=='equivalent'
    assert normalize('FC Mánchester   United')=='manchester united'
    a=fixtures()[1]
    assert compare(a,a.model_copy(update={'line':'2.50'}))['decision']=='equivalent'

@pytest.mark.parametrize('market,side,line',[('1X2','home',None),('double_chance','home_draw',None),('dnb','away',None),
    ('totals','over','2.5'),('btts','yes',None),('asian_handicap','home','-0.25'),('european_handicap','away','-1')])
def test_markets_round_trip(market,side,line):
    a=fixtures()[0].model_copy(update={'market':market,'side':side,'line':line,'provenance':'demo-south fixture'})
    target=adapter('demo-south')
    code=target.generate_code([a],'test-operation')
    assert code.startswith('DEMO-SOUTH-')
    assert target.parse_code(code)==[a]
    assert target.generate_code([a],'test-operation')==code
    with pytest.raises(ValueError): target.parse_code(code[:-1]+'!')

def test_ambiguity_and_missing():
    a=fixtures()[0]
    assert match(a,[a,a.model_copy(update={'event_id':'different-event'})])['decision']=='review_required'
    assert match(a,[])['decision']=='unavailable'

def test_partial_preview_no_generation():
    req={'version':'1','request_id':'req','batch_id':'batch','source':'demo-north','code':'DEMO-NORTH-START','destinations':['demo-south','demo-west']}
    result=client.post('/internal/v1/preview',headers=headers,json=req)
    assert result.status_code==200
    data=result.json()
    assert 'code' not in str(data['destinations'][0].keys())
    assert data['destinations'][1]['items'][1]['decision']=='non_equivalent'
    assert all(s['candidate'] for s in data['destinations'][0]['items'])
    assert client.post('/internal/v1/preview',headers=headers,json={**req,'code':'invented-real-code'}).status_code==422

def test_shared_contract_and_negative_golden_cases():
    import json
    from pathlib import Path
    root = Path(__file__).resolve().parents[2]
    assert json.loads((root/'contracts/internal-v1.openapi.json').read_text()) == app.openapi()
    assert json.loads((root/'tests/fixtures/canonical-slip.json').read_text()) == [s.model_dump(mode='json') for s in fixtures()]
    for case in json.loads((root/'tests/fixtures/negative-matches.json').read_text()):
        a=fixtures()[0]
        assert compare(a,a.model_copy(update={case['field']:case['value']}))['decision']=='non_equivalent',case['reason']
