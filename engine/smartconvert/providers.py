"""Documented provider clients. A provider success response is NOT live verification.

No automatic write retry, no browser keys, no bookmaker login, no staking endpoint.
Raw conversion methods are integration building blocks, not installed UI adapters.
"""
import os
import re
import threading
import time
from concurrent.futures import ThreadPoolExecutor
from datetime import datetime, timezone
from urllib.parse import urlsplit
import httpx

SOURCES = {
    'betrelay': ('https://betrelay.com.ng/api/v1', 'BETRELAY_API_KEY', 'X-API-Key'),
    'betloy': ('https://betloy.com/api/v1', 'BETLOY_API_KEY', 'Authorization'),
    'mybetcode': ('https://api.mybetcode.com/api/v1', 'MYBETCODE_API_KEY', 'X-API-Key'),
}
ALIASES = {'football': 'football-com', 'football.com': 'football-com', 'stake.com': 'stake',
           'bettano': 'betano', 'odibet': 'odibets', 'hollywoodbet': 'hollywoodbets',
           'db_bet': 'dbbet', 'fansport': 'fan-sport'}
QUOTA_FIELDS = {'daily_limit', 'daily_remaining', 'monthly_limit', 'monthly_remaining',
                'per_minute_limit', 'minute_remaining', 'credits_remaining', 'remaining', 'used', 'limit'}

def valid_origin(value):
    try:
        if not isinstance(value, str) or any(ord(c) <= 32 or ord(c) >= 127 for c in value) or '\\' in value:
            return False
        parsed = urlsplit(value)
        _ = parsed.port  # Reject invalid/out-of-range port numbers.
        return (bool(parsed.hostname) and not parsed.username and not parsed.password
                and not parsed.query and not parsed.fragment and parsed.path in {'', '/'}
                and (parsed.scheme == 'https' or parsed.scheme == 'http'
                     and parsed.hostname in {'localhost', '127.0.0.1', '::1'}))
    except ValueError:
        return False

class ProviderError(ValueError):
    pass

class ProviderClient:
    def __init__(self, provider, environment='sandbox', transport=None):
        if provider not in SOURCES or environment not in {'sandbox', 'live'}:
            raise ProviderError('INVALID_REQUEST')
        self.provider, self.environment = provider, environment
        self.base, self.key_env, self.header = SOURCES[provider]
        self.key = os.getenv(self.key_env, '')
        self.origin = os.getenv(provider.upper() + '_API_ORIGIN', '').rstrip('/')
        if self.origin and not valid_origin(self.origin):
            raise ProviderError('PROVIDER_CONFIGURATION_INVALID')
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
        configured_environment = os.getenv(self.provider.upper() + '_ENVIRONMENT')
        if not public and configured_environment and configured_environment != self.environment:
            raise ProviderError('PROVIDER_CONFIGURATION_INVALID')
        if self.provider == 'betrelay' and self.key and not public:
            expected = 'br_test_' if self.environment == 'sandbox' else 'br_live_'
            if not self.key.startswith(expected):
                raise ProviderError('PROVIDER_AUTH_FAILED')
        with self.lock:
            if time.monotonic() < self.blocked_until:
                raise ProviderError('PROVIDER_UNAVAILABLE')
        headers = {'Accept': 'application/json', 'User-Agent': 'SmartConvert/1.0'}
        if self.key and not public:
            headers[self.header] = 'Bearer ' + self.key if self.header == 'Authorization' else self.key
        if self.origin:
            headers['Origin'] = self.origin
        params = dict(params or {})
        if self.provider == 'betloy' and self.environment == 'sandbox':
            params['test'] = 'true'
        try:
            with self.client.stream(method, self.base + '/' + endpoint, headers=headers, json=body, params=params) as response:
                if response.status_code == 429:
                    raise ProviderError('PROVIDER_RATE_LIMITED')
                if response.status_code in {401, 403}:
                    raise ProviderError('PROVIDER_AUTH_FAILED')
                if response.status_code == 402:
                    raise ProviderError('PROVIDER_QUOTA_EXHAUSTED')
                if response.status_code in {400, 422}:
                    raise ProviderError('PROVIDER_REQUEST_REJECTED')
                if response.status_code == 404:
                    raise ProviderError('PROVIDER_ENDPOINT_UNAVAILABLE')
                if response.status_code != 200:
                    raise ProviderError('PROVIDER_OUTCOME_UNKNOWN' if write else 'PROVIDER_UNAVAILABLE')
                raw = bytearray()
                for chunk in response.iter_bytes():
                    raw.extend(chunk)
                    if len(raw) > 1048576:
                        raise ProviderError('PROVIDER_OUTCOME_UNKNOWN' if write else 'PROVIDER_INVALID_RESPONSE')
                import json
                data = json.loads(raw)
                if not isinstance(data, dict):
                    raise ProviderError('PROVIDER_OUTCOME_UNKNOWN' if write else 'PROVIDER_INVALID_RESPONSE')
                if data.get('success') is False or data.get('error'):
                    raise ProviderError('PROVIDER_REQUEST_REJECTED')
                # Betloy documents success:true with message:"Conversion successful".
                # Human-readable text is never the success discriminator for that envelope.
                if 'success' in data and data['success'] is not True:
                    raise ProviderError('PROVIDER_OUTCOME_UNKNOWN' if write else 'PROVIDER_INVALID_RESPONSE')
                if data.get('success') is not True and data.get('message', 'success') != 'success':
                    raise ProviderError('PROVIDER_OUTCOME_UNKNOWN' if write else 'PROVIDER_INVALID_RESPONSE')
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

    def check_connection(self):
        """Read-only diagnostics. Never converts, books, activates, or returns raw data."""
        def catalogue_check():
            try:
                return {'ok': True, 'records': len(self.catalogue()), 'error': ''}
            except ProviderError as exc:
                return {'ok': False, 'records': 0, 'error': str(exc)}

        def authentication_check():
            if not self.key:
                return {'ok': False, 'error': 'PROVIDER_KEY_REQUIRED'}, {}
            try:
                data = self.usage().get('data', {})
                if not isinstance(data, dict):
                    raise ProviderError('PROVIDER_INVALID_RESPONSE')
                quota = {k: v for k, v in data.items() if k in QUOTA_FIELDS
                         and type(v) is int and 0 <= v <= 9007199254740991}
                return {'ok': True, 'error': ''}, quota
            except ProviderError as exc:
                return {'ok': False, 'error': str(exc)}, {}

        # Run reads together to avoid stacking their timeouts.
        with ThreadPoolExecutor(max_workers=2) as pool:
            catalogue_future = pool.submit(catalogue_check)
            authentication, usage = authentication_check()
            catalogue = catalogue_future.result()
        status = ('AWAITING_API_KEY' if not self.key else
                  'AUTHENTICATED_UNVERIFIED' if authentication['ok'] and catalogue['ok'] else
                  authentication['error'] or catalogue['error'])
        return {'version': '1', 'provider': self.provider, 'environment': self.environment,
                'checked_at': datetime.now(timezone.utc).isoformat(), 'configured': bool(self.key),
                'authorized': os.getenv(self.provider.upper() + '_AUTHORIZED', '').lower() == 'true',
                'live_verified': False, 'status': status, 'catalogue': catalogue,
                'authentication': authentication, 'usage': usage}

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
                if len(out) > 10000:
                    raise ProviderError('PROVIDER_INVALID_RESPONSE')
        return out

def provider_status():
    return [dict(id=p, configured=bool(os.getenv(config[1])),
                 environment=os.getenv(p.upper() + '_ENVIRONMENT', 'sandbox'),
                 authorized=os.getenv(p.upper() + '_AUTHORIZED', '').lower() == 'true',
                 status='AWAITING_LIVE_VERIFICATION' if os.getenv(config[1]) else 'AWAITING_API_KEY')
            for p, config in SOURCES.items()]
