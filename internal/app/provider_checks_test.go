package app

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync/atomic"
	"testing"
	"time"
)

func diagnosticFixture() ProviderCheck {
	return ProviderCheck{Version: "1", Provider: "betrelay", Environment: "sandbox", CheckedAt: time.Now().UTC().Format(time.RFC3339Nano), Status: "AWAITING_API_KEY", Catalogue: ProviderProbe{OK: true, Records: 12}, Authentication: ProviderProbe{Error: "PROVIDER_KEY_REQUIRED"}, Usage: map[string]int64{}}
}

func TestProviderChecksAreOwnerOnlySavedAndDoNotEnableConversions(t *testing.T) {
	a := testApp(t, true)
	ctx := context.Background()
	owner, token := accountUser(t, a, "SUPER_ADMIN")
	admin, adminToken := accountUser(t, a, "ADMIN")
	member, memberToken := accountUser(t, a, "USER")
	var calls atomic.Int32
	engine := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/internal/v1/providers/check" || r.Method != "POST" || r.Header.Get("Authorization") != "Bearer "+testSecret {
			t.Error("unexpected provider operation", r.URL.Path)
			w.WriteHeader(500)
			return
		}
		var input struct{ Provider, Environment string }
		if json.NewDecoder(r.Body).Decode(&input) != nil || input.Provider != "betrelay" || input.Environment != "sandbox" {
			t.Error("wrong provider or environment")
		}
		calls.Add(1)
		reply(w, 200, diagnosticFixture())
	}))
	defer engine.Close()
	a.Engine = NewEngine(engine.URL, testSecret)
	path := "/api/admin/providers/betrelay/check"
	for _, credentials := range []struct {
		user  User
		token string
	}{{admin, adminToken}, {member, memberToken}} {
		if w := request(a, "POST", path, map[string]any{}, credentials.user, credentials.token, ""); w.Code != 403 {
			t.Fatal("non-owner tested a private provider", w.Code)
		}
	}
	if w := request(a, "POST", path, map[string]any{}, User{}, "", ""); w.Code != 401 {
		t.Fatal("anonymous connection check", w.Code)
	}
	if calls.Load() != 0 {
		t.Fatal("unauthorized network calls")
	}
	w := request(a, "POST", path, map[string]any{}, owner, token, "")
	if w.Code != 200 {
		t.Fatal(w.Code, w.Body)
	}
	var enabled, credits int
	var saved string
	if err := a.Store.Row(ctx, "SELECT enabled,last_check FROM provider_config WHERE id='betrelay'").Scan(&enabled, &saved); err != nil {
		t.Fatal(err)
	}
	if enabled != 0 || !strings.Contains(saved, "AWAITING_API_KEY") {
		t.Fatal("diagnostics enabled a provider or were not saved")
	}
	if err := a.Store.Row(ctx, "SELECT real_credits FROM users WHERE id=?", owner.ID).Scan(&credits); err != nil || credits != 3 {
		t.Fatal("check consumed credits", err, credits)
	}
	var count int
	if err := a.Store.Row(ctx, "SELECT COUNT(*) FROM conversion_batches").Scan(&count); err != nil || count != 0 {
		t.Fatal("check created a conversion", err)
	}
	if err := a.Store.Row(ctx, "SELECT COUNT(*) FROM audit_log WHERE action='provider.check'").Scan(&count); err != nil || count != 1 {
		t.Fatal("check audit missing", err, count)
	}
	configs := a.providerConfigurations(ctx)
	for _, config := range configs {
		if config["id"] == "betrelay" && config["last_check"] == nil {
			t.Fatal("saved check missing after reload")
		}
	}
	if w = request(a, "POST", "/api/admin/providers", map[string]any{"id": "betrelay", "environment": "live", "enabled": false}, owner, token, ""); w.Code != 200 {
		t.Fatal(w.Code, w.Body)
	}
	if err := a.Store.Row(ctx, "SELECT last_check FROM provider_config WHERE id='betrelay'").Scan(&saved); err != nil || saved != "" {
		t.Fatal("old environment retained its check", err)
	}
}

func TestProviderDiagnosticCannotClaimLiveOrLeakUnexpectedData(t *testing.T) {
	for _, mutation := range []func(*ProviderCheck){
		func(c *ProviderCheck) { c.LiveVerified = true },
		func(c *ProviderCheck) { c.Provider = "mybetcode" },
		func(c *ProviderCheck) { c.Environment = "live" },
		func(c *ProviderCheck) { c.CheckedAt = time.Now().Add(-time.Hour).Format(time.RFC3339) },
		func(c *ProviderCheck) { c.Status = "private-provider-key" },
		func(c *ProviderCheck) { c.Authentication.Error = "private-provider-key" },
		func(c *ProviderCheck) { c.Usage = map[string]int64{"api_key": 123} },
		func(c *ProviderCheck) { c.Catalogue.Records = 10001 },
	} {
		c := diagnosticFixture()
		mutation(&c)
		if c.valid("betrelay", "sandbox") {
			t.Fatal("invalid report accepted", c)
		}
	}
	c := diagnosticFixture()
	if !c.valid("betrelay", "sandbox") {
		t.Fatal("valid connection report rejected")
	}
}
