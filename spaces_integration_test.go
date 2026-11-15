package main

import (
	"context"
	"errors"
	"fmt"
	"os"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
)

func TestPersonalAndSharedSpacesStayIsolated(t *testing.T) {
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
	suffix := fmt.Sprint(time.Now().UnixNano())
	uid1, uid2 := "space-a-"+suffix, "space-b-"+suffix
	// Bima is older than Ari, but joining Ari's space must not make him its head.
	id2, err := s.CreateFirebaseUser(ctx, uid2, uid2+"@example.test", "Bima")
	if err != nil {
		t.Fatal(err)
	}
	id1, err := s.CreateFirebaseUser(ctx, uid1, uid1+"@example.test", "Ari")
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		pool.Exec(ctx, `DELETE FROM families WHERE is_personal AND personal_owner_user_id IN ($1, $2)`, id1, id2)
		pool.Exec(ctx, `DELETE FROM users WHERE id IN ($1, $2)`, id1, id2)
	}()
	if err := s.MarkFirebaseEmailVerified(ctx, uid1); err != nil {
		t.Fatal(err)
	}
	var categoryCount int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM categories WHERE family_id=(SELECT id FROM families WHERE is_personal AND personal_owner_user_id=$1)`, id1).Scan(&categoryCount); err != nil {
		t.Fatal(err)
	}
	if _, err := pool.Exec(ctx, `DELETE FROM categories WHERE family_id=(SELECT id FROM families WHERE is_personal AND personal_owner_user_id=$1) AND kind='expense' AND name='Kesehatan'`, id1); err != nil {
		t.Fatal(err)
	}
	categoryCount--
	if err := s.MarkFirebaseEmailVerified(ctx, uid1); err != nil {
		t.Fatal(err)
	}
	var repeatedCategoryCount int
	if err := pool.QueryRow(ctx, `SELECT count(*) FROM categories WHERE family_id=(SELECT id FROM families WHERE is_personal AND personal_owner_user_id=$1)`, id1).Scan(&repeatedCategoryCount); err != nil {
		t.Fatal(err)
	}
	if categoryCount != repeatedCategoryCount {
		t.Fatalf("repeated verification restored a deleted category: %d -> %d", categoryCount, repeatedCategoryCount)
	}
	if err := s.MarkFirebaseEmailVerified(ctx, uid2); err != nil {
		t.Fatal(err)
	}
	spaces1, err := s.Spaces(ctx, id1)
	if err != nil || len(spaces1) != 1 || !spaces1[0].IsPersonal {
		t.Fatalf("user A spaces: %+v, %v", spaces1, err)
	}
	spaces2, err := s.Spaces(ctx, id2)
	if err != nil || len(spaces2) != 1 || !spaces2[0].IsPersonal {
		t.Fatalf("user B spaces: %+v, %v", spaces2, err)
	}
	private1, private2 := spaces1[0].ID, spaces2[0].ID

	var privateCode string
	if err := pool.QueryRow(ctx, `SELECT signup_code FROM families WHERE id=$1`, private1).Scan(&privateCode); err != nil {
		t.Fatal(err)
	}
	if _, err := s.FamilyByCode(ctx, privateCode); !errors.Is(err, ErrNotFound) {
		t.Fatalf("personal space invite lookup: %v", err)
	}
	if err := s.JoinFamily(ctx, id2, privateCode, "Bima"); !errors.Is(err, ErrNotFound) {
		t.Fatalf("joining personal space: %v", err)
	}

	shared, err := s.CreateFamilyForUser(ctx, id1, "Rumah Ari", newSignupCode())
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Exec(ctx, `DELETE FROM families WHERE id=$1`, shared.ID)
	if err := s.JoinFamily(ctx, id2, shared.SignupCode, "Bima"); err != nil {
		t.Fatal(err)
	}
	spaces2, err = s.Spaces(ctx, id2)
	if err != nil || len(spaces2) != 2 {
		t.Fatalf("after joining shared: %+v, %v", spaces2, err)
	}
	ownerToken := newToken()
	if err := s.CreateSession(ctx, ownerToken, id2, time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if err := s.SetSessionSpace(ctx, ownerToken, id2, shared.ID); err != nil {
		t.Fatal(err)
	}
	olderMember, err := s.SessionUser(ctx, ownerToken)
	if err != nil || olderMember.Kepala {
		t.Fatalf("older joiner became shared-space head: %+v, %v", olderMember, err)
	}

	personalWallet, err := s.CreateWallet(ctx, private1, Wallet{Name: "Pribadi Ari", Type: "cash", Currency: "IDR"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Wallet(ctx, shared.ID, personalWallet); !errors.Is(err, ErrNotFound) {
		t.Fatalf("shared ledger can read private wallet: %v", err)
	}
	sharedWallet, err := s.CreateWallet(ctx, shared.ID, Wallet{Name: "Rumah", Type: "cash", Currency: "IDR"})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := s.Wallet(ctx, private1, sharedWallet); !errors.Is(err, ErrNotFound) {
		t.Fatalf("private ledger can read shared wallet: %v", err)
	}

	personalToken, sharedToken := newToken(), newToken()
	if err := s.CreateSession(ctx, personalToken, id2, time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if err := s.CreateSession(ctx, sharedToken, id2, time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if err := s.SetSessionSpace(ctx, sharedToken, id2, shared.ID); err != nil {
		t.Fatal(err)
	}
	active, err := s.SessionUser(ctx, sharedToken)
	if err != nil || active.FamilyID != shared.ID || active.IsPersonal {
		t.Fatalf("shared session scope: %+v, %v", active, err)
	}
	if err := s.SetMemberActive(ctx, shared.ID, id2, false); err != nil {
		t.Fatal(err)
	}
	// A historical global disable must not block the still-active personal membership.
	if _, err := pool.Exec(ctx, `UPDATE users SET disabled_at=now() WHERE id=$1`, id2); err != nil {
		t.Fatal(err)
	}
	if err := s.DeleteUserSessions(ctx, shared.ID, id2); err != nil {
		t.Fatal(err)
	}
	if _, err := s.SessionUser(ctx, sharedToken); !errors.Is(err, ErrNotFound) {
		t.Fatalf("revoked shared session still active: %v", err)
	}
	personal, err := s.SessionUser(ctx, personalToken)
	if err != nil || personal.FamilyID != private2 || !personal.IsPersonal {
		t.Fatalf("shared revocation removed personal access: %+v, %v", personal, err)
	}

	newUID := "space-c-" + suffix
	newID, err := s.CreateFirebaseUser(ctx, newUID, newUID+"@example.test", "Citra")
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Exec(ctx, `DELETE FROM users WHERE id=$1`, newID)
	newShared, err := s.CreateFamilyForUser(ctx, newID, "Rumah Citra", newSignupCode())
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Exec(ctx, `DELETE FROM families WHERE id=$1`, newShared.ID)
	defaultToken := newToken()
	if err := s.CreateSession(ctx, defaultToken, newID, time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	defaultSpace, err := s.SessionUser(ctx, defaultToken)
	if !errors.Is(err, ErrNotFound) {
		t.Fatalf("unverified test account unexpectedly has an authenticated session: %+v, %v", defaultSpace, err)
	}
	var activeFamily int64
	if err := pool.QueryRow(ctx, `SELECT active_family_id FROM sessions WHERE token=$1`, defaultToken).Scan(&activeFamily); err != nil {
		t.Fatal(err)
	}
	if activeFamily != newShared.ID {
		t.Fatalf("session default scope %d, want created space %d", activeFamily, newShared.ID)
	}
}

func TestNullBillingOwnerClaimsFirstJoiner(t *testing.T) {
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
	suffix := fmt.Sprint(time.Now().UnixNano())
	oldUID, firstUID := "space-old-"+suffix, "space-first-"+suffix
	oldID, err := s.CreateFirebaseUser(ctx, oldUID, oldUID+"@example.test", "Dian")
	if err != nil {
		t.Fatal(err)
	}
	firstID, err := s.CreateFirebaseUser(ctx, firstUID, firstUID+"@example.test", "Eka")
	if err != nil {
		t.Fatal(err)
	}
	defer func() {
		pool.Exec(ctx, `DELETE FROM families WHERE is_personal AND personal_owner_user_id IN ($1, $2)`, oldID, firstID)
		pool.Exec(ctx, `DELETE FROM users WHERE id IN ($1, $2)`, oldID, firstID)
	}()
	if err := s.MarkFirebaseEmailVerified(ctx, oldUID); err != nil {
		t.Fatal(err)
	}
	if err := s.MarkFirebaseEmailVerified(ctx, firstUID); err != nil {
		t.Fatal(err)
	}
	code := newSignupCode()
	var spaceID int64
	if err := pool.QueryRow(ctx, `INSERT INTO families(name,signup_code,billing_owner_user_id) VALUES ('Legacy room',$1,NULL) RETURNING id`, code).Scan(&spaceID); err != nil {
		t.Fatal(err)
	}
	defer pool.Exec(ctx, `DELETE FROM families WHERE id=$1`, spaceID)
	if err := s.JoinFamily(ctx, firstID, code, "Eka"); err != nil {
		t.Fatal(err)
	}

	token := newToken()
	if err := s.CreateSession(ctx, token, firstID, time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if err := s.SetSessionSpace(ctx, token, firstID, spaceID); err != nil {
		t.Fatal(err)
	}
	var ownerID int64
	if err := pool.QueryRow(ctx, `SELECT billing_owner_user_id FROM families WHERE id=$1`, spaceID).Scan(&ownerID); err != nil || ownerID != firstID {
		t.Fatalf("first join owner=%d, err=%v", ownerID, err)
	}

	if _, err := pool.Exec(ctx, `UPDATE families SET billing_owner_user_id=NULL WHERE id=$1`, spaceID); err != nil {
		t.Fatal(err)
	}
	active, err := s.SessionUser(ctx, token)
	if err != nil || active.FamilyID != spaceID || active.Kepala {
		t.Fatalf("session with NULL owner failed: %+v, %v", active, err)
	}
	if _, err := pool.Exec(ctx, `UPDATE families SET billing_owner_user_id=$1 WHERE id=$2`, firstID, spaceID); err != nil {
		t.Fatal(err)
	}

	if err := s.JoinFamily(ctx, oldID, code, "Dian"); err != nil {
		t.Fatal(err)
	}
	if err := pool.QueryRow(ctx, `SELECT billing_owner_user_id FROM families WHERE id=$1`, spaceID).Scan(&ownerID); err != nil || ownerID != firstID {
		t.Fatalf("later older joiner took owner: owner=%d, want %d, err=%v", ownerID, firstID, err)
	}
	oldToken := newToken()
	if err := s.CreateSession(ctx, oldToken, oldID, time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if err := s.SetSessionSpace(ctx, oldToken, oldID, spaceID); err != nil {
		t.Fatal(err)
	}
	older, err := s.SessionUser(ctx, oldToken)
	if err != nil || older.Kepala {
		t.Fatalf("older joiner became owner: %+v, %v", older, err)
	}
}
