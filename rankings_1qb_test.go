package main

import (
	_ "embed"
	"testing"
)

//go:embed data/season-1qb.csv
var testSeason1QB []byte

func TestParseSeason1QB(t *testing.T) {
	rows, err := parseRankings(testSeason1QB, "season1qb")
	if err != nil {
		t.Fatal(err)
	}
	if len(rows) < 200 {
		t.Fatalf("rows %d", len(rows))
	}
	if rows[0].Name != "Jahmyr Gibbs" {
		t.Fatalf("got %q", rows[0].Name)
	}
	if rows[0].Ceiling == 0 {
		t.Fatal("ceiling")
	}
	if rows[0].Consensus == 0 {
		t.Fatal("consensus")
	}
}
