package analyzer

import (
	"database/sql"
	"fmt"
	"net/url"
	"os"
	"path/filepath"
	"time"

	_ "modernc.org/sqlite"
)

type Store struct {
	home    string
	stateDB *sql.DB
	logsDB  *sql.DB
}

func Open(home string) (*Store, error) {
	statePath := firstExisting(filepath.Join(home, "state_5.sqlite"), filepath.Join(home, "sqlite", "state_5.sqlite"))
	logsPath := firstExisting(filepath.Join(home, "logs_2.sqlite"), filepath.Join(home, "sqlite", "logs_2.sqlite"))
	if statePath == "" {
		return nil, fmt.Errorf("state_5.sqlite not found under %s", home)
	}
	if logsPath == "" {
		return nil, fmt.Errorf("logs_2.sqlite not found under %s", home)
	}
	state, err := openReadOnly(statePath)
	if err != nil {
		return nil, fmt.Errorf("open state database: %w", err)
	}
	logs, err := openReadOnly(logsPath)
	if err != nil {
		state.Close()
		return nil, fmt.Errorf("open logs database: %w", err)
	}
	return &Store{home: home, stateDB: state, logsDB: logs}, nil
}

func openReadOnly(path string) (*sql.DB, error) {
	u := url.URL{Scheme: "file", Path: path}
	q := u.Query()
	q.Set("mode", "ro")
	q.Add("_pragma", "query_only(1)")
	u.RawQuery = q.Encode()
	db, err := sql.Open("sqlite", u.String())
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	db.SetConnMaxLifetime(time.Minute)
	if err := db.Ping(); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

func firstExisting(paths ...string) string {
	for _, p := range paths {
		if st, err := os.Stat(p); err == nil && !st.IsDir() {
			return p
		}
	}
	return ""
}

func (s *Store) Close() {
	if s.stateDB != nil {
		s.stateDB.Close()
	}
	if s.logsDB != nil {
		s.logsDB.Close()
	}
}

func (s *Store) ListThreads(limit int) ([]Thread, error) {
	rows, err := s.stateDB.Query(`
		SELECT id, title, cwd, rollout_path, COALESCE(model,''),
		       COALESCE(reasoning_effort,''), COALESCE(cli_version,''),
		       COALESCE(created_at_ms, created_at * 1000),
		       COALESCE(updated_at_ms, updated_at * 1000), tokens_used
		FROM threads
		ORDER BY COALESCE(recency_at_ms, updated_at_ms, updated_at * 1000) DESC
		LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Thread
	for rows.Next() {
		var t Thread
		var created, updated int64
		if err := rows.Scan(&t.ID, &t.Title, &t.CWD, &t.RolloutPath, &t.Model, &t.ReasoningEffort, &t.CLI, &created, &updated, &t.TokensUsed); err != nil {
			return nil, err
		}
		t.CreatedAt = time.UnixMilli(created)
		t.UpdatedAt = time.UnixMilli(updated)
		out = append(out, t)
	}
	return out, rows.Err()
}

func (s *Store) getThread(id string) (Thread, error) {
	var t Thread
	var created, updated int64
	err := s.stateDB.QueryRow(`
		SELECT id, title, cwd, rollout_path, COALESCE(model,''),
		       COALESCE(reasoning_effort,''), COALESCE(cli_version,''),
		       COALESCE(created_at_ms, created_at * 1000),
		       COALESCE(updated_at_ms, updated_at * 1000), tokens_used
		FROM threads WHERE id = ?`, id).Scan(
		&t.ID, &t.Title, &t.CWD, &t.RolloutPath, &t.Model, &t.ReasoningEffort,
		&t.CLI, &created, &updated, &t.TokensUsed)
	if err != nil {
		return t, err
	}
	t.CreatedAt = time.UnixMilli(created)
	t.UpdatedAt = time.UnixMilli(updated)
	return t, nil
}

func fileSize(path string) int64 {
	st, err := os.Stat(path)
	if err != nil {
		return 0
	}
	return st.Size()
}
