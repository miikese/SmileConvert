package app

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestRegistrySettingsAndFutureSignupAllowance(t *testing.T) {
	a := testApp(t, true)
	ctx := context.Background()
	owner, token := accountUser(t, a, "SUPER_ADMIN")
	admin, adminToken := accountUser(t, a, "ADMIN")
	settings := SystemSettings{FreeLimit: 7, MaxDestinations: 64, PreviewPerMinute: 30, ReminderDays: []int{3, 1}, RemindersEnabled: true}
	if w := request(a, "POST", "/api/admin/system-settings", settings, admin, adminToken, ""); w.Code != 403 {
		t.Fatal("admin changed protected settings", w.Code)
	}
	if w := request(a, "POST", "/api/admin/system-settings", settings, owner, token, ""); w.Code != 200 {
		t.Fatal(w.Code, w.Body)
	}
	id, err := a.CreateUser(ctx, "configured-allowance@example.test", "New member", "a-secure-test-password-123", "USER")
	if err != nil {
		t.Fatal(err)
	}
	var credits, ledger int
	if err = a.Store.Row(ctx, "SELECT real_credits FROM users WHERE id=?", id).Scan(&credits); err != nil {
		t.Fatal(err)
	}
	if err = a.Store.Row(ctx, "SELECT amount FROM credit_ledger WHERE user_id=? AND kind='grant'", id).Scan(&ledger); err != nil {
		t.Fatal(err)
	}
	if credits != 7 || ledger != 7 {
		t.Fatal("configured allowance not recorded atomically", credits, ledger)
	}
	var prior int
	a.Store.Row(ctx, "SELECT real_credits FROM users WHERE id=?", owner.ID).Scan(&prior)
	if prior != 3 {
		t.Fatal("existing owner balance changed")
	}
	books, err := a.bookmakers(ctx)
	if err != nil || len(books) < 104 {
		t.Fatal("incomplete registry", len(books), err)
	}
	body := map[string]any{"id": "new-partner", "name": "New partner", "company": "Partner", "website": "https://example.test", "enabled": true}
	w := request(a, "POST", "/api/admin/bookmakers", body, owner, token, "")
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body)
	}
	w = request(a, "POST", "/api/conversions", PreviewInput{Source: "new-partner", Code: "REAL-CODE", Destinations: []string{"demo-south"}}, admin, adminToken, ID())
	if w.Code != 422 {
		t.Fatal("registry label enabled a fake integration", w.Code)
	}
	body["id"] = "demo-south"
	body["enabled"] = false
	if w = request(a, "POST", "/api/admin/bookmakers", body, owner, token, ""); w.Code != 200 {
		t.Fatal(w.Code, w.Body)
	}
	w = request(a, "POST", "/api/conversions", PreviewInput{Source: "demo-north", Code: "DEMO-NORTH-START", Destinations: []string{"demo-south"}}, admin, adminToken, ID())
	if w.Code != 422 {
		t.Fatal("disabled registry destination accepted", w.Code)
	}
}

func TestConvertToAllResolvesDestinationsServerSide(t *testing.T) {
	a := testApp(t, true)
	u, token := accountUser(t, a, "USER")
	key := ID()
	w := request(a, "POST", "/api/conversions", PreviewInput{Source: "demo-north", Code: "DEMO-NORTH-START", All: true}, u, token, key)
	if w.Code != 201 {
		t.Fatal(w.Code, w.Body)
	}
	var b Batch
	if err := json.Unmarshal(w.Body.Bytes(), &b); err != nil {
		t.Fatal(err)
	}
	if len(b.Preview.Destinations) != 1 || b.Preview.Destinations[0].ID != "demo-south" || b.MaximumCharge != 0 {
		t.Fatal("wrong compatible destination or demo charge")
	}
	w = request(a, "POST", "/api/conversions", PreviewInput{Source: "demo-north", Code: "DEMO-NORTH-START", All: true}, u, token, key)
	if w.Code != 200 {
		t.Fatal("all-supported idempotency failed", w.Code)
	}
}

func TestSubscriptionRemindersAreDurableAndDeduplicated(t *testing.T) {
	a := testApp(t, true)
	ctx := context.Background()
	u, _ := accountUser(t, a, "USER")
	now := time.Now().UTC()
	expiry := now.Add(72*time.Hour - time.Minute).Unix()
	plan, id := ID(), ID()
	if _, err := a.Store.Exec(ctx, "INSERT INTO plans(id,name,description,billing_period,duration_days,conversions) VALUES(?,'Reminder plan','','MONTHLY',30,10)", plan); err != nil {
		t.Fatal(err)
	}
	if _, err := a.Store.Exec(ctx, "INSERT INTO subscriptions(id,user_id,plan_id,currency,amount,status,remaining,expires_at,created_at) VALUES(?,?,?,'NGN',0,'ACTIVE',10,?,?)", id, u.ID, plan, expiry, Now()); err != nil {
		t.Fatal(err)
	}
	for _, at := range []time.Time{now, now, now.Add(48 * time.Hour), now.Add(48 * time.Hour), now.Add(96 * time.Hour), now.Add(96 * time.Hour)} {
		if err := a.runReminders(ctx, at); err != nil {
			t.Fatal(err)
		}
	}
	var count int
	if err := a.Store.Row(ctx, "SELECT COUNT(*) FROM notification_events WHERE event_key LIKE ?", "subscription:"+id+":%").Scan(&count); err != nil {
		t.Fatal(err)
	}
	if count != 3 {
		t.Fatal("reminders lost or duplicated", count)
	}
	var status string
	a.Store.Row(ctx, "SELECT status FROM subscriptions WHERE id=?", id).Scan(&status)
	if status != "EXPIRED" {
		t.Fatal("expired entitlement remained active")
	}
}

func TestLiveSelectionViewingNeedsNoCredits(t *testing.T) {
	a := testApp(t, false)
	ctx := context.Background()
	base := fakeEngine(t, false)
	engine := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/internal/v1/health":
			reply(w, 200, Health{Version: "1", Adapters: []Adapter{{ID: "demo-north", Status: "live", Health: "healthy", Import: true}, {ID: "demo-south", Status: "live", Health: "healthy", Match: true}}})
		case "/internal/v1/preview":
			var input struct {
				Batch string `json:"batch_id"`
			}
			json.NewDecoder(r.Body).Decode(&input)
			p := fixturePreview(input.Batch, false)
			no := false
			p.Destinations[0].CodeCapable = &no
			reply(w, 200, p)
		case "/internal/v1/generate":
			var input struct {
				Destination string      `json:"destination"`
				Selections  []Selection `json:"selections"`
			}
			json.NewDecoder(r.Body).Decode(&input)
			reply(w, 200, Generated{Version: "1", Destination: input.Destination, IsMock: false, Status: "matched", Verified: true, Count: len(input.Selections), Selections: input.Selections})
		default:
			base.Config.Handler.ServeHTTP(w, r)
		}
	}))
	t.Cleanup(engine.Close)
	a.Engine = NewEngine(engine.URL, testSecret)
	u, token := accountUser(t, a, "USER")
	if _, err := a.Store.Exec(ctx, "UPDATE users SET real_credits=0 WHERE id=?", u.ID); err != nil {
		t.Fatal(err)
	}
	b := previewBatch(t, a, u, token)
	if b.MaximumCharge != 0 {
		t.Fatal("selection viewing advertised a credit charge")
	}
	w := request(a, "POST", "/api/conversions/"+b.ID+"/confirm", receipt(b), u, token, ID())
	if w.Code != 202 {
		t.Fatal("zero-credit member could not view matches", w.Code, w.Body)
	}
	a.process(ctx, b.ID, u.ID)
	b, err := a.load(ctx, b.ID, u.ID)
	if err != nil || b.Status != "complete" {
		t.Fatal(err, b.Status)
	}
	var debits int
	if err = a.Store.Row(ctx, "SELECT COUNT(*) FROM credit_ledger WHERE user_id=? AND kind='debit' AND (amount>0 OR mode='demo')", u.ID).Scan(&debits); err != nil {
		t.Fatal(err)
	}
	if debits != 0 {
		t.Fatal("matched selections consumed live conversion allowance")
	}
}

func TestVersionedMigrationPreservesConfiguration(t *testing.T) {
	a := testApp(t, true)
	ctx := context.Background()
	if _, err := a.Store.Exec(ctx, "UPDATE application_settings SET free_limit=9 WHERE id=1"); err != nil {
		t.Fatal(err)
	}
	store, err := OpenStore(a.Config.Database)
	if err != nil {
		t.Fatal(err)
	}
	defer store.DB.Close()
	var value, versions int
	if err = store.Row(ctx, "SELECT free_limit FROM application_settings WHERE id=1").Scan(&value); err != nil {
		t.Fatal(err)
	}
	if err = store.Row(ctx, "SELECT COUNT(*) FROM schema_migrations").Scan(&versions); err != nil {
		t.Fatal(err)
	}
	if value != 9 || versions != 2 {
		t.Fatal("migration reset settings or reapplied schema", value, versions)
	}
}

func TestManualRenewalBlocksReservedAllowanceAndUsesPublishedTerms(t *testing.T) {
	a := testApp(t, true)
	ctx := context.Background()
	owner, token := accountUser(t, a, "SUPER_ADMIN")
	member, _ := accountUser(t, a, "USER")
	plan, price, sub := ID(), ID(), ID()
	expiry := time.Now().Add(time.Hour).Unix()
	for _, step := range []struct {
		q    string
		args []any
	}{
		{"INSERT INTO plans(id,name,description,billing_period,duration_days,conversions,enabled) VALUES(?,'Weekly','','WEEKLY',7,5,1)", []any{plan}},
		{"INSERT INTO prices(id,plan_id,currency,amount,version,published,created_at) VALUES(?,?,'NGN',100,1,1,?)", []any{price, plan, Now()}},
		{"INSERT INTO subscriptions(id,user_id,plan_id,price_id,currency,amount,status,remaining,reserved,expires_at,created_at) VALUES(?,?,?,?,'NGN',50,'ACTIVE',1,1,?,?)", []any{sub, member.ID, plan, price, expiry, Now()}},
	} {
		if _, err := a.Store.Exec(ctx, step.q, step.args...); err != nil {
			t.Fatal(err)
		}
	}
	body := map[string]any{"subscription_id": sub, "user_id": member.ID, "status": "ACTIVE", "renew": true}
	if w := request(a, "POST", "/api/admin/subscriptions", body, owner, token, ""); w.Code != 409 {
		t.Fatal("renewal changed reserved credits", w.Code, w.Body)
	}
	if _, err := a.Store.Exec(ctx, "UPDATE subscriptions SET reserved=0 WHERE id=?", sub); err != nil {
		t.Fatal(err)
	}
	if w := request(a, "POST", "/api/admin/subscriptions", body, owner, token, ""); w.Code != 200 {
		t.Fatal(w.Code, w.Body)
	}
	var remaining int
	var amount, after int64
	if err := a.Store.Row(ctx, "SELECT remaining,amount,expires_at FROM subscriptions WHERE id=?", sub).Scan(&remaining, &amount, &after); err != nil {
		t.Fatal(err)
	}
	if remaining != 5 || amount != 100 || after != expiry+7*86400 {
		t.Fatal("renewal did not snapshot published terms", remaining, amount, after)
	}
}
