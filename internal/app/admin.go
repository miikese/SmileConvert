package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"net/http"
	"strings"
	"time"
)

func (a *App) plans(ctx context.Context, admin bool) ([]map[string]any, error) {
	q := "SELECT p.id,p.name,p.description,p.billing_period,p.duration_days,p.conversions,p.enabled,r.id,r.currency,r.amount,r.version,r.published FROM plans p LEFT JOIN prices r ON r.plan_id=p.id"
	if !admin {
		q += " WHERE p.enabled=1 AND r.published=1 AND r.version=(SELECT MAX(x.version) FROM prices x WHERE x.plan_id=r.plan_id AND x.currency=r.currency AND x.published=1)"
	}
	q += " ORDER BY p.id,r.currency,r.version DESC"
	rows, err := a.Store.Rows(ctx, q)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	out := []map[string]any{}
	for rows.Next() {
		var id, name, desc, period string
		var days, conversions, enabled int
		var price, currency sql.NullString
		var amount, version, published sql.NullInt64
		if err = rows.Scan(&id, &name, &desc, &period, &days, &conversions, &enabled, &price, &currency, &amount, &version, &published); err != nil {
			return nil, err
		}
		out = append(out, map[string]any{"id": id, "name": name, "description": desc, "billing_period": period, "duration_days": days, "conversions": conversions, "enabled": enabled == 1, "price_id": price.String, "currency": currency.String, "amount": amount.Int64, "version": version.Int64, "published": published.Int64 == 1})
	}
	return out, rows.Err()
}
func (a *App) audit(ctx context.Context, tx *sql.Tx, actor, action, target, request string, before, after any) error {
	_, err := tx.ExecContext(ctx, a.Store.Q("INSERT INTO audit_log(id,actor_id,action,target_id,request_id,before_value,after_value,created_at) VALUES(?,?,?,?,?,?,?,?)"), ID(), actor, action, target, request, JSON(before), JSON(after), Now())
	return err
}
func (a *App) adminOverview(w http.ResponseWriter, r *http.Request) {
	users := []User{}
	rows, err := a.Store.Rows(r.Context(), "SELECT id,email,name,role,enabled,real_credits,real_reserved,theme,region FROM users ORDER BY created_at DESC LIMIT 200")
	if err != nil {
		fail(w, 503, "DATABASE_UNAVAILABLE", "Please try again.")
		return
	}
	for rows.Next() {
		var u User
		var en int
		rows.Scan(&u.ID, &u.Email, &u.Name, &u.Role, &en, &u.Credits, &u.Reserved, &u.Theme, &u.Region)
		u.Enabled = en == 1
		users = append(users, u)
	}
	rows.Close()
	plans, _ := a.plans(r.Context(), true)
	var health Health
	engineErr := a.Engine.Call(r.Context(), "health", nil, &health)
	health, err = a.registeredHealth(r.Context(), health)
	if err != nil {
		fail(w, 503, "DATABASE_UNAVAILABLE", "Bookmaker registry unavailable.")
		return
	}
	audit := []map[string]string{}
	rows, err = a.Store.Rows(r.Context(), "SELECT actor_id,action,target_id,request_id,before_value,after_value,created_at FROM audit_log ORDER BY created_at DESC LIMIT 100")
	if err == nil {
		for rows.Next() {
			var actor, action, target, request, before, after, date string
			rows.Scan(&actor, &action, &target, &request, &before, &after, &date)
			audit = append(audit, map[string]string{"actor": actor, "action": action, "target": target, "request_id": request, "before": before, "after": after, "created_at": date})
		}
		rows.Close()
	}
	configs := map[string]any{}
	rows, err = a.Store.Rows(r.Context(), "SELECT id,enabled,regions FROM adapter_config")
	if err == nil {
		for rows.Next() {
			var id, regions string
			var enabled int
			rows.Scan(&id, &enabled, &regions)
			var list []string
			json.Unmarshal([]byte(regions), &list)
			configs[id] = map[string]any{"enabled": enabled == 1, "regions": list}
		}
		rows.Close()
	}
	subscriptions := []map[string]any{}
	rows, err = a.Store.Rows(r.Context(), "SELECT s.id,s.user_id,u.email,s.plan_id,s.currency,s.amount,s.status,s.remaining,s.reserved,s.expires_at FROM subscriptions s JOIN users u ON u.id=s.user_id ORDER BY s.created_at DESC LIMIT 200")
	if err == nil {
		for rows.Next() {
			var id, user, email, plan, currency, status string
			var amount, expiry int64
			var remaining, reserved int
			rows.Scan(&id, &user, &email, &plan, &currency, &amount, &status, &remaining, &reserved, &expiry)
			if status == "ACTIVE" && expiry <= time.Now().Unix() {
				status = "EXPIRED"
			}
			subscriptions = append(subscriptions, map[string]any{"id": id, "user_id": user, "email": email, "plan_id": plan, "currency": currency, "amount": amount, "status": status, "remaining": remaining, "reserved": reserved, "expires_at": expiry})
		}
		rows.Close()
	}
	settings, _ := a.systemSettings(r.Context())
	books, _ := a.bookmakers(r.Context())
	reply(w, 200, map[string]any{"settings": settings, "bookmakers": books, "provider_config": a.providerConfigurations(r.Context()), "providers": health.Providers, "analytics": a.analytics(r.Context()), "subscriptions": subscriptions, "users": users, "plans": plans, "adapters": health.Adapters, "adapter_config": configs, "engine_available": engineErr == nil, "audit": audit, "test_payments_enabled": a.Config.TestPayments})
}
func (a *App) adminUser(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ID               string `json:"id"`
		Role             string `json:"role"`
		Enabled          bool   `json:"enabled"`
		CreditAdjustment int    `json:"credit_adjustment"`
	}
	if !decode(w, r, &in) {
		return
	}
	actor := current(r)
	if in.ID == actor.ID {
		fail(w, 403, "SELF_CHANGE_FORBIDDEN", "Another super-admin must change your access.")
		return
	}
	if in.Role != "USER" && in.Role != "ADMIN" && in.Role != "SUPER_ADMIN" || in.CreditAdjustment < -100 || in.CreditAdjustment > 100 {
		fail(w, 422, "INVALID_USER_UPDATE", "Check role and credit adjustment.")
		return
	}
	tx, err := a.Store.DB.BeginTx(r.Context(), nil)
	if err != nil {
		fail(w, 503, "DATABASE_UNAVAILABLE", "Please try again.")
		return
	}
	defer tx.Rollback()
	if a.Store.Postgres {
		tx.ExecContext(r.Context(), "SELECT pg_advisory_xact_lock(20261010)")
	}
	var oldRole string
	var en, credits, reserved int
	err = tx.QueryRowContext(r.Context(), a.Store.Q("SELECT role,enabled,real_credits,real_reserved FROM users WHERE id=?"), in.ID).Scan(&oldRole, &en, &credits, &reserved)
	if err != nil {
		fail(w, 404, "NOT_FOUND", "User not found.")
		return
	}
	if actor.Role != "SUPER_ADMIN" && (oldRole != "USER" || in.Role != "USER" || in.CreditAdjustment != 0) {
		fail(w, 403, "FORBIDDEN", "Only super-admins can change roles or credits.")
		return
	}
	var ownerID string
	ownerErr := tx.QueryRowContext(r.Context(), "SELECT user_id FROM bootstrap_guard WHERE id=1").Scan(&ownerID)
	if ownerErr != nil && ownerErr != sql.ErrNoRows {
		fail(w, 503, "DATABASE_UNAVAILABLE", "Please try again.")
		return
	}
	if in.ID == ownerID && (in.Role != "SUPER_ADMIN" || !in.Enabled) {
		fail(w, 403, "OWNER_PROTECTED", "The original owner must remain an enabled super-admin.")
		return
	}
	if oldRole == "SUPER_ADMIN" && (in.Role != "SUPER_ADMIN" || !in.Enabled) {
		var count int
		tx.QueryRowContext(r.Context(), "SELECT COUNT(*) FROM users WHERE role='SUPER_ADMIN' AND enabled=1").Scan(&count)
		if count <= 1 {
			fail(w, 409, "LAST_SUPER_ADMIN", "Keep at least one enabled super-admin.")
			return
		}
	}
	if credits+in.CreditAdjustment < reserved {
		fail(w, 409, "CREDITS_RESERVED", "Reserved credits cannot be removed.")
		return
	}
	_, err = tx.ExecContext(r.Context(), a.Store.Q("UPDATE users SET role=?,enabled=?,real_credits=real_credits+? WHERE id=?"), in.Role, boolInt(in.Enabled), in.CreditAdjustment, in.ID)
	if err != nil {
		fail(w, 503, "DATABASE_UNAVAILABLE", "Please try again.")
		return
	}
	if !in.Enabled || oldRole != in.Role {
		_, err = tx.ExecContext(r.Context(), a.Store.Q("DELETE FROM sessions WHERE user_id=?"), in.ID)
	}
	if err != nil {
		fail(w, 503, "DATABASE_UNAVAILABLE", "Please try again.")
		return
	}
	if in.CreditAdjustment != 0 {
		_, err = tx.ExecContext(r.Context(), a.Store.Q("INSERT INTO credit_ledger(id,user_id,batch_id,kind,mode,amount,created_at) VALUES(?,?,?,'adjust','real',?,?)"), ID(), in.ID, ID(), in.CreditAdjustment, Now())
	}
	if err != nil {
		fail(w, 503, "DATABASE_UNAVAILABLE", "Please try again.")
		return
	}
	err = a.audit(r.Context(), tx, actor.ID, "user.update", in.ID, w.Header().Get("X-Request-ID"), map[string]any{"role": oldRole, "enabled": en, "credits": credits}, in)
	if err != nil || tx.Commit() != nil {
		fail(w, 503, "DATABASE_UNAVAILABLE", "Please try again.")
		return
	}
	reply(w, 200, map[string]bool{"ok": true})
}
func (a *App) adminPlan(w http.ResponseWriter, r *http.Request) {
	var in struct {
		ID          string `json:"id"`
		Name        string `json:"name"`
		Description string `json:"description"`
		Period      string `json:"billing_period"`
		Days        int    `json:"duration_days"`
		Conversions int    `json:"conversions"`
		NGN         int64  `json:"ngn_minor"`
		USD         int64  `json:"usd_minor"`
	}
	if !decode(w, r, &in) {
		return
	}
	if len(strings.TrimSpace(in.Name)) < 2 || len(in.Name) > 80 || len(in.Description) > 1000 || in.Days < 1 || in.Days > 366 || in.Conversions < 1 || in.Conversions > 10000 || in.NGN < 0 || in.USD < 0 || in.NGN > 100000000000 || in.USD > 100000000000 || (in.Period != "WEEKLY" && in.Period != "MONTHLY" && in.Period != "CUSTOM") {
		fail(w, 422, "INVALID_PLAN", "Check the plan terms and independent prices.")
		return
	}
	id := in.ID
	if id == "" {
		id = ID()
	}
	tx, err := a.Store.DB.BeginTx(r.Context(), nil)
	if err != nil {
		fail(w, 503, "DATABASE_UNAVAILABLE", "Please try again.")
		return
	}
	defer tx.Rollback()

	if in.ID != "" {
		var oldName, oldDescription, oldPeriod string
		var oldDays, oldConversions int
		if tx.QueryRowContext(r.Context(), a.Store.Q("SELECT name,description,billing_period,duration_days,conversions FROM plans WHERE id=?"), id).Scan(&oldName, &oldDescription, &oldPeriod, &oldDays, &oldConversions) != nil {
			fail(w, 404, "NOT_FOUND", "Plan not found.")
			return
		}
		_, err = tx.ExecContext(r.Context(), a.Store.Q("UPDATE plans SET name=?,description=?,billing_period=?,duration_days=?,conversions=? WHERE id=?"), in.Name, in.Description, in.Period, in.Days, in.Conversions, id)
		if err == nil {
			err = a.audit(r.Context(), tx, current(r).ID, "plan.terms_update", id, w.Header().Get("X-Request-ID"), map[string]any{"name": oldName, "description": oldDescription, "billing_period": oldPeriod, "duration_days": oldDays, "conversions": oldConversions}, in)
		}
		if err != nil || tx.Commit() != nil {
			fail(w, 503, "DATABASE_UNAVAILABLE", "Please try again.")
			return
		}
		reply(w, 200, map[string]string{"id": id, "status": "updated"})
		return
	}
	_, err = tx.ExecContext(r.Context(), a.Store.Q("INSERT INTO plans(id,name,description,billing_period,duration_days,conversions) VALUES(?,?,?,?,?,?)"), id, in.Name, in.Description, in.Period, in.Days, in.Conversions)
	for currency, amount := range map[string]int64{"NGN": in.NGN, "USD": in.USD} {
		if err != nil {
			break
		}
		_, err = tx.ExecContext(r.Context(), a.Store.Q("INSERT INTO prices(id,plan_id,currency,amount,version,created_at) VALUES(?,?,?,?,1,?)"), ID(), id, currency, amount, Now())
	}
	if err == nil {
		err = a.audit(r.Context(), tx, current(r).ID, "plan.draft", id, w.Header().Get("X-Request-ID"), nil, in)
	}
	if err != nil || tx.Commit() != nil {
		fail(w, 503, "DATABASE_UNAVAILABLE", "Please try again.")
		return
	}
	reply(w, 201, map[string]string{"id": id, "status": "draft"})
}
func (a *App) publishPrice(w http.ResponseWriter, r *http.Request) {
	if current(r).Role != "SUPER_ADMIN" {
		fail(w, 403, "FORBIDDEN", "A super-admin must approve published prices.")
		return
	}
	var in struct {
		Plan    string `json:"plan_id"`
		NGN     int64  `json:"ngn_minor"`
		USD     int64  `json:"usd_minor"`
		Enabled bool   `json:"enabled"`
	}
	if !decode(w, r, &in) {
		return
	}
	if in.NGN < 0 || in.USD < 0 || in.NGN > 100000000000 || in.USD > 100000000000 {
		fail(w, 422, "INVALID_PRICE", "Prices must use integer minor units.")
		return
	}
	tx, err := a.Store.DB.BeginTx(r.Context(), nil)
	if err != nil {
		fail(w, 503, "DATABASE_UNAVAILABLE", "Please try again.")
		return
	}
	defer tx.Rollback()
	if a.Store.Postgres {
		tx.ExecContext(r.Context(), "SELECT pg_advisory_xact_lock(20261011)")
	}
	var name string
	if tx.QueryRowContext(r.Context(), a.Store.Q("SELECT name FROM plans WHERE id=?"), in.Plan).Scan(&name) != nil {
		fail(w, 404, "NOT_FOUND", "Plan not found.")
		return
	}
	before := map[string]any{}
	for currency, amount := range map[string]int64{"NGN": in.NGN, "USD": in.USD} {
		var version int
		var old int64
		tx.QueryRowContext(r.Context(), a.Store.Q("SELECT amount,version FROM prices WHERE plan_id=? AND currency=? ORDER BY version DESC LIMIT 1"), in.Plan, currency).Scan(&old, &version)
		before[currency] = old
		_, err = tx.ExecContext(r.Context(), a.Store.Q("INSERT INTO prices(id,plan_id,currency,amount,version,published,created_at) VALUES(?,?,?,?,?,1,?)"), ID(), in.Plan, currency, amount, version+1, Now())
		if err != nil {
			break
		}
	}
	if err == nil {
		_, err = tx.ExecContext(r.Context(), a.Store.Q("UPDATE plans SET enabled=? WHERE id=?"), boolInt(in.Enabled), in.Plan)
	}
	if err == nil {
		err = a.audit(r.Context(), tx, current(r).ID, "prices.publish", in.Plan, w.Header().Get("X-Request-ID"), before, in)
	}
	if err != nil || tx.Commit() != nil {
		fail(w, 503, "DATABASE_UNAVAILABLE", "Please try again.")
		return
	}
	reply(w, 200, map[string]bool{"ok": true})
}
func (a *App) adminSubscription(w http.ResponseWriter, r *http.Request) {
	if current(r).Role != "SUPER_ADMIN" {
		fail(w, 403, "FORBIDDEN", "A super-admin must approve entitlement changes.")
		return
	}
	var in struct {
		User         string `json:"user_id"`
		Plan         string `json:"plan_id"`
		Currency     string `json:"currency"`
		Status       string `json:"status"`
		Subscription string `json:"subscription_id"`
		Renew        bool   `json:"renew"`
	}
	if !decode(w, r, &in) {
		return
	}
	if in.Status != "ACTIVE" && in.Status != "CANCELLED" && in.Status != "SUSPENDED" && in.Status != "PENDING" {
		fail(w, 422, "INVALID_STATUS", "Choose a supported subscription status.")
		return
	}
	tx, err := a.Store.DB.BeginTx(r.Context(), nil)
	if err != nil {
		fail(w, 503, "DATABASE_UNAVAILABLE", "Please try again.")
		return
	}
	defer tx.Rollback()
	id := in.Subscription
	var before any
	if id == "" {
		var price string
		var amount int64
		var days, credits int
		err = tx.QueryRowContext(r.Context(), a.Store.Q("SELECT r.id,r.amount,p.duration_days,p.conversions FROM prices r JOIN plans p ON p.id=r.plan_id WHERE p.id=? AND r.currency=? AND p.enabled=1 AND r.published=1 ORDER BY r.version DESC LIMIT 1"), in.Plan, in.Currency).Scan(&price, &amount, &days, &credits)
		if err != nil {
			fail(w, 422, "PLAN_UNAVAILABLE", "Choose a published plan and currency.")
			return
		}
		id = ID()
		_, err = tx.ExecContext(r.Context(), a.Store.Q("INSERT INTO subscriptions(id,user_id,plan_id,price_id,currency,amount,status,remaining,expires_at,created_at) VALUES(?,?,?,?,?,?,?,?,?,?)"), id, in.User, in.Plan, price, in.Currency, amount, in.Status, credits, time.Now().Add(time.Duration(days)*24*time.Hour).Unix(), Now())
	} else {
		var old, user string
		err = tx.QueryRowContext(r.Context(), a.Store.Q("SELECT status,user_id FROM subscriptions WHERE id=?"), id).Scan(&old, &user)
		if err != nil || user != in.User {
			fail(w, 404, "NOT_FOUND", "Subscription not found.")
			return
		}

		before = old
		if in.Renew {
			if in.Status != "ACTIVE" {
				fail(w, 422, "INVALID_RENEWAL", "Renewal must activate the entitlement.")
				return
			}
			var plan, currency string
			var reserved int
			var expiry int64
			if tx.QueryRowContext(r.Context(), a.Store.Q("SELECT plan_id,currency,reserved,expires_at FROM subscriptions WHERE id=?"), id).Scan(&plan, &currency, &reserved, &expiry) != nil {
				fail(w, 404, "NOT_FOUND", "Subscription not found.")
				return
			}
			if reserved != 0 {
				fail(w, 409, "ALLOWANCE_RESERVED", "Finish pending conversions before renewing this entitlement.")
				return
			}
			var price string
			var amount int64
			var days, credits int
			if tx.QueryRowContext(r.Context(), a.Store.Q("SELECT r.id,r.amount,p.duration_days,p.conversions FROM prices r JOIN plans p ON p.id=r.plan_id WHERE p.id=? AND r.currency=? AND p.enabled=1 AND r.published=1 ORDER BY r.version DESC LIMIT 1"), plan, currency).Scan(&price, &amount, &days, &credits) != nil {
				fail(w, 422, "PLAN_UNAVAILABLE", "A published plan is required for renewal.")
				return
			}
			base := time.Now().Unix()
			if expiry > base {
				base = expiry
			}
			_, err = tx.ExecContext(r.Context(), a.Store.Q("UPDATE subscriptions SET status='ACTIVE',price_id=?,amount=?,remaining=?,expires_at=? WHERE id=? AND reserved=0"), price, amount, credits, base+int64(days)*86400, id)
		} else {
			_, err = tx.ExecContext(r.Context(), a.Store.Q("UPDATE subscriptions SET status=? WHERE id=?"), in.Status, id)
		}

	}
	if err == nil {
		err = a.audit(r.Context(), tx, current(r).ID, "subscription.manual_grant_or_update", id, w.Header().Get("X-Request-ID"), before, in)
	}
	if err != nil || tx.Commit() != nil {
		fail(w, 503, "DATABASE_UNAVAILABLE", "Please try again.")
		return
	}
	title := "Subscription updated"
	if in.Renew {
		title = "Subscription renewed"
	} else if in.Status == "ACTIVE" {
		title = "Subscription activated"
	}
	a.notify(r.Context(), in.User, title, "An administrator recorded a manual entitlement update. This is not payment verification.")
	reply(w, 200, map[string]string{"id": id})
}
func (a *App) adminAdapter(w http.ResponseWriter, r *http.Request) {
	if current(r).Role != "SUPER_ADMIN" {
		fail(w, 403, "FORBIDDEN", "A super-admin must approve regional availability.")
		return
	}
	var in struct {
		ID      string   `json:"id"`
		Enabled bool     `json:"enabled"`
		Regions []string `json:"regions"`
	}
	if !decode(w, r, &in) {
		return
	}
	var h Health
	if err := a.Engine.Call(r.Context(), "health", nil, &h); err != nil {
		fail(w, 503, err.Error(), "Adapter availability could not be verified.")
		return
	}
	installed := false
	for _, ad := range h.Adapters {
		if ad.ID == in.ID && (ad.Status == "mock" || ad.Status == "live") && ad.Health == "healthy" && (ad.Import || ad.Export || ad.Match) {
			installed = true
		}
	}
	if !installed || len(in.Regions) < 1 || len(in.Regions) > 30 {
		fail(w, 422, "INVALID_ADAPTER", "Choose an installed, verified adapter and regions. Unavailable brands cannot be enabled.")
		return
	}
	for _, region := range in.Regions {
		if len(region) < 2 || len(region) > 10 || strings.ContainsAny(region, " /\\") {
			fail(w, 422, "INVALID_REGION", "Use a short region identifier such as NG or demo.")
			return
		}
	}
	tx, err := a.Store.DB.BeginTx(r.Context(), nil)
	if err != nil {
		fail(w, 503, "DATABASE_UNAVAILABLE", "Please try again.")
		return
	}
	defer tx.Rollback()
	var old string
	tx.QueryRowContext(r.Context(), a.Store.Q("SELECT regions FROM adapter_config WHERE id=?"), in.ID).Scan(&old)
	_, err = tx.ExecContext(r.Context(), a.Store.Q("INSERT INTO adapter_config(id,enabled,regions) VALUES(?,?,?) ON CONFLICT(id) DO UPDATE SET enabled=excluded.enabled,regions=excluded.regions"), in.ID, boolInt(in.Enabled), JSON(in.Regions))
	if err == nil {
		err = a.audit(r.Context(), tx, current(r).ID, "adapter.configure", in.ID, w.Header().Get("X-Request-ID"), old, in)
	}
	if err != nil || tx.Commit() != nil {
		fail(w, 503, "DATABASE_UNAVAILABLE", "Please try again.")
		return
	}
	reply(w, 200, map[string]bool{"ok": true})
}
func (a *App) announce(w http.ResponseWriter, r *http.Request) {
	var in struct {
		Title string `json:"title"`
		Body  string `json:"body"`
	}
	if !decode(w, r, &in) {
		return
	}
	if len(strings.TrimSpace(in.Title)) < 1 || len(in.Title) > 150 || len(in.Body) > 3000 || len(strings.TrimSpace(in.Body)) < 1 {
		fail(w, 422, "INVALID_NOTIFICATION", "Check title and message.")
		return
	}
	rows, err := a.Store.Rows(r.Context(), "SELECT id FROM users WHERE enabled=1")
	if err != nil {
		fail(w, 503, "DATABASE_UNAVAILABLE", "Please try again.")
		return
	}
	ids := []string{}
	for rows.Next() {
		var id string
		rows.Scan(&id)
		ids = append(ids, id)
	}
	rows.Close()
	for _, id := range ids {
		if err = a.notify(r.Context(), id, in.Title, in.Body); err != nil {
			fail(w, 503, "DATABASE_UNAVAILABLE", "Some announcements could not be delivered.")
			return
		}
	}
	reply(w, 200, map[string]int{"delivered": len(ids)})
}
