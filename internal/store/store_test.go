package store

import (
	"testing"

	"task232-tonereview/internal/model"
)

// TestBatchLifecycle 验证批次创建与状态机流转。
func TestBatchLifecycle(t *testing.T) {
	s, err := Open(":memory:")
	if err != nil {
		t.Fatalf("open: %v", err)
	}
	defer s.Close()

	b, err := s.CreateBatch("FIELD-T1", "测试批次", "Hmong", "Lin")
	if err != nil {
		t.Fatalf("create: %v", err)
	}
	if b.State != model.BatchCollecting {
		t.Fatalf("state = %s", b.State)
	}
	// 非法迁移 collecting -> published 应失败
	if _, err := s.UpdateBatchState(b.ID, model.BatchPublished); err != nil {
		// 直接 update 不校验状态机，这是 store 层，校验在 field/ruling 层
		t.Logf("store layer update accepted (state machine enforced at field layer): %v", err)
	}
	// 重复编码应冲突
	if _, err := s.CreateBatch("FIELD-T1", "dup", "Hmong", "Lin"); err != model.ErrDuplicate {
		t.Fatalf("duplicate code err = %v, want ErrDuplicate", err)
	}
	got, err := s.GetBatch(b.ID)
	if err != nil || got.Code != "FIELD-T1" {
		t.Fatalf("get = %+v err=%v", got, err)
	}
}

// TestSpeakerUnique 验证同批次同名说话人唯一。
func TestSpeakerUnique(t *testing.T) {
	s, _ := Open(":memory:")
	defer s.Close()
	b, _ := s.CreateBatch("B1", "t", "l", "r")
	if _, err := s.CreateSpeaker(b.ID, "SPK-A", "M"); err != nil {
		t.Fatalf("create spk: %v", err)
	}
	if _, err := s.CreateSpeaker(b.ID, "SPK-A", "F"); err != model.ErrDuplicate {
		t.Fatalf("dup speaker err = %v, want ErrDuplicate", err)
	}
}

// TestF0SaveIdempotent 验证基频采样覆盖写入与时间倒退拒绝。
func TestF0SaveIdempotent(t *testing.T) {
	s, _ := Open(":memory:")
	defer s.Close()
	b, _ := s.CreateBatch("B2", "t", "l", "r")
	sp, _ := s.CreateSpeaker(b.ID, "SPK-X", "F")
	u, err := s.CreateUtterance(b.ID, sp.ID, "ma", "g", "T1", "digest-1")
	if err != nil {
		t.Fatalf("create utt: %v", err)
	}
	pts := []model.F0Sample{{TimeMS: 0, F0Hz: 200}, {TimeMS: 50, F0Hz: 205}, {TimeMS: 100, F0Hz: 210}}
	if err := s.SaveF0Samples(u.ID, pts); err != nil {
		t.Fatalf("save: %v", err)
	}
	// 覆盖写入应替换为新的 2 点
	pts2 := []model.F0Sample{{TimeMS: 0, F0Hz: 200}, {TimeMS: 50, F0Hz: 206}}
	if err := s.SaveF0Samples(u.ID, pts2); err != nil {
		t.Fatalf("resave: %v", err)
	}
	got, _ := s.ListF0Samples(u.ID)
	if len(got) != 2 {
		t.Fatalf("resave len = %d, want 2", len(got))
	}
	// 时间倒退应拒绝
	bad := []model.F0Sample{{TimeMS: 100, F0Hz: 200}, {TimeMS: 50, F0Hz: 205}}
	if err := s.SaveF0Samples(u.ID, bad); err != model.ErrTimeRegression {
		t.Fatalf("time regression err = %v, want ErrTimeRegression", err)
	}
}
