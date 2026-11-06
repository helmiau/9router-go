### Fixed

- **The Android dashboard WebView kept serving a previous build's shell after an upgrade** (symptom: `lib9router.so` replaced, dashboard opened showing the old UI with no visible way to tell it apart from a current one):
  - Root cause 1: `web/public/sw.js` hardcoded `CACHE_NAME = '9router-go-static-v2'`, a name that had not changed since #382. A service worker registered by the previous build stayed installed and kept answering from its own storage, which outlives the HTTP cache setting the gateway's asset handler sets (`no-cache` on `index.html`, `immutable` on hashed assets).
  - Root cause 2: `MainActivity` configured the WebView with `LOAD_DEFAULT`, so the WebView kept its own copy of the dashboard even though the gateway revalidates every time.
  - Root cause 3: the worker never called `cache.put` — the fetch handler was network-first with no store step — so the offline fallback always returned a synthetic 503.
  - Fix: key the cache on the build version. The page registers `/sw.js?v=<__APP_VERSION__>`, the worker derives `CACHE_NAME` from that query, and `activate` deletes every cache whose name is not the current one. The fetch handler stores complete same-origin GET responses and matches with `ignoreSearch`, which is what makes the fallback work now that the app shell carries a version query. `MainActivity` moves to `LOAD_NO_CACHE` and clears cache/history/form data when the WebView is created.
  - Verification on the paired device (`santoni`, Redmi 4, Android 10): CDP `Runtime.evaluate` on the dashboard page reports one registration whose active script is `http://127.0.0.1:20130/sw.js?v=1.9.16-exp.2`, a controller on that same URL, and exactly one cache key `9router-go-static-1.9.16-exp.2` — the stale `9router-go-static-v2` is gone.
  - A first attempt used `?9router-go-<version>` and silently did nothing: `URLSearchParams` reads that string as one key with an empty value, so `searchParams.get('9router-go')` returned `null` and the worker fell back to the fixed cache name. The parameter must carry an explicit `=`.

### Fixed

- **The launcher drawer header reported "Gateway stopped" while the gateway was serving** (symptom: dashboard loaded from `127.0.0.1:20130` next to a red dot and the stopped label):
  - Root cause: `NavDrawer.refreshStatus` read only the in-process `GatewayService.isRunning` flag. A gateway started by a previous install of the app, or one that outlived the service that launched it, keeps serving while the flag says stopped, because the flag lives in the process that died.
  - Fix: `probeAlive()` asks the gateway's `/health` endpoint on a daemon thread with a 500 ms budget — the same route `MainActivity.waitForListener` polls — and repaints the status only when the flag and the gateway disagree. The probe is skipped when the flag already says running, because there is nothing to correct.
  - Verification on the paired device: gateway started outside the app (`lib9router.so` launched directly, no `GatewayService`), drawer header reads "Gateway running" with the running dot after the probe returns.
