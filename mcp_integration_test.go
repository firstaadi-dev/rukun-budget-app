package main

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"net/http/httptest"
	"net/url"
	"os"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/jackc/pgx/v5/pgxpool"
	mcpauth "github.com/modelcontextprotocol/go-sdk/auth"
	"github.com/modelcontextprotocol/go-sdk/mcp"
)

type mcpTestTransport struct{ token string }

func (tr mcpTestTransport) RoundTrip(r *http.Request) (*http.Response, error) {
	r = r.Clone(r.Context())
	r.Header.Set("Authorization", "Bearer "+tr.token)
	return http.DefaultTransport.RoundTrip(r)
}

func TestMCPIntegration(t *testing.T) {
	dsn := os.Getenv("TEST_DATABASE_URL")
	if dsn == "" {
		t.Skip("TEST_DATABASE_URL not set")
	}
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()
	pool, err := pgxpool.New(ctx, dsn)
	if err != nil {
		t.Fatal(err)
	}
	defer pool.Close()
	if err := migrate(ctx, pool); err != nil {
		t.Fatal(err)
	}
	store := &Store{db: pool, loc: time.UTC}
	createSpace := func(name string) (int64, int64) {
		t.Helper()
		uid := fmt.Sprintf("%s-%d", name, time.Now().UnixNano())
		userID, err := store.CreateFirebaseUser(ctx, uid, uid+"@example.test", name)
		if err != nil {
			t.Fatal(err)
		}
		space, err := store.CreateFamilyForUser(ctx, userID, name, newSignupCode())
		if err != nil {
			t.Fatal(err)
		}
		if err := store.MarkFirebaseEmailVerified(ctx, uid); err != nil {
			t.Fatal(err)
		}
		return userID, space.ID
	}
	userID, familyID := createSpace("mcp-primary")
	otherID, otherFamily := createSpace("mcp-other")
	defer func() {
		pool.Exec(ctx, "DELETE FROM families WHERE id IN ($1,$2)", familyID, otherFamily)
		pool.Exec(ctx, "DELETE FROM users WHERE id IN ($1,$2)", userID, otherID)
	}()
	makeWallet := func(family int64, name string) int64 {
		t.Helper()
		id, err := store.CreateWallet(ctx, family, Wallet{Name: name, Type: "bank", Currency: "IDR", InitialMinor: 100})
		if err != nil {
			t.Fatal(err)
		}
		return id
	}
	wallet := makeWallet(familyID, "Wallet Utama")
	savings := makeWallet(familyID, "Tabungan")
	otherWallet := makeWallet(otherFamily, "Wallet Rahasia")
	if err := store.EnsureCategory(ctx, familyID, "expense", "Belanja"); err != nil {
		t.Fatal(err)
	}
	if err := store.EnsureCategory(ctx, familyID, "income", "Gaji"); err != nil {
		t.Fatal(err)
	}
	privateTx, err := store.CreateTx(ctx, otherFamily, Tx{Kind: "expense", WalletID: otherWallet, WalletCur: "IDR", Category: "Belanja",
		AmountMinor: 1, Date: store.today(), Note: "private fixture"}, otherID)
	if err != nil {
		t.Fatal(err)
	}
	session := newToken()
	if err := store.CreateSession(ctx, session, userID, time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}

	server := httptest.NewUnstartedServer(nil)
	issuer := "http://" + server.Listener.Addr().String()
	app := &App{store: store, loc: time.UTC, pages: parsePages(), base: "IDR", publicURL: issuer}
	server.Config.Handler = app.routes()
	server.Start()
	defer server.Close()

	httpClient := &http.Client{CheckRedirect: func(*http.Request, []*http.Request) error { return http.ErrUseLastResponse }}
	request := func(method, path string, form url.Values, cookie bool, bearer, origin string) (int, http.Header, string) {
		t.Helper()
		r, err := http.NewRequestWithContext(ctx, method, issuer+path, strings.NewReader(form.Encode()))
		if err != nil {
			t.Fatal(err)
		}
		if form != nil {
			r.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		}
		if cookie {
			r.AddCookie(&http.Cookie{Name: sessionCookie, Value: session})
		}
		if origin != "" {
			r.Header.Set("Origin", origin)
		}
		if bearer != "" {
			r.Header.Set("Authorization", "Bearer "+bearer)
		}
		res, err := httpClient.Do(r)
		if err != nil {
			t.Fatal(err)
		}
		defer res.Body.Close()
		body, err := io.ReadAll(res.Body)
		if err != nil {
			t.Fatal(err)
		}
		return res.StatusCode, res.Header, string(body)
	}

	makeConnection := func(label, mode string) string {
		t.Helper()
		form := url.Values{"label": {label}, "mode": {mode}, "space_id": {strconv.FormatInt(familyID, 10)}}
		status, headers, body := request("POST", "/pengaturan/integrasi", form, true, "", issuer)
		match := regexp.MustCompile(`id="mcp-token"[^>]+value="([A-Za-z0-9_-]{43})"`).FindStringSubmatch(body)
		if status != 200 || headers.Get("Cache-Control") != "no-store" || len(match) != 2 {
			t.Fatalf("Create %s connection status %d, form rendered %v", mode, status, len(match) == 2)
		}
		return match[1]
	}

	connect := func(token string) *mcp.ClientSession {
		t.Helper()
		client := mcp.NewClient(&mcp.Implementation{Name: "integration-test", Version: "1.0.0"}, nil)
		s, err := client.Connect(ctx, &mcp.StreamableClientTransport{Endpoint: issuer + "/mcp",
			HTTPClient: &http.Client{Transport: mcpTestTransport{token}}}, nil)
		if err != nil {
			t.Fatal(err)
		}
		t.Cleanup(func() { s.Close() })
		return s
	}
	call := func(s *mcp.ClientSession, name string, args any, expectError bool) (*mcp.CallToolResult, error) {
		resp, err := s.CallTool(ctx, &mcp.CallToolParams{Name: name, Arguments: args})
		if err == nil && resp.IsError != expectError {
			err = fmt.Errorf("%s returned tool error=%v, expected %v: %v", name, resp.IsError, expectError, resp.GetError())
		}
		return resp, err
	}
	run := func(s *mcp.ClientSession, name string, args any, expectError bool) *mcp.CallToolResult {
		t.Helper()
		resp, err := call(s, name, args, expectError)
		if err != nil {
			t.Fatal(err)
		}
		return resp
	}
	decode := func(result *mcp.CallToolResult, target any) {
		t.Helper()
		raw, err := json.Marshal(result.StructuredContent)
		if err != nil {
			t.Fatal(err)
		}
		if err := json.Unmarshal(raw, target); err != nil {
			t.Fatal(err)
		}
	}

	if status, _, _ := request("GET", "/mcp", nil, true, "", ""); status != 401 {
		t.Fatalf("cookie-only MCP call status %d", status)
	}

	if python := os.Getenv("UX_BROWSER_PYTHON"); python != "" {
		cmd := exec.CommandContext(ctx, python, "scripts/mcp_flow_test.py", issuer, sessionCookie)
		cmd.Env = append(os.Environ(), "RUKUN_MCP_FIXTURE_SESSION="+session)
		output, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("MCP browser flow: %v\n%s", err, output)
		}
		t.Log(string(output))
	}

	readToken := makeConnection("Read agent", "read")
	if status, _, _ := request("GET", "/mcp", nil, false, readToken, "https://example.test"); status != 403 {
		t.Fatalf("cross-origin MCP status %d", status)
	}
	// Prod sits behind a proxy that connects over loopback with the public Host.
	proxied, _ := http.NewRequestWithContext(ctx, "POST", issuer+"/mcp", strings.NewReader(`{"jsonrpc":"2.0","id":1,"method":"tools/list"}`))
	proxied.Host = "rukun.example"
	proxied.Header.Set("Authorization", "Bearer "+readToken)
	proxied.Header.Set("Content-Type", "application/json")
	proxied.Header.Set("Accept", "application/json, text/event-stream")
	if res, err := http.DefaultClient.Do(proxied); err != nil || res.StatusCode != 200 {
		t.Fatalf("proxied MCP request: %v %v", res.Status, err)
	}
	read := connect(readToken)
	tools, err := read.ListTools(ctx, nil)
	if err != nil || len(tools.Tools) != 10 {
		t.Fatalf("tools/list: %v, %v", tools, err)
	}
	var wallets mcpWalletList
	decode(run(read, "list_wallets", struct{}{}, false), &wallets)
	if len(wallets.Wallets) != 2 || wallets.Wallets[0].BalanceMinor != 100 || wallets.Wallets[0].MinorDigits != 2 {
		t.Fatalf("wallet scope: %+v", wallets)
	}
	run(read, "get_transaction", mcpTxID{ID: privateTx}, true)
	today := store.today().Format(time.DateOnly)
	expense := mcpTxInput{Kind: "expense", Date: today, WalletID: wallet, AmountMinor: 30, Category: "Belanja", Note: "kopi"}
	run(read, "create_transaction", expense, true)

	write := connect(makeConnection("Write agent", "write"))
	var created mcpTx
	decode(run(write, "create_transaction", expense, false), &created)
	if created.ID == 0 || created.Wallet != "Wallet Utama" || created.Amount != "Rp0,30" || created.Category != "Belanja" {
		t.Fatalf("create expense: %+v", created)
	}
	run(write, "create_transaction", mcpTxInput{Kind: "income", Date: today, WalletID: savings, AmountMinor: 50, Category: "Gaji"}, false)
	var transfer mcpTx
	decode(run(write, "create_transaction", mcpTxInput{Kind: "transfer", Date: today, WalletID: wallet, ToWalletID: savings,
		AmountMinor: 20, AdminFeeMinor: 2}, false), &transfer)
	if transfer.AmountInMinor != 18 || transfer.AdminFeeMinor != 2 || transfer.ToWalletID != savings {
		t.Fatalf("create transfer: %+v", transfer)
	}
	for _, bad := range []mcpTxInput{
		{Kind: "expense", Date: today, WalletID: otherWallet, AmountMinor: 1, Category: "Belanja"}, // another space
		{Kind: "expense", Date: today, WalletID: wallet, AmountMinor: 1, Category: "Tidak ada"},
		{Kind: "debt_in", Date: today, WalletID: wallet, AmountMinor: 1},
		{Kind: "expense", Date: today, WalletID: wallet, AmountMinor: 51, Category: "Belanja"}, // only 50 left
	} {
		run(write, "create_transaction", bad, true)
	}

	// Two individually affordable expenses must not both spend the remaining 50.
	var wg sync.WaitGroup
	results := make([]*mcp.CallToolResult, 2)
	callErrors := make([]error, len(results))
	for i := range results {
		wg.Go(func() {
			results[i], callErrors[i] = write.CallTool(ctx, &mcp.CallToolParams{Name: "create_transaction", Arguments: expense})
		})
	}
	wg.Wait()
	successes := 0
	for i, result := range results {
		if callErrors[i] != nil {
			t.Fatal(callErrors[i])
		}
		if !result.IsError {
			successes++
		}
	}
	if successes != 1 {
		t.Fatalf("expected one affordable expense, got %d", successes)
	}

	update := mcpTxUpdate{ID: created.ID, mcpTxInput: expense}
	update.AmountMinor, update.Note = 35, "kopi susu"
	var updated mcpTx
	decode(run(write, "update_transaction", update, false), &updated)
	if updated.ID != created.ID || updated.AmountMinor != 35 || updated.Note != "kopi susu" {
		t.Fatalf("update: %+v", updated)
	}
	update.AmountMinor = 1000
	run(write, "update_transaction", update, true) // exceeds balance
	update.AmountMinor, update.Kind, update.Category = 35, "income", "Gaji"
	run(write, "update_transaction", update, true) // kind is fixed
	run(read, "update_transaction", update, true)
	run(write, "update_transaction", mcpTxUpdate{ID: privateTx, mcpTxInput: expense}, true)

	run(write, "delete_transaction", mcpTxID{ID: privateTx}, true)
	run(write, "delete_transaction", mcpTxID{ID: transfer.ID}, false)
	run(write, "get_transaction", mcpTxID{ID: transfer.ID}, true)

	var page mcpTxPage
	decode(run(read, "list_transactions", mcpTxFilter{Limit: 1}, false), &page)
	if len(page.Transactions) != 1 || page.Next == nil {
		t.Fatalf("pagination first page: %+v", page)
	}
	var next mcpTxPage
	decode(run(read, "list_transactions", mcpTxFilter{Limit: 1, Before: page.Next}, false), &next)
	if len(next.Transactions) != 1 || next.Transactions[0].ID == page.Transactions[0].ID {
		t.Fatalf("pagination second page: %+v", next)
	}

	// Hutang piutang. Saldo kini: wallet 35, savings 150.
	loan := mcpRecordDebt{Kind: "loan_out", Party: "Budi", DueOn: today,
		mcpDebtInput: mcpDebtInput{Date: today, WalletID: savings, AmountMinor: 40}}
	run(read, "record_debt", loan, true)
	var debt mcpDebtResult
	debt = mcpDebtResult{}
	decode(run(write, "record_debt", loan, false), &debt)
	budi := debt.Party
	if debt.Transaction.Kind != "loan_out" || debt.Transaction.Party != "Budi" || budi.DueOn != today ||
		len(budi.Balances) != 1 || budi.Balances[0].ReceivableMinor != 40 {
		t.Fatalf("record loan: %+v", debt)
	}
	borrow := mcpRecordDebt{Kind: "debt_in", Party: "Sari", mcpDebtInput: mcpDebtInput{Date: today, Currency: "IDR", AmountMinor: 70}}
	debt = mcpDebtResult{}
	decode(run(write, "record_debt", borrow, false), &debt)
	sari := debt.Party
	if debt.Transaction.WalletID != 0 || sari.Balances[0].DebtMinor != 70 {
		t.Fatalf("record walletless debt: %+v", debt)
	}
	for _, bad := range []mcpRecordDebt{
		{Kind: "loan_out", Party: "Budi", mcpDebtInput: mcpDebtInput{Date: today, WalletID: wallet, AmountMinor: 1000}}, // balance
		{Kind: "loan_out", Party: "Budi", mcpDebtInput: mcpDebtInput{Date: today, WalletID: otherWallet, AmountMinor: 1}},
		{Kind: "debt_in", Party: "Sari", mcpDebtInput: mcpDebtInput{Date: today, AmountMinor: 1}}, // no wallet, no currency
		{Kind: "debt_pay", Party: "Sari", mcpDebtInput: mcpDebtInput{Date: today, Currency: "IDR", AmountMinor: 1}},
		{Kind: "debt_in", Party: "S", mcpDebtInput: mcpDebtInput{Date: today, Currency: "IDR", AmountMinor: 1}},
	} {
		run(write, "record_debt", bad, true)
	}
	var parties mcpPartyList
	decode(run(read, "list_debts", struct{}{}, false), &parties)
	if len(parties.Parties) != 2 {
		t.Fatalf("list debts: %+v", parties)
	}

	pay := mcpPayDebt{PartyID: sari.ID, Direction: "debt", mcpDebtInput: mcpDebtInput{Date: today, WalletID: wallet, AmountMinor: 71}}
	run(write, "pay_debt", pay, true) // more than owed
	pay.AmountMinor = 20
	debt = mcpDebtResult{}
	decode(run(write, "pay_debt", pay, false), &debt)
	if debt.Transaction.Kind != "debt_pay" || debt.Party.Balances[0].DebtMinor != 50 {
		t.Fatalf("pay debt: %+v", debt)
	}
	payment := debt.Transaction.ID
	debt = mcpDebtResult{}
	decode(run(write, "pay_debt", mcpPayDebt{PartyID: budi.ID, Direction: "receivable",
		mcpDebtInput: mcpDebtInput{Date: today, WalletID: savings, AmountMinor: 45}}, false), &debt)
	if debt.Transaction.AmountMinor != 40 || debt.ExcessIncomeMinor != 5 || len(debt.Party.Balances) != 0 {
		t.Fatalf("overpaid receivable: %+v", debt)
	}
	run(write, "pay_debt", mcpPayDebt{PartyID: budi.ID + sari.ID, Direction: "debt",
		mcpDebtInput: mcpDebtInput{Date: today, Currency: "IDR", AmountMinor: 1}}, true)
	run(write, "update_transaction", mcpTxUpdate{ID: payment, mcpTxInput: expense}, true)
	run(write, "delete_transaction", mcpTxID{ID: payment}, false)
	parties = mcpPartyList{}
	decode(run(read, "list_debts", struct{}{}, false), &parties)
	for _, p := range parties.Parties {
		if p.ID == sari.ID && p.Balances[0].DebtMinor != 70 {
			t.Fatalf("deleted payment still counted: %+v", p)
		}
	}

	var readGrantID int64
	if err := pool.QueryRow(ctx, "SELECT id FROM mcp_connections WHERE token_hash=$1", mcpHash(readToken)).Scan(&readGrantID); err != nil {
		t.Fatal(err)
	}
	if status, _, _ := request("POST", fmt.Sprintf("/pengaturan/integrasi/koneksi/%d/cabut", readGrantID), nil, true, "", issuer); status != 303 {
		t.Fatalf("revoking connection: %d", status)
	}
	if status, _, _ := request("GET", "/mcp", nil, false, readToken, ""); status != 401 {
		t.Fatalf("revoked connection still accessible: %d", status)
	}
	if _, err := app.verifyMCPToken(ctx, session, nil); !errors.Is(err, mcpauth.ErrInvalidToken) {
		t.Fatalf("web session accepted as MCP credentials: %v", err)
	}

	if _, err := pool.Exec(ctx, `INSERT INTO user_spaces(user_id,family_id,display_name) VALUES ($1,$2,'Anggota uji')`, otherID, familyID); err != nil {
		t.Fatal(err)
	}
	session = newToken()
	if err := store.CreateSession(ctx, session, otherID, time.Now().Add(time.Hour)); err != nil {
		t.Fatal(err)
	}
	if err := store.SetSessionSpace(ctx, session, otherID, familyID); err != nil {
		t.Fatal(err)
	}
	memberToken := makeConnection("Member agent", "read")
	if err := store.SetMemberActive(ctx, familyID, otherID, false); err != nil {
		t.Fatal(err)
	}
	if err := store.SetMemberActive(ctx, familyID, otherID, true); err != nil {
		t.Fatal(err)
	}
	if status, _, _ := request("GET", "/mcp", nil, false, memberToken, ""); status != 401 {
		t.Fatalf("a disabled member's grant became active again: %d", status)
	}
}
