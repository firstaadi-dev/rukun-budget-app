package main

import (
	"errors"
	"net/http"
	"net/url"
	"strconv"
	"strings"
)

func (a *App) startForm(w http.ResponseWriter, r *http.Request) {
	a.spaceSelectForm(w, r)
}

func (a *App) spaceSelectForm(w http.ResponseWriter, r *http.Request) {
	a.renderSpaceSelect(w, r, "", http.StatusOK)
}

func (a *App) renderSpaceSelect(w http.ResponseWriter, r *http.Request, message string, status int) {
	w.Header().Set("Referrer-Policy", "no-referrer")
	u := userFrom(r.Context())
	spaces, err := a.store.Spaces(r.Context(), u.ID)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	hasPersonal := false
	for _, space := range spaces {
		if space.IsPersonal {
			hasPersonal = true
			break
		}
	}
	if !hasPersonal && u.EmailVerified && u.FirebaseUID != "" {
		if err := a.store.MarkFirebaseEmailVerified(r.Context(), u.FirebaseUID); err != nil {
			a.fail(w, r, err)
			return
		}
		spaces, err = a.store.Spaces(r.Context(), u.ID)
		if err != nil {
			a.fail(w, r, err)
			return
		}
	}
	code := strings.TrimSpace(r.URL.Query().Get("kode"))
	if code == "" {
		code = strings.TrimSpace(r.FormValue("kode"))
	}
	if code == "" {
		if c, err := r.Cookie(pendingInviteCookie); err == nil {
			code = c.Value
		}
	}
	if status != http.StatusOK {
		w.WriteHeader(status)
	}
	a.render(w, r, "ruang.html", map[string]any{
		"Title": "Ruang", "Nav": "ruang", "Spaces": spaces,
		"ActiveSpaceID": u.FamilyID, "Kode": code, "Error": message,
	})
}

func (a *App) selectSpace(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(strings.TrimSpace(r.FormValue("space_id")), 10, 64)
	if err != nil || id <= 0 {
		http.Error(w, "Ruang tidak valid.", http.StatusBadRequest)
		return
	}
	c, err := r.Cookie(sessionCookie)
	if err != nil {
		http.Error(w, "Sesi tidak ditemukan.", http.StatusUnauthorized)
		return
	}
	if err := a.store.SetSessionSpace(r.Context(), c.Value, userFrom(r.Context()).ID, id); errors.Is(err, ErrNotFound) {
		a.notFound(w)
		return
	} else if err != nil {
		a.fail(w, r, err)
		return
	}
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (a *App) renderStart(w http.ResponseWriter, r *http.Request, message string, status int) {
	a.renderSpaceSelect(w, r, message, status)
}

func (a *App) startCreate(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimSpace(r.FormValue("nama"))
	if len(name) < 2 || len(name) > 80 {
		a.renderStart(w, r, "Nama keluarga harus 2–80 karakter.", http.StatusUnprocessableEntity)
		return
	}
	f, err := a.store.CreateFamilyForUser(r.Context(), userFrom(r.Context()).ID, name, newSignupCode())
	if err != nil {
		if errors.Is(err, ErrAlreadyLinked) {
			http.Redirect(w, r, "/", http.StatusSeeOther)
			return
		}
		a.fail(w, r, err)
		return
	}
	if err := a.activateSpace(r, f.ID); err != nil {
		a.fail(w, r, err)
		return
	}
	a.clearCookie(w, r, pendingInviteCookie)
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (a *App) startJoin(w http.ResponseWriter, r *http.Request) {
	code := strings.TrimSpace(r.FormValue("kode"))
	name := strings.TrimSpace(r.FormValue("nama"))
	if code == "" || len(code) > 128 {
		a.renderStart(w, r, "Masukkan kode keluarga yang valid.", http.StatusUnprocessableEntity)
		return
	}
	if len(name) < 2 || len(name) > 128 {
		a.renderStart(w, r, "Nama tampilan harus 2–128 karakter.", http.StatusUnprocessableEntity)
		return
	}
	if err := a.store.JoinFamily(r.Context(), userFrom(r.Context()).ID, code, name); err != nil {
		if errors.Is(err, ErrAlreadyLinked) {
			http.Redirect(w, r, "/", http.StatusSeeOther)
			return
		}
		if errors.Is(err, ErrNotFound) {
			a.renderStart(w, r, "Kode keluarga tidak ditemukan atau sudah kedaluwarsa. Minta kode baru kepada kepala keluarga.", http.StatusUnprocessableEntity)
			return
		}
		// Pelanggaran nama unik juga berarti akun belum bergabung; tampilkan
		// pesan yang bisa diselesaikan pengguna tanpa mengekspos rincian DB.
		a.renderStart(w, r, "Tidak bisa bergabung. Nama tampilan mungkin sudah dipakai di keluarga itu.", http.StatusConflict)
		return
	}
	f, err := a.store.FamilyByCode(r.Context(), code)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	if err := a.activateSpace(r, f.ID); err != nil {
		a.fail(w, r, err)
		return
	}
	a.clearCookie(w, r, pendingInviteCookie)
	http.Redirect(w, r, "/", http.StatusSeeOther)
}

func (a *App) activateSpace(r *http.Request, spaceID int64) error {
	c, err := r.Cookie(sessionCookie)
	if err != nil {
		return ErrNotFound
	}
	return a.store.SetSessionSpace(r.Context(), c.Value, userFrom(r.Context()).ID, spaceID)
}

func inviteURL(r *http.Request, code string) string {
	scheme := "http"
	if https(r) {
		scheme = "https"
	}
	return scheme + "://" + r.Host + "/mulai?kode=" + url.QueryEscape(code)
}
