package compare

import (
	"fmt"
	"path/filepath"
	"sync"
	"testing"

	"task232-tonereview/internal/model"
	"task232-tonereview/internal/normalize"
	"task232-tonereview/internal/store"
)

// TestGenerateOppositionsConcurrentReusesSingleRecord 验证并发生成同一批次同一音段
// 同一调对立时复用唯一规范记录：多请求并发调用 GenerateOppositions 不应报错、不应出现
// 重复对立记录、证据簇中每个片段恰好一行（无交错重复）。
func TestGenerateOppositionsConcurrentReusesSingleRecord(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "conc.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	b, _ := st.CreateBatch("B1", "t", "l", "r")
	sp, _ := st.CreateSpeaker(b.ID, "SPK-A", "M")
	mk := func(base float64) []model.F0Sample {
		return []model.F0Sample{
			{TimeMS: 0, F0Hz: base}, {TimeMS: 50, F0Hz: base + 2}, {TimeMS: 100, F0Hz: base + 4}, {TimeMS: 150, F0Hz: base + 6},
		}
	}
	var utts []int64
	for i := 0; i < 2; i++ {
		u, _ := st.CreateUtteranceWithF0(b.ID, sp.ID, "ma", "g", "T1", fmt.Sprintf("t1-%d", i), mk(200+float64(i)))
		st.UpdateUtteranceState(u.ID, model.UtteranceUsable)
		utts = append(utts, u.ID)
	}
	for i := 0; i < 2; i++ {
		u, _ := st.CreateUtteranceWithF0(b.ID, sp.ID, "ma", "g", "T2", fmt.Sprintf("t2-%d", i), mk(240+float64(i)))
		st.UpdateUtteranceState(u.ID, model.UtteranceUsable)
		utts = append(utts, u.ID)
	}
	norm := normalize.NewEstimator(st)
	norm.RecomputeBaseline(sp.ID)

	ana := NewAnalyzer(st, norm)
	const n = 16
	var wg sync.WaitGroup
	errs := make(chan error, n)
	for i := 0; i < n; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if _, err := ana.GenerateOppositions(b.ID); err != nil {
				errs <- err
			}
		}()
	}
	wg.Wait()
	close(errs)
	for e := range errs {
		t.Fatalf("concurrent generate returned error: %v", e)
	}
	opps, err := st.ListOppositions(b.ID, "")
	if err != nil {
		t.Fatal(err)
	}
	if len(opps) != 1 {
		t.Fatalf("expected 1 opposition record (reused), got %d", len(opps))
	}
	ev, _ := st.ListEvidence(opps[0].ID)
	seen := map[int64]int{}
	for _, e := range ev {
		seen[e.UtteranceID]++
	}
	if len(seen) != len(utts) {
		t.Fatalf("expected %d distinct utterances in cluster, got %d", len(utts), len(seen))
	}
	for uid, c := range seen {
		if c != 1 {
			t.Fatalf("utterance %d has %d evidence rows, want 1 (no concurrent duplication)", uid, c)
		}
	}
}

// TestGenerateOppositionsDifferentBatchesConcurrent 验证不同批次可并行生成互不阻塞，
// 且不会因为按批次串行化而产生跨批次相互失败。
func TestGenerateOppositionsDifferentBatchesConcurrent(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "multi.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	mk := func(base float64) []model.F0Sample {
		return []model.F0Sample{
			{TimeMS: 0, F0Hz: base}, {TimeMS: 50, F0Hz: base + 2}, {TimeMS: 100, F0Hz: base + 4}, {TimeMS: 150, F0Hz: base + 6},
		}
	}
	norm := normalize.NewEstimator(st)
	ana := NewAnalyzer(st, norm)
	batchIDs := make([]int64, 4)
	for k := range batchIDs {
		b, _ := st.CreateBatch(fmt.Sprintf("B%d", k), "t", "l", "r")
		sp, _ := st.CreateSpeaker(b.ID, "SPK", "M")
		st.CreateUtteranceWithF0(b.ID, sp.ID, "ma", "g", "T1", fmt.Sprintf("x1-%d", k), mk(200+float64(k)))
		st.CreateUtteranceWithF0(b.ID, sp.ID, "ma", "g", "T2", fmt.Sprintf("x2-%d", k), mk(260+float64(k)))
		us, _ := st.ListUtterances(b.ID, 0)
		for _, u := range us {
			st.UpdateUtteranceState(u.ID, model.UtteranceUsable)
		}
		norm.RecomputeBaseline(sp.ID)
		batchIDs[k] = b.ID
	}
	var wg sync.WaitGroup
	errs := make(chan error, len(batchIDs)*4)
	for _, bid := range batchIDs {
		for i := 0; i < 4; i++ {
			wg.Add(1)
			go func(id int64) {
				defer wg.Done()
				if _, err := ana.GenerateOppositions(id); err != nil {
					errs <- err
				}
			}(bid)
		}
	}
	wg.Wait()
	close(errs)
	for e := range errs {
		t.Fatalf("concurrent generate across batches failed: %v", e)
	}
	for _, bid := range batchIDs {
		opps, _ := st.ListOppositions(bid, "")
		if len(opps) != 1 {
			t.Fatalf("batch %d expected 1 opposition, got %d", bid, len(opps))
		}
	}
}
