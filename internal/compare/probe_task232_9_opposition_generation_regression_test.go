package compare_test

import (
	"path/filepath"
	"sync"
	"testing"

	"task232-tonereview/internal/model"
	"task232-tonereview/internal/service"
	"task232-tonereview/internal/store"
)

func TestBug09_ConcurrentOppositionGenerationReusesOneRecord(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "bug9.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	svc := service.New(st)
	b, _ := svc.Field.CreateBatch("B9", "generation", "lang", "r")
	sp, _ := svc.Field.CreateSpeaker(b.ID, "speaker", "")
	for _, item := range []struct{ tone string; hz float64 }{{"T1", 200}, {"T2", 280}} {
		u, err := svc.Field.CreateUtterance(b.ID, sp.ID, "ma", "", item.tone, probeSamples9(item.hz))
		if err != nil {
			t.Fatal(err)
		}
		if _, err := svc.Field.TransitionUtterance(u.ID, model.UtteranceUsable); err != nil {
			t.Fatal(err)
		}
	}
	if _, err := svc.Normal.RecomputeBaseline(sp.ID); err != nil {
		t.Fatal(err)
	}
	var wg sync.WaitGroup
	for i := 0; i < 20; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := svc.Analyze.GenerateOppositions(b.ID); err != nil {
				t.Errorf("generate: %v", err)
			}
		}()
	}
	wg.Wait()
	opps, err := st.ListOppositions(b.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(opps) != 1 {
		t.Fatalf("opposition rows=%d, want one canonical record", len(opps))
	}
}

func probeSamples9(hz float64) []model.F0Sample {
	return []model.F0Sample{{TimeMS: 0, F0Hz: hz}, {TimeMS: 50, F0Hz: hz + 8}, {TimeMS: 100, F0Hz: hz + 16}, {TimeMS: 150, F0Hz: hz + 24}}
}
