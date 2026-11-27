### Cloudflare tunnel: the custom hostname and the credential fields survive a Save

Four separate faults made a saved tunnel setting look unsaved, and one of them
actually deleted it.

**The hostname was erased by the next enable.** `HandleTunnelEnable` wrote
`tunnelCustomDomain` unconditionally after a successful enable, so every
quick-tunnel start (where the hostname field is not even shown) overwrote a
saved hostname with `""`. It was also written *after* the enable returned, so an
enable that failed lost the hostname as well. It is now written before the
attempt, and only when the field carries a value, exactly like the tunnel token
and the Cloudflare credentials beside it. `HandleTunnelRepairOrigin` and the
restore path both read that key, so losing it broke them too.

**The zone and the hostname were never put back in the form.** The gateway has
reported `cfZone` and `customDomain` in `GET /api/tunnel/status` all along;
`ReachabilitySection.render` filled the token and API-token boxes and stopped
there, so the operator found two empty fields next to a tunnel that was using
both values. Both are now filled, still only into an empty box so a mid-edit
field is never overwritten.

**The Tailscale key was read from the wrong object, then cleared on purpose
twice.** `TunnelStatus.from` parsed only the `tunnel` object; the auth key lives
in the sibling `tailscale` object, so the box stayed empty after a restart.
`showTailscaleUrl` and the success branch of `startTailscale` also called
`setText("")` on it, which is what made a stored credential look unstored. The
key is now parsed from `json.tailscale.authKey`, filled into the field, and left
there; the field is masked (`textPassword` with the reveal toggle) so keeping it
costs nothing.

**The Android binary was built without `tsnet`.** `embedded` answered false and
the card said "This build has no embedded Tailscale" over a node the gateway was
already running. The Makefile's `cross-android-arm64` target passes `-tags
tsnet` and nothing else did; the library is now built with it (62 MB, up from
45 MB).

Verified on device: the Tailscale card reads `running`, shows
`http://9router-go-1.taild01b5.ts.net`, and the auth key comes back masked after
a cold start. `/api/tunnel/status` reports `embedded: true` from
`tailscale-check`.
