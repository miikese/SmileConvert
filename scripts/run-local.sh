#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
if [ ! -x .venv/bin/python ]; then echo 'Run ./scripts/setup-local.sh first.'; exit 1; fi
exec .venv/bin/python scripts/local.py "$@"
