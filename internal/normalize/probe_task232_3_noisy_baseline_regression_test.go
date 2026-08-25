package normalize

import (
	"path/filepath"
	"testing"

	"task232-tonereview/internal/field"
	"task232-tonereview/internal/model"
	"task232-tonereview/internal/store"
)

func TestBug03_NoisyUtteranceIsExcludedFromSpeakerBaseline(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "bug3.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	f := field.NewManager(st)
	b, _ := f.CreateBatch("B3", "baseline", "lang", "r")
	sp, _ := f.CreateSpeaker(b.ID, "speaker", "")
	u1, err := f.CreateUtterance(b.ID, sp.ID, "ma", "", "T1", probeSamples(200))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.TransitionUtterance(u1.ID, model.UtteranceUsable); err != nil {
		t.Fatal(err)
	}
	u1b, err := f.CreateUtterance(b.ID, sp.ID, "ma", "", "T1", probeSamples(210))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.TransitionUtterance(u1b.ID, model.UtteranceUsable); err != nil {
		t.Fatal(err)
	}
	u2, err := f.CreateUtterance(b.ID, sp.ID, "ma", "", "T2", probeSamples(500))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := f.TransitionUtterance(u2.ID, model.UtteranceNoisy); err != nil {
		t.Fatal(err)
	}
	baseline, err := NewEstimator(st).RecomputeBaseline(sp.ID)
	if err != nil {
		t.Fatal(err)
	}
	if baseline.SampleCount != 6 {
		t.Fatalf("baseline sample count=%d, want only usable samples", baseline.SampleCount)
	}
}

func probeSamples(hz float64) []model.F0Sample {
	return []model.F0Sample{{TimeMS: 0, F0Hz: hz}, {TimeMS: 10, F0Hz: hz + 2}, {TimeMS: 20, F0Hz: hz + 4}}
}
