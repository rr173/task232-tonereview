package ruling

import (
	"path/filepath"
	"testing"

	"task232-tonereview/internal/model"
	"task232-tonereview/internal/store"
)

func TestFreezeVersionCopiesLatestRuling(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "ruling.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	b, err := st.CreateBatch("B1", "one", "lang", "r")
	if err != nil {
		t.Fatal(err)
	}
	o, err := st.CreateOpposition(b.ID, "ma", "T1", "T2", 1.4)
	if err != nil {
		t.Fatal(err)
	}
	m := NewManager(st)
	if _, err := m.RuleOpposition(o.ID, "confirm", "clear contrast", "r"); err != nil {
		t.Fatal(err)
	}
	v, err := m.CreateVersion(b.ID, "v1", "first")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := m.TransitionVersion(v.ID, model.VersionShared); err != nil {
		t.Fatal(err)
	}
	if _, err := m.FreezeVersion(v.ID); err != nil {
		t.Fatal(err)
	}
	items, err := st.ListVersionItems(v.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].Verdict != model.OppositionConfirmed {
		t.Fatalf("unexpected frozen items: %#v", items)
	}
}

func TestFrozenVersionBlocksLaterRuling(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "ruling.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	b, err := st.CreateBatch("B1", "one", "lang", "r")
	if err != nil {
		t.Fatal(err)
	}
	o, err := st.CreateOpposition(b.ID, "ma", "T1", "T2", 1.4)
	if err != nil {
		t.Fatal(err)
	}
	m := NewManager(st)
	if _, err := m.RuleOpposition(o.ID, "confirm", "clear contrast", "r"); err != nil {
		t.Fatal(err)
	}
	v, err := m.CreateVersion(b.ID, "v1", "first")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := m.TransitionVersion(v.ID, model.VersionShared); err != nil {
		t.Fatal(err)
	}
	if _, err := m.FreezeVersion(v.ID); err != nil {
		t.Fatal(err)
	}
	if _, err := m.RuleOpposition(o.ID, "reject", "revision", "r"); err == nil || !containsError(err, model.ErrFrozenVersion) {
		t.Fatalf("expected frozen version error, got %v", err)
	}
}

func containsError(err, target error) bool {
	for err != nil {
		if err == target {
			return true
		}
		type unwrapper interface{ Unwrap() error }
		u, ok := err.(unwrapper)
		if !ok {
			return false
		}
		err = u.Unwrap()
	}
	return false
}
