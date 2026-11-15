package main

import (
	"fmt"
	"net/http"
	"sort"
	"time"
)

type upcomingLiability struct {
	ID, Title, Description, Amount, Href, Due string
	Overdue                                   bool
	Days                                      int
}

func upcomingLiabilities(cards []CardView, subscriptions []Subscription, parties []Party, today time.Time) []upcomingLiability {
	var out []upcomingLiability
	add := func(id, title, description, amount, href, due string, days int) {
		if days > 7 {
			return
		}
		out = append(out, upcomingLiability{ID: id, Title: title, Description: description, Amount: amount, Href: href, Due: due, Overdue: days < 0, Days: days})
	}
	for _, c := range cards {
		if c.HasCycle && !c.Lunas {
			add(fmt.Sprint(c.ID), c.Name, "Tagihan kartu", c.Payable, fmt.Sprintf("/transaksi/baru?jenis=transfer&ke=%d&nominal=%s", c.ID, c.PayablePlain), c.Due, c.HariLagi)
		}
	}
	for _, s := range subscriptions {
		if s.Active && s.NextDate.Valid {
			add("sub-"+fmt.Sprint(s.ID), s.Name, "Langganan", Format(s.AmountMinor, s.Currency), "/subscription", tanggalPendek(s.NextDate.Time), daysUntil(s.NextDate.Time, today))
		}
	}
	for _, p := range parties {
		if !p.DueOn.Valid || p.Hidden {
			continue
		}
		for _, b := range p.Saldo {
			if b.HutangMinor > 0 {
				add(fmt.Sprintf("debt-%d-%s", p.ID, b.Currency), p.Name, "Hutang", Format(b.HutangMinor, b.Currency), fmt.Sprintf("/hutang/pihak/%d", p.ID), tanggalPendek(p.DueOn.Time), daysUntil(p.DueOn.Time, today))
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		if out[i].Days != out[j].Days {
			return out[i].Days < out[j].Days
		}
		return out[i].Title < out[j].Title
	})
	return out
}

func (a *App) spendingInsight(r *http.Request, p Periode, startDay int) (string, error) {
	if p.Prev == "" || hari(p.From).After(hari(a.today())) {
		return "", nil
	}
	previous := bacaPeriodeKustom(p.Prev, "", "", a.today(), startDay)
	days := min(daysUntil(a.today().AddDate(0, 0, 1), p.From), daysUntil(p.To, p.From), daysUntil(previous.To, previous.From))
	if days <= 0 {
		return "", nil
	}
	current, err := a.store.CategorySpending(r.Context(), family(r), p.From, p.From.AddDate(0, 0, days))
	if err != nil {
		return "", err
	}
	past, err := a.store.CategorySpending(r.Context(), family(r), previous.From, previous.From.AddDate(0, 0, days))
	if err != nil {
		return "", err
	}
	rates, err := a.rates(r.Context(), family(r))
	if err != nil {
		return "", err
	}
	return spendingComparison(current, past, rates, a.base, days), nil
}

func spendingComparison(current, previous []CategorySpend, rates map[string]Rate, base string, days int) string {
	now, before := breakdown(current, rates, base, ""), breakdown(previous, rates, base, "")
	if days <= 0 || len(now.Expense) == 0 || len(before.Expense) == 0 || len(now.Unconverted) > 0 || len(before.Unconverted) > 0 {
		return ""
	}
	delta := now.TotalOutMinor - before.TotalOutMinor
	if delta == 0 {
		return fmt.Sprintf("Pengeluaran %d hari awal periode ini sama dengan periode lalu. Berdasarkan transaksi tercatat.", days)
	}
	direction := "lebih tinggi"
	if delta < 0 {
		direction = "lebih rendah"
		delta = -delta
	}
	return fmt.Sprintf("Pengeluaran %s %s dibanding %d hari awal periode lalu. Berdasarkan transaksi tercatat.", Format(delta, base), direction, days)
}
