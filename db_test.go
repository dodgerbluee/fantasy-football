package main

import (
	"path/filepath"
	"testing"
)

func TestSQLiteKeepsLeagues(t *testing.T) {
	dir := t.TempDir()
	manual := filepath.Join(dir, "manual.json")
	settings := filepath.Join(dir, "settings.json")
	other := "9999999999999999999"
	st := newStore(nil, defaultYouUserID, manual, settings, []string{defaultLeagueID}, defaultDraftID)
	if st.db == nil {
		t.Fatal("expected sqlite")
	}
	if err := st.addLeague(leagueEntry{ID: other, Name: "Other", DraftID: "d2", Season: "2026"}); err != nil {
		t.Fatal(err)
	}
	st2 := newStore(nil, defaultYouUserID, manual, settings, []string{defaultLeagueID}, defaultDraftID)
	if len(st2.leagues) != 2 {
		t.Fatalf("leagues %d", len(st2.leagues))
	}
	if st2.activeLeagueID != other {
		t.Fatalf("active %s", st2.activeLeagueID)
	}
	found := false
	for _, row := range st2.leagues {
		if row.ID == other && row.Name == "Other" {
			found = true
		}
	}
	if !found {
		t.Fatalf("missing other %#v", st2.leagues)
	}
}

func TestSQLiteCacheBundle(t *testing.T) {
	dir := t.TempDir()
	st := newStore(nil, defaultYouUserID, filepath.Join(dir, "m.json"), filepath.Join(dir, "s.json"), []string{defaultLeagueID}, defaultDraftID)
	league := sleeperLeague{LeagueID: defaultLeagueID, Name: "Chopper"}
	draft := sleeperDraft{DraftID: defaultDraftID, Status: "complete"}
	st.saveBundle(defaultLeagueID, league, draft, nil, nil)
	got, ok := st.loadBundle(defaultLeagueID)
	if !ok {
		t.Fatal("missing bundle")
	}
	if got.League.Name != "Chopper" || got.Draft.Status != "complete" {
		t.Fatalf("got %#v", got)
	}
}
