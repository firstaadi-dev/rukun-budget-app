package main

import (
	"bytes"
	"net/url"
	"strings"
	"testing"
	"time"
)

// Semua halaman harus bisa dirender dengan data yang bentuknya sama dengan
// yang dikirim handler. Test ini menangkap salah nama field, blok yang belum
// didefinisikan, dan template yang tidak ter-parse — tanpa perlu database.
func TestPagesRender(t *testing.T) {
	pages := parsePages()

	today := time.Date(2026, 8, 7, 0, 0, 0, 0, time.UTC)
	wallets := []Wallet{
		{ID: 1, Name: "Tunai", Type: "cash", Currency: "IDR", BalanceMinor: 85_000_000},
		{ID: 2, Name: "Rekening Utama", Type: "bank", Provider: "BCA", Currency: "IDR", BalanceMinor: 1_250_000_000},
		{ID: 5, Name: "Kartu Kredit BCA", Type: "credit", Provider: "BCA", Currency: "IDR", BalanceMinor: -210_000_000},
		{ID: 6, Name: "Tabungan USD", Type: "bank", Provider: "Mandiri", Currency: "USD", BalanceMinor: 100000},
	}
	transfer := Tx{
		ID: 3, Kind: "transfer", Date: today.AddDate(0, 0, -1),
		WalletID: 2, WalletName: "Rekening Utama", WalletCur: "IDR", AmountMinor: 1_555_000_000,
		ToWalletID: 6, ToWalletName: "Tabungan USD", ToWalletCur: "USD", AmountInMino: 100000,
		AdminFee: 5_000_000, Note: "Nabung dalam USD", CreatedBy: "Ayah", CreatedAt: today,
	}
	txs := []Tx{
		{ID: 1, Kind: "income", Date: today, WalletID: 2, WalletName: "Rekening Utama", WalletCur: "IDR",
			AmountMinor: 1_500_000_000, Category: "Gaji", Note: "Gaji Agustus", CreatedBy: "Ayah", CreatedAt: today},
		{ID: 2, Kind: "expense", Date: today, WalletID: 1, WalletName: "Tunai", WalletCur: "IDR",
			AmountMinor: 45_000_000, Category: "Belanja", CreatedBy: "Ibu", CreatedAt: today},
		transfer,
	}
	views := viewTxs(txs, today)
	rates := map[string]Rate{
		"USD>IDR": {FromMinor: 100000, From: "USD", ToMinor: 1_550_000_000, To: "IDR"},
		"IDR>USD": {FromMinor: 1_550_000_000, From: "IDR", ToMinor: 100000, To: "USD"},
	}
	form := map[string]string{"jenis": "bank", "mata_uang": "IDR", "saldo_awal": "0", "tanggal": "2026-08-07"}

	// Tiga posisi investasi: emas berharga isian sendiri, saham berharga pasar,
	// dan reksadana yang belum punya harga sama sekali.
	emas := Investment{
		ID: 1, Kind: "gold", Name: "Antam", Varian: "10 gram", Currency: "IDR",
		QtyE8: 20 * qtyScale, ModalMinor: 1_200_000_000, Lots: 1,
		ManualPriceE4: 2_000_000_00 * priceScale, ManualPriceOn: today,
	}
	lotEmas := Tx{
		ID: 9, Kind: "invest_buy", Date: today.AddDate(0, -4, 0), WalletCur: "IDR",
		AmountMinor: 1_200_000_000, InvestmentID: 1, InvestmentName: "Antam 10 gram",
		QtyE8: 20 * qtyScale, CreatedBy: "Ayah", CreatedAt: today,
	}
	invs := []Investment{
		emas,
		{ID: 2, Kind: "stock", Name: "Vanguard S&P 500 ETF", Symbol: "VOO", Currency: "USD",
			WalletID: 9, WalletName: "IBKR", QtyE8: 3 * qtyScale, ModalMinor: 213_000, Lots: 1},
		{ID: 3, Kind: "fund", Name: "Sucorinvest Money Market", Currency: "IDR",
			QtyE8: 1000 * qtyScale, ModalMinor: 100_000_000, Lots: 1},
	}
	invViews := viewInvests(invs,
		map[string]Kuotasi{"VOO": {PriceE4: 710_71 * priceScale, Currency: "USD", At: today}},
		rates, today)

	cases := []struct {
		page string
		data map[string]any
		want string
	}{
		{"dashboard.html", map[string]any{
			"Title": "Dashboard", "Nav": "dashboard", "Today": tanggalPanjang(today),
			"Summary": summarize(wallets, rates, "IDR"),
			"Wallets": viewWallets(wallets), "Recent": views,
			"Cards": []CardView{kartuUji(today)},
			"Breakdown": breakdown([]CategorySpend{
				{Kind: "expense", Category: "Belanja", Currency: "IDR", Minor: 45_000_000},
				{Kind: "expense", Category: "Tagihan", Currency: "IDR", Minor: 35_000_000},
				{Kind: "expense", Category: "Sekolah", Currency: "USD", Minor: 20000},
				{Kind: "income", Category: "Gaji", Currency: "IDR", Minor: 1_500_000_000},
			}, rates, "IDR", "Agustus 2026"),
			"CurrentPeriod": bacaPeriode("", "", "", today),
		}, "Transaksi terbaru"},

		// Dashboard yang sedang membawa peringatan tagihan. Dipisah jadi kasus
		// sendiri karena bagian itu hanya muncul saat ada yang perlu dikerjakan,
		// jadi dashboard yang tenang tidak pernah merendernya.
		{"dashboard.html", map[string]any{
			"Title": "Dashboard", "Nav": "dashboard", "Today": tanggalPanjang(today),
			"Summary":   summarize(wallets, rates, "IDR"),
			"Perhatian": perhatian([]CardView{kartuTempo(5, "Kartu Kredit BCA", -2, 200_000_000, 0, today)}),
			"Breakdown": breakdown(nil, rates, "IDR", "Agustus 2026"),
		}, "Tagihan telat 2 hari"},

		{"dompet.html", map[string]any{
			"Title": "Dompet", "Nav": "dompet",
			"Wallets": withCards(viewWallets(wallets), []CardView{kartuUji(today)}),
		}, "Terpakai"},

		// Cicilan 6jt x6: limit tertahan penuh, rinciannya tampil di kartu.
		{"dompet.html", map[string]any{
			"Title": "Dompet", "Nav": "dompet",
			"Wallets": withCards(viewWallets(wallets), []CardView{viewCard(CardStatus{
				Wallet: Wallet{ID: 5, Name: "Kartu Kredit BCA", Type: "credit", Currency: "IDR",
					BalanceMinor: -100_000_000, CicilanMendatangMinor: 500_000_000, LimitMinor: 1_000_000_000},
				OutstandingMinor: -100_000_000,
			}, today)}),
		}, "Cicilan belum jatuh tempo: Rp5.000.000"},

		{"dompet_form.html", map[string]any{
			"Title": "Dompet Baru", "Nav": "dompet", "Back": "/dompet", "Action": "/dompet/baru",
			"Form": form, "Types": walletTypes, "ProvidersJSON": jsonAttr(walletProviders),
			"Currencies": Currencies,
		}, "Simpan dompet"},

		{"transaksi.html", map[string]any{
			"Title": "Transaksi", "Nav": "transaksi", "Filter": "",
			"Filters":  txFilterOptions(url.Values{}, ""),
			"Kategori": "", "Categories": []Category{{ID: 1, Kind: "expense", Name: "Belanja"}},
			"Cari": "", "Period": bacaPeriode("", "", "", today),
			"URLPrev": "/transaksi?periode=2026-07", "URLNext": "/transaksi?periode=2026-09",
			"URLSemua": "/transaksi?periode=semua", "URLBulanIni": "/transaksi",
			"URLTanpaCari": "/transaksi", "URLTanpaKategori": "/transaksi",
			"Groups": groupTxs(views),
		}, "Agustus 2026"},

		// Daftar yang kosong karena pencariannya tidak menemukan apa-apa, dan
		// yang terpotong di batas halaman. Keduanya blok tersendiri, dan
		// keduanya justru yang paling menyesatkan kalau salah kata.
		{"transaksi.html", map[string]any{
			"Title": "Transaksi", "Nav": "transaksi", "Filter": "",
			"Filters":  txFilterOptions(url.Values{"cari": {"listrik"}}, ""),
			"Kategori": "", "Categories": []Category{{ID: 1, Kind: "expense", Name: "Belanja"}},
			"Cari": "listrik", "Period": bacaPeriode("", "", "", today),
			"URLPrev": "/transaksi?cari=listrik&periode=2026-07", "URLNext": "/transaksi?cari=listrik&periode=2026-09",
			"URLSemua": "/transaksi?cari=listrik&periode=semua", "URLBulanIni": "/transaksi?cari=listrik",
			"URLTanpaCari": "/transaksi", "URLTanpaKategori": "/transaksi?cari=listrik",
			"Terpotong": true, "Batas": txListLimit,
		}, "Cari di seluruh waktu"},

		// Rentang tanggal sendiri: blok periodenya yang ketiga, tanpa panah
		// bulan, dan kolom tanggalnya harus terisi ulang dengan rentang yang
		// sedang berlaku.
		{"transaksi.html", map[string]any{
			"Title": "Transaksi", "Nav": "transaksi", "Filter": "",
			"Filters":  txFilterOptions(url.Values{"dari": {"2026-07-03"}, "sampai": {"2026-08-17"}}, ""),
			"Kategori": "", "Categories": []Category{{ID: 1, Kind: "expense", Name: "Belanja"}},
			"Cari": "", "Period": bacaPeriode("", "2026-07-03", "2026-08-17", today),
			"URLSemua": "/transaksi?periode=semua", "URLBulanIni": "/transaksi",
			"URLTanpaCari": "/transaksi", "URLTanpaKategori": "/transaksi",
			"Groups": groupTxs(views),
		}, "3 Juli 2026 – 17 Agustus 2026"},

		// Investasi: tiga jenis dengan kolom yang berbeda-beda, dan satu posisi
		// tanpa harga sama sekali — cabang yang paling mudah terlewat karena ia
		// yang tampil saat posisi baru saja dibuat.
		{"investasi.html", map[string]any{
			"Title": "Investasi", "Nav": "investasi",
			"Groups": groupInvests(invViews), "Summary": summarizeInvests(invViews, rates, "IDR"),
			"Kinds": investKinds, "HargaError": false,
		}, "Ambil ulang harga"},

		// Sumber harga sedang bermasalah: sebabnya ikut tampil apa adanya, supaya
		// yang membukanya tahu apakah ini soal menunggu atau soal kode yang salah.
		{"investasi.html", map[string]any{
			"Title": "Investasi", "Nav": "investasi",
			"Groups": groupInvests(invViews), "Summary": summarizeInvests(invViews, rates, "IDR"),
			"Kinds": investKinds, "HargaError": true,
			"HargaErrorPesan": "harga VOO gagal di dua host — utama: status 429; cadangan: status 429",
		}, "status 429"},

		{"investasi.html", map[string]any{
			"Title": "Investasi", "Nav": "investasi",
			"Groups": nil, "Summary": InvestSummary{}, "Kinds": investKinds, "HargaError": true,
		}, "Belum ada posisi investasi"},

		{"investasi_form.html", map[string]any{
			"Title": "Posisi Baru", "Nav": "investasi", "Back": "/investasi",
			"Action": "/investasi/baru", "ID": int64(0),
			"Form":  map[string]string{"jenis": "gold", "mata_uang": "IDR"},
			"Kinds": investKinds, "Currencies": Currencies,
			"Brokers": []Wallet{{ID: 9, Name: "Bibit", Type: "broker", Currency: "IDR"}},
			"Unit":    "gram",
		}, "Pecahan"},

		{"investasi_form.html", map[string]any{
			"Title": "Posisi Baru", "Nav": "investasi", "Back": "/investasi",
			"Action": "/investasi/baru", "ID": int64(0),
			"Form":  map[string]string{"jenis": "stock", "mata_uang": "USD", "simbol": "VOO"},
			"Kinds": investKinds, "Currencies": Currencies,
			"Brokers": []Wallet{{ID: 9, Name: "IBKR", Type: "broker", Currency: "USD"}},
			"Unit":    "lembar",
		}, "Nama posisinya diambil sendiri dari kode ini"},

		// Reksadana: tidak ada kolom nama sama sekali, cuma pencarian NAB.
		{"investasi_form.html", map[string]any{
			"Title": "Posisi Baru", "Nav": "investasi", "Back": "/investasi",
			"Action": "/investasi/baru", "ID": int64(0),
			"Form":  map[string]string{"jenis": "fund", "mata_uang": "IDR"},
			"Kinds": investKinds, "Currencies": Currencies,
			"Brokers": []Wallet{{ID: 9, Name: "Bibit", Type: "broker", Currency: "IDR"}},
			"Unit":    "unit",
		}, "dicocokkan dari nama yang sama"},

		{"investasi_detail.html", map[string]any{
			"Title": "Antam 10 gram", "Nav": "investasi", "Back": "/investasi",
			"Inv": invViews[0], "Lots": viewLots([]Tx{lotEmas}, emas),
			"HargaForm": map[string]string{"harga": "2.000.000", "tanggal": "2026-08-07"},
		}, "Riwayat investasi"},

		{"investasi_jual.html", map[string]any{
			"Title": "Catat Penjualan", "Nav": "investasi", "Back": "/investasi/1",
			"Inv": emas, "Qty": FormatQty(emas.QtyE8),
			"Form":    map[string]string{"tanggal": "2026-08-07", "dompet": "2"},
			"Wallets": wallets,
		}, "harga pokok rata-rata tertimbang"},

		{"investasi_beli.html", map[string]any{
			"Title": "Catat Pembelian", "Nav": "investasi", "Back": "/investasi/1",
			"Action": "/investasi/1/beli", "Inv": emas, "Unit": "gram",
			"Form":    map[string]string{"tanggal": "2026-08-07", "dompet": "0"},
			"Wallets": wallets,
		}, "Tanpa dompet"},

		{"transaksi_form.html", map[string]any{
			"Title": "Catat Pengeluaran", "Nav": "transaksi", "Back": "/transaksi",
			"Action": "/transaksi/baru?jenis=expense", "Kind": "expense", "KindLabel": "Pengeluaran",
			"Form": form, "Wallets": viewWallets(wallets), "EntryURL": "/transaksi/baru?jenis=expense",
			"RecentCategories": []string{"Belanja", "Tagihan", "Transportasi"},
			"MoreCategories":   []string{"Sekolah"}, "HasMoreCategories": true,
			"Modes": modeCicilan, "ModeLabel": modeLabel(""), "CicilanMaks": cicilanMaks,
		}, "Transportasi"},
		{"transaksi_form.html", map[string]any{
			"Title": "Catat Pemasukan", "Nav": "transaksi", "Back": "/transaksi",
			"Action": "/transaksi/baru?jenis=income", "Kind": "income", "KindLabel": "Pemasukan",
			"Form": map[string]string{"tanggal": "2026-08-07"}, "Wallets": viewWallets(wallets),
			"RecentCategories": []string{"Bunga"}, "User": User{ID: 1, Name: "Ayah", IsPersonal: true},
		}, "Misal: bunga tabungan"},

		// Mengubah satu angsuran: kolom jumlah bulan sudah tidak ada lagi, tapi
		// centang edit massal dan hapus seluruh rangkaian muncul.
		{"transaksi_form.html", map[string]any{
			"Title": "Ubah Pengeluaran", "Nav": "transaksi", "Back": "/transaksi",
			"Action": "/transaksi/7/ubah", "Kind": "expense", "KindLabel": "Pengeluaran", "ID": int64(7),
			"Form": form, "Wallets": viewWallets(wallets), "RecentCategories": []string{"Belanja"},
			"Modes": modeCicilan, "ModeLabel": modeLabel(""), "CicilanMaks": cicilanMaks,
			"Series": Tx{ID: 7, SeriesID: 3, SeriesSeq: 2, SeriesN: 12, SeriesKind: "cicil"},
		}, "Hapus seluruh rangkaian"},

		// Mode cicilan: kolom jumlah bulan hanya ada di sini, dan jalur biasa di
		// atas harus tetap bersih dari isian itu.
		{"transaksi_form.html", map[string]any{
			"Title": "Catat Pengeluaran", "Nav": "transaksi", "Back": "/transaksi",
			"Action": "/transaksi/baru?jenis=expense", "Kind": "expense", "KindLabel": "Pengeluaran",
			"Form":    map[string]string{"tanggal": "2026-08-07", "mode": "cicil"},
			"Wallets": viewWallets(wallets), "RecentCategories": []string{"Belanja"},
			"Modes": modeCicilan, "ModeLabel": modeLabel("cicil"),
			"ModeHint": modeHint("cicil"), "CicilanMaks": cicilanMaks,
		}, "Pencatatan akan dibagi rata per bulan"},

		{"transaksi_form.html", map[string]any{
			"Title": "Transfer Antar Dompet", "Nav": "transaksi", "Back": "/transaksi",
			"Action": "/transaksi/baru?jenis=transfer", "Kind": "transfer", "KindLabel": "Transfer",
			"Form": form, "Wallets": viewWallets(wallets),
			"RatesJSON": jsonAttr(ratesForJS(nil, rates)), "Base": "IDR",
		}, "Biaya admin"},

		{"detail.html", map[string]any{
			"Title": "Detail Transaksi", "Nav": "transaksi", "Back": "/transaksi",
			"Tx": viewTx(transfer, today), "KindLabel": "Transfer",
			"Waktu": "6 Agustus 2026, 14:32", "Amount": Format(transfer.AmountMinor, "IDR"),
			"AmountIn": Format(transfer.AmountInMino, "USD"), "Fee": Format(transfer.AdminFee, "IDR"),
			"RateCustom": true,
		}, "1 USD = Rp15.500"},

		{"kategori.html", map[string]any{
			"Title": "Kategori", "Nav": "kategori",
			"Expense": []Category{{ID: 1, Kind: "expense", Name: "Belanja", Usage: 3},
				{ID: 2, Kind: "expense", Name: "Pendidikan Anak"}},
			"Income": []Category{{ID: 9, Kind: "income", Name: "Gaji", Usage: 1}},
		}, "Pendidikan Anak"},

		{"kategori_form.html", map[string]any{
			"Title": "Ubah Kategori", "Nav": "kategori", "Back": "/kategori",
			"Action": "/kategori/1/ubah", "ID": int64(1),
			"Form":  map[string]string{"jenis": "expense", "nama": "Belanja"},
			"Kinds": []struct{ Value, Label string }{{"expense", "Pengeluaran"}, {"income", "Pemasukan"}},
		}, "Simpan kategori"},

		{"hutang.html", map[string]any{
			"Title": "Hutang & Piutang", "Nav": "hutang",
			"Summary": summarizeDebts([]Party{
				{ID: 1, Name: "Pak Budi", Saldo: []PartyBalance{
					{Currency: "IDR", HutangMinor: 500_000_000, PiutangMinor: 200_000_000}}},
				{ID: 2, Name: "Sudah Lunas"},
			}, rates, "IDR"),
		}, "Selisih bersih"},

		{"pihak.html", map[string]any{
			"Title": "Pak Budi", "Nav": "hutang", "Back": "/hutang",
			"Party": viewParty(Party{ID: 1, Name: "Pak Budi", Note: "Tetangga",
				Saldo: []PartyBalance{{Currency: "IDR", HutangMinor: 300_000_000}}}),
			"Groups": groupTxs(viewTxs([]Tx{{
				ID: 20, Kind: "debt_in", Date: today, WalletID: 2, WalletName: "Rekening Utama",
				WalletCur: "IDR", AmountMinor: 500_000_000, PartyID: 1, PartyName: "Pak Budi",
			}}, today)),
		}, "Bayar hutang"},

		{"hutang_form.html", map[string]any{
			"Title": "Catat Hutang", "Nav": "hutang", "Back": "/hutang",
			"Form":       map[string]string{"jenis": "debt_in", "tanggal": "2026-08-07", "mata_uang": "IDR"},
			"Kinds":      debtKinds,
			"Wallets":    viewWallets(wallets),
			"Parties":    []Party{{ID: 1, Name: "Pak Budi"}},
			"Currencies": Currencies,
		}, "Tanpa dompet"},

		{"bayar_form.html", map[string]any{
			"Title": "Bayar Hutang ke Pak Budi", "Nav": "hutang", "Back": "/hutang/pihak/1",
			"Party": viewParty(Party{ID: 1, Name: "Pak Budi",
				Saldo: []PartyBalance{{Currency: "IDR", HutangMinor: 300_000_000}}}),
			"Form":    map[string]string{"arah": "hutang", "tanggal": "2026-08-07", "mata_uang": "IDR", "nominal": "3.000.000"},
			"Wallets": viewWallets(wallets), "Currencies": Currencies,
		}, "Catat pembayaran"},

		// Dilihat sebagai kepala keluarga: hanya dia yang melihat tombol
		// pencabutan akses, jadi hanya dari sudut ini blok itu ikut terender.
		{"pengaturan.html", map[string]any{
			"Title": "Akun", "Nav": "akun",
			"User": User{ID: 1, Name: "Ayah", FamilyID: 1, FamilyName: "Keluarga Santoso", Kepala: true},
			"Members": []Member{
				{User: User{ID: 1, Name: "Ayah", Kepala: true}, CreatedAt: today.AddDate(0, -6, 0), Txs: 42},
				{User: User{ID: 2, Name: "Ibu"}, CreatedAt: today.AddDate(0, -3, 0), Txs: 17},
				{User: User{ID: 3, Name: "Anak Sulung", Disabled: true}, CreatedAt: today},
			},
			"Sukses": pesanSukses["nonaktif"],
		}, "Cabut akses"},

		{"anggaran.html", map[string]any{
			"Nav": "anggaran", "Period": "Agustus 2026", "Base": "IDR",
			"TotalLimit": "Rp1.000.000", "TotalUsed": "Rp1.120.000", "Available": "Rp0",
			"Categories": []budgetItem{
				{Category: Category{ID: 1, Name: "Transportasi", BudgetText: "1.000.000"}, Used: "Rp1.120.000", OverAmount: "Rp120.000", Percent: 112, HasLimit: true, Over: true},
				{Category: Category{ID: 2, Name: "Hiburan"}, Used: "Rp50.000"},
			},
		}, "112%"},
		{"subscription.html", map[string]any{
			"Nav": "subscription", "Today": today, "Items": []Subscription{
				{ID: 1, Name: "Netflix", WalletName: "BCA", Category: "Hiburan", Amount: "Rp186.000", NextLabel: "2 Oktober 2026", IntervalMonths: 1, Active: true},
				{ID: 2, Name: "Cloud", Amount: "Rp135.000", IntervalMonths: 12},
			},
		}, "Dijeda"},
		{"subscription_form.html", map[string]any{
			"Nav": "subscription", "Back": "/subscription", "Form": map[string]string{"interval": "1", "tanggal": "2026-08-07"},
			"Wallets": wallets, "Categories": []string{"Hiburan"}, "Intervals": subscriptionIntervals,
		}, "Tanggal berikutnya"},
		{"laporan.html", map[string]any{
			"Nav": "laporan", "Period": bacaPeriode("", "", "", today), "SavingRate": "53.6%",
			"Breakdown": breakdown([]CategorySpend{
				{Kind: "expense", Category: "Belanja", Currency: "IDR", Minor: 45_000_000},
				{Kind: "income", Category: "Gaji", Currency: "IDR", Minor: 1_500_000_000},
			}, rates, "IDR", "Agustus 2026"),
			"Budgets": []BudgetRow{{Name: "Belanja", Limit: "Rp1.000.000", Used: "Rp450.000", Percent: 45}},
		}, "Arus kas per minggu"},
		{"lainnya.html", map[string]any{"Nav": "lainnya"}, "Target tabungan"},
		{"masuk.html", map[string]any{"NoChrome": true,
			"Form": map[string]string{"Email": "ayah@example.com"}}, "Email"},
		{"daftar.html", map[string]any{"NoChrome": true,
			"Form": map[string]string{"Nama": "Ayah", "Email": "ayah@example.com"}}, "Email"},
		{"mulai.html", map[string]any{"NoChrome": true, "Kode": "abcde-fghij-klmno",
			"User": User{Name: "Ayah"}}, "Gabung keluarga"},
	}

	for _, c := range cases {
		tmpl, ok := pages[c.page]
		if !ok {
			t.Errorf("%s: template tidak ditemukan", c.page)
			continue
		}
		// Halaman yang perannya menentukan isi layar membawa User-nya sendiri.
		if _, ok := c.data["User"]; !ok {
			c.data["User"] = User{ID: 1, Name: "Ayah", FamilyID: 1, FamilyName: "Keluarga Santoso"}
		}
		if _, ok := c.data["Family"]; !ok {
			c.data["Family"] = "Keluarga Santoso"
		}

		if _, ok := c.data["Today"]; !ok {
			c.data["Today"] = today
		}
		if c.page == "dompet.html" {
			var debit []WalletView
			for _, wallet := range c.data["Wallets"].([]WalletView) {
				if !wallet.IsCredit() {
					debit = append(debit, wallet)
				}
			}
			c.data["DebitWallets"] = debit
			c.data["WalletSummary"] = summarize(wallets, rates, "IDR")
		}
		if c.page == "investasi.html" {
			c.data["PositionCount"] = len(invViews)
		}

		if c.page == "hutang.html" {
			summary := c.data["Summary"].(DebtSummary)
			c.data["DebtCards"] = viewDebtCards(summary.Parties, nil)
			c.data["DebtCounts"] = map[string]int{"hutang": 1, "piutang": 1, "lunas": 1}
		}

		var buf bytes.Buffer
		if err := tmpl.ExecuteTemplate(&buf, "layout.html", c.data); err != nil {
			t.Errorf("%s: %v", c.page, err)
			continue
		}
		if !strings.Contains(buf.String(), c.want) {
			t.Errorf("%s: keluaran tidak memuat %q", c.page, c.want)
		}
		// Form POST yang dibatalkan saat offline hanya memberi tahu lewat toast;
		// halaman tanpa toast (mis. masuk) akan gagal tanpa pesan.
		if !strings.Contains(buf.String(), `class="toast"`) {
			t.Errorf("%s: tidak ada elemen toast", c.page)
		}
	}
}

// Total dashboard harus menjumlahkan dompet lintas mata uang lewat kurs, dan
// melaporkan mata uang yang kursnya belum diketahui alih-alih diam-diam
// menganggapnya nol.
// kartuUji: satu kartu kredit dengan siklus terisi, untuk menguji rendernya.
func kartuUji(today time.Time) CardView {
	wl := Wallet{ID: 5, Name: "Kartu Kredit BCA", Type: "credit", Provider: "BCA",
		Currency: "IDR", BalanceMinor: -280_000_000, SettlementDay: 25, PaymentDay: 15}
	settlement := SettlementTerakhir(today, wl.SettlementDay, today.Location())
	return viewCard(CardStatus{
		Wallet:           wl,
		PayableMinor:     200_000_000,
		OutstandingMinor: wl.BalanceMinor,
		Settlement:       settlement,
		Due:              JatuhTempo(settlement, wl.PaymentDay, today.Location()),
	}, today)
}

func TestSummarize(t *testing.T) {
	wallets := []Wallet{
		{Type: "bank", Currency: "IDR", BalanceMinor: 1_000_000_000},  // Rp10.000.000
		{Type: "credit", Currency: "IDR", BalanceMinor: -200_000_000}, // terpakai Rp2.000.000
		{Type: "bank", Currency: "USD", BalanceMinor: 100000},         // $1.000
		{Type: "bank", Currency: "SGD", BalanceMinor: 50000},          // kurs belum ada
	}
	rates := map[string]Rate{
		"USD>IDR": {FromMinor: 100000, From: "USD", ToMinor: 1_550_000_000, To: "IDR"},
	}
	s := summarize(wallets, rates, "IDR")

	if s.TotalDebit != "Rp25.500.000" {
		t.Errorf("TotalDebit = %s, mau Rp25.500.000", s.TotalDebit)
	}
	if s.TotalCredit != "Rp2.000.000" {
		t.Errorf("TotalCredit = %s, mau Rp2.000.000", s.TotalCredit)
	}
	if s.TotalOwned != "Rp23.500.000" {
		t.Errorf("TotalOwned = %s, mau Rp23.500.000", s.TotalOwned)
	}
	if len(s.Unconverted) != 1 || s.Unconverted[0] != "SGD" {
		t.Errorf("Unconverted = %v, mau [SGD]", s.Unconverted)
	}
}

func TestGroupTxs(t *testing.T) {
	// "Hari ini" mengikuti zona keluarga, sedangkan tanggal transaksi datang
	// dari kolom DATE sebagai tengah malam UTC. Test ini sengaja memakai dua
	// zona berbeda supaya label tidak bisa lagi meleset sehari.
	jakarta := time.FixedZone("WIB", 7*3600)
	today := time.Date(2026, 8, 7, 0, 0, 0, 0, jakarta)

	// pgx mengembalikan kolom DATE sebagai tengah malam UTC pada tanggal
	// kalendernya, bukan tengah malam waktu setempat.
	tgl := func(d int) Tx {
		return Tx{Kind: "expense", Date: time.Date(2026, 8, d, 0, 0, 0, 0, time.UTC),
			WalletCur: "IDR", AmountMinor: 100, Category: "Lainnya"}
	}
	groups := groupTxs(viewTxs([]Tx{tgl(7), tgl(7), tgl(6), tgl(4)}, today))

	if len(groups) != 3 {
		t.Fatalf("jumlah grup = %d, mau 3", len(groups))
	}
	if groups[0].Label != "Hari ini" || len(groups[0].Items) != 2 {
		t.Errorf("grup pertama = %s (%d item)", groups[0].Label, len(groups[0].Items))
	}
	if groups[1].Label != "Kemarin" {
		t.Errorf("grup kedua = %s, mau Kemarin", groups[1].Label)
	}
	if groups[2].Label != "4 Agustus 2026" {
		t.Errorf("grup ketiga = %s, mau 4 Agustus 2026", groups[2].Label)
	}
}

// The whole-series action must submit the explicit scope flag to the existing
// delete handler, and must never appear for a standalone transaction.
func TestDeleteSeriesActions(t *testing.T) {
	pages := parsePages()
	today := time.Date(2026, 8, 7, 0, 0, 0, 0, time.UTC)
	for _, kind := range []string{"", "cicil", "ulang"} {
		for _, page := range []string{"transaksi_form.html", "detail.html"} {
			t.Run(page+"/"+kind, func(t *testing.T) {
				tx := Tx{ID: 7, Kind: "expense", WalletCur: "IDR", AmountMinor: 10000, Date: today, CreatedAt: today, CreatedBy: "Ayu"}
				data := map[string]any{
					"ID": tx.ID, "Nav": "transaksi", "Family": "Keluarga", "User": User{ID: 1},
					"Action": "/transaksi/7/ubah", "Kind": "expense", "KindLabel": "Pengeluaran",
					"Form": map[string]string{}, "RecentCategories": []string{},
				}
				if kind != "" {
					tx.SeriesID, tx.SeriesKind, tx.SeriesN, tx.SeriesSeq = 3, kind, 12, 2
					data["Series"] = tx
				}
				data["Tx"] = viewTx(tx, today)
				var out bytes.Buffer
				if err := pages[page].ExecuteTemplate(&out, "layout.html", data); err != nil {
					t.Fatal(err)
				}
				html := out.String()
				for _, fragment := range []string{`<input type="hidden" name="seluruh" value="1">`, "Hapus seluruh rangkaian (12 transaksi)", "Hapus seluruh 12 transaksi dalam rangkaian ini?"} {
					if strings.Contains(html, fragment) != (kind != "") {
						t.Errorf("rangkaian %q: status aksi %q salah", kind, fragment)
					}
				}
				wantForms := 0
				if page == "detail.html" {
					wantForms++
				}
				if kind != "" {
					wantForms++
				}
				if got := strings.Count(html, `action="/transaksi/7/hapus"`); got != wantForms {
					t.Errorf("form hapus = %d, mau %d", got, wantForms)
				}
			})
		}
	}
}
