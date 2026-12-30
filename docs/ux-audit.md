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

- **Status scan lanjutan:** metadata fungsional 9–10 px sudah dinaikkan menjadi minimal 11 px. Detector source turun dari 28 menjadi 9 advisori dan tidak lagi menandai `undersized-ui-text`. Sisa advisori meliputi lima `tiny-text`, satu leading, dan tiga font/palet/shadow; konteks metadata dan computed style tetap perlu dibedakan dari body text. Penyatuan seluruh nilai CSS menjadi token masih dapat dilakukan sebagai perapian terpisah.
- Detector juga menyebut font umum, aksen ungu, serta “dark glow”. Tampilan aktual memakai latar terang, warna kategori, dan identitas font yang sudah ada. Temuan tersebut tidak menjadi alasan mengganti desain atau tema.
- Struk tidak disimpan dalam draf browser. Sesudah reload/navigasi atau validasi server, file harus dipilih kembali; pesan menjelaskan langkah tersebut. Penyimpanan langsung saat kompresi berlangsung sudah diuji.
- Draf bersifat lokal per tab dan dipisahkan per pengguna/keluarga. Jika penyimpanan browser ditolak, pencatatan tetap berjalan tetapi pemulihan draf tidak tersedia. Ini bukan mode offline untuk menyimpan transaksi ke server.
- Guard submit melindungi pengiriman berulang pada form yang sama; belum menjadi idempotensi lintas tab atau retry HTTP setelah respons jaringan tidak diketahui.
- Belum diuji pada iPhone/Android fisik, pembaca layar, pengiriman email Firebase sungguhan, penyedia harga pasar langsung, dan latensi produksi. Alur autentikasi dan sumber harga tetap dicakup tes aplikasi dengan layanan uji.
- Tidak ada deployment, perubahan data produksi, restrukturisasi CSS menyeluruh, fitur input AI/suara baru, atau dependency runtime baru.


## Pemeriksaan lanjutan setelah commit 570025f

Scan diulang terhadap worktree terbaru dengan jalur error, pembayaran cepat, kurs historis, cicilan penuh, dan data bernama panjang. Delapan kelompok tambahan ditangani:

| Prioritas | Bukti masalah | Perbaikan |
| --- | --- | --- |
| P1 | Mengirim transfer dengan sumber dan tujuan sama menghasilkan 422 tetapi form mengganti tujuan ke dompet lain. | Pilihan yang ditolak tetap terlihat; default hanya diterapkan saat membuka form yang belum memiliki error. |
| P1 | Reload pembayaran yang dibuka melalui `ke` dan `nominal` mengembalikan nominal awal, mengabaikan draf yang sudah diubah. | Snapshot mengenali parameter pembayaran asal. Reload memulihkan draf yang cocok, sedangkan pembayaran lain tetap mendapat nominal awalnya sendiri. Reset tetap kembali ke nominal awal. |
| P1 | Edit transfer lama menampilkan kurs transfer terbaru meski nominal dan biaya berasal dari transfer lama. | Kurs form edit diturunkan dari rasio nominal/biaya transaksi itu sendiri dengan arah kutipan yang sama dengan server. Tombol kurs acuan tetap merupakan pilihan eksplisit. |
| P1 | Pembelian cicilan kartu melebihi limit lolos bila angsuran pertama masih kecil. Memindahkan angsuran mendatang ke hari ini justru dapat ditolak karena reservasi terhitung dua kali. | Validasi pembelian memakai harga penuh. Edit mengeluarkan kontribusi transaksi lama dari saldo atau reservasi sebelum memasukkan nilai baru. Diuji untuk mulai hari ini/mendatang, pindah tanggal, serta menaikkan/menurunkan angsuran mendatang. |
| P1 | Pembayaran langganan dengan dana tidak cukup menghasilkan saldo negatif dan memajukan jatuh tempo. | Pembayaran cepat memakai pemeriksaan saldo/limit transaksi biasa. Error muncul di daftar langganan; ledger dan tanggal berikutnya tidak berubah ketika ditolak. |
| P1 | Guard kirim berulang hanya terpasang pada form `.ledger-form`, sehingga tombol Catat langganan belum terlindungi. | Guard digunakan pada seluruh form POST, tetap menghormati pembatalan konfirmasi serta penundaan kompresi struk. Form langganan baru juga mengikuti dompet utama. |
| P2 | Metadata pencatat, status, tanggal, dan label kecil 9–10 px sulit dipindai di ponsel. | 82 deklarasi tipografi kecil dinaikkan ke ukuran minimum 11 px yang sudah dipakai aplikasi, beserta font navigasi. Layout diuji dengan nama kategori 40 karakter. |
| P1 | Dengan data cicilan kartu, tombol Lihat Tagihan putih di atas oranye hanya memiliki kontras 3,14:1. | Teks tombol memakai warna teks gelap aplikasi; Axe ulang pada Beranda di kedua tema lulus. |

### Verifikasi lanjutan

- Tes baru mula-mula gagal untuk tujuan transfer yang diganti, draf pembayaran preset, kurs historis, dua kasus limit cicilan, serta pembayaran langganan yang mengubah ledger/tanggal walau dana tidak cukup. Tes lulus setelah perbaikan.
- Suite Go dengan database Postgres lokal terpisah, `go vet ./...`, dan tiga tes JavaScript tanggal lulus.
- Tes browser yang tersimpan diperluas: reload/reset nominal pembayaran preset, default dompet langganan, satu pengiriman pembayaran cepat, serta error dana kurang yang mempertahankan tanggal jatuh tempo. Jalur sebelumnya tetap lulus, termasuk struk, offline, edit kategori, dan investasi pecahan.
- Axe mencakup 17 rute × 2 tema dengan data cicilan dan kategori panjang. Satu masalah kontras di Beranda ditemukan pada kedua tema; setelah diperbaiki, pemeriksaan ulang keduanya bersih. Tidak ditemukan masalah lain pada 32 kombinasi halaman/tema tersebut.
- Screenshot aktual 320, 390, dan 1440 px ditinjau; tidak ditemukan overflow horizontal. Teks kategori panjang membungkus dan form tetap dapat digulir. Bukti kerja tersimpan di `/tmp/rukun-ux-rescan-*.png` selama lingkungan lokal masih menyimpannya.
- Detector source kini menyisakan **9 advisori**, turun dari 28; **19 temuan teks fungsional terlalu kecil sudah hilang**. Ini bukan skor WCAG atau hasil studi pengguna.
- Server tes ditutup otomatis oleh `httptest`; database audit lokal dihentikan setelah verifikasi. Tidak ada perubahan pada data produksi, dependency runtime, atau skema database.

Batas perangkat fisik, pembaca layar, layanan eksternal sungguhan, draf/struk, dan idempotensi lintas tab/retry jaringan yang dijelaskan di atas tetap berlaku. Perbaikan ini memperketat alur yang diuji, bukan jaminan tidak ada bug pada semua kondisi produksi.


## Tampilan ulang, 30 Desember 2026

Seluruh halaman ditata ulang supaya berhenti terlihat seperti templat: kartu membulat berbayang di semua tempat, label huruf besar, teks yang disambung titik tengah, dan lima stylesheet yang saling menimpa. Alur, URL, dan skema database tidak berubah.

| Bagian | Sebelumnya | Sekarang |
| --- | --- | --- |
| Tata letak | Setiap kelompok adalah kartu di atas latar abu-abu. | Satu daftar satu bidang putih di atas latar lembut, baris dipisah garis tipis, nominal rata kanan di satu kolom. |
| Beranda | Ringkasan, tombol, dan grafik bersaing untuk perhatian yang sama. | Satu bidang warna berisi pengeluaran periode ini dan meteran anggaran. Garis tegaknya hari ini; bagian kuning muncul saat pengeluaran lebih cepat dari harinya. |
| Warna | Hijau, merah, dan oranye dipakai sebagai hiasan. | Merah hanya untuk masalah, hijau hanya untuk uang masuk, kuning untuk yang perlu dilihat segera. |
| Teks | Judul Huruf Besar, "·", dan kalimat penyemangat. | Huruf kalimat biasa, label yang menyebut isinya, tombol yang menyebut tindakannya. |
| CSS | `app.css`, `rukun.css`, `stitch.css`, `personal.css`, `entry.css`, dan font dari Google. | Satu `app.css` dan satu font Archivo yang dilayani sendiri. |

### Perilaku yang ikut diperbaiki

- "Transaksi terbaru" di Beranda berhenti di hari ini. Sebelumnya cicilan bulan depan memenuhi daftarnya.
- Laporan periode berjalan dibandingkan dengan jumlah hari awal yang sama di periode lalu, bukan dengan satu periode penuh. Periode yang belum mulai tidak diberi pembanding.
- Arus kas mingguan memakai satu skala untuk semua minggu, dan minggu yang belum datang tidak ditampilkan.
- Anggaran dan Laporan menampilkan siklus sebenarnya ("25 Des 2026 – 24 Jan 2027") lewat pilihan biasa, menggantikan `<input type="month">` yang hanya bisa menyebut nama bulan.
- Anggaran yang terlewati ditulis sebesar kelebihannya, bukan "sisa Rp0".
- Rata-rata harian dan bulanan dalam rupiah tidak lagi menampilkan sen.
- Tombol bayar di halaman pihak hanya muncul untuk hutang atau piutang yang memang masih ada.
- Pemberitahuan koneksi terputus bertanya dulu ke server sebelum muncul.

### Verifikasi

- Suite Go dengan Postgres lokal sekali pakai, `go vet`, tes JavaScript, serta alur browser di 320, 390, dan 1440 px.
- Axe pada 29 halaman × 2 tema, 5 keadaan dengan dialog atau menu terbuka, dan 4 halaman lebar desktop. Yang tersisa hanya dua peringatan ukuran sasaran di dalam dialog; uji ketuk di titik yang sama menunjukkan tombolnya tidak tertutup apa pun.
- Belum diuji di iPhone atau Android fisik, pembaca layar, Safari, dan Firefox.

### Perbaikan, 31 Desember 2026

Versi pertama terlalu polos di layar lebar, terutama untuk keluarga yang belum punya batas anggaran: bidang warnanya kosong, daftarnya mengambang tanpa batas, dan tombol catat hilang dari halaman Transaksi.

- Tombol "Catat transaksi" ada lagi di kepala halaman Transaksi pada layar lebar, dan tetap terlihat saat daftar digulir. Di ponsel tombolnya tetap "Catat" di bilah bawah.
- Bidang warna di Beranda memuat pengeluaran dan saldo. Meteran anggaran hanya muncul kalau ada batas anggaran.
- "Perlu dibayar" punya bidang hangat sendiri. Di ponsel letaknya sebelum transaksi terbaru, karena tagihan yang telat lebih mendesak.
- Daftar dan panel kembali punya bidang putih bergaris tepi, tanpa bayangan. Ikon kategori dan dompet diberi warna lembut supaya mudah dipindai.
- Beranda memuat sampai 8 transaksi terbaru di layar lebar, 5 di ponsel. Selisih pengeluaran tidak lagi menampilkan sen.
