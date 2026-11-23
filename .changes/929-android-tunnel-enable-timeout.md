### Android: a quick tunnel no longer takes a minute to enable, and no longer 500s
`POST /api/tunnel/enable` burned the full 60s health budget and answered 500 for
a tunnel that had already connected. Four independent causes, all in
`internal/tunnel`:

- **The probe polled the wrong address** (`fix`). A quick tunnel has two
  candidate addresses: the `*.trycloudflare.com` hostname cloudflared just
  printed, and the public alias `r<shortId>.<worker host>` that only answers
  once a mapping service has propagated the registration — and under the
  default worker host with nothing installed, never answers at all. The old code
  probed the alias first and waited out the whole 60s against a host that was
  never going to reply. `probeTargetFor` now polls the endpoint that
  demonstrably serves (the tunnel hostname when it is known, the alias only when
  there is nothing else), and `TestProbeTargetForPrefersTheServingEndpoint`
  pins the choice.
- **A client that hangs up aborted the provisioning** (`fix`). The health wait
  ran on the request context, so an Android client whose read deadline fired —
  or a closed tab — cancelled the probe mid-flight. That left cloudflared
  running, the state file written, and the operator told "500" for a connected
  tunnel. The wait now runs on `context.WithoutCancel(ctx)`: a hang-up must not
  abort a probe whose job is to finish this gateway's own public address, and
  `WaitForHealth` bounds itself by `healthTimeout`, so detaching costs a bounded
  wait, not a leak. `TestWaitForHealthHonoursCancel` pins the other half — an
  explicit cancel still stops it.
- **The public URL hard-coded its host** (`fix`). `publicURL` always built
  `https://r<id>.abc-tunnel.us`, so an operator who pointed `tunnelWorkerUrl` at
  their own mapping service got a dashboard address on a domain that no longer
  mapped the shortId: the tunnel worked, the reported URL was wrong, and nothing
  in the log said so. `workerHost` derives the host from the configured worker
  URL, falling back to the default only when the override does not parse — a
  public URL of `https://rabc123.` would read as a working link far longer than
  an empty string does.
- **The placeholder config landed in a directory SELinux blocks** (`fix`).
  `writeQuickTunnelConfig` used `os.MkdirTemp("", ...)`, which on the Android
  app — a child process with no readable `TMPDIR` — fell back to
  `/data/local/tmp`, a path an `untrusted_app` context may not write, so every
  quick-tunnel enable failed at `mkdir ...: permission denied` before cloudflared
  was ever spawned. It now writes under the data directory, the one path the
  gateway is guaranteed to be able to write, with no `os.TempDir` fallback (on
  Android that fallback *is* the path this exists to avoid). The body is `{}`
  rather than a comment-only line: cloudflared decodes the file as YAML and
  rejects a document with no node at all — a comment-only file is "empty", and
  the process exits with "Configuration file … was empty" before it ever asks
  the edge for a hostname. An empty mapping is a node, so it decodes to a zero
  `Root` and the quick tunnel proceeds.

Verified: `go build ./internal/tunnel/`, `go vet ./internal/tunnel/`,
`go test ./internal/tunnel/` (ok). On-device: `POST /api/tunnel/enable` returns
200 in ~10s (was 500 after 60s) and the Home screen reports the tunnel running
with its stable URL.
