package main

import (
	"bytes"
	"context"
	"fmt"
	"mime/multipart"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

func transactionFormPost(t *testing.T, path string, values url.Values) *http.Request {
	t.Helper()
	var body bytes.Buffer
	writer := multipart.NewWriter(&body)
	for key, entries := range values {
		for _, value := range entries {
			if err := writer.WriteField(key, value); err != nil {
				t.Fatal(err)
			}
		}
	}
	if err := writer.Close(); err != nil {
		t.Fatal(err)
	}
	r := httptest.NewRequest(http.MethodPost, path, &body)
	r.Header.Set("Content-Type", writer.FormDataContentType())
	return r
}

func TestTransactionFormsAndWalletlessDebtEdits(t *testing.T) {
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
	uid := fmt.Sprintf("tx-form-%d", time.Now().UnixNano())
	userID, err := s.CreateFirebaseUser(ctx, uid, uid+"@example.test", "Tester")
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID)
	f, err := s.CreateFamilyForUser(ctx, userID, "Form Test", newSignupCode())
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Exec(ctx, `DELETE FROM families WHERE id=$1`, f.ID)
	u, err := s.FirebaseUser(ctx, uid)
	if err != nil {
		t.Fatal(err)
	}
	partyID, err := s.EnsureParty(ctx, f.ID, "Pihak Test")
	if err != nil {
		t.Fatal(err)
	}
	app := &App{store: s, pages: parsePages(), loc: time.UTC, base: "IDR", rateSrc: &rateSource{}}
	request := func(method, path string, id int64, values url.Values) *http.Request {
		r := httptest.NewRequest(method, path, nil)
		if method == http.MethodPost {
			r = transactionFormPost(t, path, values)
		}
		if id != 0 {
			r.SetPathValue("id", strconv.FormatInt(id, 10))
		}
		return r.WithContext(context.WithValue(r.Context(), ctxKey{}, u))
	}
	for kind := range kindHutangPiutang {
		for _, currency := range []string{"IDR", "USD"} {
			t.Run(kind+"_"+currency, func(t *testing.T) {
				id, err := s.CreateTx(ctx, f.ID, Tx{Kind: kind, Date: s.today(), WalletCur: currency, AmountMinor: 100, PartyID: partyID}, u.ID)
				if err != nil {
					t.Fatal(err)
				}
				defer s.DeleteTx(ctx, f.ID, id)
				path := "/transaksi/" + strconv.FormatInt(id, 10) + "/ubah"
				w := httptest.NewRecorder()
				app.txForm(w, request(http.MethodGet, path, id, nil))
				if w.Code != http.StatusOK || !strings.Contains(w.Body.String(), `data-name="Tanpa dompet"`) || !strings.Contains(w.Body.String(), `selected>`+currency+` —`) {
					t.Fatalf("form without any wallets: status %d, body %s", w.Code, w.Body.String())
				}
				values := url.Values{"tanggal": {s.today().Format(formatTanggal)}, "dompet": {""}, "mata_uang": {currency}, "nominal": {"2,50"}, "catatan": {"Diperbarui"}, "party_id": {"999999"}}
				for _, invalid := range []struct{ field, value, message string }{
					{"mata_uang", "", "Pilih mata uang"},
					{"mata_uang", "XYZ", "Pilih mata uang"},
					{"dompet", "rusak", "Dompet tidak valid"},
					{"dompet", "-1", "Dompet tidak valid"},
					{"nominal", "0", "Nominal harus lebih dari nol"},
				} {
					previous := values.Get(invalid.field)
					values.Set(invalid.field, invalid.value)
					w = httptest.NewRecorder()
					app.txUpdate(w, request(http.MethodPost, path, id, values))
					if w.Code != http.StatusUnprocessableEntity || !strings.Contains(w.Body.String(), invalid.message) {
						t.Fatalf("invalid %s: status %d, body %s", invalid.field, w.Code, w.Body.String())
					}
					values.Set(invalid.field, previous)
				}
				w = httptest.NewRecorder()
				app.txUpdate(w, request(http.MethodPost, path, id, values))
				if w.Code != http.StatusSeeOther {
					t.Fatalf("edit without wallet: status %d, body %s", w.Code, w.Body.String())
				}
				updated, err := s.Transaction(ctx, f.ID, id)
				if err != nil || updated.HasWallet() || updated.WalletCur != currency || updated.AmountMinor != 250 || updated.PartyID != partyID || updated.Kind != kind || updated.Category != "" || updated.Note != "Diperbarui" {
					t.Fatalf("updated walletless transaction: %+v, %v", updated, err)
				}
			})
		}
	}
	for _, kind := range []string{"expense", "income", "transfer"} {
		values := url.Values{"tanggal": {s.today().Format(formatTanggal)}, "dompet": {""}, "mata_uang": {"IDR"}, "nominal": {"2,50"}}
		if _, _, err := app.readTx(request(http.MethodPost, "/transaksi/baru", 0, values), kind); err == nil || err.Error() != "Dompet tidak valid." {
			t.Errorf("%s tanpa dompet: %v", kind, err)
		}
	}
	t.Run("first_wallet_returns_to_entry", func(t *testing.T) {
		w := httptest.NewRecorder()
		app.txForm(w, request(http.MethodGet, "/transaksi/baru?jenis=income", 0, nil))
		dest := w.Header().Get("Location")
		if w.Code != http.StatusSeeOther || !strings.HasPrefix(dest, "/dompet/baru?kembali=") {
			t.Fatalf("first entry redirect: %d %s", w.Code, dest)
		}
		w = httptest.NewRecorder()
		app.walletCreate(w, request(http.MethodPost, dest, 0, url.Values{"jenis": {"cash"}, "nama": {"Pertama"}, "mata_uang": {"IDR"}, "saldo_awal": {"0"}}))
		if w.Code != http.StatusSeeOther || w.Header().Get("Location") != "/transaksi/baru?jenis=income" {
			t.Fatalf("wallet return: %d %s", w.Code, w.Body.String())
		}
	})
	fromID, err := s.CreateWallet(ctx, f.ID, Wallet{Name: "Sumber", Type: "cash", Currency: "IDR", InitialMinor: 1_000_000})
	if err != nil {
		t.Fatal(err)
	}
	toID, err := s.CreateWallet(ctx, f.ID, Wallet{Name: "Tujuan", Type: "cash", Currency: "USD"})
	if err != nil {
		t.Fatal(err)
	}
	t.Run("primary_wallet_and_sheet", func(t *testing.T) {
		primary, err := s.CreateWallet(ctx, f.ID, Wallet{Name: "Utama", Type: "ewallet", Currency: "IDR", InitialMinor: 1_000_000, IsPrimary: true})
		if err != nil {
			t.Fatal(err)
		}
		w := httptest.NewRecorder()
		app.txForm(w, request(http.MethodGet, "/transaksi/baru?sheet=1&kembali=%2Fanggaran", 0, nil))
		for _, want := range []string{fmt.Sprintf(`value="%d" data-name="Utama"`, primary), `&amp;sheet=1`, `kembali=%2Fanggaran`} {
			if !strings.Contains(w.Body.String(), want) {
				t.Errorf("missing %s", want)
			}
		}
		if strings.Contains(w.Body.String(), `target="_top"`) {
			t.Error("validation must stay in the sheet")
		}
		w = httptest.NewRecorder()
		app.txForm(w, request(http.MethodGet, "/transaksi/baru?jenis=transfer&ke="+strconv.FormatInt(primary, 10), 0, nil))
		if !strings.Contains(w.Body.String(), `data-symbol="Rp" selected>Utama`) {
			t.Error("payment destination was replaced")
		}
	})
	for kind := range kindHutangPiutang {
		t.Run("change_wallet_"+kind, func(t *testing.T) {
			before, err := s.Wallet(ctx, f.ID, fromID)
			if err != nil {
				t.Fatal(err)
			}
			id, err := s.CreateTx(ctx, f.ID, Tx{Kind: kind, Date: s.today(), WalletID: fromID, WalletCur: "IDR", AmountMinor: 100, PartyID: partyID}, u.ID)
			if err != nil {
				t.Fatal(err)
			}
			defer s.DeleteTx(ctx, f.ID, id)
			path := "/transaksi/" + strconv.FormatInt(id, 10) + "/ubah"
			values := url.Values{"tanggal": {s.today().Format(formatTanggal)}, "dompet": {""}, "mata_uang": {"USD"}, "nominal": {"2,50"}}
			for _, walletID := range []int64{0, fromID} {
				values.Set("dompet", strconv.FormatInt(walletID, 10))
				w := httptest.NewRecorder()
				app.txUpdate(w, request(http.MethodPost, path, id, values))
				if w.Code != http.StatusSeeOther {
					t.Fatalf("change wallet to %d: status %d, body %s", walletID, w.Code, w.Body.String())
				}
				updated, err := s.Transaction(ctx, f.ID, id)
				currency, balance := "USD", before.BalanceMinor
				if walletID != 0 {
					currency = "IDR"
					if kindMenambahSaldo[kind] {
						balance += 250
					} else {
						balance -= 250
					}
				}
				if err != nil || updated.WalletID != walletID || updated.WalletCur != currency || updated.AmountMinor != 250 || updated.PartyID != partyID {
					t.Fatalf("changed wallet transaction: %+v, %v", updated, err)
				}
				wallet, err := s.Wallet(ctx, f.ID, fromID)
				if err != nil || wallet.BalanceMinor != balance {
					t.Fatalf("changed wallet balance: %+v, want %d, %v", wallet, balance, err)
				}
			}
		})
	}
	t.Run("transfer", func(t *testing.T) {
		path := "/transaksi/baru?jenis=transfer&ke=" + strconv.FormatInt(toID, 10) + "&nominal=100"
		w := httptest.NewRecorder()
		app.txForm(w, request(http.MethodGet, path, 0, nil))
		if w.Code != http.StatusOK {
			t.Fatalf("transfer form: status %d, body %s", w.Code, w.Body.String())
		}
		for _, marker := range []string{`aria-label="Jenis transaksi"`, `class="seg-opt on" href="/transaksi/baru?jenis=transfer"`, `name="nominal_keluar"`, `value="100"`, `data-live-amount`, `Simpan Transaksi`} {
			if !strings.Contains(w.Body.String(), marker) {
				t.Errorf("transfer form missing %s", marker)
			}
		}
		values := url.Values{"tanggal": {s.today().Format(formatTanggal)}, "dompet": {strconv.FormatInt(fromID, 10)}, "ke_dompet": {strconv.FormatInt(toID, 10)}, "nominal_keluar": {"500"}, "nominal_diterima": {""}, "biaya_admin": {"0"}}
		w = httptest.NewRecorder()
		app.txCreate(w, request(http.MethodPost, path, 0, values))
		if w.Code != http.StatusUnprocessableEntity || !strings.Contains(w.Body.String(), `aria-label="Jenis transaksi"`) {
			t.Fatalf("invalid transfer lost shared form: status %d, body %s", w.Code, w.Body.String())
		}
		values.Set("nominal_diterima", "0,03")
		w = httptest.NewRecorder()
		app.txCreate(w, request(http.MethodPost, path, 0, values))
		if w.Code != http.StatusSeeOther {
			t.Fatalf("save transfer: status %d, body %s", w.Code, w.Body.String())
		}
		redirect, _ := url.Parse(w.Header().Get("Location"))
		if redirect.Query().Get("tersimpan") == "" {
			t.Error("saved transfer has no confirmation")
		}
		transfers, err := s.Transactions(ctx, f.ID, TxFilter{Kinds: []string{"transfer"}})
		if err != nil || len(transfers) != 1 || transfers[0].WalletID != fromID || transfers[0].ToWalletID != toID || transfers[0].AmountMinor != 50_000 || transfers[0].AmountInMino != 3 {
			t.Fatalf("saved transfer: %+v, %v", transfers, err)
		}
	})
	t.Run("historical_transfer_rate", func(t *testing.T) {
		originalID, err := s.CreateTx(ctx, f.ID, Tx{Kind: "transfer", Date: s.today(), WalletID: fromID, ToWalletID: toID, AmountMinor: 50_000, AmountInMino: 3}, u.ID)
		if err != nil {
			t.Fatal(err)
		}
		defer s.DeleteTx(ctx, f.ID, originalID)
		id, err := s.CreateTx(ctx, f.ID, Tx{Kind: "transfer", Date: s.today(), WalletID: fromID, ToWalletID: toID, AmountMinor: 30_000, AmountInMino: 3}, u.ID)
		if err != nil {
			t.Fatal(err)
		}
		defer s.DeleteTx(ctx, f.ID, id)
		w := httptest.NewRecorder()
		app.txForm(w, request(http.MethodGet, "/transaksi/1/ubah", originalID, nil))
		if !strings.Contains(w.Body.String(), `value="16.666,67"`) {
			t.Error("editing a historical transfer must show its own rate, not the latest transfer rate")
		}
	})

	t.Run("transfer_error_keeps_wallet_choices", func(t *testing.T) {
		w := httptest.NewRecorder()
		values := url.Values{"tanggal": {s.today().Format(formatTanggal)}, "dompet": {strconv.FormatInt(fromID, 10)}, "ke_dompet": {strconv.FormatInt(fromID, 10)}, "nominal_keluar": {"10"}, "nominal_diterima": {"10"}}
		app.txCreate(w, request(http.MethodPost, "/transaksi/baru?jenis=transfer", 0, values))
		if w.Code != http.StatusUnprocessableEntity {
			t.Fatalf("status %d", w.Code)
		}
		if got := strings.Count(w.Body.String(), `data-symbol="Rp" selected>Sumber`); got != 2 {
			t.Fatalf("invalid selections were replaced: %d source options selected", got)
		}
	})

	t.Run("category_return", func(t *testing.T) {
		path := "/kategori/baru?kembali=" + url.QueryEscape("/transaksi/baru?jenis=expense")
		w := httptest.NewRecorder()
		app.categoryCreate(w, request(http.MethodPost, path, 0, url.Values{"jenis": {"expense"}, "nama": {"Kategori Uji"}}))
		dest, err := url.Parse(w.Header().Get("Location"))
		if err != nil || w.Code != http.StatusSeeOther || dest.Path != "/transaksi/baru" || dest.Query().Get("kategori") != "Kategori Uji" {
			t.Fatalf("category return: %d %s", w.Code, w.Header().Get("Location"))
		}
		w = httptest.NewRecorder()
		app.categoryCreate(w, request(http.MethodPost, "/kategori/baru?kembali=https://example.org", 0, url.Values{"jenis": {"expense"}, "nama": {"Kategori Lain"}}))
		if w.Header().Get("Location") != "/kategori" {
			t.Error("external category return accepted")
		}
	})
	t.Run("future_expense_moved_to_today", func(t *testing.T) {
		wallet, err := s.Wallet(ctx, f.ID, fromID)
		if err != nil {
			t.Fatal(err)
		}
		future := Tx{Kind: "expense", Date: s.today().AddDate(0, 0, 1), WalletID: fromID, WalletCur: "IDR", AmountMinor: wallet.BalanceMinor + 100, Category: "Belanja"}
		id, err := s.CreateTx(ctx, f.ID, future, u.ID)
		if err != nil {
			t.Fatal(err)
		}
		defer s.DeleteTx(ctx, f.ID, id)
		future.Date = s.today()
		if err := app.checkBalance(request(http.MethodPost, "/transaksi/1/ubah", id, nil), future, id); err == nil {
			t.Error("future expense was incorrectly added back to today's balance")
		}
		future.AmountMinor = wallet.BalanceMinor
		if err := app.checkBalance(request(http.MethodPost, "/transaksi/1/ubah", id, nil), future, id); err != nil {
			t.Errorf("valid expense rejected: %v", err)
		}
	})
	t.Run("installment_credit_limit", func(t *testing.T) {
		creditID, err := s.CreateWallet(ctx, f.ID, Wallet{Name: "Kredit Audit", Type: "credit", Currency: "IDR", LimitMinor: 60_000})
		if err != nil {
			t.Fatal(err)
		}
		values := url.Values{"tanggal": {s.today().Format(formatTanggal)}, "dompet": {strconv.FormatInt(creditID, 10)}, "kategori": {"Belanja"}, "nominal": {"1.200"}, "mode": {"cicil"}, "cicilan": {"3"}}
		for _, date := range []time.Time{s.today(), s.today().AddDate(0, 1, 0)} {
			values.Set("tanggal", date.Format(formatTanggal))
			w := httptest.NewRecorder()
			app.txCreate(w, request(http.MethodPost, "/transaksi/baru?jenis=expense", 0, values))
			if w.Code != http.StatusUnprocessableEntity {
				t.Errorf("full installment price must fit limit: %d", w.Code)
			}
			items, err := s.Transactions(ctx, f.ID, TxFilter{WalletID: creditID})
			if err != nil {
				t.Fatal(err)
			}
			if len(items) != 0 {
				t.Fatal("rejected installment changed the ledger")
			}
		}
		values.Set("nominal", "600")
		values.Set("tanggal", s.today().Format(formatTanggal))
		w := httptest.NewRecorder()
		app.txCreate(w, request(http.MethodPost, "/transaksi/baru?jenis=expense", 0, values))
		if w.Code != http.StatusSeeOther {
			t.Fatalf("valid installment: %d %s", w.Code, w.Body.String())
		}
		items, err := s.Transactions(ctx, f.ID, TxFilter{WalletID: creditID})
		if err != nil {
			t.Fatal(err)
		}
		for _, item := range items {
			if item.SeriesSeq == 2 {
				values.Set("tanggal", s.today().Format(formatTanggal))
				values.Set("nominal", "200")
				values.Set("mode", "")
				w = httptest.NewRecorder()
				app.txUpdate(w, request(http.MethodPost, "/transaksi/1/ubah", item.ID, values))
				if w.Code != http.StatusSeeOther {
					t.Errorf("moving existing installment must not reserve it twice: %d", w.Code)
				}
			} else if item.SeriesSeq == 3 {
				values.Set("tanggal", item.Date.Format(formatTanggal))
				for _, change := range []struct {
					amount string
					status int
				}{{"201", http.StatusUnprocessableEntity}, {"199", http.StatusSeeOther}} {
					values.Set("nominal", change.amount)
					w = httptest.NewRecorder()
					app.txUpdate(w, request(http.MethodPost, "/transaksi/1/ubah", item.ID, values))
					if w.Code != change.status {
						t.Errorf("future installment %s: %d, want %d", change.amount, w.Code, change.status)
					}
				}
			}
		}
	})

	t.Run("subscription_payment_checks_balance", func(t *testing.T) {
		wallet, err := s.Wallet(ctx, f.ID, fromID)
		if err != nil {
			t.Fatal(err)
		}
		before, err := s.Transactions(ctx, f.ID, TxFilter{})
		if err != nil {
			t.Fatal(err)
		}
		id, err := s.SaveSubscription(ctx, f.ID, Subscription{Name: "Saldo Audit", WalletID: fromID, Category: "Belanja", AmountMinor: wallet.BalanceMinor + 100, NextDate: pgtype.Date{Time: s.today(), Valid: true}, IntervalMonths: 1, Active: true})
		if err != nil {
			t.Fatal(err)
		}
		defer s.DeleteSubscription(ctx, f.ID, id)
		w := httptest.NewRecorder()
		app.subscriptionPay(w, request(http.MethodPost, "/subscription/1/bayar", id, nil))
		if w.Code != http.StatusUnprocessableEntity || !strings.Contains(w.Body.String(), "tidak cukup") {
			t.Errorf("expected recoverable insufficient funds error: %d", w.Code)
		}
		after, err := s.Transactions(ctx, f.ID, TxFilter{})
		if err != nil {
			t.Fatal(err)
		}
		if len(after) != len(before) {
			t.Error("failed subscription payment changed the ledger")
		}
		items, err := s.Subscriptions(ctx, f.ID, false)
		if err != nil {
			t.Fatal(err)
		}
		for _, v := range items {
			if v.ID == id && !hari(v.NextDate.Time).Equal(hari(s.today())) {
				t.Error("failed payment advanced next due date")
			}
		}
	})

	if python := os.Getenv("UX_BROWSER_PYTHON"); python != "" {
		if _, err := pool.Exec(ctx, `UPDATE users SET email_verified_at=now() WHERE id=$1`, userID); err != nil {
			t.Fatal(err)
		}
		token := newSignupCode()
		if err := s.CreateSession(ctx, token, userID, time.Now().Add(time.Hour)); err != nil {
			t.Fatal(err)
		}
		defer s.DeleteSession(ctx, token)
		server := httptest.NewServer(app.routes())
		defer server.Close()
		cmd := exec.Command(python, "scripts/ux_flow_test.py", server.URL, token)
		if output, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("browser flows: %v\n%s", err, output)
		} else {
			t.Log(string(output))
		}
	}
}
