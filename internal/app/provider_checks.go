package app

import (
	"net/http"
	"time"
)

type ProviderProbe struct {
	OK      bool   `json:"ok"`
	Error   string `json:"error"`
	Records int    `json:"records,omitempty"`
}

type ProviderCheck struct {
	Version        string           `json:"version"`
	Provider       string           `json:"provider"`
	Environment    string           `json:"environment"`
	CheckedAt      string           `json:"checked_at"`
	Configured     bool             `json:"configured"`
	Authorized     bool             `json:"authorized"`
	LiveVerified   bool             `json:"live_verified"`
	Status         string           `json:"status"`
	Catalogue      ProviderProbe    `json:"catalogue"`
	Authentication ProviderProbe    `json:"authentication"`
	Usage          map[string]int64 `json:"usage"`
}

var providerErrors = []string{"PROVIDER_KEY_REQUIRED", "PROVIDER_UNAVAILABLE", "PROVIDER_RATE_LIMITED", "PROVIDER_INVALID_RESPONSE", "PROVIDER_AUTH_FAILED", "PROVIDER_PERMISSION_REQUIRED", "PROVIDER_OUTCOME_UNKNOWN", "PROVIDER_CONFIGURATION_INVALID", "PROVIDER_QUOTA_EXHAUSTED", "PROVIDER_REQUEST_REJECTED", "PROVIDER_ENDPOINT_UNAVAILABLE"}

func (c ProviderCheck) valid(id, environment string) bool {
	checked, err := time.Parse(time.RFC3339Nano, c.CheckedAt)
	if err != nil || time.Since(checked) > time.Minute || time.Until(checked) > time.Minute || c.Version != "1" || c.Provider != id || c.Environment != environment || c.LiveVerified {
		return false
	}
	if c.Status != "AWAITING_API_KEY" && c.Status != "AUTHENTICATED_UNVERIFIED" && !contains(providerErrors, c.Status) {
		return false
	}
	for _, probe := range []ProviderProbe{c.Catalogue, c.Authentication} {
		if probe.OK && probe.Error != "" || !probe.OK && !contains(providerErrors, probe.Error) || probe.Records < 0 || probe.Records > 10000 {
			return false
		}
	}
	if !c.Configured && c.Authentication.OK || !c.Authentication.OK && len(c.Usage) > 0 {
		return false
	}
	for field, value := range c.Usage {
		if !contains([]string{"daily_limit", "daily_remaining", "monthly_limit", "monthly_remaining", "per_minute_limit", "minute_remaining", "credits_remaining", "remaining", "used", "limit"}, field) || value < 0 || value > 9007199254740991 {
			return false
		}
	}
	return true
}

func (a *App) checkProvider(w http.ResponseWriter, r *http.Request) {
	if current(r).Role != "SUPER_ADMIN" {
		fail(w, 403, "FORBIDDEN", "Testing a provider connection requires super-admin access.")
		return
	}
	id := r.PathValue("id")
	var environment string
	if !contains([]string{"betrelay", "betloy", "mybetcode"}, id) || a.Store.Row(r.Context(), "SELECT environment FROM provider_config WHERE id=?", id).Scan(&environment) != nil {
		fail(w, 404, "NOT_FOUND", "Provider not found.")
		return
	}
	var result ProviderCheck
	if err := a.Engine.Call(r.Context(), "providers/check", map[string]any{"provider": id, "environment": environment}, &result); err != nil {
		fail(w, 422, err.Error(), "The connection check could not finish. Check the private engine and provider configuration.")
		return
	}
	if !result.valid(id, environment) {
		fail(w, 502, "INVALID_PROVIDER_CHECK", "The engine returned an invalid connection report.")
		return
	}
	tx, err := a.Store.DB.BeginTx(r.Context(), nil)
	if err != nil {
		fail(w, 503, "DATABASE_UNAVAILABLE", "Please try again.")
		return
	}
	defer tx.Rollback()
	_, err = tx.ExecContext(r.Context(), a.Store.Q("UPDATE provider_config SET last_check=? WHERE id=?"), JSON(result), id)
	if err == nil {
		err = a.audit(r.Context(), tx, current(r).ID, "provider.check", id, w.Header().Get("X-Request-ID"), nil, map[string]string{"status": result.Status, "environment": result.Environment})
	}
	if err != nil || tx.Commit() != nil {
		fail(w, 503, "DATABASE_UNAVAILABLE", "Please try again.")
		return
	}
	reply(w, 200, result)
}
