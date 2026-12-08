package store

import (
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"sort"
	"time"

	"github.com/josepavese/needlex/internal/platform"
)

type PruneReport struct {
	RemovedFiles int      `json:"removed_files"`
	RemovedPaths []string `json:"removed_paths,omitempty"`
}

func Prune(root string, olderThan time.Duration, pruneAll bool, now time.Time) (PruneReport, error) {
	if !pruneAll && olderThan <= 0 {
		return PruneReport{}, fmt.Errorf("prune requires --all or positive older_than")
	}
	if root == "" {
		root = platform.DefaultStateRoot()
	}
	if now.IsZero() {
		now = time.Now().UTC()
	}

	report := PruneReport{}
	for _, dir := range []string{"traces", "proofs", "fingerprints", "genome"} {
		pattern := filepath.Join(root, dir, "*.json")
		paths, err := filepath.Glob(pattern)
		if err != nil {
			return PruneReport{}, fmt.Errorf("glob %s: %w", dir, err)
		}
		for _, path := range paths {
			info, err := os.Stat(path)
			if err != nil {
				return PruneReport{}, fmt.Errorf("stat %s: %w", path, err)
			}
			if !pruneAll && now.Sub(info.ModTime()) < olderThan {
				continue
			}
			if err := os.Remove(path); err != nil {
				return PruneReport{}, fmt.Errorf("remove %s: %w", path, err)
			}
			report.RemovedFiles++
			report.RemovedPaths = append(report.RemovedPaths, path)
		}
	}
	if err := pruneVisualArtifacts(root, olderThan, pruneAll, now, &report); err != nil {
		return PruneReport{}, err
	}
	return report, nil
}

// pruneVisualArtifacts retires captured rasters with the same age policy as the
// text artifacts, then removes the date/capture directories it emptied.
func pruneVisualArtifacts(root string, olderThan time.Duration, pruneAll bool, now time.Time, report *PruneReport) error {
	base := filepath.Join(root, "visual")
	info, err := os.Stat(base)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return err
	}
	if !info.IsDir() {
		return nil
	}
	directories := []string{base}
	err = filepath.WalkDir(base, func(path string, entry fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return walkErr
		}
		if entry.IsDir() {
			if path != base {
				directories = append(directories, path)
			}
			return nil
		}
		if !entry.Type().IsRegular() {
			return nil
		}
		fileInfo, infoErr := entry.Info()
		if infoErr != nil {
			return infoErr
		}
		if !pruneAll && now.Sub(fileInfo.ModTime()) < olderThan {
			return nil
		}
		if removeErr := os.Remove(path); removeErr != nil {
			return removeErr
		}
		report.RemovedFiles++
		report.RemovedPaths = append(report.RemovedPaths, path)
		return nil
	})
	if err != nil {
		return err
	}
	sort.Slice(directories, func(i, j int) bool { return len(directories[i]) > len(directories[j]) })
	for _, directory := range directories {
		entries, readErr := os.ReadDir(directory)
		if readErr != nil || len(entries) > 0 {
			continue
		}
		_ = os.Remove(directory)
	}
	return nil
}
