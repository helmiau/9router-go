# TODO — sesi Cak Helmi (2026-11-21)

Status device: Redmi 4X `61459b807d04` (720x1280, d280, Android 10).
Named tunnel SUDAH berjalan. Quick tunnel gagal karena `os.MkdirTemp` di
`/data/local/tmp` (sudah diperbaiki di `internal/tunnel/manager.go:669`).

## Antrian permintaan

### 1. Tombol show/hide token (dialog named tunnel)
- [ ] `ManagementSection.askNamedTunnel`: field token pakai `TextInputLayout` + `passwordToggleEnabled`, atau IconButton `setTransformationMethod` toggle
- [ ] Tombol show/hide tidak mengubah isi token yang tersimpan

### 2. Custom hostname jadi Optional + auto-periksa domain
- [ ] Label `tunnel_hostname_hint` -> "(Optional)" 
- [ ] Hapus validasi wajib `tunnel_hostname_required` di `askNamedTunnel` (hostname boleh kosong)
- [ ] Saat hostname kosong: panggil `POST /api/tunnel/repair-origin` atau `GET /api/tunnel/status` untuk membaca `publicUrl` live, tampilkan domain aktif di `tunnelView`
- [ ] Tetap validasi: token TANPA hostname tetap boleh (panel-only), tapi tampilkan peringatan bahwa address butuh hostname terdaftar di Cloudflare

### 3. Hapus Tailscale dari APK
- [ ] `TunnelApiClient.kt`: hapus `tailscaleEnable`, `tailscaleDisable`, route `/api/tunnel/tailscale-*`
- [ ] `DashboardSettings.kt`: hapus field `tailscaleEnabled`, `tailscaleUrl`, `tailscaleAuthKey`
- [ ] `DashboardApi.kt`: hapus parsing field tailscale di `tunnelStatus`
- [ ] `CopyUrlActivity.kt`, `HomeFragment.kt`, `ReachabilitySection.kt`, `SettingsFragment.kt`, `GatewayConfig.kt`: buang referensi UI
- [ ] `strings.xml`: hapus string tailscale (cek dengan grep sebelum hapus)
- [ ] Network access = auto "Any device on this network (0.0.0.0)" — UI tak perlu pilih lagi, bind langsung `0.0.0.0`

### 4. Password instance: reset + show/hide
- [ ] Reset password default ke `12345678` (saat ini kosong/tak ter-set)
- [ ] **BUG**: reset password per-instance tidak berfungsi — investigasi jalur `ManagementSection.usePassword()` vs `ManagementAuth.setPassword()`; periksa apakah password baru ter-hit gateway yang benar per instanceId
- [ ] Semua kolom input password (panel, instance) pakai show/hide toggle

## Tidak dikerjakan (sesuai instruksi)
- Porting 8 halaman web dashboard (Providers, Combos, Usage, Quota Tracker, Token Saver, Security, Persona) — masih antrian, belum mulai.