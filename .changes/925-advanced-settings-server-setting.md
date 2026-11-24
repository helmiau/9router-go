### Dashboard: advanced-settings disclosure becomes a server setting

The dashboard's "Advanced settings" switch — the one that unfolds the heavy
Settings blocks — used to live in the browser's `localStorage`, mirrored into
the Android app's `SharedPreferences` and pushed into the dashboard's WebView.
That made three copies of one value: the native switch could not say what it
was before the dashboard tab had ever been opened, and an operator who unfolded
the blocks on a desktop lost that choice on their phone.

The value is now `advancedSettingsVisible` on the settings row (`api/settings`),
so every surface reads and writes one value:

- `web/src/lib/advancedSettings.svelte.ts` holds the dashboard's copy, seeded
  from the boot-time settings load so the blocks unfold on the first render
  rather than after a save. The browser key is read once and migrated, then
  dropped: a stale copy could win on a later load, which is the drift this
  removes.
- `ProfileSettingsView.svelte` publishes the switch through the existing
  settings-save path, so a native write that lands between two dashboard loads
  is still visible on the next one.
- The Android app's `DashboardDisplayPrefs` now reads and writes the same key
  through `DashboardSettingsStore` instead of `SharedPreferences` + WebView, and
  carries a legacy local value over once when the server has never stored one.
- `dashboard_test.go` covers the round trip: GET returns the stored value, PUT
  accepts it, and a row that predates the key still parses without it.

Verified with `go test ./internal/db/`, the dashboard e2e suite against a fresh
binary, and `make vet-svelte` (unresolved-identifier gate: 0).
