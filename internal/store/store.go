// Package store 提供 SQLite 持久化：建表迁移与各实体的读写。
package store

import (
	"database/sql"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	_ "modernc.org/sqlite" // 纯 Go SQLite 驱动，CGO_ENABLED=0 可构建
)

// Store 持有数据库连接并暴露各实体仓储。
type Store struct {
	db *sql.DB
}

// openDSN 组装 modernc.org/sqlite 的连接字符串，使每个连接都生效：
// WAL 提升并发读，busy_timeout 在写事务并发时让后续写短暂等待而非立即 SQLITE_BUSY，
// 配合批次级串行化兜底跨批次并发生成时的写锁冲突。
func openDSN(path string) string {
	if path == ":memory:" {
		path = "file::memory:?cache=shared"
	}
	if strings.Contains(path, "?") {
		return path + "&_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_pragma=foreign_keys(ON)"
	}
	return path + "?_pragma=journal_mode(WAL)&_pragma=busy_timeout(5000)&_pragma=foreign_keys(ON)"
}

// Open 打开（必要时创建）SQLite 数据库并执行迁移。
func Open(path string) (*Store, error) {
	if path != ":memory:" {
		if dir := filepath.Dir(path); dir != "." && dir != "" {
			if err := os.MkdirAll(dir, 0o755); err != nil {
				return nil, fmt.Errorf("mkdir db dir: %w", err)
			}
		}
	}
	db, err := sql.Open("sqlite", openDSN(path))
	if err != nil {
		return nil, fmt.Errorf("open sqlite: %w", err)
	}
	// WAL 模式下 SQLite 仍单写：限制连接数以减少跨连接写锁竞争，
	// 每个连接已通过 DSN pragma 配好 busy_timeout 兜底。
	db.SetMaxOpenConns(4)
	s := &Store{db: db}
	if err := s.migrate(); err != nil {
		_ = db.Close()
		return nil, fmt.Errorf("migrate: %w", err)
	}
	return s, nil
}

// Close 关闭数据库连接。
func (s *Store) Close() error { return s.db.Close() }

// DB 暴露底层连接，供服务层组织事务。
func (s *Store) DB() *sql.DB { return s.db }

// migrate 建表：9 张核心表 + 索引。
func (s *Store) migrate() error {
	stmts := []string{
		`CREATE TABLE IF NOT EXISTS field_batches (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			code TEXT NOT NULL UNIQUE,
			title TEXT NOT NULL,
			language TEXT NOT NULL DEFAULT '',
			researcher TEXT NOT NULL DEFAULT '',
			state TEXT NOT NULL DEFAULT 'collecting',
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL,
			archived_at TEXT
		)`,
		`CREATE TABLE IF NOT EXISTS speakers (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			batch_id INTEGER NOT NULL REFERENCES field_batches(id),
			name TEXT NOT NULL,
			sex TEXT NOT NULL DEFAULT '',
			base_mean_st REAL NOT NULL DEFAULT 0,
			base_std_st REAL NOT NULL DEFAULT 1,
			sample_count INTEGER NOT NULL DEFAULT 0,
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL,
			UNIQUE(batch_id, name)
		)`,
		`CREATE TABLE IF NOT EXISTS utterances (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			batch_id INTEGER NOT NULL REFERENCES field_batches(id),
			speaker_id INTEGER NOT NULL REFERENCES speakers(id),
			segment TEXT NOT NULL,
			gloss TEXT NOT NULL DEFAULT '',
			tone_label TEXT NOT NULL,
			state TEXT NOT NULL DEFAULT 'pending',
			sample_digest TEXT NOT NULL DEFAULT '',
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL,
			UNIQUE(batch_id, sample_digest)
		)`,
		`CREATE TABLE IF NOT EXISTS f0_samples (
			utterance_id INTEGER NOT NULL REFERENCES utterances(id),
			time_ms INTEGER NOT NULL,
			f0_hz REAL NOT NULL,
			PRIMARY KEY (utterance_id, time_ms)
		)`,
		`CREATE TABLE IF NOT EXISTS tone_oppositions (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			batch_id INTEGER NOT NULL REFERENCES field_batches(id),
			segment TEXT NOT NULL,
			tone_a TEXT NOT NULL,
			tone_b TEXT NOT NULL,
			state TEXT NOT NULL DEFAULT 'candidate',
			mean_dist REAL NOT NULL DEFAULT 0,
			note TEXT NOT NULL DEFAULT '',
			ruled_by TEXT NOT NULL DEFAULT '',
			ruled_at TEXT,
			created_at TEXT NOT NULL,
			UNIQUE(batch_id, segment, tone_a, tone_b)
		)`,
		`CREATE TABLE IF NOT EXISTS opposition_evidence (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			opposition_id INTEGER NOT NULL REFERENCES tone_oppositions(id),
			utterance_id INTEGER NOT NULL REFERENCES utterances(id),
			side INTEGER NOT NULL,
			distance REAL NOT NULL,
			is_noise INTEGER NOT NULL DEFAULT 0,
			created_at TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS rulings (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			opposition_id INTEGER NOT NULL REFERENCES tone_oppositions(id),
			action TEXT NOT NULL,
			note TEXT NOT NULL DEFAULT '',
			ruled_by TEXT NOT NULL,
			created_at TEXT NOT NULL
		)`,
		`CREATE TABLE IF NOT EXISTS analysis_versions (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			batch_id INTEGER NOT NULL REFERENCES field_batches(id),
			label TEXT NOT NULL,
			summary TEXT NOT NULL DEFAULT '',
			state TEXT NOT NULL DEFAULT 'draft',
			created_at TEXT NOT NULL,
			updated_at TEXT NOT NULL DEFAULT '',
			frozen_at TEXT,
			superseded_at TEXT,
			UNIQUE(batch_id, label)
		)`,
		`CREATE TABLE IF NOT EXISTS version_items (
			id INTEGER PRIMARY KEY AUTOINCREMENT,
			version_id INTEGER NOT NULL REFERENCES analysis_versions(id),
			opposition_id INTEGER NOT NULL REFERENCES tone_oppositions(id),
			segment TEXT NOT NULL,
			tone_a TEXT NOT NULL,
			tone_b TEXT NOT NULL,
			verdict TEXT NOT NULL,
			mean_dist REAL NOT NULL DEFAULT 0
		)`,
		`CREATE INDEX IF NOT EXISTS idx_utterances_batch ON utterances(batch_id)`,
		`CREATE INDEX IF NOT EXISTS idx_utterances_speaker ON utterances(speaker_id)`,
		`CREATE INDEX IF NOT EXISTS idx_f0_utterance ON f0_samples(utterance_id)`,
		`CREATE INDEX IF NOT EXISTS idx_oppositions_batch ON tone_oppositions(batch_id)`,
		`CREATE INDEX IF NOT EXISTS idx_evidence_opposition ON opposition_evidence(opposition_id)`,
		`CREATE INDEX IF NOT EXISTS idx_rulings_opposition ON rulings(opposition_id)`,
		`CREATE INDEX IF NOT EXISTS idx_versions_batch ON analysis_versions(batch_id)`,
		`CREATE INDEX IF NOT EXISTS idx_version_items_version ON version_items(version_id)`,
	}
	for _, stmt := range stmts {
		if _, err := s.db.Exec(stmt); err != nil {
			return fmt.Errorf("exec %q: %w", stmt[:min(len(stmt), 60)], err)
		}
	}
	return nil
}

// nowUTC 返回统一格式的时间字符串（RFC3339Nano）。
func nowUTC() string { return time.Now().UTC().Format(time.RFC3339Nano) }

func parseTime(s string) time.Time {
	t, _ := time.Parse(time.RFC3339Nano, s)
	return t
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
