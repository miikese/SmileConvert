package app

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"
)

const testSecret = "test-secret-for-engine-authentication-123456789"

func fixturePreview(id string, mock bool) Preview {
	settlement := "90min_push_void"
	line := "2.5"
	a := Selection{ID: "item-1", Sport: "football", Competition: "League", Home: "North FC", Away: "South FC", Start: "2030-11-12T18:00:00Z", EventID: "event-1", Provenance: "source", Period: "full_time", Market: "totals", Side: "over", Line: &line, Settlement: &settlement, Odds: "1.80"}
	b := a
	b.ID = "target-item-1"
	b.Provenance = "demo-south fixture"
	return Preview{Version: "1", BatchID: id, IsMock: mock, Original: []Selection{a}, Destinations: []Destination{{ID: "demo-south", Name: "Demo South", IsMock: mock, Items: []Item{{Original: a, Candidate: &b, Decision: "equivalent", Confidence: 100, Components: map[string]float64{}, Matched: []string{}, Mismatched: []string{}, Alternatives: []any{}, Explanation: "same meaning", Provenance: b.Provenance}}}}}
}
func fakeEngine(t *testing.T, mock bool) *httptest.Server {
	t.Helper()
	status := "mock"
	if !mock {
		status = "live"
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get("Authorization") != "Bearer "+testSecret {
			w.WriteHeader(401)
			return
		}
		switch r.URL.Path {
		case "/internal/v1/health":
			reply(w, 200, Health{Version: "1", Adapters: []Adapter{{ID: "demo-north", Name: "Demo North", Status: status, Health: "healthy", Import: true, Export: true}, {ID: "demo-south", Name: "Demo South", Status: status, Health: "healthy", Import: true, Export: true}}})
		case "/internal/v1/preview":
			var input map[string]any
			json.NewDecoder(r.Body).Decode(&input)
			reply(w, 200, fixturePreview(input["batch_id"].(string), mock))
		case "/internal/v1/generate":
			var input struct {
				Destination string      `json:"destination"`
				Selections  []Selection `json:"selections"`
			}
			json.NewDecoder(r.Body).Decode(&input)
			code := "DEMO-VERIFIED-TEST"
			if !mock {
				code = "AUTHORIZED-TEST-FIXTURE"
			}
			reply(w, 200, Generated{Version: "1", Destination: input.Destination, IsMock: mock, Status: "verified", Code: code, Verified: true, Count: len(input.Selections)})
		default:
			w.WriteHeader(404)
		}
	}))
	t.Cleanup(srv.Close)
	return srv
}
func testApp(t *testing.T, mock bool) *App {
	t.Helper()
	engine := fakeEngine(t, mock)
	a, err := New(Config{Database: filepath.Join(t.TempDir(), "test.sqlite"), EngineURL: engine.URL, EngineSecret: testSecret, Origin: "http://localhost:8090", Workers: 2})
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(a.Close)
	return a
}
func accountUser(t *testing.T, a *App, role string) (User, string) {
	t.Helper()
	id, err := a.CreateUser(context.Background(), ID()+"@example.test", "Test user", "a-secure-test-password-123", role)
	if err != nil {
		t.Fatal(err)
	}
	csrf, token := ID(), ID()
	_, err = a.Store.Exec(context.Background(), "INSERT INTO sessions(token_hash,user_id,csrf,expires_at) VALUES(?,?,?,?)", Hash(token), id, csrf, time.Now().Add(time.Hour).Unix())
	if err != nil {
		t.Fatal(err)
	}
	return User{ID: id, Role: role, CSRF: csrf, Region: "demo"}, token
}
func request(a *App, method, path string, body any, u User, token string, key string) *httptest.ResponseRecorder {
	r := httptest.NewRequest(method, path, bytes.NewBufferString(JSON(body)))
	r.RemoteAddr = "127.0.0.1:40000"
	r.Header.Set("Origin", "http://localhost:8090")
	r.Header.Set("Content-Type", "application/json")
	if token != "" {
		r.AddCookie(&http.Cookie{Name: "sc_session", Value: token})
	}
	if u.CSRF != "" {
		r.Header.Set("X-CSRF-Token", u.CSRF)
	}
	if key != "" {
		r.Header.Set("Idempotency-Key", key)
	}
	w := httptest.NewRecorder()
	a.Handler().ServeHTTP(w, r)
	return w
}
func previewBatch(t *testing.T, a *App, u User, token string) Batch {
	t.Helper()
	w := request(a, "POST", "/api/conversions", PreviewInput{Source: "demo-north", Code: "DEMO-NORTH-START", Destinations: []string{"demo-south"}}, u, token, ID())
	if w.Code != 201 {
		t.Fatalf("preview: %d %s", w.Code, w.Body)
	}
	var b Batch
	json.Unmarshal(w.Body.Bytes(), &b)
	return b
}
func receipt(b Batch) Receipt {
	return Receipt{Version: b.Version, Selected: map[string][]string{"demo-south": {"item-1"}}, Reviewed: map[string][]string{}, Partial: false}
}
func TestAuthPermissionsAndCSRF(t *testing.T) {
	a := testApp(t, true)
	w := request(a, "POST", "/api/register", map[string]any{"email": " TEST@Example.test ", "name": "New user", "password": "a-secure-test-password-123", "age_confirmed": true}, User{}, "", "")
	if w.Code != 200 {
		t.Fatalf("register %d %s", w.Code, w.Body)
	}
	var role string
	var credits int
	a.Store.Row(context.Background(), "SELECT role,real_credits FROM users WHERE email='test@example.test'").Scan(&role, &credits)
	if role != "USER" || credits != 3 {
		t.Fatal(role, credits)
	}
	w = request(a, "POST", "/api/register", map[string]any{"email": "other@example.test", "name": "New", "password": "a-secure-test-password-123", "age_confirmed": true, "role": "SUPER_ADMIN"}, User{}, "", "")
	if w.Code != 400 {
		t.Fatal("public role accepted")
	}
	u, token := accountUser(t, a, "USER")
	w = request(a, "GET", "/api/admin/overview", nil, u, token, "")
	if w.Code != 403 {
		t.Fatal("USER accessed admin")
	}
	w = request(a, "POST", "/api/logout", nil, User{}, token, "")
	if w.Code != 403 {
		t.Fatal("missing CSRF accepted")
	}
	w = request(a, "GET", "/api/account", nil, User{}, "", "")
	if w.Code != 401 {
		t.Fatal("anonymous account access")
	}
	r := httptest.NewRequest("POST", "/api/login", strings.NewReader(`{}`))
	r.Header.Set("Origin", "https://evil.test")
	w = httptest.NewRecorder()
	a.Handler().ServeHTTP(w, r)
	if w.Code != 403 {
		t.Fatal("cross origin accepted")
	}
	a.Store.Exec(context.Background(), "UPDATE users SET enabled=0 WHERE id=?", u.ID)
	w = request(a, "GET", "/api/account", nil, u, token, "")
	if w.Code != 401 {
		t.Fatal("disabled session accepted")
	}
}
func TestOwnershipIdempotencyAndExpiry(t *testing.T) {
	a := testApp(t, true)
	u, token := accountUser(t, a, "USER")
	other, otherToken := accountUser(t, a, "USER")
	b := previewBatch(t, a, u, token)
	w := request(a, "GET", "/api/conversions/"+b.ID, nil, other, otherToken, "")
	if w.Code != 404 {
		t.Fatal("leaked conversion")
	}
	w = request(a, "POST", "/api/conversions/"+b.ID+"/confirm", receipt(b), other, otherToken, ID())
	if w.Code != 404 {
		t.Fatal("other user confirmed")
	}
	in := PreviewInput{Source: "demo-north", Code: "DEMO-NORTH-START", Destinations: []string{"demo-south"}}
	k := ID()
	first := request(a, "POST", "/api/conversions", in, u, token, k)
	second := request(a, "POST", "/api/conversions", in, u, token, k)
	if first.Code != 201 || second.Code != 200 {
		t.Fatal(first.Code, second.Code)
	}
	in.Code = "changed"
	w = request(a, "POST", "/api/conversions", in, u, token, k)
	if w.Code != 409 {
		t.Fatal("idempotency changed payload accepted")
	}
	a.Store.Exec(context.Background(), "UPDATE conversion_batches SET expires_at=0 WHERE id=?", b.ID)
	w = request(a, "POST", "/api/conversions/"+b.ID+"/confirm", receipt(b), u, token, ID())
	if w.Code != 409 {
		t.Fatal("expired preview accepted")
	}
}
func TestMeaningLockPartialAndAmbiguity(t *testing.T) {
	p := fixturePreview("batch", true)
	r := Receipt{Selected: map[string][]string{"demo-south": {"item-1"}}, Reviewed: map[string][]string{}}
	if validateReceipt(p, r) != nil {
		t.Fatal("equivalent rejected")
	}
	p.Destinations[0].Items[0].Decision = "non_equivalent"
	if validateReceipt(p, r) == nil {
		t.Fatal("meaning change accepted")
	}
	p.Destinations[0].Items[0].Decision = "review_required"
	if validateReceipt(p, r) == nil {
		t.Fatal("unreviewed accepted")
	}
	r.Reviewed["demo-south"] = []string{"item-1"}
	if validateReceipt(p, r) != nil {
		t.Fatal("reviewed rejected")
	}
	p.Destinations[0].Items = append(p.Destinations[0].Items, Item{Original: Selection{ID: "missing"}, Decision: "unavailable"})
	if validateReceipt(p, r) == nil {
		t.Fatal("partial unconfirmed")
	}
	r.Partial = true
	if validateReceipt(p, r) != nil {
		t.Fatal("confirmed partial rejected")
	}
}
func TestDemoWorkersAndDuplicateConfirmation(t *testing.T) {
	a := testApp(t, true)
	a.StartWorkers()
	u, token := accountUser(t, a, "USER")
	b := previewBatch(t, a, u, token)
	k := ID()
	w := request(a, "POST", "/api/conversions/"+b.ID+"/confirm", receipt(b), u, token, k)
	if w.Code != 202 {
		t.Fatalf("confirm %d %s", w.Code, w.Body)
	}
	w = request(a, "POST", "/api/conversions/"+b.ID+"/confirm", receipt(b), u, token, k)
	if w.Code != 200 {
		t.Fatal("duplicate confirm", w.Code, w.Body)
	}
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		b, _ = a.load(context.Background(), b.ID, u.ID)
		if b.Status == "complete" {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if b.Status != "complete" || !b.Result["demo-south"].Verified {
		t.Fatalf("worker: %+v", b)
	}
	var credits, reserved, realDebits, demoDebits int
	a.Store.Row(context.Background(), "SELECT real_credits,real_reserved FROM users WHERE id=?", u.ID).Scan(&credits, &reserved)
	a.Store.Row(context.Background(), "SELECT COUNT(*) FROM credit_ledger WHERE user_id=? AND mode='real' AND kind='debit'", u.ID).Scan(&realDebits)
	a.Store.Row(context.Background(), "SELECT COUNT(*) FROM credit_ledger WHERE user_id=? AND mode='demo' AND kind='debit'", u.ID).Scan(&demoDebits)
	if credits != 3 || reserved != 0 || realDebits != 0 || demoDebits != 1 {
		t.Fatal(credits, reserved, realDebits, demoDebits)
	}
}
func creditRace(t *testing.T, a *App) {
	t.Helper()
	u, _ := accountUser(t, a, "USER")
	ctx := context.Background()
	a.Store.Exec(ctx, "UPDATE users SET real_credits=1 WHERE id=?", u.ID)
	ids := make([]string, 12)
	for i := range ids {
		ids[i] = ID()
		_, err := a.Store.Exec(ctx, "INSERT INTO conversion_batches(id,user_id,source,code,request_hash,preview,preview_version,is_mock,status,expires_at,created_at) VALUES(?,?,'test','test','hash','{}','v',0,'preview',?,?)", ids[i], u.ID, time.Now().Add(time.Hour).Unix(), Now())
		if err != nil {
			t.Fatal(err)
		}
	}
	var winners atomic.Int32
	var winner string
	var mu sync.Mutex
	var wg sync.WaitGroup
	for _, id := range ids {
		wg.Add(1)
		go func(batch string) {
			defer wg.Done()
			tx, err := a.Store.DB.BeginTx(ctx, nil)
			if err != nil {
				t.Error(err)
				return
			}
			defer tx.Rollback()
			_, _, err = a.reserve(ctx, tx, u.ID, batch, false)
			if err == nil {
				if err = tx.Commit(); err != nil {
					t.Error(err)
					return
				}
				winners.Add(1)
				mu.Lock()
				winner = batch
				mu.Unlock()
			} else if err != ErrCredits {
				t.Error(err)
			}
		}(id)
	}
	wg.Wait()
	if winners.Load() != 1 {
		t.Fatalf("reservations: %d", winners.Load())
	}
	tx, _ := a.Store.DB.BeginTx(ctx, nil)
	if err := a.settle(ctx, tx, u.ID, winner, true); err != nil {
		t.Fatal(err)
	}
	if err := a.settle(ctx, tx, u.ID, winner, true); err != nil {
		t.Fatal(err)
	}
	tx.Commit()
	var credits, reserved, debits int
	a.Store.Row(ctx, "SELECT real_credits,real_reserved FROM users WHERE id=?", u.ID).Scan(&credits, &reserved)
	a.Store.Row(ctx, "SELECT COUNT(*) FROM credit_ledger WHERE user_id=? AND kind='debit' AND mode='real'", u.ID).Scan(&debits)
	if credits != 0 || reserved != 0 || debits != 1 {
		t.Fatal(credits, reserved, debits)
	}
}
func TestCreditConcurrency(t *testing.T) { creditRace(t, testApp(t, false)) }
func TestPostgresConcurrency(t *testing.T) {
	dsn := os.Getenv("SMARTCONVERT_TEST_DATABASE")
	if dsn == "" {
		t.Skip("set an isolated PostgreSQL URL")
	}
	engine := fakeEngine(t, false)
	a, err := New(Config{Database: dsn, EngineURL: engine.URL, EngineSecret: testSecret, Origin: "http://localhost:8090", Workers: 2})
	if err != nil {
		t.Fatal(err)
	}
	defer a.Close()
	creditRace(t, a)
}
func TestEngineFailureMappingAndTimeout(t *testing.T) {
	for _, tc := range []struct {
		name, body string
		status     int
		want       string
	}{{"down", "", 503, "ENGINE_UNAVAILABLE"}, {"malformed", "{", 200, "ENGINE_INVALID_RESPONSE"}, {"version", `{"version":"2","adapters":[]}`, 200, "ENGINE_SCHEMA_VERSION"}, {"extra", `{"version":"1","adapters":[],"surprise":1}`, 200, "ENGINE_INVALID_RESPONSE"}} {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(tc.status); fmt.Fprint(w, tc.body) }))
			defer srv.Close()
			e := NewEngine(srv.URL, testSecret)
			var h Health
			if err := e.Call(context.Background(), "health", nil, &h); err == nil || err.Error() != tc.want {
				t.Fatal(err)
			}
		})
	}
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		time.Sleep(100 * time.Millisecond)
		reply(w, 200, Health{Version: "1"})
	}))
	defer srv.Close()
	e := NewEngine(srv.URL, testSecret)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Millisecond)
	defer cancel()
	var h Health
	if err := e.Call(ctx, "health", nil, &h); err == nil || err.Error() != "ENGINE_TIMEOUT" {
		t.Fatal(err)
	}
}
func TestRateLimit(t *testing.T) {
	var l Limiter
	for i := 0; i < 5; i++ {
		if !l.Allow("account", 5, time.Minute) {
			t.Fatal("early limit")
		}
	}
	if l.Allow("account", 5, time.Minute) {
		t.Fatal("limit exceeded")
	}
}
func TestAdminRolesPricesAndManualSubscription(t *testing.T) {
	a := testApp(t, true)
	admin, adminToken := accountUser(t, a, "ADMIN")
	owner, ownerToken := accountUser(t, a, "SUPER_ADMIN")
	u, _ := accountUser(t, a, "USER")
	w := request(a, "POST", "/api/admin/users", map[string]any{"id": u.ID, "role": "SUPER_ADMIN", "enabled": true, "credit_adjustment": 0}, admin, adminToken, "")
	if w.Code != 403 {
		t.Fatal("admin promoted super", w.Code, w.Body)
	}
	w = request(a, "POST", "/api/admin/users", map[string]any{"id": owner.ID, "role": "USER", "enabled": false, "credit_adjustment": 0}, owner, ownerToken, "")
	if w.Code != 403 {
		t.Fatal("self demoted")
	}
	w = request(a, "POST", "/api/admin/plans", map[string]any{"name": "Test Plan", "description": "test", "billing_period": "MONTHLY", "duration_days": 30, "conversions": 20, "ngn_minor": 50000, "usd_minor": 600}, admin, adminToken, "")
	if w.Code != 201 {
		t.Fatal(w.Code, w.Body)
	}
	var result map[string]string
	json.Unmarshal(w.Body.Bytes(), &result)
	plan := result["id"]
	body := map[string]any{"plan_id": plan, "ngn_minor": 50000, "usd_minor": 600, "enabled": true}
	w = request(a, "POST", "/api/admin/prices/publish", body, admin, adminToken, "")
	if w.Code != 403 {
		t.Fatal("admin published")
	}
	w = request(a, "POST", "/api/admin/prices/publish", body, owner, ownerToken, "")
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body)
	}
	w = request(a, "POST", "/api/admin/subscriptions", map[string]any{"user_id": u.ID, "plan_id": plan, "currency": "NGN", "status": "ACTIVE"}, owner, ownerToken, "")
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body)
	}
	var subscription map[string]string
	json.Unmarshal(w.Body.Bytes(), &subscription)
	body["ngn_minor"] = 80000
	request(a, "POST", "/api/admin/prices/publish", body, owner, ownerToken, "")
	var amount int64
	a.Store.Row(context.Background(), "SELECT amount FROM subscriptions WHERE id=?", subscription["id"]).Scan(&amount)
	if amount != 50000 {
		t.Fatal("existing price changed", amount)
	}
}
func TestPaymentsSignatureReplayAndDisabled(t *testing.T) {
	a := testApp(t, true)
	w := request(a, "POST", "/api/payment/webhook", map[string]string{}, User{}, "", "")
	if w.Code != 503 {
		t.Fatal("payments enabled")
	}
	body := []byte(`{"id":"test"}`)
	ts := fmt.Sprint(time.Now().Unix())
	sig := "t=" + ts + ",v1=" + signPayment(testSecret, ts, body)
	if !verifyPayment(testSecret, sig, body, time.Now()) {
		t.Fatal("valid signature rejected")
	}
	if verifyPayment(testSecret, sig, []byte("changed"), time.Now()) {
		t.Fatal("tampered accepted")
	}
	if verifyPayment(testSecret, sig, body, time.Now().Add(6*time.Minute)) {
		t.Fatal("replay window accepted")
	}
}
func TestFailureReleasesAndRestartPersists(t *testing.T) {
	a := testApp(t, false)
	u, token := accountUser(t, a, "USER")
	b := previewBatch(t, a, u, token)
	ctx := context.Background()
	tx, _ := a.Store.DB.BeginTx(ctx, nil)
	a.reserve(ctx, tx, u.ID, b.ID, false)
	tx.Commit()
	tx, _ = a.Store.DB.BeginTx(ctx, nil)
	if err := a.settle(ctx, tx, u.ID, b.ID, false); err != nil {
		t.Fatal(err)
	}
	tx.Commit()
	store, err := OpenStore(a.Config.Database)
	if err != nil {
		t.Fatal(err)
	}
	defer store.DB.Close()
	var credits, reserved int
	store.Row(ctx, "SELECT real_credits,real_reserved FROM users WHERE id=?", u.ID).Scan(&credits, &reserved)
	if credits != 3 || reserved != 0 {
		t.Fatal(credits, reserved)
	}
	var status string
	store.Row(ctx, "SELECT status FROM credit_reservations WHERE batch_id=?", b.ID).Scan(&status)
	if status != "RELEASED" {
		t.Fatal(status)
	}
}

func TestGoMeaningLockIndependentOfEngineScore(t *testing.T) {
	p := fixturePreview("batch", true)
	p.Destinations[0].Items[0].Candidate.Side = "under"
	if validateReceipt(p, Receipt{Selected: map[string][]string{"demo-south": {"item-1"}}, Reviewed: map[string][]string{}}) == nil {
		t.Fatal("engine mislabeled a different outcome as equivalent")
	}
}
func TestDevelopmentRecoveryAndRevocation(t *testing.T) {
	a := testApp(t, true)
	a.Config.DevelopmentEmailDir = filepath.Join(t.TempDir(), "mail")
	u, token := accountUser(t, a, "USER")
	var email string
	a.Store.Row(context.Background(), "SELECT email FROM users WHERE id=?", u.ID).Scan(&email)
	w := request(a, "POST", "/api/recovery/request", map[string]string{"email": email}, User{}, "", "")
	if w.Code != 202 {
		t.Fatal(w.Code, w.Body)
	}
	entries, _ := os.ReadDir(a.Config.DevelopmentEmailDir)
	if len(entries) != 1 {
		t.Fatal("mail not prepared")
	}
	raw, _ := os.ReadFile(filepath.Join(a.Config.DevelopmentEmailDir, entries[0].Name()))
	var mail EmailMessage
	json.Unmarshal(raw, &mail)
	parts := strings.Split(mail.Body, "token=")
	if len(parts) != 2 {
		t.Fatal("reset link missing")
	}
	resetToken := parts[1]
	body := map[string]string{"token": resetToken, "password": "a-new-secure-password-123"}
	w = request(a, "POST", "/api/recovery/reset", body, User{}, "", "")
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body)
	}
	w = request(a, "GET", "/api/account", nil, u, token, "")
	if w.Code != 401 {
		t.Fatal("old session retained")
	}
	w = request(a, "POST", "/api/recovery/reset", body, User{}, "", "")
	if w.Code != 422 {
		t.Fatal("single use violated")
	}
}

func TestCancelledPreviewUsesNoCredit(t *testing.T) {
	a := testApp(t, true)
	u, token := accountUser(t, a, "USER")
	b := previewBatch(t, a, u, token)
	w := request(a, "POST", "/api/conversions/"+b.ID+"/cancel", map[string]bool{}, u, token, "")
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body)
	}
	w = request(a, "POST", "/api/conversions/"+b.ID+"/confirm", receipt(b), u, token, ID())
	if w.Code != 409 {
		t.Fatal("cancelled preview confirmed", w.Code)
	}
	var credits, reserved, debits int
	a.Store.Row(context.Background(), "SELECT real_credits,real_reserved FROM users WHERE id=?", u.ID).Scan(&credits, &reserved)
	a.Store.Row(context.Background(), "SELECT COUNT(*) FROM credit_ledger WHERE user_id=? AND kind='debit'", u.ID).Scan(&debits)
	if credits != 3 || reserved != 0 || debits != 0 {
		t.Fatal(credits, reserved, debits)
	}
}

func TestCrashRecoveryPreservesVerifiedDestination(t *testing.T) {
	a := testApp(t, true)
	u, token := accountUser(t, a, "USER")
	b := previewBatch(t, a, u, token)
	w := request(a, "POST", "/api/conversions/"+b.ID+"/confirm", receipt(b), u, token, ID())
	if w.Code != 202 {
		t.Fatal(w.Code, w.Body)
	}
	ctx := context.Background()
	saved := Generated{Version: "1", Destination: "demo-south", IsMock: true, Status: "verified", Code: "DEMO-PRESERVED-RECEIPT", Verified: true, Count: 1}
	// These are precisely the durable rows present after an interruption between
	// destination verification and atomic batch/ledger completion.
	a.Store.Exec(ctx, "UPDATE jobs SET status='running' WHERE batch_id=?", b.ID)
	a.Store.Exec(ctx, "UPDATE conversion_batches SET status='running' WHERE id=?", b.ID)
	a.Store.Exec(ctx, "UPDATE conversion_destinations SET status='verified',result=? WHERE batch_id=? AND destination='demo-south'", JSON(saved), b.ID)
	a.StartWorkers()
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		b, _ = a.load(ctx, b.ID, u.ID)
		if b.Status == "complete" {
			break
		}
		time.Sleep(20 * time.Millisecond)
	}
	if b.Status != "complete" || b.Result["demo-south"].Code != saved.Code {
		t.Fatal("verified peer was regenerated or lost", b.Status, b.Result)
	}
	var debits int
	a.Store.Row(ctx, "SELECT COUNT(*) FROM credit_ledger WHERE user_id=? AND kind='debit' AND mode='demo'", u.ID).Scan(&debits)
	if debits != 1 {
		t.Fatal("recovery duplicated or lost debit", debits)
	}
}

func TestBootstrapOwnerHasSeparatePublicPasswordPolicy(t *testing.T) {
	a := testApp(t, true)
	ctx := context.Background()
	if _, err := a.CreateUser(ctx, "short-public@example.test", "Member", "dev-pass", "USER"); err == nil {
		t.Fatal("public signup accepted short password")
	}
	id, err := a.BootstrapOwner(ctx, "owner-policy@example.test", "Owner", "dev-pass")
	if err != nil {
		t.Fatal(err)
	}
	var role string
	a.Store.Row(ctx, "SELECT role FROM users WHERE id=?", id).Scan(&role)
	if role != "SUPER_ADMIN" {
		t.Fatal(role)
	}
	if _, err = a.BootstrapOwner(ctx, "other-owner@example.test", "Owner", "another-dev-password"); err == nil {
		t.Fatal("bootstrap created a second initial owner")
	}
}
