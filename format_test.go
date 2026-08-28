package main

import "testing"

func TestFormatKindFromSlots(t *testing.T) {
	if got := formatKind([]string{"QB", "RB", "RB", "WR", "WR", "TE", "FLEX", "FLEX", "DEF"}); got != "1QB" {
		t.Fatalf("1qb got %q", got)
	}
	if got := formatKind([]string{"QB", "QB", "RB", "RB", "WR", "WR", "TE", "FLEX", "FLEX", "FLEX", "DEF"}); got != "2QB" {
		t.Fatalf("2qb got %q", got)
	}
	if got := formatKind([]string{"QB", "RB", "WR", "TE", "FLEX", "SUPER_FLEX"}); got != "Superflex" {
		t.Fatalf("sf got %q", got)
	}
	if got := rosterMapLabel([]string{"QB", "RB", "RB", "WR", "WR", "TE", "FLEX", "DEF", "BN"}); got != "1QB/2RB/2WR/1TE/1FLEX/1DEF" {
		t.Fatalf("map got %q", got)
	}
}
