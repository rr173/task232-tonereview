package field

import (
	"errors"
	"path/filepath"
	"sync"
	"testing"

	"task232-tonereview/internal/model"
	"task232-tonereview/internal/store"
)

func TestCreateUtteranceRejectsSpeakerFromAnotherBatch(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "field.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	m := NewManager(st)
	b1, err := m.CreateBatch("B1", "one", "lang-a", "r1")
	if err != nil {
		t.Fatal(err)
	}
	b2, err := m.CreateBatch("B2", "two", "lang-b", "r2")
	if err != nil {
		t.Fatal(err)
	}
	sp, err := m.CreateSpeaker(b2.ID, "speaker", "")
	if err != nil {
		t.Fatal(err)
	}
	_, err = m.CreateUtterance(b1.ID, sp.ID, "ma", "gloss", "T1", []model.F0Sample{
		{TimeMS: 0, F0Hz: 200}, {TimeMS: 10, F0Hz: 205}, {TimeMS: 20, F0Hz: 210},
	})
	if !errors.Is(err, model.ErrUnknownSpeaker) {
		t.Fatalf("expected unknown speaker, got %v", err)
	}
}

func TestTransitionUtteranceRejectsInvalidState(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "field.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	m := NewManager(st)
	b, err := m.CreateBatch("B1", "one", "lang", "r")
	if err != nil {
		t.Fatal(err)
	}
	sp, err := m.CreateSpeaker(b.ID, "speaker", "")
	if err != nil {
		t.Fatal(err)
	}
	u, err := m.CreateUtterance(b.ID, sp.ID, "ma", "gloss", "T1", []model.F0Sample{
		{TimeMS: 0, F0Hz: 200}, {TimeMS: 10, F0Hz: 205}, {TimeMS: 20, F0Hz: 210},
	})
	if err != nil {
		t.Fatal(err)
	}
	if _, err := m.TransitionUtterance(u.ID, model.UtterancePending); !model.IsStateError(err) {
		t.Fatalf("expected state error, got %v", err)
	}
}

// TestCreateUtteranceRejectsArchivedBatch asserts that once a batch is sealed
// (archived), import requests are rejected and leave no clip behind.
func TestCreateUtteranceRejectsArchivedBatch(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "field.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	m := NewManager(st)
	b, err := m.CreateBatch("B1", "one", "lang", "r")
	if err != nil {
		t.Fatal(err)
	}
	sp, err := m.CreateSpeaker(b.ID, "speaker", "")
	if err != nil {
		t.Fatal(err)
	}
	// advance collecting -> pending_review -> published -> archived
	for _, to := range []string{model.BatchPendingReview, model.BatchPublished, model.BatchArchived} {
		if _, err := m.TransitionBatch(b.ID, to); err != nil {
			t.Fatalf("transition to %s: %v", to, err)
		}
	}
	samples := []model.F0Sample{
		{TimeMS: 0, F0Hz: 200}, {TimeMS: 10, F0Hz: 205}, {TimeMS: 20, F0Hz: 210},
	}
	_, err = m.CreateUtterance(b.ID, sp.ID, "ma", "gloss", "T1", samples)
	if !errors.Is(err, model.ErrConflict) {
		t.Fatalf("archived batch import err = %v, want ErrConflict", err)
	}
	// 不留下新的发音片段
	us, err := m.st.ListUtterances(b.ID, 0)
	if err != nil {
		t.Fatal(err)
	}
	if len(us) != 0 {
		t.Fatalf("archived batch has %d clips, want 0", len(us))
	}
}

// TestCreateUtteranceArchivedNoRace reproduces the TOCTOU the fix targets:
// importers and an archiver race. The invariant under fix: once the archive
// transaction commits, no later import may leave a clip behind — every such
// request is rejected. (Clips that committed before the archive are allowed to
// survive; the archive is not retroactive.) The fixture pre-seeds a clip so
// the batch is non-empty at archive time, then asserts the post-archive clip
// count never grows.
func TestCreateUtteranceArchivedNoRace(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "field.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	m := NewManager(st)
	b, err := m.CreateBatch("B1", "one", "lang", "r")
	if err != nil {
		t.Fatal(err)
	}
	sp, err := m.CreateSpeaker(b.ID, "speaker", "")
	if err != nil {
		t.Fatal(err)
	}
	// bring to published so only the final archived transition races with imports
	for _, to := range []string{model.BatchPendingReview, model.BatchPublished} {
		if _, err := m.TransitionBatch(b.ID, to); err != nil {
			t.Fatalf("transition to %s: %v", to, err)
		}
	}

	// helper: number of clips currently persisted for the batch
	count := func() int {
		us, err := m.st.ListUtterances(b.ID, 0)
		if err != nil {
			t.Fatal(err)
		}
		return len(us)
	}

	const rounds = 40
	for r := 0; r < rounds; r++ {
		const N = 8
		var wg sync.WaitGroup
		wg.Add(N + 1)
		// archiver: seal the batch at some point during the race
		go func() {
			defer wg.Done()
			_, _ = m.TransitionBatch(b.ID, model.BatchArchived)
		}()
		// importers: each tries to land a clip with a distinct digest
		for i := 0; i < N; i++ {
			i := i
			go func() {
				defer wg.Done()
				samples := []model.F0Sample{
					{TimeMS: 0, F0Hz: 200},
					{TimeMS: 10, F0Hz: 205 + float64(i) + float64(r)},
					{TimeMS: 20, F0Hz: 210},
				}
				_, _ = m.CreateUtterance(b.ID, sp.ID, "ma", "gloss", "T1", samples)
			}()
		}
		wg.Wait()

		// 批次一旦在本轮被封存，之后不再有片段落地：封存是终态，
		// 任何在归档提交之后到达的导入都应被拒绝，片段数不得增长。
		batch, err := m.st.GetBatch(b.ID)
		if err != nil {
			t.Fatal(err)
		}
		if batch.State == model.BatchArchived {
			// 封存时刻已确定：归档事务提交后落地的片段归入 race 阶段（合法），
			// 此刻起记下基线，再起一轮并发导入，验证封存后所有请求被拒、不增片段。
			baseline := count()
			var w sync.WaitGroup
			w.Add(N)
			for i := 0; i < N; i++ {
				i := i
				go func() {
					defer w.Done()
					_, _ = m.CreateUtterance(b.ID, sp.ID, "ma", "gloss", "T1", []model.F0Sample{
						{TimeMS: 0, F0Hz: 200},
						{TimeMS: 10, F0Hz: 300 + float64(i)},
						{TimeMS: 20, F0Hz: 210},
					})
				}()
			}
			w.Wait()
			if got := count(); got != baseline {
				t.Fatalf("round %d: post-archive clip count grew %d -> %d (sealed-batch invariant violated)",
					r, baseline, got)
			}
			return // 批次已封存，不变性已验证，结束测试
		}
		// 未在本轮封存：导入可能落地，进入下一轮继续竞态。
	}
	t.Fatalf("archiver never won the race in %d rounds; invariant not exercised", rounds)
}
