package main

import (
	"reflect"
	"testing"
)

func TestPrioritizeCategories(t *testing.T) {
	categories := []string{"Makan", "Transport", "Tagihan", "Lainnya"}
	got := prioritizeCategories(categories, []Tx{{Category: "Transport"}, {Category: "Makan"}, {Category: "Transport"}}, "Tagihan")
	want := []string{"Tagihan", "Transport", "Makan", "Lainnya"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("prioritizeCategories() = %v, want %v", got, want)
	}
}
