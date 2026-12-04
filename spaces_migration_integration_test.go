package main

import (
	"context"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path"
	"sort"
	"strconv"
	"strings"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/jackc/pgx/v5/pgxpool"
)

func TestSpacesMigrationPreservesLegacyLedger(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	ctx := context.Background()
	admin, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer admin.Close()
	schema := fmt.Sprintf("spaces_migration_%d", time.Now().UnixNano())
	if _, err := admin.Exec(ctx, "CREATE SCHEMA "+schema); err != nil {
		t.Fatal(err)
	}
	defer admin.Exec(context.Background(), "DROP SCHEMA "+schema+" CASCADE")
	config, err := pgxpool.ParseConfig(dsn)
	if err != nil {
		t.Fatal(err)
	}
	config.ConnConfig.RuntimeParams["search_path"] = schema
	pool, err := pgxpool.NewWithConfig(ctx, config)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()

	files, err := fs.Glob(migrationFS, "migrations/*.sql")
	if err != nil {
		t.Fatal(err)
	}
	sort.Strings(files)
	applied := map[int]bool{}
	apply := func(maxVersion int) {
		t.Helper()
		for _, name := range files {
			base := strings.TrimSuffix(path.Base(name), ".sql")
			version, err := strconv.Atoi(base[:3])
			if err != nil {
				t.Fatal(err)
			}
			if version > maxVersion || applied[version] {
				continue
			}
			body, err := migrationFS.ReadFile(name)
			if err != nil {
				t.Fatal(err)
			}
			tx, err := pool.Begin(ctx)
			if err != nil {
				t.Fatal(err)
			}
			if _, err := tx.Exec(ctx, string(body)); err != nil {
				tx.Rollback(ctx)
				t.Fatalf("migration %s: %v", base, err)
			}
			if err := tx.Commit(ctx); err != nil {
				t.Fatalf("commit %s: %v", base, err)
			}
			applied[version] = true
		}
	}
	apply(21)

	var familyID int64
	if err := pool.QueryRow(ctx, `SELECT id FROM families ORDER BY id LIMIT 1`).Scan(&familyID); err != nil {
		t.Fatal(err)
	}
	uid := fmt.Sprintf("legacy-%d", time.Now().UnixNano())
	var userID int64
	if err := pool.QueryRow(ctx, `INSERT INTO users(name,email,firebase_uid,email_verified_at,family_id) VALUES($1,$2,$3,now(),$4) RETURNING id`, "Legacy User", uid+"@example.test", uid, familyID).Scan(&userID); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `UPDATE families SET billing_owner_user_id=NULL WHERE id=$1`, familyID); err != nil {
		t.Fatal(err)
	}
	var walletID int64
	if err := pool.QueryRow(ctx, `INSERT INTO wallets(family_id,name,type,currency,initial_balance_minor) VALUES($1,'Legacy wallet','cash','IDR',50000) RETURNING id`, familyID).Scan(&walletID); err != nil {
		t.Fatal(err)
	}
	var transactionID int64
	if err := pool.QueryRow(ctx, `INSERT INTO transactions(family_id,kind,occurred_on,wallet_id,amount_minor,category,created_by,recorder_id) VALUES($1,'expense',CURRENT_DATE,$2,1200,'Belanja',$3,$3) RETURNING id`, familyID, walletID, userID).Scan(&transactionID); err != nil {
		t.Fatal(err)
	}
	legacyToken := "legacy-session-token"
	if _, err := pool.Exec(ctx, `INSERT INTO sessions(token,user_id,expires_at) VALUES($1,$2,now()+interval '1 hour')`, legacyToken, userID); err != nil {
		t.Fatal(err)
	}

	apply(999) // 022 ke atas: store di bawah memakai skema terbaru
	var memberID int64
	var displayName string
	if err := pool.QueryRow(ctx, `SELECT user_id,display_name FROM user_spaces WHERE user_id=$1 AND family_id=$2 AND disabled_at IS NULL`, userID, familyID).Scan(&memberID, &displayName); err != nil {
		t.Fatal(err)
	}
	if memberID != userID || displayName != "Legacy User" {
		t.Fatalf("legacy membership: user=%d name=%q", memberID, displayName)
	}
	var owner pgtype.Int8
	if err := pool.QueryRow(ctx, `SELECT billing_owner_user_id FROM families WHERE id=$1`, familyID).Scan(&owner); err != nil || !owner.Valid || owner.Int64 != userID {
		t.Fatalf("NULL legacy owner was not backfilled: %+v, %v", owner, err)
	}
	var activeFamily int64
	if err := pool.QueryRow(ctx, `SELECT active_family_id FROM sessions WHERE token=$1`, legacyToken).Scan(&activeFamily); err != nil || activeFamily != familyID {
		t.Fatalf("legacy session scope: %d, %v", activeFamily, err)
	}
	var foundWallet, foundTransaction int64
	if err := pool.QueryRow(ctx, `SELECT id FROM wallets WHERE id=$1 AND family_id=$2`, walletID, familyID).Scan(&foundWallet); err != nil {
		t.Fatal(err)
	}
	var creator, recorder int64
	if err := pool.QueryRow(ctx, `SELECT id,created_by,recorder_id FROM transactions WHERE id=$1 AND family_id=$2`, transactionID, familyID).Scan(&foundTransaction, &creator, &recorder); err != nil {
		t.Fatal(err)
	}
	if foundWallet != walletID || foundTransaction != transactionID || creator != userID || recorder != userID {
		t.Fatalf("legacy rows changed: wallet=%d tx=%d creator=%d recorder=%d", foundWallet, foundTransaction, creator, recorder)
	}

	store := &Store{db: pool, loc: time.UTC}
	legacy, err := store.SessionUser(ctx, legacyToken)
	if err != nil || legacy.FamilyID != familyID || !legacy.Kepala {
		t.Fatalf("legacy session no longer works: %+v, %v", legacy, err)
	}
	if err := store.MarkFirebaseEmailVerified(ctx, uid); err != nil {
		t.Fatal(err)
	}
	spaces, err := store.Spaces(ctx, userID)
	if err != nil || len(spaces) != 2 || !spaces[0].IsPersonal {
		t.Fatalf("legacy plus private spaces: %+v, %v", spaces, err)
	}
	privateID := spaces[0].ID
	privateWalletID, err := store.CreateWallet(ctx, privateID, Wallet{Name: "Private wallet", Type: "cash", Currency: "IDR", InitialMinor: 8000})
	if err != nil {
		t.Fatal(err)
	}
	privateToken := "private-session-token"
	if err := store.CreateSession(ctx, privateToken, userID, time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if err := store.SetSessionSpace(ctx, privateToken, userID, privateID); err != nil {
		t.Fatal(err)
	}

	if _, err := pool.Exec(ctx, `DELETE FROM families WHERE id=$1`, familyID); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Wallet(ctx, privateID, privateWalletID); err != nil {
		t.Fatalf("deleting legacy ledger removed private wallet: %v", err)
	}
	personal, err := store.SessionUser(ctx, privateToken)
	if err != nil || personal.FamilyID != privateID || !personal.IsPersonal {
		t.Fatalf("deleting legacy ledger removed personal session: %+v, %v", personal, err)
	}
	var legacyUserFamily pgtype.Int8
	if err := pool.QueryRow(ctx, `SELECT family_id FROM users WHERE id=$1`, userID).Scan(&legacyUserFamily); err != nil || legacyUserFamily.Valid {
		t.Fatalf("legacy default family should null after delete: %+v, %v", legacyUserFamily, err)
	}
	if _, err := store.SessionUser(ctx, legacyToken); !errors.Is(err, ErrNotFound) {
		t.Fatalf("deleted legacy ledger session survived: %v", err)
	}
}
