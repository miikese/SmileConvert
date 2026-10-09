CREATE TABLE IF NOT EXISTS schema_migrations (version INTEGER PRIMARY KEY);
CREATE TABLE IF NOT EXISTS roles (name TEXT PRIMARY KEY);
INSERT INTO roles(name) VALUES ('USER'),('ADMIN'),('SUPER_ADMIN') ON CONFLICT DO NOTHING;
CREATE TABLE IF NOT EXISTS users (
 id TEXT PRIMARY KEY, email TEXT NOT NULL UNIQUE, name TEXT NOT NULL, password_hash TEXT NOT NULL,
 role TEXT NOT NULL REFERENCES roles(name), enabled INTEGER NOT NULL DEFAULT 1,
 real_credits INTEGER NOT NULL DEFAULT 3 CHECK(real_credits >= 0), real_reserved INTEGER NOT NULL DEFAULT 0 CHECK(real_reserved >= 0),
 theme TEXT NOT NULL DEFAULT 'system', region TEXT NOT NULL DEFAULT 'demo', created_at TEXT NOT NULL
);
CREATE TABLE IF NOT EXISTS bootstrap_guard (id INTEGER PRIMARY KEY CHECK(id=1), user_id TEXT NOT NULL REFERENCES users(id));
CREATE TABLE IF NOT EXISTS password_resets (token_hash TEXT PRIMARY KEY, user_id TEXT NOT NULL REFERENCES users(id), expires_at BIGINT NOT NULL, used_at TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS sessions (token_hash TEXT PRIMARY KEY, user_id TEXT NOT NULL REFERENCES users(id), csrf TEXT NOT NULL, expires_at BIGINT NOT NULL);
CREATE TABLE IF NOT EXISTS plans (id TEXT PRIMARY KEY, name TEXT NOT NULL, description TEXT NOT NULL, billing_period TEXT NOT NULL, duration_days INTEGER NOT NULL CHECK(duration_days>0), conversions INTEGER NOT NULL CHECK(conversions>0), enabled INTEGER NOT NULL DEFAULT 0);
CREATE TABLE IF NOT EXISTS prices (id TEXT PRIMARY KEY, plan_id TEXT NOT NULL REFERENCES plans(id), currency TEXT NOT NULL CHECK(currency IN ('NGN','USD')), amount BIGINT NOT NULL CHECK(amount>=0), version INTEGER NOT NULL, published INTEGER NOT NULL DEFAULT 0, created_at TEXT NOT NULL, UNIQUE(plan_id,currency,version));
CREATE TABLE IF NOT EXISTS subscriptions (id TEXT PRIMARY KEY, user_id TEXT NOT NULL REFERENCES users(id), plan_id TEXT NOT NULL REFERENCES plans(id), price_id TEXT REFERENCES prices(id), currency TEXT NOT NULL, amount BIGINT NOT NULL, status TEXT NOT NULL, remaining INTEGER NOT NULL DEFAULT 0 CHECK(remaining>=0), reserved INTEGER NOT NULL DEFAULT 0 CHECK(reserved>=0), expires_at BIGINT NOT NULL, created_at TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS conversion_batches (id TEXT PRIMARY KEY, user_id TEXT NOT NULL REFERENCES users(id), source TEXT NOT NULL, code TEXT NOT NULL, request_hash TEXT NOT NULL, preview TEXT NOT NULL, preview_version TEXT NOT NULL, is_mock INTEGER NOT NULL, status TEXT NOT NULL, result TEXT NOT NULL DEFAULT '{}', expires_at BIGINT NOT NULL, credit_kind TEXT NOT NULL DEFAULT '', credit_subscription TEXT NOT NULL DEFAULT '', confirmed_at TEXT NOT NULL DEFAULT '', created_at TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS conversion_destinations (batch_id TEXT NOT NULL REFERENCES conversion_batches(id), destination TEXT NOT NULL, status TEXT NOT NULL, result TEXT NOT NULL DEFAULT '{}', PRIMARY KEY(batch_id,destination));
CREATE TABLE IF NOT EXISTS conversion_items (batch_id TEXT NOT NULL REFERENCES conversion_batches(id), destination TEXT NOT NULL, item_id TEXT NOT NULL, decision TEXT NOT NULL, payload TEXT NOT NULL, PRIMARY KEY(batch_id,destination,item_id));
CREATE TABLE IF NOT EXISTS review_receipts (batch_id TEXT PRIMARY KEY REFERENCES conversion_batches(id), preview_version TEXT NOT NULL, payload TEXT NOT NULL, confirmed_at TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS credit_ledger (id TEXT PRIMARY KEY, user_id TEXT NOT NULL REFERENCES users(id), batch_id TEXT NOT NULL, kind TEXT NOT NULL, mode TEXT NOT NULL, amount INTEGER NOT NULL, created_at TEXT NOT NULL, UNIQUE(user_id,batch_id,kind,mode));
CREATE TABLE IF NOT EXISTS credit_reservations (batch_id TEXT PRIMARY KEY REFERENCES conversion_batches(id), user_id TEXT NOT NULL REFERENCES users(id), kind TEXT NOT NULL, subscription_id TEXT NOT NULL DEFAULT '', status TEXT NOT NULL, created_at TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS idempotency (user_id TEXT NOT NULL REFERENCES users(id), key TEXT NOT NULL, operation TEXT NOT NULL, payload_hash TEXT NOT NULL, batch_id TEXT NOT NULL REFERENCES conversion_batches(id), PRIMARY KEY(user_id,key,operation));
CREATE TABLE IF NOT EXISTS jobs (batch_id TEXT PRIMARY KEY REFERENCES conversion_batches(id), status TEXT NOT NULL, attempts INTEGER NOT NULL DEFAULT 0, updated_at TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS notifications (id TEXT PRIMARY KEY, user_id TEXT NOT NULL REFERENCES users(id), title TEXT NOT NULL, body TEXT NOT NULL, read_at TEXT NOT NULL DEFAULT '', created_at TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS outbox (id TEXT PRIMARY KEY, user_id TEXT NOT NULL REFERENCES users(id), channel TEXT NOT NULL, payload TEXT NOT NULL, status TEXT NOT NULL, created_at TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS adapter_config (id TEXT PRIMARY KEY, enabled INTEGER NOT NULL, regions TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS adapter_health (id TEXT PRIMARY KEY, payload TEXT NOT NULL, checked_at TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS audit_log (id TEXT PRIMARY KEY, actor_id TEXT NOT NULL REFERENCES users(id), action TEXT NOT NULL, target_id TEXT NOT NULL, request_id TEXT NOT NULL, before_value TEXT NOT NULL, after_value TEXT NOT NULL, created_at TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS payment_events (id TEXT PRIMARY KEY, provider TEXT NOT NULL, payload_hash TEXT NOT NULL, subscription_id TEXT NOT NULL REFERENCES subscriptions(id), event_type TEXT NOT NULL, occurred_at BIGINT NOT NULL, created_at TEXT NOT NULL);
CREATE TABLE IF NOT EXISTS payment_state (subscription_id TEXT PRIMARY KEY REFERENCES subscriptions(id), occurred_at BIGINT NOT NULL, event_id TEXT NOT NULL);
CREATE INDEX IF NOT EXISTS batches_owner ON conversion_batches(user_id,created_at);
CREATE INDEX IF NOT EXISTS notifications_owner ON notifications(user_id,created_at);
INSERT INTO schema_migrations(version) VALUES (1) ON CONFLICT DO NOTHING;
