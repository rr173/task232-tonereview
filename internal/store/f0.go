package store

import (
	"database/sql"
	"fmt"

	"task232-tonereview/internal/model"
)

// ---------- 基频采样 ----------

// SaveF0Samples 覆盖写入片段的基频采样（先删后插，保证幂等），
// 校验时间严格递增与 F0 合理区间。
func (s *Store) SaveF0Samples(utteranceID int64, pts []model.F0Sample) error {
	if _, err := s.db.Exec(`DELETE FROM f0_samples WHERE utterance_id = ?`, utteranceID); err != nil {
		return err
	}
	last := int64(-1)
	for _, p := range pts {
		if p.TimeMS <= last {
			return model.ErrTimeRegression
		}
		if !model.ValidF0Range(p.F0Hz) {
			return fmt.Errorf("%w: f0=%v at t=%d", model.ErrInvalidInput, p.F0Hz, p.TimeMS)
		}
		if _, err := s.db.Exec(`INSERT INTO f0_samples(utterance_id, time_ms, f0_hz) VALUES(?, ?, ?)`, utteranceID, p.TimeMS, p.F0Hz); err != nil {
			return err
		}
		last = p.TimeMS
	}
	return nil
}

func saveF0SamplesTx(tx *sql.Tx, utteranceID int64, pts []model.F0Sample) error {
	if _, err := tx.Exec(`DELETE FROM f0_samples WHERE utterance_id = ?`, utteranceID); err != nil {
		return err
	}
	last := int64(-1)
	for _, p := range pts {
		if p.TimeMS <= last {
			return model.ErrTimeRegression
		}
		if !model.ValidF0Range(p.F0Hz) {
			return fmt.Errorf("%w: f0=%v at t=%d", model.ErrInvalidInput, p.F0Hz, p.TimeMS)
		}
		last = p.TimeMS
		if _, err := tx.Exec(
			`INSERT INTO f0_samples(utterance_id, time_ms, f0_hz) VALUES(?, ?, ?)`,
			utteranceID, p.TimeMS, p.F0Hz); err != nil {
			return err
		}
	}
	return nil
}

// ListF0Samples 读取片段基频采样（按时间升序）。
func (s *Store) ListF0Samples(utteranceID int64) ([]model.F0Sample, error) {
	rows, err := s.db.Query(
		`SELECT utterance_id, time_ms, f0_hz FROM f0_samples WHERE utterance_id = ? ORDER BY time_ms`,
		utteranceID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.F0Sample
	for rows.Next() {
		var p model.F0Sample
		if err := rows.Scan(&p.UtteranceID, &p.TimeMS, &p.F0Hz); err != nil {
			return nil, err
		}
		out = append(out, p)
	}
	return out, rows.Err()
}
