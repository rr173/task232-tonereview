// Package field 实现田野批次与发音片段的领域逻辑：状态机、幂等摘要与校验。
package field

import (
	"crypto/sha256"
	"encoding/hex"
	"fmt"
	"strings"

	"task232-tonereview/internal/model"
	"task232-tonereview/internal/store"
)

// Manager 提供批次与片段管理操作。
type Manager struct {
	st *store.Store
}

// NewManager 构造批次/片段管理器。
func NewManager(st *store.Store) *Manager { return &Manager{st: st} }

// CreateBatch 创建批次并校验编码非空。
func (m *Manager) CreateBatch(code, title, language, researcher string) (*model.FieldBatch, error) {
	code = model.NormalizeCode(code)
	if code == "" {
		return nil, fmt.Errorf("%w: code empty", model.ErrInvalidInput)
	}
	if title == "" {
		return nil, fmt.Errorf("%w: title empty", model.ErrInvalidInput)
	}
	return m.st.CreateBatch(code, title, language, researcher)
}

// TransitionBatch 校验批次状态迁移后更新。
func (m *Manager) TransitionBatch(id int64, to string) (*model.FieldBatch, error) {
	b, err := m.st.GetBatch(id)
	if err != nil {
		return nil, err
	}
	if err := model.CheckTransition("batch", b.State, to, model.ValidBatchTransitions); err != nil {
		return nil, err
	}
	return m.st.UpdateBatchStateIfCurrent(id, b.State, to)
}

// CreateSpeaker 在批次下创建说话人；要求批次存在且未封存。
func (m *Manager) CreateSpeaker(batchID int64, name, sex string) (*model.Speaker, error) {
	b, err := m.st.GetBatch(batchID)
	if err != nil {
		return nil, err
	}
	if b.State == model.BatchArchived {
		return nil, fmt.Errorf("%w: batch archived", model.ErrConflict)
	}
	name = strings.TrimSpace(name)
	if name == "" {
		return nil, fmt.Errorf("%w: speaker name empty", model.ErrInvalidInput)
	}
	return m.st.CreateSpeaker(batchID, name, sex)
}

// CreateUtterance 创建发音片段；校验说话人归属批次、音段非空、声调标签非空，
// 并按摘要幂等（同录音重复导入返回 ErrDuplicate）。
func (m *Manager) CreateUtterance(batchID, speakerID int64, segment, gloss, toneLabel string,
	samples []model.F0Sample) (*model.Utterance, error) {
	b, err := m.st.GetBatch(batchID)
	if err != nil {
		return nil, err
	}
	if b.State == model.BatchArchived {
		return nil, fmt.Errorf("%w: batch archived", model.ErrConflict)
	}
	sp, err := m.st.GetSpeaker(speakerID)
	if err != nil {
		return nil, err
	}
	if sp.BatchID != batchID {
		return nil, fmt.Errorf("%w: speaker not in batch", model.ErrUnknownSpeaker)
	}
	segment = strings.TrimSpace(segment)
	toneLabel = strings.TrimSpace(toneLabel)
	if segment == "" {
		return nil, fmt.Errorf("%w: segment empty", model.ErrSegmentMissing)
	}
	if toneLabel == "" {
		return nil, fmt.Errorf("%w: tone label empty", model.ErrInvalidInput)
	}
	if len(samples) < 3 {
		return nil, fmt.Errorf("%w: need >= 3 samples, got %d", model.ErrInsufficientF0, len(samples))
	}
	digest := digestSamples(samples)
	u, err := m.st.CreateUtterance(batchID, speakerID, segment, gloss, toneLabel, digest)
	if err != nil {
		return nil, err
	}
	if err := m.st.SaveF0Samples(u.ID, samples); err != nil {
		return nil, err
	}
	return u, nil
}

// SaveF0Samples is the lifecycle-aware write path used by HTTP clients.
func (m *Manager) SaveF0Samples(utteranceID int64, samples []model.F0Sample) error {
	u, err := m.st.GetUtterance(utteranceID)
	if err != nil {
		return err
	}
	b, err := m.st.GetBatch(u.BatchID)
	if err != nil {
		return err
	}
	if b.State == model.BatchArchived || u.State == model.UtteranceExcluded {
		return fmt.Errorf("%w: clip is immutable", model.ErrConflict)
	}
	if len(samples) < 3 {
		return fmt.Errorf("%w: need >= 3 samples, got %d", model.ErrInsufficientF0, len(samples))
	}
	return m.st.SaveF0Samples(utteranceID, samples)
}

// TransitionUtterance 校验片段状态迁移（噪声/排除/恢复可用）。
func (m *Manager) TransitionUtterance(id int64, to string) (*model.Utterance, error) {
	u, err := m.st.GetUtterance(id)
	if err != nil {
		return nil, err
	}
	if err := model.CheckTransition("utterance", u.State, to, model.ValidUtteranceTransitions); err != nil {
		return nil, err
	}
	return m.st.UpdateUtteranceStateIfCurrent(id, u.State, to)
}

// digestSamples 由基频采样的 (time_ms,f0_hz) 序列计算 SHA-256 摘要作为幂等键。
func digestSamples(samples []model.F0Sample) string {
	h := sha256.New()
	for _, p := range samples {
		fmt.Fprintf(h, "%d:%.4f;", p.TimeMS, p.F0Hz)
	}
	return hex.EncodeToString(h.Sum(nil))
}
