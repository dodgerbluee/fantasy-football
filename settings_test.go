package main

import (
	"os"
	"path/filepath"
	"testing"
)

func TestSplitIDs(t *testing.T) {
	a := defaultLeagueID
	b := "1111111111111111111"
	got := splitIDs(a+", "+b+", "+a, defaultLeagueID)
	if len(got) != 2 || got[0] != a || got[1] != b {
		t.Fatalf("got %#v", got)
	}
	got = splitIDs("https://sleeper.com/leagues/"+a+"/team", defaultLeagueID)
	if len(got) != 1 || got[0] != a {
		t.Fatalf("url %#v", got)
	}
	got = splitIDs("", defaultLeagueID)
	if len(got) != 1 || got[0] != defaultLeagueID {
		t.Fatalf("fallback %#v", got)
	}
}

func TestSettingsFileBeatsSeed(t *testing.T) {
	dir := t.TempDir()
	manual := filepath.Join(dir, "manual.json")
	path := filepath.Join(dir, "settings.json")
	other := "9999999999999999999"
	st := newStore(nil, defaultYouUserID, manual, path, []string{defaultLeagueID}, defaultDraftID)
	if err := st.addLeague(leagueEntry{ID: other, Name: "Other"}); err != nil {
		t.Fatal(err)
	}
	if !st.selectLeague(other) {
		t.Fatal("select")
	}
	st2 := newStore(nil, defaultYouUserID, manual, path, []string{defaultLeagueID}, defaultDraftID)
	if len(st2.leagues) != 2 {
		t.Fatalf("leagues %d", len(st2.leagues))
	}
	if st2.activeLeagueID != other {
		t.Fatalf("active %s", st2.activeLeagueID)
	}
	if err := st2.removeLeague(defaultLeagueID); err != nil {
		t.Fatal(err)
	}
	if err := st2.removeLeague(other); err != os.ErrInvalid {
		t.Fatalf("expected keep-one, got %v", err)
	}
}

func TestGradeReportKeepsTimeline(t *testing.T) {
	dir := t.TempDir()
	st := newStore(nil, defaultYouUserID, filepath.Join(dir, "m.json"), filepath.Join(dir, "s.json"), []string{defaultLeagueID}, defaultDraftID)
	rep := st.gradeReport()
	if len(rep.Timeline) == 0 {
		t.Fatal("timeline missing")
	}
	if rep.Timeline[0].Label != "0" {
		t.Fatalf("got %q", rep.Timeline[0].Label)
	}
}
