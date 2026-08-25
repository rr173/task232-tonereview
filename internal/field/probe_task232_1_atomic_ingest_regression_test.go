package field

import (
	"errors"
	"path/filepath"
	"testing"

	"task232-tonereview/internal/model"
	"task232-tonereview/internal/store"
)

func TestBug01_InvalidF0DoesNotLeaveAnOrphanUtterance(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "bug1.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	m := NewManager(st)
	b, err := m.CreateBatch("B1", "atomic", "lang", "r")
	if err != nil {
		t.Fatal(err)
	}
	sp, err := m.CreateSpeaker(b.ID, "speaker", "")
	if err != nil {
		t.Fatal(err)
	}
	_, err = m.CreateUtterance(b.ID, sp.ID, "ma", "", "T1", []model.F0Sample{
		{TimeMS: 0, F0Hz: 200}, {TimeMS: 10, F0Hz: 205}, {TimeMS: 20, F0Hz: 0},
	})
	if !errors.Is(err, model.ErrInvalidInput) {
		t.Fatalf("expected invalid F0, got %v", err)
	}
	us, err := st.ListUtterances(b.ID, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(us) != 0 {
		t.Fatalf("failed ingest left %d utterances", len(us))
	}
}
