// Command gateway runs the Sentinel WAF reverse proxy.
package main

import (
	"context"
	"log/slog"
	"net/http"
	"net/http/httputil"
	"net/url"
	"os"
	"os/signal"
	"time"

	"github.com/abdurore/web_application_firewall/gateway/internal/config"
	"github.com/abdurore/web_application_firewall/gateway/internal/events"
	"github.com/abdurore/web_application_firewall/gateway/internal/requestid"
	"github.com/abdurore/web_application_firewall/gateway/internal/rules"
	"github.com/abdurore/web_application_firewall/gateway/internal/waf"
)

// logOnlySink drops events (they are already in the JSON log). Replaced by the
// database recorder in the next step.
type logOnlySink struct{}

func (logOnlySink) Record(events.Event) {}

func main() {
	// JSON logs to stdout: one object per line, easy for Docker and later the dashboard.
	log := slog.New(slog.NewJSONHandler(os.Stdout, nil))

	cfg, err := config.Load()
	if err != nil {
		log.Error("bad config", "error", err.Error())
		os.Exit(1)
	}
	target, err := url.Parse(cfg.UpstreamURL)
	if err != nil || target.Host == "" {
		log.Error("bad UPSTREAM_URL", "value", cfg.UpstreamURL)
		os.Exit(1)
	}
	holder, err := rules.NewHolder(cfg.RulesFile)
	if err != nil {
		log.Error("cannot load rules", "error", err.Error())
		os.Exit(1)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt)
	defer stop()
	go holder.Watch(ctx, cfg.RulesFile, 2*time.Second, log)

	proxy := httputil.NewSingleHostReverseProxy(target)
	director := proxy.Director
	proxy.Director = func(r *http.Request) {
		director(r)
		r.Host = target.Host
		r.Header.Del("X-Forwarded-For") // the proxy re-adds the real client IP from RemoteAddr
	}
	proxy.ErrorHandler = func(w http.ResponseWriter, r *http.Request, err error) {
		log.Error("upstream error", "request_id", requestid.FromContext(r.Context()), "error", err.Error())
		http.Error(w, `{"error":"bad gateway"}`, http.StatusBadGateway)
	}

	handler := requestid.Middleware(
		waf.Middleware(proxy, waf.Settings{Mode: cfg.Mode, Threshold: cfg.Threshold, MaxBody: cfg.MaxBody}, holder, log, logOnlySink{}))

	srv := &http.Server{
		Addr:              cfg.ProxyAddr,
		Handler:           handler,
		ReadHeaderTimeout: 5 * time.Second,
		ReadTimeout:       30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	go func() {
		<-ctx.Done()
		sctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = srv.Shutdown(sctx)
	}()

	log.Info("gateway starting", "addr", cfg.ProxyAddr, "upstream", cfg.UpstreamURL, "mode", cfg.Mode, "threshold", cfg.Threshold)
	if err := srv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
		log.Error("server error", "error", err.Error())
		os.Exit(1)
	}
}
