### Android: tunnel enable inputs persist, so a restored tunnel can be re-enabled
`POST /api/tunnel/enable` stored only the tunnel token. The Cloudflare API token
was persisted but the **zone** and **account id** were dropped, and `GET
/api/tunnel/status` never reported them back. That meant a tunnel whose
credentials a backup restored could not be started again: Auto Setup has no
zone to re-provision against, and a seller with several Cloudflare accounts
could not pin the restore to the account the tunnel was created in.

- `HandleTunnelEnable` now persists all three enable inputs through a single
  `persistTunnelCredentials` helper (`tunnelCfApiToken`, `tunnelCfZone`,
  `tunnelCfAccountId`), each only when non-blank, so a blank enable never
  clobbers what a restore already stored.
- `HandleTunnelStatus` reports `cfZone` and `cfAccountId` back from settings,
  so the operator (and a restore) can see which tenant the tunnel belongs to.

Verified: `go build` + `go vet` + `go test ./internal/handlers/dashboard/`
(`TestHandleTunnelEndpoints/TunnelStatus_ReturnsCfZone`,
`TestHandleTunnelEndpoints/PersistTunnelCredentials`) — ok.
