# Lintas Stok

Demo inventaris untuk satu gudang pusat dan dua cabang. Staf cabang mengajukan dan menerima transfer untuk cabangnya. Admin gudang mengelola persetujuan dan pengiriman untuk kedua cabang. Frontend menggunakan Next.js, TypeScript, dan Tailwind CSS. REST API menggunakan Go dan PostgreSQL.

## Tampilan aplikasi

### Stok Gudang Pusat

![Tabel stok Gudang Pusat yang membedakan stok fisik, cadangan, dan tersedia](docs/screenshots/stok-gudang.png)

### Detail transfer

![Detail transfer TRF-0001 dengan riwayat dari pengajuan hingga penerimaan dan tabel mutasi stok](docs/screenshots/detail-transfer.png)

<details>
<summary>Layar masuk, daftar transfer, dan tampilan ponsel</summary>

![Layar masuk Lintas Stok dengan pilihan tiga akun demo](docs/screenshots/masuk.png)

![Daftar transfer Admin Gudang dengan filter cabang tujuan dan status](docs/screenshots/daftar-transfer.png)

<p>
  <img src="docs/screenshots/stok-ponsel.png" alt="Tabel stok Cabang Bandung di ponsel" width="260">
  <img src="docs/screenshots/transfer-ponsel.png" alt="Daftar transfer Cabang Bandung di ponsel" width="260">
</p>

</details>

## Jalankan demo

Jalankan perintah berikut dari root proyek setelah memasang Docker dan Docker Compose v2.

```sh
docker compose up --build -d
docker compose ps
```

Buka aplikasi setelah PostgreSQL siap dan layanan `init` menyelesaikan migrasi serta seed. [Aplikasi lokal](http://localhost:3000) · [Kesehatan API](http://localhost:8080/healthz)

`docker compose stop` menghentikan demo sambil menyimpan data. Salin `.env.example` ke `.env` jika perlu mengganti port atau kredensial PostgreSQL. Jika port bawaan sudah digunakan, atur `WEB_PORT=3001` dan `API_PORT=18080` di `.env`. Gunakan nilai yang aman untuk URL pada `POSTGRES_USER`, `POSTGRES_PASSWORD`, dan `POSTGRES_DB`.

| Akun | Peran | Email |
| --- | --- | --- |
| Jakarta | Staf Cabang Jakarta | `jakarta@demo.local` |
| Bandung | Staf Cabang Bandung | `bandung@demo.local` |
| Gudang | Admin Gudang | `gudang@demo.local` |

Ketiga akun menggunakan kata sandi `Demo123!`.

### Coba alur transfer

1. Masuk sebagai staf Jakarta. Buka **Stok per lokasi** untuk melihat stok cabang, lalu ajukan 10 rim **Kertas HVS A4 80 gsm** (`INV-001`) dari **Transfer stok**. Simpan nomor transfernya. Pada database baru, stok Jakarta untuk produk ini berjumlah 23 rim.
2. Masuk sebagai staf Bandung. Daftarnya hanya berisi transfer untuk Bandung. Ajukan transfer Bandung untuk produk lain.
3. Masuk sebagai admin gudang. Kedua transfer terlihat. Setujui transfer Jakarta, lalu periksa stok `INV-001` di gudang. Dari data awal `120 fisik / 0 cadangan / 120 tersedia`, stok menjadi `120 / 10 / 110`.
4. Tandai transfer Jakarta sebagai dikirim. Stok gudang menjadi `110 / 0 / 110`.
5. Masuk kembali sebagai staf Jakarta dan konfirmasi penerimaan. Stok `INV-001` di Jakarta menjadi `33 / 0 / 33`. Buka detail transfer untuk melihat urutan status, pelaku, waktu, dan mutasi stok.
6. Masuk sebagai admin gudang. Setujui transfer Bandung, lalu batalkan sebelum dikirim. Periksa pelepasan cadangan pada stok gudang dan riwayat mutasi. Transfer bawaan `TRF-0004` juga bisa dipakai untuk mencoba pembatalan dari status **Disetujui**.

## Pengembangan tanpa container aplikasi

Gunakan Go 1.24+, Node.js 22+, dan PostgreSQL 17. Siapkan database kosong atau jalankan `docker compose up -d db` untuk menggunakan database demo saja. Contoh berikut memakai kredensial database bawaan.

### Jalankan API di PowerShell

```powershell
Set-Location backend
$env:DATABASE_URL = 'postgres://inventory:inventory_demo@127.0.0.1:5432/inventory?sslmode=disable'
$env:HTTP_ADDR = '127.0.0.1:8080'
$env:AUTH_SECRET = 'inventory-local-demo-change-this-secret'
go run . migrate
go run . seed
go run .
```

### Jalankan frontend di terminal terpisah

```sh
cd frontend
npm ci
npm run dev -- --hostname 127.0.0.1
```

Frontend meneruskan `/api/*` ke `http://127.0.0.1:8080`. Jika port bawaan sudah digunakan, atur `HTTP_ADDR=127.0.0.1:18080` pada proses Go dan `INVENTORY_API_URL=http://127.0.0.1:18080` pada proses Next.js. Jalankan `npm run dev -- --port 3001` untuk mengganti port web. Lihat `backend/migrations/` untuk skema dan `backend/seed/` untuk data demo.

## Aturan stok dan akses

| Tindakan | Gudang pusat | Cabang tujuan |
| --- | --- | --- |
| Ajukan | — | — |
| Setujui | Cadangan bertambah | — |
| Kirim | Fisik dan cadangan berkurang | — |
| Terima | — | Fisik bertambah |
| Batalkan setelah disetujui | Cadangan berkurang | — |

Stok tersedia dihitung dari stok fisik dikurangi cadangan. Persetujuan, pengiriman, penerimaan, dan pembatalan menulis stok, status, dan audit dalam transaksi PostgreSQL. Persetujuan bersamaan memperebutkan unit yang sama di database. Jika stok tidak cukup, API menolak persetujuan dan transfer tetap berstatus **Diajukan**. Pengiriman dan penerimaan yang dikirim ulang tidak membuat mutasi tambahan.

API menggunakan token `Authorization: Bearer <token>` dari login. Staf membaca stok, pengajuan, dan riwayat untuk cabangnya serta dapat membatalkan pengajuan yang masih berstatus **Diajukan**. Admin dapat membaca stok di seluruh lokasi dan membatalkan transfer berstatus **Diajukan** atau **Disetujui**.

| Metode | Rute |
| --- | --- |
| `GET` | `/healthz` |
| `POST` | `/api/auth/login` |
| `GET` | `/api/auth/me` |
| `GET` | `/api/stock` |
| `GET`, `POST` | `/api/transfers` |
| `GET` | `/api/transfers/{id}` |
| `POST` | `/api/transfers/{id}/approve`, `/ship`, `/receive`, `/cancel` |

## Build dan tes

Integration test memakai PostgreSQL dan membuat skema sementara. Gunakan database khusus untuk tes. Buat database `inventory_test` dengan `docker compose exec db createdb -U inventory inventory_test` jika menggunakan layanan `db` dari Compose.

```powershell
Set-Location backend
$env:TEST_DATABASE_URL = 'postgres://inventory:inventory_demo@127.0.0.1:5432/inventory_test?sslmode=disable'
go build ./...
go test -count=1 -v ./...
```

```sh
cd frontend
npm ci
npm run build
```

GitHub Actions menjalankan build Go, integration test dengan PostgreSQL dan race detector, serta build Next.js saat `push` dan `pull_request`.
