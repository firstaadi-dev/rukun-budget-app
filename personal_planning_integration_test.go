package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"github.com/jackc/pgx/v5/pgxpool"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"strings"
	"testing"
	"time"
)

func TestPersonalPlanningFlows(t *testing.T) {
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
	if err = migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	s := &Store{db: pool, loc: time.UTC}
	app := &App{store: s, pages: parsePages(), loc: time.UTC, base: "IDR", rateSrc: newRateSource(""), hargaSrc: newHargaSource("", ""), nabSrc: newNABSource("")}
	suffix := fmt.Sprint(time.Now().UnixNano())
	makeUser := func(name string) (User, string) {
		uid := name + suffix
		id, err := s.CreateFirebaseUser(ctx, uid, uid+"@example.test", name)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, id) })
		if err := s.MarkFirebaseEmailVerified(ctx, uid); err != nil {
			t.Fatal(err)
		}
		token := newToken()
		if err := s.CreateSession(ctx, token, id, time.Now().Add(time.Hour)); err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { s.DeleteSession(ctx, token) })
		user, err := s.SessionUser(ctx, token)
		if err != nil || !user.IsPersonal {
			t.Fatalf("personal setup: %+v %v", user, err)
		}
		return user, token
	}
	alice, aliceToken := makeUser("Alice")
	bob, bobToken := makeUser("Bob")
	private, err := s.CreateWallet(ctx, alice.FamilyID, Wallet{Name: "Rekening pribadi", Type: "bank", Currency: "IDR", InitialMinor: 100_000, IsPrimary: true})
	if err != nil {
		t.Fatal(err)
	}
	foreign, err := s.CreateWallet(ctx, bob.FamilyID, Wallet{Name: "Dompet Bob", Type: "cash", Currency: "IDR", InitialMinor: 200_000})
	if err != nil {
		t.Fatal(err)
	}
	credit, err := s.CreateWallet(ctx, alice.FamilyID, Wallet{Name: "Kartu pribadi", Type: "credit", Currency: "IDR", LimitMinor: 100_000})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.SaveGoal(ctx, alice.FamilyID, Goal{Name: "Laptop", TargetMinor: 300_000}); err != nil {
		t.Fatal(err)
	}
	for _, amount := range []int64{50_000, 40_000} {
		if err := s.AllocateGoal(ctx, alice.FamilyID, private, amount); err != nil {
			t.Fatal(err)
		}
	}
	allocations, err := s.GoalAllocations(ctx, alice.FamilyID)
	if err != nil || len(allocations) != 1 || allocations[private] != 40_000 {
		t.Fatalf("allocation replaces, not doubles: %v %v", allocations, err)
	}
	for _, bad := range []struct{ wallet, amount int64 }{{private, -1}, {private, 100_001}, {foreign, 1}, {credit, 1}} {
		if err := s.AllocateGoal(ctx, alice.FamilyID, bad.wallet, bad.amount); err == nil {
			t.Errorf("invalid allocation accepted: %+v", bad)
		}
	}
	wallet, err := s.Wallet(ctx, alice.FamilyID, private)
	if err != nil || wallet.BalanceMinor != 100_000 {
		t.Fatal("allocation changed wallet money")
	}
	txID, err := s.CreateTx(ctx, alice.FamilyID, Tx{Kind: "expense", Date: s.today(), WalletID: private, WalletCur: "IDR", AmountMinor: 80_000, Category: "Belanja", RecorderID: alice.ID}, alice.ID)
	if err != nil {
		t.Fatal(err)
	}
	req := httptest.NewRequest(http.MethodGet, "/tujuan", nil).WithContext(context.WithValue(ctx, ctxKey{}, alice))
	w := httptest.NewRecorder()
	app.goalPage(w, req)
	if w.Code != 200 || !strings.Contains(w.Body.String(), "Rp200") || !strings.Contains(w.Body.String(), "Saldo kini lebih kecil") {
		t.Fatalf("underfunded target must use available balance: %d %s", w.Code, w.Body.String())
	}
	if _, err := s.Goal(ctx, bob.FamilyID); !errors.Is(err, ErrNotFound) {
		t.Error("private goal leaked to another user")
	}
	if err := s.DeleteTx(ctx, alice.FamilyID, txID); err != nil {
		t.Fatal(err)
	}
	shared, err := s.CreateFamilyForUser(ctx, alice.ID, "Rumah Uji", newSignupCode())
	if err != nil {
		t.Fatal(err)
	}
	t.Cleanup(func() { pool.Exec(ctx, `DELETE FROM families WHERE id=$1`, shared.ID) })
	if err := s.JoinFamily(ctx, bob.ID, shared.SignupCode, "Bob rumah"); err != nil {
		t.Fatal(err)
	}
	sharedWallet, err := s.CreateWallet(ctx, shared.ID, Wallet{Name: "Rekening bersama", Type: "bank", Currency: "IDR", InitialMinor: 300_000, IsPrimary: true})
	if err != nil {
		t.Fatal(err)
	}
	aliasTxID, err := s.CreateTx(ctx, shared.ID, Tx{Kind: "expense", Date: s.today(), WalletID: sharedWallet, WalletCur: "IDR", AmountMinor: 100, Category: "Belanja", RecorderID: bob.ID}, bob.ID)
	if err != nil {
		t.Fatal(err)
	}
	aliasTx, err := s.Transaction(ctx, shared.ID, aliasTxID)
	if err != nil || aliasTx.CreatedBy != "Bob rumah" || aliasTx.EnteredBy != "Bob rumah" {
		t.Fatalf("transaction must use shared display name: %+v, %v", aliasTx, err)
	}
	if err := s.DeleteTx(ctx, shared.ID, aliasTxID); err != nil {
		t.Fatal(err)
	}
	if python := os.Getenv("UX_BROWSER_PYTHON"); python != "" {
		server := httptest.NewServer(app.routes())
		defer server.Close()
		fixture, _ := json.Marshal(map[string]any{"aliceToken": aliceToken, "bobToken": bobToken, "privateID": alice.FamilyID, "bobPrivateID": bob.FamilyID, "sharedID": shared.ID, "privateWallet": private, "sharedWallet": sharedWallet, "bobWallet": foreign})
		output, err := exec.Command(python, "scripts/personal_flow_test.py", server.URL, string(fixture)).CombinedOutput()
		if err != nil {
			t.Fatalf("personal browser: %v\n%s", err, output)
		}
		t.Log(string(output))
	}
}
