package field

import (
	"errors"
	"path/filepath"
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
