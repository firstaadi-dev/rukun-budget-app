package main

import (
	"errors"
	"github.com/jackc/pgx/v5/pgtype"
	"net/http"
	"strconv"
	"strings"
	"time"
	"unicode/utf8"
)

type goalWallet struct {
	WalletView
	AllocationPlain, Funded string
	Shortfall               bool
}

func (a *App) goalPage(w http.ResponseWriter, r *http.Request) { a.renderGoal(w, r, nil, "") }
func (a *App) renderGoal(w http.ResponseWriter, r *http.Request, form map[string]string, message string) {
	g, err := a.store.Goal(r.Context(), family(r))
	if err != nil && !errors.Is(err, ErrNotFound) {
		a.fail(w, r, err)
		return
	}
	exists := err == nil
	if form == nil {
		form = map[string]string{"nama": g.Name, "target": FormatPlain(g.TargetMinor, a.base)}
		if g.TargetOn.Valid {
			form["tanggal"] = g.TargetOn.Time.Format(formatTanggal)
		}
	}
	allocations, err := a.store.GoalAllocations(r.Context(), family(r))
	if err != nil {
		a.fail(w, r, err)
		return
	}
	wallets, err := a.store.Wallets(r.Context(), family(r))
	if err != nil {
		a.fail(w, r, err)
		return
	}
	rates, err := a.rates(r.Context(), family(r))
	if err != nil {
		a.fail(w, r, err)
		return
	}
	var views []goalWallet
	var total int64
	missing := map[string]bool{}
	for _, wallet := range wallets {
		if wallet.IsCredit() {
			continue
		}
		allocated := allocations[wallet.ID]
		funded := min(allocated, max(0, wallet.BalanceMinor))
		allocationPlain := FormatPlain(allocated, wallet.Currency)
		if message != "" && r.FormValue("dompet") == strconv.FormatInt(wallet.ID, 10) {
			allocationPlain = r.FormValue("alokasi")
		}
		views = append(views, goalWallet{WalletView: viewWallet(wallet), AllocationPlain: allocationPlain, Funded: Format(funded, wallet.Currency), Shortfall: funded < allocated})
		if wallet.Currency == a.base {
			total += funded
		} else if funded > 0 {
			rate, ok := rates[wallet.Currency+">"+a.base]
			if ok && rate.Valid() {
				total += rate.Convert(funded)
			} else {
				missing[wallet.Currency] = true
			}
		}
	}
	if message != "" {
		w.WriteHeader(http.StatusUnprocessableEntity)
	}
	a.render(w, r, "tujuan.html", map[string]any{"Title": "Target tabungan", "Nav": "tujuan", "HeaderBack": "/lainnya", "GoalExists": exists, "GoalFormError": message != "" && r.FormValue("dompet") == "", "Form": form, "Wallets": views, "Collected": Format(total, a.base), "Target": Format(g.TargetMinor, a.base), "Percent": percentLabel(total, g.TargetMinor), "MissingRates": missing, "Base": a.base, "Error": message, "Saved": r.URL.Query().Get("ok") == "1"})
}
func (a *App) updateGoal(w http.ResponseWriter, r *http.Request) {
	form := map[string]string{"nama": strings.TrimSpace(r.FormValue("nama")), "target": r.FormValue("target"), "tanggal": r.FormValue("tanggal")}
	amount, err := ParseAmount(form["target"], a.base)
	if n := utf8.RuneCountInString(form["nama"]); n < 2 || n > 80 || err != nil || amount <= 0 {
		a.renderGoal(w, r, form, "Isi nama 2–80 karakter dan target nominal lebih dari nol.")
		return
	}
	date := pgtype.Date{}
	if form["tanggal"] != "" {
		parsed, err := time.ParseInLocation(formatTanggal, form["tanggal"], a.loc)
		if err != nil {
			a.renderGoal(w, r, form, "Tanggal target tidak valid.")
			return
		}
		date = pgtype.Date{Time: parsed, Valid: true}
	}
	if err := a.store.SaveGoal(r.Context(), family(r), Goal{Name: form["nama"], TargetMinor: amount, TargetOn: date}); err != nil {
		a.fail(w, r, err)
		return
	}
	http.Redirect(w, r, "/tujuan?ok=1", http.StatusSeeOther)
}
func (a *App) allocateGoal(w http.ResponseWriter, r *http.Request) {
	id, err := strconv.ParseInt(r.FormValue("dompet"), 10, 64)
	if err != nil || id <= 0 {
		a.renderGoal(w, r, nil, "Pilih dompet yang valid.")
		return
	}
	wallet, err := a.store.Wallet(r.Context(), family(r), id)
	if err != nil {
		a.notFound(w)
		return
	}
	amount, err := ParseAmount(r.FormValue("alokasi"), wallet.Currency)
	if err != nil {
		a.renderGoal(w, r, nil, "Nominal alokasi tidak valid.")
		return
	}
	if err := a.store.AllocateGoal(r.Context(), family(r), id, amount); err != nil {
		if errors.Is(err, errGoalAllocation) {
			a.renderGoal(w, r, nil, err.Error())
		} else if errors.Is(err, ErrNotFound) {
			a.notFound(w)
		} else {
			a.fail(w, r, err)
		}
		return
	}
	http.Redirect(w, r, "/tujuan?ok=1", http.StatusSeeOther)
}
