package main

import (
	"context"
	"encoding/json"
	"errors"
	"time"

	sqlcdb "github.com/firsta/rukun/internal/db"
	"github.com/jackc/pgx/v5"
)

type mcpImportInput struct {
	ExternalID  string `json:"external_id" jsonschema:"Stable transaction ID from the configured source"`
	Kind        string `json:"kind" jsonschema:"expense or income"`
	Date        string `json:"date" jsonschema:"Transaction date in YYYY-MM-DD format"`
	Currency    string `json:"currency" jsonschema:"ISO currency code matching the configured wallet"`
	AmountMinor int64  `json:"amount_minor" jsonschema:"Positive integer in the currency's minor units"`
	Category    string `json:"category" jsonschema:"Existing category name for this transaction kind"`
	Note        string `json:"note,omitempty" jsonschema:"Optional transaction description"`
}

type mcpImportResult struct {
	ID            int64  `json:"import_id"`
	Status        string `json:"status"`
	TransactionID *int64 `json:"transaction_id,omitempty"`
}

const errMCPConflict = txInputError("ID transaksi sumber sudah dipakai dengan isi atau dompet berbeda.")

func (s *Store) validateMCPImport(ctx context.Context, q sqlcdb.DBTX, familyID, walletID int64, input mcpImportInput, posting bool) (Tx, error) {
	date, err := parseMCPDate(input.Date, s.loc)
	if err != nil || date.IsZero() {
		return Tx{}, txInputError("Tanggal transaksi harus dalam format YYYY-MM-DD.")
	}
	if input.Kind != "expense" && input.Kind != "income" {
		return Tx{}, txInputError("Jenis transaksi harus expense atau income.")
	}
	if input.AmountMinor <= 0 || input.AmountMinor > 1<<53-1 {
		return Tx{}, txInputError("Nominal harus berupa bilangan bulat positif dalam satuan terkecil mata uang.")
	}

	if posting {
		if err := lockWallet(ctx, q, familyID, walletID); err != nil {
			return Tx{}, err
		}
	}
	wallet, err := s.wallet(ctx, q, familyID, walletID)
	if errors.Is(err, ErrNotFound) {
		return Tx{}, txInputError("Dompet tujuan sudah tidak tersedia.")
	}
	if err != nil {
		return Tx{}, err
	}
	if input.Currency != wallet.Currency {
		return Tx{}, txInputError("Mata uang berbeda dari mata uang dompet tujuan.")
	}
	if err := validateTxCategory(ctx, q, familyID, input.Kind, input.Category); err != nil {
		return Tx{}, err
	}
	t := Tx{Kind: input.Kind, Date: date, WalletID: walletID, WalletCur: wallet.Currency,
		AmountMinor: input.AmountMinor, Category: input.Category, Note: input.Note}
	if posting {
		return t, checkWalletBalance(wallet, t, Tx{}, s.today(), 0)
	}
	return t, nil
}

func (s *Store) submitMCPImport(ctx context.Context, connection mcpConnection, input mcpImportInput) (mcpImportResult, error) {
	var out mcpImportResult
	payload, err := json.Marshal(input)
	if err != nil {
		return out, err
	}
	dbtx, err := s.db.Begin(ctx)
	if err != nil {
		return out, err
	}
	defer dbtx.Rollback(context.WithoutCancel(ctx))

	// Membership is locked first, matching the order used when disabling a member.
	var id int64
	err = dbtx.QueryRow(ctx, `SELECT user_id FROM user_spaces
		WHERE user_id=$1 AND family_id=$2 AND disabled_at IS NULL FOR SHARE`,
		connection.UserID, connection.FamilyID).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return out, txInputError("Akses ruang tidak tersedia.")
	}
	if err != nil {
		return out, err
	}
	err = dbtx.QueryRow(ctx, `SELECT id FROM mcp_connections
		WHERE id=$1 AND token_hash=$2 AND expires_at>now() FOR SHARE`,
		connection.ID, connection.tokenHash).Scan(&id)
	if errors.Is(err, pgx.ErrNoRows) {
		return out, txInputError("Izin koneksi sudah berakhir atau dicabut.")
	}
	if err != nil {
		return out, err
	}

	err = dbtx.QueryRow(ctx, `
		INSERT INTO mcp_imports (user_id,family_id,source,external_id,wallet_id,payload)
		VALUES ($1,$2,$3,$4,$5,$6)
		ON CONFLICT (family_id,source,external_id) DO NOTHING
		RETURNING id,status,transaction_id`,
		connection.UserID, connection.FamilyID, connection.Source, input.ExternalID, connection.WalletID, payload).
		Scan(&out.ID, &out.Status, &out.TransactionID)
	if errors.Is(err, pgx.ErrNoRows) {
		var same bool
		err = dbtx.QueryRow(ctx, `
			SELECT i.id,CASE WHEN i.status='posted' AND t.id IS NULL THEN 'deleted' ELSE i.status END,
				t.id,i.payload=$4 AND i.wallet_id=$5
			FROM mcp_imports i LEFT JOIN transactions t ON t.id=i.transaction_id AND t.family_id=i.family_id
			WHERE i.family_id=$1 AND i.source=$2 AND i.external_id=$3`,
			connection.FamilyID, connection.Source, input.ExternalID, payload, connection.WalletID).
			Scan(&out.ID, &out.Status, &out.TransactionID, &same)
		if err == nil && !same {
			return out, errMCPConflict
		}
		return out, err
	}
	if err != nil {
		return out, err
	}
	t, err := s.validateMCPImport(ctx, dbtx, connection.FamilyID, connection.WalletID, input, connection.Mode == "auto")
	if err != nil {
		return out, err
	}
	if connection.Mode == "auto" {
		out, err = postMCPImport(ctx, dbtx, out.ID, connection.FamilyID, connection.UserID, t)
		if err != nil {
			return out, err
		}
	}
	return out, dbtx.Commit(ctx)
}

func postMCPImport(ctx context.Context, q sqlcdb.DBTX, importID, familyID, userID int64, t Tx) (mcpImportResult, error) {
	id, err := insertTx(ctx, q, familyID, t, userID)
	if err != nil {
		return mcpImportResult{}, err
	}
	_, err = q.Exec(ctx, "UPDATE mcp_imports SET status='posted',transaction_id=$2 WHERE id=$1", importID, id)
	return mcpImportResult{ID: importID, Status: "posted", TransactionID: &id}, err
}

func (s *Store) reviewMCPImport(ctx context.Context, u User, id int64, approve bool) error {
	dbtx, err := s.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer dbtx.Rollback(context.WithoutCancel(ctx))

	var walletID int64
	var input mcpImportInput
	err = dbtx.QueryRow(ctx, `
		SELECT i.wallet_id,i.payload FROM mcp_imports i JOIN user_spaces u USING (user_id,family_id)
		WHERE i.id=$1 AND i.user_id=$2 AND i.family_id=$3 AND i.status='pending' AND u.disabled_at IS NULL
		FOR UPDATE OF i FOR SHARE OF u`, id, u.ID, u.FamilyID).Scan(&walletID, &input)
	if errors.Is(err, pgx.ErrNoRows) {
		return ErrNotFound
	}
	if err != nil {
		return err
	}
	if approve {
		t, err := s.validateMCPImport(ctx, dbtx, u.FamilyID, walletID, input, true)
		if err != nil {
			return err
		}
		if _, err := postMCPImport(ctx, dbtx, id, u.FamilyID, u.ID, t); err != nil {
			return err
		}
	} else if _, err := dbtx.Exec(ctx, "UPDATE mcp_imports SET status='rejected' WHERE id=$1", id); err != nil {
		return err
	}
	return dbtx.Commit(ctx)
}

func parseMCPDate(raw string, loc *time.Location) (time.Time, error) {
	if raw == "" {
		return time.Time{}, nil
	}
	date, err := time.ParseInLocation(time.DateOnly, raw, loc)
	if err != nil || date.Year() < 1 || date.Format(time.DateOnly) != raw {
		return time.Time{}, txInputError("Tanggal harus dalam format YYYY-MM-DD.")
	}
	return date, nil
}
