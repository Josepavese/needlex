package analytics

import (
	"context"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/josepavese/needlex/internal/platform"
)

func appendPruneRun(t *testing.T, store SQLiteStore, runID string, completedAt time.Time, stages int) {
	t.Helper()
	run := RunRecord{RunID: runID, StartedAt: completedAt, CompletedAt: completedAt, Operation: "read", Surface: "cli"}
	events := []StageEvent{}
	for i := 0; i < stages; i++ {
		events = append(events, StageEvent{RunID: runID, Stage: "acquire", StartedAt: completedAt, CompletedAt: completedAt})
	}
	if err := store.AppendRun(context.Background(), run, events); err != nil {
		t.Fatalf("AppendRun(%s) error = %v", runID, err)
	}
}

func TestSQLiteStorePruneKeepsFreshRunsAndReportsImpact(t *testing.T) {
	store := NewSQLiteStore(t.TempDir())
	now := time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)
	appendPruneRun(t, store, "expired", now.Add(-48*time.Hour), 2)
	// A fractional timestamp must not survive on a text comparison of RFC3339Nano.
	appendPruneRun(t, store, "expired_fraction", now.Add(-30*time.Hour).Add(500*time.Millisecond), 1)
	appendPruneRun(t, store, "fresh", now.Add(-2*time.Hour), 2)
	policy := PrunePolicy{OlderThan: 24 * time.Hour, Now: now}

	dry, err := store.Prune(context.Background(), PrunePolicy{OlderThan: policy.OlderThan, DryRun: true, Now: now})
	if err != nil {
		t.Fatalf("dry Prune() error = %v", err)
	}
	if !dry.DryRun || dry.RemovedRuns != 2 || dry.RemovedStageEvents != 3 || dry.RemainingRuns != 1 || dry.RemainingStageEvent != 2 {
		t.Fatalf("unexpected dry-run report: %+v", dry)
	}
	if stats, err := store.Stats(context.Background()); err != nil || stats.RunCount != 3 || stats.StageEventCount != 5 {
		t.Fatalf("dry run changed state: %+v, %v", stats, err)
	}

	applied, err := store.Prune(context.Background(), policy)
	if err != nil {
		t.Fatalf("Prune() error = %v", err)
	}
	if applied.DryRun || applied.RemovedRuns != dry.RemovedRuns || applied.RemovedStageEvents != dry.RemovedStageEvents || applied.RemainingRuns != dry.RemainingRuns || applied.RemainingStageEvent != dry.RemainingStageEvent {
		t.Fatalf("applied report differs from dry run: %+v", applied)
	}
	if applied.Vacuumed {
		t.Fatalf("prune without Vacuum must not compact the file")
	}
	stats, err := store.Stats(context.Background())
	if err != nil || stats.RunCount != 1 || stats.StageEventCount != 2 {
		t.Fatalf("unexpected retained stats: %+v, %v", stats, err)
	}
	recent, err := store.RecentRuns(context.Background(), 10)
	if err != nil || len(recent) != 1 || recent[0].RunID != "fresh" {
		t.Fatalf("unexpected retained runs: %+v, %v", recent, err)
	}
	var integrity string
	conn, err := store.open(context.Background())
	if err != nil {
		t.Fatalf("open() error = %v", err)
	}
	defer platform.Close(conn)
	if err := conn.QueryRowContext(context.Background(), `PRAGMA integrity_check`).Scan(&integrity); err != nil || integrity != "ok" {
		t.Fatalf("integrity_check = %q, %v", integrity, err)
	}

	vacuumed, err := store.Prune(context.Background(), PrunePolicy{OlderThan: policy.OlderThan, Vacuum: true, Now: now})
	if err != nil || !vacuumed.Vacuumed || vacuumed.RemovedRuns != 0 {
		t.Fatalf("unexpected vacuum report: %+v, %v", vacuumed, err)
	}

	if _, err := store.Prune(context.Background(), PrunePolicy{Now: now}); err == nil {
		t.Fatalf("expected a non-positive retention to be rejected")
	}
}

func TestSQLiteStorePruneDuringConcurrentWrites(t *testing.T) {
	store := NewSQLiteStore(t.TempDir())
	now := time.Now().UTC()
	appendPruneRun(t, store, "expired", now.Add(-48*time.Hour), 1)

	const writers = 8
	var wg sync.WaitGroup
	errs := make(chan error, writers*4)
	for w := 0; w < writers; w++ {
		wg.Add(1)
		go func(w int) {
			defer wg.Done()
			for i := 0; i < 4; i++ {
				runID := fmt.Sprintf("live_%d_%d", w, i)
				now := time.Now().UTC()
				run := RunRecord{RunID: runID, StartedAt: now, CompletedAt: now, Operation: "query", Surface: "mcp"}
				if err := store.AppendRun(context.Background(), run, []StageEvent{{RunID: runID, Stage: "acquire", StartedAt: now, CompletedAt: now}}); err != nil {
					errs <- fmt.Errorf("AppendRun(%s): %w", runID, err)
				}
				if _, err := store.Stats(context.Background()); err != nil {
					errs <- fmt.Errorf("Stats during prune: %w", err)
				}
			}
		}(w)
	}
	report, err := store.Prune(context.Background(), PrunePolicy{OlderThan: 24 * time.Hour})
	wg.Wait()
	close(errs)
	for writeErr := range errs {
		t.Error(writeErr)
	}
	if err != nil {
		t.Fatalf("Prune() error = %v", err)
	}
	// The report is a snapshot taken while writers are still appending, so its
	// remainder is bounded by the live count; the exact count is checked below.
	if report.RemovedRuns != 1 || report.RemovedStageEvents != 1 || report.RemainingRuns < 0 || report.RemainingRuns > writers*4 || report.RemainingStageEvent != report.RemainingRuns {
		t.Fatalf("live writes must be retained through the prune: %+v", report)
	}
	stats, err := store.Stats(context.Background())
	if err != nil || stats.RunCount != writers*4 || stats.StageEventCount != writers*4 {
		t.Fatalf("concurrent writes were lost: %+v, %v", stats, err)
	}
}

func TestSQLiteStorePruneReportsShrunkFileAfterVacuum(t *testing.T) {
	store := NewSQLiteStore(t.TempDir())
	now := time.Date(2026, 12, 16, 12, 0, 0, 0, time.UTC)
	for i := 0; i < 200; i++ {
		appendPruneRun(t, store, fmt.Sprintf("expired_%d", i), now.Add(-48*time.Hour), 0)
	}
	report, err := store.Prune(context.Background(), PrunePolicy{OlderThan: 24 * time.Hour, Vacuum: true, Now: now})
	if err != nil {
		t.Fatalf("Prune() error = %v", err)
	}
	if report.DBBytesAfter >= report.DBBytesBefore {
		t.Fatalf("vacuum must report the reclaimed file size: before=%d after=%d", report.DBBytesBefore, report.DBBytesAfter)
	}
}
