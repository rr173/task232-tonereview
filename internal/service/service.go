// Package service 编排 field / normalize / compare / ruling 业务包，供 HTTP 层调用。
package service

import (
	"errors"
	"fmt"

	"task232-tonereview/internal/compare"
	"task232-tonereview/internal/field"
	"task232-tonereview/internal/model"
	"task232-tonereview/internal/normalize"
	"task232-tonereview/internal/ruling"
	"task232-tonereview/internal/store"
)

// Service 聚合各领域管理器。
type Service struct {
	st      *store.Store
	Field   *field.Manager
	Normal  *normalize.Estimator
	Analyze *compare.Analyzer
	Ruling  *ruling.Manager
}

// New 构造服务。
func New(st *store.Store) *Service {
	fieldMgr := field.NewManager(st)
	norm := normalize.NewEstimator(st)
	ana := compare.NewAnalyzer(st, norm)
	return &Service{
		st:      st,
		Field:   fieldMgr,
		Normal:  norm,
		Analyze: ana,
		Ruling:  ruling.NewManager(st),
	}
}

// Store 暴露底层仓储（供 HTTP 层只读查询）。
func (s *Service) Store() *store.Store { return s.st }

// SelfCheck 返回系统级统计（供 /api/health 使用）。
func (s *Service) SelfCheck() (map[string]any, error) {
	batches, err := s.st.ListBatches("")
	if err != nil {
		return nil, err
	}
	totalUtterances := 0
	totalOppositions := 0
	totalFrozen := 0
	for _, b := range batches {
		st, err := s.st.BatchStats(b.ID)
		if err != nil {
			return nil, err
		}
		totalUtterances += st.UtteranceCount
		totalOppositions += st.OppositionCount
		totalFrozen += st.FrozenCount
	}
	return map[string]any{
		"status":          "ok",
		"batches":         len(batches),
		"utterances":      totalUtterances,
		"oppositions":     totalOppositions,
		"frozen_versions": totalFrozen,
	}, nil
}

// DigestResult 辅助输出：给创建片段接口返回生成的摘要信息。
func (s *Service) DigestResult(u *model.Utterance) map[string]any {
	return map[string]any{
		"id":           u.ID,
		"batch_id":     u.BatchID,
		"speaker_id":   u.SpeakerID,
		"segment":      u.Segment,
		"tone_label":   u.ToneLabel,
		"state":        u.State,
		"sample_count": f0Count(s.st, u.ID),
	}
}

func f0Count(st *store.Store, utteranceID int64) int {
	pts, err := st.ListF0Samples(utteranceID)
	if err != nil {
		return 0
	}
	return len(pts)
}

// EnsureInt64 把任意数值转 int64（HTTP 层解包用）。
func EnsureInt64(v any) (int64, error) {
	switch n := v.(type) {
	case float64:
		return int64(n), nil
	case int64:
		return n, nil
	case int:
		return int64(n), nil
	default:
		return 0, fmt.Errorf("not a number: %v", v)
	}
}

// ModelErrToHTTP 把领域错误映射为 (status, message)，供 HTTP 层复用。
func ModelErrToHTTP(err error) (int, string) {
	switch {
	case err == nil:
		return 200, ""
	case errors.Is(err, model.ErrNotFound):
		return 404, "resource not found"
	case errors.Is(err, model.ErrDuplicate):
		return 409, "duplicate resource"
	case errors.Is(err, model.ErrFrozenVersion):
		return 409, "frozen version is immutable"
	case model.IsStateError(err):
		return 409, err.Error()
	case errors.Is(err, model.ErrInvalidInput) ||
		errors.Is(err, model.ErrTimeRegression) ||
		errors.Is(err, model.ErrUnknownSpeaker) ||
		errors.Is(err, model.ErrSegmentMissing) ||
		errors.Is(err, model.ErrInsufficientF0) ||
		errors.Is(err, model.ErrConflict):
		return 400, err.Error()
	default:
		return 500, err.Error()
	}
}
