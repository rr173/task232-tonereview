package store

import (
	"database/sql"
	"errors"
	"fmt"

	"task232-tonereview/internal/model"
)


// ---------- 说话人 ----------

// CreateSpeaker 创建说话人；同批次同名冲突返回 ErrDuplicate。
func (s *Store) CreateSpeaker(batchID int64, name, sex string) (*model.Speaker, error) {
	now := nowUTC()
	res, err := s.db.Exec(
		`INSERT INTO speakers(batch_id, name, sex, base_mean_st, base_std_st, sample_count, created_at, updated_at)
		 VALUES(?, ?, ?, 0, 1, 0, ?, ?)`,
		batchID, name, sex, now, now,
	)
	if err != nil {
		if isUniqueViolation(err) {
			return nil, model.ErrDuplicate
		}
		return nil, fmt.Errorf("insert speaker: %w", err)
	}
	id, _ := res.LastInsertId()
	return s.GetSpeaker(id)
}

// GetSpeaker 按 id 查询说话人。
func (s *Store) GetSpeaker(id int64) (*model.Speaker, error) {
	row := s.db.QueryRow(
		`SELECT id, batch_id, name, sex, base_mean_st, base_std_st, sample_count, created_at, updated_at
		 FROM speakers WHERE id = ?`, id)
	var sp model.Speaker
	var createdAt, updatedAt string
	if err := row.Scan(&sp.ID, &sp.BatchID, &sp.Name, &sp.Sex,
		&sp.BaseMeanST, &sp.BaseStdST, &sp.SampleCount, &createdAt, &updatedAt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, model.ErrNotFound
		}
		return nil, err
	}
	sp.CreatedAt = parseTime(createdAt)
	sp.UpdatedAt = parseTime(updatedAt)
	return &sp, nil
}

// ListSpeakers 列出批次下全部说话人。
func (s *Store) ListSpeakers(batchID int64) ([]*model.Speaker, error) {
	rows, err := s.db.Query(
		`SELECT id, batch_id, name, sex, base_mean_st, base_std_st, sample_count, created_at, updated_at
		 FROM speakers WHERE batch_id = ? ORDER BY id`, batchID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*model.Speaker
	for rows.Next() {
		var sp model.Speaker
		var createdAt, updatedAt string
		if err := rows.Scan(&sp.ID, &sp.BatchID, &sp.Name, &sp.Sex,
			&sp.BaseMeanST, &sp.BaseStdST, &sp.SampleCount, &createdAt, &updatedAt); err != nil {
			return nil, err
		}
		sp.CreatedAt = parseTime(createdAt)
		sp.UpdatedAt = parseTime(updatedAt)
		out = append(out, &sp)
	}
	return out, rows.Err()
}

// UpdateSpeakerBaseline 更新说话人基线（半音均值/标准差）与采样数。
func (s *Store) UpdateSpeakerBaseline(id int64, meanST, stdST float64, n int) (*model.Speaker, error) {
	now := nowUTC()
	if _, err := s.db.Exec(
		`UPDATE speakers SET base_mean_st = ?, base_std_st = ?, sample_count = ?, updated_at = ?
		 WHERE id = ?`, meanST, stdST, n, now, id); err != nil {
		return nil, err
	}
	return s.GetSpeaker(id)
}


