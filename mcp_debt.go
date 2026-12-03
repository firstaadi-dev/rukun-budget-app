package main

import (
	"context"
	"strings"
	"time"

	"github.com/jackc/pgx/v5/pgtype"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type mcpDebtBalance struct {
	Currency        string `json:"currency"`
	DebtMinor       int64  `json:"debt_minor" jsonschema:"What we still owe this party"`
	Debt            string `json:"debt"`
	ReceivableMinor int64  `json:"receivable_minor" jsonschema:"What this party still owes us"`
	Receivable      string `json:"receivable"`
}

type mcpParty struct {
	ID              int64            `json:"id"`
	Name            string           `json:"name"`
	Note            string           `json:"note,omitempty"`
	Hidden          bool             `json:"hidden,omitempty"`
	DueOn           string           `json:"due_on,omitempty"`
	PaymentWalletID int64            `json:"payment_wallet_id,omitempty" jsonschema:"Wallet planned for settling this party"`
	Balances        []mcpDebtBalance `json:"balances" jsonschema:"Outstanding amounts per currency; empty when settled"`
}

type mcpPartyList struct {
	Parties []mcpParty `json:"parties"`
}

type mcpDebtInput struct {
	Date        string `json:"date" jsonschema:"Date in YYYY-MM-DD format"`
	Time        string `json:"time,omitempty" jsonschema:"Optional time in HH:MM format"`
	WalletID    int64  `json:"wallet_id,omitempty" jsonschema:"Wallet ID from list_wallets that the money moved through. Omit when no wallet was touched"`
	Currency    string `json:"currency,omitempty" jsonschema:"Currency code such as IDR; required only without wallet_id, otherwise the wallet's currency is used"`
	AmountMinor int64  `json:"amount_minor" jsonschema:"Positive integer in the currency's minor unit"`
	Note        string `json:"note,omitempty"`
}

type mcpRecordDebt struct {
	Kind  string `json:"kind" jsonschema:"debt_in when we borrow from the party, loan_out when we lend to the party"`
	Party string `json:"party" jsonschema:"Party name; reuses the party from list_debts with this exact name or creates it"`
	DueOn string `json:"due_on,omitempty" jsonschema:"Optional due date in YYYY-MM-DD format for the party"`
	mcpDebtInput
}

type mcpPayDebt struct {
	PartyID   int64  `json:"party_id" jsonschema:"Party ID from list_debts"`
	Direction string `json:"direction" jsonschema:"debt when we pay what we owe, receivable when the party pays us back"`
	mcpDebtInput
}

type mcpDebtResult struct {
	Transaction       mcpTx    `json:"transaction"`
	ExcessIncomeMinor int64    `json:"excess_income_minor,omitempty" jsonschema:"Overpaid receivable amount recorded as income in category Profit Piutang"`
	Party             mcpParty `json:"party"`
}

var mcpPayKind = map[string]string{"debt": "debt_pay", "receivable": "loan_in"}

func mcpPartyView(p Party) mcpParty {
	out := mcpParty{ID: p.ID, Name: p.Name, Note: p.Note, Hidden: p.Hidden,
		PaymentWalletID: p.PaymentWalletID, Balances: make([]mcpDebtBalance, 0, len(p.Saldo))}
	if p.DueOn.Valid {
		out.DueOn = p.DueOn.Time.Format(time.DateOnly)
	}
	for _, b := range p.Saldo {
		out.Balances = append(out.Balances, mcpDebtBalance{Currency: b.Currency,
			DebtMinor: b.HutangMinor, Debt: Format(b.HutangMinor, b.Currency),
			ReceivableMinor: b.PiutangMinor, Receivable: Format(b.PiutangMinor, b.Currency)})
	}
	return out
}

func (a *App) mcpListDebts(ctx context.Context, req *mcp.CallToolRequest, _ struct{}) (*mcp.CallToolResult, mcpPartyList, error) {
	parties, err := a.store.Parties(ctx, mcpGrant(req).FamilyID)
	if err != nil {
		return nil, mcpPartyList{}, mcpToolError(err)
	}
	out := mcpPartyList{Parties: make([]mcpParty, 0, len(parties))}
	for _, p := range parties {
		out.Parties = append(out.Parties, mcpPartyView(p))
	}
	return nil, out, nil
}

// mcpDebtTx memvalidasi kolom bersama hutang piutang, termasuk catatan tanpa dompet.
func (s *Store) mcpDebtTx(ctx context.Context, familyID, userID int64, kind string, in mcpDebtInput) (Tx, error) {
	date, err := parseMCPDate(in.Date, s.loc)
	if err != nil || date.IsZero() {
		return Tx{}, txInputError("Tanggal harus dalam format YYYY-MM-DD.")
	}
	if in.Time != "" {
		if _, err := time.Parse("15:04", in.Time); err != nil {
			return Tx{}, txInputError("Jam harus dalam format HH:MM.")
		}
	}
	if len(in.Note) > 2000 || strings.ContainsRune(in.Note, 0) {
		return Tx{}, txInputError("Catatan terlalu panjang.")
	}
	if in.AmountMinor <= 0 || in.AmountMinor > 1<<53-1 {
		return Tx{}, txInputError("Nominal harus bilangan bulat positif dalam satuan terkecil mata uang.")
	}
	t := Tx{Kind: kind, Date: date, OccurredTime: in.Time, AmountMinor: in.AmountMinor,
		Note: strings.TrimSpace(in.Note), RecorderID: userID}
	if in.WalletID == 0 {
		if !knownCurrency(in.Currency) {
			return Tx{}, txInputError("Isi currency yang dikenal untuk catatan tanpa dompet.")
		}
		t.WalletCur = in.Currency
		return t, nil
	}
	w, err := s.mcpWallet(ctx, familyID, in.WalletID)
	if err != nil {
		return Tx{}, err
	}
	t.WalletID, t.WalletName, t.WalletCur = w.ID, w.Name, w.Currency
	return t, nil
}

// mcpSaveDebt menyimpan lalu mengembalikan transaksi dan saldo pihak terbaru.
// Uang yang keluar dari dompet diperiksa saldonya di bawah kunci dompet.
func (a *App) mcpSaveDebt(ctx context.Context, c mcpConnection, txs []Tx) (mcpDebtResult, error) {
	var check *Tx
	if !txs[0].AddsBalance() && txs[0].HasWallet() {
		check = &txs[0]
	}
	id, err := a.store.createTxs(ctx, c.FamilyID, txs, c.UserID, check)
	if err != nil {
		return mcpDebtResult{}, mcpToolError(err)
	}
	var out mcpDebtResult
	if len(txs) > 1 {
		out.ExcessIncomeMinor = txs[1].AmountMinor
	}
	t, err := a.store.Transaction(ctx, c.FamilyID, id)
	if err != nil {
		return out, mcpToolError(err)
	}
	out.Transaction = mcpTransaction(t)
	p, err := a.store.Party(ctx, c.FamilyID, txs[0].PartyID)
	if err != nil {
		return out, mcpToolError(err)
	}
	out.Party = mcpPartyView(p)
	return out, nil
}

func (a *App) mcpRecordDebt(ctx context.Context, req *mcp.CallToolRequest, in mcpRecordDebt) (*mcp.CallToolResult, mcpDebtResult, error) {
	c := mcpGrant(req)
	if err := mcpCanWrite(c); err != nil {
		return nil, mcpDebtResult{}, err
	}
	if in.Kind != "debt_in" && in.Kind != "loan_out" {
		return nil, mcpDebtResult{}, txInputError("kind harus debt_in atau loan_out.")
	}
	name := strings.TrimSpace(in.Party)
	if len(name) < 2 || len(name) > 200 || strings.ContainsRune(name, 0) {
		return nil, mcpDebtResult{}, txInputError("Nama pihak harus 2 sampai 200 karakter.")
	}
	t, err := a.store.mcpDebtTx(ctx, c.FamilyID, c.UserID, in.Kind, in.mcpDebtInput)
	if err != nil {
		return nil, mcpDebtResult{}, mcpToolError(err)
	}
	var due time.Time
	if in.DueOn != "" {
		if due, err = parseMCPDate(in.DueOn, a.loc); err != nil {
			return nil, mcpDebtResult{}, err
		}
	}
	if t.PartyID, err = a.store.EnsureParty(ctx, c.FamilyID, name); err != nil {
		return nil, mcpDebtResult{}, mcpToolError(err)
	}
	t.PartyName = name
	if !due.IsZero() {
		p, err := a.store.Party(ctx, c.FamilyID, t.PartyID)
		if err != nil {
			return nil, mcpDebtResult{}, mcpToolError(err)
		}
		// insertTx menulis jatuh tempo dan rencana dompet bersama; rencana yang ada dipertahankan.
		t.SetPartyPlan, t.PartyDueOn, t.PartyPaymentWalletID = true, pgtype.Date{Time: due, Valid: true}, p.PaymentWalletID
	}
	out, err := a.mcpSaveDebt(ctx, c, []Tx{t})
	return nil, out, err
}

func (a *App) mcpPayDebt(ctx context.Context, req *mcp.CallToolRequest, in mcpPayDebt) (*mcp.CallToolResult, mcpDebtResult, error) {
	c := mcpGrant(req)
	if err := mcpCanWrite(c); err != nil {
		return nil, mcpDebtResult{}, err
	}
	kind, ok := mcpPayKind[in.Direction]
	if !ok {
		return nil, mcpDebtResult{}, txInputError("direction harus debt atau receivable.")
	}
	if in.PartyID <= 0 {
		return nil, mcpDebtResult{}, ErrNotFound
	}
	p, err := a.store.Party(ctx, c.FamilyID, in.PartyID)
	if err != nil {
		return nil, mcpDebtResult{}, mcpToolError(err)
	}
	t, err := a.store.mcpDebtTx(ctx, c.FamilyID, c.UserID, kind, in.mcpDebtInput)
	if err != nil {
		return nil, mcpDebtResult{}, mcpToolError(err)
	}
	t.PartyID, t.PartyName = p.ID, p.Name
	arah := map[string]string{"debt_pay": "hutang", "loan_in": "piutang"}[kind]
	// ponytail: sisa saldo dibaca di luar kunci, sama seperti form web; dua pelunasan
	// serentak bisa melewati sisa. Kunci baris pihak kalau itu pernah terjadi.
	txs, err := paymentTxs(p, t, arah)
	if err != nil {
		return nil, mcpDebtResult{}, txInputError(err.Error())
	}
	if len(txs) > 1 {
		if err := a.store.EnsureCategory(ctx, c.FamilyID, "income", txs[1].Category); err != nil {
			return nil, mcpDebtResult{}, mcpToolError(err)
		}
	}
	out, err := a.mcpSaveDebt(ctx, c, txs)
	return nil, out, err
}
