package ruling

import (
	"path/filepath"
	"sync"
	"testing"
	"time"

	"task232-tonereview/internal/model"
	"task232-tonereview/internal/store"
)

func TestBug08_ConcurrentFreezeAndRulingKeepSnapshotConsistent(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "consistency.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	b, err := st.CreateBatch("B-CONSISTENCY", "consistency", "lang", "researcher")
	if err != nil {
		t.Fatal(err)
	}
	o, err := st.CreateOpposition(b.ID, "ma", "T1", "T2", 1.4)
	if err != nil {
		t.Fatal(err)
	}
	m := NewManager(st)
	v, err := m.CreateVersion(b.ID, "v1", "first")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := m.TransitionVersion(v.ID, model.VersionShared); err != nil {
		t.Fatal(err)
	}

	ruleDone := make(chan struct{})
	go func() {
		_, _ = m.RuleOpposition(o.ID, "confirm", "confirmed", "researcher")
		close(ruleDone)
	}()
	deadline := time.Now().Add(2 * time.Second)
	for {
		current, getErr := st.GetOpposition(o.ID)
		if getErr != nil {
			t.Fatal(getErr)
		}
		if current.State == model.OppositionConfirmed {
			break
		}
		if time.Now().After(deadline) {
			t.Fatal("ruling did not become visible")
		}
		time.Sleep(time.Millisecond)
	}

	var wg sync.WaitGroup
	const freezers = 20
	for i := 0; i < freezers; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_, _ = m.FreezeVersion(v.ID)
		}()
	}
	<-ruleDone
	wg.Wait()

	gotVersion, err := st.GetVersion(v.ID)
	if err != nil {
		t.Fatal(err)
	}
	if gotVersion.State != model.VersionFrozen {
		t.Fatalf("version state = %s", gotVersion.State)
	}
	items, err := st.ListVersionItems(v.ID)
	if err != nil {
		t.Fatal(err)
	}
	rulings, err := st.ListRulings(o.ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(items) != 1 || items[0].Verdict != model.OppositionConfirmed || len(rulings) != 1 {
		t.Fatalf("frozen snapshot=%#v rulings=%#v", items, rulings)
	}
}
