### Restart no longer kills the gateway it just started, and Set shows the real bind

Pressing **Set** on the bind card left the gateway dead. The preference was
written (`host=0.0.0.0`) but `gateway.log` ended at `Server stopped gracefully`
with no new start, so the dashboard answered nothing and the operator read the
switch as a control that does nothing.

Three defects stacked on the same path, each visible only after the one before
it was fixed:

- `GatewayService.restartGateway()` called `stopGateway()`, which ends with
  `stopSelf()`. The system then tore the service down on the very line that was
  about to start the new child. `stopGateway(stopService)` now takes a flag and
  the restart passes `false`.
- The waiter thread for the **replaced** child woke from `waitFor()` and called
  `InstanceRegistry.remove()` plus `stopSelf()` unconditionally, so it cleared
  the claim of the child a restart had just registered and stopped the service
  out from under it. Observed on device as `shutdown request answered 200`
  followed by the new child exiting with code 0 seconds later.
  `InstanceRegistry.removeIfCurrent(exited)` compares identity before clearing,
  and a waiter whose child is no longer current logs `replaced gateway exited`
  and touches nothing. `put`/`remove` are synchronized so the compare cannot
  interleave with a registration.
- `stopGateway` released the claim *after* the child had exited, which is after
  the waiter thread had already woken. It now releases before the shutdown
  request, so the waiter's compare fails by construction rather than by timing.

The bind summary under the card's title read `127.0.0.1:20130` while the gateway
listened on `0.0.0.0`. That line is labelled "Bind address & port", and the
value came from `dashboardUrl()`, which deliberately rewrites a wildcard bind to
loopback because that is what a *local client* must dial. Correct for the
addresses card, wrong for a line describing the bind: it made a working LAN
switch look inert. It now prints `config.host:port`.

Verified on the test device (Infinix X6882): two `Set` presses 4 s apart, with
the connector already running, end at `Server is ready to handle requests at
0.0.0.0:20130` with `replaced gateway exited with code 0` in the log, the
dashboard answering, `/api/tunnel/status` reporting `state=connected`, and both
public names answering `200` on `/` (`*.trycloudflare.com` and the alias).

The host text field became a two-state switch for the same reason the summary
was misleading: only `127.0.0.1` and `0.0.0.0` are meaningful, and a free-text
host invited values that fail to bind or bind the wrong interface.
