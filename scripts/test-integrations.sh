#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
if [ "${1:-}" = '--live' ]; then
 shift
 exec .venv/bin/python scripts/verify-live.py "$@"
fi
make test
go vet ./...
make browser-test
