"""Documented provider clients. A provider success response is NOT live verification.

No automatic write retry, no browser keys, no bookmaker login, no staking endpoint.
Raw conversion methods are integration building blocks, not installed UI adapters.
"""
import os
import re
import threading
import time
import httpx

SOURCES = {
    'betrelay': ('https://betrelay.com.ng/api/v1', 'BETRELAY_API_KEY', 'X-API-Key'),
    'betloy': ('https://betloy.com/api/v1', 'BETLOY_API_KEY', 'Authorization'),
    'mybetcode': ('https://api.mybetcode.com/api/v1', 'MYBETCODE_API_KEY', 'X-API-Key'),
}
ALIASES = {'football': 'football-com', 'football.com': 'football-com', 'stake.com': 'stake',
           'bettano': 'betano', 'odibet': 'odibets', 'hollywoodbet': 'hollywoodbets',
           'db_bet': 'dbbet', 'fansport': 'fan-sport'}

class ProviderError(ValueError):
    pass

class ProviderClient:
    def __init__(self, provider, environment='sandbox', transport=None):
        if provider not in SOURCES or environment not in {'sandbox', 'live'}:
            raise ProviderError('INVALID_REQUEST')
        self.provider, self.environment = provider, environment
        self.base, self.key_env, self.header = SOURCES[provider]
        self.key = os.getenv(self.key_env, '')
        self.client = httpx.Client(timeout=6, follow_redirects=False, transport=transport)
        self.failures = 0
        self.blocked_until = 0
        self.lock = threading.Lock()

    def close(self):
        self.client.close()

    def request(self, method, endpoint, body=None, params=None, public=False, write=False):
        if not public and not self.key:
            raise ProviderError('PROVIDER_KEY_REQUIRED')
        if write and os.getenv(self.provider.upper() + '_AUTHORIZED', '').lower() != 'true':
            raise ProviderError('PROVIDER_PERMISSION_REQUIRED')
        if self.provider == 'betrelay' and self.key:
            expected = 'br_test_' if self.environment == 'sandbox' else 'br_live_'
            if not self.key.startswith(expected):
                raise ProviderError('PROVIDER_AUTH_FAILED')
        with self.lock:
            if time.monotonic() < self.blocked_until:
                raise ProviderError('PROVIDER_UNAVAILABLE')
        headers = {'Accept': 'application/json', 'User-Agent': 'SmartConvert/1.0'}
        if self.key:
            headers[self.header] = 'Bearer ' + self.key if self.header == 'Authorization' else self.key
        params = dict(params or {})
        if self.provider == 'betloy' and self.environment == 'sandbox':
            params['test'] = 'true'
        try:
            with self.client.stream(method, self.base + '/' + endpoint, headers=headers, json=body, params=params) as response:
                if response.status_code == 429:
                    raise ProviderError('PROVIDER_RATE_LIMITED')
                if response.status_code in {401, 403}:
                    raise ProviderError('PROVIDER_AUTH_FAILED')
                if response.status_code != 200:
                    raise ProviderError('PROVIDER_OUTCOME_UNKNOWN' if write and response.status_code >= 500 else 'PROVIDER_UNAVAILABLE')
                raw = bytearray()
                for chunk in response.iter_bytes():
                    raw.extend(chunk)
                    if len(raw) > 1048576:
                        raise ProviderError('PROVIDER_OUTCOME_UNKNOWN' if write else 'PROVIDER_INVALID_RESPONSE')
                import json
                data = json.loads(raw)
                if not isinstance(data, dict) or data.get('message', 'success') != 'success':
                    raise ProviderError('PROVIDER_INVALID_RESPONSE')
        except httpx.HTTPError:
            self.failure()
            raise ProviderError('PROVIDER_OUTCOME_UNKNOWN' if write else 'PROVIDER_UNAVAILABLE') from None
        except (ValueError, TypeError) as exc:
            if isinstance(exc, ProviderError):
                if str(exc) in {'PROVIDER_UNAVAILABLE', 'PROVIDER_OUTCOME_UNKNOWN'}:
                    self.failure()
                raise
            raise ProviderError('PROVIDER_OUTCOME_UNKNOWN' if write else 'PROVIDER_INVALID_RESPONSE') from None
        with self.lock:
            self.failures = 0
        return data

    def failure(self):
        with self.lock:
            self.failures += 1
            if self.failures >= 3:
                self.blocked_until = time.monotonic() + 15

    def bookmakers(self):
        return self.request('GET', 'bookmakers', public=self.provider != 'betloy')

    def decode(self, code, bookmaker, country='ng'):
        if not isinstance(code, str) or not 1 <= len(code) <= 1000:
            raise ProviderError('INVALID_BOOKING_CODE')
        if self.provider == 'betloy':
            return self.request('POST', 'decode', {'booking_code': code, 'bookie_id': bookmaker})
        if self.provider == 'mybetcode':
            return self.request('GET', 'retrieve', params={'bookie': bookmaker, 'code': code})
        # BetRelay documents conversion and booking, but no normalized source-only decoder.
        raise ProviderError('IMPORT_UNAVAILABLE')

    def convert(self, code, source, destination, country='ng'):
        if self.provider == 'betrelay':
            body = {'code': code, 'from': source, 'to': destination, 'country': country}
        elif self.provider == 'betloy':
            body = {'booking_code': code, 'from_bookie_id': source, 'to_bookie_id': destination}
        else:
            # Its documentation explicitly says cross-bookmaker resolution is not implemented.
            raise ProviderError('EXPORT_UNAVAILABLE')
        return self.request('POST', 'convert', body, write=True)

    def book(self, picks, bookmakers):
        if self.provider != 'betrelay' or not 1 <= len(picks) <= 40 or not 1 <= len(bookmakers) <= 3:
            raise ProviderError('EXPORT_UNAVAILABLE')
        return self.request('POST', 'book', {'picks': picks, 'bookmakers': bookmakers}, write=True)

    def usage(self):
        return self.request('GET', 'usage')

    def catalogue(self):
        payload = self.bookmakers()
        rows = payload.get('data', payload.get('bookmakers'))
        if isinstance(rows, dict):
            rows = rows.get('bookmakers')
        if not isinstance(rows, list) or len(rows) > 2000:
            raise ProviderError('PROVIDER_INVALID_RESPONSE')
        out, seen = [], set()
        for row in rows:
            if not isinstance(row, dict):
                raise ProviderError('PROVIDER_INVALID_RESPONSE')
            name = row.get('name')
            if not isinstance(name, str) or not 1 <= len(name) <= 100:
                raise ProviderError('PROVIDER_INVALID_RESPONSE')
            identifier = ALIASES.get(name.lower(), re.sub(r'[^a-z0-9]+', '-', name.lower()).strip('-'))
            regions = row.get('countries') or [{'code': row.get('region', 'unconfirmed')}]
            for region in regions:
                code = region.get('code') if isinstance(region, dict) else region
                if not isinstance(code, str) or not 1 <= len(code) <= 40:
                    raise ProviderError('PROVIDER_INVALID_RESPONSE')
                if (identifier, code) in seen:
                    continue
                seen.add((identifier, code))
                out.append(dict(id=identifier, name=name, region=code,
                    import_capable=row.get('input_disabled') is False,
                    export_capable=row.get('output_disabled') is False,
                    matching_capable=row.get('matching_capable') is True,
                    market_data_capable=row.get('market_data_capable') is True,
                    readback_capable=row.get('readback_capable') is True))
        return out

def provider_status():
    return [dict(id=p, configured=bool(os.getenv(config[1])),
                 environment=os.getenv(p.upper() + '_ENVIRONMENT', 'sandbox'),
                 authorized=os.getenv(p.upper() + '_AUTHORIZED', '').lower() == 'true',
                 status='AWAITING_LIVE_VERIFICATION' if os.getenv(config[1]) else 'AWAITING_API_KEY')
            for p, config in SOURCES.items()]
