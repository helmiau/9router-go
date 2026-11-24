### Android: Tailscale is its own connector, not a fourth Cloudflare mode
The Tunnels section put Tailscale in the same radio group as the three
Cloudflare modes, which made it a *shape of Cloudflare request*. It is not one:
Tailscale publishes to the operator's own tailnet rather than the open
internet, it has its own enable/disable routes, and the gateway runs it at the
same time as a Cloudflare tunnel. Two states followed from the shared group,
and neither is something the gateway supports:
- Choosing a Cloudflare mode hid the Tailscale auth key. A headless gateway —
  the case the key exists for — lost the credential it cannot start without,
  and the operator had to reselect the Tailscale row to get the field back.
- Choosing the Tailscale row and pressing the Cloudflare button called
  `POST /api/tunnel/enable`, starting cloudflared for an operator who asked
  for Funnel.
- `view_reachability.xml` splits the two: `tunnel_mode_group` keeps exactly
  quick / named / auto, and a new `tunnel_tailscale_group` holds the two
  Tailscale rows — "Login link" and "Auth key" — which differ only in how the
  node authenticates. The auth key field now appears for the auth-key row
  instead of for a Cloudflare mode.
- `ReachabilitySection` gained `startTailscaleFromForm`, so each connector's
  button calls only its own route. `startFromForm(forceTailscale)` and the
  `tunnel_mode_tailscale` radio id are gone; `applyMode` no longer touches the
  Tailscale field, and the new `applyTailscaleLoginMode` owns it.
- The visibility rule moved into `tailscaleKeyVisible(checkedId)` in the
  companion object, following the existing `tailscaleNoteRes` pattern: pure,
  testable without an Activity, a coroutine, or a gateway behind it. It answers
  `null` for a Cloudflare mode — such a mode has no say in the field, which is
  the point of the split — and `null` for an unselected group rather than
  guessing a default between inflation and `attach()`.
- `ReachabilityConnectorGroupsTest` asserts both halves: the built layout's row
  ids per group, and the decision function. `HomeLayoutTest` reaches into the
  new group.
Verified by the unit suite (7 new assertions), `gradlew :app:compileDebugKotlin`,
`gradlew :app:testDebugUnitTest`, and on a device (Android 14, 1080×2460):
selecting each Cloudflare mode leaves the Tailscale group's selection intact
and its auth-key field visible, and selecting "Auth key" shows the field while
"Login link" hides it again.
