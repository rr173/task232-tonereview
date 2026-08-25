package model

import (
	"errors"
	"fmt"
	"strings"
)

// 领域错误集合：统一映射到 HTTP 状态码。
var (
	ErrNotFound       = errors.New("resource not found")
	ErrConflict       = errors.New("state conflict")
	ErrInvalidState   = errors.New("invalid state transition")
	ErrInvalidInput   = errors.New("invalid input")
	ErrFrozenVersion  = errors.New("frozen version is immutable")
	ErrDuplicate      = errors.New("duplicate sample digest")
	ErrTimeRegression = errors.New("sample time regression")
	ErrUnknownSpeaker = errors.New("unknown speaker")
	ErrSegmentMissing = errors.New("segment missing")
	ErrInsufficientF0 = errors.New("insufficient f0 samples")
)

// StateError 带期望/实际状态的迁移错误，便于上层给出精确提示。
type StateError struct {
	Entity string
	From   string
	To     string
}

func (e *StateError) Error() string {
	return fmt.Sprintf("invalid %s transition %s -> %s", e.Entity, e.From, e.To)
}

// IsStateError 判断 err 是否为状态迁移错误。
func IsStateError(err error) bool {
	var se *StateError
	return errors.As(err, &se)
}

// CheckTransition 校验状态机迁移表；不允许的迁移返回 *StateError。
func CheckTransition(entity, from, to string, table map[string][]string) error {
	nexts, ok := table[from]
	if !ok {
		return &StateError{Entity: entity, From: from, To: to}
	}
	for _, n := range nexts {
		if n == to {
			return nil
		}
	}
	return &StateError{Entity: entity, From: from, To: to}
}

// NormalizeCode 规范化批次/音段编码：去空白、转大写，用于幂等键。
func NormalizeCode(s string) string {
	return strings.ToUpper(strings.TrimSpace(s))
}

// ValidF0Range 校验基频值是否落在人类语音合理区间（40Hz~800Hz）。
func ValidF0Range(hz float64) bool {
	return hz >= 40.0 && hz <= 800.0
}
