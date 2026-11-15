# Audit UI/UX Rukun — 15 November 2026

Audit dan perbaikan pada worktree lokal. Mode permukaan: **Operate**. Identitas visual dan model pencatatan tetap mengikuti aplikasi yang ada.

## Hasil

Jalur pengeluaran harian menjadi: **isi nominal → pilih kategori → Simpan**. Dompet utama, tanggal, jam, dan pencatat terisi; catatan dan struk opsional. Pilihan dompet tetap dapat diubah. Konfirmasi menyertakan tautan ke transaksi agar catatan bertanggal lain tetap mudah ditemukan.

Implementasi cukup koheren untuk tugas keuangan keluarga: kategori berupa pilihan langsung, angka memakai format Indonesia, sumber dan tujuan transfer terlihat, anggaran mengikuti input, dan saldo tetap divalidasi server. Tidak ada migrasi atau dependency runtime baru.

| Dimensi | Nilai / 4 | Bukti dan batas |
| --- | --- | --- |
| Aksesibilitas | 3 | Masalah kontras, nama dialog, status, dan label input diperbaiki. Axe pada halaman yang diuji bersih setelah pemeriksaan ulang. Belum pengujian pembaca layar fisik. |
| Performa | 3 | HTML server dan JS tanpa framework; pemeriksaan anggaran ditunda 180 ms dan request lama dibatalkan; kompresi struk menunggu sebelum submit. Pengukuran jaringan produksi belum dilakukan. |
| Tema | 2 | Ceria dan Klasik diuji. Token dipakai kembali untuk teks sekunder, tetapi masih banyak warna dan ukuran lokal di CSS. |
| Responsif | 3 | Tidak ada overflow pada halaman yang diuji di 320, 390, 1440 px. Target kamera, Maks, pencatat, serta ukuran input sentuh diperbaiki. Keyboard layar iPhone fisik belum diuji. |
| Integritas implementasi | 4 | Alur baru memakai handler, form, validasi, dan komponen aplikasi yang sudah ada; regresi uang dan alur browser diuji. |
| **Total** | **15 / 20** | **Good; alur utama diperbaiki, masih ada pekerjaan konsistensi visual.** |

Nilai merupakan penilaian teknis, bukan hasil studi pengguna atau sertifikasi WCAG.

## Temuan dan tindakan

Semua temuan P1 di bawah sudah diperbaiki. Tidak ditemukan P0 pada skenario yang diuji.

| Prioritas | Temuan semula dan dampak | Perbaikan / lokasi |
| --- | --- | --- |
| P1 | Pindah jenis, reload, dan tambah kategori menghilangkan isian; pengguna harus mengulang pencatatan. | Draf per akun, keluarga, tab, dan transaksi melalui `sessionStorage`. Disimpan setelah input, dihapus sesudah sukses atau keluar. Reset eksplisit “Mulai baru”. `static/app.js`. |
| P1 | Tambah kategori meninggalkan proses pencatatan, termasuk saat mengedit. | Kembali ke form yang sama dengan kategori baru terpilih, nominal dan catatan dipulihkan. URL kembali divalidasi; tujuan eksternal ditolak. `handler_category.go`, `handler_transaction.go`, `templates/transaksi_form.html`. |
| P1 | Ketukan Simpan berulang dapat mengirim pencatatan berulang. | Satu pengiriman aktif per form, tombol “Menyimpan…”, status sibuk, serta pemulihan tombol ketika kembali lewat browser. Guard dipasang setelah handler kompresi struk. `static/stitch.js`. |
| P1 | Submit saat offline meninggalkan form menuju layar gagal. | Upaya menyimpan saat browser offline ditahan, isian tetap tersedia, dan retry dapat dilakukan setelah online. Draf membantu pemulihan ketika navigasi gagal. `static/stitch.js`, `static/app.js`. |
| P1 | Pengeluaran mendatang yang dipindah ke hari ini bisa lolos pemeriksaan saldo: nominal lama ditambahkan kembali meskipun belum mengurangi saldo. | Hanya transaksi lama yang sudah memengaruhi saldo hari ini yang ditambahkan kembali. Perbandingan memakai tanggal kalender. `handler_transaction.go:checkBalance`. |
| P1 | Penjualan investasi memangkas kuantitas menjadi dua desimal; harga manual juga dipotong. Paste nominal dengan titik desimal bisa menggeser nilai. | Kuantitas jual mempertahankan delapan desimal; harga manual mengikuti eksponen mata uang + empat. Paste nominal penuh menormalkan pemisah desimal tanpa menggeser nilainya. `templates/investasi_jual.html`, `templates/investasi_detail.html`, `main.go`. |
| P1 | Kontras beberapa teks kurang dari 4,5:1; label status tidak valid, input foto profil belum bernama, dan dialog belum memiliki nama aksesibel. | Perbaikan warna sekunder, prefix uang, penanda langganan dan status harga; label status, kelompok kategori, nama dialog, serta input foto diperbaiki. `static/app.css`, `static/stitch.css`, `static/stitch.js`, template terkait. |
| P2 | Validasi server pada dialog Catat memindahkan pengguna ke halaman penuh. | Error tetap di dialog; penyimpanan sukses kembali ke halaman asal beserta filter. Pindah jenis juga mempertahankan tujuan kembali. `handler_transaction.go`, `templates/layout.html`, `static/stitch.js`. |
| P2 | Dompet “Utama” tidak dipakai sebagai default; transfer biasa justru memilih mata uang berbeda. | Utamakan dompet utama dan pasangan semata uang; pembayaran yang sudah membawa tujuan tetap mempertahankan tujuan itu. `handler_transaction.go`. |
| P2 | Nominal diterima yang masih kosong belum dihitung saat form transfer pertama dibuka dengan nominal awal. | Isi nilai yang kosong saat inisialisasi; angka transfer tersimpan tetap dipertahankan. `static/app.js`. |
| P2 | Setelah membuat dompet pertama, pengguna berhenti di daftar dompet; langganan tanpa dompet menawarkan form yang tidak bisa diselesaikan. | Pembuatan dompet kembali ke pencatatan; empty state langganan menawarkan Tambah dompet dan kembali ke langganan. `handler_wallet.go`, `handler_transaction.go`, `templates/subscription_form.html`. |
| P2 | Konfirmasi simpan kurang jelas, dua pilihan berlabel Lainnya ambigu, dan beberapa kontrol kurang nyaman disentuh. | Banner sukses dengan tautan detail; aksi “Tambah kategori”; kamera/Maks/pencatat 44 px; input sentuh 16 px; fokus tetap terlihat; Catat memiliki tautan fallback. Template transaksi/layout dan `static/stitch.css`. |

Total temuan yang ditangani: **7 P1, 5 P2**. Sebagian baris mengelompokkan masalah dengan akar alur yang sama.

## Cakupan dan bukti

- Sumber dan tes render seluruh 29 template, termasuk autentikasi, verifikasi email, mulai keluarga, dashboard, transaksi, kategori, dompet, anggaran, langganan, hutang/piutang, investasi, laporan, dan akun.
- Browser Chromium dengan viewport dan input sentuh emulasi: 18 rute utama pada lebar **320, 390, 1440 px**, tanpa error JavaScript dan tanpa overflow horizontal.
- Pemeriksaan tambahan dengan data berisi: detail/edit transaksi, ubah/sesuaikan dompet, detail/pembayaran pihak, edit langganan/kategori, serta detail/beli/jual/edit investasi. Halaman masuk dan daftar juga diperiksa terpisah tanpa sesi.
- Axe pada 17 halaman utama × 2 tema, 10 halaman tambahan, serta masuk/daftar. Dua kegagalan akhir berasal dari satu warna status harga investasi pada dua tema; keduanya diperiksa ulang memakai CSS final dan lulus. Pemeriksaan otomatis ini tidak mencakup semua kombinasi data atau seluruh WCAG.
- Screenshot akhir ditinjau untuk form mobile dan desktop. Halaman berisi diperiksa ulang pada tiga lebar. Screenshot kerja berada di `/tmp/rukun-ux-captures`, bukan aset produk.
- Tes browser yang tersimpan di `scripts/ux_flow_test.py`: default dompet, draf lintas jenis/reload, tambah kategori baru/edit, reset draf, validasi dalam dialog, kembali ke filter semula, konfirmasi dan pembersihan draf, edit, transfer dan biaya, offline/retry, dua submit menghasilkan tepat satu POST, simpan saat kompresi struk >2 MB, paste angka internasional, input keyboard, skala teks root 200%, serta beli/harga manual/jual investasi pecahan.
- Tes integrasi mencakup pengguna tanpa dompet, kembali setelah dompet pertama, kategori/URL kembali, transfer, hutang tanpa dompet, dan validasi saldo ketika tanggal diubah. Seluruh suite Go dan tiga tes JavaScript tanggal lulus.

Tes browser dapat diulang dengan Postgres **khusus pengujian**, bukan database produksi:

```sh
python3 -m venv /tmp/rukun-ux-venv
/tmp/rukun-ux-venv/bin/pip install playwright
/tmp/rukun-ux-venv/bin/playwright install chromium
TEST_DATABASE_URL='postgres://USER:PASSWORD@localhost/DB_TEST?sslmode=disable' \
UX_BROWSER_PYTHON=/tmp/rukun-ux-venv/bin/python \
go test -run '^TestTransactionFormsAndWalletlessDebtEdits$' -v
```

Tes Go membuat server HTTP sementara dan sesi/data khusus tes, menjalankan browser, lalu menutup server dan membersihkan data keluarganya. `go test ./...` tanpa `TEST_DATABASE_URL` tetap melewati tes database seperti sebelumnya.

## Sisa perbaikan dan batas

- **P2 konsistensi visual:** beberapa metadata masih 9–10 px dan banyak nilai CSS belum memakai token. Detector source menghasilkan 28 advisori: 25 terkait ukuran/leading dan tiga terkait font/palet/shadow. Sebagian kandidat menunjuk template yang tidak sedang tampil atau ukuran parent; jangan menyamakannya dengan 28 pelanggaran runtime. Prioritas lanjutan: `$impeccable typeset`, lalu `$impeccable polish` dengan isi panjang dan banyak kategori.
- Detector juga menyebut font umum, aksen ungu, serta “dark glow”. Tampilan aktual memakai latar terang, warna kategori, dan identitas font yang sudah ada. Temuan tersebut tidak menjadi alasan mengganti desain atau tema.
- Struk tidak disimpan dalam draf browser. Sesudah reload/navigasi atau validasi server, file harus dipilih kembali; pesan menjelaskan langkah tersebut. Penyimpanan langsung saat kompresi berlangsung sudah diuji.
- Draf bersifat lokal per tab dan dipisahkan per pengguna/keluarga. Jika penyimpanan browser ditolak, pencatatan tetap berjalan tetapi pemulihan draf tidak tersedia. Ini bukan mode offline untuk menyimpan transaksi ke server.
- Guard submit melindungi pengiriman berulang pada form yang sama; belum menjadi idempotensi lintas tab atau retry HTTP setelah respons jaringan tidak diketahui.
- Belum diuji pada iPhone/Android fisik, pembaca layar, pengiriman email Firebase sungguhan, penyedia harga pasar langsung, dan latensi produksi. Alur autentikasi dan sumber harga tetap dicakup tes aplikasi dengan layanan uji.
- Tidak ada deployment, perubahan data produksi, restrukturisasi CSS menyeluruh, fitur input AI/suara baru, atau dependency runtime baru.
