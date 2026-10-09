package app

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"
)

func TestOutputValidationProtectsSelectionsOnlyResults(t *testing.T) {
	d := fixturePreview("test", true).Destinations[0]
	chosen := []Selection{*d.Items[0].Candidate}
	g := Generated{Version: "1", Destination: d.ID, IsMock: true, Status: "matched", Verified: true, Count: 1, Selections: chosen}
	if !validGenerated(g, d, chosen) {
		t.Fatal("valid matched output rejected")
	}
	for _, mutate := range []func(*Generated){
		func(g *Generated) { g.Code = "FAKE" },
		func(g *Generated) { g.Count = 2 },
		func(g *Generated) { g.IsMock = false },
		func(g *Generated) { g.Verified = false },
		func(g *Generated) { g.Selections = nil },
		func(g *Generated) {
			g.Selections = append([]Selection(nil), g.Selections...)
			g.Selections[0].EventID = "other-event"
		},
		func(g *Generated) {
			g.Selections = append([]Selection(nil), g.Selections...)
			g.Selections[0].Side = "under"
		},
	} {
		bad := g
		mutate(&bad)
		if validGenerated(bad, d, chosen) {
			t.Fatalf("accepted altered output: %+v", bad)
		}
	}
}

func TestMatchingOnlyDestinationPersistsWithoutRealDebit(t *testing.T) {
	a := testApp(t, true)
	base := fakeEngine(t, true)
	engine := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/internal/v1/health":
			reply(w, 200, Health{Version: "1", Adapters: []Adapter{
				{ID: "demo-north", Status: "mock", Health: "healthy", Import: true},
				{ID: "demo-south", Status: "mock", Health: "healthy", Match: true},
			}})
		case "/internal/v1/generate":
			var input struct {
				Destination string      `json:"destination"`
				Selections  []Selection `json:"selections"`
			}
			json.NewDecoder(r.Body).Decode(&input)
			reply(w, 200, Generated{Version: "1", Destination: input.Destination, IsMock: true,
				Status: "matched", Verified: true, Count: len(input.Selections), Selections: input.Selections})
		default:
			base.Config.Handler.ServeHTTP(w, r)
		}
	}))
	t.Cleanup(engine.Close)
	a.Engine = NewEngine(engine.URL, testSecret)
	u, token := accountUser(t, a, "USER")
	b := previewBatch(t, a, u, token)
	w := request(a, "POST", "/api/conversions/"+b.ID+"/confirm", receipt(b), u, token, ID())
	if w.Code != 202 {
		t.Fatalf("confirm %d %s", w.Code, w.Body)
	}
	a.process(context.Background(), b.ID, u.ID)
	b, err := a.load(context.Background(), b.ID, u.ID)
	if err != nil || b.Status != "complete" || b.Result["demo-south"].Status != "matched" || b.Result["demo-south"].Code != "" {
		t.Fatalf("matching-only receipt not persisted: %+v %v", b, err)
	}
	var credits, reserved int
	a.Store.Row(context.Background(), "SELECT real_credits,real_reserved FROM users WHERE id=?", u.ID).Scan(&credits, &reserved)
	if credits != 3 || reserved != 0 {
		t.Fatal("matching-only mock consumed real allowance", credits, reserved)
	}
}

func TestUnverifiedBookmakerCannotBeEnabled(t *testing.T) {
	a := testApp(t, true)
	u, token := accountUser(t, a, "SUPER_ADMIN")
	w := request(a, "POST", "/api/admin/adapters", map[string]any{"id": "football-com", "enabled": true, "regions": []string{"NG"}}, u, token, "")
	if w.Code != 422 {
		t.Fatalf("unavailable brand accepted: %d %s", w.Code, w.Body)
	}
	w = request(a, "POST", "/api/conversions", PreviewInput{Source: "football-com", Code: "XB979957", Destinations: []string{"sportybet"}}, u, token, ID())
	if w.Code != 422 {
		t.Fatalf("real code accepted by mock pipeline: %d %s", w.Code, w.Body)
	}
	var rows int
	a.Store.Row(context.Background(), "SELECT COUNT(*) FROM conversion_batches WHERE user_id=?", u.ID).Scan(&rows)
	if rows != 0 {
		t.Fatal("unsupported attempt created a successful history record")
	}
}

func TestSourcePreviewCannotReturnDifferentDestination(t *testing.T) {
	a := testApp(t, true)
	base := fakeEngine(t, true)
	engine := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/internal/v1/preview" {
			base.Config.Handler.ServeHTTP(w, r)
			return
		}
		var input struct {
			Batch string `json:"batch_id"`
		}
		json.NewDecoder(r.Body).Decode(&input)
		p := fixturePreview(input.Batch, true)
		p.Destinations[0].ID = "demo-north"
		reply(w, 200, p)
	}))
	t.Cleanup(engine.Close)
	a.Engine = NewEngine(engine.URL, testSecret)
	u, token := accountUser(t, a, "USER")
	w := request(a, "POST", "/api/conversions", PreviewInput{Source: "demo-north", Code: "DEMO-NORTH-START", Destinations: []string{"demo-south"}}, u, token, ID())
	if w.Code != 502 {
		t.Fatalf("unexpected destination accepted %d %s", w.Code, w.Body)
	}
}

func TestBookmakerErrorSurvivesInternalAPI(t *testing.T) {
	server := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		reply(w, 422, map[string]string{"error": "INVALID_BOOKING_CODE", "version": "1"})
	}))
	defer server.Close()
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	err := NewEngine(server.URL, testSecret).Call(ctx, "parse", map[string]string{"code": "bad"}, &Preview{})
	if err == nil || err.Error() != "INVALID_BOOKING_CODE" {
		t.Fatal(err)
	}
}
