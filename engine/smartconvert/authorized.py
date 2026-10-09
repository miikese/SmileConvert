"""Optional authorized normalized HTTP adapters, independently verified by read-back.

This is SmartConvert's gateway contract, not an undocumented bookmaker API.
Operators supply a reviewed gateway and written permission; raw provider responses
must be normalized without inventing event IDs or settlement rules.
"""
import hashlib
import hmac
import json
import os
import re
from collections import Counter
from datetime import datetime, timezone
from decimal import Decimal
from pathlib import Path
from urllib.parse import urlparse
import httpx
from .models import Selection
from .matching import normalize, match
from .providers import ProviderError


def fingerprint(s):
    return (s.sport, normalize(s.competition), normalize(s.home), normalize(s.away), s.start,
            s.event_id, s.period, s.market, s.side, Decimal(s.line) if s.line is not None else None,
            s.settlement, s.subject, s.statistic)

class AuthorizedHTTPAdapter:
    status = 'live'
    def __init__(self, spec, transport=None):
        self.spec, self.id = spec, spec['id']
        u = urlparse(spec['url'])
        if spec.get('environment') != 'live' or not re.fullmatch(r'[a-z0-9][a-z0-9-]{1,79}', self.id) or u.scheme != 'https' or not u.hostname or u.username or u.query or u.fragment:
            raise ValueError('INVALID_ADAPTER_CONFIGURATION')
        key_env = spec['key_env']
        if not re.fullmatch(r'SMARTCONVERT_PROVIDER_[A-Z0-9_]+', key_env):
            raise ValueError('INVALID_ADAPTER_CONFIGURATION')
        self.key = os.getenv(key_env, '')
        self.url = spec['url'].rstrip('/')
        self.import_capable = bool(spec.get('import_capable'))
        self.matching_capable = bool(spec.get('matching_capable'))
        self.export_capable = bool(spec.get('export_capable'))
        self.client = httpx.Client(timeout=5, follow_redirects=False, transport=transport)

    def accepted_evidence(self):
        if not self.key or not self.spec.get('authorization_ref'):
            return {}
        try:
            raw = Path(self.spec['evidence_file']).read_bytes()
            if len(raw) > 65536:
                return {}
            evidence = json.loads(raw)
            signature = evidence.pop('signature')
            expected = hmac.new(os.environ['ENGINE_SECRET'].encode(), json.dumps(evidence, sort_keys=True, separators=(',', ':')).encode(), hashlib.sha256).hexdigest()
            age = (datetime.now(timezone.utc) - datetime.fromisoformat(evidence['verified_at'])).total_seconds()
            valid = (hmac.compare_digest(signature, expected) and 0 <= age <= 604800 and
                    evidence['adapter'] == self.id and evidence['region'] == self.spec['region'] and
                    evidence['configuration_hash'] == self.configuration_hash() and evidence['verification_passed'] is True)
            return evidence if valid else {}
        except (OSError, ValueError, KeyError, TypeError):
            return {}

    def evidence_valid(self):
        return bool(self.accepted_evidence())

    def configuration_hash(self):
        return hashlib.sha256(json.dumps({k: v for k, v in self.spec.items() if k != 'evidence_file'}, sort_keys=True).encode()).hexdigest()

    def call(self, path, payload, write=False):
        if not self.key or not self.spec.get('authorization_ref'):
            raise ProviderError('PROVIDER_PERMISSION_REQUIRED')
        try:
            with self.client.stream('POST', self.url + '/' + path, headers={'Authorization': 'Bearer ' + self.key}, json={'version': '1', 'bookmaker': self.id, 'region': self.spec['region'], **payload}) as res:
                if res.status_code != 200:
                    raise ProviderError('PROVIDER_OUTCOME_UNKNOWN' if write and res.status_code >= 500 else 'PROVIDER_UNAVAILABLE')
                raw = bytearray()
                for chunk in res.iter_bytes():
                    raw.extend(chunk)
                    if len(raw) > 262144:
                        raise ProviderError('PROVIDER_OUTCOME_UNKNOWN' if write else 'PROVIDER_INVALID_RESPONSE')
                data = json.loads(raw)
                if not isinstance(data, dict) or data.get('version') != '1' or data.get('is_mock') is not False:
                    raise ProviderError('PROVIDER_INVALID_RESPONSE')
                return data
        except httpx.HTTPError:
            raise ProviderError('PROVIDER_OUTCOME_UNKNOWN' if write else 'PROVIDER_UNAVAILABLE') from None
        except (TypeError, json.JSONDecodeError):
            raise ProviderError('PROVIDER_OUTCOME_UNKNOWN' if write else 'PROVIDER_INVALID_RESPONSE') from None

    def normalize(self, rows):
        if not isinstance(rows, list) or not 1 <= len(rows) <= 30:
            raise ProviderError('PROVIDER_INVALID_RESPONSE')
        out = [Selection.model_validate(s) for s in rows]
        if any(not s.settlement or not s.provenance.startswith(self.id) for s in out) or len({s.id for s in out}) != len(out):
            raise ProviderError('PROVIDER_INVALID_RESPONSE')
        return out

    def parse_code(self, code):
        if not self.import_capable:
            raise ProviderError('IMPORT_UNAVAILABLE')
        return self.normalize(self.call('parse', {'code': code}).get('selections'))

    def find_candidates(self, selection):
        if not self.matching_capable:
            raise ProviderError('ADAPTER_UNAVAILABLE')
        rows = self.call('candidates', {'selection': selection.model_dump(mode='json')}).get('selections')
        return [] if rows == [] else self.normalize(rows)

    def generate_code(self, selections, operation_id):
        if not self.export_capable or not self.import_capable:
            raise ProviderError('EXPORT_UNAVAILABLE')
        data = self.call('generate', {'selections': [s.model_dump(mode='json') for s in selections], 'operation_id': operation_id}, write=True)
        code = data.get('code')
        if not isinstance(code, str) or not 1 <= len(code) <= 16000 or code.startswith('DEMO-'):
            raise ProviderError('PROVIDER_OUTCOME_UNKNOWN')
        try:
            actual = self.parse_code(code)
        except ValueError:
            raise ProviderError('PROVIDER_OUTCOME_UNKNOWN') from None
        if Counter(map(fingerprint, actual)) != Counter(map(fingerprint, selections)):
            raise ProviderError('VERIFICATION_FAILED')
        return code

    def health_check(self):
        evidence = self.accepted_evidence()
        verified = bool(evidence)
        return dict(id=self.id, name=self.spec.get('name', self.id), region=self.spec['region'],
                    status='live' if verified else 'unavailable', health='healthy' if verified else 'unavailable',
                    import_capable=self.import_capable and verified and evidence.get('import_verified') is True,
                    export_capable=self.export_capable and self.import_capable and verified and evidence.get('generation_verified') is True and evidence.get('readback_verified') is True,
                    matching_capable=self.matching_capable and verified and evidence.get('matching_verified') is True, markets=self.spec.get('markets', []),
                    note='Authorized adapter; recent signed read-back evidence.' if verified else 'Authorization, credentials and recent live verification required.')


def load_adapters():
    path = os.getenv('SMARTCONVERT_ADAPTERS_FILE')
    if not path:
        return {}
    raw = Path(path).read_bytes()
    if len(raw) > 131072:
        raise ValueError('INVALID_ADAPTER_CONFIGURATION')
    specs = json.loads(raw)
    if not isinstance(specs, list) or len(specs) > 64:
        raise ValueError('INVALID_ADAPTER_CONFIGURATION')
    adapters = {}
    for spec in specs:
        a = AuthorizedHTTPAdapter(spec)
        if a.id in adapters or a.id.startswith('demo-'):
            raise ValueError('INVALID_ADAPTER_CONFIGURATION')
        adapters[a.id] = a
    return adapters
