package app

import (
	"context"
	"database/sql"
	"encoding/json"
	"github.com/miikese/smartconvert/migrations"
	"net/http"
	"net/url"
	"regexp"
	"strings"
)

type SystemSettings struct {
	FreeLimit        int   `json:"free_limit"`
	MaxDestinations  int   `json:"max_destinations"`
	PreviewPerMinute int   `json:"preview_per_minute"`
	ReminderDays     []int `json:"reminder_days"`
	RemindersEnabled bool  `json:"reminders_enabled"`
}
type Bookmaker struct {
	ID      string          `json:"id"`
	Name    string          `json:"name"`
	Company string          `json:"company"`
	Website string          `json:"website"`
	Enabled bool            `json:"enabled"`
	Support []SupportRecord `json:"support"`
}
type SupportRecord struct {
	Region   string `json:"region"`
	Provider string `json:"provider"`
	Status   string `json:"status"`
	Import   bool   `json:"import_capable"`
	Markets  bool   `json:"market_data_capable"`
	Match    bool   `json:"matching_capable"`
	Export   bool   `json:"export_capable"`
	Readback bool   `json:"readback_capable"`
	Evidence string `json:"evidence_url"`
	Checked  string `json:"checked_at"`
	Note     string `json:"note"`
}

func seedBookmakers(ctx context.Context, tx *sql.Tx, s *Store) error {
	raw, err := migrations.Files.ReadFile("bookmakers.json")
	if err != nil {
		return err
	}
	var seed []struct {
		ID, Name, Region, Source, Status, Note string
		Support                                []SupportRecord `json:"support"`
	}
	if err = json.Unmarshal(raw, &seed); err != nil {
		return err
	}
	for _, b := range seed {
		if _, err = tx.ExecContext(ctx, s.Q("INSERT INTO bookmakers(id,name,created_at) VALUES(?,?,?) ON CONFLICT DO NOTHING"), b.ID, b.Name, Now()); err != nil {
			return err
		}
		if _, err = tx.ExecContext(ctx, s.Q("INSERT INTO bookmaker_support(bookmaker_id,region,provider,status,evidence_url,checked_at,note) VALUES(?,?,'research',?,?,?,?) ON CONFLICT DO NOTHING"), b.ID, b.Region, b.Status, b.Source, "2026-10-09", b.Note); err != nil {
			return err
		}

		for _, support := range b.Support {
			if _, err = tx.ExecContext(ctx, s.Q("INSERT INTO bookmaker_support(bookmaker_id,region,provider,status,import_capable,market_data_capable,matching_capable,export_capable,readback_capable,evidence_url,checked_at,note) VALUES(?,?,?,?,?,?,?,?,?,?,?,?) ON CONFLICT DO NOTHING"), b.ID, support.Region, support.Provider, support.Status, boolInt(support.Import), boolInt(support.Markets), boolInt(support.Match), boolInt(support.Export), boolInt(support.Readback), support.Evidence, support.Checked, support.Note); err != nil {
				return err
			}
		}
	}
	return nil
}
func (a *App) systemSettings(ctx context.Context) (SystemSettings, error) {
	var s SystemSettings
	var raw string
	var enabled int
	err := a.Store.Row(ctx, "SELECT free_limit,max_destinations,preview_per_minute,reminder_days,reminders_enabled FROM application_settings WHERE id=1").Scan(&s.FreeLimit, &s.MaxDestinations, &s.PreviewPerMinute, &raw, &enabled)
	if err != nil {
		return s, err
	}
	err = json.Unmarshal([]byte(raw), &s.ReminderDays)
	s.RemindersEnabled = enabled == 1
	return s, err
}
func (a *App) adminSystemSettings(w http.ResponseWriter, r *http.Request) {
	if current(r).Role != "SUPER_ADMIN" {
		fail(w, 403, "FORBIDDEN", "A super-admin must approve system settings.")
		return
	}
	var in SystemSettings
	if !decode(w, r, &in) {
		return
	}
	if in.FreeLimit < 0 || in.FreeLimit > 1000 || in.MaxDestinations < 1 || in.MaxDestinations > 64 || in.PreviewPerMinute < 1 || in.PreviewPerMinute > 120 || len(in.ReminderDays) > 10 {
		fail(w, 422, "INVALID_SETTINGS", "Check usage limits and reminder days.")
		return
	}
	seen := map[int]bool{}
	for _, d := range in.ReminderDays {
		if d < 1 || d > 30 || seen[d] {
			fail(w, 422, "INVALID_SETTINGS", "Reminder days must be unique numbers from 1 to 30.")
			return
		}
		seen[d] = true
	}
	before, err := a.systemSettings(r.Context())
	if err != nil {
		fail(w, 503, "DATABASE_UNAVAILABLE", "Please try again.")
		return
	}
	tx, err := a.Store.DB.BeginTx(r.Context(), nil)
	if err != nil {
		fail(w, 503, "DATABASE_UNAVAILABLE", "Please try again.")
		return
	}
	defer tx.Rollback()
	_, err = tx.ExecContext(r.Context(), a.Store.Q("UPDATE application_settings SET free_limit=?,max_destinations=?,preview_per_minute=?,reminder_days=?,reminders_enabled=? WHERE id=1"), in.FreeLimit, in.MaxDestinations, in.PreviewPerMinute, JSON(in.ReminderDays), boolInt(in.RemindersEnabled))
	if err == nil {
		err = a.audit(r.Context(), tx, current(r).ID, "settings.update", "system", w.Header().Get("X-Request-ID"), before, in)
	}
	if err != nil || tx.Commit() != nil {
		fail(w, 503, "DATABASE_UNAVAILABLE", "Please try again.")
		return
	}
	reply(w, 200, in)
}
func (a *App) bookmakers(ctx context.Context) ([]Bookmaker, error) {
	rows, err := a.Store.Rows(ctx, "SELECT id,name,company,website,enabled FROM bookmakers ORDER BY name")
	if err != nil {
		return nil, err
	}
	out := []Bookmaker{}
	indices := map[string]int{}
	for rows.Next() {
		var b Bookmaker
		var enabled int
		if err = rows.Scan(&b.ID, &b.Name, &b.Company, &b.Website, &enabled); err != nil {
			rows.Close()
			return nil, err
		}
		b.Enabled = enabled == 1
		b.Support = []SupportRecord{}
		indices[b.ID] = len(out)
		out = append(out, b)
	}
	err = rows.Err()
	rows.Close()
	if err != nil {
		return nil, err
	}
	rows, err = a.Store.Rows(ctx, "SELECT bookmaker_id,region,provider,status,import_capable,market_data_capable,matching_capable,export_capable,readback_capable,evidence_url,checked_at,note FROM bookmaker_support ORDER BY bookmaker_id,region,provider")
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	for rows.Next() {
		var id string
		var s SupportRecord
		var im, ma, mt, ex, rb int
		if err = rows.Scan(&id, &s.Region, &s.Provider, &s.Status, &im, &ma, &mt, &ex, &rb, &s.Evidence, &s.Checked, &s.Note); err != nil {
			return nil, err
		}
		s.Import = im == 1
		s.Markets = ma == 1
		s.Match = mt == 1
		s.Export = ex == 1
		s.Readback = rb == 1
		i, ok := indices[id]
		if ok {
			out[i].Support = append(out[i].Support, s)
		}
	}
	return out, rows.Err()
}
func (a *App) registeredHealth(ctx context.Context, h Health) (Health, error) {
	books, err := a.bookmakers(ctx)
	if err != nil {
		return h, err
	}
	known := map[string]int{}

	for i, ad := range h.Adapters {
		known[ad.ID] = i
		if ad.Region == "" || ad.Region == "unconfigured" {
			continue
		}
		provider, status := "authorized-gateway", "AWAITING_API"
		if ad.Status == "mock" {
			provider = "local-demo"
			status = "DEMO_ONLY"
		} else if ad.Status == "live" && ad.Health == "healthy" {
			status = "PARTIAL"
			if ad.Import && ad.Export {
				status = "VERIFIED_LIVE"
			}
		}
		if _, err = a.Store.Exec(ctx, "INSERT INTO bookmakers(id,name,created_at) VALUES(?,?,?) ON CONFLICT DO NOTHING", ad.ID, ad.Name, Now()); err != nil {
			return h, err
		}
		if _, err = a.Store.Exec(ctx, "INSERT INTO bookmaker_support(bookmaker_id,region,provider,status,import_capable,market_data_capable,matching_capable,export_capable,readback_capable,evidence_url,checked_at,note) VALUES(?,?,?,?,?,?,?,?,?,'',?,?) ON CONFLICT(bookmaker_id,region,provider) DO UPDATE SET status=excluded.status,import_capable=excluded.import_capable,market_data_capable=excluded.market_data_capable,matching_capable=excluded.matching_capable,export_capable=excluded.export_capable,readback_capable=excluded.readback_capable,checked_at=excluded.checked_at,note=excluded.note", ad.ID, ad.Region, provider, status, boolInt(ad.Import), boolInt(ad.Match), boolInt(ad.Match), boolInt(ad.Export), boolInt(ad.Export), Now(), ad.Note); err != nil {
			return h, err
		}
	}

	for _, b := range books {
		i, ok := known[b.ID]
		if !ok {
			h.Adapters = append(h.Adapters, Adapter{ID: b.ID, Name: b.Name, Status: "unavailable", Health: "unavailable", Region: "unconfirmed", Markets: []string{}, Note: "Authorized access and independent live verification required."})
			i = len(h.Adapters) - 1
		}
		if !b.Enabled {
			h.Adapters[i].Status = "disabled"
			h.Adapters[i].Import = false
			h.Adapters[i].Export = false
			h.Adapters[i].Match = false
		}
	}
	return h, nil
}

var registryID = regexp.MustCompile(`^[a-z0-9][a-z0-9-]{1,79}$`)

func (a *App) adminBookmaker(w http.ResponseWriter, r *http.Request) {
	if current(r).Role != "SUPER_ADMIN" {
		fail(w, 403, "FORBIDDEN", "A super-admin must approve bookmaker records.")
		return
	}
	var in struct {
		ID      string `json:"id"`
		Name    string `json:"name"`
		Company string `json:"company"`
		Website string `json:"website"`
		Enabled bool   `json:"enabled"`
	}
	if !decode(w, r, &in) {
		return
	}
	u, e := url.Parse(in.Website)
	if !registryID.MatchString(in.ID) || len(strings.TrimSpace(in.Name)) < 2 || len(in.Name) > 100 || len(in.Company) > 200 || len(in.Website) > 500 || (in.Website != "" && (e != nil || u.Scheme != "https" || u.Host == "" || u.User != nil)) {
		fail(w, 422, "INVALID_BOOKMAKER", "Use a unique identifier, name and optional HTTPS website.")
		return
	}
	tx, err := a.Store.DB.BeginTx(r.Context(), nil)
	if err != nil {
		fail(w, 503, "DATABASE_UNAVAILABLE", "Please try again.")
		return
	}
	defer tx.Rollback()
	var before any
	var prior string
	var enabled int
	if tx.QueryRowContext(r.Context(), a.Store.Q("SELECT name,enabled FROM bookmakers WHERE id=?"), in.ID).Scan(&prior, &enabled) == nil {
		before = map[string]any{"name": prior, "enabled": enabled == 1}
	}
	_, err = tx.ExecContext(r.Context(), a.Store.Q("INSERT INTO bookmakers(id,name,company,website,enabled,created_at) VALUES(?,?,?,?,?,?) ON CONFLICT(id) DO UPDATE SET name=excluded.name,company=excluded.company,website=excluded.website,enabled=excluded.enabled"), in.ID, in.Name, in.Company, in.Website, boolInt(in.Enabled), Now())
	if err == nil {
		_, err = tx.ExecContext(r.Context(), a.Store.Q("INSERT INTO bookmaker_support(bookmaker_id,region,provider,status,checked_at,note) VALUES(?,'unconfirmed','research','AWAITING_API',?,'No verified integration installed') ON CONFLICT DO NOTHING"), in.ID, Now())
	}
	if err == nil {
		err = a.audit(r.Context(), tx, current(r).ID, "bookmaker.configure", in.ID, w.Header().Get("X-Request-ID"), before, in)
	}
	if err != nil || tx.Commit() != nil {
		fail(w, 503, "DATABASE_UNAVAILABLE", "Please try again.")
		return
	}
	reply(w, 200, map[string]bool{"ok": true})
}
func (a *App) registryAllowed(ctx context.Context, id string) bool {
	var enabled int
	err := a.Store.Row(ctx, "SELECT enabled FROM bookmakers WHERE id=?", id).Scan(&enabled)
	return err == sql.ErrNoRows || (err == nil && enabled == 1)
}
func (a *App) adminProviders(w http.ResponseWriter, r *http.Request) {
	if current(r).Role != "SUPER_ADMIN" {
		fail(w, 403, "FORBIDDEN", "A super-admin must approve provider configuration.")
		return
	}
	var in struct {
		ID          string `json:"id"`
		Enabled     bool   `json:"enabled"`
		Environment string `json:"environment"`
	}
	if !decode(w, r, &in) {
		return
	}
	if !contains([]string{"betrelay", "betloy", "mybetcode"}, in.ID) || (in.Environment != "sandbox" && in.Environment != "live") {
		fail(w, 422, "INVALID_PROVIDER", "Choose an installed provider and environment.")
		return
	}
	tx, err := a.Store.DB.BeginTx(r.Context(), nil)
	if err != nil {
		fail(w, 503, "DATABASE_UNAVAILABLE", "Please try again.")
		return
	}
	defer tx.Rollback()
	var oldEnabled int
	var oldEnv string
	if tx.QueryRowContext(r.Context(), a.Store.Q("SELECT enabled,environment FROM provider_config WHERE id=?"), in.ID).Scan(&oldEnabled, &oldEnv) != nil {
		fail(w, 404, "NOT_FOUND", "Provider not found.")
		return
	}
	_, err = tx.ExecContext(r.Context(), a.Store.Q("UPDATE provider_config SET enabled=?,environment=?,last_check='' WHERE id=?"), boolInt(in.Enabled), in.Environment, in.ID)
	if err == nil {
		err = a.audit(r.Context(), tx, current(r).ID, "provider.configure", in.ID, w.Header().Get("X-Request-ID"), map[string]any{"enabled": oldEnabled == 1, "environment": oldEnv}, in)
	}
	if err != nil || tx.Commit() != nil {
		fail(w, 503, "DATABASE_UNAVAILABLE", "Please try again.")
		return
	}
	reply(w, 200, map[string]bool{"ok": true})
}
func (a *App) discoverProvider(w http.ResponseWriter, r *http.Request) {
	if current(r).Role != "SUPER_ADMIN" {
		fail(w, 403, "FORBIDDEN", "Provider discovery requires super-admin access.")
		return
	}
	id := r.PathValue("id")
	var enabled int
	var environment string
	if a.Store.Row(r.Context(), "SELECT enabled,environment FROM provider_config WHERE id=?", id).Scan(&enabled, &environment) != nil || enabled != 1 {
		fail(w, 422, "PROVIDER_DISABLED", "Enable the provider before requesting its catalogue.")
		return
	}
	var result ProviderDiscovery
	if err := a.Engine.Call(r.Context(), "providers/discover", map[string]any{"provider": id, "environment": environment}, &result); err != nil {
		fail(w, 422, err.Error(), "Discovery unavailable. Check server-side credentials and provider permission.")
		return
	}
	tx, err := a.Store.DB.BeginTx(r.Context(), nil)
	if err != nil {
		fail(w, 503, "DATABASE_UNAVAILABLE", "Please try again.")
		return
	}
	defer tx.Rollback()
	for _, b := range result.Bookmakers {
		if !registryID.MatchString(b.ID) || len(b.Name) < 2 || len(b.Name) > 100 || len(b.Region) > 40 || b.Region == "" {
			fail(w, 502, "INVALID_CATALOGUE", "Provider returned an invalid bookmaker record.")
			return
		}
		_, err = tx.ExecContext(r.Context(), a.Store.Q("INSERT INTO bookmakers(id,name,created_at) VALUES(?,?,?) ON CONFLICT DO NOTHING"), b.ID, b.Name, Now())
		if err != nil {
			break
		}
		_, err = tx.ExecContext(r.Context(), a.Store.Q("INSERT INTO bookmaker_support(bookmaker_id,region,provider,status,import_capable,market_data_capable,matching_capable,export_capable,readback_capable,evidence_url,checked_at,note) VALUES(?,?,?,'AWAITING_API',?,?,?,?,?,?,?,?) ON CONFLICT(bookmaker_id,region,provider) DO UPDATE SET import_capable=excluded.import_capable,market_data_capable=excluded.market_data_capable,matching_capable=excluded.matching_capable,export_capable=excluded.export_capable,readback_capable=excluded.readback_capable,checked_at=excluded.checked_at,note=excluded.note"), b.ID, b.Region, id, boolInt(b.Import), boolInt(b.Markets), boolInt(b.Match), boolInt(b.Export), boolInt(b.Readback), result.Source, Now(), "Provider-advertised capabilities; not independently live verified")
		if err != nil {
			break
		}
	}
	if err == nil {
		err = a.audit(r.Context(), tx, current(r).ID, "provider.discover", id, w.Header().Get("X-Request-ID"), nil, map[string]int{"records": len(result.Bookmakers)})
	}
	if err != nil || tx.Commit() != nil {
		fail(w, 503, "DATABASE_UNAVAILABLE", "Please try again.")
		return
	}
	reply(w, 200, result)
}
func (a *App) providerConfigurations(ctx context.Context) []map[string]any {
	out := []map[string]any{}
	rows, err := a.Store.Rows(ctx, "SELECT id,enabled,environment,note,last_check FROM provider_config ORDER BY id")
	if err != nil {
		return out
	}
	defer rows.Close()
	for rows.Next() {
		var id, environment, note, rawCheck string
		var enabled int
		if rows.Scan(&id, &enabled, &environment, &note, &rawCheck) == nil {
			var lastCheck *ProviderCheck
			if rawCheck != "" {
				_ = json.Unmarshal([]byte(rawCheck), &lastCheck)
			}
			out = append(out, map[string]any{"id": id, "enabled": enabled == 1, "environment": environment, "note": note, "last_check": lastCheck})
		}
	}
	return out
}
func (a *App) analytics(ctx context.Context) map[string]any {
	out := map[string]any{"batches": []map[string]any{}, "failures": []map[string]string{}}
	rows, err := a.Store.Rows(ctx, "SELECT status,is_mock,COUNT(*) FROM conversion_batches GROUP BY status,is_mock")
	if err == nil {
		items := []map[string]any{}
		for rows.Next() {
			var status string
			var mock, count int
			if rows.Scan(&status, &mock, &count) == nil {
				items = append(items, map[string]any{"status": status, "is_mock": mock == 1, "count": count})
			}
		}
		rows.Close()
		out["batches"] = items
	}
	rows, err = a.Store.Rows(ctx, "SELECT d.batch_id,d.destination,d.status,d.result FROM conversion_destinations d WHERE d.status IN ('failed','outcome_unknown') ORDER BY d.batch_id DESC LIMIT 100")
	if err == nil {
		items := []map[string]string{}
		for rows.Next() {
			var id, dest, status, raw string
			if rows.Scan(&id, &dest, &status, &raw) == nil {
				var g Generated
				json.Unmarshal([]byte(raw), &g)
				items = append(items, map[string]string{"batch_id": id, "destination": dest, "status": status, "error": g.Error})
			}
		}
		rows.Close()
		out["failures"] = items
	}
	return out
}

func (a *App) regionAllowed(ctx context.Context, id, region string) bool {
	var enabled int
	var raw string
	err := a.Store.Row(ctx, "SELECT enabled,regions FROM adapter_config WHERE id=?", id).Scan(&enabled, &raw)
	if err == sql.ErrNoRows {
		return true
	}
	if err != nil || enabled != 1 {
		return false
	}
	var regions []string
	if json.Unmarshal([]byte(raw), &regions) != nil {
		return false
	}
	return contains(regions, region)
}

type ProviderStatus struct {
	ID          string `json:"id"`
	Configured  bool   `json:"configured"`
	Environment string `json:"environment"`
	Authorized  bool   `json:"authorized"`
	Status      string `json:"status"`
}
type DiscoveredBookmaker struct {
	ID       string `json:"id"`
	Name     string `json:"name"`
	Region   string `json:"region"`
	Import   bool   `json:"import_capable"`
	Markets  bool   `json:"market_data_capable"`
	Match    bool   `json:"matching_capable"`
	Export   bool   `json:"export_capable"`
	Readback bool   `json:"readback_capable"`
}
type ProviderDiscovery struct {
	Version    string                `json:"version"`
	Provider   string                `json:"provider"`
	Source     string                `json:"source"`
	Bookmakers []DiscoveredBookmaker `json:"bookmakers"`
}
