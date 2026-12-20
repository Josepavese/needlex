package transport

import (
	"flag"
	"fmt"
	"io"
	"time"

	"github.com/josepavese/needlex/internal/config"
	"github.com/josepavese/needlex/internal/intel"
	"github.com/josepavese/needlex/internal/platform"
	"github.com/josepavese/needlex/internal/store"
)

func writePruneUsage(w io.Writer) {
	fmt.Fprintln(w, "Usage:")
	fmt.Fprintln(w, "  needlex prune (--all | --older-than-hours N | --embedding-cache | --browser-payloads) [--dry-run] [--json]")
	writeUsageNote(w, "Destructive operator maintenance. --all or --older-than-hours removes saved traces, proofs, fingerprints, genome files and visual artifacts; --embedding-cache targets only the disposable PAL cache; --browser-payloads retires superseded render browser payload versions and keeps only the version in use; --dry-run previews --embedding-cache or --browser-payloads without deleting. The analytics database is not touched here: see `needlex analytics prune`.")
}

func (r Runner) runPrune(args []string, stdout, stderr io.Writer) int {
	if len(args) == 1 && (args[0] == "-h" || args[0] == "--help") {
		writePruneUsage(stdout)
		return 0
	}
	fs := flag.NewFlagSet("prune", flag.ContinueOnError)
	fs.SetOutput(stderr)

	var jsonOut bool
	var pruneAll bool
	var dryRun bool
	var embeddingCache bool
	var browserPayloads bool
	var olderThanHours int

	fs.BoolVar(&jsonOut, "json", false, "emit JSON output")
	fs.BoolVar(&pruneAll, "all", false, "remove all local state")
	fs.BoolVar(&dryRun, "dry-run", false, "report removable state without deleting it")
	fs.BoolVar(&embeddingCache, "embedding-cache", false, "target PAL embedding cache files")
	fs.BoolVar(&browserPayloads, "browser-payloads", false, "retire superseded render browser payload versions")
	fs.IntVar(&olderThanHours, "older-than-hours", 0, "remove state older than N hours")

	if err := fs.Parse(normalizeArgs(fs, args)); err != nil {
		return 2
	}
	if fs.NArg() != 0 || (!pruneAll && olderThanHours <= 0 && !embeddingCache && !browserPayloads) || (dryRun && !embeddingCache && !browserPayloads) {
		writePruneUsage(stderr)
		return 2
	}
	if embeddingCache {
		return r.runEmbeddingCachePrune(stdout, stderr, jsonOut, dryRun)
	}
	if browserPayloads {
		return r.runBrowserPayloadPrune(stdout, stderr, jsonOut, dryRun)
	}

	report, err := store.Prune(r.storeRoot, time.Duration(olderThanHours)*time.Hour, pruneAll, time.Now().UTC())
	if err != nil {
		return r.reportCLIError(stderr, "prune", err, map[string]any{"all": pruneAll, "older_than_hours": olderThanHours})
	}

	if jsonOut {
		return r.writeJSON(stdout, stderr, "prune", report)
	}

	fmt.Fprintf(stdout, "Removed Files: %d\n", report.RemovedFiles)
	return 0
}

func (r Runner) runEmbeddingCachePrune(stdout, stderr io.Writer, jsonOut, dryRun bool) int {
	cfg, err := config.Load("")
	if err != nil {
		cfg = config.Defaults()
	}
	layout := platform.NewStateLayout(r.storeRoot)
	policy := intel.EmbeddingCachePolicyFromConfigEnv(cfg.Semantic.EmbeddingURL, layout.EmbeddingCacheDir, cfg.Semantic.EmbeddingCache)
	report, err := intel.PruneEmbeddingCache(policy.Dir, dryRun, time.Now().UTC(), policy)
	if err != nil {
		return r.reportCLIError(stderr, "prune_embedding_cache", err, map[string]any{"dry_run": dryRun})
	}
	if jsonOut {
		return r.writeJSON(stdout, stderr, "prune_embedding_cache", report)
	}
	if dryRun {
		fmt.Fprintf(stdout, "Matched Files: %d\n", report.MatchedFiles)
		fmt.Fprintf(stdout, "Reclaimable Bytes: %d\n", report.RemovedBytes)
		return 0
	}
	fmt.Fprintf(stdout, "Removed Files: %d\n", report.RemovedFiles)
	fmt.Fprintf(stdout, "Removed Bytes: %d\n", report.RemovedBytes)
	return 0
}

func (r Runner) runBrowserPayloadPrune(stdout, stderr io.Writer, jsonOut, dryRun bool) int {
	cfg, err := config.Load("")
	if err != nil {
		cfg = config.Defaults()
	}
	report, err := platform.PruneBrowserPayloads(r.storeRoot, cfg.Render.BrowserPath, dryRun)
	if err != nil {
		return r.reportCLIError(stderr, "prune_browser_payloads", err, map[string]any{"dry_run": dryRun})
	}
	if jsonOut {
		return r.writeJSON(stdout, stderr, "prune_browser_payloads", report)
	}
	if dryRun {
		fmt.Fprintf(stdout, "Matched Dirs: %d\n", report.MatchedDirs)
		fmt.Fprintf(stdout, "Reclaimable Bytes: %d\n", report.RemovedBytes)
		return 0
	}
	fmt.Fprintf(stdout, "Removed Dirs: %d\n", report.RemovedDirs)
	fmt.Fprintf(stdout, "Removed Bytes: %d\n", report.RemovedBytes)
	return 0
}
