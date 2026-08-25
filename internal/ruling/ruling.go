// Package ruling 实现声调对立裁决与分析版本冻结/替代的领域逻辑。
package ruling

import (
	"fmt"

	"task232-tonereview/internal/model"
	"task232-tonereview/internal/store"
)

// Manager 负责裁决与版本管理。
type Manager struct {
	st *store.Store
}

// NewManager 构造裁决/版本管理器。
func NewManager(st *store.Store) *Manager { return &Manager{st: st} }

// RuleOpposition 对候选对立作出裁决：确认 / 否决 / 证据不足。
// 记录裁决历史；已冻结版本的批次不允许再裁决（需先 supersede 冻结版本）。
func (m *Manager) RuleOpposition(oppositionID int64, action, note, ruledBy string) (*model.ToneOpposition, error) {
	o, err := m.st.GetOpposition(oppositionID)
	if err != nil {
		return nil, err
	}
	// 动作归一化。
	switch action {
	case "confirm":
		action = model.OppositionConfirmed
	case "reject":
		action = model.OppositionRejected
	case "insufficient":
		action = model.OppositionInsufficient
	default:
		return nil, fmt.Errorf("%w: action %q", model.ErrInvalidInput, action)
	}
	// 冻结版本约束（最外层不变量）：存在冻结版本时禁止再裁决。
	frozen, err := m.hasFrozenVersion(o.BatchID)
	if err != nil {
		return nil, err
	}
	if frozen {
		return nil, fmt.Errorf("%w: batch has frozen version", model.ErrFrozenVersion)
	}
	if err := model.CheckTransition("opposition", o.State, action, model.ValidOppositionTransitions); err != nil {
		return nil, err
	}
	upd, err := m.st.UpdateOppositionStateIfCurrent(oppositionID, o.State, action, note, ruledBy)
	if err != nil {
		return nil, err
	}
	if err := m.st.AddRuling(oppositionID, action, note, ruledBy); err != nil {
		return nil, err
	}
	return upd, nil
}

// hasFrozenVersion 判断批次是否存在冻结版本。
func (m *Manager) hasFrozenVersion(batchID int64) (bool, error) {
	vs, err := m.st.ListVersions(batchID)
	if err != nil {
		return false, err
	}
	for _, v := range vs {
		if v.State == model.VersionFrozen {
			return true, nil
		}
	}
	return false, nil
}

// CreateVersion 创建分析版本（草稿），自动带入当前所有已裁决对立作为条目。
func (m *Manager) CreateVersion(batchID int64, label, summary string) (*model.AnalysisVersion, error) {
	v, err := m.st.CreateVersion(batchID, label, summary)
	if err != nil {
		return nil, err
	}
	items, err := m.buildVersionItems(batchID)
	if err != nil {
		return nil, err
	}
	if err := m.st.ReplaceVersionItems(v.ID, items); err != nil {
		return nil, err
	}
	return v, nil
}

// buildVersionItems 收集批次内所有已裁决对立为版本条目。
func (m *Manager) buildVersionItems(batchID int64) ([]model.VersionItem, error) {
	opps, err := m.st.ListOppositions(batchID, "")
	if err != nil {
		return nil, err
	}
	var items []model.VersionItem
	for _, o := range opps {
		if o.State != model.OppositionConfirmed &&
			o.State != model.OppositionRejected &&
			o.State != model.OppositionInsufficient {
			continue
		}
		items = append(items, model.VersionItem{
			OppositionID: o.ID,
			Segment:      o.Segment,
			ToneA:        o.ToneA,
			ToneB:        o.ToneB,
			Verdict:      o.State,
			MeanDist:     o.MeanDist,
		})
	}
	return items, nil
}

// TransitionVersion 校验版本状态迁移（draft->shared->frozen->superseded）。
// 冻结前刷新版本条目快照（保证冻结内容与最新裁决一致）。
func (m *Manager) TransitionVersion(versionID int64, to string) (*model.AnalysisVersion, error) {
	v, err := m.st.GetVersion(versionID)
	if err != nil {
		return nil, err
	}
	if err := model.CheckTransition("version", v.State, to, model.ValidVersionTransitions); err != nil {
		return nil, err
	}
	if to == model.VersionFrozen {
		items, err := m.buildVersionItems(v.BatchID)
		if err != nil {
			return nil, err
		}
		if err := m.st.ReplaceVersionItems(v.ID, items); err != nil {
			return nil, err
		}
	}
	return m.st.UpdateVersionState(versionID, to)
}

// FreezeVersion 冻结版本（共享后冻结），等价于 TransitionVersion(versionID, "frozen")。
func (m *Manager) FreezeVersion(versionID int64) (*model.AnalysisVersion, error) {
	return m.TransitionVersion(versionID, model.VersionFrozen)
}

// SupersedeVersion 替代冻结版本（终态）。
func (m *Manager) SupersedeVersion(versionID int64) (*model.AnalysisVersion, error) {
	return m.TransitionVersion(versionID, model.VersionSuperseded)
}
