// Package store persists sessions and per-interval samples in SQLite (WAL).
package store

import (
	"database/sql"
	"encoding/csv"
	"errors"
	"io"
	"strconv"
	"time"

	_ "modernc.org/sqlite"
)

const schema = `
CREATE TABLE IF NOT EXISTS sessions(
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  started_at INTEGER NOT NULL,
  ended_at INTEGER,              -- NULL while open (recovered after a crash)
  last_seen INTEGER NOT NULL,
  active_seconds REAL NOT NULL DEFAULT 0,
  cpu_wh REAL NOT NULL DEFAULT 0,
  gpu_wh REAL NOT NULL DEFAULT 0,
  cost_pence REAL NOT NULL DEFAULT 0,
  tariff_pence_kwh REAL NOT NULL,
  cpu_kind TEXT NOT NULL DEFAULT 'unavailable',
  gpu_kind TEXT NOT NULL DEFAULT 'unavailable',
  state TEXT NOT NULL DEFAULT 'running'
);
CREATE TABLE IF NOT EXISTS samples(
  id INTEGER PRIMARY KEY AUTOINCREMENT,
  session_id INTEGER NOT NULL REFERENCES sessions(id),
  ts INTEGER NOT NULL,           -- end of interval, unix seconds
  seconds REAL NOT NULL,
  cpu_wh REAL NOT NULL,
  gpu_wh REAL NOT NULL,
  tariff_pence_kwh REAL NOT NULL
);
CREATE INDEX IF NOT EXISTS samples_ts ON samples(ts);
`

type Store struct{ db *sql.DB }

func Open(path string) (*Store, error) {
	db, err := sql.Open("sqlite", path+"?_pragma=journal_mode(WAL)&_pragma=synchronous(NORMAL)&_pragma=busy_timeout(5000)&_pragma=foreign_keys(1)")
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(schema); err != nil {
		db.Close()
		return nil, err
	}
	return &Store{db}, nil
}

func (s *Store) Close() error { return s.db.Close() }

type Session struct {
	ID            int64
	Started       time.Time
	Ended         *time.Time
	LastSeen      time.Time
	ActiveSeconds float64
	CPUWh, GPUWh  float64
	CostPence     float64
	TariffPence   float64
	CPUKind       string
	GPUKind       string
	State         string
}

func (s *Session) TotalWh() float64 { return s.CPUWh + s.GPUWh }

type Sample struct {
	SessionID    int64
	TS           time.Time
	Seconds      float64
	CPUWh, GPUWh float64
	TariffPence  float64
}

func (s *Store) NewSession(start time.Time, tariff float64) (int64, error) {
	r, err := s.db.Exec(`INSERT INTO sessions(started_at,last_seen,tariff_pence_kwh) VALUES(?,?,?)`,
		start.Unix(), start.Unix(), tariff)
	if err != nil {
		return 0, err
	}
	return r.LastInsertId()
}

// Flush writes a batch of samples and the updated session totals in one transaction,
// so a crash never leaves totals and samples disagreeing.
func (s *Store) Flush(ss *Session, batch []Sample) error {
	tx, err := s.db.Begin()
	if err != nil {
		return err
	}
	defer tx.Rollback()
	for _, p := range batch {
		if _, err := tx.Exec(`INSERT INTO samples(session_id,ts,seconds,cpu_wh,gpu_wh,tariff_pence_kwh) VALUES(?,?,?,?,?,?)`,
			p.SessionID, p.TS.Unix(), p.Seconds, p.CPUWh, p.GPUWh, p.TariffPence); err != nil {
			return err
		}
	}
	var ended any
	if ss.Ended != nil {
		ended = ss.Ended.Unix()
	}
	_, err = tx.Exec(`UPDATE sessions SET ended_at=?,last_seen=?,active_seconds=?,cpu_wh=?,gpu_wh=?,cost_pence=?,tariff_pence_kwh=?,cpu_kind=?,gpu_kind=?,state=? WHERE id=?`,
		ended, ss.LastSeen.Unix(), ss.ActiveSeconds, ss.CPUWh, ss.GPUWh, ss.CostPence, ss.TariffPence, ss.CPUKind, ss.GPUKind, ss.State, ss.ID)
	if err != nil {
		return err
	}
	return tx.Commit()
}

const sessCols = `id,started_at,ended_at,last_seen,active_seconds,cpu_wh,gpu_wh,cost_pence,tariff_pence_kwh,cpu_kind,gpu_kind,state`

func scanSession(r interface{ Scan(...any) error }) (*Session, error) {
	var s Session
	var st, ls int64
	var en sql.NullInt64
	if err := r.Scan(&s.ID, &st, &en, &ls, &s.ActiveSeconds, &s.CPUWh, &s.GPUWh, &s.CostPence, &s.TariffPence, &s.CPUKind, &s.GPUKind, &s.State); err != nil {
		return nil, err
	}
	s.Started, s.LastSeen = time.Unix(st, 0), time.Unix(ls, 0)
	if en.Valid {
		t := time.Unix(en.Int64, 0)
		s.Ended = &t
	}
	return &s, nil
}

func (s *Store) Session(id int64) (*Session, error) {
	return scanSession(s.db.QueryRow(`SELECT `+sessCols+` FROM sessions WHERE id=?`, id))
}

// RecoverOpen closes sessions left open by a crash, ending them at their last_seen.
// Data already flushed is kept; nothing after last_seen is invented.
func (s *Store) RecoverOpen() (int, error) {
	r, err := s.db.Exec(`UPDATE sessions SET ended_at=last_seen,state='recovered' WHERE ended_at IS NULL`)
	if err != nil {
		return 0, err
	}
	n, _ := r.RowsAffected()
	return int(n), nil
}

func (s *Store) Sessions(limit int) ([]*Session, error) {
	rows, err := s.db.Query(`SELECT `+sessCols+` FROM sessions ORDER BY started_at DESC LIMIT ?`, limit)
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []*Session
	for rows.Next() {
		x, err := scanSession(rows)
		if err != nil {
			return nil, err
		}
		out = append(out, x)
	}
	return out, rows.Err()
}

// Samples returns samples with from <= ts < to.
func (s *Store) Samples(from, to time.Time) ([]Sample, error) {
	rows, err := s.db.Query(`SELECT session_id,ts,seconds,cpu_wh,gpu_wh,tariff_pence_kwh FROM samples WHERE ts>=? AND ts<? ORDER BY ts`, from.Unix(), to.Unix())
	if err != nil {
		return nil, err
	}
	defer rows.Close()
	var out []Sample
	for rows.Next() {
		var p Sample
		var ts int64
		if err := rows.Scan(&p.SessionID, &ts, &p.Seconds, &p.CPUWh, &p.GPUWh, &p.TariffPence); err != nil {
			return nil, err
		}
		p.TS = time.Unix(ts, 0)
		out = append(out, p)
	}
	return out, rows.Err()
}

// Totals is the "since tracking started" figure set: sums over stored samples plus
// the first-ever session start.
type Totals struct {
	Samples      int64
	CPUWh, GPUWh float64
	CostPence    float64   // sum of stored per-sample costs: (cpu_wh+gpu_wh)/1000 * tariff
	FirstEver    time.Time // first session ever recorded; zero when there are no sessions
	FirstInRange time.Time // earliest sample ts in the range; zero when no samples match
}

func (t Totals) TotalWh() float64 { return t.CPUWh + t.GPUWh }

// Totals sums stored per-sample costs and energy with ts >= since (zero time = everything).
// FirstEver ignores since: the card always shows when tracking started.
func (s *Store) Totals(since time.Time) (Totals, error) {
	var t Totals
	var fr sql.NullInt64
	err := s.db.QueryRow(`SELECT COUNT(*),COALESCE(SUM(cpu_wh),0),COALESCE(SUM(gpu_wh),0),
		COALESCE(SUM((cpu_wh+gpu_wh)/1000.0*tariff_pence_kwh),0),MIN(ts)
		FROM samples WHERE ts>=?`, since.Unix()).Scan(&t.Samples, &t.CPUWh, &t.GPUWh, &t.CostPence, &fr)
	if err != nil {
		return t, err
	}
	if fr.Valid {
		t.FirstInRange = time.Unix(fr.Int64, 0)
	}
	var fe sql.NullInt64
	if err := s.db.QueryRow(`SELECT MIN(started_at) FROM sessions`).Scan(&fe); err != nil {
		return t, err
	}
	if fe.Valid {
		t.FirstEver = time.Unix(fe.Int64, 0)
	}
	return t, nil
}

// Lifetime returns totals across all sessions.
func (s *Store) Lifetime() (cpu, gpu, cost float64, err error) {
	err = s.db.QueryRow(`SELECT COALESCE(SUM(cpu_wh),0),COALESCE(SUM(gpu_wh),0),COALESCE(SUM(cost_pence),0) FROM sessions`).Scan(&cpu, &gpu, &cost)
	return
}

var ErrNoSession = errors.New("no such session")

// Prune deletes samples and closed sessions that ended before cutoff. Totals for pruned sessions
// disappear from lifetime figures, so retention is opt-in (0 days = keep forever).
func (s *Store) Prune(cutoff time.Time) (int64, error) {
	tx, err := s.db.Begin()
	if err != nil {
		return 0, err
	}
	defer tx.Rollback()
	if _, err := tx.Exec(`DELETE FROM samples WHERE session_id IN (SELECT id FROM sessions WHERE ended_at IS NOT NULL AND ended_at < ?)`, cutoff.Unix()); err != nil {
		return 0, err
	}
	r, err := tx.Exec(`DELETE FROM sessions WHERE ended_at IS NOT NULL AND ended_at < ?`, cutoff.Unix())
	if err != nil {
		return 0, err
	}
	n, _ := r.RowsAffected()
	return n, tx.Commit()
}

// ExportCSV writes one row per session.
func (s *Store) ExportCSV(w io.Writer) error {
	ss, err := s.Sessions(1 << 30)
	if err != nil {
		return err
	}
	cw := csv.NewWriter(w)
	cw.Write([]string{"started", "ended", "active_seconds", "cpu_wh", "gpu_wh", "total_wh", "tariff_pence_per_kwh", "cost_pence", "cpu_kind", "gpu_kind", "state"})
	for _, x := range ss {
		end := ""
		if x.Ended != nil {
			end = x.Ended.UTC().Format(time.RFC3339)
		}
		f := func(v float64) string { return strconv.FormatFloat(v, 'f', 4, 64) }
		cw.Write([]string{x.Started.UTC().Format(time.RFC3339), end, f(x.ActiveSeconds), f(x.CPUWh), f(x.GPUWh), f(x.TotalWh()), f(x.TariffPence), f(x.CostPence), x.CPUKind, x.GPUKind, x.State})
	}
	cw.Flush()
	return cw.Error()
}
