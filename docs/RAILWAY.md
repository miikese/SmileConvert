# Railway deployment

Deploy the existing application as three separate services: the public Go app,
the private Python engine, and PostgreSQL with a persistent volume. Use
`deploy/go.Dockerfile` for Go and `deploy/engine.Dockerfile` for Python. The
repository root is the Docker build context for both services.

Configure Go with `APP_ENV=production`, `TEST_PAYMENTS=false`, `DEV_EMAIL_DIR=` and
an exact HTTPS `APP_ORIGIN`. Listen on `0.0.0.0:8090` and route its public domain to
8090. Set `DATABASE_URL` through a reference to the private PostgreSQL service.
Set `ENGINE_URL` to the engine's Railway private hostname on port 8091. Only Go
gets database credentials; only Python gets any bookmaker API keys.

Generate a private random `ENGINE_SECRET` shared by Go and Python. Python exposes
no public domain. Use `/readyz` for Go readiness and `/healthz` for engine health.

For an empty production database, explicitly enable `BOOTSTRAP_OWNER_ON_START`
and supply `BOOTSTRAP_OWNER_EMAIL`, `BOOTSTRAP_OWNER_NAME`, and a strong private
`BOOTSTRAP_OWNER_PASSWORD` as runtime values. Startup creates the first owner
atomically and validates the production owner guard. It never replaces an
existing owner or resets credentials. Disable the bootstrap flag after the first
successful deployment. For an existing installation, use the owner transfer or
full database migration process described in the main README.

Migrations run before serving. PostgreSQL stores accounts, messages from the
existing notification system, credits, review receipts and provider diagnostics.
Provider API credentials remain unconfigured until you obtain your own keys.
Live bookmaker conversion, payments and email are still subject to the documented
integration requirements. Production rejects fictitious demo conversions.
