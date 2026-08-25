package field

import (
	"errors"
	"path/filepath"
	"testing"

	"task232-tonereview/internal/model"
	"task232-tonereview/internal/normalize"
	"task232-tonereview/internal/store"
)

func TestBug07_UsabilityChangeInvalidatesSpeakerBaseline(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "baseline.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()
	m := NewManager(st)
	b, err := m.CreateBatch("B-BASELINE", "baseline", "lang", "researcher")
	if err != nil {
		t.Fatal(err)
	}
	sp, err := m.CreateSpeaker(b.ID, "speaker", "")
	if err != nil {
		t.Fatal(err)
	}
	var utterances []*model.Utterance
	for i := 0; i < 3; i++ {
		u, createErr := m.CreateUtterance(b.ID, sp.ID, "ma", "", "T1", []model.F0Sample{
			{TimeMS: 0, F0Hz: 200 + float64(i)}, {TimeMS: 50, F0Hz: 205 + float64(i)}, {TimeMS: 100, F0Hz: 210 + float64(i)}, {TimeMS: 150, F0Hz: 215 + float64(i)},
		})
		if createErr != nil {
			t.Fatal(createErr)
		}
		if _, err := m.TransitionUtterance(u.ID, model.UtteranceUsable); err != nil {
			t.Fatal(err)
		}
		utterances = append(utterances, u)
	}
	norm := normalize.NewEstimator(st)
	if _, err := norm.RecomputeBaseline(sp.ID); err != nil {
		t.Fatal(err)
	}
	baseline, err := st.GetSpeaker(sp.ID)
	if err != nil {
		t.Fatal(err)
	}
	if baseline.SampleCount != 12 {
		t.Fatalf("initial sample count = %d", baseline.SampleCount)
	}
	if _, err := m.TransitionUtterance(utterances[0].ID, model.UtteranceNoisy); err != nil {
		t.Fatal(err)
	}
	baseline, err = st.GetSpeaker(sp.ID)
	if err != nil {
		t.Fatal(err)
	}
	if baseline.SampleCount != 0 {
		t.Fatalf("stale baseline sample count = %d", baseline.SampleCount)
	}
	if _, err := norm.NormalizeUtterance(utterances[1].ID); !errors.Is(err, model.ErrInsufficientF0) {
		t.Fatalf("normalize with invalidated baseline: %v", err)
	}
	if _, err := norm.RecomputeBaseline(sp.ID); err != nil {
		t.Fatal(err)
	}
	baseline, err = st.GetSpeaker(sp.ID)
	if err != nil {
		t.Fatal(err)
	}
	if baseline.SampleCount != 8 {
		t.Fatalf("recomputed sample count = %d, want 8", baseline.SampleCount)
	}
}

