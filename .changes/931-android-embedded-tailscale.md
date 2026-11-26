### Tailscale Funnel from the Android app, with no binary and no root

Android has no `tailscale` binary to shell out to: the Play Store app is a
VpnService daemon with its own UI and exposes no CLI (`pm list packages` shows
nothing on the test device, `which tailscale` finds nothing), and bundling
`tailscaled` into `jniLibs` would still fail because it needs `/dev/net/tun`,
which only a VpnService can open. The CLI path in `internal/tunnel/tailscale.go`
was therefore unreachable on this platform and the Tailscale card had nothing to
drive.

The node now lives inside the process via `tailscale.com/tsnet`: userspace, no
TUN device, no root, no VpnService, and it builds for `android/arm64` with
`CGO_ENABLED=0` (verified, and again for the five release targets so the
portable-single-binary guarantee is intact).

- `internal/tunnel/tsnet_embedded.go` (`//go:build tsnet`) starts a node, calls
  `ListenFunnel("tcp", ":443")` and forwards every connection to the gateway on
  loopback. `Funnel` only accepts 443/8443/10000, so the forward is the job, not
  a workaround.
- `internal/tunnel/tsnet_stub.go` (`//go:build !tsnet`) keeps every exported
  symbol so the package compiles once and callers carry no build tags. A build
  without the tag reports "this build has no embedded Tailscale" rather than
  offering a button that can only fail.
- `Makefile`: only `cross-android-arm64` passes `TAGS=tsnet`. Every other target
  keeps the CLI path, because their daemon already exists and holds their
  identity. `cross-one` gained the optional `TAGS` passthrough.
- `scripts/build-android.sh` (new, documented in `android/README.md` but
  missing) builds the library with the tag and fails loudly if `strings` cannot
  find `tailscale.com/tsnet` in the output, which is the one failure that would
  otherwise ship silently.
- Dashboard: `GET /api/tunnel/tailscale-check` answers `embedded: true` before
  probing for a binary, and `POST /api/tunnel/tailscale-enable` routes to the
  embedded node. An auth key is required and refused when empty: an embedded
  node has no browser to complete a login in. `tailscale-disable` tears the node
  down, which the CLI path could not need because its funnel is a `--bg` process.
- Android: a Tailscale card on Home (state dot, auth key field, Start/Stop). The
  key is cleared from the field once accepted and stays in the gateway's settings
  so the node can re-authenticate after a restart.

Updates need no new path. `make cross` already builds the Android asset from
`cross-android-arm64`, so `Settings → Update gateway binary` delivers a binary
that carries tsnet; the in-place updater is unchanged, including its checksum
requirement.

Two bugs found and fixed while verifying on device:

- The card rendered "This build has no embedded Tailscale" when the gateway had
  simply not finished booting: a failed read and a build without the tag were the
  same four false fields. `TailscaleState` gained `reachable`, the card says
  "Waiting for the gateway to answer…" instead of a wrong permanent verdict, and
  it repaints on every `refresh()` rather than only on attach.
- Bind address and the tunnel surface met edge to edge (measured: the last bind
  pixel row touched the first tunnel row), so two different subjects read as one
  card. The `<include>` now carries `layout_marginTop="16dp"`; measured gap
  14.9dp.

Verified: `go test ./internal/tunnel/ ./internal/handlers/dashboard/` pass;
tagged and untagged builds both compile; five portability targets build with
`CGO_ENABLED=0`; on device `GET /api/tunnel/tailscale-check` returns
`"embedded":true` and the card renders with the key field enabled.
