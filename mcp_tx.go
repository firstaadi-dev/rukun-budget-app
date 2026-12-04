package main

import (
	"context"
	"errors"
	"strings"
	"time"

	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type mcpTxInput struct {
	Kind          string `json:"kind" jsonschema:"expense, income or transfer"`
	Date          string `json:"date" jsonschema:"Transaction date in YYYY-MM-DD format"`
	Time          string `json:"time,omitempty" jsonschema:"Optional time in HH:MM format"`
	WalletID      int64  `json:"wallet_id" jsonschema:"Wallet ID from list_wallets; the source wallet for a transfer"`
	AmountMinor   int64  `json:"amount_minor" jsonschema:"Positive integer in the wallet currency's minor unit; for a transfer, the amount leaving the source wallet including any admin fee"`
	Category      string `json:"category,omitempty" jsonschema:"Existing category name from list_categories for this kind; required for expense and income, ignored for transfer"`
	Note          string `json:"note,omitempty"`
	ToWalletID    int64  `json:"to_wallet_id,omitempty" jsonschema:"Transfer only: destination wallet ID"`
	AmountInMinor int64  `json:"amount_in_minor,omitempty" jsonschema:"Transfer only: amount received in the destination currency's minor unit. Required across currencies; defaults to amount_minor minus admin_fee_minor"`
	AdminFeeMinor int64  `json:"admin_fee_minor,omitempty" jsonschema:"Transfer only: fee in the source currency's minor unit, included in amount_minor"`
}

type mcpTxUpdate struct {
	ID int64 `json:"id"`
	mcpTxInput
}

type mcpTxID struct {
	ID int64 `json:"id"`
}

type mcpDeleted struct {
	ID      int64 `json:"id"`
	Deleted bool  `json:"deleted"`
}

// mcpEditable: hanya jenis yang tidak membawa catatan lain. Hutang dicatat
// lewat record_debt/pay_debt dan boleh dihapus; investasi menyentuh lot, jadi
// tetap lewat aplikasi.
var mcpEditable = map[string]bool{"expense": true, "income": true, "transfer": true}
var mcpDeletable = map[string]bool{"expense": true, "income": true, "transfer": true,
	"debt_in": true, "debt_pay": true, "loan_out": true, "loan_in": true}

func mcpCanWrite(c mcpConnection) error {
	if c.Mode != "write" {
		return txInputError("Koneksi ini hanya punya izin baca.")
	}
	return nil
}

// mcpBuildTx memvalidasi isian agent dengan aturan yang sama seperti form transaksi.
func (s *Store) mcpBuildTx(ctx context.Context, familyID, userID int64, in mcpTxInput) (Tx, error) {
	if !mcpEditable[in.Kind] {
		return Tx{}, txInputError("Jenis transaksi harus expense, income atau transfer.")
	}
	date, err := parseMCPDate(in.Date, s.loc)
	if err != nil || date.IsZero() {
		return Tx{}, txInputError("Tanggal transaksi harus dalam format YYYY-MM-DD.")
	}
	if in.Time != "" {
		if _, err := time.Parse("15:04", in.Time); err != nil {
			return Tx{}, txInputError("Jam harus dalam format HH:MM.")
		}
	}
	if len(in.Note) > 2000 || len(in.Category) > 200 || strings.ContainsRune(in.Note+in.Category, 0) {
		return Tx{}, txInputError("Kategori atau catatan terlalu panjang.")
	}
	if in.AmountMinor <= 0 || in.AmountMinor > 1<<53-1 || in.AmountInMinor < 0 || in.AdminFeeMinor < 0 {
		return Tx{}, txInputError("Nominal harus bilangan bulat positif dalam satuan terkecil mata uang.")
	}
	from, err := s.mcpWallet(ctx, familyID, in.WalletID)
	if err != nil {
		return Tx{}, err
	}
	t := Tx{Kind: in.Kind, Date: date, OccurredTime: in.Time, WalletID: from.ID, WalletName: from.Name,
		WalletCur: from.Currency, AmountMinor: in.AmountMinor, Note: strings.TrimSpace(in.Note), RecorderID: userID}
	if in.Kind != "transfer" {
		t.Category = in.Category
		return t, validateTxCategory(ctx, s.db, familyID, in.Kind, in.Category)
	}

	if in.ToWalletID == from.ID {
		return Tx{}, txInputError("Dompet asal dan tujuan tidak boleh sama.")
	}
	to, err := s.mcpWallet(ctx, familyID, in.ToWalletID)
	if err != nil {
		return Tx{}, err
	}
	t.ToWalletID, t.ToWalletName, t.ToWalletCur = to.ID, to.Name, to.Currency
	t.AmountInMino, t.AdminFee = in.AmountInMinor, in.AdminFeeMinor
	switch same := from.Currency == to.Currency; {
	case same && t.AmountInMino == 0:
		t.AmountInMino = t.AmountMinor - t.AdminFee
	case same:
		t.AdminFee = t.AmountMinor - t.AmountInMino
	case t.AmountInMino == 0:
		return Tx{}, txInputError("Transfer beda mata uang memerlukan amount_in_minor.")
	}
	if t.AmountInMino <= 0 || t.AdminFee < 0 || t.AdminFee >= t.AmountMinor {
		return Tx{}, txInputError("Biaya admin harus nol atau lebih, dan lebih kecil dari amount_minor.")
	}
	return t, nil
}

func (s *Store) mcpWallet(ctx context.Context, familyID, id int64) (Wallet, error) {
	w, err := s.wallet(ctx, s.db, familyID, id)
	if errors.Is(err, ErrNotFound) {
		return w, txInputError("Dompet tidak ditemukan. Pilih ID dari list_wallets.")
	}
	// ponytail: ikut menolak ubahan transaksi lama di dompet nonaktif; aplikasi
	// web masih bisa mengubahnya kalau perlu.
	if err == nil && w.Archived {
		return w, txInputError("Dompet ini sudah dinonaktifkan. Pilih ID dari list_wallets.")
	}
	return w, err
}

// mcpEditableTx mengambil transaksi yang boleh diubah atau dihapus agent.
func (s *Store) mcpEditableTx(ctx context.Context, familyID, id int64, kinds map[string]bool) (Tx, error) {
	if id <= 0 {
		return Tx{}, ErrNotFound
	}
	old, err := s.Transaction(ctx, familyID, id)
	if err == nil && !kinds[old.Kind] {
		return old, txInputError("Transaksi ini hanya bisa diubah dari aplikasi Rukun.")
	}
	return old, err
}

// mcpUpdateTx mengunci dompet lalu memeriksa saldo di transaksi database yang
// sama dengan penyimpanannya, seperti createTxs.
func (s *Store) mcpUpdateTx(ctx context.Context, familyID int64, t, old Tx) error {
	dbtx, err := s.db.Begin(ctx)
	if err != nil {
		return err
	}
	defer dbtx.Rollback(context.WithoutCancel(ctx))
	if err := lockWallet(ctx, dbtx, familyID, t.WalletID); err != nil {
		return err
	}
	wallet, err := s.wallet(ctx, dbtx, familyID, t.WalletID)
	if err != nil {
		return err
	}
	if err := checkWalletBalance(wallet, t, old, s.today(), old.ID); err != nil {
		return err
	}
	if err := updateTx(ctx, dbtx, familyID, t); err != nil {
		return err
	}
	return dbtx.Commit(ctx)
}

func (a *App) mcpCreateTransaction(ctx context.Context, req *mcp.CallToolRequest, in mcpTxInput) (*mcp.CallToolResult, mcpTx, error) {
	c := mcpGrant(req)
	if err := mcpCanWrite(c); err != nil {
		return nil, mcpTx{}, err
	}
	t, err := a.store.mcpBuildTx(ctx, c.FamilyID, c.UserID, in)
	if err != nil {
		return nil, mcpTx{}, mcpToolError(err)
	}
	id, err := a.store.createTxs(ctx, c.FamilyID, []Tx{t}, c.UserID, &t)
	if err != nil {
		return nil, mcpTx{}, mcpToolError(err)
	}
	return a.mcpGetTransaction(ctx, req, mcpTxID{ID: id})
}

func (a *App) mcpUpdateTransaction(ctx context.Context, req *mcp.CallToolRequest, in mcpTxUpdate) (*mcp.CallToolResult, mcpTx, error) {
	c := mcpGrant(req)
	if err := mcpCanWrite(c); err != nil {
		return nil, mcpTx{}, err
	}
	old, err := a.store.mcpEditableTx(ctx, c.FamilyID, in.ID, mcpEditable)
	if err != nil {
		return nil, mcpTx{}, mcpToolError(err)
	}
	if in.Kind != old.Kind {
		return nil, mcpTx{}, txInputError("Jenis transaksi tidak bisa diubah. Hapus lalu buat ulang.")
	}
	t, err := a.store.mcpBuildTx(ctx, c.FamilyID, c.UserID, in.mcpTxInput)
	if err != nil {
		return nil, mcpTx{}, mcpToolError(err)
	}
	t.ID, t.RecorderID = old.ID, old.RecorderID
	if err := a.store.mcpUpdateTx(ctx, c.FamilyID, t, old); err != nil {
		return nil, mcpTx{}, mcpToolError(err)
	}
	return a.mcpGetTransaction(ctx, req, mcpTxID{ID: old.ID})
}

func (a *App) mcpDeleteTransaction(ctx context.Context, req *mcp.CallToolRequest, in mcpTxID) (*mcp.CallToolResult, mcpDeleted, error) {
	c := mcpGrant(req)
	if err := mcpCanWrite(c); err != nil {
		return nil, mcpDeleted{}, err
	}
	old, err := a.store.mcpEditableTx(ctx, c.FamilyID, in.ID, mcpDeletable)
	if err == nil {
		err = a.store.DeleteTx(ctx, c.FamilyID, old.ID)
	}
	if err != nil {
		return nil, mcpDeleted{}, mcpToolError(err)
	}
	return nil, mcpDeleted{ID: old.ID, Deleted: true}, nil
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
