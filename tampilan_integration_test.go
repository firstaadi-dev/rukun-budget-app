package main

import (
	"context"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

// Menguji tempat angkanya dipilih, bukan hanya fungsi pembentuknya: batas
// tanggal di Beranda, pembanding di Laporan, dan pembulatan di Langganan.
func TestFiguresShownOnPages(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if err := migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	s := &Store{db: pool, loc: time.UTC}
	uid := fmt.Sprintf("figures-%d", time.Now().UnixNano())
	userID, err := s.CreateFirebaseUser(ctx, uid, uid+"@example.test", "Tester")
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID)
	f, err := s.CreateFamilyForUser(ctx, userID, "Figures", newSignupCode())
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Exec(ctx, `DELETE FROM families WHERE id=$1`, f.ID)
	u, err := s.FirebaseUser(ctx, uid)
	if err != nil {
		t.Fatal(err)
	}
	wallet, err := s.CreateWallet(ctx, f.ID, Wallet{Name: "Kas", Type: "cash", Currency: "IDR", InitialMinor: 100_000_000, IsPrimary: true})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.EnsureCategory(ctx, f.ID, "expense", "Belanja"); err != nil {
		t.Fatal(err)
	}
	app := &App{store: s, pages: parsePages(), loc: time.UTC, base: "IDR", rateSrc: &rateSource{}}
	today := app.today()
	current := bacaPeriodeKustom("", "", "", today, f.PeriodStartDay)
	previous := bacaPeriodeKustom(current.Prev, "", "", today, f.PeriodStartDay)
	older := bacaPeriodeKustom(previous.Prev, "", "", today, f.PeriodStartDay)
	for _, tx := range []Tx{
		{Date: today, AmountMinor: 300_020, Note: "Belanja hari ini"},
		{Date: today.AddDate(0, 2, 0), AmountMinor: 700_000, Note: "Cicilan mendatang"},
		{Date: previous.From, AmountMinor: 100_000, Note: "Awal periode lalu"},
		{Date: older.From, AmountMinor: 200_000, Note: "Periode sebelumnya"},
	} {
		tx.Kind, tx.WalletID, tx.WalletCur, tx.Category = "expense", wallet, "IDR", "Belanja"
		if _, err := s.CreateTx(ctx, f.ID, tx, userID); err != nil {
			t.Fatal(err)
		}
	}
	if err := s.EnsureCategory(ctx, f.ID, "income", "Jualan"); err != nil {
		t.Fatal(err)
	}
	for i := range 8 {
		if _, err := s.CreateTx(ctx, f.ID, Tx{Kind: "income", Category: "Jualan", Date: older.From, WalletID: wallet, WalletCur: "IDR", AmountMinor: 100, Note: fmt.Sprintf("Jualan %d", i)}, userID); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := s.SaveSubscription(ctx, f.ID, Subscription{Name: "Domain", WalletID: wallet, Category: "Belanja", AmountMinor: 10_000_000, NextDate: pgtype.Date{Time: today, Valid: true}, IntervalMonths: 12, Active: true}); err != nil {
		t.Fatal(err)
	}
	gold, err := s.CreateInvestment(ctx, f.ID, Investment{Kind: "gold", Name: "Antam", Varian: "10 gram", Currency: "IDR"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateTx(ctx, f.ID, Tx{Kind: "invest_buy", Date: older.From, WalletID: wallet, WalletCur: "IDR", AmountMinor: 100, InvestmentID: gold, QtyE8: qtyScale}, userID); err != nil {
		t.Fatal(err)
	}
	if buys, err := s.Transactions(ctx, f.ID, TxFilter{Kinds: []string{"invest_buy"}}); err != nil || len(buys) != 1 || buys[0].InvestmentName != "Antam 10 gram" {
		t.Errorf("nama investasi di transaksi = %+v, %v", buys, err)
	}
	get := func(h http.HandlerFunc, path string) string {
		t.Helper()
		r := httptest.NewRequest(http.MethodGet, path, nil)
		w := httptest.NewRecorder()
		h(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, u)))
		if w.Code != http.StatusOK {
			t.Fatalf("%s: %d", path, w.Code)
		}
		return w.Body.String()
	}

	home := get(app.dashboard, "/")
	if !strings.Contains(home, "Belanja hari ini") || strings.Contains(home, "Cicilan mendatang") {
		t.Error("transaksi terbaru harus berhenti di hari ini")
	}
	if !strings.Contains(home, periodTitle(current)) {
		t.Errorf("Beranda tidak menyebut periodenya: %s", periodTitle(current))
	}
	if n := strings.Count(home, `href="/transaksi/`) - strings.Count(home, `href="/transaksi/baru`); n != 8 {
		t.Errorf("Beranda memuat %d transaksi terbaru, mau 8", n)
	}
	// Rp3.000,20 dikurangi Rp1.000: sennya tidak ditampilkan.
	if !strings.Contains(home, ">Rp2.000 lebih tinggi dibanding") {
		t.Error("pembanding pengeluaran tidak dibulatkan ke rupiah")
	}
	if !strings.Contains(home, "Saldo dikurangi kredit") || !strings.Contains(home, "Belum ada batas anggaran") || strings.Contains(home, "hero-budget") {
		t.Error("tanpa anggaran, Beranda harus menampilkan saldo tanpa meteran")
	}
	if _, err := pool.Exec(ctx, `UPDATE categories SET budget_minor=1000000 WHERE family_id=$1 AND kind='expense' AND name='Belanja'`, f.ID); err != nil {
		t.Fatal(err)
	}
	if budgeted := get(app.dashboard, "/"); !strings.Contains(budgeted, "hero-budget") || !strings.Contains(budgeted, "Saldo dikurangi kredit") || strings.Contains(budgeted, "Belum ada batas anggaran") {
		t.Error("dengan anggaran, Beranda harus menampilkan meteran dan saldo")
	}
	if list := get(app.txList, "/transaksi"); !strings.Contains(list, topAdd) {
		t.Error("tombol catat hilang dari halaman Transaksi")
	}

	days := daysUntil(today, current.From) + 1
	running := get(app.report, "/laporan")
	if want := fmt.Sprintf("lebih tinggi dibanding %d hari awal periode lalu", min(days, daysUntil(previous.To, previous.From))); !strings.Contains(running, want) {
		t.Errorf("periode berjalan harus dibandingkan per hari yang sama: tidak memuat %q", want)
	}
	if strings.Contains(running, "% dibanding") {
		t.Error("periode berjalan tidak boleh dibandingkan dengan satu periode penuh")
	}
	ended := get(app.report, "/laporan?periode="+previous.Nilai)
	if want := "Turun 50% dibanding " + periodTitle(older); !strings.Contains(ended, want) {
		t.Errorf("periode selesai tidak memuat %q", want)
	}
	if !strings.Contains(ended, `<option value="`+previous.Nilai+`" selected>`+periodTitle(previous)) {
		t.Error("pilihan periode laporan tidak menandai periode yang dibuka")
	}
	if future := get(app.report, "/laporan?periode="+current.Next); strings.Contains(future, "dibanding") {
		t.Error("periode yang belum mulai tidak punya pembanding")
	}
	if budget := get(app.budgetList, "/anggaran"); !strings.Contains(budget, `<option value="`+current.Nilai+`" selected>`) {
		t.Error("halaman anggaran tidak punya pilihan periode")
	}
	// Rp100.000 per tahun = Rp8.333,33 per bulan; sennya tidak ditampilkan.
	if subs := get(app.subscriptionList, "/subscription"); !strings.Contains(subs, ">Rp8.333<") {
		t.Error("rata-rata langganan tidak dibulatkan ke rupiah")
	}
}
