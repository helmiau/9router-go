### Changing the port now restarts both connectors, and Set no longer freezes the app

A Set that changed the port left a gateway with two dead connectors and a
screen that looked frozen. Four separate defects on the same path, each only
visible once the one before it was fixed.

**The Cloudflare connector survived the gateway and kept the old port.** A port
change restarts the gateway, which is a new process; cloudflared is a child of
the old one and nothing in the shutdown path killed it. `startCloudflareResume`
then saw `tunnel.IsRunning()` true and returned early, so the enable that would
have pointed the connector at the new port never ran. Measured on device after
a Set from 20555 to 20556: pid 31637 still running with
`--url http://127.0.0.1:20555`, zero `enable start` in the new process's log,
and the public name answering 530 through a tunnel whose origin no longer
existed.

- `ProvideServer`'s `OnStop` now calls `tunnel.Kill(port)` and
  `tunnel.StopEmbeddedFunnel()`, so neither connector outlives the process that
  owns it. The embedded Tailscale node needed the same treatment: its listeners
  are closed only there.
- The resume kills the leftover connector before deciding whether to enable,
  and logs `replacing the connector left by the previous process` with its pid.
  A survivor of that kill is reported as a warning rather than assumed away.

**The stop addressed an address nothing was listening on.** `stopGateway` read
`GatewayConfig.host` at stop time, but Set writes the new values *before*
asking for the restart, so the graceful shutdown dialled `0.0.0.0:<new port>`.
On device: `shutdown request failed: Failed to connect to /0.0.0.0:20558` while
the running child listened on 20557. Every port change therefore fell back to
`destroy()`, cutting the SQLite drain the request exists for. The launch address
is now recorded in `InstanceRegistry` when the child starts, the stop reads
that, and a wildcard bind is dialled on loopback.

**The restart ran on the main thread.** `onStartCommand` called
`restartGateway()`, which waits up to 8 s for the acknowledgement and 10 s for
the exit; a port change blocked the UI long enough for Android to offer
"9router-go isn't responding". It now runs on a worker thread, one restart at a
time (a duplicate request is dropped, since the restart already reads the
configuration as it stands), and the notification says
`Applying the new address…`.

**The screen gave no sign the work was happening.** The status card is drawn
from `GatewayService.isRunning()`, which stays true for the OLD child until the
stop finishes, so a poll landing in that window painted "Gateway running" over
a restart in progress. Set now paints a loading state (`Applying the new
address…`, buttons disabled) and clears it by dialling the new port rather
than by a fixed timer, then refreshes the tunnel card.

That refresh only reaches the new gateway because `ApiClient` no longer freezes
its base URL: it was resolved once at construction, so every object built
before the port change kept dialling the old port and the tunnel card read
"off" while `/api/tunnel/status` on the new port answered `connected`. It
resolves per call now.

Verified on device (Infinix X6882), port 20558 to 20559 with both connectors
running: no ANR, `shutdown request answered 200`,
`Server is ready to handle requests at 0.0.0.0:20559`, `enable start mode=quick
port=20559`, `endpoint healthy`, `tsnet ... -> 127.0.0.1:20559`, exactly one
cloudflared process (pointing at 20559), and both public names answering 200
(`*.trycloudflare.com` and the tailnet URL).

`go test ./internal/tunnel/ ./internal/app/` pass; `assembleDebug` succeeds.
