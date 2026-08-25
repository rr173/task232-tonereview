package ruling

import (
	"path/filepath"
	"sync"
	"testing"

	"task232-tonereview/internal/model"
	"task232-tonereview/internal/store"
)

func TestBug05_ConcurrentFreezeHasOneWinner(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "freeze.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	b, err := st.CreateBatch("B-FREEZE", "freeze", "lang", "researcher")
	if err != nil {
		t.Fatal(err)
	}
	o, err := st.CreateOpposition(b.ID, "ma", "T1", "T2", 1.2)
	if err != nil {
		t.Fatal(err)
	}
	m := NewManager(st)
	if _, err := m.RuleOpposition(o.ID, "confirm", "confirmed", "researcher"); err != nil {
		t.Fatal(err)
	}
	v, err := m.CreateVersion(b.ID, "v1", "first")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := m.TransitionVersion(v.ID, model.VersionShared); err != nil {
		t.Fatal(err)
	}

	const participants = 20
	var wg sync.WaitGroup
	var mu sync.Mutex
	successes := 0
	for i := 0; i < participants; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, freezeErr := m.FreezeVersion(v.ID); freezeErr == nil {
				mu.Lock()
				successes++
				mu.Unlock()
			}
		}()
	}
	wg.Wait()
	if successes != 1 {
		t.Fatalf("concurrent freeze successes = %d, want 1", successes)
	}
	got, err := st.GetVersion(v.ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.State != model.VersionFrozen || got.FrozenAt == nil {
		t.Fatalf("final version = %#v", got)
	}
	items, err := st.ListVersionItems(v.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].Verdict != model.OppositionConfirmed {
		t.Fatalf("frozen items = %#v", items)
	}
}

