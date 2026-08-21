package main

import (
	"path/filepath"
	"testing"
	"time"
)

func TestMockHistoryPersists(t *testing.T) {
	dir := t.TempDir()
	st := newStore(nil, defaultYouUserID, filepath.Join(dir, "m.json"), filepath.Join(dir, "s.json"), nil, "")
	st.rememberMock(boardSnapshot{
		Mock:        true,
		DraftID:     "123456789012345678",
		LeagueName:  "Late round dart",
		Season:      "2026",
		DraftStatus: "complete",
		PickCount:   170,
	})
	got := st.mockHistory()
	if len(got) != 1 || got[0].Title != "Late round dart" || got[0].PickCount != 170 {
		t.Fatalf("%#v", got)
	}
	st.rememberMockGrade(gradeReport{
		Mock:    true,
		DraftID: "123456789012345678",
		Title:   "Late round dart",
		Teams: []teamCard{{
			IsYou: true,
			Grade: teamGrade{Letter: "B+", Score: 74},
		}},
	})
	got = st.mockHistory()
	if got[0].YouLetter != "B+" {
		t.Fatalf("letter %q", got[0].YouLetter)
	}
	st.rememberMock(boardSnapshot{
		Mock:        true,
		DraftID:     "123456789012345678",
		LeagueName:  "Late round dart",
		DraftStatus: "complete",
		PickCount:   171,
		UpdatedAt:   time.Now(),
	})
	got = st.mockHistory()
	if len(got) != 1 || got[0].PickCount != 171 || got[0].YouLetter != "B+" {
		t.Fatalf("kept grade %#v", got)
	}
	st.forgetMock("123456789012345678")
	if len(st.mockHistory()) != 0 {
		t.Fatal("expected empty")
	}
}
