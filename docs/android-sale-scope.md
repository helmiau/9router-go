# Cakupan Jualan Android — Server 9router + API Keys

Dokumen inventaris fitur **jualan** di APK `apk-android`: apa yang sudah ada,
apa yang belum, dan keputusan yang masih menunggu pemilik. Sumber acuan
implementasi, bukan rencana aspirasional — tiap klaim di sini bisa dibuka di
file yang disebutnya.

Ditulis 2026-11-20 setelah sesi yang mengerjakan Dashboard Penjualan di Home,
dialog aksi Instances/Tenants, kategori Settings baru, dan perbaikan tunnel
`ensureSecurityGate`. Sebelum ini tidak ada satu pun file yang menggambarkan
cakupan jualan; sesi sebelumnya sempat salah menyebut pekerjaan porting web
"belum dikerjakan" karena hanya membaca ringkasan memori, bukan repo.

## Dua produk yang dijual

| Produk | Yang diterima pembeli | Yang TIDAK diterima | Jalur kode |
|:--|:--|:--|:--|
| **Jual API key** (`sellKey`) | satu credential (`key`) + URL publik tunnel | password dashboard, arsip backup, alamat LAN | `InstanceSale.sellKey` → `DashboardApi.createApiKey` → `InstanceTunnel.enable` → pesan Telegram |
| **Jual hosting/dashboard** (`sellHosting`) | URL publik tunnel + password dashboard yang baru dirotasi | API key, arsip backup, alamat LAN | `InstanceSale.sellHosting` → `DashboardAuthClient.changePassword` → `InstanceTunnel.enable` → pesan Telegram |
| **Jual instance/pelepasan** (`sell_instance`) | pembeli menerima gateway: DB di-zip dan dikirim ke Telegram operator, lalu record+direktori instance dihapus | — | `InstanceSale.backup(releaseAfter = true)` → `InstanceStore.delete` |

Pemisahan ini disengaja dan didokumentasikan di `InstanceSale.kt` (komentar
`sellHosting`): key = kredensial untuk mengarahkan trafik, hosting = kredensial
untuk masuk dashboard. Satu instans menjual keduanya secara terpisah.

## Alur jualan — properti keselamatan

Urutan operasi bukan detail implementasi, tapi properti yang menjaga pembeli
dan operator (`InstanceSale.kt` header class + `TenantAccess.kt` header):

1. `sellKey`: cek gateway hidup (probe `health`, bukan `isRunning`) → mint key
   → **baru** nyalakan tunnel → cek `tunnel.running && status().running` →
   kirim. Kegagalan sebelum langkah terakhir tidak meninggalkan tunnel
   menyala untuk gateway yang tak terjual.
2. `sellHosting`: sama, dengan rotasi password lebih dulu. Password dibuat
   lokal 24 karakter (`SecureRandom`, alfabet URL-safe), hanya pembeli yang
   melihatnya; app tidak menyimpannya. Gateway yang password-nya sudah pernah
   diganti akan **gagal rotasi** — hasil yang benar, karena app tidak memiliki
   kredensial lama untuk disebutkan.
3. Tunnel tidak naik **bukan** alasan menolak jual: gateway masih mendengarkan
   di LAN, jadi jualan dilanjutkan dengan URL LAN (`startTunnel` menyalin
   `started` ke `publicUrl = http://$lan:$port/` dan mencatat alasannya di
   log).
4. `sell_instance` (pelepasan): backup dicatat hasinya **didahului** delete.
   Backup yang gagal membatalkan pelepasan.

## Suspend / resume tenant

`TenantAccess` — satu operasi dipanggil dari layar Tenants **dan** portal
manajemen, supaya keduanya tak bisa berbeda. Sebelum ini portal hanya
menghentikan proses dan menulis flag, sementara layar Tenants hanya menulis
flag: tenant yang di-suspend dari HP tetap menerima trafik.

Urutan suspend: matikan keys → hentikan gateway (`awaitStopped`) → tulis flag.
Urutan resume: start gateway → probe `health` → aktifkan keys → tulis flag.
Tenant yang masa berlakunya habis tetap expired setelah di-resume (resume
mengangkat suspensi operator, bukan tanggal).

## Model data

- `Tenant.kt` — `name`, `contact` (bebas: handle/telepon), `instanceId`
  (kosong = belum ada gateway), `plan` (teks bebas), `quotaTokens` (0 =
  tak terbatas), `expiresAt` (epoch ms, 0 = tanpa kedaluwarsa), `status`
  (`ACTIVE`/`SUSPENDED`), `notes`, `createdAt`. `statusWire()` menjaga nilai
  JSON sesuai web UI.
- `TenantStore.kt` — satu JSON array di `filesDir/tenants/tenants.json`, tulis
  atomik. `add/edit/copy` per-field sehingga rename tidak mereset kuota.
- `InstanceSale.SaleResult` — `Sent`, `NotConfigured` (Telegram belum diatur),
  `Rejected`, `Failed(reason)`.

## UI yang sudah ada

**Home (`HomeFragment` + `fragment_home.xml`)** — kartu Sales di atas
Addresses:
- 3 KPI: instance jalan, tenant aktif, perlu tindakan (`needsActionCount`).
- "Recent buyers" + empty state "No buyers yet. Sell a key from the Instances
  screen to bind one."
- "Needs attention": instance mati / tenant expired / tenant suspended.
- 3 tombol aksi cepat: New instance, Sell a key, Sell hosting.
- Dibaca ulang tiap `onResume`.
- Kartu API Keys terpisah: daftar + tombol create (dialog), status aktif.

**Instances (`InstancesFragment`)** — kartu per instans punya tombol utama
Start/Stop (`toggle`) + tombol aksi (`actions`) yang membuka dialog 8 item
(`showActions`): Edit budgets, Restart, Open dashboard, View log, Back up,
Sell, Sell hosting, Delete and release. Pilih "Sell" → dialog pilihan
(instance / key). Long-press juga bekerja (edit limits). Tombol Sell untuk
instance utama ditolak dengan alasan yang sama seperti dulu.

**Tenants (`TenantsFragment`)** — baris per tenant; tombol di ujung baris
membuka dialog aksi (`showActions`): edit, suspend/resume (label berganti
sesuai status), bind instance, delete (dikonfirmasi terpisah). Form add/edit
memuat kuota token + tanggal kedaluwarsa.

**Settings** — kategori baru:
- `ds_cat_tokensaver` "Routing Strategy and Token Saver" (RTK 7 kontrol +
  Caveman + Ponytail + ADHD + semantic cache).
- `ds_cat_tenant` "Tenant and quota defaults" (kuota token + hari akses untuk
  penjualan berikutnya).
- Management panel: `ManagementSection` (portal operator, token/password).

**Tunnel** — `ApiKeysFragment` **tidak ada**; API key dikelola dari Home
(`renderApiKeys` + dialog create pada `api_keys_card`).
`TunnelApiClient.enable()` dan `tailscaleEnable()` kini memanggil
`ensureSecurityGate()` lebih dulu: baca `/api/settings`, kirim patch
`{"requireApiKey": true}` bila gate masih mati. Ini menutup penolakan
"security required" pada layar Reachability Home/Instances. `InstanceTunnel`
sudah punya gate sendiri sejak sesi sebelumnya.

## Yang belum ada / belum terverifikasi

| Hal | Status |
|:--|:--|
| Verifikasi visual 3 rombakan (dialog aksi Instances/Tenants, Dashboard Sales Home, kategori Settings baru) di device | **Belum pernah terlihat.** `uiautomator dump` gagal `could not get idle state` karena poller Home; verifikasi hanya lewat build sukses + proses hidup + `FATAL=0` di logcat |
| Verifikasi live tunnel (Cloudflare & Tailscale) setelah fix gate | **Belum diuji.** Perlu gateway hidup + layar Reachability diangkat |
| Tombol Run/Restart: label & ikon | **Belum terlihat.** Kode `runButton.setText(if (alive) R.string.action_restart else R.string.action_run)` sudah masuk, APK terpasang, tapi teks tombol belum dikonfirmasi di layar. Ukuran tombol = 48dp (bukan 56dp) dengan ikon `ic_play_arrow`/`ic_stop` |
| Jualan API key: alur end-to-end (mint → tunnel → Telegram) | Implementasi ada; belum ada smoke test e2e di sesi ini |
| Kuota token tenant: apakah gateway benar-benar membatasi pemakaian | **Belum diverifikasi.** Kuota disimpan di record tenant; pencopotan akses dilakukan lewat `setApiKeyActive(false)` pada suspend, bukan penegakan batas token |
| Expiry tenant otomatis | Hanya tampil di "Needs attention"; **tidak ada** pemutusan otomatis saat tanggal lewat |
| Integrasi dengan dashboard web parity halaman Providers/Combos/Usage/Quota Tracker/Token Saver/Security/Persona | Spec sudah ada di folder bertitik (`.providers-analysis/`, `.combos-analysis/`, `.usage-analysis/`, `.quota-analysis/`, `.tokensaver-analysis/`, `.security-analysis/`, `.skills-analysis/`, `.media-analysis/`, `.plans-analysis/`, `.proxypools-analysis/`); **porting native belum dikerjakan** |

## Keputusan yang menunggu pemilik

1. **Kuota token**: cukup sebagai catatan + suspend manual, atau perlu
   penegakan otomatis (gateway memutus saat kuota terlampaui)?
2. **Expiry otomatis**: haruskah tenant expired diputus otomatis, atau cukup
   tampil sebagai "perlu tindakan"?
3. **Portal jualan**: `ManagementPortal/ManagementServer/ManagementRoutes`
   sudah ada dengan auth token/password — perlu dibuka (expose tunnel) atau
   tetap lokal saja?
4. **Verifikasi tumpang tindih (overlapping)**: urutan prioritas setelah
   verifikasi visual dialog aksi, Home Sales, dan Settings selesai.

## Cara memverifikasi ulang klaim di dokumen ini

```bash
# File inti jualan
ls android/app/src/main/java/go/ninerouter/ | grep -E "Sale|Tenant|Instance|Management"

# Alur jualan: cari pemanggilan sell* di UI
grep -n "sellKey\|sellHosting\|backup" android/app/src/main/java/go/ninerouter/InstancesFragment.kt

# Cakupan Settings: kategori baru
grep -n "ds_cat_tokensaver\|ds_cat_tenant" android/app/src/main/res/values/strings.xml

# Bahasa UI jualan
grep -cE 'name="(sell_|tenant_|api_keys_|dash_)' android/app/src/main/res/values/strings.xml   # 93 string
```

`205 tes unit lulus, 0 gagal` (`gradlew --offline testDebugUnitTest`) dan
`gradlew --offline assembleDebug` sukses — itu bukti kompilasi, **bukan**
bukti perilaku di layar. Yang butuh mata manusia: tiga rombakan UI + label
tombol + alur jualan sampai pesan Telegram terkirim.

**Catatan penyusunan:** pendaftaran cakupan ini sendiri sempat menemukan
`HomeLayoutTest.kt` tidak lagi kompilasi — tiga assertion masih mengacu
`R.id.endpoint_row`/`R.id.endpoint_text` yang baru saja dihapus dari layout
(`gradlew testDebugUnitTest` gagal `BUILD FAILED ... compileDebugUnitTestKotlin`).
Tes diperbaiki agar menjaga yang benar (kehadiran & urutan tombol Run/Stop +
tinggi sentuh tombol), dan `Widget.App.Button.Compact` dinaikkan dari 36dp ke
**48dp** supaya memenuhi target sentuh yang dijaga tes sendiri. Jadi klaim
"205 tes lulus" di atas sah, tapi hanya setelah suite diperbaiki — bukan
alasan untuk menyatakan UI sudah terverifikasi.