package store

import (
	"database/sql"
	"errors"
	"fmt"

	"task232-tonereview/internal/model"
)

// ---------- 声调对立 ----------

// CreateOpposition 创建候选声调对立；同批次同音段同调对冲突返回 ErrDuplicate，
// 供上层在并发竞态时复用既有的规范对立记录。
func (s *Store) CreateOpposition(batchID int64, segment, toneA, toneB string, meanDist float64) (*model.ToneOpposition, error) {
	now := nowUTC()
	res, err := s.db.Exec(
		`INSERT INTO tone_oppositions(batch_id, segment, tone_a, tone_b, state, mean_dist, created_at)
		 VALUES(?, ?, ?, ?, ?, ?, ?)`,
		batchID, segment, toneA, toneB, model.OppositionCandidate, meanDist, now,
	)
	if err != nil {
		if isUniqueViolation(err) {
			return nil, model.ErrDuplicate
		}
		return nil, fmt.Errorf("insert opposition: %w", err)
	}
	id, _ := res.LastInsertId()
	return s.GetOpposition(id)
}

// FindOpposition 按批次/音段/调对查找对立记录（调对顺序无关：A/B 与 B/A 视为同一对立）。
// 找不到返回 ErrNotFound，供 findOrCreate 在并发竞态后复用规范记录。
func (s *Store) FindOpposition(batchID int64, segment, toneA, toneB string) (*model.ToneOpposition, error) {
	row := s.db.QueryRow(
		`SELECT id, batch_id, segment, tone_a, tone_b, state, mean_dist, note, ruled_by, COALESCE(ruled_at, ''), created_at
		 FROM tone_oppositions
		 WHERE batch_id = ? AND segment = ?
		   AND ((tone_a = ? AND tone_b = ?) OR (tone_a = ? AND tone_b = ?))`,
		batchID, segment, toneA, toneB, toneB, toneA)
	var o model.ToneOpposition
	var ruledAt, createdAt string
	if err := row.Scan(&o.ID, &o.BatchID, &o.Segment, &o.ToneA, &o.ToneB, &o.State,
		&o.MeanDist, &o.Note, &o.RuledBy, &ruledAt, &createdAt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, model.ErrNotFound
		}
		return nil, err
	}
	o.CreatedAt = parseTime(createdAt)
	if ruledAt != "" {
		t := parseTime(ruledAt)
		o.RuledAt = &t
	}
	return &o, nil
}

// GetOpposition 按 id 查询对立。
func (s *Store) GetOpposition(id int64) (*model.ToneOpposition, error) {
	row := s.db.QueryRow(
		`SELECT id, batch_id, segment, tone_a, tone_b, state, mean_dist, note, ruled_by, COALESCE(ruled_at, ''), created_at
		 FROM tone_oppositions WHERE id = ?`, id)
	var o model.ToneOpposition
	var ruledAt, createdAt string
	if err := row.Scan(&o.ID, &o.BatchID, &o.Segment, &o.ToneA, &o.ToneB, &o.State,
		&o.MeanDist, &o.Note, &o.RuledBy, &ruledAt, &createdAt); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, model.ErrNotFound
		}
		return nil, err
	}
	o.CreatedAt = parseTime(createdAt)
	if ruledAt != "" {
		t := parseTime(ruledAt)
		o.RuledAt = &t
	}
	return &o, nil
}

// ListOppositions 列出批次下对立，可按状态过滤。
func (s *Store) ListOppositions(batchID int64, state string) ([]*model.ToneOpposition, error) {
	query := `SELECT id, batch_id, segment, tone_a, tone_b, state, mean_dist, note, ruled_by, COALESCE(ruled_at, ''), created_at
	          FROM tone_oppositions WHERE batch_id = ?`
	var args []any = []any{batchID}
	if state != "" {
		query += ` AND state = ?`
		args = append(args, state)
	}
	query += ` ORDER BY id`
	rows, err := s.db.Query(query, args...)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*model.ToneOpposition
	for rows.Next() {
		var o model.ToneOpposition
		var ruledAt, createdAt string
		if err := rows.Scan(&o.ID, &o.BatchID, &o.Segment, &o.ToneA, &o.ToneB, &o.State,
			&o.MeanDist, &o.Note, &o.RuledBy, &ruledAt, &createdAt); err != nil {
			return nil, err
		}
		o.CreatedAt = parseTime(createdAt)
		if ruledAt != "" {
			t := parseTime(ruledAt)
			o.RuledAt = &t
		}
		out = append(out, &o)
	}
	return out, rows.Err()
}

// UpdateOppositionMeanDist 仅更新对立的簇间平均距离，不触碰状态/裁决字段。
func (s *Store) UpdateOppositionMeanDist(id int64, meanDist float64) error {
	res, err := s.db.Exec(`UPDATE tone_oppositions SET mean_dist = ? WHERE id = ?`, meanDist, id)
	if err != nil {
		return err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return model.ErrNotFound
	}
	return nil
}

// UpdateOppositionState 更新对立状态并记录裁决人/时间。
func (s *Store) UpdateOppositionState(id int64, state, note, ruledBy string) (*model.ToneOpposition, error) {
	now := nowUTC()
	res, err := s.db.Exec(
		`UPDATE tone_oppositions SET state = ?, note = ?, ruled_by = ?, ruled_at = ? WHERE id = ?`,
		state, note, ruledBy, now, id)
	if err != nil {
		return nil, err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return nil, model.ErrNotFound
	}
	return s.GetOpposition(id)
}

// UpdateOppositionStateIfCurrent performs a compare-and-swap ruling transition.
func (s *Store) UpdateOppositionStateIfCurrent(id int64, from, state, note, ruledBy string) (*model.ToneOpposition, error) {
	now := nowUTC()
	res, err := s.db.Exec(
		`UPDATE tone_oppositions SET state = ?, note = ?, ruled_by = ?, ruled_at = ? WHERE id = ? AND state = ?`,
		state, note, ruledBy, now, id, from)
	if err != nil {
		return nil, err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		if _, err := s.GetOpposition(id); err != nil {
			return nil, err
		}
		return nil, fmt.Errorf("%w: opposition state changed concurrently", model.ErrConflict)
	}
	return s.GetOpposition(id)
}

// ---------- 对立证据簇 ----------

// AddEvidence 追加一条对立证据簇成员；重复成员（同对立+同片段）先删后插。
func (s *Store) AddEvidence(oppositionID, utteranceID int64, side int, dist float64, isNoise bool) error {
	now := nowUTC()
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`DELETE FROM opposition_evidence WHERE opposition_id = ? AND utterance_id = ?`,
		oppositionID, utteranceID); err != nil {
		return err
	}
	if _, err := tx.Exec(
		`INSERT INTO opposition_evidence(opposition_id, utterance_id, side, distance, is_noise, created_at)
		 VALUES(?, ?, ?, ?, ?, ?)`,
		oppositionID, utteranceID, side, dist, isNoise, now); err != nil {
		return err
	}
	return tx.Commit()
}

// ClearEvidence 清空对立的证据簇（重新生成时使用）。
func (s *Store) ClearEvidence(oppositionID int64) error {
	_, err := s.db.Exec(`DELETE FROM opposition_evidence WHERE opposition_id = ?`, oppositionID)
	return err
}

// ListEvidence 列出对立证据簇成员。
func (s *Store) ListEvidence(oppositionID int64) ([]model.OppositionEvidence, error) {
	rows, err := s.db.Query(
		`SELECT id, opposition_id, utterance_id, side, distance, is_noise, created_at
		 FROM opposition_evidence WHERE opposition_id = ? ORDER BY side, distance`, oppositionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.OppositionEvidence
	for rows.Next() {
		var e model.OppositionEvidence
		var createdAt string
		if err := rows.Scan(&e.ID, &e.OppositionID, &e.UtteranceID, &e.Side, &e.Distance,
			&e.IsNoise, &createdAt); err != nil {
			return nil, err
		}
		e.CreatedAt = parseTime(createdAt)
		out = append(out, e)
	}
	return out, rows.Err()
}

// ---------- 裁决记录 ----------

// AddRuling 追加一条裁决记录。
func (s *Store) AddRuling(oppositionID int64, action, note, ruledBy string) error {
	_, err := s.db.Exec(
		`INSERT INTO rulings(opposition_id, action, note, ruled_by, created_at) VALUES(?, ?, ?, ?, ?)`,
		oppositionID, action, note, ruledBy, nowUTC())
	return err
}

// ListRulings 列出对立的裁决历史。
func (s *Store) ListRulings(oppositionID int64) ([]model.Ruling, error) {
	rows, err := s.db.Query(
		`SELECT id, opposition_id, action, note, ruled_by, created_at
		 FROM rulings WHERE opposition_id = ? ORDER BY id`, oppositionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.Ruling
	for rows.Next() {
		var r model.Ruling
		var createdAt string
		if err := rows.Scan(&r.ID, &r.OppositionID, &r.Action, &r.Note, &r.RuledBy, &createdAt); err != nil {
			return nil, err
		}
		r.CreatedAt = parseTime(createdAt)
		out = append(out, r)
	}
	return out, rows.Err()
}

// isUniqueViolation 判断 SQLite 唯一约束冲突。
func isUniqueViolation(err error) bool {
	return err != nil && (contains(err.Error(), "UNIQUE constraint failed") ||
		contains(err.Error(), "constraint failed"))
}

func contains(s, sub string) bool {
	return len(sub) == 0 || (len(s) >= len(sub) && indexOf(s, sub) >= 0)
}

func indexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}
