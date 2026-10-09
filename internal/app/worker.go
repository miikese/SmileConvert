package app

import (
	"context"
	"encoding/json"
	"strings"
	"time"
)

func (a *App) StartWorkers() {
	ctx, cancel := context.WithCancel(context.Background())
	a.cancel = cancel
	// Deterministic mock exports may safely resume; interrupted live generation is never blindly repeated.
	a.Store.Exec(ctx, "UPDATE jobs SET status='queued' WHERE status='running' AND batch_id IN (SELECT id FROM conversion_batches WHERE is_mock=1)")
	a.Store.Exec(ctx, "UPDATE conversion_batches SET status='support_required' WHERE is_mock=0 AND status='running'")
	a.Store.Exec(ctx, "UPDATE jobs SET status='support_required' WHERE status='running'")
	for i := 0; i < a.Config.Workers; i++ {
		a.wg.Add(1)
		go func() {
			defer a.wg.Done()
			ticker := time.NewTicker(time.Second)
			defer ticker.Stop()
			for {
				select {
				case <-ctx.Done():
					return
				default:
				}
				var id, user string
				err := a.Store.Row(ctx, "SELECT j.batch_id,b.user_id FROM jobs j JOIN conversion_batches b ON b.id=j.batch_id WHERE j.status='queued' AND j.attempts<3 ORDER BY j.updated_at LIMIT 1").Scan(&id, &user)
				if err == nil {
					res, e := a.Store.Exec(ctx, "UPDATE jobs SET status='running',attempts=attempts+1,updated_at=? WHERE batch_id=? AND status='queued'", Now(), id)
					if e == nil {
						n, _ := res.RowsAffected()
						if n == 1 {
							a.process(ctx, id, user)
							continue
						}
					}
				}
				select {
				case <-ctx.Done():
					return
				case <-ticker.C:
				case <-a.wake:
				}
			}
		}()
	}
}
func (a *App) process(parent context.Context, id, user string) {
	ctx, cancel := context.WithTimeout(parent, 30*time.Second)
	defer cancel()
	b, err := a.load(ctx, id, user)
	if err != nil {
		return
	}
	a.Store.Exec(ctx, "UPDATE conversion_batches SET status='running' WHERE id=?", id)
	var enabled int
	a.Store.Row(ctx, "SELECT enabled FROM users WHERE id=?", user).Scan(&enabled)
	var creditKind, subscription string
	a.Store.Row(ctx, "SELECT kind,subscription_id FROM credit_reservations WHERE batch_id=?", id).Scan(&creditKind, &subscription)
	if creditKind == "subscription" {
		var status string
		var expiry int64
		if a.Store.Row(ctx, "SELECT status,expires_at FROM subscriptions WHERE id=?", subscription).Scan(&status, &expiry) != nil || status != "ACTIVE" || expiry <= time.Now().Unix() {
			enabled = 0
		}
	}
	results := b.Result
	if results == nil {
		results = map[string]Generated{}
	}
	for _, d := range b.Preview.Destinations {
		if _, ok := results[d.ID]; !ok {
			var saved string
			if a.Store.Row(ctx, "SELECT result FROM conversion_destinations WHERE batch_id=? AND destination=?", id, d.ID).Scan(&saved) == nil && saved != "{}" {
				var previous Generated
				if json.Unmarshal([]byte(saved), &previous) == nil {
					results[d.ID] = previous
				}
			}
		}
		if old, ok := results[d.ID]; ok && old.Verified {
			continue
		}
		g := Generated{Version: "1", Destination: d.ID, IsMock: d.IsMock, Status: "skipped"}
		chosen := []Selection{}
		if b.Receipt != nil {
			for _, item := range d.Items {
				if contains(b.Receipt.Selected[d.ID], item.Original.ID) && item.Candidate != nil {
					chosen = append(chosen, *item.Candidate)
				}
			}
		}
		if len(chosen) == 0 {
			results[d.ID] = g
			continue
		}
		if enabled != 1 {
			g.Status = "failed"
			g.Error = "ACCOUNT_DISABLED"
			results[d.ID] = g
			continue
		}
		err = a.Engine.Call(ctx, "generate", map[string]any{"version": "1", "request_id": ID(), "batch_id": b.ID, "destination": d.ID, "selections": chosen, "operation_id": b.ID + "-" + d.ID}, &g)
		if err != nil {
			g = Generated{Version: "1", Destination: d.ID, IsMock: d.IsMock, Status: "failed", Error: err.Error()}
			if !d.IsMock && (err.Error() == "ENGINE_TIMEOUT" || err.Error() == "ENGINE_UNAVAILABLE" || err.Error() == "ENGINE_INVALID_RESPONSE") {
				g.Status = "outcome_unknown"
			}
		} else if !validGenerated(g, d, chosen) {
			g.Status = "failed"
			g.Verified = false
			g.Code = ""
			g.Selections = nil
			g.Error = "GENERATION_UNVERIFIED"
		}
		results[d.ID] = g
		// Each destination is persisted immediately, preserving verified peers during later failures/restarts.
		persist, c := context.WithTimeout(context.Background(), 5*time.Second)
		a.Store.Exec(persist, "UPDATE conversion_destinations SET status=?,result=? WHERE batch_id=? AND destination=?", g.Status, JSON(g), id, d.ID)

		c()
	}
	success, realSuccess, failed, unknown := 0, 0, 0, false
	for _, g := range results {
		if g.Verified {
			success++
			if !g.IsMock {
				realSuccess++
			}
		} else if g.Status == "outcome_unknown" {
			unknown = true
		} else if g.Status != "skipped" {
			failed++
		}
	}
	status := "failed"
	if success > 0 {
		status = "complete"
		if failed > 0 || unknown {
			status = "partial"
		}
	} else if unknown {
		status = "support_required"
	}
	persist, c := context.WithTimeout(context.Background(), 5*time.Second)
	defer c()
	tx, err := a.Store.DB.BeginTx(persist, nil)
	if err != nil {
		return
	}
	defer tx.Rollback()
	if success > 0 || !unknown {
		if err = a.settle(persist, tx, user, id, success > 0 && (b.Mock || realSuccess > 0)); err != nil {
			return
		}
	}
	if success > 0 && realSuccess == 0 && !b.Mock {
		if _, err = tx.ExecContext(persist, a.Store.Q("INSERT INTO credit_ledger(id,user_id,batch_id,kind,mode,amount,created_at) VALUES(?,?,?,'debit','demo',0,?) ON CONFLICT DO NOTHING"), ID(), user, id, Now()); err != nil {
			return
		}
	}
	_, err = tx.ExecContext(persist, a.Store.Q("UPDATE conversion_batches SET status=?,result=? WHERE id=?"), status, JSON(results), id)
	if err != nil {
		return
	}
	_, err = tx.ExecContext(persist, a.Store.Q("UPDATE jobs SET status=?,updated_at=? WHERE batch_id=?"), status, Now(), id)
	if err != nil {
		return
	}
	if err = tx.Commit(); err != nil {
		return
	}
	title := "Conversion finished"
	body := "Your reviewed results are ready in your history."
	if b.Mock {
		body = "Your demo export is ready. Your real conversion credits are unchanged."
	}
	if success == 0 {
		title = "Conversion needs attention"
		body = "No destination output was verified. Open the conversion for details."
	}
	a.logError(a.notify(persist, user, title, body))
}

// A matching-only result is successful only when every returned selection is
// exactly the candidate saved in the confirmed receipt. It cannot carry a code.
func validGenerated(g Generated, d Destination, chosen []Selection) bool {
	if !g.Verified || g.Destination != d.ID || g.Count != len(chosen) || g.IsMock != d.IsMock {
		return false
	}
	if g.Status == "matched" {
		return g.Code == "" && len(g.Selections) == len(chosen) && JSON(g.Selections) == JSON(chosen)
	}
	return g.Status == "verified" && len(g.Selections) == 0 && g.Code != "" && (g.IsMock == strings.HasPrefix(g.Code, "DEMO-"))
}

// Preserve explicit receipt JSON for audit/support and future authorized reconciliation.
func decodeReceipt(raw string) (Receipt, error) {
	var r Receipt
	err := json.Unmarshal([]byte(raw), &r)
	return r, err
}
