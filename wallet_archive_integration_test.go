package main

import (
	"context"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestArchiveWallet(t *testing.T) {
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
	uid := fmt.Sprintf("archive-%d", time.Now().UnixNano())
	userID, err := s.CreateFirebaseUser(ctx, uid, uid+"@example.test", "Tester")
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, userID)
	f, err := s.CreateFamilyForUser(ctx, userID, "Archive Test", newSignupCode())
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Exec(ctx, `DELETE FROM families WHERE id=$1`, f.ID)

	wid, err := s.CreateWallet(ctx, f.ID, Wallet{Name: "Lama", Type: "cash", Currency: "IDR", InitialMinor: 5000, IsPrimary: true})
	if err != nil {
		t.Fatal(err)
	}
	if err := s.ArchiveWallet(ctx, f.ID, wid); err == nil {
		t.Fatal("dompet bersaldo tidak boleh dinonaktifkan")
	}
	if err := s.EnsureCategory(ctx, f.ID, "expense", "Makan"); err != nil {
		t.Fatal(err)
	}
	spend := Tx{Kind: "expense", Date: s.today(), WalletID: wid, WalletCur: "IDR", AmountMinor: 5000, Category: "Makan"}
	txID, err := s.CreateTx(ctx, f.ID, spend, userID)
	if err != nil {
		t.Fatal(err)
	}
	future := spend
	future.Date = s.today().AddDate(0, 0, 3)
	futureID, err := s.CreateTx(ctx, f.ID, future, userID)
	if err != nil {
		t.Fatal(err)
	}
	if err := s.ArchiveWallet(ctx, f.ID, wid); err == nil {
		t.Fatal("dompet dengan transaksi terjadwal tidak boleh dinonaktifkan")
	}
	if _, err := pool.Exec(ctx, `DELETE FROM transactions WHERE id=$1`, futureID); err != nil {
		t.Fatal(err)
	}
	if err := s.ArchiveWallet(ctx, f.ID, wid); err != nil {
		t.Fatal(err)
	}

	active, _ := s.Wallets(ctx, f.ID)
	archived, _ := s.ArchivedWallets(ctx, f.ID)
	if len(active) != 0 || len(archived) != 1 || archived[0].IsPrimary {
		t.Fatalf("active=%v archived=%v", active, archived)
	}
	if _, err := s.Transaction(ctx, f.ID, txID); err != nil {
		t.Fatalf("riwayat harus tetap ada: %v", err)
	}
	if _, err := s.CreateTx(ctx, f.ID, spend, userID); err == nil {
		t.Fatal("transaksi baru di dompet nonaktif harus ditolak")
	}
	if _, err := pool.Exec(ctx, `UPDATE transactions SET note='ubah' WHERE id=$1`, txID); err != nil {
		t.Fatalf("transaksi lama tetap boleh diubah: %v", err)
	}

	if err := s.UnarchiveWallet(ctx, f.ID, wid); err != nil {
		t.Fatal(err)
	}
	if _, err := s.CreateTx(ctx, f.ID, spend, userID); err != nil {
		t.Fatalf("setelah diaktifkan lagi: %v", err)
	}
}
