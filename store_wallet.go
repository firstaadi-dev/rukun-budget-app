package main

import (
	"context"
	"errors"
	"fmt"
	"strings"

	sqlcdb "github.com/firsta/rukun/internal/db"
	"github.com/jackc/pgx/v5"
	"github.com/jackc/pgx/v5/pgtype"
)

// ---------- Wallet ----------

type Wallet struct {
	OwnerLabel   string
	LastFour     string
	Cardholder   string
	IsPrimary    bool
	ID           int64
	Name         string
	Type         string // cash | bank | credit | ewallet
	Provider     string
	Currency     string
	InitialMinor int64
	BalanceMinor int64
	// Tanggal cetak tagihan dan jatuh tempo, hanya untuk akun berbasis kredit.
	// Nol berarti siklusnya belum diisi.
	SettlementDay int
	PaymentDay    int
	// LimitMinor: pagu pemakaian. Nol berarti belum diisi, bukan nol rupiah —
	// tanpa limit aplikasi tidak menahan pemakaian sama sekali.
	LimitMinor int64
	// CicilanMendatangMinor: angsuran cicilan bertanggal maju yang belum masuk
	// saldo. Saldo berhenti di hari ini, tapi bank menahan limit sebesar harga
	// penuh sejak transaksinya — jadi angka ini ikut dihitung sebagai terpakai.
	CicilanMendatangMinor int64
	// Archived: dinonaktifkan — tidak muncul di daftar dan pilihan transaksi
	// baru, tapi riwayatnya tetap.
	Archived bool
}

func (w Wallet) HasCycle() bool { return w.SettlementDay > 0 && w.PaymentDay > 0 }
func (w Wallet) HasLimit() bool { return w.LimitMinor > 0 }

// IsCredit: akun yang saldonya bergerak ke arah negatif saat dipakai, dan
// dilunasi belakangan. Kartu kredit dan PayLater berperilaku sama persis di
// seluruh aplikasi — perbedaannya cuma nama dan daftar penyedianya.
func (w Wallet) IsCredit() bool { return w.Type == "credit" || w.Type == "paylater" }

// TerpakaiMinor: berapa yang sedang terpakai dari limit. Saldo akun kredit
// negatif saat dipakai, jadi ini kebalikan tandanya, ditambah sisa angsuran
// cicilan yang belum jatuh tempo.
func (w Wallet) TerpakaiMinor() int64 { return max(0, w.CicilanMendatangMinor-w.BalanceMinor) }

// SisaLimitMinor: berapa lagi yang boleh dipakai.
func (w Wallet) SisaLimitMinor() int64 { return max(0, w.LimitMinor-w.TerpakaiMinor()) }

var walletTypeLabel = map[string]string{
	"cash": "Tunai", "bank": "Bank", "credit": "Kartu kredit",
	"ewallet": "E-wallet", "paylater": "PayLater", "broker": "Broker",
}

func (w Wallet) TypeLabel() string { return walletTypeLabel[w.Type] }

// Subtitle: "BCA, bank" untuk bank/kartu kredit, "GoPay" untuk e-wallet.
func (w Wallet) Subtitle() string {
	if w.Provider == "" {
		return w.TypeLabel()
	}
	if w.Type == "bank" || w.Type == "broker" || w.IsCredit() {
		return w.Provider + ", " + strings.ToLower(w.TypeLabel())
	}
	return w.Provider
}

// Saldo dompet diturunkan dari transaksi sampai hari ini; query-nya ada di sqlc/queries/wallets.sql.
// Wallets hanya dompet aktif: semua pilihan dan ringkasan memakainya. Dompet
// nonaktif tetap bisa diambil satu per satu lewat Wallet.
func (s *Store) Wallets(ctx context.Context, familyID int64) ([]Wallet, error) {
	return s.walletsWhere(ctx, familyID, false)
}

// ArchivedWallets: dompet nonaktif, untuk diaktifkan kembali.
func (s *Store) ArchivedWallets(ctx context.Context, familyID int64) ([]Wallet, error) {
	return s.walletsWhere(ctx, familyID, true)
}

func (s *Store) walletsWhere(ctx context.Context, familyID int64, archived bool) ([]Wallet, error) {
	rows, err := sqlcdb.New(s.db).GetWallets(ctx, sqlcdb.GetWalletsParams{
		Today: pgtype.Date{Time: s.today(), Valid: true}, FamilyID: familyID,
	})
	if err != nil {
		return nil, err
	}
	out := make([]Wallet, 0, len(rows))
	for _, row := range rows {
		if row.Archived == archived {
			out = append(out, walletFromRow(row))
		}
	}
	return out, nil
}

func walletFromRow(row sqlcdb.GetWalletsRow) Wallet {
	return Wallet{ID: row.ID, Name: row.Name, Type: row.Type, Provider: row.Provider,
		OwnerLabel: row.OwnerLabel, LastFour: row.LastFour, Cardholder: row.Cardholder, IsPrimary: row.IsPrimary,
		Currency: row.Currency, InitialMinor: row.InitialBalanceMinor,
		SettlementDay: int(row.SettlementDay), PaymentDay: int(row.PaymentDay),
		LimitMinor: row.CreditLimitMinor, BalanceMinor: row.BalanceMinor,
		CicilanMendatangMinor: row.CicilanMendatangMinor, Archived: row.Archived}
}

func (s *Store) Wallet(ctx context.Context, familyID, id int64) (Wallet, error) {
	return s.wallet(ctx, s.db, familyID, id)
}

func (s *Store) wallet(ctx context.Context, q sqlcdb.DBTX, familyID, id int64) (Wallet, error) {
	rows, err := sqlcdb.New(q).GetWallets(ctx, sqlcdb.GetWalletsParams{
		Today: pgtype.Date{Time: s.today(), Valid: true}, FamilyID: familyID, WalletID: id,
	})
	if err != nil {
		return Wallet{}, err
	}
	if len(rows) == 0 {
		return Wallet{}, ErrNotFound
	}
	return walletFromRow(rows[0]), nil
}

func lockWallet(ctx context.Context, q sqlcdb.DBTX, familyID, walletID int64) error {
	var id int64
	err := q.QueryRow(ctx, "SELECT id FROM wallets WHERE family_id=$1 AND id=$2 FOR NO KEY UPDATE", familyID, walletID).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return txInputError("Dompet tujuan sudah tidak tersedia.")
	}
	return err
}

func (s *Store) CreateWallet(ctx context.Context, familyID int64, w Wallet) (int64, error) {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return 0, err
	}
	defer tx.Rollback(context.WithoutCancel(ctx))
	if w.IsPrimary {
		if _, err = tx.Exec(ctx, `SELECT id FROM families WHERE id=$1 FOR UPDATE`, familyID); err != nil {
			return 0, err
		}
		if _, err = tx.Exec(ctx, `UPDATE wallets SET is_primary=false WHERE family_id=$1 AND is_primary`, familyID); err != nil {
			return 0, err
		}
	}
	id, err := sqlcdb.New(tx).CreateWallet(ctx, sqlcdb.CreateWalletParams{
		FamilyID: familyID, Name: w.Name, Type: w.Type, Provider: w.Provider,
		Currency: w.Currency, InitialBalanceMinor: w.InitialMinor,
		SettlementDay: int16(w.SettlementDay), PaymentDay: int16(w.PaymentDay), CreditLimitMinor: w.LimitMinor,
		OwnerLabel: w.OwnerLabel, LastFour: w.LastFour, Cardholder: w.Cardholder, IsPrimary: w.IsPrimary,
	})
	if err != nil {
		return 0, err
	}
	return id, tx.Commit(ctx)
}

func (s *Store) UpdateWallet(ctx context.Context, familyID int64, w Wallet) error {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(context.WithoutCancel(ctx))
	if w.IsPrimary {
		if _, err = tx.Exec(ctx, `SELECT id FROM families WHERE id=$1 FOR UPDATE`, familyID); err != nil {
			return err
		}
		if _, err = tx.Exec(ctx, `UPDATE wallets SET is_primary=false WHERE family_id=$1 AND is_primary`, familyID); err != nil {
			return err
		}
	}
	rows, err := sqlcdb.New(tx).UpdateWallet(ctx, sqlcdb.UpdateWalletParams{
		ID: w.ID, FamilyID: familyID, Name: w.Name, Type: w.Type, Provider: w.Provider,
		Currency: w.Currency, InitialBalanceMinor: w.InitialMinor,
		SettlementDay: int16(w.SettlementDay), PaymentDay: int16(w.PaymentDay), CreditLimitMinor: w.LimitMinor,
		OwnerLabel: w.OwnerLabel, LastFour: w.LastFour, Cardholder: w.Cardholder, IsPrimary: w.IsPrimary,
	})
	if err == nil && rows == 0 {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	return tx.Commit(ctx)
}

// DeleteWallet menolak menghapus dompet yang masih dipakai transaksi —
// menghapusnya diam-diam akan mengubah saldo dompet lain tanpa jejak.
func (s *Store) DeleteWallet(ctx context.Context, familyID, id int64) error {
	q := sqlcdb.New(s.db)
	n, err := q.CountWalletTransactions(ctx, sqlcdb.CountWalletTransactionsParams{
		FamilyID: familyID, WalletID: pgtype.Int8{Int64: id, Valid: true},
	})
	if err != nil {
		return err
	}
	if n > 0 {
		return fmt.Errorf("dompet ini masih dipakai %d transaksi, hapus transaksinya dulu", n)
	}
	rows, err := q.DeleteWallet(ctx, sqlcdb.DeleteWalletParams{ID: id, FamilyID: familyID})
	if err == nil && rows == 0 {
		return ErrNotFound
	}
	return err
}

// ArchiveWallet menonaktifkan dompet yang saldonya sudah nol dan tidak punya
// transaksi bertanggal maju. Barisnya dikunci FOR UPDATE supaya tidak ada
// transaksi baru yang masuk di antara pemeriksaan dan penonaktifan — insert
// transaksi mengambil FOR KEY SHARE pada dompetnya, yang bentrok dengan kunci ini.
func (s *Store) ArchiveWallet(ctx context.Context, familyID, id int64) error {
	tx, err := s.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer tx.Rollback(context.WithoutCancel(ctx))
	if _, err := tx.Exec(ctx, `SELECT id FROM wallets WHERE family_id=$1 AND id=$2 FOR UPDATE`, familyID, id); err != nil {
		return err
	}
	wl, err := s.wallet(ctx, tx, familyID, id)
	if err != nil {
		return err
	}
	if wl.BalanceMinor != 0 {
		return txInputError("Saldo dompet masih " + Format(wl.BalanceMinor, wl.Currency) + ". Kosongkan dulu sampai nol, lewat transfer atau Sesuaikan Saldo.")
	}
	n, err := sqlcdb.New(tx).CountFutureWalletTransactions(ctx, sqlcdb.CountFutureWalletTransactionsParams{
		FamilyID: familyID, WalletID: pgtype.Int8{Int64: id, Valid: true}, Today: pgtype.Date{Time: s.today(), Valid: true},
	})
	if err != nil {
		return err
	}
	if n > 0 {
		return txInputError(fmt.Sprintf("Dompet ini masih punya %d transaksi terjadwal (cicilan/berulang). Selesaikan atau pindahkan dulu.", n))
	}
	if _, err := sqlcdb.New(tx).SetWalletArchived(ctx, sqlcdb.SetWalletArchivedParams{Archived: true, ID: id, FamilyID: familyID}); err != nil {
		return err
	}
	return tx.Commit(ctx)
}

func (s *Store) UnarchiveWallet(ctx context.Context, familyID, id int64) error {
	rows, err := sqlcdb.New(s.db).SetWalletArchived(ctx, sqlcdb.SetWalletArchivedParams{ID: id, FamilyID: familyID})
	if err == nil && rows == 0 {
		return ErrNotFound
	}
	return err
}
