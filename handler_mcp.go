package main

import (
	"errors"
	"net/http"
	"regexp"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
)

var mcpSourceName = regexp.MustCompile(`^[a-z0-9][a-z0-9_-]{0,63}$`)

type mcpPendingImport struct {
	ID                     int64
	Source, Wallet, Amount string
	Input                  mcpImportInput
}

func setMCPPrivateHeaders(w http.ResponseWriter) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Referrer-Policy", "same-origin")
	w.Header().Set("X-Frame-Options", "DENY")
	w.Header().Set("Content-Security-Policy", "frame-ancestors 'none'")
}

func (a *App) mcpRoutes(mux *http.ServeMux) {
	mux.Handle("/mcp", a.mcpHandler())
	mux.Handle("GET /pengaturan/integrasi", a.requireFamily(a.mcpSettings))
	mux.Handle("POST /pengaturan/integrasi", a.requireFamily(a.createMCPConnection))
	mux.Handle("POST /pengaturan/integrasi/koneksi/{id}/cabut", a.requireFamily(a.revokeMCPConnection))
	mux.Handle("POST /pengaturan/integrasi/impor/{id}", a.requireFamily(a.mcpReview))
}

func (a *App) mcpSettings(w http.ResponseWriter, r *http.Request) {
	a.renderMCPSettings(w, r, "", "")
}

func (a *App) renderMCPSettings(w http.ResponseWriter, r *http.Request, token, message string) {
	setMCPPrivateHeaders(w)
	ctx, u := r.Context(), userFrom(r.Context())
	wallets, err := a.store.Wallets(ctx, u.FamilyID)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	d := map[string]any{
		"Title": "Integrasi", "HeaderBack": "/pengaturan", "Nav": "akun", "Wallets": wallets,
		"Token": token, "MCPError": message, "Endpoint": a.publicURL + "/mcp",
	}
	d["FormWallet"] = int64(0)
	if message != "" {
		d["FormLabel"] = r.PostForm.Get("label")
		d["FormMode"] = r.PostForm.Get("mode")
		d["FormSource"] = r.PostForm.Get("source")
		d["FormWallet"], _ = strconv.ParseInt(r.PostForm.Get("wallet"), 10, 64)
	}
	rows, err := a.store.db.Query(ctx, `
		SELECT id,label,mode,source,COALESCE(wallet_id,0),expires_at
		FROM mcp_connections WHERE user_id=$1 AND family_id=$2
		ORDER BY id DESC`, u.ID, u.FamilyID)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	connections, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (mcpConnection, error) {
		var c mcpConnection
		err := row.Scan(&c.ID, &c.Label, &c.Mode, &c.Source, &c.WalletID, &c.Expires)
		return c, err
	})
	if err != nil {
		a.fail(w, r, err)
		return
	}
	d["Connections"] = connections
	rows, err = a.store.db.Query(ctx, `
		SELECT i.id,i.source,COALESCE(w.name,'Dompet tidak tersedia'),i.payload
		FROM mcp_imports i LEFT JOIN wallets w ON w.family_id=i.family_id AND w.id=i.wallet_id
		WHERE i.user_id=$1 AND i.family_id=$2 AND i.status='pending' ORDER BY i.id LIMIT 50`, u.ID, u.FamilyID)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	pending, err := pgx.CollectRows(rows, func(row pgx.CollectableRow) (mcpPendingImport, error) {
		var item mcpPendingImport
		err := row.Scan(&item.ID, &item.Source, &item.Wallet, &item.Input)
		if err == nil {
			item.Amount = Format(item.Input.AmountMinor, item.Input.Currency)
		}
		return item, err
	})
	if err != nil {
		a.fail(w, r, err)
		return
	}
	d["Pending"] = pending
	saved := map[string]string{"revoked": "Akses koneksi dicabut.", "posted": "Transaksi impor disimpan.", "rejected": "Transaksi impor ditolak."}
	d["Status"] = saved[r.URL.Query().Get("ok")]
	a.render(w, r, "integrasi.html", d)
}

func (a *App) mcpConnectionFromForm(r *http.Request) (mcpConnection, error) {
	u := userFrom(r.Context())
	c := mcpConnection{UserID: u.ID, FamilyID: u.FamilyID, Mode: r.PostForm.Get("mode")}
	if r.PostForm.Get("space_id") != strconv.FormatInt(u.FamilyID, 10) {
		return c, txInputError("Ruang aktif berubah. Coba lagi dari ruang tujuan.")
	}
	c.Label = strings.TrimSpace(r.PostForm.Get("label"))
	if c.Label == "" || len(c.Label) > 100 || strings.ContainsRune(c.Label, 0) {
		return c, txInputError("Nama koneksi harus diisi, maksimal 100 byte.")
	}
	switch c.Mode {
	case "read":
	case "review", "auto":
		c.Source = strings.TrimSpace(r.PostForm.Get("source"))
		if !mcpSourceName.MatchString(c.Source) {
			return c, txInputError("Isi ID sumber dengan huruf kecil, angka, garis bawah atau tanda hubung. Maksimal 64 karakter.")
		}
		id, err := strconv.ParseInt(r.PostForm.Get("wallet"), 10, 64)
		if err != nil || id <= 0 {
			return c, txInputError("Pilih dompet tujuan.")
		}
		if _, err := a.store.Wallet(r.Context(), c.FamilyID, id); errors.Is(err, ErrNotFound) {
			return c, txInputError("Pilih dompet dari ruang ini.")
		} else if err != nil {
			return c, err
		}
		c.WalletID = id
	default:
		return c, txInputError("Pilih izin koneksi.")
	}
	return c, nil
}

func (a *App) mcpFormError(w http.ResponseWriter, r *http.Request, err error) {
	var invalid txInputError
	if errors.As(err, &invalid) {
		a.renderMCPSettings(w, r, "", invalid.Error())
		return
	}
	a.fail(w, r, err)
}

func (a *App) createMCPConnection(w http.ResponseWriter, r *http.Request) {
	setMCPPrivateHeaders(w)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Isian koneksi MCP tidak valid.", http.StatusBadRequest)
		return
	}
	c, err := a.mcpConnectionFromForm(r)
	if err != nil {
		a.mcpFormError(w, r, err)
		return
	}
	token := newToken()
	tag, err := a.store.db.Exec(r.Context(), `
		INSERT INTO mcp_connections (user_id,family_id,label,mode,source,wallet_id,token_hash,expires_at)
		SELECT user_id,family_id,$3,$4,$5,NULLIF($6,0),$7,now()+interval '90 days'
		FROM user_spaces WHERE user_id=$1 AND family_id=$2 AND disabled_at IS NULL FOR SHARE`,
		c.UserID, c.FamilyID, c.Label, c.Mode, c.Source, c.WalletID, mcpHash(token))
	if err != nil {
		a.fail(w, r, err)
		return
	}
	if tag.RowsAffected() != 1 {
		http.Error(w, "Akses ruang tidak tersedia.", http.StatusForbidden)
		return
	}
	a.renderMCPSettings(w, r, token, "")
}

func (a *App) revokeMCPConnection(w http.ResponseWriter, r *http.Request) {
	u := userFrom(r.Context())
	_, err := a.store.db.Exec(r.Context(), "DELETE FROM mcp_connections WHERE id=$1 AND user_id=$2 AND family_id=$3", pathID(r), u.ID, u.FamilyID)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	http.Redirect(w, r, "/pengaturan/integrasi?ok=revoked", http.StatusSeeOther)
}

func (a *App) mcpReview(w http.ResponseWriter, r *http.Request) {
	decision := r.FormValue("decision")
	if decision != "approve" && decision != "reject" {
		http.Error(w, "Pilih tindakan untuk transaksi impor.", http.StatusBadRequest)
		return
	}
	err := a.store.reviewMCPImport(r.Context(), userFrom(r.Context()), pathID(r), decision == "approve")
	if errors.Is(err, ErrNotFound) {
		a.notFound(w)
		return
	}
	if err != nil {
		a.mcpFormError(w, r, err)
		return
	}
	outcome := "rejected"
	if decision == "approve" {
		outcome = "posted"
	}
	http.Redirect(w, r, "/pengaturan/integrasi?ok="+outcome, http.StatusSeeOther)
}
