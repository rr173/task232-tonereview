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

// TestCreateUtteranceWithInvalidF0LeavesNoOrphan 验证导入含非法基频采样点
// 的片段失败后，数据库中不留下孤立的片段记录（事务整体回滚）。
func TestCreateUtteranceWithInvalidF0LeavesNoOrphan(t *testing.T) {
	cases := []struct {
		name    string
		segment string
		samples []model.F0Sample
		wantErr error
	}{
		{
			name:    "f0 out of range",
			segment: "ma",
			samples: []model.F0Sample{
				{TimeMS: 0, F0Hz: 200}, {TimeMS: 50, F0Hz: 9999}, {TimeMS: 100, F0Hz: 210},
			},
			wantErr: model.ErrInvalidInput,
		},
		{
			name:    "time regression",
			segment: "ma2",
			samples: []model.F0Sample{
				{TimeMS: 100, F0Hz: 200}, {TimeMS: 50, F0Hz: 205}, {TimeMS: 60, F0Hz: 210},
			},
			wantErr: model.ErrTimeRegression,
		},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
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
			_, err = m.CreateUtterance(b.ID, sp.ID, tc.segment, "gloss", "T1", tc.samples)
			if !errors.Is(err, tc.wantErr) {
				t.Fatalf("expected %v, got %v", tc.wantErr, err)
			}
			us, err := st.ListUtterances(b.ID, 0)
			if err != nil {
				t.Fatal(err)
			}
			if len(us) != 0 {
				t.Fatalf("orphan utterance left behind: got %d records, want 0", len(us))
			}
		})
	}
}
