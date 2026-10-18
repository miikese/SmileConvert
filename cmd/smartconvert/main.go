package main

import (
	"bufio"
	"context"
	"flag"
	"fmt"
	"github.com/miikese/smartconvert/internal/app"
	"log"
	"net/http"
	"os"
	"os/signal"
	"strconv"
	"strings"
	"syscall"
	"time"
)

func env(k, d string) string {
	if s := os.Getenv(k); s != "" {
		return s
	}
	return d
}
func main() {
	workers, _ := strconv.Atoi(env("WORKERS", "2"))
	c := app.Config{Listen: env("LISTEN_ADDR", "127.0.0.1:8090"), Database: env("DATABASE_URL", "data/smartconvert.sqlite"), EngineURL: env("ENGINE_URL", "http://127.0.0.1:8091"), EngineSecret: os.Getenv("ENGINE_SECRET"), Origin: env("APP_ORIGIN", "http://localhost:8090"), Production: os.Getenv("APP_ENV") == "production", TestPayments: os.Getenv("TEST_PAYMENTS") == "true", PaymentSecret: os.Getenv("TEST_PAYMENT_SECRET"), Workers: workers, DevelopmentEmailDir: os.Getenv("DEV_EMAIL_DIR")}
	configuredOwner := os.Getenv("OWNER_EMAIL") != "" || os.Getenv("OWNER_PASSWORD_HASH") != ""
	bootstrapOnStart := os.Getenv("BOOTSTRAP_OWNER_ON_START") == "true"
	if bootstrapOnStart || configuredOwner {
		c.OwnerSetup = true
	}
	if len(os.Args) > 1 && os.Args[1] == "health-check" {
		res, err := http.Get("http://" + c.Listen + "/healthz")
		if err != nil || res.StatusCode != 200 {
			os.Exit(1)
		}
		res.Body.Close()
		return
	}
	if len(os.Args) > 1 {
		switch os.Args[1] {
		case "bootstrap", "import-owner", "export-owner":
			c.OwnerSetup = true
		}
	}
	a, err := app.New(c)
	if err != nil {
		log.Fatal(err)
	}
	defer a.Close()
	if configuredOwner {
		if err := a.EnsureConfiguredOwner(context.Background(), os.Getenv("OWNER_EMAIL"), env("OWNER_NAME", "Owner"), os.Getenv("OWNER_PASSWORD_HASH")); err != nil {
			log.Fatal(err)
		}
	}
	if bootstrapOnStart {
		if err := a.EnsureInitialOwner(context.Background(), os.Getenv("BOOTSTRAP_OWNER_EMAIL"), env("BOOTSTRAP_OWNER_NAME", "Owner"), os.Getenv("BOOTSTRAP_OWNER_PASSWORD")); err != nil {
			log.Fatal(err)
		}
	}
	if len(os.Args) > 1 && os.Args[1] == "bootstrap" {
		flags := flag.NewFlagSet("bootstrap", flag.ExitOnError)
		email := flags.String("email", "", "owner email")
		name := flags.String("name", "Owner", "owner display name")
		flags.Parse(os.Args[2:])
		var count int
		a.Store.Row(context.Background(), "SELECT COUNT(*) FROM users WHERE role='SUPER_ADMIN'").Scan(&count)
		if count != 0 {
			log.Fatal("a super-admin already exists; bootstrap cannot replace existing accounts")
		}
		password, err := bufio.NewReader(os.Stdin).ReadString('\n')
		if err != nil {
			log.Fatal("read a password through stdin")
		}
		_, err = a.BootstrapOwner(context.Background(), *email, *name, strings.TrimSuffix(password, "\n"))
		if err != nil {
			log.Fatal(err)
		}
		fmt.Println("Owner created. Sign in using your chosen credentials.")
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "export-owner" {
		flags := flag.NewFlagSet("export-owner", flag.ExitOnError)
		out := flags.String("out", "", "new private transfer file")
		flags.Parse(os.Args[2:])
		if *out == "" {
			log.Fatal("provide --out with a new private file path")
		}
		if err = a.ExportOwner(context.Background(), *out); err != nil {
			log.Fatal(err)
		}
		fmt.Println("Private owner transfer prepared. Keep it outside GitHub and copy it securely to the production host.")
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "import-owner" {
		flags := flag.NewFlagSet("import-owner", flag.ExitOnError)
		file := flags.String("file", "", "private owner transfer file")
		flags.Parse(os.Args[2:])
		if *file == "" {
			log.Fatal("provide --file with your private transfer file")
		}
		if err = a.ImportOwner(context.Background(), *file); err != nil {
			log.Fatal(err)
		}
		fmt.Println("Protected owner installed; the existing account ID, password hash and super-admin role are preserved.")
		return
	}
	a.StartWorkers()
	server := &http.Server{Addr: c.Listen, Handler: a.Handler(), ReadHeaderTimeout: 5 * time.Second, ReadTimeout: 15 * time.Second, WriteTimeout: 30 * time.Second, IdleTimeout: 60 * time.Second, MaxHeaderBytes: 16384}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	go func() {
		<-ctx.Done()
		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		server.Shutdown(shutdown)
	}()
	log.Printf("SmartConvert listening at %s", c.Origin)
	if err = server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Fatal(err)
	}
}
