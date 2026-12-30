package main

import (
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/jackc/pgx/v5"
)

type budgetOverview struct {
	Limit, Used, Remaining, Excess, Percent string
	Over                                    bool
	// Ahead: porsi batas yang terpakai melampaui porsi hari yang sudah berjalan.
	Ahead bool
}
type weeklyFlow struct {
	Label, In, Out    string
	InWidth, OutWidth int
}
type partnerActivity struct {
	Name         string
	Count, Share int
}
type periodMetrics struct {
	In, Out, Net, Transfer string
	SpendingRatio, NetTone string
	HasIncome              bool
	// PaceAhead: sama seperti budgetOverview.Ahead, dihitung terhadap pemasukan.
	PaceAhead         bool
	InCount, OutCount int
	Weeks             []weeklyFlow
	Partners          []partnerActivity
	Daily             map[string]string
}
type debtCard struct {
	PartyView
	Original, Remaining, Last, Due, Direction, Action string
	PaidPercent                                       int
	Overpaid                                          bool
}

func (a *App) designData(r *http.Request, page string, d map[string]any) error {
	if a.store == nil || d["NoChrome"] == true || family(r) == 0 {
		return nil
	}
	ctx := r.Context()
	id := family(r)
	members, err := a.store.Members(ctx, id)
	if err != nil {
		return err
	}
	d["FamilyMembers"] = members
	f, err := a.store.FamilyByID(ctx, id)
	if err != nil {
		return err
	}
	d["Revision"] = f.LedgerRevision
	d["SavingTarget"] = f.SavingTarget
	if breakdown, ok := d["Breakdown"].(CategoryBreakdown); ok && breakdown.TotalInMinor > 0 {
		d["SavingTargetReached"] = float64(breakdown.TotalInMinor-breakdown.TotalOutMinor)*100/float64(breakdown.TotalInMinor) >= float64(f.SavingTarget)
	}
	d["InSheet"] = r.URL.Query().Get("sheet") == "1"
	switch page {
	case "subscription.html", "hutang.html", "investasi.html", "laporan.html":
		d["HeaderBack"] = "/lainnya"
	}
	d["Now"] = time.Now().In(a.loc)
	d["Today"] = a.today()
	d["Base"] = a.base
	p := bacaPeriodeKustom(r.URL.Query().Get("periode"), "", "", a.today(), f.PeriodStartDay)
	if v, ok := d["Period"].(Periode); ok {
		p = v
	}
	if v, ok := d["Tx"].(TxView); ok {
		p = bacaPeriodeKustom(v.Date.Format(formatPeriode), "", "", v.Date, f.PeriodStartDay)
	}
	d["CurrentPeriod"] = p
	switch page {
	case "dashboard.html", "anggaran.html", "transaksi.html":
		setCycle(d, p, a.today())
	}
	switch page {
	case "anggaran.html", "laporan.html":
		d["PeriodOptions"] = periodOptions(p, a.today(), f.PeriodStartDay)
	}
	if page == "transaksi.html" {
		current := bacaPeriodeKustom("", "", "", a.today(), f.PeriodStartDay)
		d["PeriodStartDay"] = f.PeriodStartDay
		d["PickerCycle"] = current
		d["PickerPreviousCycle"] = bacaPeriodeKustom(current.Prev, "", "", a.today(), f.PeriodStartDay)
		d["PickerFrom"], d["PickerTo"] = p.Dari, p.Sampai
		if p.Bulan {
			d["PickerFrom"], d["PickerTo"] = p.From.Format(formatTanggal), p.To.AddDate(0, 0, -1).Format(formatTanggal)
		}
	}
	switch page {
	case "dashboard.html", "anggaran.html", "detail.html", "transaksi_form.html":
		cats, err := a.store.Categories(ctx, id, "expense")
		if err != nil {
			return err
		}
		spend, err := a.store.CategorySpending(ctx, id, p.From, p.To)
		if err != nil {
			return err
		}
		rates, err := a.rates(ctx, id)
		if err != nil {
			return err
		}
		var limit, used int64
		budgeted := map[string]bool{}
		for _, c := range cats {
			if c.BudgetMinor > 0 {
				limit += c.BudgetMinor
				budgeted[c.Name] = true
			}
		}
		for _, v := range spend {
			if v.Kind == "expense" && budgeted[v.Category] {
				if n, ok := categoryAmount(v, rates, a.base); ok {
					used += n
				}
			}
		}
		d["HasBudgetLimits"] = limit > 0
		if limit > 0 {
			d["BudgetOverview"] = budgetOverview{
				Limit: Format(limit, a.base), Used: Format(used, a.base),
				Remaining: Format(max(0, limit-used), a.base), Excess: Format(max(0, used-limit), a.base),
				Percent: percentLabel(used, limit), Over: used > limit,
				Ahead: aheadOfCycle(used, limit, p, a.today()),
			}
		}
		rows := budgetRows(cats, spend, rates, a.base)
		d["BudgetRows"] = rows
		d["BudgetJSON"] = jsonAttr(rows)
	}
	switch page {
	case "dashboard.html", "transaksi.html", "laporan.html", "hutang.html", "anggaran.html":
		txs, err := a.store.Transactions(ctx, id, TxFilter{From: p.From, To: p.To})
		if err != nil {
			return err
		}
		rates, err := a.rates(ctx, id)
		if err != nil {
			return err
		}
		d["Metrics"] = a.periodMetrics(txs, p, rates)
		if page == "transaksi.html" {
			filter := TxFilter{From: p.From, To: p.To, Kinds: kindsForFilter(r.URL.Query().Get("jenis")), Category: r.URL.Query().Get("kategori"), Cari: strings.TrimSpace(r.URL.Query().Get("cari"))}
			filter.WalletID, _ = strconv.ParseInt(r.URL.Query().Get("dompet"), 10, 64)
			filter.RecorderID, _ = strconv.ParseInt(r.URL.Query().Get("pencatat"), 10, 64)
			filter.RecorderID = max(0, filter.RecorderID)
			filtered, err := a.store.Transactions(ctx, id, filter)
			if err != nil {
				return err
			}
			d["DailyTotals"] = a.periodMetrics(filtered, p, rates).Daily
		}
	}
	switch page {
	case "dompet.html", "dashboard.html", "detail.html":
		ws, err := a.store.Wallets(ctx, id)
		if err != nil {
			return err
		}
		rates, err := a.rates(ctx, id)
		if err != nil {
			return err
		}
		d["WalletSummary"] = summarize(ws, rates, a.base)
		equivalents := map[int64]string{}
		rateLabels := map[int64]string{}
		balances := map[int64]string{}
		var debit []WalletView
		for _, w := range ws {
			balances[w.ID] = Format(w.BalanceMinor, w.Currency)
			if !w.IsCredit() {
				debit = append(debit, viewWallet(w))
			}
			if w.Currency != a.base {
				if rate, ok := rates[w.Currency+">"+a.base]; ok && rate.Valid() {
					equivalents[w.ID] = Format(rate.Convert(w.BalanceMinor), a.base)
					rateLabels[w.ID] = rate.String()
				}
			}
		}
		d["WalletEquivalents"] = equivalents
		d["WalletRateLabels"] = rateLabels
		d["WalletBalances"] = balances
		d["DebitWallets"] = debit
	}
	if page == "subscription.html" {
		items, _ := d["Items"].([]Subscription)
		rates, err := a.rates(ctx, id)
		if err != nil {
			return err
		}
		var total int64
		active := 0
		missing := map[string]bool{}
		for _, v := range items {
			if !v.Active {
				continue
			}
			active++
			n := v.AmountMinor / int64(max(1, v.IntervalMonths))
			if v.Currency != a.base {
				rate, ok := rates[v.Currency+">"+a.base]
				if !ok || !rate.Valid() {
					missing[v.Currency] = true
					continue
				}
				n = rate.Convert(n)
			}
			total += n
		}
		d["MonthlyTotal"] = FormatAverage(total, a.base)
		d["ActiveCount"] = active
		d["PausedCount"] = len(items) - active
		d["SubscriptionMissingRates"] = missing
	}
	if page == "detail.html" {
		v, ok := d["Tx"].(TxView)
		if ok {
			var count int
			var liked bool
			err := a.store.db.QueryRow(ctx, `SELECT count(*),COALESCE(bool_or(user_id=$2),false) FROM transaction_reactions WHERE transaction_id=$1`, v.ID, userFrom(ctx).ID).Scan(&count, &liked)
			if err != nil {
				return err
			}
			d["ReactionCount"] = count
			d["Liked"] = liked
			for _, b := range d["BudgetRows"].([]BudgetRow) {
				if b.Name == v.Category {
					d["TxBudget"] = b
				}
			}
		}
	}
	if page == "hutang.html" {
		summary, ok := d["Summary"].(DebtSummary)
		if ok {
			all, err := a.store.Transactions(ctx, id, TxFilter{Kinds: []string{"debt_in", "debt_pay", "loan_out", "loan_in"}})
			if err != nil {
				return err
			}
			cards := viewDebtCards(summary.Parties, all)
			d["DebtCards"] = cards
			counts := map[string]int{"hutang": 0, "piutang": 0, "lunas": 0}
			for _, card := range cards {
				counts[card.Direction]++
			}
			d["DebtCounts"] = counts
		}
	}

	return nil
}

// setCycle mengisi posisi hari ini di dalam periodenya, dipakai meteran di
// Beranda, Anggaran, dan Transaksi. Periode tanpa batas ("Seluruh waktu")
// tidak punya panjang, jadi kuncinya dibiarkan kosong.
func setCycle(d map[string]any, p Periode, today time.Time) {
	if p.From.IsZero() || p.To.IsZero() {
		return
	}
	days := daysUntil(p.To, p.From)
	d["CycleDays"] = days
	d["CycleDay"] = max(0, min(days, daysUntil(today, p.From)+1))
	d["CycleRemaining"] = max(0, min(days, daysUntil(p.To, today)-1))
	d["CycleFuture"] = hari(today).Before(hari(p.From))
	d["CycleEnded"] = !hari(today).Before(hari(p.To))
}

// aheadOfCycle: pengeluaran mendahului harinya. Hanya berarti selama periodenya
// berjalan; sesudah selesai yang tersisa cuma lewat batas atau tidak.
func aheadOfCycle(used, total int64, p Periode, today time.Time) bool {
	if total <= 0 || p.From.IsZero() || p.To.IsZero() || hari(today).Before(hari(p.From)) || !hari(today).Before(hari(p.To)) {
		return false
	}
	days, day := daysUntil(p.To, p.From), daysUntil(today, p.From)+1
	return float64(used)*float64(days) > float64(total)*float64(day)
}

func weekLabel(start, end time.Time) string {
	month := bulanSingkat[int(end.Month())]
	if start.Month() == end.Month() {
		return fmt.Sprintf("%d–%d %s", start.Day(), end.Day(), month)
	}
	return fmt.Sprintf("%d %s – %d %s", start.Day(), bulanSingkat[int(start.Month())], end.Day(), month)
}

func (a *App) periodMetrics(txs []Tx, p Periode, rates map[string]Rate) periodMetrics {
	m := periodMetrics{Daily: map[string]string{}}
	var income, expense, transfer int64
	daily := map[string]int64{}
	people := map[string]int{}
	var weekIn, weekOut [5]int64
	partnerTotal := 0
	today := a.today()
	for _, t := range txs {
		if t.IsAdjustment || hari(t.Date).After(hari(today)) {
			continue
		}
		if t.Kind == "income" || t.Kind == "expense" {
			people[t.CreatedBy]++
			partnerTotal++
			if t.Kind == "income" {
				m.InCount++
			} else {
				m.OutCount++
			}
		}
		n := t.AmountMinor
		if t.WalletCur != a.base {
			rate, ok := rates[t.WalletCur+">"+a.base]
			if !ok || !rate.Valid() {
				continue
			}
			n = rate.Convert(n)
		}
		index := 0
		if !p.From.IsZero() {
			index = min(4, max(0, daysUntil(t.Date, p.From)/7))
		}
		switch t.Kind {
		case "income":
			income += n
			weekIn[index] += n
			daily[labelTanggal(t.Date, a.today())] += n
		case "expense":
			expense += n
			weekOut[index] += n
			daily[labelTanggal(t.Date, a.today())] -= n
		case "transfer":
			transfer += n
		}
	}
	m.In = Format(income, a.base)
	m.Out = Format(expense, a.base)
	m.Net = Format(income-expense, a.base)
	m.NetTone = "in"
	if income > expense {
		m.Net = "+" + m.Net
	}
	if income < expense {
		m.NetTone = "out"
	}
	m.HasIncome = income > 0
	m.SpendingRatio = percentLabel(expense, income)
	m.PaceAhead = aheadOfCycle(expense, income, p, a.today())
	m.Transfer = Format(transfer, a.base)
	for k, n := range daily {
		prefix := ""
		if n > 0 {
			prefix = "+"
		}
		m.Daily[k] = prefix + Format(n, a.base)
	}
	// Semua bilah memakai skala yang sama, minggu tersibuk sebagai yang
	// terpanjang; diskalakan per minggu, minggu sepi tampak sama ramainya.
	peak := int64(1)
	for i := range weekIn {
		peak = max(peak, weekIn[i], weekOut[i])
	}
	for i := 0; i < 5; i++ {
		start := p.From.AddDate(0, 0, 7*i)
		if p.From.IsZero() || !start.Before(p.To) || hari(start).After(hari(today)) {
			break
		}
		end := start.AddDate(0, 0, 6)
		if !end.Before(p.To) {
			end = p.To.AddDate(0, 0, -1)
		}
		m.Weeks = append(m.Weeks, weeklyFlow{weekLabel(start, end), Format(weekIn[i], a.base), Format(weekOut[i], a.base), int(float64(weekIn[i]) * 100 / float64(peak)), int(float64(weekOut[i]) * 100 / float64(peak))})
	}
	total := partnerTotal
	for name, count := range people {
		if name == "" {
			name = "Tanpa pencatat"
		}
		m.Partners = append(m.Partners, partnerActivity{name, count, count * 100 / max(1, total)})
	}
	sort.Slice(m.Partners, func(i, j int) bool { return m.Partners[i].Name < m.Partners[j].Name })
	return m
}

func readImage(r *http.Request, field string, maxSize int64, allowPDF bool) ([]byte, string, error) {
	f, _, err := r.FormFile(field)
	if errors.Is(err, http.ErrMissingFile) {
		return nil, "", nil
	}
	if err != nil {
		return nil, "", errors.New("Lampiran tidak dapat dibaca.")
	}
	defer f.Close()
	b, err := io.ReadAll(io.LimitReader(f, maxSize+1))
	if err != nil || int64(len(b)) > maxSize {
		return nil, "", errors.New("Ukuran lampiran terlalu besar.")
	}
	mime := http.DetectContentType(b)
	if mime != "image/jpeg" && mime != "image/png" && mime != "image/webp" && !(allowPDF && mime == "application/pdf") {
		return nil, "", errors.New("Gunakan gambar JPG, PNG, WebP atau PDF untuk struk.")
	}
	return b, mime, nil
}
func (a *App) readRecorder(r *http.Request) (int64, error) {
	id, _ := strconv.ParseInt(r.FormValue("pencatat"), 10, 64)
	if id == 0 {
		id = userFrom(r.Context()).ID
	}
	var allowed bool
	err := a.store.db.QueryRow(r.Context(), `SELECT EXISTS(SELECT 1 FROM user_spaces WHERE user_id=$1 AND family_id=$2 AND disabled_at IS NULL)`, id, family(r)).Scan(&allowed)
	if err != nil || !allowed {
		return 0, errors.New("Pencatat bukan anggota keluarga aktif.")
	}
	return id, nil
}
func (a *App) receipt(w http.ResponseWriter, r *http.Request) {
	var b []byte
	var mime string
	err := a.store.db.QueryRow(r.Context(), `SELECT receipt,receipt_mime FROM transactions WHERE id=$1 AND family_id=$2 AND receipt IS NOT NULL`, pathID(r), family(r)).Scan(&b, &mime)
	if errors.Is(err, pgx.ErrNoRows) {
		a.notFound(w)
		return
	}
	if err != nil {
		a.fail(w, r, err)
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Header().Set("Content-Type", mime)
	if mime == "application/pdf" {
		w.Header().Set("Content-Disposition", `attachment; filename="struk.pdf"`)
	}
	w.Write(b)
}
func (a *App) avatar(w http.ResponseWriter, r *http.Request) {
	var b []byte
	var mime string
	err := a.store.db.QueryRow(r.Context(), `SELECT u.avatar,u.avatar_mime FROM users u JOIN user_spaces m ON m.user_id=u.id WHERE u.id=$1 AND m.family_id=$2 AND m.disabled_at IS NULL AND u.avatar IS NOT NULL`, pathID(r), family(r)).Scan(&b, &mime)
	if err != nil {
		w.WriteHeader(http.StatusNoContent)
		return
	}
	w.Header().Set("Cache-Control", "private, no-store")
	w.Header().Set("Content-Type", mime)
	w.Header().Set("X-Content-Type-Options", "nosniff")
	w.Write(b)
}
func (a *App) updateAvatar(w http.ResponseWriter, r *http.Request) {
	b, mime, err := readImage(r, "avatar", 512<<10, false)
	if err != nil || len(b) == 0 {
		a.renderSettings(w, r, "Pilih foto JPG, PNG atau WebP maksimal 512 KB.", http.StatusBadRequest)
		return
	}
	_, err = a.store.db.Exec(r.Context(), `UPDATE users u SET avatar=$1,avatar_mime=$2 WHERE u.id=$3 AND EXISTS(SELECT 1 FROM user_spaces m WHERE m.user_id=u.id AND m.family_id=$4 AND m.disabled_at IS NULL)`, b, mime, userFrom(r.Context()).ID, family(r))
	if err != nil {
		a.fail(w, r, err)
		return
	}
	http.Redirect(w, r, "/pengaturan", http.StatusSeeOther)
}
func (a *App) react(w http.ResponseWriter, r *http.Request) {
	tx, err := a.store.db.Begin(r.Context())
	if err != nil {
		a.fail(w, r, err)
		return
	}
	defer tx.Rollback(r.Context())
	var id int64
	err = tx.QueryRow(r.Context(), `SELECT id FROM transactions WHERE id=$1 AND family_id=$2 FOR UPDATE`, pathID(r), family(r)).Scan(&id)
	if err != nil {
		a.notFound(w)
		return
	}
	res, err := tx.Exec(r.Context(), `DELETE FROM transaction_reactions WHERE transaction_id=$1 AND user_id=$2`, id, userFrom(r.Context()).ID)
	if err == nil && res.RowsAffected() == 0 {
		_, err = tx.Exec(r.Context(), `INSERT INTO transaction_reactions(transaction_id,user_id) VALUES($1,$2)`, id, userFrom(r.Context()).ID)
	}
	if err == nil {
		err = tx.Commit(r.Context())
	}
	if err != nil {
		a.fail(w, r, err)
		return
	}
	http.Redirect(w, r, fmt.Sprintf("/transaksi/%d", id), http.StatusSeeOther)
}

func (a *App) toggleSubscription(w http.ResponseWriter, r *http.Request) {
	res, err := a.store.db.Exec(r.Context(), `UPDATE subscriptions SET active=NOT active WHERE id=$1 AND family_id=$2`, pathID(r), family(r))
	if err != nil {
		a.fail(w, r, err)
		return
	}
	if res.RowsAffected() == 0 {
		a.notFound(w)
		return
	}
	http.Redirect(w, r, "/subscription", http.StatusSeeOther)
}

func (a *App) notifications(w http.ResponseWriter, r *http.Request) {
	type item struct{ ID, Title, Description, Amount, Href string }
	out := []item{}
	wallets, err := a.store.Wallets(r.Context(), family(r))
	if err != nil {
		a.fail(w, r, err)
		return
	}
	cards, err := a.cardStatuses(r.Context(), family(r), wallets)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	for _, v := range perhatian(cards) {
		out = append(out, item{fmt.Sprint(v.WalletID), v.Nama, v.Pesan, v.Nominal, fmt.Sprintf("/dompet#kredit-%d", v.WalletID)})
	}
	subs, err := a.store.Subscriptions(r.Context(), family(r), true)
	if err != nil {
		a.fail(w, r, err)
		return
	}
	for _, s := range subs {
		days := daysUntil(s.NextDate.Time, a.today())
		if days <= 7 {
			desc := fmt.Sprintf("Jatuh tempo %s", tanggalPendek(s.NextDate.Time))
			out = append(out, item{"sub-" + fmt.Sprint(s.ID), s.Name, desc, Format(s.AmountMinor, s.Currency), "/subscription"})
		}
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "private, no-store")
	json.NewEncoder(w).Encode(out)
}

func (a *App) syncStatus(w http.ResponseWriter, r *http.Request) {
	f, err := a.store.FamilyByID(r.Context(), family(r))
	if err != nil {
		a.fail(w, r, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "private, no-store")
	json.NewEncoder(w).Encode(map[string]int64{"revision": f.LedgerRevision})
}
func (a *App) savingTarget(w http.ResponseWriter, r *http.Request) {
	n, err := strconv.Atoi(r.FormValue("target"))
	if err != nil || n < 1 || n > 100 {
		a.renderSettings(w, r, "Target rasio tersimpan harus antara 1–100%.", 422)
		return
	}
	_, err = a.store.db.Exec(r.Context(), `UPDATE families SET saving_target=$1,ledger_revision=ledger_revision+1 WHERE id=$2`, n, family(r))
	if err != nil {
		a.fail(w, r, err)
		return
	}
	http.Redirect(w, r, "/pengaturan", http.StatusSeeOther)
}

// viewDebtCards keeps settled parties visible until explicitly hidden.
func viewDebtCards(parties []PartyView, txs []Tx) []debtCard {
	var cards []debtCard
	for _, party := range parties {
		if party.Kosong {
			if !party.Hidden {
				last := ""
				for _, tx := range txs {
					if tx.PartyID == party.ID {
						last = kindLabel[tx.Kind] + " " + Format(tx.AmountMinor, tx.WalletCur) + " pada " + tanggalPendek(tx.Date)
						break
					}
				}
				cards = append(cards, debtCard{PartyView: party, Direction: "lunas", Remaining: "0", Last: last, Action: "Lihat riwayat", PaidPercent: 100})
			}
			continue
		}
		for _, bal := range party.Saldo {
			for _, direction := range []string{"hutang", "piutang"} {
				remaining, kind, action := bal.HutangMinor, "debt_in", "Bayar"
				if direction == "piutang" {
					remaining, kind, action = bal.PiutangMinor, "loan_out", "Terima"
				}
				if remaining == 0 {
					continue
				}
				var original int64
				last := ""
				for _, t := range txs {
					if t.PartyID != party.ID || t.WalletCur != bal.Currency {
						continue
					}
					if t.Kind == kind {
						original += t.AmountMinor
					}
					if last == "" {
						last = kindLabel[t.Kind] + " " + Format(t.AmountMinor, t.WalletCur) + " pada " + tanggalPendek(t.Date)
					}
				}
				due := ""
				if party.DueOn.Valid {
					due = tanggalPendek(party.DueOn.Time)
				}
				if remaining < 0 {
					action = "Lihat riwayat"
				}
				cards = append(cards, debtCard{
					PartyView: party, Original: Format(original, bal.Currency), Remaining: Format(remaining, bal.Currency),
					Last: last, Due: due, Direction: direction, Action: action, Overpaid: remaining < 0,
					PaidPercent: int(max(0, min(100, (original-remaining)*100/max(1, original)))),
				})
			}
		}
	}
	return cards
}
