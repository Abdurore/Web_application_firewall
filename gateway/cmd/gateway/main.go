// Command gateway runs the Sentinel WAF: the reverse proxy for visitors (PROXY_ADDR)
// and the admin API for operators (ADMIN_ADDR), plus background jobs.
package main

import (
	"context"
	"errors"
	"log/slog"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/abdurore/web_application_firewall/gateway/internal/admin"
	"github.com/abdurore/web_application_firewall/gateway/internal/config"
	"github.com/abdurore/web_application_firewall/gateway/internal/events"
	"github.com/abdurore/web_application_firewall/gateway/internal/requestid"
	"github.com/abdurore/web_application_firewall/gateway/internal/retention"
	"github.com/abdurore/web_application_firewall/gateway/internal/rules"
	"github.com/abdurore/web_application_firewall/gateway/internal/store"
	"github.com/abdurore/web_application_firewall/gateway/internal/waf"
)

func main() {
	// JSON logs to stdout: one object per line.
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))
	if err := run(log); err != nil {
		log.Error("gateway stopped", "error", err.Error())
		os.Exit(1)
	}
}

// run holds the real work so every cleanup (defer) runs before the process exits.
func run(log *slog.Logger) error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	target, err := url.Parse(cfg.UpstreamURL)
	if err != nil || target.Host == "" {
		return errors.New("bad UPSTREAM_URL")
	}
	holder, err := rules.NewHolder(cfg.RulesFile)
	if err != nil {
		return err
	}

	// ctx is cancelled on Ctrl-C or SIGTERM (what `docker compose stop` sends).
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// --- storage: never required for protection ---
	pg, err := store.NewPostgres(ctx, cfg.DatabaseURL) // fails only on a malformed URL
	if err != nil {
		return err
	}
	defer pg.Close()
	// Retention starts only after migrations succeed, so its first sweep never runs
	// against a database whose events table does not exist yet.
	go func() {
		if migrateUntilDone(ctx, pg, log) {
			retention.Run(ctx, pg, cfg.RetentionDays, 24*time.Hour, log)
		}
	}()
	go holder.Watch(ctx, cfg.RulesFile, 2*time.Second, log)

	hub := events.NewHub(50)
	recorder := events.NewRecorder(pg, hub, log, events.Options{Buffer: cfg.EventBuffer})

	// --- visitor traffic: requestid -> waf -> reverse proxy ---
	proxy := httputil.NewSingleHostReverseProxy(target)
	director := proxy.Director
	proxy.Director = func(r *http.Request) {
		director(r)
		r.Host = target.Host
		r.Header.Del("X-Forwarded-For") // the proxy re-adds the real client IP from RemoteAddr
	}
	proxy.ErrorHandler = func(w http.ResponseWriter, r *http.Request, err error) {
		log.Error("upstream error", "request_id", requestid.FromContext(r.Context()), "error", err.Error())
		w.Header().Set("Content-Type", "application/json")
		w.WriteHeader(http.StatusBadGateway)
		_, _ = w.Write([]byte(`{"error":"bad gateway"}` + "\n"))
	}
	settings := waf.Settings{Mode: cfg.Mode, Threshold: cfg.Threshold, MaxBody: cfg.MaxBody}
	proxySrv := &http.Server{
		Addr:              cfg.ProxyAddr,
		Handler:           requestid.Middleware(waf.Middleware(proxy, settings, holder, log, recorder)),
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}

	// --- admin API on its own port ---
	adminSrv := &http.Server{
		Addr: cfg.AdminAddr,
		Handler: admin.Handler(admin.Deps{
			Store: pg, Rules: holder, Recorder: recorder, Hub: hub,
			Token: cfg.AdminToken, Origin: cfg.DashboardOrigin, Log: log,
		}),
		ReadHeaderTimeout: 5 * time.Second,
		WriteTimeout:      30 * time.Second, // the SSE handler lifts this for its own stream
		IdleTimeout:       60 * time.Second,
	}

	// Start both servers. If either fails to start (e.g. port in use), shut everything down.
	serverErr := make(chan error, 2)
	for _, srv := range []*http.Server{proxySrv, adminSrv} {
		go func() {
			if err := srv.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
				serverErr <- err
			}
		}()
	}
	log.Info("gateway started", "proxy", cfg.ProxyAddr, "admin", cfg.AdminAddr,
		"upstream", cfg.UpstreamURL, "mode", cfg.Mode, "threshold", cfg.Threshold)

	select {
	case <-ctx.Done():
		log.Info("shutdown signal received")
	case err = <-serverErr:
		log.Error("server failed", "error", err.Error())
	}

	// --- graceful shutdown, in order ---
	shutCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	hub.Close() // 1. end live streams, or Shutdown would wait for them forever
	// 2. stop accepting requests and let in-flight ones finish
	if e := proxySrv.Shutdown(shutCtx); e != nil {
		log.Error("proxy shutdown", "error", e.Error())
	}
	if e := adminSrv.Shutdown(shutCtx); e != nil {
		log.Error("admin shutdown", "error", e.Error())
	}
	// 3. no new events can arrive now: write out everything still buffered
	if e := recorder.Close(shutCtx); e != nil {
		log.Error("event flush incomplete", "error", e.Error(), "unsaved", recorder.Depth())
	}
	log.Info("gateway stopped cleanly")
	return err // 4. deferred pg.Close() releases database connections
}

// migrateUntilDone applies database migrations, retrying every 10s while Postgres is
// unreachable. The proxy keeps protecting traffic in the meantime. It returns false
// only if the gateway is shutting down before migrations could run.
func migrateUntilDone(ctx context.Context, pg *store.Postgres, log *slog.Logger) bool {
	for {
		mctx, cancel := context.WithTimeout(ctx, 30*time.Second)
		err := pg.Migrate(mctx)
		cancel()
		if err == nil {
			log.Info("database migrations up to date")
			return true
		}
		log.Error("database not ready, retrying in 10s", "error", err.Error())
		select {
		case <-ctx.Done():
			return false
		case <-time.After(10 * time.Second):
		}
	}
}
