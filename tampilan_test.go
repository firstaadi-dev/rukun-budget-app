package main

import (
	"bytes"
	"strings"
	"testing"
	"time"
)

func TestPersen(t *testing.T) {
	for in, want := range map[string]string{"81.0": "81%", "38.2": "38,2%", "0": "0%", "-12.5": "-12,5%"} {
		if got := persen(in); got != want {
			t.Errorf("persen(%q) = %q, mau %q", in, got, want)
		}
	}
	if got := persen(45); got != "45%" {
		t.Errorf("persen(45) = %q", got)
	}
}

func TestFormatAverage(t *testing.T) {
	for _, c := range []struct {
		minor int64
		cur   string
		want  string
	}{
		{71_031_666, "IDR", "Rp710.317"},
		{71_031_649, "IDR", "Rp710.316"},
		{-71_031_666, "IDR", "-Rp710.317"},
		{0, "IDR", "Rp0"},
		{1_266, "USD", "$12,66"},
	} {
		if got := FormatAverage(c.minor, c.cur); got != c.want {
			t.Errorf("FormatAverage(%d, %s) = %q, mau %q", c.minor, c.cur, got, c.want)
		}
	}
}

func TestPeriodTitle(t *testing.T) {
	today := time.Date(2026, 12, 30, 0, 0, 0, 0, time.UTC)
	for _, c := range []struct {
		name string
		p    Periode
		want string
	}{
		{"bulan kalender", bacaPeriodeKustom("", "", "", today, 1), "Desember 2026"},
		{"siklus gajian lintas tahun", bacaPeriodeKustom("", "", "", today, 25), "25 Des 2026 – 24 Jan 2027"},
		{"siklus gajian", bacaPeriodeKustom("2026-08", "", "", today, 25), "25 Agu – 24 Sep 2026"},
		{"rentang sehari", bacaPeriodeKustom("", "2026-12-03", "2026-12-03", today, 25), "3 Desember 2026"},
		{"seluruh waktu", bacaPeriodeKustom(periodeSemua, "", "", today, 25), "Seluruh waktu"},
		{"rentang terbuka", bacaPeriodeKustom("", "2026-12-03", "", today, 25), "Sejak 3 Desember 2026"},
	} {
		if got := periodTitle(c.p); got != c.want {
			t.Errorf("%s: %q, mau %q", c.name, got, c.want)
		}
	}
}

func TestPeriodOptions(t *testing.T) {
	today := time.Date(2026, 12, 30, 0, 0, 0, 0, time.UTC)
	values := func(nilai string) []string {
		var out []string
		for _, p := range periodOptions(bacaPeriodeKustom(nilai, "", "", today, 25), today, 25) {
			out = append(out, p.Nilai)
		}
		return out
	}
	count := func(list []string, want string) (n int) {
		for _, v := range list {
			if v == want {
				n++
			}
		}
		return n
	}
	for _, c := range []struct {
		nilai       string
		first, last string
		n           int
	}{
		{"", "2027-03", "2025-12", 16},
		{"2020-01", "2026-12", "2019-01", 17}, // periode berjalan ditambahkan di atas
		{"2030-01", "2030-04", "2026-12", 17}, // dan di bawah untuk periode jauh di depan
		{periodeSemua, "2027-03", "2025-12", 16},
	} {
		got := values(c.nilai)
		if len(got) != c.n || got[0] != c.first || got[len(got)-1] != c.last {
			t.Errorf("%q: %v", c.nilai, got)
		}
		if count(got, "2026-12") != 1 {
			t.Errorf("%q: periode berjalan harus muncul tepat sekali: %v", c.nilai, got)
		}
		if c.nilai != "" && c.nilai != periodeSemua && count(got, c.nilai) != 1 {
			t.Errorf("%q: periode terpilih tidak ada: %v", c.nilai, got)
		}
	}
}

func TestSetCycle(t *testing.T) {
	p := bacaPeriodeKustom("2026-12", "", "", time.Date(2026, 12, 30, 0, 0, 0, 0, time.UTC), 25)
	for _, c := range []struct {
		name           string
		today          time.Time
		day, remaining int
		future, ended  bool
	}{
		{"berjalan", time.Date(2026, 12, 30, 0, 0, 0, 0, time.UTC), 6, 25, false, false},
		{"hari pertama", p.From, 1, 30, false, false},
		{"belum mulai", p.From.AddDate(0, 0, -1), 0, 31, true, false},
		{"hari terakhir", p.To.AddDate(0, 0, -1), 31, 0, false, false},
		{"selesai", p.To, 31, 0, false, true},
	} {
		d := map[string]any{}
		setCycle(d, p, c.today)
		if d["CycleDays"] != 31 || d["CycleDay"] != c.day || d["CycleRemaining"] != c.remaining || d["CycleFuture"] != c.future || d["CycleEnded"] != c.ended {
			t.Errorf("%s: %v", c.name, d)
		}
	}
	d := map[string]any{}
	setCycle(d, Periode{Semua: true}, p.From)
	if len(d) != 0 {
		t.Errorf("periode tanpa batas tidak punya siklus: %v", d)
	}
}

func TestAheadOfCycle(t *testing.T) {
	p := Periode{From: time.Date(2026, 12, 1, 0, 0, 0, 0, time.UTC), To: time.Date(2026, 12, 11, 0, 0, 0, 0, time.UTC)}
	mid := p.From.AddDate(0, 0, 4) // hari ke-5 dari 10
	for _, c := range []struct {
		name        string
		used, total int64
		p           Periode
		today       time.Time
		want        bool
	}{
		{"persis di garis", 50, 100, p, mid, false},
		{"lewat garis", 51, 100, p, mid, true},
		{"tanpa pembanding", 51, 0, p, mid, false},
		{"belum mulai", 51, 100, p, p.From.AddDate(0, 0, -1), false},
		{"selesai", 100, 100, p, p.To, false},
		{"tanpa batas waktu", 100, 100, Periode{Semua: true}, mid, false},
	} {
		if got := aheadOfCycle(c.used, c.total, c.p, c.today); got != c.want {
			t.Errorf("%s: %v", c.name, got)
		}
	}
}

func TestWeekLabel(t *testing.T) {
	day := func(m time.Month, d int) time.Time { return time.Date(2026, m, d, 0, 0, 0, 0, time.UTC) }
	if got := weekLabel(day(12, 25), day(12, 31)); got != "25–31 Des" {
		t.Error(got)
	}
	if got := weekLabel(day(11, 29), day(12, 5)); got != "29 Nov – 5 Des" {
		t.Error(got)
	}
}

// Bilah tiap minggu berbagi satu skala, dan minggu yang belum datang tidak
// ditulis sebagai minggu bernilai nol.
func TestPeriodMetricsWeeksShareOneScale(t *testing.T) {
	a := &App{loc: time.UTC, base: "IDR"}
	today := a.today()
	from := today.AddDate(0, 0, -7)
	p := Periode{Rentang: true, From: from, To: from.AddDate(0, 0, 28)}
	m := a.periodMetrics([]Tx{
		{Kind: "income", Date: from, WalletCur: "IDR", AmountMinor: 100_000},
		{Kind: "expense", Date: from, WalletCur: "IDR", AmountMinor: 25_000},
		{Kind: "expense", Date: today, WalletCur: "IDR", AmountMinor: 50_000},
		{Kind: "expense", Date: today.AddDate(0, 0, 9), WalletCur: "IDR", AmountMinor: 900_000},
	}, p, nil)
	if len(m.Weeks) != 2 {
		t.Fatalf("minggu = %+v, mau dua yang sudah berjalan", m.Weeks)
	}
	if m.Weeks[0].InWidth != 100 || m.Weeks[0].OutWidth != 25 || m.Weeks[1].OutWidth != 50 {
		t.Errorf("skala bilah = %+v", m.Weeks)
	}
	// 75% pemasukan terpakai pada hari ke-8 dari 28.
	if !m.PaceAhead {
		t.Error("pengeluaran yang mendahului hari tidak ditandai")
	}
	if calm := a.periodMetrics([]Tx{{Kind: "income", Date: from, WalletCur: "IDR", AmountMinor: 100_000}, {Kind: "expense", Date: from, WalletCur: "IDR", AmountMinor: 1_000}}, p, nil); calm.PaceAhead {
		t.Error("1% pada hari ke-8 dari 28 bukan mendahului")
	}
}

func TestExpenseChangeLabel(t *testing.T) {
	for _, c := range []struct {
		current, previous int64
		want              string
	}{
		{100, 100, "Sama dengan Juli 2026"},
		{0, 0, "Sama dengan Juli 2026"},
		{100, 0, "Tidak ada pengeluaran pada Juli 2026"},
		{150, 100, "Naik 50% dibanding Juli 2026"},
		{875, 1000, "Turun 12,5% dibanding Juli 2026"},
	} {
		if got := expenseChangeLabel(c.current, c.previous, "Juli 2026"); got != c.want {
			t.Errorf("%d vs %d: %q, mau %q", c.current, c.previous, got, c.want)
		}
	}
}

func TestJoinedNamesReadAsWords(t *testing.T) {
	if got := (Investment{Name: "Antam", Varian: "10 gram"}).Label(); got != "Antam 10 gram" {
		t.Errorf("label posisi = %q", got)
	}
	if got := (Wallet{Type: "bank", Provider: "BCA"}).Subtitle(); got != "BCA, bank" {
		t.Errorf("keterangan dompet = %q", got)
	}
	party := Party{ID: 1, Name: "Budi", Saldo: []PartyBalance{{Currency: "IDR", PiutangMinor: 100}}}
	got, err := paymentTxs(party, Tx{Kind: "loan_in", WalletID: 1, WalletCur: "IDR", AmountMinor: 150, Note: "transfer BCA"}, "piutang")
	if err != nil || len(got) != 2 || got[1].Note != "Profit kelebihan pembayaran piutang dari Budi. transfer BCA" {
		t.Errorf("catatan profit = %+v, %v", got, err)
	}
}

func renderPage(t *testing.T, page string, data map[string]any) string {
	t.Helper()
	data["User"], data["Family"] = User{ID: 1, Name: "Ayah", FamilyID: 1}, "Keluarga"
	var out bytes.Buffer
	if err := parsePages()[page].ExecuteTemplate(&out, "layout.html", data); err != nil {
		t.Fatal(err)
	}
	return out.String()
}

func TestPartyActionsFollowBalance(t *testing.T) {
	for _, c := range []struct {
		name            string
		saldo           PartyBalance
		hutang, piutang bool
	}{
		{"hutang", PartyBalance{Currency: "IDR", HutangMinor: 100}, true, false},
		{"piutang", PartyBalance{Currency: "IDR", PiutangMinor: 100}, false, true},
		{"lunas", PartyBalance{Currency: "IDR"}, false, false},
		{"lebih bayar", PartyBalance{Currency: "IDR", HutangMinor: -100}, false, false},
	} {
		view := viewParty(Party{ID: 7, Name: "Budi", Saldo: []PartyBalance{c.saldo}})
		html := renderPage(t, "pihak.html", map[string]any{"Title": "Budi", "Nav": "hutang", "Party": view})
		if got := strings.Contains(html, "/bayar?arah=hutang"); got != c.hutang {
			t.Errorf("%s: tombol bayar hutang = %v", c.name, got)
		}
		if got := strings.Contains(html, "/bayar?arah=piutang"); got != c.piutang {
			t.Errorf("%s: tombol terima piutang = %v", c.name, got)
		}
	}
}

// Kuning di meteran baru dijelaskan saat memang ada yang kuning, dan kelebihan
// pemakaian ditulis sebagai angka lewatnya, bukan "sisa Rp0".
func TestBudgetPageStates(t *testing.T) {
	today := time.Date(2026, 12, 30, 0, 0, 0, 0, time.UTC)
	p := bacaPeriodeKustom("", "", "", today, 25)
	page := func(o budgetOverview) string {
		d := map[string]any{"Title": "Anggaran", "Nav": "anggaran", "CurrentPeriod": p, "PeriodOptions": periodOptions(p, today, 25), "BudgetOverview": o, "HasBudgetLimits": true}
		setCycle(d, p, today)
		return renderPage(t, "anggaran.html", d)
	}
	calm := page(budgetOverview{Limit: "Rp100", Used: "Rp10", Remaining: "Rp90", Excess: "Rp0", Percent: "10.0"})
	if strings.Contains(calm, "Kuning berarti") || !strings.Contains(calm, "Sisa anggaran") {
		t.Error("anggaran yang tenang tidak perlu penjelasan warna")
	}
	for _, want := range []string{`<option value="2026-12" selected>25 Des 2026 – 24 Jan 2027</option>`, `href="?periode=2026-11"`, `href="?periode=2027-01"`, "--day:6;--days:31"} {
		if !strings.Contains(calm, want) {
			t.Errorf("tidak memuat %q", want)
		}
	}
	if !strings.Contains(page(budgetOverview{Limit: "Rp100", Used: "Rp60", Remaining: "Rp40", Percent: "60.0", Ahead: true}), "Kuning berarti") {
		t.Error("bagian kuning tidak dijelaskan")
	}
	over := page(budgetOverview{Limit: "Rp100", Used: "Rp142", Remaining: "Rp0", Excess: "Rp42", Percent: "142.0", Over: true})
	if !strings.Contains(over, "Melewati batas") || !strings.Contains(over, ">Rp42<") || !strings.Contains(over, "meter timed over") {
		t.Error("kelebihan anggaran tidak ditulis")
	}
}

const topAdd = `class="btn btn-primary top-add" href="/transaksi/baru" data-open-dialog="catat-dialog"`

// Tombol catat di kepala halaman hanya untuk daftar transaksi. Beranda punya
// tombol cepatnya sendiri, dan halaman dengan tombol kembali sudah punya tugas.
func TestTopAddOnlyOnTransactionList(t *testing.T) {
	for _, c := range []struct {
		page string
		data map[string]any
		want bool
	}{
		{"transaksi.html", map[string]any{"Title": "Transaksi", "Nav": "transaksi", "Period": Periode{Semua: true}}, true},
		{"kategori_form.html", map[string]any{"Title": "Kategori baru", "Nav": "transaksi", "Back": "/transaksi"}, false},
		{"lainnya.html", map[string]any{"Title": "Lainnya", "Nav": "lainnya"}, false},
	} {
		if got := strings.Contains(renderPage(t, c.page, c.data), topAdd); got != c.want {
			t.Errorf("%s: tombol catat = %v, mau %v", c.page, got, c.want)
		}
	}
}

func TestTransactionRowToneFollowsCategory(t *testing.T) {
	for category, want := range map[string]string{"Belanja": `class="row-ic t-cart"`, "": `class="row-ic"`} {
		html := renderPage(t, "transaksi.html", map[string]any{"Title": "Transaksi", "Nav": "transaksi", "Period": Periode{Semua: true},
			"Groups": groupTxs(viewTxs([]Tx{{ID: 1, Kind: "expense", Category: category, WalletCur: "IDR"}}, time.Now()))})
		if !strings.Contains(html, want) {
			t.Errorf("kategori %q: tidak memuat %s", category, want)
		}
	}
}
