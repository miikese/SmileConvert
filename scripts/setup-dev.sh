#!/bin/sh
set -eu
cd "$(dirname "$0")/.."
command -v go >/dev/null || { echo 'Install Go 1.26 or newer.'; exit 1; }
command -v python3 >/dev/null || { echo 'Install Python 3.12 or newer with venv support.'; exit 1; }
python3 -m venv .venv
.venv/bin/pip install -r engine/requirements-dev.txt
go mod download
python3 - <<'PY'
from pathlib import Path
import secrets
p=Path('.env')
if not p.exists():
 p.write_text('ENGINE_SECRET='+secrets.token_hex(32)+'\nAPP_ORIGIN=http://localhost:8090\nLISTEN_ADDR=127.0.0.1:8090\nENGINE_URL=http://127.0.0.1:8091\nDATABASE_URL=data/smartconvert.sqlite\nAPP_ENV=development\nTEST_PAYMENTS=false\nWORKERS=2\n')
 p.chmod(0o600)
PY
mkdir -p bin
 go build -o bin/smartconvert ./cmd/smartconvert
echo 'Setup complete. Run make dev; open http://localhost:8090.'
