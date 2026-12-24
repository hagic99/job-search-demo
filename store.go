package main

import (
	"context"
	"database/sql"
	"errors"
	"net/url"
	"os"
	"path/filepath"
	"time"

	_ "modernc.org/sqlite"
)

type runSummary struct {
	Observed, Added, Repeated int
	Limited                   bool
	Started                   string
}

type totals struct {
	Runs, Saved, Reviewed, New int
}

func openStore(path string) (*sql.DB, error) {
	// Create a dedicated portfolio database with private file permissions.
	file, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY, 0600)
	if err != nil {
		return nil, err
	}
	if err := file.Close(); err != nil {
		return nil, err
	}
	path, err = filepath.Abs(path)
	if err != nil {
		return nil, err
	}
	dsn := url.URL{Scheme: "file", Path: path, RawQuery: "_pragma=busy_timeout(5000)"}
	db, err := sql.Open("sqlite", dsn.String())
	if err != nil {
		return nil, err
	}
	db.SetMaxOpenConns(1)
	if _, err := db.Exec(`
CREATE TABLE IF NOT EXISTS jobs (
	scope TEXT NOT NULL, id TEXT NOT NULL, title TEXT NOT NULL, company TEXT NOT NULL,
	location TEXT NOT NULL, workplace TEXT NOT NULL, url TEXT NOT NULL, description TEXT NOT NULL,
	reviewed INTEGER NOT NULL DEFAULT 0, PRIMARY KEY(scope,id)
);
CREATE TABLE IF NOT EXISTS runs (
	id INTEGER PRIMARY KEY, scope TEXT NOT NULL, started TEXT NOT NULL,
	observed INTEGER NOT NULL, added INTEGER NOT NULL, repeated INTEGER NOT NULL, limited INTEGER NOT NULL
);
CREATE INDEX IF NOT EXISTS runs_scope ON runs(scope, id);
`); err != nil {
		db.Close()
		return nil, err
	}
	return db, nil
}

func saveRun(ctx context.Context, db *sql.DB, scope string, b batch) (runSummary, error) {
	result := runSummary{Observed: len(b.Jobs), Limited: b.Limited, Started: time.Now().UTC().Format(time.RFC3339)}
	tx, err := db.BeginTx(ctx, nil)
	if err != nil {
		return result, err
	}
	defer tx.Rollback()
	for _, j := range b.Jobs {
		row, err := tx.ExecContext(ctx, `
INSERT INTO jobs(scope,id,title,company,location,workplace,url,description)
VALUES(?,?,?,?,?,?,?,?) ON CONFLICT(scope,id) DO NOTHING
`, scope, j.ID, j.Title, j.Company, j.Location, j.Workplace, j.URL, j.Description)
		if err != nil {
			return result, err
		}
		added, err := row.RowsAffected()
		if err != nil {
			return result, err
		}
		result.Added += int(added)
		if added == 0 {
			_, err = tx.ExecContext(ctx, `
UPDATE jobs SET title=?,company=?,location=?,workplace=?,url=?,description=? WHERE scope=? AND id=?
`, j.Title, j.Company, j.Location, j.Workplace, j.URL, j.Description, scope, j.ID)
			if err != nil {
				return result, err
			}
			result.Repeated++
		}
	}
	_, err = tx.ExecContext(ctx, "INSERT INTO runs(scope,started,observed,added,repeated,limited) VALUES(?,?,?,?,?,?)",
		scope, result.Started, result.Observed, result.Added, result.Repeated, result.Limited)
	if err != nil {
		return result, err
	}
	return result, tx.Commit()
}

func readDashboard(ctx context.Context, db *sql.DB, scope string, includeReviewed bool) (runSummary, totals, []job, error) {
	var run runSummary
	var counts totals
	tx, err := db.BeginTx(ctx, &sql.TxOptions{ReadOnly: true})
	if err != nil {
		return run, counts, nil, err
	}
	defer tx.Rollback()
	err = tx.QueryRowContext(ctx, "SELECT started,observed,added,repeated,limited FROM runs WHERE scope=? ORDER BY id DESC LIMIT 1", scope).
		Scan(&run.Started, &run.Observed, &run.Added, &run.Repeated, &run.Limited)
	if err != nil && !errors.Is(err, sql.ErrNoRows) {
		return run, counts, nil, err
	}
	err = tx.QueryRowContext(ctx, `
SELECT (SELECT count(*) FROM runs WHERE scope=?), count(*), coalesce(sum(reviewed),0)
FROM jobs WHERE scope=?
`, scope, scope).Scan(&counts.Runs, &counts.Saved, &counts.Reviewed)
	if err != nil {
		return run, counts, nil, err
	}
	counts.New = counts.Saved - counts.Reviewed
	rows, err := tx.QueryContext(ctx, `
SELECT id,title,company,location,workplace,url,description,reviewed FROM jobs
WHERE scope=? AND (reviewed=0 OR ?) ORDER BY reviewed, lower(title), id
`, scope, includeReviewed)
	if err != nil {
		return run, counts, nil, err
	}
	defer rows.Close()
	var jobs []job
	for rows.Next() {
		var j job
		if err := rows.Scan(&j.ID, &j.Title, &j.Company, &j.Location, &j.Workplace, &j.URL, &j.Description, &j.Reviewed); err != nil {
			return run, counts, nil, err
		}
		jobs = append(jobs, j)
	}
	return run, counts, jobs, rows.Err()
}
