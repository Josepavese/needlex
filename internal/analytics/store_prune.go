package analytics

import (
	"context"
	"database/sql"
	"fmt"
	"os"
	"time"

	"github.com/josepavese/needlex/internal/platform"
)

// PrunePolicy bounds analytics retention. Disk reclamation is a separate,
// explicit decision: rows leave the tables on every prune, but the file only
// shrinks when Vacuum is set.
type PrunePolicy struct {
	OlderThan time.Duration
	DryRun    bool
	Vacuum    bool
	Now       time.Time
}

type PruneReport struct {
	DryRun              bool      `json:"dry_run"`
	Cutoff              time.Time `json:"cutoff"`
	RemovedRuns         int       `json:"removed_runs"`
	RemovedStageEvents  int       `json:"removed_stage_events"`
	RemainingRuns       int       `json:"remaining_runs"`
	RemainingStageEvent int       `json:"remaining_stage_events"`
	Vacuumed            bool      `json:"vacuumed"`
	DBBytesBefore       int64     `json:"db_bytes_before"`
	DBBytesAfter        int64     `json:"db_bytes_after"`
	DBPath              string    `json:"db_path"`
}

type pruneConn interface {
	QueryRowContext(context.Context, string, ...any) *sql.Row
	ExecContext(context.Context, string, ...any) (sql.Result, error)
}

func (s SQLiteStore) Prune(ctx context.Context, policy PrunePolicy) (PruneReport, error) {
	if policy.OlderThan <= 0 {
		return PruneReport{}, fmt.Errorf("analytics prune requires a positive older_than")
	}
	if policy.Now.IsZero() {
		policy.Now = time.Now().UTC()
	}
	conn, err := s.open(ctx)
	if err != nil {
		return PruneReport{}, err
	}
	defer platform.Close(conn)
	report := PruneReport{DryRun: policy.DryRun, Cutoff: policy.Now.Add(-policy.OlderThan).UTC(), DBPath: s.dbPath}
	// Timestamps are RFC3339Nano strings with variable fractional length, so
	// they are not safe to compare as text. Expired stage events are those past
	// the cutoff or left without a run. The applied path opens the transaction
	// on the DELETE itself: a read that later upgrades to a write returns
	// SQLITE_BUSY immediately under concurrent appends, instead of waiting.
	cutoff := report.Cutoff.Format(time.RFC3339Nano)
	steps := []struct {
		table, where, label string
		removed             *int
	}{
		{"analytics_runs", "julianday(completed_at) < julianday(?)", "runs", &report.RemovedRuns},
		{"analytics_stage_events", "julianday(completed_at) < julianday(?) OR run_id NOT IN (SELECT run_id FROM analytics_runs)", "stage events", &report.RemovedStageEvents},
	}
	var work pruneConn = conn
	if !policy.DryRun {
		tx, err := conn.BeginTx(ctx, nil)
		if err != nil {
			return PruneReport{}, fmt.Errorf("begin analytics prune tx: %w", err)
		}
		defer platform.Rollback(tx)
		work = tx
	}
	for _, step := range steps {
		query := "DELETE FROM " + step.table + " WHERE " + step.where
		if policy.DryRun {
			query = "SELECT COUNT(*) FROM " + step.table + " WHERE " + step.where
			if err := work.QueryRowContext(ctx, query, cutoff).Scan(step.removed); err != nil {
				return PruneReport{}, fmt.Errorf("count expired analytics %s: %w", step.label, err)
			}
			continue
		}
		result, err := work.ExecContext(ctx, query, cutoff)
		if err != nil {
			return PruneReport{}, fmt.Errorf("delete expired analytics %s: %w", step.label, err)
		}
		rows, _ := result.RowsAffected()
		*step.removed = int(rows)
	}
	if tx, ok := work.(*sql.Tx); ok {
		if err := tx.Commit(); err != nil {
			return PruneReport{}, fmt.Errorf("commit analytics prune tx: %w", err)
		}
	}
	report.DBBytesBefore = dbSize(s.dbPath)
	// A dry run reports the post-prune shape the real prune would leave.
	if err := conn.QueryRowContext(ctx, `SELECT (SELECT COUNT(*) FROM analytics_runs), (SELECT COUNT(*) FROM analytics_stage_events)`).Scan(&report.RemainingRuns, &report.RemainingStageEvent); err != nil {
		return PruneReport{}, fmt.Errorf("count retained analytics rows: %w", err)
	}
	if policy.DryRun {
		report.RemainingRuns -= report.RemovedRuns
		report.RemainingStageEvent -= report.RemovedStageEvents
	}
	if policy.Vacuum && !policy.DryRun {
		if _, err := conn.ExecContext(ctx, `VACUUM`); err != nil {
			return PruneReport{}, fmt.Errorf("vacuum analytics db: %w", err)
		}
		report.Vacuumed = true
	}
	// VACUUM lands in the write-ahead log first: the file size is only real
	// once the connection has checkpointed it on close.
	platform.Close(conn)
	report.DBBytesAfter = dbSize(s.dbPath)
	return report, nil
}

func dbSize(path string) int64 {
	info, err := os.Stat(path)
	if err != nil {
		return 0
	}
	return info.Size()
}
