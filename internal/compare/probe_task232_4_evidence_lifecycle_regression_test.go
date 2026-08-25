package compare

import (
	"fmt"
	"path/filepath"
	"testing"

	"task232-tonereview/internal/field"
	"task232-tonereview/internal/model"
	"task232-tonereview/internal/normalize"
	"task232-tonereview/internal/store"
)

func TestBug04_StateChangeInvalidatesOppositionEvidence(t *testing.T) {
	st, err := store.Open(filepath.Join(t.TempDir(), "evidence.db"))
	if err != nil {
		t.Fatal(err)
	}
	defer st.Close()

	batch, err := st.CreateBatch("B-EVIDENCE", "evidence", "lang", "researcher")
	if err != nil {
		t.Fatal(err)
	}
	sp, err := st.CreateSpeaker(batch.ID, "speaker", "")
	if err != nil {
		t.Fatal(err)
	}
	fieldMgr := field.NewManager(st)
	mk := func(tone string, base float64) *model.Utterance {
		u, createErr := st.CreateUtteranceWithF0(batch.ID, sp.ID, "ma", "", tone, tone+"-"+formatFloat(base), []model.F0Sample{
			{TimeMS: 0, F0Hz: base}, {TimeMS: 50, F0Hz: base + 8}, {TimeMS: 100, F0Hz: base + 16}, {TimeMS: 150, F0Hz: base + 24},
		})
		if createErr != nil {
			t.Fatal(createErr)
		}
		if _, transitionErr := fieldMgr.TransitionUtterance(u.ID, model.UtteranceUsable); transitionErr != nil {
			t.Fatal(transitionErr)
		}
		return u
	}
	_ = mk("T1", 200)
	_ = mk("T1", 201)
	t2a := mk("T2", 250)
		u2, _ := st.CreateUtteranceWithF0(batch.ID, sp.ID, "ma", "", "T2", "T2-second", []model.F0Sample{
		{TimeMS: 0, F0Hz: 251}, {TimeMS: 50, F0Hz: 259}, {TimeMS: 100, F0Hz: 267}, {TimeMS: 150, F0Hz: 275},
	})
	if _, err := fieldMgr.TransitionUtterance(u2.ID, model.UtteranceUsable); err != nil {
		t.Fatal(err)
	}
	if _, err := normalize.NewEstimator(st).RecomputeBaseline(sp.ID); err != nil {
		t.Fatal(err)
	}

	analyzer := NewAnalyzer(st, normalize.NewEstimator(st))
	opps, err := analyzer.GenerateOppositions(batch.ID)
	if err != nil || len(opps) != 1 {
		t.Fatalf("initial generation: len=%d err=%v", len(opps), err)
	}
	evidence, err := st.ListEvidence(opps[0].ID)
	if err != nil || len(evidence) != 4 {
		t.Fatalf("initial evidence: len=%d err=%v", len(evidence), err)
	}

	if _, err := fieldMgr.TransitionUtterance(u2.ID, model.UtteranceExcluded); err != nil {
		t.Fatal(err)
	}
	if _, err := fieldMgr.TransitionUtterance(t2a.ID, model.UtteranceExcluded); err != nil {
		t.Fatal(err)
	}
	evidence, err = st.ListEvidence(opps[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(evidence) != 2 {
		t.Fatalf("excluded utterance left stale evidence: got %d rows", len(evidence))
	}

	if _, err := analyzer.GenerateOppositions(batch.ID); err != nil {
		t.Fatal(err)
	}
	got, err := st.GetOpposition(opps[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	if got.State != model.OppositionInsufficient {
		t.Fatalf("state after one side disappears = %q, want %q", got.State, model.OppositionInsufficient)
	}
	evidence, err = st.ListEvidence(opps[0].ID)
	if err != nil {
		t.Fatal(err)
	}
	if len(evidence) != 0 {
		t.Fatalf("insufficient opposition retained evidence: %d rows", len(evidence))
	}
}

func formatFloat(v float64) string {
	return fmt.Sprintf("%.1f", v)
}
