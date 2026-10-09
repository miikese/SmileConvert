#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
python3 -c 'import sys; assert sys.version_info >= (3,12), "Python 3.12 or newer required"'
./scripts/setup-dev.sh
.venv/bin/python scripts/doctor.py
