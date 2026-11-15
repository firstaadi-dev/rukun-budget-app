package main

import (
	"github.com/jackc/pgx/v5/pgtype"
	"strings"
	"testing"
	"time"
)

func TestUpcomingLiabilitiesOnlyDueMoney(t *testing.T) {
	today := time.Date(2026, 11, 15, 0, 0, 0, 0, time.UTC)
	cards := []CardView{{Wallet: Wallet{ID: 1, Name: "Due card"}, HasCycle: true, HariLagi: 7, Payable: "Rp100", PayablePlain: "100"}, {Wallet: Wallet{ID: 2}, HasCycle: true, HariLagi: 8}, {Wallet: Wallet{ID: 3}, HasCycle: true, HariLagi: 0, Lunas: true}}
	subs := []Subscription{{ID: 4, Name: "Late", Active: true, AmountMinor: 100, Currency: "IDR", NextDate: pgtype.Date{Time: today.AddDate(0, 0, -1), Valid: true}}, {ID: 5, Active: false, NextDate: pgtype.Date{Time: today, Valid: true}}}
	parties := []Party{{ID: 6, Name: "Debt", DueOn: pgtype.Date{Time: today, Valid: true}, Saldo: []PartyBalance{{Currency: "IDR", HutangMinor: 200}, {Currency: "USD", PiutangMinor: 100}}}}
	got := upcomingLiabilities(cards, subs, parties, today)
	if len(got) != 3 || got[0].Title != "Late" || !got[0].Overdue || got[1].Title != "Debt" || got[2].Title != "Due card" {
		t.Fatalf("unexpected due items: %+v", got)
	}
}
func TestSpendingComparisonNeedsComparableData(t *testing.T) {
	exp := func(cur string, n int64) []CategorySpend {
		return []CategorySpend{{Kind: "expense", Category: "Makanan", Currency: cur, Minor: n}}
	}
	if got := spendingComparison(exp("IDR", 100), exp("IDR", 200), nil, "IDR", 7); !strings.Contains(got, "lebih rendah") || !strings.Contains(got, "7 hari awal") {
		t.Fatal(got)
	}
	for _, got := range []string{spendingComparison(nil, exp("IDR", 200), nil, "IDR", 7), spendingComparison(exp("USD", 100), exp("IDR", 200), nil, "IDR", 7), spendingComparison(exp("IDR", 100), nil, nil, "IDR", 7)} {
		if got != "" {
			t.Errorf("unreliable comparison shown: %s", got)
		}
	}
}
