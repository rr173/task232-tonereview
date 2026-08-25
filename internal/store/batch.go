package store

import (
	"database/sql"
	"errors"
	"fmt"

	"task232-tonereview/internal/model"
)

// ---------- 田野批次 ----------

// CreateBatch 创建批次；code 冲突返回 ErrDuplicate。
func (s *Store) CreateBatch(code, title, language, researcher string) (*model.FieldBatch, error) {
	now := nowUTC()
	res, err := s.db.Exec(
		`INSERT INTO field_batches(code, title, language, researcher, state, created_at, updated_at)
		 VALUES(?, ?, ?, ?, ?, ?, ?)`,
		model.NormalizeCode(code), title, language, researcher, model.BatchCollecting, now, now,
	)
	if err != nil {
		if isUniqueViolation(err) {
			return nil, model.ErrDuplicate
		}
		return nil, fmt.Errorf("insert batch: %w", err)
	}
	id, _ := res.LastInsertId()
	return s.GetBatch(id)
}

// GetBatch 按 id 查询批次。
func (s *Store) GetBatch(id int64) (*model.FieldBatch, error) {
	row := s.db.QueryRow(
		`SELECT id, code, title, language, researcher, state, created_at, updated_at, COALESCE(archived_at, '')
		 FROM field_batches WHERE id = ?`, id)
	var b model.FieldBatch
	var createdAt, updatedAt, archived string
	if err := row.Scan(&b.ID, &b.Code, &b.Title, &b.Language, &b.Researcher, &b.State,
		&createdAt, &updatedAt, &archived); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, model.ErrNotFound
		}
		return nil, err
	}
	b.CreatedAt = parseTime(createdAt)
	b.UpdatedAt = parseTime(updatedAt)
	if archived != "" {
		t := parseTime(archived)
		b.ArchivedAt = &t
	}
	return &b, nil
}

// GetBatchByCode 按编号查询批次。
func (s *Store) GetBatchByCode(code string) (*model.FieldBatch, error) {
	row := s.db.QueryRow(
		`SELECT id, code, title, language, researcher, state, created_at, updated_at, COALESCE(archived_at, '')
		 FROM field_batches WHERE code = ?`, model.NormalizeCode(code))
	var b model.FieldBatch
	var createdAt, updatedAt, archived string
	if err := row.Scan(&b.ID, &b.Code, &b.Title, &b.Language, &b.Researcher, &b.State,
		&createdAt, &updatedAt, &archived); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, model.ErrNotFound
		}
		return nil, err
	}
	b.CreatedAt = parseTime(createdAt)
	b.UpdatedAt = parseTime(updatedAt)
	if archived != "" {
		t := parseTime(archived)
		b.ArchivedAt = &t
	}
	return &b, nil
}

// ListBatches 列出批次，可按状态过滤。
func (s *Store) ListBatches(state string) ([]*model.FieldBatch, error) {
	query := `SELECT id, code, title, language, researcher, state, created_at, updated_at, COALESCE(archived_at, '')
	          FROM field_batches`
	var args []any
	if state != "" {
		query += ` WHERE state = ?`
		args = append(args, state)
	}
	query += ` ORDER BY id DESC`
	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*model.FieldBatch
	for rows.Next() {
		var b model.FieldBatch
		var createdAt, updatedAt, archived string
		if err := rows.Scan(&b.ID, &b.Code, &b.Title, &b.Language, &b.Researcher, &b.State,
			&createdAt, &updatedAt, &archived); err != nil {
			return nil, err
		}
		b.CreatedAt = parseTime(createdAt)
		b.UpdatedAt = parseTime(updatedAt)
		if archived != "" {
			t := parseTime(archived)
			b.ArchivedAt = &t
		}
		out = append(out, &b)
	}
	return out, rows.Err()
}

// UpdateBatchState 更新批次状态，返回更新后的批次。
func (s *Store) UpdateBatchState(id int64, state string) (*model.FieldBatch, error) {
	now := nowUTC()
	query := `UPDATE field_batches SET state = ?, updated_at = ? WHERE id = ?`
	args := []any{state, now, id}
	if state == model.BatchArchived {
		query = `UPDATE field_batches SET state = ?, updated_at = ?, archived_at = ? WHERE id = ?`
		args = []any{state, now, now, id}
	}
	res, err := s.db.Exec(query, args...)
	if err != nil {
		return nil, err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return nil, model.ErrNotFound
	}
	b, err := s.GetBatch(id)
	if err != nil {
		return nil, err
	}
	if state == model.BatchArchived {
		t := parseTime(now)
		b.ArchivedAt = &t
	}
	return b, nil
}

// rejectIfBatchArchivedTx 在事务内原子校验批次是否已封存（终态）。
// 与插入片段同一事务执行，杜绝「先读后写」的 TOCTOU 竞态：批次一旦被归档
// 操作转入 archived，并发导入请求都在此被拒绝，不会留下新的发音片段。
func rejectIfBatchArchivedTx(tx *sql.Tx, batchID int64) error {
	var state string
	err := tx.QueryRow(`SELECT state FROM field_batches WHERE id = ?`, batchID).Scan(&state)
	if err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return model.ErrNotFound
		}
		return fmt.Errorf("load batch state: %w", err)
	}
	if state == model.BatchArchived {
		return fmt.Errorf("%w: batch archived", model.ErrConflict)
	}
	return nil
}

// UpdateBatchStateIfCurrent performs a compare-and-swap state transition so
// concurrent callers cannot both claim the same lifecycle edge.
func (s *Store) UpdateBatchStateIfCurrent(id int64, from, state string) (*model.FieldBatch, error) {
	now := nowUTC()
	query := `UPDATE field_batches SET state = ?, updated_at = ? WHERE id = ? AND state = ?`
	args := []any{state, now, id, from}
	if state == model.BatchArchived {
		query = `UPDATE field_batches SET state = ?, updated_at = ?, archived_at = ? WHERE id = ? AND state = ?`
		args = []any{state, now, now, id, from}
	}
	res, err := s.db.Exec(query, args...)
	if err != nil {
		return nil, err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		if _, err := s.GetBatch(id); err != nil {
			return nil, err
		}
		return nil, fmt.Errorf("%w: batch state changed concurrently", model.ErrConflict)
	}
	b, err := s.GetBatch(id)
	if err != nil {
		return nil, err
	}
	if state == model.BatchArchived {
		t := parseTime(now)
		b.ArchivedAt = &t
	}
	return b, nil
}
