package main

import (
	"net/http"
)

// ---------- dashboard ----------

func (a *App) dashboard(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	wallets, err := a.store.Wallets(ctx, family(r))
	if err != nil {
		a.fail(w, r, err)
		return
	}
	rates, err := a.rates(ctx, family(r))
	if err != nil {
		a.fail(w, r, err)
		return
	}
	// Cicilan dan transaksi berulang sudah punya baris bertanggal bulan-bulan
	// mendatang. Tanpa batas ini merekalah yang memenuhi "Transaksi terbaru".
	txs, err := a.store.Transactions(ctx, family(r), TxFilter{Limit: 5, To: a.today().AddDate(0, 0, 1)})
	if err != nil {
		a.fail(w, r, err)
		return
	}

	// Ringkasan per kategori dibatasi bulan berjalan: itu rentang yang dipakai
	// keluarga saat menilai "bulan ini boros di mana", dan membuat angkanya
	// bisa dibandingkan antar bulan.
	f, err := a.store.FamilyByID(ctx, family(r))
	if err != nil {
		a.fail(w, r, err)
		return
	}
	p := bacaPeriodeKustom("", "", "", a.today(), f.PeriodStartDay)
	spend, err := a.store.CategorySpending(ctx, family(r), p.From, p.To)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	cats, err := a.store.Categories(ctx, family(r), "expense")
	if err != nil {
		a.fail(w, r, err)
		return
	}

	cards, err := a.cardStatuses(ctx, family(r), wallets)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	alerts := perhatian(cards)
	var limitAlerts []Perhatian
	for _, alert := range alerts {
		if alert.PayablePlain == "" {
			limitAlerts = append(limitAlerts, alert)
		}
	}
	subs, err := a.store.Subscriptions(ctx, family(r), true)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	parties, err := a.store.Parties(ctx, family(r))
	if err != nil {
		a.fail(w, r, err)
		return
	}
	insight, err := a.spendingInsight(r, p, f.PeriodStartDay)
	if err != nil {
		a.fail(w, r, err)
		return
	}

	a.render(w, r, "dashboard.html", map[string]any{
		"Cards":               cards,
		"Perhatian":           limitAlerts,
		"Title":               "Beranda",
		"Nav":                 "dashboard",
		"Today":               tanggalPanjang(a.today()),
		"Summary":             summarize(wallets, rates, a.base),
		"Wallets":             viewWallets(wallets),
		"Recent":              viewTxs(txs, a.today()),
		"Breakdown":           breakdown(spend, rates, a.base, p.Label),
		"Budgets":             budgetRows(cats, spend, rates, a.base),
		"UpcomingLiabilities": upcomingLiabilities(cards, subs, parties, a.today()),
		"SpendingInsight":     insight,
	})
}
