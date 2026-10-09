package app

import (
	"context"
	"encoding/json"
	"errors"
	"math/big"
	"net/http"
	"regexp"
	"strings"
	"time"
)

var idempotencyPattern = regexp.MustCompile(`^[a-zA-Z0-9_-]{8,128}$`)

type PreviewInput struct {
	Source       string   `json:"source"`
	Code         string   `json:"code"`
	Destinations []string `json:"destinations"`
	All          bool     `json:"all_supported"`
}
type Receipt struct {
	Version  string              `json:"preview_version"`
	Selected map[string][]string `json:"selected"`
	Reviewed map[string][]string `json:"reviewed"`
	Partial  bool                `json:"partial_confirmed"`
}
type Batch struct {
	ID            string               `json:"id"`
	UserID        string               `json:"-"`
	Source        string               `json:"source"`
	Code          string               `json:"-"`
	Preview       Preview              `json:"preview"`
	Version       string               `json:"preview_version"`
	Mock          bool                 `json:"is_mock"`
	Status        string               `json:"status"`
	Result        map[string]Generated `json:"results"`
	Expires       int64                `json:"expires_at"`
	Created       string               `json:"created_at"`
	MaximumCharge int                  `json:"maximum_charge"`
	ChargeUnit    string               `json:"charge_unit"`
	Receipt       *Receipt             `json:"receipt,omitempty"`
}

func (a *App) load(ctx context.Context, id, user string) (Batch, error) {
	var b Batch
	var preview, result string
	var mock int
	err := a.Store.Row(ctx, "SELECT id,user_id,source,code,preview,preview_version,is_mock,status,result,expires_at,created_at FROM conversion_batches WHERE id=? AND user_id=?", id, user).Scan(&b.ID, &b.UserID, &b.Source, &b.Code, &preview, &b.Version, &mock, &b.Status, &result, &b.Expires, &b.Created)
	if err != nil {
		return b, err
	}
	b.Mock = mock == 1
	b.ChargeUnit = "successful_live_batch"
	json.Unmarshal([]byte(preview), &b.Preview)
	if !b.Mock {
		for _, d := range b.Preview.Destinations {
			if d.CodeCapable == nil || *d.CodeCapable {
				b.MaximumCharge = 1
				break
			}
		}
	}
	json.Unmarshal([]byte(result), &b.Result)
	if b.Result == nil {
		b.Result = map[string]Generated{}
	}
	var raw string
	if a.Store.Row(ctx, "SELECT payload FROM review_receipts WHERE batch_id=?", id).Scan(&raw) == nil {
		var receipt Receipt
		json.Unmarshal([]byte(raw), &receipt)
		b.Receipt = &receipt
	}
	return b, nil
}
func (a *App) batch(w http.ResponseWriter, r *http.Request) {
	b, err := a.load(r.Context(), r.PathValue("id"), current(r).ID)
	if err != nil {
		fail(w, 404, "NOT_FOUND", "Conversion not found.")
		return
	}
	reply(w, 200, b)
}
func (a *App) existing(ctx context.Context, user, key, operation, hash string) (string, error) {
	var batch, stored string
	err := a.Store.Row(ctx, "SELECT batch_id,payload_hash FROM idempotency WHERE user_id=? AND key=? AND operation=?", user, key, operation).Scan(&batch, &stored)
	if err == nil && stored != hash {
		return "", errors.New("IDEMPOTENCY_CONFLICT")
	}
	return batch, err
}
func (a *App) preview(w http.ResponseWriter, r *http.Request) {
	u := current(r)
	settings, settingsErr := a.systemSettings(r.Context())
	if settingsErr != nil {
		fail(w, 503, "DATABASE_UNAVAILABLE", "System settings unavailable.")
		return
	}
	if !a.Limiter.Allow("preview:"+u.ID, settings.PreviewPerMinute, time.Minute) {
		fail(w, 429, "RATE_LIMITED", "Please wait before inspecting another slip.")
		return
	}
	var in PreviewInput
	if !decode(w, r, &in) {
		return
	}
	key := r.Header.Get("Idempotency-Key")
	if !idempotencyPattern.MatchString(key) || len(in.Code) > 16000 || len(in.Code) < 1 || (!in.All && len(in.Destinations) < 1) || len(in.Destinations) > settings.MaxDestinations {
		fail(w, 422, "INVALID_CONVERSION", "Check the code and destinations.")
		return
	}
	hash := Hash(JSON(in))
	if id, err := a.existing(r.Context(), u.ID, key, "preview", hash); err == nil {
		b, _ := a.load(r.Context(), id, u.ID)
		reply(w, 200, b)
		return
	} else if err.Error() == "IDEMPOTENCY_CONFLICT" {
		fail(w, 409, "IDEMPOTENCY_CONFLICT", "Use a new request key for changed input.")
		return
	}
	// Only installed, enabled adapters in the user's configured region may be selected.
	var h Health
	if err := a.Engine.Call(r.Context(), "health", nil, &h); err != nil {
		fail(w, 503, err.Error(), "The matching service is temporarily unavailable.")
		return
	}
	allowed := map[string]Adapter{}
	for _, ad := range h.Adapters {
		if (ad.Status == "mock" || ad.Status == "live") && ad.Health == "healthy" && a.registryAllowed(r.Context(), ad.ID) {
			allowed[ad.ID] = ad
		}
	}
	if in.All {
		in.Destinations = []string{}
		for _, ad := range h.Adapters {
			if ad.ID != in.Source && (ad.Export || ad.Match) && ad.Status == allowed[in.Source].Status && (ad.Region == "" || ad.Status == "mock" || ad.Region == u.Region) && ad.Health == "healthy" && a.registryAllowed(r.Context(), ad.ID) && a.regionAllowed(r.Context(), ad.ID, u.Region) {
				in.Destinations = append(in.Destinations, ad.ID)
			}
		}
		if len(in.Destinations) == 0 || len(in.Destinations) > settings.MaxDestinations {
			fail(w, 422, "NO_COMPATIBLE_DESTINATIONS", "No compatible verified destinations, or the configured destination limit was exceeded.")
			return
		}
	}
	ids := append([]string{in.Source}, in.Destinations...)
	seen := map[string]bool{}
	for i, id := range ids {
		ad, ok := allowed[id]
		if (a.Config.Production && ad.Status == "mock") || !ok || (i > 0 && (!(ad.Export || ad.Match) || seen[id])) || (i == 0 && !ad.Import) {
			fail(w, 422, "ADAPTER_UNAVAILABLE", "Choose available source and destination bookmakers.")
			return
		}
		if i > 0 && (ad.Status == "mock") != (allowed[in.Source].Status == "mock") {
			fail(w, 422, "MIXED_ADAPTER_MODES", "Mock and real bookmakers cannot be mixed in one conversion.")
			return
		}
		if ad.Status == "live" && ad.Region != "" && ad.Region != u.Region {
			fail(w, 422, "REGION_UNAVAILABLE", "Choose your configured region before converting.")
			return
		}
		seen[id] = true
		var enabled int
		var regions string
		if a.Store.Row(r.Context(), "SELECT enabled,regions FROM adapter_config WHERE id=?", id).Scan(&enabled, &regions) == nil {
			var list []string
			json.Unmarshal([]byte(regions), &list)
			regionOK := false
			for _, v := range list {
				if v == u.Region {
					regionOK = true
				}
			}
			if enabled != 1 || !regionOK {
				fail(w, 422, "REGION_UNAVAILABLE", "This bookmaker is unavailable in your selected region.")
				return
			}
		}
	}
	id := ID()
	var p Preview
	err := a.Engine.Call(r.Context(), "preview", map[string]any{"version": "1", "request_id": w.Header().Get("X-Request-ID"), "batch_id": id, "source": in.Source, "code": in.Code, "destinations": in.Destinations}, &p)
	if err != nil {
		fail(w, 422, err.Error(), "The booking code could not be retrieved from the selected source. Check its validity and availability.")
		return
	}
	if p.BatchID != id || len(p.Original) < 1 || len(p.Original) > 30 || len(p.Destinations) != len(in.Destinations) {
		fail(w, 502, "ENGINE_INVALID_RESPONSE", "The matching service returned an invalid preview.")
		return
	}
	returned := map[string]bool{}
	for _, d := range p.Destinations {
		if !contains(in.Destinations, d.ID) || returned[d.ID] || len(d.Items) != len(p.Original) || d.IsMock != (allowed[d.ID].Status == "mock") {
			fail(w, 502, "ENGINE_INVALID_RESPONSE", "The matching service returned an invalid destination.")
			return
		}
		if d.CodeCapable != nil && *d.CodeCapable && !allowed[d.ID].Export {
			fail(w, 502, "ENGINE_INVALID_RESPONSE", "Unverified export capability.")
			return
		}
		returned[d.ID] = true
		for i, item := range d.Items {
			if JSON(item.Original) != JSON(p.Original[i]) {
				fail(w, 502, "ENGINE_INVALID_RESPONSE", "The matching service changed the source selections.")
				return
			}
		}
	}
	mock := true
	for _, d := range p.Destinations {
		mock = mock && d.IsMock
	}
	if p.IsMock != mock {
		fail(w, 502, "ENGINE_INVALID_RESPONSE", "The matching service returned an invalid status.")
		return
	}
	version := Hash(JSON(p))
	tx, err := a.Store.DB.BeginTx(r.Context(), nil)
	if err != nil {
		fail(w, 503, "DATABASE_UNAVAILABLE", "Please try again.")
		return
	}
	defer tx.Rollback()
	_, err = tx.ExecContext(r.Context(), a.Store.Q("INSERT INTO conversion_batches(id,user_id,source,code,request_hash,preview,preview_version,is_mock,status,expires_at,created_at) VALUES(?,?,?,?,?,?,?,?,'preview',?,?)"), id, u.ID, in.Source, in.Code, hash, JSON(p), version, boolInt(mock), time.Now().Add(15*time.Minute).Unix(), Now())
	if err == nil {
		_, err = tx.ExecContext(r.Context(), a.Store.Q("INSERT INTO idempotency(user_id,key,operation,payload_hash,batch_id) VALUES(?,?,'preview',?,?)"), u.ID, key, hash, id)
	}
	for _, d := range p.Destinations {
		if err != nil {
			break
		}
		_, err = tx.ExecContext(r.Context(), a.Store.Q("INSERT INTO conversion_destinations(batch_id,destination,status) VALUES(?,?,'preview')"), id, d.ID)
		for _, item := range d.Items {
			if err != nil {
				break
			}
			_, err = tx.ExecContext(r.Context(), a.Store.Q("INSERT INTO conversion_items(batch_id,destination,item_id,decision,payload) VALUES(?,?,?,?,?)"), id, d.ID, item.Original.ID, item.Decision, JSON(item))
		}
	}
	if err != nil {
		tx.Rollback()
		if existing, e := a.existing(r.Context(), u.ID, key, "preview", hash); e == nil {
			b, _ := a.load(r.Context(), existing, u.ID)
			reply(w, 200, b)
			return
		}
		fail(w, 409, "REQUEST_CONFLICT", "Try again with a new request key.")
		return
	}
	if err = tx.Commit(); err != nil {
		fail(w, 503, "DATABASE_UNAVAILABLE", "Please try again.")
		return
	}
	b, _ := a.load(r.Context(), id, u.ID)
	reply(w, 201, b)
}
func boolInt(b bool) int {
	if b {
		return 1
	}
	return 0
}
func contains(s []string, id string) bool {
	for _, v := range s {
		if v == id {
			return true
		}
	}
	return false
}
func validateReceipt(p Preview, receipt Receipt) error {
	if len(receipt.Selected) == 0 {
		return errors.New("EMPTY_SELECTION")
	}
	partial := false
	total := 0
	known := map[string]bool{}
	for _, d := range p.Destinations {
		known[d.ID] = true
		chosen := receipt.Selected[d.ID]
		if len(chosen) != len(d.Items) {
			partial = true
		}
		seen := map[string]bool{}
		for _, id := range chosen {
			if seen[id] {
				return errors.New("DUPLICATE_SELECTION")
			}
			seen[id] = true
			found := false
			for _, item := range d.Items {
				if item.Original.ID == id {
					found = true
					if item.Candidate == nil || !sameMeaning(item.Original, *item.Candidate) || (item.Decision != "equivalent" && item.Decision != "review_required") {
						return errors.New("MEANING_LOCK")
					}
					if item.Decision == "review_required" && !contains(receipt.Reviewed[d.ID], id) {
						return errors.New("REVIEW_REQUIRED")
					}
					total++
				}
			}
			if !found {
				return errors.New("INVALID_SELECTION")
			}
		}
	}
	for id := range receipt.Selected {
		if !known[id] {
			return errors.New("INVALID_DESTINATION")
		}
	}
	for id, rows := range receipt.Reviewed {
		if !known[id] {
			return errors.New("INVALID_DESTINATION")
		}
		for _, row := range rows {
			if !contains(receipt.Selected[id], row) {
				return errors.New("INVALID_REVIEW")
			}
		}
	}
	if total < 1 {
		return errors.New("EMPTY_SELECTION")
	}
	if partial && !receipt.Partial {
		return errors.New("PARTIAL_CONFIRMATION_REQUIRED")
	}
	return nil
}
func (a *App) confirm(w http.ResponseWriter, r *http.Request) {
	u := current(r)
	var receipt Receipt
	if !decode(w, r, &receipt) {
		return
	}
	key := r.Header.Get("Idempotency-Key")
	if !idempotencyPattern.MatchString(key) {
		fail(w, 422, "IDEMPOTENCY_REQUIRED", "A request key is required.")
		return
	}
	b, err := a.load(r.Context(), r.PathValue("id"), u.ID)
	if err != nil {
		fail(w, 404, "NOT_FOUND", "Conversion not found.")
		return
	}
	hash := Hash(b.ID + JSON(receipt))
	if id, e := a.existing(r.Context(), u.ID, key, "confirm", hash); e == nil {
		existing, _ := a.load(r.Context(), id, u.ID)
		reply(w, 200, existing)
		return
	} else if e.Error() == "IDEMPOTENCY_CONFLICT" {
		fail(w, 409, "IDEMPOTENCY_CONFLICT", "The same request key cannot change your selections.")
		return
	}
	if b.Status != "preview" || receipt.Version != b.Version || b.Expires <= time.Now().Unix() {
		fail(w, 409, "PREVIEW_EXPIRED", "Inspect the slip again before confirming.")
		return
	}
	if err = validateReceipt(b.Preview, receipt); err != nil {
		fail(w, 422, err.Error(), "Review the selected items and confirm any exclusions.")
		return
	}
	// Re-fetch the authoritative preview; confirmation never trusts client scores or selection IDs.
	var fresh Preview
	dests := []string{}
	for _, d := range b.Preview.Destinations {
		dests = append(dests, d.ID)
	}
	if err = a.Engine.Call(r.Context(), "preview", map[string]any{"version": "1", "request_id": w.Header().Get("X-Request-ID"), "batch_id": b.ID, "source": b.Source, "code": b.Code, "destinations": dests}, &fresh); err != nil {
		fail(w, 503, err.Error(), "Availability could not be rechecked. No credit has been used.")
		return
	}
	if Hash(JSON(fresh)) != b.Version {
		fail(w, 409, "PREVIEW_CHANGED", "The slip changed. Inspect it again before confirming.")
		return
	}
	// Regional disablement takes effect even after a preview was created.
	for _, id := range append([]string{b.Source}, dests...) {
		var enabled int
		var raw string
		if !a.registryAllowed(r.Context(), id) {
			fail(w, 409, "ADAPTER_DISABLED", "Bookmaker availability changed.")
			return
		}
		if a.Store.Row(r.Context(), "SELECT enabled,regions FROM adapter_config WHERE id=?", id).Scan(&enabled, &raw) == nil {
			var regions []string
			json.Unmarshal([]byte(raw), &regions)
			if enabled == 0 || !contains(regions, u.Region) {
				fail(w, 409, "ADAPTER_DISABLED", "Availability changed. Inspect the slip again.")
				return
			}
		}
	}
	tx, err := a.Store.DB.BeginTx(r.Context(), nil)
	if err != nil {
		fail(w, 503, "DATABASE_UNAVAILABLE", "Please try again.")
		return
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(r.Context(), a.Store.Q("UPDATE conversion_batches SET status='queued',confirmed_at=? WHERE id=? AND user_id=? AND status='preview' AND expires_at>?"), Now(), b.ID, u.ID, time.Now().Unix())
	if err != nil {
		fail(w, 503, "DATABASE_UNAVAILABLE", "Please try again.")
		return
	}
	n, _ := res.RowsAffected()
	if n != 1 {
		fail(w, 409, "ALREADY_CONFIRMED", "This preview was already confirmed.")
		return
	}
	chargeable := false
	for _, d := range b.Preview.Destinations {
		if len(receipt.Selected[d.ID]) > 0 && (d.CodeCapable == nil || *d.CodeCapable) {
			chargeable = true
		}
	}
	kind, sub, err := a.reserve(r.Context(), tx, u.ID, b.ID, b.Mock, !chargeable)
	if err != nil {
		code := "DATABASE_UNAVAILABLE"
		status := 503
		if errors.Is(err, ErrCredits) {
			code = "NO_CREDITS"
			status = 402
		}
		fail(w, status, code, "No available real conversion credit. Demo exports remain free.")
		return
	}
	for _, step := range []struct {
		q    string
		args []any
	}{
		{"UPDATE conversion_batches SET credit_kind=?,credit_subscription=? WHERE id=?", []any{kind, sub, b.ID}},
		{"INSERT INTO review_receipts(batch_id,preview_version,payload,confirmed_at) VALUES(?,?,?,?)", []any{b.ID, b.Version, JSON(receipt), Now()}},
		{"INSERT INTO idempotency(user_id,key,operation,payload_hash,batch_id) VALUES(?,?,'confirm',?,?)", []any{u.ID, key, hash, b.ID}},
		{"INSERT INTO jobs(batch_id,status,updated_at) VALUES(?,'queued',?)", []any{b.ID, Now()}},
	} {
		if _, err = tx.ExecContext(r.Context(), a.Store.Q(step.q), step.args...); err != nil {
			fail(w, 409, "REQUEST_CONFLICT", "Try again with the same request key.")
			return
		}
	}
	if err = tx.Commit(); err != nil {
		fail(w, 503, "DATABASE_UNAVAILABLE", "Please try again.")
		return
	}
	select {
	case a.wake <- struct{}{}:
	default:
	}
	b, _ = a.load(r.Context(), b.ID, u.ID)
	reply(w, 202, b)
}
func (a *App) history(w http.ResponseWriter, r *http.Request) {
	rows, err := a.Store.Rows(r.Context(), "SELECT id,source,status,is_mock,created_at FROM conversion_batches WHERE user_id=? ORDER BY created_at DESC LIMIT 100", current(r).ID)
	if err != nil {
		fail(w, 503, "DATABASE_UNAVAILABLE", "Please try again.")
		return
	}
	defer rows.Close()
	items := []map[string]any{}
	q := strings.ToLower(strings.TrimSpace(r.URL.Query().Get("q")))
	for rows.Next() {
		var id, source, status, date string
		var mock int
		rows.Scan(&id, &source, &status, &mock, &date)
		if q != "" && !strings.Contains(strings.ToLower(id+source+status+date), q) {
			continue
		}
		items = append(items, map[string]any{"id": id, "source": source, "status": status, "is_mock": mock == 1, "created_at": date})
	}
	reply(w, 200, items)
}
func (a *App) cancelBatch(w http.ResponseWriter, r *http.Request) {
	res, err := a.Store.Exec(r.Context(), "UPDATE conversion_batches SET status='cancelled' WHERE id=? AND user_id=? AND status='preview'", r.PathValue("id"), current(r).ID)
	if err != nil {
		fail(w, 503, "DATABASE_UNAVAILABLE", "Please try again.")
		return
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		fail(w, 409, "CANNOT_CANCEL", "Only unconfirmed previews may be cancelled.")
		return
	}
	reply(w, 200, map[string]bool{"ok": true})
}
func (a *App) retry(w http.ResponseWriter, r *http.Request) {
	b, err := a.load(r.Context(), r.PathValue("id"), current(r).ID)
	if err != nil {
		fail(w, 404, "NOT_FOUND", "Conversion not found.")
		return
	}
	if b.Status != "failed" && b.Status != "partial" {
		fail(w, 409, "NOT_RETRYABLE", "Only definite failures can be retried. Unknown outcomes require reconciliation.")
		return
	}
	if !b.Mock {
		fail(w, 409, "LIVE_RETRY_UNAVAILABLE", "No authorized live reconciliation adapter is installed.")
		return
	}
	tx, err := a.Store.DB.BeginTx(r.Context(), nil)
	if err != nil {
		fail(w, 503, "DATABASE_UNAVAILABLE", "Please try again.")
		return
	}
	defer tx.Rollback()
	res, err := tx.ExecContext(r.Context(), a.Store.Q("UPDATE conversion_batches SET status='queued' WHERE id=? AND user_id=? AND status IN ('failed','partial')"), b.ID, current(r).ID)
	if err != nil {
		fail(w, 503, "DATABASE_UNAVAILABLE", "Please try again.")
		return
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		fail(w, 409, "ALREADY_QUEUED", "A retry is already pending.")
		return
	}
	_, err = tx.ExecContext(r.Context(), a.Store.Q("UPDATE credit_reservations SET status='RESERVED' WHERE batch_id=? AND kind='demo' AND status='RELEASED'"), b.ID)
	if err != nil {
		fail(w, 503, "DATABASE_UNAVAILABLE", "Please try again.")
		return
	}
	_, err = tx.ExecContext(r.Context(), a.Store.Q("UPDATE jobs SET status='queued',attempts=0,updated_at=? WHERE batch_id=?"), Now(), b.ID)
	if err != nil || tx.Commit() != nil {
		fail(w, 503, "DATABASE_UNAVAILABLE", "Please try again.")
		return
	}
	select {
	case a.wake <- struct{}{}:
	default:
	}
	reply(w, 202, map[string]bool{"ok": true})
}

func sameMeaning(a, b Selection) bool {
	if a.Sport != b.Sport || a.Period != b.Period || a.Market != b.Market || a.Side != b.Side || a.Subject != b.Subject || a.Statistic != b.Statistic || a.Settlement == nil || b.Settlement == nil || *a.Settlement == "" || *a.Settlement != *b.Settlement {
		return false
	}
	if a.Line == nil || b.Line == nil {
		return a.Line == nil && b.Line == nil
	}
	x, ok := new(big.Rat).SetString(*a.Line)
	if !ok {
		return false
	}
	y, ok := new(big.Rat).SetString(*b.Line)
	return ok && x.Cmp(y) == 0
}
