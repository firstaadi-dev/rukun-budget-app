package main

import "testing"

func TestFormatAverage(t *testing.T) {
	for _, c := range []struct {
		minor int64
		cur   string
		want  string
	}{
		{71_031_666, "IDR", "Rp710.317"},
		{71_031_649, "IDR", "Rp710.316"},
		{-71_031_666, "IDR", "-Rp710.317"},
		{0, "IDR", "Rp0"},
		{1_266, "USD", "$12,66"},
	} {
		if got := FormatAverage(c.minor, c.cur); got != c.want {
			t.Errorf("FormatAverage(%d, %s) = %q, mau %q", c.minor, c.cur, got, c.want)
		}
	}
}

func TestExpenseChangeLabel(t *testing.T) {
	for _, c := range []struct {
		current, previous int64
		want              string
	}{
		{100, 100, "Pengeluaran sama dengan Juli 2026."},
		{0, 0, "Pengeluaran sama dengan Juli 2026."},
		{100, 0, "Tidak ada pengeluaran pada Juli 2026."},
		{150, 100, "Pengeluaran naik 50.0% dibanding Juli 2026."},
		{875, 1000, "Pengeluaran turun 12.5% dibanding Juli 2026."},
	} {
		if got := expenseChangeLabel(c.current, c.previous, "Juli 2026"); got != c.want {
			t.Errorf("%d vs %d: %q, mau %q", c.current, c.previous, got, c.want)
		}
	}
}
