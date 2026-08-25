package field

import (
	"path/filepath"
	"sync"
	"testing"

	"task232-tonereview/internal/model"
	"task232-tonereview/internal/store"
)

func TestBug06_ArchivedBatchRejectsConcurrentUtteranceWrites(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "archive-write.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	m := NewManager(st)
	b, err := m.CreateBatch("B-ARCHIVE-WRITE", "archive", "lang", "researcher")
	if err != nil {
		t.Fatal(err)
	}
	sp, err := m.CreateSpeaker(b.ID, "speaker", "")
	if err != nil {
		t.Fatal(err)
	}
	if _, err := m.TransitionBatch(b.ID, model.BatchPendingReview); err != nil {
		t.Fatal(err)
	}
	if _, err := m.TransitionBatch(b.ID, model.BatchPublished); err != nil {
		t.Fatal(err)
	}
	if _, err := m.TransitionBatch(b.ID, model.BatchArchived); err != nil {
		t.Fatal(err)
	}

	const participants = 20
	var wg sync.WaitGroup
	var mu sync.Mutex
	successes := 0
	for i := 0; i < participants; i++ {
		wg.Add(1)
		go func(i int) {
			defer wg.Done()
			_, createErr := m.CreateUtterance(b.ID, sp.ID, "ma", "", "T1", []model.F0Sample{
				{TimeMS: 0, F0Hz: 200 + float64(i)}, {TimeMS: 50, F0Hz: 205 + float64(i)}, {TimeMS: 100, F0Hz: 210 + float64(i)},
			})
			if createErr == nil {
				mu.Lock()
				successes++
				mu.Unlock()
			}
		}(i)
	}
	wg.Wait()
	if successes != 0 {
		t.Fatalf("archived batch accepted %d concurrent utterance writes", successes)
	}
	us, err := st.ListUtterances(b.ID, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(us) != 0 {
		t.Fatalf("archived batch contains %d newly written utterances", len(us))
	}
}

