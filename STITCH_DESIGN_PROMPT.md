# Prompt Stitch — Rukun PWA Mobile First

Salin prompt di bawah ke Stitch.

---

Desain ulang seluruh pengalaman aplikasi **Rukun — Keuangan Keluarga** sebagai PWA mobile first dengan desain high fidelity yang lucu, ceria, rapi, menarik perhatian, dan fungsional.

Buat desain produk lengkap: seluruh halaman, alur utama, komponen bersama, dan state interaksi. Semua layar harus terasa sebagai satu aplikasi yang konsisten.

## Bahasa dan konteks produk

Seluruh teks antarmuka menggunakan Bahasa Indonesia yang natural, singkat, hangat, dan mudah dipahami.

Rukun adalah aplikasi pencatatan keuangan keluarga secara kolaboratif. Beberapa anggota keluarga dapat mengakses data keuangan keluarga yang sama. Setiap transaksi memiliki informasi “Dicatat oleh”.

Target pengguna:
- Pasangan yang mengatur keuangan bersama.
- Keluarga muda dengan pengeluaran rumah tangga.
- Pengguna yang ingin rutin mencatat tanpa merasa terbebani.
- Pengguna yang memiliki beberapa rekening, e-wallet, kartu kredit, dan investasi.

Tujuan pengalaman:
1. Pengguna segera memahami kondisi keuangan keluarga.
2. Mencatat pengeluaran terasa cepat dan ringan.
3. Tagihan dan anggaran yang perlu perhatian mudah ditemukan.
4. Fitur lengkap tetap mudah dijelajahi pada layar kecil.
5. Desain memberi rasa nyaman dan kendali atas uang.

## Kebebasan arah visual, font, dan warna

Pengguna kurang menyukai desain aplikasi saat ini. Buat identitas visual baru yang terasa segar dan memiliki karakter sendiri.

**Stitch bebas memilih seluruh font dan palet warna.** Tidak ada font, warna utama, warna latar, atau warna aksen yang wajib digunakan. Jangan menjadikan font, palet, atau tema aplikasi saat ini sebagai batasan desain baru.

Pilih kombinasi tipografi dan warna berdasarkan kecocokannya dengan karakter Rukun: lucu, ceria, hangat, dewasa, tertata, dan dapat dipercaya. Tentukan satu arah visual yang kuat, lalu terapkan secara konsisten pada seluruh layar.

Panduan visual:
- Kelucuan muncul melalui bentuk, ilustrasi, ikon, warna, dan microcopy.
- Informasi keuangan tetap jelas dan presisi.
- Gunakan bentuk rounded, kartu dengan hierarki yang jelas, dan ikon konsisten jika sesuai dengan arah yang dipilih.
- Gunakan ilustrasi kecil yang relevan dengan keluarga, rumah, dompet, tanaman, atau koin.
- Boleh membuat maskot sederhana bernama “Si Rukun”; bentuk dan tampilannya bebas ditentukan Stitch.
- Maskot atau ilustrasi terutama digunakan pada onboarding, empty state, dan konfirmasi sukses. Pada halaman padat data, dekorasi minimal.
- Pilih font yang mudah dibaca pada mobile, mendukung Bahasa Indonesia, dan nyaman untuk angka keuangan.
- Angka keuangan menggunakan tabular numerals jika tersedia.
- Pilih warna semantik untuk pemasukan, pengeluaran, warning, dan error yang tetap terbaca serta konsisten.
- Pastikan kontras teks memadai, termasuk ketika menggunakan warna pastel.
- Hindari dekorasi berlebihan yang mengurangi ruang konten atau mengaburkan nominal.

Definisikan design tokens untuk tipografi, warna, spacing, radius, shadow, dan ikon. Gunakan skala spacing yang konsisten. Body sekitar 16px, padding halaman mobile sekitar 16–20px, dan nominal utama sekitar 30–36px, dengan penyesuaian sesuai desain.

## Mobile first dan navigasi

Mulai dari viewport 390px. Pastikan desain juga bekerja pada 360px dan 430px tanpa horizontal overflow.

Gunakan bottom navigation dengan lima tujuan:
1. Beranda
2. Transaksi
3. Dompet
4. Anggaran
5. Lainnya

Halaman “Lainnya” menjadi pusat akses:
- Laporan
- Langganan
- Hutang & Piutang
- Investasi
- Kategori
- Akun & Keluarga

Tampilkan ikon dan label pada semua item navigasi. Active state harus jelas. Jangan menumpuk seluruh modul ke dalam bottom navigation.

Sediakan tombol “Catat” yang mudah dijangkau ibu jari pada halaman utama. Tombol membuka bottom sheet berisi Pengeluaran, Pemasukan, dan Transfer.

Pada form dan halaman detail, gunakan header dengan tombol kembali dan judul halaman. Kurangi distraksi navigasi ketika pengguna sedang mengisi form.

Gunakan:
- Bottom sheet untuk pemilih dan tindakan singkat.
- Halaman penuh untuk form yang panjang.
- Satu primary action yang jelas per layar.
- Sticky submit button jika membantu, dengan ruang aman untuk keyboard dan safe area.
- Back navigation yang mempertahankan konteks halaman sebelumnya.

## Halaman dan alur yang wajib didesain

### 1. Masuk, daftar, dan verifikasi email

Buat:
- Halaman Masuk: email, kata sandi, tampilkan/sembunyikan sandi, CTA Masuk.
- Halaman Daftar: nama, email, kata sandi, CTA Buat akun.
- Halaman verifikasi email: instruksi yang jelas dan state menunggu/verifikasi berhasil.

Gunakan ilustrasi keluarga atau Si Rukun dengan ukuran proporsional.

Contoh headline: “Uang keluarga, lebih tertata.”

Subheadline: “Catat bersama, jalani hari dengan lebih tenang.”

### 2. Mulai bersama keluarga

Tampilkan dua pilihan yang jelas:
- Buat keluarga baru.
- Gabung keluarga.

Form membuat keluarga: nama keluarga.

Form bergabung: nama tampilan dan kode keluarga.

Desain state:
- Kode undangan sudah terisi dari tautan.
- Kode tidak valid.
- Kode kedaluwarsa.
- Berhasil bergabung.

Satu akun terhubung ke satu keluarga. Jangan menampilkan pemilih banyak keluarga.

### 3. Beranda

Urutan konten:
- Sapaan “Halo, Keluarga Santoso” dan tanggal.
- Ringkasan “Total Dimiliki” dengan angka paling dominan.
- Penjelasan: saldo seluruh dompet setelah dikurangi pemakaian kartu kredit.
- Dua ringkasan kecil: saldo dompet dan kredit terpakai.
- Quick actions Pengeluaran, Pemasukan, Transfer.
- Bagian “Perlu perhatian” ketika terdapat tagihan mendekati jatuh tempo, kredit terlambat, atau limit menipis.
- Ringkasan anggaran periode berjalan.
- Langganan mendatang.
- Transaksi terbaru.
- Preview dompet keluarga.

Quick actions harus terlihat sebelum pengguna menggulir terlalu jauh.

Dashboard membantu pengguna menjawab:
- “Berapa yang kita punya?”
- “Apa yang perlu diperhatikan?”
- “Mau mencatat apa?”

Jangan menyamakan Total Dimiliki dengan total portofolio investasi. Jika ada mata uang yang belum dapat dikonversi, tampilkan informasi bahwa saldo tersebut belum masuk dalam total.

### 4. Transaksi

Buat:
- Daftar transaksi.
- Pencarian.
- Filter.
- Pemilih periode.
- Detail transaksi.
- Tambah dan edit pengeluaran.
- Tambah dan edit pemasukan.
- Tambah dan edit transfer.
- Mode cicilan.

Daftar dikelompokkan berdasarkan tanggal: Hari ini, Kemarin, dan tanggal lengkap.

Setiap baris menampilkan:
- Ikon jenis/kategori.
- Nama atau catatan transaksi.
- Dompet.
- Nominal dan mata uang.
- Metadata anggota pencatat pada detail.

Nominal mudah dipindai:
- Pengeluaran memiliki tanda minus dan warna semantik.
- Pemasukan memiliki tanda plus dan warna semantik.
- Transfer menggunakan penanda transfer.

Pencarian mencakup catatan, kategori, pihak, atau dompet. Filter mencakup jenis, kategori, dan dompet. Pemilih periode menyediakan preset tanggal dan rentang khusus. Sediakan ekspor CSV yang mengikuti filter aktif.

Form pengeluaran/pemasukan:
- Jenis transaksi.
- Dompet beserta saldo.
- Kategori.
- Nominal dengan mata uang mengikuti dompet.
- Tanggal.
- Catatan opsional.
- Tombol Simpan.

Utamakan kejelasan nominal dan pemilihan dompet. Kategori menggunakan chip atau pemilih yang nyaman untuk banyak kategori.

Mode cicilan berada dalam opsi lanjutan:
- Jumlah bulan.
- Penjelasan bagaimana pencatatan cicilan dibagi.
- Saat mengubah atau menghapus, jelaskan cakupan satu cicilan atau seluruh rangkaian.

Detail transaksi:
- Jenis dan nominal.
- Tanggal.
- Dompet.
- Kategori.
- Catatan.
- Dicatat oleh.
- Edit dan Hapus.

### 5. Transfer multi mata uang

Buat dua variasi: mata uang sama dan mata uang berbeda.

Field:
- Dari dompet.
- Ke dompet.
- Nominal keluar.
- Kurs.
- Nominal diterima.
- Biaya admin.
- Tanggal.
- Catatan.

Tampilkan arah transfer dengan diagram sederhana. Tuliskan unit kurs secara eksplisit, misalnya “1 USD = Rp15.500”. Bedakan kurs referensi dan kurs kustom. Tampilkan ringkasan sebelum menyimpan.

Jangan mencampurkan nominal dari mata uang berbeda. Jika kurs tidak tersedia, berikan pesan dan cara memasukkan kurs manual. Sediakan state ketika dompet sumber dan tujuan sama atau input tidak valid.

### 6. Dompet dan kartu kredit

Buat:
- Daftar dompet.
- Tambah/edit dompet.
- Tampilan informasi dompet dan akses transaksi terkait.
- Penyesuaian saldo.
- Tampilan kartu kredit/PayLater.

Jenis dompet:
- Tunai.
- Bank.
- E-wallet.
- Kartu kredit.
- Broker.

Setiap dompet menampilkan nama, penyedia, jenis, mata uang, dan saldo. Gunakan variasi warna kartu yang tetap konsisten dengan brand.

Form dompet:
- Jenis.
- Penyedia.
- Nama.
- Mata uang.
- Saldo awal.
- Untuk kredit: limit, tanggal cetak, dan tanggal pembayaran.

Kartu kredit menampilkan:
- Tagihan harus dibayar.
- Total terpakai.
- Jumlah belum ditagih.
- Cicilan mendatang jika ada.
- Sisa limit dan progress penggunaan.
- Tanggal cetak.
- Jatuh tempo.
- Status lunas, segera jatuh tempo, atau terlambat.
- CTA Bayar Tagihan.

Bayar Tagihan mengarah ke pencatatan transfer dari dompet sumber menuju dompet kredit.

Penyesuaian saldo menampilkan saldo tercatat, input saldo sebenarnya, dan penjelasan dampaknya sebelum konfirmasi.

### 7. Anggaran

Tampilkan:
- Periode berjalan.
- Total batas anggaran.
- Total pengeluaran.
- Sisa anggaran.
- Daftar kategori beserta batas dan pemakaian.

Setiap kategori:
- Ikon.
- Nama.
- Nominal terpakai dibanding batas.
- Progress bar.
- Sisa atau jumlah melewati batas.
- CTA Atur batas/Ubah batas.

Bedakan state:
- Belum dianggarkan.
- Masih dalam batas.
- Mendekati batas.
- Melewati batas.

Progress bar boleh penuh ketika melewati batas, tetapi teks harus tetap menunjukkan persentase aktual, misalnya 112%.

Gunakan microcopy suportif: “Sudah terpakai 80%. Yuk, cek belanja berikutnya.” Hindari pesan yang mempermalukan pengguna.

### 8. Langganan

Gunakan label antarmuka “Langganan”.

Buat:
- Daftar langganan.
- Tambah/edit.
- Konfirmasi Catat pembayaran.
- State aktif dan dijeda.

Field:
- Nama.
- Dompet.
- Kategori pengeluaran.
- Nominal.
- Tanggal berikutnya.
- Interval dalam bulan.

Setiap item menampilkan jadwal, dompet, nominal, dan CTA Catat pembayaran.

Rukun mencatat tagihan berulang. Pembayaran tetap dilakukan pengguna di luar aplikasi. “Catat pembayaran” membuat transaksi pengeluaran dan memajukan tanggal berikutnya. Jangan menyiratkan debit otomatis atau integrasi pembayaran.

### 9. Hutang & piutang

Buat:
- Ringkasan total hutang, piutang, dan selisih bersih.
- Daftar per pihak.
- Detail pihak dan riwayat.
- Form pencatatan hutang/piutang.
- Form pembayaran/penerimaan.
- Edit informasi pihak.

Gunakan label eksplisit: “Saya berhutang” dan “Orang lain berhutang kepada saya”.

Field mencakup:
- Pihak.
- Dompet jika terkait aliran uang.
- Mata uang.
- Nominal.
- Tanggal.
- Catatan.

Detail pihak menunjukkan nominal tersisa dan riwayat secara jelas. Jangan mengandalkan warna untuk membedakan hutang dan piutang.

### 10. Investasi

Buat:
- Ringkasan portofolio.
- Daftar posisi.
- Tambah/edit posisi.
- Detail posisi.
- Catat pembelian.
- Catat penjualan.
- Input harga manual.
- Riwayat investasi.
- Posisi yang selesai dijual.

Jenis investasi:
- Emas batangan.
- Saham Amerika.
- ETF Amerika.
- Reksadana Indonesia.

Tampilkan:
- Nilai sekarang.
- Modal.
- Untung/rugi dan persentase.
- Kuantitas beserta unit.
- Mata uang.
- Harga terakhir dan tanggalnya.

Sesuaikan field berdasarkan jenis investasi. Pembelian/penjualan mencakup kuantitas, harga atau total, biaya, tanggal, dompet terkait, dan catatan.

Desain state:
- Harga terbaru tersedia.
- Harga terakhir sudah lama.
- Harga gagal diperbarui.
- Harga diisi manual.

Jangan menampilkan harga lama seolah harga terkini. Jangan memberi rekomendasi beli/jual atau menjanjikan keuntungan.

### 11. Laporan

Tampilkan:
- Pemilih periode.
- Pemasukan.
- Pengeluaran.
- Selisih.
- Jumlah transaksi pemasukan/pengeluaran.
- Rata-rata pengeluaran harian.
- Rasio tersimpan.
- Grafik arus kas.
- Pengeluaran per kategori.
- Pemasukan per kategori.
- Performa anggaran.
- Unduh transaksi.

Gunakan chart sederhana dengan label dan legenda. Berikan ringkasan angka selain grafik. Pastikan grafik dapat dibaca pada mobile dan kategori panjang tidak terpotong.

Bedakan transfer antar dompet dari pemasukan/pengeluaran agar laporan tidak memberi kesan pendapatan tambahan.

### 12. Kategori

Buat:
- Daftar kategori pengeluaran dan pemasukan.
- Tambah/edit kategori.
- Konfirmasi hapus.
- State kategori masih digunakan.

Kategori harus konsisten antara transaksi, anggaran, langganan, dan laporan.

### 13. Akun & keluarga

Tampilkan:
- Nama dan email.
- Nama keluarga.
- Peran kepala keluarga atau anggota.
- Pengaturan tanggal awal periode bulanan, 1–28.
- Pilihan tampilan Klasik dan Ceria; rancang ulang preview keduanya sesuai arah visual baru, dengan Ceria sebagai fokus utama.
- Ganti kata sandi.
- Daftar anggota.
- Keluar.

Nama pilihan tema tersebut tidak mengikat pilihan font atau warna desain baru.

Khusus kepala keluarga:
- Kode dan tautan undangan.
- Masa berlaku kode.
- Salin kode/tautan.
- Buat kode baru dengan verifikasi kata sandi dan konfirmasi.
- Cabut dan pulihkan akses anggota.

Jelaskan bahwa mengganti kode membuat tautan lama tidak berlaku. Jelaskan bahwa pencabutan akses tidak menghapus transaksi anggota. Anggota biasa tetap dapat melihat daftar anggota, tetapi kontrol pengelolaan akses mengikuti perannya.

## PWA dan kondisi koneksi

Desain pengalaman PWA:
- Tampilan standalone.
- Safe area atas dan bawah.
- Panduan instalasi ke layar utama Android dan iOS.
- Ajakan instalasi yang dapat ditutup.
- Ikon aplikasi yang terbaca pada ukuran kecil.
- Halaman koneksi terputus dengan CTA Coba lagi.
- State sesi berakhir dan masuk kembali.

Aplikasi membutuhkan koneksi internet. Jangan menampilkan saldo cache sebagai data terbaru. Jangan menyatakan transaksi sudah tersimpan sebelum server mengonfirmasi. Jangan mendesain antrean transaksi offline atau sinkronisasi otomatis yang belum tersedia.

Saat penyimpanan gagal:
- Pertahankan isian selama halaman masih terbuka.
- Jelaskan bahwa transaksi belum tersimpan.
- Berikan tindakan mencoba lagi.

## State dan interaksi

Desain state berikut pada komponen dan layar yang relevan:
- Default.
- Pressed/active.
- Focus.
- Disabled.
- Loading.
- Berhasil.
- Error.
- Empty state.
- Hasil pencarian kosong.
- Validasi field.
- Konfirmasi tindakan destruktif.
- Koneksi terputus.

Empty state memiliki ilustrasi kecil, penjelasan singkat, dan CTA yang relevan. Contoh: “Dompet pertama belum ada. Tambahkan tempat uang keluarga disimpan.”

Konfirmasi hapus harus menyebut objek dan dampaknya. Tindakan hapus dipisahkan secara visual dari primary action.

Animasi singkat dan halus, sekitar 150–220ms. Hormati reduced motion. Gunakan feedback sukses kecil tanpa mengganggu alur mencatat.

## Aksesibilitas

- Target sentuh minimal 44×44px.
- Kontras teks memadai.
- Input memiliki label tetap.
- Placeholder bukan pengganti label.
- Status menggunakan teks/ikon selain warna.
- Error diletakkan dekat field terkait.
- Focus state terlihat.
- Bottom sheet dan dialog memiliki tombol tutup yang jelas.
- Nama panjang, angka besar, dan text scaling tetap tertangani.
- Angka keuangan tidak terpotong.

## Data contoh

Gunakan data Indonesia yang realistis dan konsisten:
- Keluarga Santoso.
- Anggota: Ayu dan Bima.
- Dompet: BCA Rumah Tangga, Tunai Harian, GoPay Ayu, Kartu Kredit BCA, Broker USD.
- Kategori: Belanja Bulanan, Makan, Transportasi, Tagihan, Pendidikan, Kesehatan, Hiburan.
- Langganan: Netflix dan internet rumah.

Format:
- Rupiah: Rp1.250.000.
- USD: US$125,50.
- Tanggal: 30 September 2026.

Pastikan saldo, total, persentase, anggaran, dan grafik saling sesuai. Sertakan contoh anggaran mendekati batas, tagihan mendekati jatuh tempo, serta investasi dengan untung dan rugi.

## Adaptasi tablet dan desktop

Mobile adalah prioritas utama. Pada tablet, gunakan dua kolom ketika membantu.

Pada desktop:
- Sidebar permanen menggantikan bottom navigation.
- Semua modul dapat diakses dari sidebar.
- Konten memiliki lebar baca yang nyaman.
- Dashboard menggunakan grid.
- Daftar transaksi dapat berubah menjadi tabel.
- Form tetap memiliki lebar terbatas.
- Detail dapat menggunakan panel di samping daftar.

Buat contoh desktop untuk Beranda, Transaksi, dan Laporan.

## Output yang diharapkan

Hasilkan:
1. Design system: warna dan font pilihan Stitch, tipografi, spacing, radius, ikon, dan komponen.
2. Seluruh layar mobile yang disebutkan.
3. Variasi layar yang memang memiliki struktur atau perilaku berbeda.
4. Bottom sheet, dialog, dan state penting.
5. Alur navigasi antarhalaman yang saling terhubung.
6. Contoh adaptasi desktop.
7. Ikon PWA dan penggunaan maskot/ilustrasi yang konsisten.

Susun layar berdasarkan alur pengguna. Jika perlu dibuat bertahap, pertahankan design system yang sama sepanjang proses.

Kriteria hasil:
- Terlihat lucu dan memiliki karakter khas Rukun.
- Memiliki identitas visual baru yang dipilih Stitch, termasuk font dan warna.
- Rapi dan mudah dipindai.
- Mencatat transaksi terasa cepat.
- Semua fitur dapat ditemukan pada mobile.
- Informasi keuangan selalu jelas.
- Seluruh layar menggunakan komponen yang konsisten.
- Desain dapat diterapkan sebagai PWA ringan berbasis HTML, CSS, dan JavaScript.

Jangan menambahkan fitur bank otomatis, pembayaran langsung, AI financial advisor, chat keluarga, leaderboard, atau gamifikasi yang membutuhkan sistem baru.

Buat desain aplikasi yang lengkap dan siap menjadi referensi implementasi, dengan kualitas visual yang matang hingga halaman form, detail, pengaturan, dan error state.
