package store

import (
	"database/sql"
	"errors"
	"fmt"

	"task232-tonereview/internal/model"
)

// ---------- 分析版本 ----------

// CreateVersion 创建分析版本（草稿）；同批次同标签冲突返回 ErrDuplicate。
func (s *Store) CreateVersion(batchID int64, label, summary string) (*model.AnalysisVersion, error) {
	now := nowUTC()
	res, err := s.db.Exec(
		`INSERT INTO analysis_versions(batch_id, label, summary, state, created_at)
		 VALUES(?, ?, ?, ?, ?)`,
		batchID, label, summary, model.VersionDraft, now,
	)
	if err != nil {
		if isUniqueViolation(err) {
			return nil, model.ErrDuplicate
		}
		return nil, fmt.Errorf("insert version: %w", err)
	}
	id, _ := res.LastInsertId()
	return s.GetVersion(id)
}

// GetVersion 按 id 查询版本。
func (s *Store) GetVersion(id int64) (*model.AnalysisVersion, error) {
	row := s.db.QueryRow(
		`SELECT id, batch_id, label, summary, state, created_at, COALESCE(frozen_at, ''), COALESCE(superseded_at, '')
		 FROM analysis_versions WHERE id = ?`, id)
	var v model.AnalysisVersion
	var frozen, superseded, createdAt string
	if err := row.Scan(&v.ID, &v.BatchID, &v.Label, &v.Summary, &v.State,
		&createdAt, &frozen, &superseded); err != nil {
		if errors.Is(err, sql.ErrNoRows) {
			return nil, model.ErrNotFound
		}
		return nil, err
	}
	v.CreatedAt = parseTime(createdAt)
	if frozen != "" {
		t := parseTime(frozen)
		v.FrozenAt = &t
	}
	if superseded != "" {
		t := parseTime(superseded)
		v.SupersededAt = &t
	}
	return &v, nil
}

// ListVersions 列出批次下版本。
func (s *Store) ListVersions(batchID int64) ([]*model.AnalysisVersion, error) {
	rows, err := s.db.Query(
		`SELECT id, batch_id, label, summary, state, created_at, COALESCE(frozen_at, ''), COALESCE(superseded_at, '')
		 FROM analysis_versions WHERE batch_id = ? ORDER BY id`, batchID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*model.AnalysisVersion
	for rows.Next() {
		var v model.AnalysisVersion
		var frozen, superseded, createdAt string
		if err := rows.Scan(&v.ID, &v.BatchID, &v.Label, &v.Summary, &v.State,
			&createdAt, &frozen, &superseded); err != nil {
			return nil, err
		}
		v.CreatedAt = parseTime(createdAt)
		if frozen != "" {
			t := parseTime(frozen)
			v.FrozenAt = &t
		}
		if superseded != "" {
			t := parseTime(superseded)
			v.SupersededAt = &t
		}
		out = append(out, &v)
	}
	return out, rows.Err()
}

// UpdateVersionState 更新版本状态。
func (s *Store) UpdateVersionState(id int64, state string) (*model.AnalysisVersion, error) {
	now := nowUTC()
	var extra string
	switch state {
	case model.VersionFrozen:
		extra = ", frozen_at = ?"
	case model.VersionSuperseded:
		extra = ", superseded_at = ?"
	}
	query := fmt.Sprintf(`UPDATE analysis_versions SET state = ?, updated_at = ?%s WHERE id = ?`, extra)
	var args []any
	if extra != "" {
		args = []any{state, now, now, id}
	} else {
		args = []any{state, now, id}
	}
	res, err := s.db.Exec(query, args...)
	if err != nil {
		return nil, err
	}
	n, _ := res.RowsAffected()
	if n == 0 {
		return nil, model.ErrNotFound
	}
	return s.GetVersion(id)
}

// ReplaceVersionItems 覆写版本的条目快照（冻结前可多次重建）。
func (s *Store) ReplaceVersionItems(versionID int64, items []model.VersionItem) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`DELETE FROM version_items WHERE version_id = ?`, versionID); err != nil {
		return err
	}
	for _, it := range items {
		if _, err := tx.Exec(
			`INSERT INTO version_items(version_id, opposition_id, segment, tone_a, tone_b, verdict, mean_dist)
			 VALUES(?, ?, ?, ?, ?, ?, ?)`,
			versionID, it.OppositionID, it.Segment, it.ToneA, it.ToneB, it.Verdict, it.MeanDist); err != nil {
			return err
		}
	}
	return tx.Commit()
}

// ListVersionItems 列出版本条目。
func (s *Store) ListVersionItems(versionID int64) ([]model.VersionItem, error) {
	rows, err := s.db.Query(
		`SELECT id, version_id, opposition_id, segment, tone_a, tone_b, verdict, mean_dist
		 FROM version_items WHERE version_id = ? ORDER BY id`, versionID)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []model.VersionItem
	for rows.Next() {
		var it model.VersionItem
		if err := rows.Scan(&it.ID, &it.VersionID, &it.OppositionID, &it.Segment,
			&it.ToneA, &it.ToneB, &it.Verdict, &it.MeanDist); err != nil {
			return nil, err
		}
		out = append(out, it)
	}
	return out, rows.Err()
}

// ---------- 统计 ----------

// BatchStats 汇总批次统计。
func (s *Store) BatchStats(batchID int64) (*model.BatchStats, error) {
	st := &model.BatchStats{BatchID: batchID}
	if err := s.db.QueryRow(
		`SELECT COUNT(*) FROM speakers WHERE batch_id = ?`, batchID).Scan(&st.SpeakerCount); err != nil {
		return nil, err
	}
	if err := s.db.QueryRow(
		`SELECT COUNT(*),
		        COALESCE(SUM(CASE WHEN state = 'usable' THEN 1 ELSE 0 END), 0),
		        COALESCE(SUM(CASE WHEN state = 'noisy' THEN 1 ELSE 0 END), 0),
		        COALESCE(SUM(CASE WHEN state = 'excluded' THEN 1 ELSE 0 END), 0)
		 FROM utterances WHERE batch_id = ?`, batchID).
		Scan(&st.UtteranceCount, &st.UsableCount, &st.NoisyCount, &st.ExcludedCount); err != nil {
		return nil, err
	}
	if err := s.db.QueryRow(
		`SELECT COUNT(*),
		        COALESCE(SUM(CASE WHEN state = 'confirmed' THEN 1 ELSE 0 END), 0),
		        COALESCE(SUM(CASE WHEN state = 'rejected' THEN 1 ELSE 0 END), 0),
		        COALESCE(SUM(CASE WHEN state = 'insufficient' THEN 1 ELSE 0 END), 0)
		 FROM tone_oppositions WHERE batch_id = ?`, batchID).
		Scan(&st.OppositionCount, &st.ConfirmedCount, &st.RejectedCount, &st.InsufficientCnt); err != nil {
		return nil, err
	}
	if err := s.db.QueryRow(
		`SELECT COUNT(*),
		        COALESCE(SUM(CASE WHEN state = 'frozen' THEN 1 ELSE 0 END), 0)
		 FROM analysis_versions WHERE batch_id = ?`, batchID).
		Scan(&st.VersionCount, &st.FrozenCount); err != nil {
		return nil, err
	}
	return st, nil
}
