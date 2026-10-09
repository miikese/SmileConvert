"""Fictitious, deterministic, stateless fixture adapters. Never real bookmaker codes."""
import base64
import hashlib
import hmac
import json
import os
import zlib
from datetime import datetime, timezone
from .models import Selection
from .matching import match

IDS = ['demo-north', 'demo-south', 'demo-west']

def fixtures() -> list[Selection]:
    common = dict(sport='football', competition='Premier League', start=datetime(2030, 11, 12, 18, 0, tzinfo=timezone.utc),
                  provenance='demo-north fixture', period='full_time', line=None, settlement='90min_push_void', odds='1.80')
    return [Selection(**common, id='sel-1', event_id='fixture-1', home='Manchester United FC', away='Arsenal FC', market='1X2', side='home'),
            Selection(**{**common, 'line': '2.5'}, id='sel-2', event_id='fixture-2', home='Chelsea FC', away='Liverpool FC', market='totals', side='over'),
            Selection(**common, id='sel-3', event_id='fixture-3', home='Tottenham Hotspur', away='Everton', market='btts', side='yes')]

class DemoAdapter:
    status = 'mock'
    import_capable = True
    matching_capable = True
    export_capable = True
    def __init__(self, identifier):
        if identifier not in IDS:
            raise ValueError('ADAPTER_UNAVAILABLE')
        self.id = identifier

    def normalize(self, selections):
        return [Selection.model_validate(s) if isinstance(s, dict) else s for s in selections]

    def parse_code(self, code):
        prefix = 'DEMO-' + self.id.removeprefix('demo-').upper() + '-'
        if code == prefix + 'START':
            return fixtures()
        if not code.startswith(prefix):
            raise ValueError('INVALID_BOOKING_CODE')
        try:
            payload, sig = code[len(prefix):].rsplit('.', 1)
            expected = hmac.new(os.environ['ENGINE_SECRET'].encode(), payload.encode(), hashlib.sha256).hexdigest()[:32]
            if not hmac.compare_digest(sig, expected):
                raise ValueError()
            raw = base64.urlsafe_b64decode(payload + '=' * (-len(payload) % 4))
            # Bound decompression; an authenticated code still has a strict output limit.
            dec = zlib.decompressobj()
            decoded = dec.decompress(raw, 65537)
            if len(decoded) > 65536 or dec.unconsumed_tail:
                raise ValueError()
            rows = json.loads(decoded)
            if not 1 <= len(rows) <= 30:
                raise ValueError()
            return self.normalize(rows)
        except Exception as exc:
            raise ValueError('INVALID_BOOKING_CODE') from exc

    def find_candidates(self, selection):
        # The fixtures differ only in deliberate, visible ways.
        target = selection.model_copy(deep=True)
        target.id = self.id + '-' + selection.id
        target.provenance = self.id + ' authorized local fixture'
        if self.id == 'demo-south' and selection.event_id == 'fixture-1':
            target.home = 'Man Utd'
        if self.id == 'demo-south' and selection.event_id == 'fixture-3':
            target.home = 'Tottenham Hotsp'
        if self.id == 'demo-west' and selection.event_id == 'fixture-2':
            target.line = '3.5'  # Meaning lock must reject this, even after user confirmation.
        return [target]

    def generate_code(self, selections, operation_id):
        rows = [s.model_dump(mode='json') for s in selections]
        payload = base64.urlsafe_b64encode(zlib.compress(json.dumps(rows, sort_keys=True, separators=(',', ':')).encode())).decode().rstrip('=')
        sig = hmac.new(os.environ['ENGINE_SECRET'].encode(), payload.encode(), hashlib.sha256).hexdigest()[:32]
        code = 'DEMO-' + self.id.removeprefix('demo-').upper() + '-' + payload + '.' + sig
        # A verified success requires an authoritative round-trip in this mock adapter.
        if [s.model_dump(mode='json') for s in self.parse_code(code)] != rows:
            raise ValueError('VERIFICATION_FAILED')
        return code

    def health_check(self):
        return {'id': self.id, 'name': self.id.replace('-', ' ').title(), 'status': 'mock', 'health': 'healthy',
                'import_capable': self.import_capable, 'export_capable': self.export_capable, 'matching_capable': self.matching_capable,
                'markets': ['1X2', 'double_chance', 'dnb', 'totals', 'btts', 'asian_handicap', 'european_handicap'],
                'region': 'demo', 'note': 'Fictitious local fixture; no bookmaker connection.'}

class DemoViewAdapter(DemoAdapter):
    """Exercises a destination that provides matches but has no booking-code API."""
    import_capable = False
    export_capable = False

    def __init__(self):
        self.id = 'demo-view'

    def parse_code(self, code):
        raise ValueError('IMPORT_UNAVAILABLE')

    def generate_code(self, selections, operation_id):
        raise ValueError('EXPORT_UNAVAILABLE')

    def health_check(self):
        result = super().health_check()
        result['note'] = 'Fictitious matching-only destination. Displays selections; never generates a code.'
        return result

ADAPTERS = {identifier: DemoAdapter(identifier) for identifier in IDS}
ADAPTERS['demo-view'] = DemoViewAdapter()
from .authorized import load_adapters
ADAPTERS.update(load_adapters())

def adapter(identifier):
    if identifier not in ADAPTERS:
        raise ValueError('ADAPTER_UNAVAILABLE')
    a = ADAPTERS[identifier]
    if a.status == 'live' and a.health_check()['status'] != 'live':
        raise ValueError('LIVE_VERIFICATION_REQUIRED')
    return a

def health():
    from .catalogue import unavailable_bookmakers
    return [a.health_check() for a in ADAPTERS.values()] + [b for b in unavailable_bookmakers() if b['id'] not in ADAPTERS]
