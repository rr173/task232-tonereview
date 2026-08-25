package store

import (
	"database/sql"
	"errors"
	"fmt"

	"task232-tonereview/internal/model"
)

// ---------- 发音片段 ----------

// CreateUtterance 创建发音片段；同摘要（幂等键）返回 ErrDuplicate。
func (s *Store) CreateUtterance(batchID, speakerID int64, segment, gloss, toneLabel, digest string) (*model.Utterance, error) {
	now := nowUTC()
	res, err := s.db.Exec(
		`INSERT INTO utterances(batch_id, speaker_id, segment, gloss, tone_label, state, sample_digest, created_at, updated_at)
		 VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		batchID, speakerID, segment, gloss, toneLabel, model.UtterancePending, digest, now, now,
	)
	if err != nil {
		if isUniqueViolation(err) {
			return nil, model.ErrDuplicate
		}
		return nil, fmt.Errorf("insert utterance: %w", err)
	}
	id, _ := res.LastInsertId()
	return s.GetUtterance(id)
}

// CreateUtteranceWithF0 atomically creates a clip and its samples. A failed
// sample validation must not leave a clip without its evidence points.
func (s *Store) CreateUtteranceWithF0(batchID, speakerID int64, segment, gloss, toneLabel, digest string, pts []model.F0Sample) (*model.Utterance, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return nil, err
	}
	defer tx.Rollback()
	// 在同一事务内原子校验批次未封存，杜绝与归档操作之间的 TOCTOU 竞态：
	// 批次一旦封存，并发导入请求都会在此被拒绝，不会留下新片段。
	if err := rejectIfBatchArchivedTx(tx, batchID); err != nil {
		return nil, err
	}
	// now 在事务取得写锁之后采样，使其反映真实提交顺序：若插入发生在归档之后，
	// 事务会因上面的校验失败而中止；故留存片段的 created_at 必不晚于归档时刻。
	now := nowUTC()
	res, err := tx.Exec(
		`INSERT INTO utterances(batch_id, speaker_id, segment, gloss, tone_label, state, sample_digest, created_at, updated_at)
		 VALUES(?, ?, ?, ?, ?, ?, ?, ?, ?)`,
		batchID, speakerID, segment, gloss, toneLabel, model.UtterancePending, digest, now, now,
	)
	if err != nil {
		if isUniqueViolation(err) {
			return nil, model.ErrDuplicate
		}
		return nil, fmt.Errorf("insert utterance: %w", err)
	}
	id, err := res.LastInsertId()
	if err != nil {
		return nil, err
	}
	if err := saveF0SamplesTx(tx, id, pts); err != nil {
		return nil, err
	}
	if err := tx.Commit(); err != nil {
		return nil, err
	}
	return s.GetUtterance(id)
}

// GetUtterance 按 id 查询片段。
func (s *Store) GetUtterance(id int64) (*model.Utterance, error) {
	row := s.db.QueryRow(
		`SELECT id, batch_id, speaker_id, segment, gloss, tone_label, state, sample_digest, created_at, updated_at
		 FROM utterances WHERE id = ?`, id)
	var u model.Utterance
	var createdAt, updatedAt string
	if err := row.Scan(&u.ID, &u.BatchID, &u.SpeakerID, &u.Segment, &u.Gloss, &u.ToneLabel,
		&u.State, &u.SampleDigest, &createdAt, &updatedAt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, model.ErrNotFound
		}
		return nil, err
	}
	u.CreatedAt = parseTime(createdAt)
	u.UpdatedAt = parseTime(updatedAt)
	return &u, nil
}

// ListUtterances 列出批次下片段，可按说话人过滤。
func (s *Store) ListUtterances(batchID int64, speakerID int64) ([]*model.Utterance, error) {
	query := `SELECT id, batch_id, speaker_id, segment, gloss, tone_label, state, sample_digest, created_at, updated_at
	          FROM utterances WHERE batch_id = ?`
	var args []any = []any{batchID}
	if speakerID > 0 {
		query += ` AND speaker_id = ?`
		args = append(args, speakerID)
	}
	query += ` ORDER BY id`
	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*model.Utterance
	for rows.Next() {
		var u model.Utterance
		var createdAt, updatedAt string
		if err := rows.Scan(&u.ID, &u.BatchID, &u.SpeakerID, &u.Segment, &u.Gloss, &u.ToneLabel,
			&u.State, &u.SampleDigest, &createdAt, &updatedAt); err != nil {
			return nil, err
		}
		u.CreatedAt = parseTime(createdAt)
		u.UpdatedAt = parseTime(updatedAt)
		out = append(out, &u)
	}
	return out, rows.Err()
}

// UpdateUtteranceState 更新片段状态。
func (s *Store) UpdateUtteranceState(id int64, state string) (*model.Utterance, error) {
	now := nowUTC()
	res, err := s.db.Exec(`UPDATE utterances SET state = ?, updated_at = ? WHERE id = ?`, state, now, id)
	if err != nil {
		return nil, err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return nil, model.ErrNotFound
	}
	return s.GetUtterance(id)
}

// UpdateUtteranceStateIfCurrent performs a compare-and-swap transition.
func (s *Store) UpdateUtteranceStateIfCurrent(id int64, from, state string) (*model.Utterance, error) {	now := nowUTC()
	res, err := s.db.Exec(`UPDATE utterances SET state = ?, updated_at = ? WHERE id = ? AND state = ?`, state, now, id, from)
	if err != nil {
		return nil, err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		if _, err := s.GetUtterance(id); err != nil {
			return nil, err
		}
		return nil, fmt.Errorf("%w: clip state changed concurrently", model.ErrConflict)
	}
	return s.GetUtterance(id)
}
