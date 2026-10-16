#!/usr/bin/env python3
"""Read-only provider connectivity and credential diagnostics. Never creates codes."""
import argparse
import json
import os
import sys
from local_config import ROOT, environment

sys.path.insert(0, str(ROOT / 'engine'))
from smartconvert.providers import ProviderClient, ProviderError, SOURCES


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--provider', choices=['all', *SOURCES], default='all')
    parser.add_argument('--json', action='store_true', help='Print only sanitized diagnostic fields')
    args = parser.parse_args()
    os.environ.update(environment())
    reports = []
    for provider in SOURCES if args.provider == 'all' else [args.provider]:
        client = None
        try:
            client = ProviderClient(provider, os.getenv(provider.upper() + '_ENVIRONMENT', 'sandbox'))
            reports.append(client.check_connection())
        except ProviderError:
            reports.append({'provider': provider, 'status': 'PROVIDER_CONFIGURATION_INVALID', 'live_verified': False})
        finally:
            if client:
                client.close()
    if args.json:
        print(json.dumps(reports, indent=2))
    else:
        for report in reports:
            catalogue = report.get('catalogue', {})
            print(report['provider'] + ': ' + report['status'])
            print('  Catalogue: ' + (str(catalogue['records']) + ' regional entries' if catalogue.get('ok') else catalogue.get('error', 'Not checked')))
            print('  Live bookmaker conversion: not verified by this read-only check')
    return 0 if all(r['status'] == 'AUTHENTICATED_UNVERIFIED' for r in reports) else 1


if __name__ == '__main__':
    raise SystemExit(main())
