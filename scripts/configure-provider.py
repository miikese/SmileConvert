#!/usr/bin/env python3
"""Configure an account-issued API key privately; never creates provider accounts."""
import argparse
import getpass
import os
from pathlib import Path
import sys
import tempfile

ROOT = Path(__file__).resolve().parents[1]
sys.path.insert(0, str(ROOT / 'engine'))
from smartconvert.providers import SOURCES, valid_origin


def save_configuration(path, provider, environment, key, origin=''):
    if provider not in SOURCES or environment not in {'sandbox', 'live'}:
        raise ValueError('Choose an installed provider and sandbox or live.')
    if not 8 <= len(key) <= 4096 or any(ord(c) < 33 or ord(c) > 126 for c in key) or any(c in key for c in '\"\'`#'):
        raise ValueError('Enter a valid account-issued API key without whitespace or quotes.')
    if provider == 'betrelay' and not key.startswith('br_test_' if environment == 'sandbox' else 'br_live_'):
        raise ValueError('The BetRelay key prefix must match the selected environment.')
    if origin and not valid_origin(origin):
        raise ValueError('Use your exact HTTPS app origin, or a loopback HTTP origin for local development.')
    path = Path(path)
    if path.is_symlink() or path.exists() and not path.is_file():
        raise ValueError('The environment destination must be a regular private file.')
    prefix = provider.upper()
    values = {SOURCES[provider][1]: key, prefix + '_ENVIRONMENT': environment,
              prefix + '_API_ORIGIN': origin.rstrip('/')}
    lines = path.read_text().splitlines() if path.exists() else []
    retained = [line for line in lines if line.strip().split('=', 1)[0].strip() not in values]
    text = '\n'.join(retained + [name + '=' + value for name, value in values.items()]) + '\n'
    fd, temporary = tempfile.mkstemp(prefix='.env.provider-', dir=path.parent)
    try:
        with os.fdopen(fd, 'w') as target:
            target.write(text)
            target.flush()
            os.fsync(target.fileno())
        os.replace(temporary, path)
    finally:
        Path(temporary).unlink(missing_ok=True)


def main():
    parser = argparse.ArgumentParser(description=__doc__)
    parser.add_argument('--provider', required=True, choices=SOURCES)
    parser.add_argument('--environment', choices=['sandbox', 'live'], default='sandbox')
    parser.add_argument('--origin', default='', help='Your app origin when the provider key has a domain allowlist')
    args = parser.parse_args()
    key = getpass.getpass('Account-issued API key (hidden): ')
    try:
        save_configuration(ROOT / '.env', args.provider, args.environment, key, args.origin)
    except (ValueError, OSError):
        parser.exit(1, 'Configuration was not saved. Check the key, environment, origin, and private file permissions.\n')
    print('API key saved privately to .env. No provider account, booking code, or bet was created.')
    print('Restart SmartConvert, select the matching environment in Provider access, then test the connection.')
    print('Live bookmaker support still requires independent verification.')


if __name__ == '__main__':
    main()
