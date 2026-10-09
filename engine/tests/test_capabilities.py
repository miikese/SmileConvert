import os
from fastapi.testclient import TestClient
import pytest
from pydantic import ValidationError
from smartconvert.app import app
from smartconvert.adapters import adapter, fixtures
from smartconvert.catalogue import BOOKMAKERS
from smartconvert.models import GenerateReply

client = TestClient(app)
headers = {'Authorization': 'Bearer ' + os.environ['ENGINE_SECRET']}
envelope = {'version': '1', 'request_id': 'capabilities', 'batch_id': 'batch'}

def test_investigated_brands_are_not_supported():
    health = client.get('/internal/v1/health', headers=headers).json()['adapters']
    brands = {key for key, _ in BOOKMAKERS}
    for item in health:
        if item['id'] in brands:
            assert item['status'] == 'unavailable'
            assert not any(item[k] for k in ['import_capable', 'export_capable', 'matching_capable'])
    assert brands <= {item['id'] for item in health}
    result = client.post('/internal/v1/preview', headers=headers, json={**envelope,
        'source': 'football-com', 'code': 'XB979957', 'destinations': ['sportybet']})
    assert result.status_code == 422
    assert result.json()['error'] == 'ADAPTER_UNAVAILABLE'

def test_matching_only_destination_produces_no_code():
    preview = client.post('/internal/v1/preview', headers=headers, json={**envelope,
        'source': 'demo-north', 'code': 'DEMO-NORTH-START', 'destinations': ['demo-view']})
    assert preview.status_code == 200
    selections = [item['candidate'] for item in preview.json()['destinations'][0]['items']]
    assert all(item['decision'] == 'equivalent' for item in preview.json()['destinations'][0]['items'])
    result = client.post('/internal/v1/generate', headers=headers, json={**envelope,
        'destination': 'demo-view', 'selections': selections, 'operation_id': 'match-only'})
    assert result.status_code == 200
    data = result.json()
    assert data['status'] == 'matched' and data['is_mock'] and data['verified']
    assert data['code'] == '' and data['selections'] == selections and data['selection_count'] == 3
    with pytest.raises(ValueError, match='EXPORT_UNAVAILABLE'):
        adapter('demo-view').generate_code(fixtures(), 'anything')
    assert client.post('/internal/v1/parse', headers=headers, json={**envelope,
        'source': 'demo-view', 'code': 'any-code'}).json()['error'] == 'IMPORT_UNAVAILABLE'

def test_success_contract_rejects_fake_codes_or_incoherent_matches():
    rows = [s.model_dump(mode='json') for s in fixtures()]
    result = dict(version='1', destination='demo-view', is_mock=True, status='matched',
                  code='', selections=rows, verified=True, selection_count=3)
    assert GenerateReply(**result).status == 'matched'
    for changes in [{'code': 'FAKE-CODE'}, {'selection_count': 2}, {'verified': False},
                    {'status': 'verified'}, {'selections': []}]:
        with pytest.raises(ValidationError):
            GenerateReply(**{**result, **changes})
