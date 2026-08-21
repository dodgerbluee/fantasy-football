package main

import (
	"path/filepath"
	"testing"
)

func TestTimelineContinuesPastKeeperGap(t *testing.T) {
	dir := t.TempDir()
	st := newStore(nil, "a", filepath.Join(dir, "m.json"), filepath.Join(dir, "s.json"), nil, "")
	st.users = map[string]sleeperUser{
		"a": {UserID: "a", DisplayName: "A"},
		"b": {UserID: "b", DisplayName: "B"},
	}
	st.draft.Settings = map[string]any{"teams": 2.0, "rounds": 4.0}
	st.pickList = []sleeperPick{
		{PickNo: 1, Round: 1, PlayerID: "p1", PickedBy: "a"},
		{PickNo: 2, Round: 1, PlayerID: "p2", PickedBy: "b"},
		{PickNo: 3, Round: 2, PlayerID: "p3", PickedBy: "b"},
		{PickNo: 4, Round: 2, PlayerID: "p4", PickedBy: "a"},
		{PickNo: 5, Round: 3, PlayerID: "k1", PickedBy: "a", IsKeeper: true},
		{PickNo: 8, Round: 4, PlayerID: "p5", PickedBy: "a"},
	}
	got := st.gradeReport()
	if len(got.Timeline) != 5 {
		t.Fatalf("points %d %#v", len(got.Timeline), labelsOf(got))
	}
	if got.Timeline[3].Round != 3 || got.Timeline[4].Round != 4 {
		t.Fatalf("rounds %#v", labelsOf(got))
	}
}

func labelsOf(rep gradeReport) []string {
	out := make([]string, 0, len(rep.Timeline))
	for _, pt := range rep.Timeline {
		out = append(out, pt.Label)
	}
	return out
}
