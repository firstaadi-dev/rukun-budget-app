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
// tanggal di Beranda, pembanding di Laporan, kelebihan anggaran, dan pembulatan.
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
	if _, err := s.SaveSubscription(ctx, f.ID, Subscription{Name: "Domain", WalletID: wallet, Category: "Belanja", AmountMinor: 10_000_000, NextDate: pgtype.Date{Time: today, Valid: true}, IntervalMonths: 12, Active: true}); err != nil {
		t.Fatal(err)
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

	days := daysUntil(today, current.From) + 1
	running := get(app.report, "/laporan")
	if want := fmt.Sprintf("lebih tinggi dibanding %d hari awal periode lalu", min(days, daysUntil(previous.To, previous.From))); !strings.Contains(running, want) {
		t.Errorf("periode berjalan harus dibandingkan per hari yang sama: tidak memuat %q", want)
	}
	if strings.Contains(running, "% dibanding") {
		t.Error("periode berjalan tidak boleh dibandingkan dengan satu periode penuh")
	}
	if want := ">" + FormatAverage((300_020+int64(days)/2)/int64(days), "IDR") + " / hari<"; !strings.Contains(running, want) {
		t.Errorf("rata-rata harian tidak dibulatkan ke rupiah: tidak memuat %q", want)
	}
	if ended := get(app.report, "/laporan?periode="+previous.Nilai); !strings.Contains(ended, "Pengeluaran turun 50.0% dibanding "+older.Label+".") {
		t.Error("periode selesai harus dibandingkan dengan periode penuh sebelumnya")
	}
	if future := get(app.report, "/laporan?periode="+current.Next); strings.Contains(future, "dibanding") {
		t.Error("periode yang belum mulai tidak punya pembanding")
	}
	// Rp100.000 per tahun = Rp8.333,33 per bulan; sennya tidak ditampilkan.
	if subs := get(app.subscriptionList, "/subscription"); !strings.Contains(subs, ">Rp8.333 <") {
		t.Error("rata-rata langganan tidak dibulatkan ke rupiah")
	}

	for _, c := range []struct {
		limit             int64
		home, budget, not string
	}{
		{200_020, "Lewat batas pada pos yang dianggarkan</span><strong class=\"period-remaining\" data-privacy-amount>Rp1.000<", "Lewat: <strong>Rp1.000<", "Rp0<"},
		{400_020, "Sisa pada pos yang dianggarkan</span><strong class=\"period-remaining\" data-privacy-amount>Rp1.000<", "Sisa: <strong>Rp1.000<", "Lewat:"},
	} {
		if _, err := pool.Exec(ctx, `UPDATE categories SET budget_minor=$2 WHERE family_id=$1 AND kind='expense' AND name='Belanja'`, f.ID, c.limit); err != nil {
			t.Fatal(err)
		}
		if got := get(app.dashboard, "/"); !strings.Contains(got, c.home) {
			t.Errorf("batas %d: Beranda tidak memuat %q", c.limit, c.home)
		}
		got := get(app.budgetList, "/anggaran")
		if !strings.Contains(got, c.budget) || strings.Contains(got, "Sisa <strong>Rp0<") || strings.Contains(got, c.not) {
			t.Errorf("batas %d: Anggaran harus memuat %q tanpa %q", c.limit, c.budget, c.not)
		}
	}
}
