.PHONY: setup dev test test-postgres browser-test build
setup:
	./scripts/setup-dev.sh
dev:
	.venv/bin/python scripts/dev.py
build:
	go build -o bin/smartconvert ./cmd/smartconvert
test: build
	go test -race ./...
	ENGINE_SECRET=test-secret-for-engine-authentication-123456789 PYTHONPATH=engine .venv/bin/python -m pytest engine/tests tests/local -q
	.venv/bin/python scripts/integration.py
browser-test: build
	.venv/bin/python scripts/browser_test.py
test-postgres:
	SMARTCONVERT_TEST_DATABASE="$${SMARTCONVERT_TEST_DATABASE:?Set an isolated test PostgreSQL URL}" go test -race ./internal/app -run 'TestPostgres'
