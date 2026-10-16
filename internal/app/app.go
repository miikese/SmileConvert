package app

import (
	"context"
	"encoding/json"
	"errors"
	"github.com/miikese/smartconvert/web"
	"golang.org/x/crypto/bcrypt"
	"io/fs"
	"log"
	"net"
	"net/http"
	"net/url"
	"strings"
	"sync"
	"time"
)

type Config struct {
	Listen, Database, EngineURL, EngineSecret, Origin, PaymentSecret, DevelopmentEmailDir string
	Production, TestPayments, OwnerSetup                                                  bool
	Workers                                                                               int
}
type bucket struct {
	start time.Time
	count int
}
type Limiter struct {
	mu      sync.Mutex
	entries map[string]bucket
}

func (l *Limiter) Allow(key string, max int, window time.Duration) bool {
	l.mu.Lock()
	defer l.mu.Unlock()
	if l.entries == nil {
		l.entries = map[string]bucket{}
	}
	now := time.Now()
	b := l.entries[key]
	if now.Sub(b.start) > window {
		b = bucket{start: now}
	}
	if b.count >= max {
		return false
	}
	b.count++
	if len(l.entries) > 10000 {
		for k, v := range l.entries {
			if now.Sub(v.start) > time.Hour {
				delete(l.entries, k)
			}
		}
		if len(l.entries) > 10000 {
			return false
		}
	}
	l.entries[key] = b
	return true
}

type App struct {
	Config    Config
	Store     *Store
	Engine    *Engine
	Limiter   Limiter
	dummyHash string
	cancel    context.CancelFunc
	wg        sync.WaitGroup
	wake      chan struct{}
}

func New(c Config) (*App, error) {
	if len(c.EngineSecret) < 32 || strings.Contains(c.EngineSecret, "replace-with") {
		return nil, errors.New("ENGINE_SECRET must be at least 32 characters")
	}
	u, err := url.Parse(c.EngineURL)
	if err != nil || u.Host == "" || u.User != nil || (u.Scheme != "http" && u.Scheme != "https") || u.Path != "" {
		return nil, errors.New("invalid ENGINE_URL")
	}
	origin, originErr := url.Parse(c.Origin)
	if originErr != nil || origin.Host == "" || origin.User != nil || (origin.Scheme != "http" && origin.Scheme != "https") || (origin.Path != "" && origin.Path != "/") || origin.RawQuery != "" || origin.Fragment != "" {
		return nil, errors.New("APP_ORIGIN must be an exact HTTP(S) origin")
	}
	if c.Production && (strings.HasPrefix(c.Database, "postgres") == false || !strings.HasPrefix(c.Origin, "https://") || c.TestPayments || c.DevelopmentEmailDir != "") {
		return nil, errors.New("production requires PostgreSQL, HTTPS APP_ORIGIN and disabled test payments")
	}
	if c.Workers < 1 || c.Workers > 4 {
		c.Workers = 2
	}
	store, err := OpenStore(c.Database)
	if err != nil {
		return nil, err
	}
	if c.Production && !c.OwnerSetup {
		if err = store.RequireOwner(context.Background()); err != nil {
			store.DB.Close()
			return nil, err
		}
	}
	h, _ := bcrypt.GenerateFromPassword([]byte(ID()), 12)
	return &App{Config: c, Store: store, Engine: NewEngine(c.EngineURL, c.EngineSecret), dummyHash: string(h), wake: make(chan struct{}, 1)}, nil
}
func (a *App) Close() {
	if a.cancel != nil {
		a.cancel()
		a.wg.Wait()
	}
	a.Store.DB.Close()
}
func reply(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}
func fail(w http.ResponseWriter, status int, code, msg string) {
	reply(w, status, map[string]string{"error": code, "message": msg})
}
func (a *App) Handler() http.Handler {
	mux := http.NewServeMux()
	mux.HandleFunc("GET /healthz", func(w http.ResponseWriter, r *http.Request) { reply(w, 200, map[string]string{"status": "ok"}) })
	mux.HandleFunc("GET /readyz", func(w http.ResponseWriter, r *http.Request) {
		ctx, cancel := context.WithTimeout(r.Context(), 2*time.Second)
		defer cancel()
		var h Health
		if a.Store.DB.PingContext(ctx) != nil || a.Engine.Call(ctx, "health", nil, &h) != nil {
			fail(w, 503, "NOT_READY", "A required service is unavailable.")
			return
		}
		reply(w, 200, map[string]string{"status": "ready", "engine_version": h.Version})
	})
	mux.HandleFunc("GET /api/public", a.public)
	mux.HandleFunc("POST /api/recovery/request", a.recoveryRequest)
	mux.HandleFunc("POST /api/recovery/reset", a.recoveryReset)
	mux.HandleFunc("POST /api/register", a.register)
	mux.HandleFunc("POST /api/login", a.login)
	mux.HandleFunc("POST /api/logout", a.logout)
	mux.HandleFunc("GET /api/account", a.account)
	mux.HandleFunc("PATCH /api/settings", a.settings)
	mux.HandleFunc("GET /api/notifications", a.notifications)
	mux.HandleFunc("POST /api/notifications/read", a.readNotifications)
	mux.HandleFunc("POST /api/conversions", a.preview)
	mux.HandleFunc("GET /api/conversions", a.history)
	mux.HandleFunc("GET /api/conversions/{id}", a.batch)
	mux.HandleFunc("POST /api/conversions/{id}/confirm", a.confirm)
	mux.HandleFunc("POST /api/conversions/{id}/cancel", a.cancelBatch)
	mux.HandleFunc("POST /api/conversions/{id}/retry", a.retry)
	mux.HandleFunc("GET /api/admin/overview", a.adminOverview)
	mux.HandleFunc("POST /api/admin/users", a.adminUser)
	mux.HandleFunc("POST /api/admin/plans", a.adminPlan)
	mux.HandleFunc("POST /api/admin/prices/publish", a.publishPrice)
	mux.HandleFunc("POST /api/admin/subscriptions", a.adminSubscription)
	mux.HandleFunc("POST /api/admin/adapters", a.adminAdapter)
	mux.HandleFunc("POST /api/admin/announcements", a.announce)
	mux.HandleFunc("POST /api/admin/system-settings", a.adminSystemSettings)
	mux.HandleFunc("POST /api/admin/bookmakers", a.adminBookmaker)
	mux.HandleFunc("POST /api/admin/providers", a.adminProviders)
	mux.HandleFunc("POST /api/admin/providers/{id}/discover", a.discoverProvider)
	mux.HandleFunc("POST /api/admin/providers/{id}/check", a.checkProvider)
	mux.HandleFunc("POST /api/payment/webhook", a.webhook)
	static, _ := fs.Sub(web.Files, ".")
	assets := http.FileServer(http.FS(static))
	mux.Handle("GET /assets/", http.StripPrefix("/assets/", assets))
	mux.HandleFunc("GET /", func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/", "/convert", "/login", "/signup", "/account", "/pricing", "/notifications", "/admin", "/super-admin", "/forgot", "/reset":
		default:
			http.NotFound(w, r)
			return
		}
		b, _ := web.Files.ReadFile("index.html")
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		w.Write(b)
	})
	return a.security(a.auth(mux))
}
func (a *App) security(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("X-Content-Type-Options", "nosniff")
		w.Header().Set("Referrer-Policy", "same-origin")
		w.Header().Set("Content-Security-Policy", "default-src 'self'; script-src 'self'; style-src 'self'; img-src 'self' data:; connect-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'")
		w.Header().Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		w.Header().Set("X-Request-ID", ID())
		if a.Config.Production {
			w.Header().Set("Strict-Transport-Security", "max-age=31536000")
		}
		if strings.HasPrefix(r.URL.Path, "/api/") {
			w.Header().Set("Cache-Control", "no-store")
		}
		// No proxy headers are trusted: rate-limit by the actual peer.
		ip, _, _ := net.SplitHostPort(r.RemoteAddr)
		if r.URL.Path != "/healthz" && r.URL.Path != "/readyz" && !a.Limiter.Allow("ip:"+ip, 120, time.Minute) {
			fail(w, 429, "RATE_LIMITED", "Please wait and try again.")
			return
		}
		if r.Method != "GET" && r.Method != "HEAD" && r.URL.Path != "/api/payment/webhook" {
			origin := r.Header.Get("Origin")
			if origin != "" && origin != a.Config.Origin {
				fail(w, 403, "ORIGIN_REJECTED", "Use the configured SmartConvert address.")
				return
			}
			if r.Header.Get("Sec-Fetch-Site") == "cross-site" {
				fail(w, 403, "ORIGIN_REJECTED", "Use the configured SmartConvert address.")
				return
			}
		}
		ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
		defer cancel()
		next.ServeHTTP(w, r.WithContext(ctx))
	})
}
func (a *App) public(w http.ResponseWriter, r *http.Request) {
	var health Health
	err := a.Engine.Call(r.Context(), "health", nil, &health)
	if err != nil {
		health = Health{Version: "1", Adapters: []Adapter{}}
	}
	health, registryErr := a.registeredHealth(r.Context(), health)
	if registryErr != nil {
		fail(w, 503, "DATABASE_UNAVAILABLE", "Bookmaker registry is unavailable.")
		return
	}
	for i := range health.Adapters {
		var enabled int
		var regions string
		scan := a.Store.Row(r.Context(), "SELECT enabled,regions FROM adapter_config WHERE id=?", health.Adapters[i].ID).Scan(&enabled, &regions)
		if scan == nil && enabled == 0 {
			health.Adapters[i].Status = "disabled"
		}
		if err == nil {
			a.Store.Exec(r.Context(), "INSERT INTO adapter_health(id,payload,checked_at) VALUES(?,?,?) ON CONFLICT(id) DO UPDATE SET payload=excluded.payload,checked_at=excluded.checked_at", health.Adapters[i].ID, JSON(health.Adapters[i]), Now())
		}
	}
	plans, perr := a.plans(r.Context(), false)
	if perr != nil {
		fail(w, 503, "DATABASE_UNAVAILABLE", "Pricing is temporarily unavailable.")
		return
	}
	settings, settingsErr := a.systemSettings(r.Context())
	if settingsErr != nil {
		fail(w, 503, "DATABASE_UNAVAILABLE", "System settings unavailable.")
		return
	}
	books, _ := a.bookmakers(r.Context())
	reply(w, 200, map[string]any{"free_limit": settings.FreeLimit, "max_destinations": settings.MaxDestinations, "bookmakers": books, "adapters": health.Adapters, "engine_available": err == nil, "plans": plans, "checkout_enabled": false, "demo_code": "DEMO-NORTH-START", "age_notice": "18+ • Please gamble responsibly. SmartConvert does not place bets."})
}
func (a *App) notify(ctx context.Context, user, title, body string) error {
	tx, err := a.Store.DB.BeginTx(ctx, nil)
	if err != nil {
		return err
	}
	defer tx.Rollback()
	id := ID()
	_, err = tx.ExecContext(ctx, a.Store.Q("INSERT INTO notifications(id,user_id,title,body,created_at) VALUES(?,?,?,?,?)"), id, user, title, body, Now())
	if err != nil {
		return err
	}
	_, err = tx.ExecContext(ctx, a.Store.Q("INSERT INTO outbox(id,user_id,channel,payload,status,created_at) VALUES(?,?,'IN_APP',?,'DELIVERED',?)"), id, user, JSON(map[string]string{"title": title, "body": body}), Now())
	if err != nil {
		return err
	}
	return tx.Commit()
}
func (a *App) notifications(w http.ResponseWriter, r *http.Request) {
	rows, err := a.Store.Rows(r.Context(), "SELECT id,title,body,read_at,created_at FROM notifications WHERE user_id=? ORDER BY created_at DESC LIMIT 100", current(r).ID)
	if err != nil {
		fail(w, 503, "DATABASE_UNAVAILABLE", "Please try again.")
		return
	}
	defer rows.Close()
	items := []map[string]string{}
	for rows.Next() {
		var id, title, body, read, created string
		rows.Scan(&id, &title, &body, &read, &created)
		items = append(items, map[string]string{"id": id, "title": title, "body": body, "read_at": read, "created_at": created})
	}
	reply(w, 200, items)
}
func (a *App) readNotifications(w http.ResponseWriter, r *http.Request) {
	_, err := a.Store.Exec(r.Context(), "UPDATE notifications SET read_at=? WHERE user_id=? AND read_at=''", Now(), current(r).ID)
	if err != nil {
		fail(w, 503, "DATABASE_UNAVAILABLE", "Please try again.")
		return
	}
	reply(w, 200, map[string]bool{"ok": true})
}
func (a *App) logError(err error) {
	if err != nil {
		log.Print("operation failed; details withheld")
	}
}
