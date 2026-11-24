# 9router-go Android — analisis proses, pemakaian personal (single instance)

Dokumen ini mencatat **proses yang benar-benar dijalankan** untuk membangun,
memasang dan memverifikasi aplikasi Android 9router-go, lalu menilai apa yang
bisa disederhanakan ketika targetnya **satu instance milik operator sendiri**,
bukan penjualan gateway ke banyak pembeli.

Tanggal analisis: 2026-11-23. Perangkat verifikasi: Redmi 4 (`61459b807d04`),
Android 10 / API 29, non-root.

---

## 1. Rantai proses: dari sumber ke layar

### 1.1 Gateway Go menjadi biner Android

```
GOOS=android GOARCH=arm64 CGO_ENABLED=0
  go build -ldflags="-s -w -X 9router/proxy/internal/updater.CurrentVersion=$(cat VERSION)"
  -o 9router-go-android-arm64 ./cmd/9router-go/
```

Tiga hal yang membuat ini bekerja dan bukan sekadar "build ulang":

| Kondisi | Alasan |
| --- | --- |
| `CGO_ENABLED=0` | NDK tidak ada di pipeline. Android tanpa cgo tetap punya `net`, `os`, `sqlite` (modernc). |
| `GOOS=android` | Mematikan `/etc/resolv.conf`, `/etc/passwd`, dan `os/user`; gateway harus diberi nameserver secara eksplisit. |
| `-X ...CurrentVersion` | Versi yang dilaporkan `/api/version` sama dengan `VERSION`, jadi updater membandingkan apel dengan apel. |

Hasilnya ELF arm64 PIE, ~3,4 detik kompilasi, ~45 MB stripped. Di APK ia
dipasang sebagai `lib9router.so` di `jniLibs/arm64-v8a/` — nama `.so` itu bukan
kebetulan: Android hanya mengekstrak dan memberi bit eksekusi pada entri
`jniLibs`, jadi biner CLI disamarkan sebagai pustaka native.

### 1.2 Biner masuk ke APK

`android/app/build.gradle`:

- `minSdk 29` (Android 10) — di bawah itu `ProcessBuilder` ke `filesDir` masih
  bisa dieksekusi, tetapi WebView dan foreground-service API yang dipakai
  aplikasi ini menuntut 29.
- **`targetSdk 28`** — keputusan sadar, bukan kelalaian. Di `targetSdk >= 29`
  SELinux menolak `execve` atas berkas di `filesDir` (`error=13`), sehingga
  biner yang diunduh updater tidak bisa dijalankan. `targetSdk 28` mempertahankan
  domain permissive. Ini satu-satunya alasan APK ini tidak naik ke targetSdk 34.
- `jniLibs.useLegacyPackaging = true` — tanpa ini AGP tidak mengekstrak
  `lib9router.so` ke disk, dan `ProcessBuilder` tidak punya berkas untuk
  dieksekusi.
- `buildConfigField GATEWAY_VERSION` dibaca dari `VERSION` di root repo, jadi
  layar About dan update-check memakai angka yang sama dengan biner.

### 1.3 APK dipasang dan gateway dijalankan

```
adb install -r app-debug.apk
adb shell am start -n go.ninerouter.app/.AppHostActivity
```

Saat aplikasi dibuka, `AppHostActivity` memeriksa `GatewayConfig.startOnAppOpen`;
bila aktif ia memanggil `GatewayService.start()`. Service itu:

1. memposting notifikasi foreground dalam 5 detik (batas `startForegroundService`);
2. menyiapkan berkas token CLI (`machine-id`, `auth/cli-secret`) karena gateway
   Android tidak pernah menulisnya sendiri;
3. menjalankan biner dengan `ProcessBuilder` di `DATA_DIR`, stdout ke
   `gateway.log`;
4. **menutup stdin anak**. Ini yang membuat biner boot sebagai server: dengan
   stdin berupa pipe ia membaca EOF pada menu interaktif dan lanjut ke mode
   headless. Tanpa penutupan ini aplikasi menggantung di menu.
5. mendaftarkan proses ke `InstanceRegistry` dan memantau `waitFor()`.

### 1.4 Verifikasi yang dijalankan

| Lapisan | Perintah / bukti | Hasil |
| --- | --- | --- |
| Kompilasi Kotlin | `./gradlew --offline compileDebugKotlin` | BUILD SUCCESSFUL |
| Unit test | `./gradlew --offline testDebugUnitTest` | 165 test, 0 gagal |
| APK | `./gradlew --offline assembleDebug` | 54 MB |
| Gateway benar-benar hidup | `adb shell ps -A \| grep 9router` | satu proses `lib9router.so`, RSS ~24 MB |
| Health | `GET /health` dari perangkat | `200 {"status":"ok"}` |
| UI | `adb exec-out screencap` | drawer 4 baris, Home tanpa KPI, Settings bersih |

Kesimpulan penting dari proses ini: **klaim perilaku hanya sah bila diambil dari
perangkat**, karena seluruh kelas bug yang ditemukan sesi ini (cleartext
ditolak, WebView navigasi sebelum port listen, probe di main thread, menu
interaktif karena stdin terbuka) lolos dari kompilasi, lint, dan unit test.

---

## 2. Yang dipangkas pada sesi ini

Fitur penjualan dihapus seluruhnya karena target berubah menjadi single instance.

### 2.1 Kelas yang dihapus (13)

| Berkas | Peran |
| --- | --- |
| `InstanceSale.kt` | alur penjualan satu instance |
| `InstancesFragment.kt` | daftar instance |
| `InstanceTunnel.kt` | tunnel per instance |
| `Tenant.kt`, `TenantStore.kt`, `TenantAccess.kt`, `TenantEnforcement.kt`, `TenantsFragment.kt` | penyewa & penegakan kuota/kedaluwarsa |
| `ManagementRoutes.kt`, `ManagementSection.kt`, `ManagementServer.kt`, `ManagementPortal.kt`, `ManagementAuth.kt` | panel manajemen jarak jauh |
| `ManagementCommandReceiver.kt` | broadcast `am broadcast` untuk kendali panel |
| `InstanceStore.kt`, `Instance.kt` | penyimpanan & model multi-instance |

`InstanceRegistry` **dipertahankan** tetapi ditulis ulang: dari map ber-key
instance-id menjadi satu proses tunggal. Ia tetap ada karena service, notifikasi
dan layar Status harus membaca "apakah gateway hidup" dari satu sumber, bukan
tiga.

### 2.2 Pengganti: `GatewayLaunch`

Logika yang dulu tersebar di `instanceLaunchPlan` + `InstanceStore` kini satu
objek:

```kotlin
object GatewayLaunch {
    fun dataDir(context): File      // DataDirStore.effectiveDir
    fun logFile(context): File      // <dataDir>/gateway.log
    fun baseUrl(context): String    // GatewayConfig.dashboardUrl()
    fun env(context): Map<String,String>
}
```

`env()` mengisi `DATA_DIR`, `HOST`, `PORT`, `DNS_SERVERS`, `ROUTER_MASTER_KEY`,
`NATIVE_LIB_DIR`, `INITIAL_PASSWORD`. Itu seluruh kontrak yang dibutuhkan biner
Android untuk menjalankan satu gateway.

### 2.3 Yang dihapus di UI

- Drawer: 6 baris → **4** (Home, Settings, Logs, About). Instances & Tenants
  hilang; Dashboard tetap sebagai footer.
- Home: kartu "sales dashboard" (KPI instance/tenant/needs-action, daftar
  aktivitas, tiga tombol cepat jualan) dan penegakan masa aktif tenant.
- Settings: wadah panel manajemen, tombol reset pada header (sekarang tombol
  Reset to default di dalam kartu password).
- 142 string menjadi yatim dan dihapus; 6 layout (`fragment_instances`,
  `fragment_tenants`, `view_instance_row`, `view_tenant_row`,
  `dialog_instance_limits`, `dialog_tenant_form`) dihapus.
- Manifest: receiver `ManagementCommandReceiver` dihapus, termasuk
  `exported="true"` miliknya — permukaan serang yang tidak lagi punya tujuan.

### 2.4 Angka akhir

| Ukuran | Sebelum | Sesudah |
| --- | --- | --- |
| Berkas Kotlin | 70 | 55 |
| Baris Kotlin | ~16.900 | 12.849 |
| Layout | 29 | 23 |
| Unit test | 200 (5 gagal: Tailscale) | 165, 0 gagal |
| Proses gateway saat jalan | N (per instance) | 1 |

Catatan: 5 tes Tailscale (`ReachabilityConnectorGroupsTest`,
`ReachabilityModeFieldsTest`, `ReachabilitySectionSplitTest`,
`ReachabilityTailscaleNoteTest`, `HomeLayoutTest`) tetap gagal compile karena
fitur Tailscale ada di `HEAD` tetapi tidak di worktree. Itu pekerjaan pihak
ketiga yang belum selesai dan **bukan** akibat pemangkasan ini; angka 165
dihitung dengan kelima berkas itu disingkirkan sementara.

---

## 3. Apa yang masih berlebih untuk single instance

Urutan berdasarkan rasio "beban perawatan ÷ manfaat" pada pemakaian pribadi.

### 3.1 Harus disederhanakan

| Bagian | Masalah | Usulan |
| --- | --- | --- |
| `DashboardApi.kt` (1.338 baris) | Membungkus seluruh REST dashboard: providers, combos, keys, tenants, plans, usage, skills, proxy pools. Untuk pemakaian sendiri, sebagian besar tidak pernah dibuka dari HP. | Pangkas ke yang benar-benar dipakai dari layar: API keys, settings, version, usage summary. Sisanya biarkan dashboard web. |
| `ReachabilitySection.kt` (955) + `DashboardSettingsSection.kt` (853) | Dua layar pengaturan besar yang memantulkan form web. | Settings native cukup: password, bind address, port, data dir, autostart, update. Sisanya buka dashboard. |
| `DataDirMigrator.kt` + `DataDirBackup.kt` | Fitur pindah/backup direktori data. Untuk satu instance, pindah direktori adalah operasi sekali seumur instalasi. | Pertahankan migrasi; hapus backup berbasis folder (adb pull atau `cp` sudah cukup). |
| `InAppUpdater.kt` (517) + `GatewayBinaryUpdater.kt` | Dua jalur update: APK dan biner gateway. | Untuk personal, cukup update biner (tanpa reinstall APK) — jalur ini sudah terbukti dan menjadi alasan `targetSdk 28`. |

### 3.2 Yang justru harus dipertahankan

| Bagian | Alasan |
| --- | --- |
| `GatewayService` + `InstanceRegistry` | Satu-satunya yang menjaga gateway tetap hidup melewati Doze dan task-killer. |
| `GatewayProbe` | Gerbang semua navigasi WebView; bug `NetworkOnMainThreadException` di sini pernah membuat UI melaporkan "gateway mati" padahal hidup. |
| `GatewayBinary.resolve` + fallback bundled | Menjaga instalasi tidak permanen rusak bila biner hasil update tidak bisa dieksekusi. |
| `CliToken` + `ensureTokenFiles` | Tanpa berkas token, setiap stop jatuh ke `destroy()` dan memotong transaksi SQLite. |
| `targetSdk 28` | Satu-satunya yang membuat biner di `filesDir` bisa dieksekusi. Menaikkannya mematikan update biner dalam aplikasi. |

### 3.3 Jebakan yang terbukti, jangan diulang

1. **`git checkout` pada berkas layout** mengembalikan seluruh pemangkasan di
   berkas itu. Simpan perubahan layout bertahap atau commit lebih dulu.
2. **Skrip Python penghapus blok XML** mudah salah batas dan menghasilkan tag
   pembuka yang hilang. Validasi dengan `xml.dom.minidom.parse` setelah setiap
   penghapusan.
3. **Tes yang mengklaim "koneksi ditolak"** rapuh: mesin pengembang mungkin
   benar-benar menjalankan gateway di port default. Uji *dispatch* (jumlah
   pemanggilan dispatcher), bukan verdict jaringan.
4. **String yatim menumpuk tanpa terlihat.** Setelah menghapus fitur, jalankan
   pemindai `R.string.*`/`@string/*` dan hapus hanya yang menjadi yatim akibat
   perubahan itu — 147 string lain sudah yatim sebelum sesi ini.

---

## 4. Alur akhir untuk pemakaian personal

```
1. Pasang APK sekali            adb install -r app-debug.apk
2. Buka aplikasi                gateway naik otomatis (startOnAppOpen)
3. Atur password                Settings → Dashboard password
4. Pakai dari dashboard         footer drawer → WebView 127.0.0.1:20130
5. Update biner tanpa APK       Settings → Update gateway binary only
6. Auto-start setelah reboot    Settings → Start on boot
```

Tidak ada langkah yang membutuhkan instance kedua, tenant, atau panel manajemen.
Karena itu seluruh bab 2 dokumen ini adalah pengurangan, dan bab 3 adalah sisa
pengurangan yang masih layak dikerjakan.
