package main

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/jackc/pgx/v5"
)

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
}

func (a *App) mcpSettings(w http.ResponseWriter, r *http.Request) {
	a.renderMCPSettings(w, r, "", "")
}

func (a *App) renderMCPSettings(w http.ResponseWriter, r *http.Request, token, message string) {
	setMCPPrivateHeaders(w)
	ctx, u := r.Context(), userFrom(r.Context())
	d := map[string]any{
		"Title": "Integrasi", "HeaderBack": "/pengaturan", "Nav": "akun",
		"Token": token, "MCPError": message, "Endpoint": a.publicURL + "/mcp",
	}
	if message != "" {
		d["FormLabel"] = r.PostForm.Get("label")
		d["FormMode"] = r.PostForm.Get("mode")
	}
	rows, err := a.store.db.Query(ctx, `
		SELECT id,label,mode,expires_at FROM mcp_connections
		WHERE user_id=$1 AND family_id=$2 ORDER BY id DESC`, u.ID, u.FamilyID)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	d["Connections"], err = pgx.CollectRows(rows, func(row pgx.CollectableRow) (mcpConnection, error) {
		var c mcpConnection
		err := row.Scan(&c.ID, &c.Label, &c.Mode, &c.Expires)
		return c, err
	})
	if err != nil {
		a.fail(w, r, err)
		return
	}
	if r.URL.Query().Get("ok") == "revoked" {
		d["Status"] = "Akses koneksi dicabut."
	}
	a.render(w, r, "integrasi.html", d)
}

func (a *App) createMCPConnection(w http.ResponseWriter, r *http.Request) {
	setMCPPrivateHeaders(w)
	if err := r.ParseForm(); err != nil {
		http.Error(w, "Isian koneksi MCP tidak valid.", http.StatusBadRequest)
		return
	}
	u := userFrom(r.Context())
	label, mode := strings.TrimSpace(r.PostForm.Get("label")), r.PostForm.Get("mode")
	var invalid string
	switch {
	case r.PostForm.Get("space_id") != strconv.FormatInt(u.FamilyID, 10):
		invalid = "Ruang aktif berubah. Coba lagi dari ruang tujuan."
	case label == "" || len(label) > 100 || strings.ContainsRune(label, 0):
		invalid = "Nama koneksi harus diisi, maksimal 100 byte."
	case mode != "read" && mode != "write":
		invalid = "Pilih izin koneksi."
	}
	if invalid != "" {
		a.renderMCPSettings(w, r, "", invalid)
		return
	}
	token := newToken()
	tag, err := a.store.db.Exec(r.Context(), `
		INSERT INTO mcp_connections (user_id,family_id,label,mode,token_hash,expires_at)
		SELECT user_id,family_id,$3,$4,$5,now()+interval '90 days'
		FROM user_spaces WHERE user_id=$1 AND family_id=$2 AND disabled_at IS NULL FOR SHARE`,
		u.ID, u.FamilyID, label, mode, mcpHash(token))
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
