import importlib.util
import json
from pathlib import Path
import httpx
import pytest
from fastapi.testclient import TestClient
from smartconvert.providers import ProviderClient, ProviderError


def test_betloy_accepts_its_documented_success_envelope(monkeypatch):
    monkeypatch.setenv('BETLOY_API_KEY', 'private-provider-fixture')
    monkeypatch.setenv('BETLOY_AUTHORIZED', 'true')
    monkeypatch.delenv('BETLOY_ENVIRONMENT', raising=False)
    client = ProviderClient('betloy', transport=httpx.MockTransport(lambda req: httpx.Response(200, json={
        'success': True, 'message': 'Conversion successful', 'data': {'converted_code': 'UNVERIFIED-FIXTURE'}})))
    try:
        assert client.convert('FIXTURE', 1, 2)['success'] is True
    finally:
        client.close()


@pytest.mark.parametrize('body', [{'success': False}, {'success': False, 'message': 'success'}, {'error': 'private provider details'}])
def test_negative_envelopes_are_not_success(body):
    client = ProviderClient('mybetcode', transport=httpx.MockTransport(lambda req: httpx.Response(200, json=body)))
    try:
        with pytest.raises(ProviderError, match='^PROVIDER_REQUEST_REJECTED$'):
            client.bookmakers()
    finally:
        client.close()


@pytest.mark.parametrize('status,error', [(401, 'PROVIDER_AUTH_FAILED'), (403, 'PROVIDER_AUTH_FAILED'),
    (402, 'PROVIDER_QUOTA_EXHAUSTED'), (429, 'PROVIDER_RATE_LIMITED'), (404, 'PROVIDER_ENDPOINT_UNAVAILABLE'),
    (422, 'PROVIDER_REQUEST_REJECTED'), (503, 'PROVIDER_UNAVAILABLE')])
def test_connection_reports_sanitized_authentication_errors(monkeypatch, status, error):
    monkeypatch.setenv('MYBETCODE_API_KEY', 'private-provider-fixture')
    monkeypatch.delenv('MYBETCODE_ENVIRONMENT', raising=False)
    paths = []
    def handle(req):
        paths.append(req.url.path)
        if req.url.path.endswith('/bookmakers'):
            assert 'X-API-Key' not in req.headers
            return httpx.Response(200, json={'message': 'success', 'data': [{'name': 'sportybet', 'countries': [{'code': 'ng'}]}]})
        return httpx.Response(status, json={'message': 'private-provider-fixture and private account details'})
    client = ProviderClient('mybetcode', transport=httpx.MockTransport(handle))
    try:
        report = client.check_connection()
        assert report['status'] == error and report['catalogue']['ok']
        assert report['authentication'] == {'ok': False, 'error': error}
        assert not report['usage'] and not report['live_verified']
        assert 'private-provider-fixture' not in json.dumps(report)
        assert sorted(paths) == ['/api/v1/bookmakers', '/api/v1/usage']
    finally:
        client.close()


def test_successful_check_only_exposes_whitelisted_quota_and_never_verifies_a_bookmaker(monkeypatch):
    monkeypatch.setenv('BETRELAY_API_KEY', 'br_test_private-fixture')
    monkeypatch.setenv('BETRELAY_API_ORIGIN', 'http://localhost:8090')
    monkeypatch.delenv('BETRELAY_ENVIRONMENT', raising=False)
    calls = []
    def handle(req):
        calls.append(req)
        assert req.method == 'GET' and req.headers['Origin'] == 'http://localhost:8090'
        if req.url.path.endswith('/bookmakers'):
            assert 'X-API-Key' not in req.headers
            return httpx.Response(200, json={'data': [{'name': 'football', 'countries': [{'code': 'ng'}]}]})
        assert req.headers['X-API-Key'] == 'br_test_private-fixture'
        return httpx.Response(200, json={'data': {'daily_remaining': 7, 'monthly_limit': 100, 'key': 'private-provider-fixture',
            'email': 'private@example.test', 'remaining': True, 'limit': -1, 'used': '22'}})
    client = ProviderClient('betrelay', transport=httpx.MockTransport(handle))
    try:
        report = client.check_connection()
        assert report['status'] == 'AUTHENTICATED_UNVERIFIED'
        assert report['usage'] == {'daily_remaining': 7, 'monthly_limit': 100}
        assert not report['live_verified'] and report['catalogue']['records'] == 1
        assert len(calls) == 2 and 'private' not in json.dumps(report)
    finally:
        client.close()


def test_missing_key_does_not_issue_authenticated_or_write_requests(monkeypatch):
    monkeypatch.delenv('BETLOY_API_KEY', raising=False)
    client = ProviderClient('betloy', transport=httpx.MockTransport(lambda req: pytest.fail('Unexpected network request')))
    try:
        report = client.check_connection()
        assert report['status'] == 'AWAITING_API_KEY' and not report['configured']
        assert report['authentication']['error'] == 'PROVIDER_KEY_REQUIRED'
        assert report['catalogue']['error'] == 'PROVIDER_KEY_REQUIRED'
    finally:
        client.close()


def test_environment_mismatch_blocks_private_key_before_network(monkeypatch):
    monkeypatch.setenv('MYBETCODE_API_KEY', 'private-provider-fixture')
    monkeypatch.setenv('MYBETCODE_ENVIRONMENT', 'live')
    client = ProviderClient('mybetcode', 'sandbox', transport=httpx.MockTransport(lambda req: pytest.fail('Key sent in wrong environment')))
    try:
        with pytest.raises(ProviderError, match='^PROVIDER_CONFIGURATION_INVALID$'):
            client.usage()
    finally:
        client.close()


@pytest.mark.parametrize('origin', ['http://remote.example', 'https://user:password@example.test', 'https://example.test/path', 'https://example.test/?token=private', 'https://example.test:bad', 'https://example.test\nX-Test: invalid'])
def test_invalid_origin_is_rejected(monkeypatch, origin):
    monkeypatch.setenv('BETRELAY_API_ORIGIN', origin)
    with pytest.raises(ProviderError, match='^PROVIDER_CONFIGURATION_INVALID$'):
        ProviderClient('betrelay')


@pytest.mark.parametrize('body', [b'not JSON', b'[]', b'{"success":"true"}'])
def test_malformed_write_response_is_unknown_and_never_retried(monkeypatch, body):
    monkeypatch.setenv('BETLOY_API_KEY', 'private-provider-fixture')
    monkeypatch.setenv('BETLOY_AUTHORIZED', 'true')
    monkeypatch.delenv('BETLOY_ENVIRONMENT', raising=False)
    calls = []
    def handle(req):
        calls.append(req)
        return httpx.Response(200, content=body)
    client = ProviderClient('betloy', transport=httpx.MockTransport(handle))
    try:
        with pytest.raises(ProviderError, match='^PROVIDER_OUTCOME_UNKNOWN$'):
            client.convert('FIXTURE', 1, 2)
        assert len(calls) == 1
    finally:
        client.close()


def test_private_engine_authenticates_checks_and_returns_only_sanitized_report(monkeypatch):
    from smartconvert.app import app
    from datetime import datetime, timezone
    monkeypatch.setattr(ProviderClient, 'check_connection', lambda self: {'version': '1', 'provider': self.provider,
        'environment': self.environment, 'checked_at': datetime.now(timezone.utc).isoformat(), 'configured': False,
        'authorized': False, 'live_verified': False, 'status': 'AWAITING_API_KEY',
        'catalogue': {'ok': False, 'error': 'PROVIDER_KEY_REQUIRED'},
        'authentication': {'ok': False, 'error': 'PROVIDER_KEY_REQUIRED'}, 'usage': {}})
    client = TestClient(app)
    data = {'provider': 'betrelay', 'environment': 'sandbox'}
    assert client.post('/internal/v1/providers/check', json=data).status_code == 401
    response = client.post('/internal/v1/providers/check', headers={'Authorization': 'Bearer test-secret-for-engine-authentication-123456789'}, json=data)
    assert response.status_code == 200 and response.json()['live_verified'] is False


def test_private_configuration_preserves_app_values_and_permissions(tmp_path):
    path = Path(__file__).resolve().parents[2] / 'scripts/configure-provider.py'
    spec = importlib.util.spec_from_file_location('configure_provider', path)
    module = importlib.util.module_from_spec(spec);spec.loader.exec_module(module)
    env = tmp_path / '.env'
    env.write_text('ENGINE_SECRET=keep-private\nBETLOY_API_KEY =old-fixture\nBETLOY_AUTHORIZED=false\n')
    module.save_configuration(env, 'betloy', 'sandbox', 'new-private-fixture', 'http://localhost:8090')
    assert env.stat().st_mode & 0o077 == 0
    assert env.read_text().count('BETLOY_API_KEY=') == 1
    assert 'ENGINE_SECRET=keep-private\n' in env.read_text() and 'BETLOY_AUTHORIZED=false\n' in env.read_text()
    prior = env.read_bytes()
    with pytest.raises(ValueError):
        module.save_configuration(env, 'betrelay', 'live', 'br_test_wrong-mode')
    assert env.read_bytes() == prior and list(tmp_path.iterdir()) == [env]
