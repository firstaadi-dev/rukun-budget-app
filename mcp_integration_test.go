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
	otherWallet := makeWallet(otherFamily, "Wallet Rahasia")
	if err := store.EnsureCategory(ctx, familyID, "expense", "Belanja"); err != nil {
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

	makeConnection := func(label, mode, source string) string {
		t.Helper()
		form := url.Values{"label": {label}, "mode": {mode}, "source": {source}, "wallet": {strconv.FormatInt(wallet, 10)},
			"space_id": {strconv.FormatInt(familyID, 10)}}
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
		cmd := exec.CommandContext(ctx, python, "scripts/mcp_flow_test.py", issuer, sessionCookie,
			strconv.FormatInt(wallet, 10))
		cmd.Env = append(os.Environ(), "RUKUN_MCP_FIXTURE_SESSION="+session)
		output, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("MCP browser flow: %v\n%s", err, output)
		}
		t.Log(string(output))
	}

	readToken := makeConnection("Read agent", "read", "")
	if status, _, _ := request("GET", "/mcp", nil, false, readToken, "https://example.test"); status != 403 {
		t.Fatalf("cross-origin MCP status %d", status)
	}
	read := connect(readToken)
	tools, err := read.ListTools(ctx, nil)
	if err != nil || len(tools.Tools) != 6 {
		t.Fatalf("tools/list: %v, %v", tools, err)
	}
	var wallets mcpWalletList
	decode(run(read, "list_wallets", struct{}{}, false), &wallets)
	if len(wallets.Wallets) != 1 || wallets.Wallets[0].ID != wallet {
		t.Fatalf("wallet scope: %+v", wallets)
	}
	run(read, "get_transaction", map[string]int64{"id": privateTx}, true)
	today := store.today().Format(time.DateOnly)
	input := mcpImportInput{ExternalID: "row-1", Kind: "expense", Date: today, Currency: "IDR", AmountMinor: 55, Category: "Belanja"}
	run(read, "submit_import", input, true)

	review := connect(makeConnection("Review agent", "review", "file-csv"))
	var pending mcpImportResult
	decode(run(review, "submit_import", input, false), &pending)
	if pending.Status != "pending" || pending.TransactionID != nil {
		t.Fatalf("review posted without approval: %+v", pending)
	}
	if status, _, body := request("GET", "/pengaturan/integrasi", nil, true, "", ""); status != 200 || !strings.Contains(body, "row-1") {
		t.Fatalf("pending import absent from settings: %d", status)
	}
	reviewPath := fmt.Sprintf("/pengaturan/integrasi/impor/%d", pending.ID)
	if status, _, _ := request("POST", reviewPath, url.Values{"decision": {"approve"}}, true, "", issuer); status != 303 {
		t.Fatalf("approval status %d", status)
	}
	var posted mcpImportResult
	decode(run(review, "submit_import", input, false), &posted)
	if posted.ID != pending.ID || posted.Status != "posted" || posted.TransactionID == nil {
		t.Fatalf("approval was not reflected on retry: %+v", posted)
	}
	input.ExternalID = "row-2"
	input.AmountMinor = 1
	var rejected mcpImportResult
	decode(run(review, "submit_import", input, false), &rejected)
	if status, _, _ := request("POST", fmt.Sprintf("/pengaturan/integrasi/impor/%d", rejected.ID), url.Values{"decision": {"reject"}}, true, "", issuer); status != 303 {
		t.Fatalf("rejection status %d", status)
	}
	decode(run(review, "submit_import", input, false), &rejected)
	if rejected.Status != "rejected" || rejected.TransactionID != nil {
		t.Fatalf("rejected import: %+v", rejected)
	}

	auto := connect(makeConnection("Auto agent", "auto", "bank-feed"))
	input.ExternalID = "bank-1"
	input.AmountMinor = 30
	var wg sync.WaitGroup
	results := make([]*mcp.CallToolResult, 2)
	callErrors := make([]error, len(results))
	for i := range results {
		wg.Go(func() {
			results[i], callErrors[i] = call(auto, "submit_import", input, false)
		})
	}
	wg.Wait()
	var first, retry mcpImportResult
	for _, err := range callErrors {
		if err != nil {
			t.Fatal(err)
		}
	}
	decode(results[0], &first)
	decode(results[1], &retry)
	if first.Status != "posted" || first.ID != retry.ID || first.TransactionID == nil || retry.TransactionID == nil || *first.TransactionID != *retry.TransactionID {
		t.Fatalf("concurrent retry created inconsistent entries: %+v, %+v", first, retry)
	}
	input.AmountMinor++
	run(auto, "submit_import", input, true)
	input.ExternalID = "bank-2"
	run(auto, "submit_import", input, true) // Only 15 remains.
	var page mcpTxPage
	decode(run(read, "list_transactions", mcpTxFilter{Limit: 1}, false), &page)
	if len(page.Transactions) != 1 || page.Next == nil {
		t.Fatalf("pagination first page: %+v", page)
	}
	var next mcpTxPage
	decode(run(read, "list_transactions", mcpTxFilter{Limit: 1, Before: page.Next}, false), &next)
	if len(next.Transactions) != 1 || next.Next != nil || next.Transactions[0].ID == page.Transactions[0].ID {
		t.Fatalf("pagination second page: %+v", next)
	}

	// Two individually affordable imports must not both spend the remaining balance.
	input.AmountMinor = 10
	for i := range results {
		candidate := input
		candidate.ExternalID = fmt.Sprintf("parallel-%d", i)
		wg.Go(func() {
			results[i], callErrors[i] = auto.CallTool(ctx, &mcp.CallToolParams{Name: "submit_import", Arguments: candidate})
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
		t.Fatalf("expected one affordable import, got %d", successes)
	}
	if err := store.DeleteTx(ctx, familyID, *first.TransactionID); err != nil {
		t.Fatal(err)
	}
	input.ExternalID, input.AmountMinor = "bank-1", 30
	var deleted mcpImportResult
	decode(run(auto, "submit_import", input, false), &deleted)
	if deleted.Status != "deleted" || deleted.TransactionID != nil || deleted.ID != first.ID {
		t.Fatalf("retry recreated a deleted transaction: %+v", deleted)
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
	memberToken := makeConnection("Member agent", "read", "")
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
