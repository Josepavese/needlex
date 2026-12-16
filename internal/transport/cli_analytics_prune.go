package transport

import (
	"context"
	"flag"
	"fmt"
	"io"
	"time"

	"github.com/josepavese/needlex/internal/analytics"
)

type analyticsPruneResult struct {
	Prune analytics.PruneReport `json:"prune"`
}

func writeAnalyticsPruneUsage(w io.Writer) {
	writeUsage(w, "needlex analytics prune --older-than-hours N [--dry-run] [--vacuum] [--json]")
	writeUsageNote(w, "Destructive operator maintenance for the analytics database only. Removes runs completed before the cutoff and their stage events; --dry-run reports the removed and remaining counts without deleting, and --vacuum rewrites the file to reclaim space afterwards.")
}

func (r Runner) runAnalyticsPrune(args []string, stdout, stderr io.Writer) int {
	if len(args) == 1 && (args[0] == "-h" || args[0] == "--help") {
		writeAnalyticsPruneUsage(stdout)
		return 0
	}
	fs := flag.NewFlagSet("analytics prune", flag.ContinueOnError)
	fs.SetOutput(stderr)
	var jsonOut, dryRun, vacuum bool
	var olderThanHours int
	fs.BoolVar(&jsonOut, "json", false, "emit JSON output")
	fs.IntVar(&olderThanHours, "older-than-hours", 0, "remove analytics runs completed more than N hours ago")
	fs.BoolVar(&dryRun, "dry-run", false, "report removable rows without deleting them")
	fs.BoolVar(&vacuum, "vacuum", false, "rebuild the database file to reclaim space after the prune")
	if err := fs.Parse(normalizeArgs(fs, args)); err != nil || fs.NArg() != 0 || olderThanHours <= 0 {
		writeAnalyticsPruneUsage(stderr)
		return 2
	}
	report, err := r.analyticsStore(r.storeRoot).Prune(context.Background(), analytics.PrunePolicy{
		OlderThan: time.Duration(olderThanHours) * time.Hour,
		DryRun:    dryRun,
		Vacuum:    vacuum,
	})
	if err != nil {
		return r.reportCLIError(stderr, "analytics_prune", err, map[string]any{
			"older_than_hours": olderThanHours, "dry_run": dryRun, "vacuum": vacuum,
		})
	}
	if jsonOut {
		return r.writeJSON(stdout, stderr, "analytics_prune", analyticsPruneResult{Prune: report})
	}
	mode := "Removed"
	if report.DryRun {
		mode = "Matched"
	}
	fmt.Fprintf(stdout, "Cutoff: %s\n", report.Cutoff.Format(time.RFC3339))
	fmt.Fprintf(stdout, "%s Runs: %d\n", mode, report.RemovedRuns)
	fmt.Fprintf(stdout, "%s Stage Events: %d\n", mode, report.RemovedStageEvents)
	fmt.Fprintf(stdout, "Remaining Runs: %d\n", report.RemainingRuns)
	fmt.Fprintf(stdout, "Remaining Stage Events: %d\n", report.RemainingStageEvent)
	fmt.Fprintf(stdout, "DB Path: %s\n", report.DBPath)
	fmt.Fprintf(stdout, "DB Size: %d bytes", report.DBBytesAfter)
	if report.Vacuumed {
		fmt.Fprintf(stdout, " (vacuumed from %d)", report.DBBytesBefore)
	}
	fmt.Fprintln(stdout)
	return 0
}
