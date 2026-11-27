package app

import (
	"context"
	"fmt"
	stdlog "log"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strconv"
	"time"

	"go.uber.org/fx"

	"9router/proxy/internal/config"
	"9router/proxy/internal/db"
	"9router/proxy/internal/handlers/chat"
	"9router/proxy/internal/log"
	"9router/proxy/internal/providers"
	"9router/proxy/internal/proxy/executor"
	"9router/proxy/internal/proxy/oauth"
	"9router/proxy/internal/schedule"
	"9router/proxy/internal/shutdown"
	"9router/proxy/internal/tunnel"
	"9router/proxy/internal/updater"
	"9router/proxy/internal/uptime"
)

// ServerModule provides *http.Server and manages its lifecycle and background tasks.
var ServerModule = fx.Module("server",
	fx.Provide(
		ProvideServer,
	),
	fx.Invoke(
		func(*http.Server) {},
	),
)

// ServerParams defines inputs for constructing the HTTP server and lifecycle hooks.
type ServerParams struct {
	fx.In

	Lifecycle fx.Lifecycle
	Config    *config.Config
	Repo      *db.Repo
	Handler   http.Handler
	CLIParams CLIParams
	// ChatHandler is the engine's chat handler. The auto-ping scheduler sends
	// its pings through it, so a ping uses the same credential resolution and
	// the same provider executors as real traffic. It is optional: a server
	// built without one (the tests) simply runs no ping loop.
	//
	// It is the SAME instance the routes are mounted on — the one
	// handlers.SetupServerRouter returns — not a second one built here. A second
	// chat handler is a second PersistentStore over the same SQLite file with
	// its own in-memory LRU, so the dashboard would report zero entries while
	// the engine served hits.
	ChatHandler *chat.ChatHandler `optional:"true"`
}

// Server timeouts are fixed rather than configurable on purpose: the values
// below bound how long one client can hold one connection, so making them
// tunable would put a Slowloris knob in reach of anyone who edits .env.
const (
	// serverReadHeaderTimeout caps how long a client may take to finish
	// sending request headers. Same value as the OAuth callback listener in
	// internal/proxy/oauth/codex_proxy.go.
	serverReadHeaderTimeout = 10 * time.Second
	// serverIdleTimeout closes keep-alive connections with no request in
	// flight. It does not apply while a request is being served, so SSE and
	// WebSocket streams run to their natural end.
	serverIdleTimeout = 120 * time.Second
	// serverMaxHeaderBytes states the header limit the gateway intends.
	// It does not close a hole: net/http falls back to
	// http.DefaultMaxHeaderBytes (1 MiB) when this is zero, so the enforced
	// value is the same either way. Pinning it keeps the limit a decision
	// here rather than a stdlib default this repo never reviewed.
	serverMaxHeaderBytes = 1 << 20
)

// ProvideServer creates *http.Server and registers lifecycle hooks.
func ProvideServer(p ServerParams) *http.Server {
	var addr string
	if p.Config.Host != "" {
		addr = net.JoinHostPort(p.Config.Host, strconv.Itoa(p.Config.Port))
	} else {
		addr = fmt.Sprintf(":%d", p.Config.Port)
	}
	server := &http.Server{
		Addr:    addr,
		Handler: p.Handler,
		// WriteTimeout stays unset on purpose: internal/proxy/stall.go lets an
		// SSE stream idle for DefaultStallTimeout (6 minutes), and a write
		// deadline would sever those streams mid-response.
		ReadHeaderTimeout: serverReadHeaderTimeout,
		IdleTimeout:       serverIdleTimeout,
		MaxHeaderBytes:    serverMaxHeaderBytes,
	}

	p.Lifecycle.Append(fx.Hook{
		OnStart: func(ctx context.Context) error {
			autoUpdate := p.CLIParams.AutoUpdate
			if !autoUpdate && p.Repo != nil {
				if settings, sErr := p.Repo.GetSettings(); sErr == nil && settings != nil {
					autoUpdate = settings.AutoUpdate
				}
			}
			updater.StartBackgroundCheck(shutdown.Context(), autoUpdate)
			stdlog.Printf("[config] auto-update enabled=%v", autoUpdate)

			catalogPath := filepath.Join(filepath.Dir(p.Config.DatabasePath), "model-catalog.json")
			providers.StartBackgroundCatalogSync(shutdown.Context(), nil, catalogPath)
			oauth.StartBackgroundRefresh(shutdown.Context(), p.Repo)
			db.StartRetentionLoop(shutdown.Context(), p.Repo, db.DefaultRequestDetailRetention)
			// The Gemini Web session cookie is renewed by the site every few
			// minutes, and the renewed value is what keeps a signed-in
			// account reaching the models it pays for. Without this loop the
			// credential has to be pasted again every few minutes.
			executor.StartGeminiWebRotation(shutdown.Context(), p.Repo)
			startAutoPingScheduler(shutdown.Context(), p.Repo, p.ChatHandler)
			startModelHealthScheduler(shutdown.Context(), p.Repo, p.ChatHandler)
			startUptimeHeartbeat(shutdown.Context(), p.Repo)
			startTailscaleResume(shutdown.Context(), p.Repo, p.Config)
			startCloudflareResume(shutdown.Context(), p.Repo)

			stdlog.Printf("9router-go Proxy (%s) starting on port %d", updater.CurrentVersion, p.Config.Port)

			go func() {
				if err := server.ListenAndServe(); err != nil && err != http.ErrServerClosed {
					stdlog.Fatalf("Server failed: %v", err)
				}
			}()

			fmt.Fprintf(os.Stdout, "\n  🚀 9router-go Proxy (%s) on %s\n\n", updater.CurrentVersion, addr)
			stdlog.Printf("Server is ready to handle requests at %s", addr)
			return nil
		},
		OnStop: func(ctx context.Context) error {
			fmt.Fprintln(os.Stdout, "\n  Shutting down...")

			// Signal in-flight SSE streams to end promptly: the stall reader closes each
			// upstream body, handlers emit a final [DONE], and Shutdown completes well
			// within its deadline instead of waiting out the full timeout.
			shutdown.Cancel()

			// Refuse NEW keep-alive reuse immediately: idle browser/dashboard
			// connections otherwise hold Shutdown for the full deadline even
			// when zero requests are in flight (the "shutdown takes forever"
			// complaint). In-flight requests still drain gracefully below.
			server.SetKeepAlivesEnabled(false)

			shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			defer cancel()
			if err := server.Shutdown(shutdownCtx); err != nil {
				stdlog.Printf("Server shutdown did not complete in time: %v", err)
			} else {
				stdlog.Println("Server stopped gracefully")
			}
			// Both connectors are children this process owns, and both must be
			// gone before it exits. Leaving cloudflared alive is what made a
			// port change produce a tunnel forwarding to the old port: the
			// survivor held the PID file, so the next process's resume saw a
			// live connector and skipped the enable. The embedded Tailscale
			// node has the same shape - a userspace node whose listeners are
			// closed only here - and a funnel left bound would answer for a
			// gateway that no longer exists.
			tunnel.Kill(resumePort())
			tunnel.StopEmbeddedFunnel()
			// Responses are all done by now, so every usage write they enqueued
			// is in the queue: drain it so the last turns are not billed into
			// nothing by the exit.
			if !chat.FlushUsageWrites(3 * time.Second) {
				stdlog.Printf("Usage write queue did not fully drain before exit")
			}
			return nil
		},
	})

	return server
}

// startAutoPingScheduler starts the quota auto-ping loop.
//
// The loop ticks once a minute and pings the connections whose anchored slot
// has come due, so a provider's 5h window starts on time instead of at the
// first real request. Upstream runs the same loop
// (src/shared/services/quotaAutoPing.js:318-322, started from
// initializeApp.js:112).
//
// The configuration is read from the settings row on EVERY tick, never
// cached, so a schedule saved in the dashboard takes effect on the next tick
// without a restart.
//
// The loop is a no-op without a chat handler or a repository: there is
// nothing to ping without a connection to ping. It is bound to the shutdown
// context, so it stops with the other background loops.
func startAutoPingScheduler(ctx context.Context, repo *db.Repo, chatH *chat.ChatHandler) {
	if repo == nil || chatH == nil {
		return
	}

	sched := schedule.NewScheduler(
		schedule.ConfigSourceFromSettings(func() (map[string]any, error) {
			return repo.GetSettingsRaw()
		}),
		schedule.PingFuncFromChat(chatH),
	)

	go sched.Run(ctx)
	stdlog.Println("[autoping] scheduler started")
}

// startUptimeHeartbeat starts the Uptime Kuma push loop.
//
// The loop ticks on the operator's configured interval and pushes a heartbeat
// to the push URL saved in settings, so a monitor learns the gateway is down
// from the missing heartbeat rather than an operator learning it from a CLI
// tool that stopped answering.
//
// The configuration is read from the settings row on EVERY tick, never cached,
// so a URL saved in the dashboard takes effect on the next heartbeat without a
// restart. A tick with no configuration is a no-op rather than an error: an
// operator who never set a push URL must not produce a failure log a minute.
//
// The loop is bound to the shutdown context, so it stops with the other
// background loops. A failed push is logged and dropped — the monitor marks
// the gateway down when the next push does not arrive either, and retrying
// inside the tick would stall the loop on a monitor that is already gone.
func startUptimeHeartbeat(ctx context.Context, repo *db.Repo) {
	if repo == nil {
		return
	}
	loop := uptime.NewLoop(
		func() uptime.Config {
			s, err := repo.GetSettings()
			if err != nil || s == nil {
				return uptime.Config{}
			}
			return uptime.Config{
				Enabled:         s.UptimeKumaEnabled,
				PushURL:         s.UptimeKumaPushURL,
				IntervalSeconds: s.UptimeKumaInterval,
			}
		},
		func() uptime.Pusher {
			s, err := repo.GetSettings()
			if err != nil || s == nil {
				return nil
			}
			return &uptime.HTTPPusher{URL: s.UptimeKumaPushURL}
		},
	)
	go loop.Run(ctx)
	stdlog.Println("[uptime] heartbeat loop started")
}

// startTailscaleResume brings an embedded Tailscale node back after a restart.
//
// The enable handler persists tailscaleEnabled and the auth key, but nothing
// consumed them: enabling a node then restarting the gateway left a card that
// said "off" while the operator had already paid the auth-key cost and the
// tailnet membership. Resuming here is what makes the enable survive the
// process, which on Android is every time the app is reopened.
//
// Deliberately a no-op when the build carries no tsnet, so a desktop binary
// that has the flag persisted does not log a failure it cannot act on.
func startTailscaleResume(ctx context.Context, repo *db.Repo, cfg *config.Config) {
	if repo == nil || !tunnel.EmbeddedTailscaleAvailable() {
		return
	}
	raw, err := repo.GetSettingsRaw()
	if err != nil || raw == nil {
		return
	}
	enabled, _ := raw["tailscaleEnabled"].(bool)
	if !enabled {
		return
	}
	authKey, _ := raw["tailscaleAuthKey"].(string)
	if authKey == "" {
		// A node that was up on state alone can still re-authenticate from the
		// tailscaled state file; no key means the first enable never stored
		// one, and starting without it would only fail at the control plane.
		log.Info("tunnel", "tailscale resume skipped: enabled but no auth key stored")
		return
	}
	port := 20130
	if cfg != nil && cfg.Port > 0 {
		port = cfg.Port
	}
	go func() {
		url, _, sErr := tunnel.StartEmbeddedFunnel(
			ctx,
			filepath.Join(config.ResolveDataDir(), "tailscale"),
			authKey,
			"9router-go",
			port,
			func(format string, a ...any) { log.Info("tunnel", fmt.Sprintf(format, a...)) },
		)
		if sErr != nil {
			log.Error("tunnel", "tailscale resume failed", "error", sErr)
			return
		}
		_ = repo.UpdateSettingsRaw(map[string]any{"tailscaleUrl": url})
		log.Info("tunnel", "tailscale resumed", "url", url)
	}()
}

// startCloudflareResume restarts the Cloudflare tunnel a previous process left
// enabled.
//
// Same gap the Tailscale resume closes, on the other connector: enabling a
// tunnel only records tunnelEnabled and the credentials, and nothing read them
// back at boot, so every gateway restart silently dropped a tunnel the
// operator had running. Both connectors are resumed here because they are
// independent - an operator may run either, or both.
//
// Not resumed when the tunnel was disabled, and not attempted when there are no
// stored credentials: a quick tunnel is the only mode that needs none, and it
// is also the one whose hostname rotates, which is exactly what the operator
// expects from a restart.
func startCloudflareResume(ctx context.Context, repo *db.Repo) {
	if repo == nil {
		return
	}
	raw, err := repo.GetSettingsRaw()
	if err != nil || raw == nil {
		return
	}
	if enabled, _ := raw["tunnelEnabled"].(bool); !enabled {
		return
	}
	// A connector the previous process left behind must go, not be reused.
	//
	// tunnelEnabled survives a gateway restart, and so does cloudflared: it is
	// a separate process, and nothing in this gateway's shutdown path kills it.
	// IsRunning() then answered true, this function returned early, and the
	// surviving connector kept forwarding to 127.0.0.1:<the OLD port> while the
	// gateway listened on the new one. Measured on device after a Set from
	// 20555 to 20556: pid 31637 still running with
	// `--url http://127.0.0.1:20555`, zero "enable start" in the new process's
	// log, and every public request answered 530 through a tunnel whose origin
	// no longer existed. Killing by port and by PID here is what makes the
	// resume a resume of the CURRENT configuration.
	//
	// The kill is unconditional when the operator has the tunnel enabled: a
	// connector started by this very process cannot exist yet (this runs before
	// ListenAndServe), so anything found is a leftover.
	if pid := tunnel.LoadPID(); pid > 0 {
		log.Info("tunnel", "replacing the connector left by the previous process", "pid", pid)
	}
	tunnel.Kill(resumePort())
	if tunnel.IsRunning() {
		// The kill is best-effort by design, so this is a real check rather
		// than a formality: a connector that survived a SIGKILL is not one this
		// process can reason about.
		log.Warn("tunnel", "a cloudflared process survived the pre-resume kill; a second connector will fight it for the edge")
	}
	// The connector's health check probes the public hostname, which
	// cloudflared forwards to 127.0.0.1:<port>. The wait for that listener
	// lives inside the goroutine, not here: this hook returns before
	// ListenAndServe runs, so blocking on the dial here would stall the whole
	// server for the full budget and still find nothing.
	port := resumePort()
	token, _ := raw["tunnelToken"].(string)
	cfAPIToken, _ := raw["tunnelCfApiToken"].(string)
	cfAccount, _ := raw["tunnelCfAccountId"].(string)
	cfZone, _ := raw["tunnelCfZone"].(string)
	customDomain, _ := raw["tunnelCustomDomain"].(string)
	// No shortId here: nothing persists one (the tunnel state file is the only
	// record of the identity), and Enable already falls back to the state
	// file's id. Reading a settings key that is never written would suggest a
	// control point that does not exist.
	workerURL, _ := raw["tunnelWorkerUrl"].(string)
	if workerURL != "" {
		tunnel.SetWorkerURL(workerURL)
	}
	go func() {
		// Measured on device: resuming before the listener existed made the
		// probe dial a closed port for the whole 60s health budget and report
		// failure, while the same enable issued from the dashboard after boot
		// succeeded in 9s.
		waitLocalListener(ctx, port, 30*time.Second)
		// Mode is derived from the credentials, not from the stored state and
		// not from a token alone. Measure: a quick tunnel stores a connector
		// token in tunnelToken too, so a token-only check re-enabled it as a
		// named tunnel, cloudflared exited with an empty hostname, and the
		// failure wrote `{mode:"named", tunnelUrl:""}` over the state file -
		// which then made "resume what the state says" resume the same broken
		// mode forever.
		//
		// Auto needs an API token, a named tunnel needs a token AND the
		// hostname it serves (a named tunnel without one is exactly the
		// invalid configuration that failed), and anything else is the quick
		// tunnel the operator started.
		opts := tunnel.Options{CustomDomain: customDomain}
		switch {
		case cfAPIToken != "":
			opts.Cloudflare = tunnel.CloudflareOptions{
				APIToken:  cfAPIToken,
				AccountID: cfAccount,
				Zone:      cfZone,
				Hostname:  customDomain,
			}
		case token != "" && customDomain != "":
			opts.Token = token
		}
		res, rErr := tunnel.Enable(ctx, opts)
		if rErr != nil {
			log.Error("tunnel", "cloudflare resume failed", "error", rErr)
			return
		}
		log.Info("tunnel", "cloudflare resumed", "tunnelUrl", res.TunnelURL, "publicUrl", res.PublicURL)
	}()
}

// resumePort is the port the gateway is about to listen on, which is the port
// a resumed connector must forward to.
func resumePort() int {
	if cfg := config.LoadConfig(); cfg != nil && cfg.Port > 0 {
		return cfg.Port
	}
	return 20130
}

// waitLocalListener blocks until the gateway accepts a connection on port, or
// the budget expires.
//
// A dial is the condition that matters: the connector forwards to the loopback
// port, so anything else (a port file, an internal flag) could be true while
// the socket is still closed. Failures are not reported - the caller's own
// probe says whether the tunnel works, and a failed dial here only means the
// listener came up late or never, which the resume already handles.
func waitLocalListener(ctx context.Context, port int, budget time.Duration) {
	deadline := time.Now().Add(budget)
	addr := fmt.Sprintf("127.0.0.1:%d", port)
	for time.Now().Before(deadline) {
		select {
		case <-ctx.Done():
			return
		default:
		}
		conn, err := net.DialTimeout("tcp", addr, time.Second)
		if err == nil {
			_ = conn.Close()
			return
		}
		time.Sleep(200 * time.Millisecond)
	}
	log.Warn("tunnel", "gateway listener did not answer before the connector resume", "addr", addr)
}
