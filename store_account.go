package main

import (
	"context"
	"errors"
	sqlcdb "github.com/firsta/rukun/internal/db"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
	"time"
)

// ---------- User & sesi ----------

type User struct {
	ID            int64
	Name          string
	Email         string
	FirebaseUID   string
	EmailVerified bool
	FamilyID      int64
	FamilyName    string
	SpaceName     string
	IsPersonal    bool
	// Kepala adalah pemilik ruang yang ditetapkan saat ruang bersama dibuat.
	Kepala bool
	// Disabled is the legacy account-wide flag; active access is checked per space.
	Disabled bool
}

// Member: satu anggota beserta jejaknya, untuk halaman pengaturan.
type Member struct {
	User
	CreatedAt time.Time
	// Txs: jumlah transaksi yang pernah dicatatnya. Ditampilkan supaya jelas
	// bahwa menonaktifkan anggota tidak menghapus apa pun yang sudah dicatat.
	Txs int
}

// Members mengurut sesuai urutan pendaftaran, jadi kepala keluarga selalu di
// atas dan anggota yang baru masuk selalu di bawah.
func (s *Store) Members(ctx context.Context, familyID int64) ([]Member, error) {
	rows, err := sqlcdb.New(s.db).GetMembers(ctx, familyID)
	if err != nil {
		return nil, err
	}
	out := make([]Member, len(rows))
	for i, row := range rows {
		out[i] = Member{User: User{ID: row.ID, Name: row.Name, FamilyID: familyID,
			Disabled: row.DisabledAt.Valid, Kepala: row.Kepala}, CreatedAt: row.CreatedAt.Time, Txs: int(row.TxCount)}
	}
	return out, nil
}

// SetMemberActive mencabut atau memulihkan akses seorang anggota. Kepala
// keluarga dikecualikan di query-nya sendiri, bukan hanya di handler: keluarga
// yang kepalanya nonaktif tidak punya siapa pun yang bisa memulihkannya lagi.
func (s *Store) SetMemberActive(ctx context.Context, familyID, id int64, aktif bool) error {
	var waktu pgtype.Timestamptz
	if !aktif {
		waktu = pgtype.Timestamptz{Time: time.Now(), Valid: true}
	}
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(context.WithoutCancel(ctx))

	rows, err := sqlcdb.New(tx).SetMemberActive(ctx, sqlcdb.SetMemberActiveParams{
		DisabledAt: waktu, UserID: id, FamilyID: familyID,
	})
	if err != nil {
		return err
	}
	if rows == 0 {
		return ErrNotFound
	}
	if !aktif {
		if _, err := tx.Exec(ctx, "DELETE FROM mcp_connections WHERE user_id=$1 AND family_id=$2", id, familyID); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

// DeleteUserSessions memutus sesi anggota yang aktif pada satu ruang.
func (s *Store) DeleteUserSessions(ctx context.Context, familyID, userID int64) error {
	return sqlcdb.New(s.db).DeleteUserSessions(ctx, sqlcdb.DeleteUserSessionsParams{
		UserID: userID, ActiveFamilyID: pgtype.Int8{Int64: familyID, Valid: true},
	})
}

func (s *Store) DeleteAllUserSessions(ctx context.Context, userID int64) error {
	return sqlcdb.New(s.db).DeleteAllUserSessions(ctx, userID)
}

func (s *Store) CreateFirebaseUser(ctx context.Context, uid, email, name string) (int64, error) {
	return sqlcdb.New(s.db).CreateFirebaseUser(ctx, sqlcdb.CreateFirebaseUserParams{
		Name: name, Email: pgtype.Text{String: email, Valid: true},
		FirebaseUid: pgtype.Text{String: uid, Valid: true},
	})
}

func (s *Store) FirebaseUser(ctx context.Context, uid string) (User, error) {
	row, err := sqlcdb.New(s.db).FirebaseUser(ctx, pgtype.Text{String: uid, Valid: true})
	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, ErrNotFound
	}
	if err != nil {
		return User{}, err
	}
	return User{ID: row.ID, Name: row.Name, Email: row.Email.String, FirebaseUID: row.FirebaseUid.String,
		EmailVerified: row.EmailVerifiedAt.Valid, FamilyID: row.FamilyID, FamilyName: row.FamilyName,
		Kepala: row.Kepala, Disabled: row.DisabledAt.Valid}, nil
}

func (s *Store) MarkFirebaseEmailVerified(ctx context.Context, uid string) error {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	q := sqlcdb.New(tx)
	if err := q.MarkFirebaseEmailVerified(ctx, pgtype.Text{String: uid, Valid: true}); err != nil {
		return err
	}
	verified, err := q.VerifiedFirebaseUser(ctx, pgtype.Text{String: uid, Valid: true})
	if err != nil {
		return err
	}
	userID, name := verified.ID, verified.Name
	row, err := q.CreatePersonalSpace(ctx, sqlcdb.CreatePersonalSpaceParams{PersonalOwnerUserID: pgtype.Int8{Int64: userID, Valid: true}, Name: "Pribadi — " + name})
	if err != nil {
		return err
	}
	if err := q.AddUserSpace(ctx, sqlcdb.AddUserSpaceParams{UserID: userID, FamilyID: row.ID}); err != nil {
		return err
	}
	if err := q.SetLegacyFamilyIfEmpty(ctx, sqlcdb.SetLegacyFamilyIfEmptyParams{ID: userID, FamilyID: pgtype.Int8{Int64: row.ID, Valid: true}}); err != nil {
		return err
	}
	if !verified.HasPersonalSpace {
		if err := q.SeedFamilyCategories(ctx, row.ID); err != nil {
			return err
		}
	}
	return tx.Commit(ctx)
}

func (s *Store) JoinFamily(ctx context.Context, userID int64, code, name string) error {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(ctx)
	q := sqlcdb.New(tx)
	familyID, err := q.LockFamilyByCode(ctx, code)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return ErrNotFound
		}
		return err
	}
	rows, err := q.LinkUserToFamily(ctx, sqlcdb.LinkUserToFamilyParams{FamilyID: familyID, UserID: userID, DisplayName: name})
	if err == nil && rows == 0 {
		return ErrAlreadyLinked
	}
	if err != nil {
		return err
	}
	if err := q.ClaimFamilyOwnerIfUnset(ctx, sqlcdb.ClaimFamilyOwnerIfUnsetParams{ID: familyID, BillingOwnerUserID: pgtype.Int8{Int64: userID, Valid: true}}); err != nil {
		return err
	}
	if err := q.SetLegacyFamilyIfEmpty(ctx, sqlcdb.SetLegacyFamilyIfEmptyParams{ID: userID, FamilyID: pgtype.Int8{Int64: familyID, Valid: true}}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *Store) CreateFamilyForUser(ctx context.Context, userID int64, name, code string) (Family, error) {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return Family{}, err
	}
	defer tx.Rollback(ctx)
	q := sqlcdb.New(tx)
	row, err := q.InsertFamily(ctx, sqlcdb.InsertFamilyParams{
		Name: name, SignupCode: code, BillingOwnerUserID: pgtype.Int8{Int64: userID, Valid: true},
	})
	if err != nil {
		return Family{}, err
	}
	f := Family{ID: row.ID, Name: row.Name, SignupCode: row.SignupCode,
		SignupCodeExpiresAt: row.SignupCodeExpiresAt.Time, CreatedAt: row.CreatedAt.Time}
	if err := q.AssignUserFamily(ctx, sqlcdb.AssignUserFamilyParams{FamilyID: f.ID, UserID: userID}); err != nil {
		return Family{}, err
	}
	if err := q.SetLegacyFamilyIfEmpty(ctx, sqlcdb.SetLegacyFamilyIfEmptyParams{ID: userID, FamilyID: pgtype.Int8{Int64: f.ID, Valid: true}}); err != nil {
		return Family{}, err
	}
	if err := q.SeedFamilyCategories(ctx, f.ID); err != nil {
		return Family{}, err
	}
	if err := tx.Commit(ctx); err != nil {
		return Family{}, err
	}
	return f, nil
}

func (s *Store) UserCount(ctx context.Context, familyID int64) (int, error) {
	n, err := sqlcdb.New(s.db).CountFamilyUsers(ctx, familyID)
	return int(n), err
}

func (s *Store) CreateSession(ctx context.Context, token string, userID int64, until time.Time) error {
	return sqlcdb.New(s.db).CreateSession(ctx, sqlcdb.CreateSessionParams{
		Token: token, ID: userID, ExpiresAt: pgtype.Timestamptz{Time: until, Valid: true},
	})
}

type Space struct {
	ID         int64
	Name       string
	IsPersonal bool
}

func (s *Store) Spaces(ctx context.Context, userID int64) ([]Space, error) {
	rows, err := sqlcdb.New(s.db).SpacesForUser(ctx, userID)
	if err != nil {
		return nil, err
	}
	out := make([]Space, len(rows))
	for i, row := range rows {
		out[i] = Space{ID: row.ID, Name: row.Name, IsPersonal: row.IsPersonal}
	}
	return out, nil
}

func (s *Store) SetSessionSpace(ctx context.Context, token string, userID, familyID int64) error {
	n, err := sqlcdb.New(s.db).SetSessionSpace(ctx, sqlcdb.SetSessionSpaceParams{Token: token, UserID: userID, ActiveFamilyID: pgtype.Int8{Int64: familyID, Valid: true}})
	if err == nil && n == 0 {
		return ErrNotFound
	}
	return err
}

// SessionUser mengembalikan anggota beserta keluarganya. Dari sinilah familyID
// yang dipakai seluruh handler berasal — tidak pernah dari parameter URL atau
// isian form, yang bisa dikarang siapa saja.
//
// Anggota nonaktif disaring di sini, bukan di tiap handler. Setiap permintaan
// melewati satu query ini, jadi mencabut akses langsung berlaku di semua
// perangkatnya pada permintaan berikutnya — bukan sebulan lagi saat sesinya
// kedaluwarsa sendiri.
func (s *Store) SessionUser(ctx context.Context, token string) (User, error) {
	row, err := sqlcdb.New(s.db).SessionUser(ctx, token)
	if errors.Is(err, pgx.ErrNoRows) {
		return User{}, ErrNotFound
	}
	if err != nil {
		return User{}, err
	}
	return User{ID: row.ID, Name: row.Name, Email: row.Email.String, FirebaseUID: row.FirebaseUid.String,
		EmailVerified: row.EmailVerifiedAt.Valid, FamilyID: row.FamilyID.Int64, FamilyName: row.FamilyName,
		SpaceName: row.FamilyName, IsPersonal: row.IsPersonal, Kepala: row.Kepala}, nil
}

func (s *Store) DeleteSession(ctx context.Context, token string) error {
	return sqlcdb.New(s.db).DeleteSession(ctx, token)
}

func (s *Store) PurgeSessions(ctx context.Context) error {
	return sqlcdb.New(s.db).PurgeSessions(ctx)
}

// ---------- Keluarga ----------

type Family struct {
	ID                  int64
	Name                string
	SignupCode          string
	SignupCodeExpiresAt time.Time
	Members             int
	Wallets             int
	Txs                 int
	CreatedAt           time.Time
	PeriodStartDay      int
}

// FamilyByCode memvalidasi kode undangan saat akun bergabung.
func (s *Store) FamilyByCode(ctx context.Context, code string) (Family, error) {
	row, err := sqlcdb.New(s.db).GetFamilyByCode(ctx, code)
	if errors.Is(err, pgx.ErrNoRows) {
		return Family{}, ErrNotFound
	}
	return Family{ID: row.ID, Name: row.Name, SignupCode: row.SignupCode}, err
}

func (s *Store) FamilyByID(ctx context.Context, familyID int64) (Family, error) {
	row, err := sqlcdb.New(s.db).GetFamilyByID(ctx, familyID)
	if errors.Is(err, pgx.ErrNoRows) {
		return Family{}, ErrNotFound
	}
	return Family{ID: row.ID, Name: row.Name, SignupCode: row.SignupCode,
		SignupCodeExpiresAt: row.SignupCodeExpiresAt.Time, PeriodStartDay: int(row.PeriodStartDay)}, err
}

func (s *Store) Families(ctx context.Context) ([]Family, error) {
	rows, err := sqlcdb.New(s.db).ListFamilies(ctx)
	if err != nil {
		return nil, err
	}
	out := make([]Family, len(rows))
	for i, row := range rows {
		out[i] = Family{ID: row.ID, Name: row.Name, SignupCode: row.SignupCode,
			SignupCodeExpiresAt: row.SignupCodeExpiresAt.Time, CreatedAt: row.CreatedAt.Time,
			Members: int(row.Members), Wallets: int(row.Wallets), Txs: int(row.Txs)}
	}
	return out, nil
}

// UpdateFamily mengganti nama dan/atau kode undangan. Argumen kosong berarti
// tidak diubah, supaya pemanggil bisa memutar kode tanpa menyentuh namanya.
func (s *Store) UpdateFamily(ctx context.Context, id int64, name, code string) (Family, error) {
	q := sqlcdb.New(s.db)
	rows, err := q.UpdateFamily(ctx, sqlcdb.UpdateFamilyParams{Name: name, Code: code, ID: id})
	if err != nil {
		return Family{}, err
	}
	if rows == 0 {
		return Family{}, ErrNotFound
	}
	row, err := q.GetFamilyDetail(ctx, id)
	return Family{ID: row.ID, Name: row.Name, SignupCode: row.SignupCode,
		SignupCodeExpiresAt: row.SignupCodeExpiresAt.Time, CreatedAt: row.CreatedAt.Time,
		PeriodStartDay: int(row.PeriodStartDay)}, err
}

func (s *Store) UpdateFamilyPeriodStartDay(ctx context.Context, familyID int64, day int) error {
	rows, err := sqlcdb.New(s.db).UpdateFamilyPeriodStartDay(ctx, sqlcdb.UpdateFamilyPeriodStartDayParams{
		ID: familyID, PeriodStartDay: int16(day),
	})
	if err == nil && rows == 0 {
		return ErrNotFound
	}
	return err
}
