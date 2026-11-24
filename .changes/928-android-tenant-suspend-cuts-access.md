### Android: suspending a tenant from the phone cuts their access

The Tenants screen's suspend wrote the status flag and nothing else. Nothing
authenticates against that record — the tenant's keys are rows in their own
gateway's database and their gateway is a child process on this phone — so a
tenant suspended from the phone kept routing and kept being served, while every
screen read "Suspended". The management panel's route always stopped the
gateway and deactivated the keys first; the phone did not.

- **`TenantAccess` holds the operation both callers now share** (`feat(android)`). [`TenantAccess.suspend`] deactivates every key on the tenant's own
  gateway, stops that gateway, waits for the child to be gone, and only then
  writes the flag. [`TenantAccess.resume`] starts the gateway, waits for its
  `health` route, activates the keys, and writes the flag last. A refusal
  leaves the tenant exactly as they were and returns the gateway's own
  sentence — which credential or which process to look at — rather than a
  status code.
- **The order is the safety property, in both directions** (`feat(android)`).
  A suspension that fails part-way leaves the tenant serving, not half-cut:
  the flag is the last write, so a row can never read "Suspended" over a
  gateway that is still answering. A resume that fails to boot leaves the
  tenant suspended, because the keys it would hand back are reached over that
  gateway's own API and there is nothing to reach.
- **The resume's verdict is the health probe's, not the process flag's**
  (`fix(android)`). `isRunning` only proves a child process exists, and a Go
  server that holds the port takes a moment after that before it binds.
  `TenantAccessTest` pins the same decision `InstanceSaleGatewayTest` pins on
  the sale path: a process alive with health never answering is not up, so the
  keys are not switched on against a route that would answer nothing.
- **The Tenants screen's action is now a coroutine with its outcome reported**
  (`feat(android)`). The row is refreshed rather than optimistically updated, so
  a refusal leaves it reading what the tenant actually is, and the reason is
  shown instead of a Toast claiming the tenant was suspended. Verified by
  `gradlew :app:testDebugUnitTest` (197 tests) and `compileDebugKotlin`.