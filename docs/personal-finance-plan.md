# Rencana implementasi personal finance Rukun

Arah: akun pribadi sebagai awal penggunaan, ruang bersama opsional. Pertahankan teal dan latar hangat, dompet/mata uang/ledger yang ada, serta seluruh data lama. Commit dan push dilakukan setelah validasi sesuai permintaan pengguna.

## TODO dan kriteria penerimaan

### 1. Fondasi ruang pribadi dan bersama
- [x] Pengguna terverifikasi dapat mulai memakai ruang pribadi tanpa membuat keluarga.
- [x] Ruang pribadi dan bersama mempunyai ledger terpisah; berganti ruang memerlukan keanggotaan yang aktif.
- [x] Ruang bersama tetap bisa dibuat/digabung dengan undangan. Ruang pribadi tidak bisa diundang/digabung.
- [x] Data lama tetap di ledger yang sama; tidak ada pemindahan transaksi otomatis.
- [x] Semua akses transaksi, dompet, struk, avatar, pencatat, ekspor, notifikasi, dan agregasi tetap dibatasi ruang aktif.
- [x] Pencabutan keanggotaan bersama tidak menghapus transaksi lama atau akses pribadi.
- [x] Nama ruang dan jenisnya selalu terlihat. Uji dua pengguna dengan data pribadi dan bersama.

### 2. Beranda dan navigasi
- [x] Beranda mengutamakan pengeluaran periode, sisa anggaran jika tersedia, tagihan tujuh hari, dompet utama, transaksi terakhir.
- [x] Tanpa anggaran, tampilkan pengeluaran tanpa klaim aman. Saldo bukan uang bebas dibelanjakan.
- [x] Ganti label Total Dimiliki menjadi Saldo bersih dompet dan jelaskan cakupannya.
- [x] Navigasi ponsel: Beranda, Transaksi, Catat, Dompet, Lainnya. Anggaran tetap mudah dijangkau dari Beranda/Lainnya.
- [x] Tombol sembunyikan nominal tidak mengubah data; mendukung keyboard dan nama aksesibel.
- [x] Sapaan/copy mengikuti ruang pribadi atau bersama; hindari pujian dan klaim yang tidak didukung data.

### 3. Pencatatan cepat
- [x] Nominal, kategori, dan dompet terlihat; tanggal/jam/cicilan/struk tersedia melalui opsi tambahan.
- [x] Pencatat hanya ditampilkan pada ruang bersama. Nilai server tetap valid.
- [x] Kategori terakhir lebih dahulu; pencarian/disclosure menangani kategori banyak dan nama panjang.
- [x] Isian/draf, pemilihan kategori baru, edit, transfer, cicilan dan struk yang sudah bekerja tetap utuh.
- [x] Setelah sukses, tersedia Catat lagi; tidak ada simpan otomatis atau kirim ganda.

### 4. Anggaran dan tujuan
- [x] Siklus periode bisa diatur dari anggaran pertama; pengguna boleh membatasi sebagian kategori.
- [x] Kategori tanpa batas disebut Belum dianggarkan, tanpa status gagal atau aman palsu.
- [x] Target tabungan terpisah dari nilai seluruh portofolio; progres berasal dari alokasi yang eksplisit.
- [x] Alokasi target tidak menciptakan transaksi pengeluaran atau menghitung satu dana dua kali.
- [x] Tampilkan insight perbandingan pengeluaran hanya ketika periode dan data pembanding memang tersedia.

### 5. Supervisi dan validasi
- [x] Review tiap diff dan semua caller yang terdampak; jangan menimpa perubahan audit yang belum di-commit.
- [x] Migrasi baru saja; query sqlc dan generated code konsisten.
- [x] Suite Go/unit/integrasi lokal, pemeriksaan JS, tes browser, dan validasi isolasi ruang lulus.
- [x] Render 320/390/1440 px, nama panjang, empty/error/loading/success, kedua tema, keyboard, dan axe diperiksa.
- [x] Restart aplikasi lokal dengan build terbaru agar pengguna bisa melihat hasilnya; laporkan batas yang belum diuji.

## Pembagian awal

- Agent `spaces`: fondasi backend, migrasi, query, sesi/otorisasi, dan tes isolasi. Kontrak: User.IsPersonal bool; User.SpaceName string; Store.Spaces(ctx,userID) []Space; Space.ID/Name/IsPersonal; handler ruang disepakati sebelum integrasi. Tidak mengubah template, main.go, handler_design.go.
- Agent `home`: dashboard, navigasi, copy ruang, dan privasi nominal. Tidak mengubah auth/store/migrasi/handler_transaction.go atau form transaksi. Menggunakan User.IsPersonal/SpaceName dan properti data yang diberi nama jelas.
- Agent `entry`: form pencatatan cepat, kategori, opsi tambahan, dan Catat lagi. Tidak mengubah auth/store/migrasi/layout/dashboard atau CSS/JS bersama milik agent lain. Aset khusus entry diperbolehkan dan akan dihubungkan oleh supervisor.
- Supervisor: integrasi routing/render data, review privasi, anggaran/target/insight, seluruh validasi akhir, dan pembaruan status TODO.

Agen memakai model hemat `gpt-6-luna`. Supervisor memverifikasi hasil terhadap kriteria di atas sebelum menyatakan selesai.

## Hasil supervisi

Ketiga bagian telah diimplementasikan oleh agent `spaces`, `home`, dan `entry` dengan model `gpt-6-luna`. Supervisor meninjau diff, mengintegrasikan routing dan data, serta mengerjakan anggaran parsial, siklus periode, alokasi target, dan insight periode sebanding.

Perbaikan dari review:
- Pemilik ruang tidak berubah ketika pengguna dengan ID lebih lama bergabung. Ruang lama tanpa pemilik ditangani saat migrasi dan saat bergabung.
- Sesi dan nama tampilan mengikuti keanggotaan ruang. Transaksi bersama memakai nama tampilan di ruang itu.
- Pencabutan akses bersama tidak mematikan akses pribadi. Menghapus ruang bersama lama tidak menghapus akun, dompet pribadi, atau sesi pribadi.
- Migrasi diuji dengan data skema 001–021; urutan foreign key diperbaiki setelah uji upgrade menemukan kegagalan.
- Verifikasi/login berulang tidak mengembalikan kategori yang telah dihapus pengguna.
- Nominal transaksi terbaru ikut disembunyikan, hanya satu tab navigasi aktif, dan tagihan tidak muncul dua kali di Beranda.
- Error target/alokasi mempertahankan isian dan membuka form yang perlu dikoreksi. Error internal database tidak ditampilkan sebagai pesan validasi.

## Validasi selesai — 15 November 2026

- `go test ./...` pada PostgreSQL lokal dengan migrasi baru: lulus. Termasuk isolasi ruang, kepemilikan, pencabutan akses, upgrade data lama, alokasi uang, kategori terakhir, jatuh tempo, dan pembanding periode.
- `go vet ./...`, `sqlc generate`, `git diff --check`, pemeriksaan sintaks empat berkas JS yang berubah, serta tiga tes JS native date picker: lulus.
- Browser Chromium: dua pengguna, ruang pribadi/bersama, Catat lagi, pencarian kategori, draf tersembunyi, validasi form, anggaran parsial/siklus, dan alokasi target: lulus.
- Regresi browser: 18 rute pada 320/390/1440 px; modal, edit, transfer, cicilan, offline, kirim ganda, kompresi struk, investasi pecahan, langganan, input nominal, dan pembesaran teks 200%: lulus.
- Axe pada sembilan layar pribadi dengan tema Ceria/Klasik: tidak ada pelanggaran yang terdeteksi untuk aturan WCAG A/AA yang dijalankan. Ini bukan pengganti pengujian pembaca layar manual.
- Screenshot berisi data contoh ditinjau pada Beranda, ruang, anggaran, target, dan pencatatan. Tidak ada overflow horizontal pada ukuran yang diuji.

## Preview dan batas pemeriksaan

Preview build terbaru berjalan di [localhost:8098/preview](http://localhost:8098/preview), terikat ke loopback dengan database PostgreSQL lokal dan akun/data contoh. Endpoint masuk demo hanya ada di harness sementara di `/tmp`, bukan pada aplikasi produksi. Membuka tautan preview memulai kembali di ruang pribadi; ruang bersama contoh dapat dibuka dari menu Ruang.

Validasi dilakukan pada database lokal; migrasi staging tidak dijalankan dari sesi ini. Login Firebase sungguhan, perangkat fisik, dan pembaca layar manual belum diuji ulang dalam tahap ini. Target tabungan dibatasi satu target per ruang, sesuai model data yang sudah ada; dukungan banyak target belum dikerjakan.
