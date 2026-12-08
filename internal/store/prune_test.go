package store

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func TestPruneAllRemovesStateFiles(t *testing.T) {
	root := t.TempDir()
	writeStateFile(t, filepath.Join(root, "traces", "a.json"))
	writeStateFile(t, filepath.Join(root, "proofs", "a.json"))
	writeStateFile(t, filepath.Join(root, "fingerprints", "a.json"))
	writeStateFile(t, filepath.Join(root, "genome", "a.json"))

	report, err := Prune(root, 0, true, time.Unix(1700000000, 0).UTC())
	if err != nil {
		t.Fatalf("prune all: %v", err)
	}
	if report.RemovedFiles != 4 {
		t.Fatalf("expected 4 files removed, got %d", report.RemovedFiles)
	}
}

func TestPruneOlderThan(t *testing.T) {
	root := t.TempDir()
	oldPath := filepath.Join(root, "traces", "old.json")
	newPath := filepath.Join(root, "proofs", "new.json")
	writeStateFile(t, oldPath)
	writeStateFile(t, newPath)

	old := time.Unix(1700000000, 0).UTC()
	newer := old.Add(2 * time.Hour)
	if err := os.Chtimes(oldPath, old, old); err != nil {
		t.Fatalf("chtimes old: %v", err)
	}
	if err := os.Chtimes(newPath, newer, newer); err != nil {
		t.Fatalf("chtimes new: %v", err)
	}

	report, err := Prune(root, time.Hour, false, newer)
	if err != nil {
		t.Fatalf("prune older than: %v", err)
	}
	if report.RemovedFiles != 1 {
		t.Fatalf("expected 1 file removed, got %d", report.RemovedFiles)
	}
	if _, err := os.Stat(newPath); err != nil {
		t.Fatalf("expected newer file to remain: %v", err)
	}
}

func writeStateFile(t *testing.T, path string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(path, []byte("{}"), 0o644); err != nil {
		t.Fatalf("write file: %v", err)
	}
}

func TestPruneRemovesVisualArtifactsAndEmptyDirectories(t *testing.T) {
	root := t.TempDir()
	oldCapture := filepath.Join(root, "visual", "20260101", "20260101T000000-abc", "full.png")
	oldTile := filepath.Join(root, "visual", "20260101", "20260101T000000-abc", "tile-001.png")
	newCapture := filepath.Join(root, "visual", "20260102", "20260102T000000-def", "viewport.png")
	writeStateFile(t, oldCapture)
	writeStateFile(t, oldTile)
	writeStateFile(t, newCapture)

	old := time.Unix(1700000000, 0).UTC()
	newer := old.Add(48 * time.Hour)
	for _, path := range []string{oldCapture, oldTile} {
		if err := os.Chtimes(path, old, old); err != nil {
			t.Fatalf("chtimes: %v", err)
		}
	}
	if err := os.Chtimes(newCapture, newer, newer); err != nil {
		t.Fatalf("chtimes: %v", err)
	}

	report, err := Prune(root, 24*time.Hour, false, newer)
	if err != nil {
		t.Fatalf("prune visual: %v", err)
	}
	if report.RemovedFiles != 2 {
		t.Fatalf("expected 2 visual files removed, got %d", report.RemovedFiles)
	}
	if _, err := os.Stat(oldCapture); !os.IsNotExist(err) {
		t.Fatalf("old capture survived: %v", err)
	}
	if _, err := os.Stat(filepath.Dir(oldCapture)); !os.IsNotExist(err) {
		t.Fatalf("emptied capture directory survived: %v", err)
	}
	if _, err := os.Stat(newCapture); err != nil {
		t.Fatalf("new capture was removed: %v", err)
	}

	report, err = Prune(root, 0, true, newer)
	if err != nil {
		t.Fatalf("prune all: %v", err)
	}
	if report.RemovedFiles != 1 {
		t.Fatalf("prune all removed %d files, want the last capture", report.RemovedFiles)
	}
	if _, err := os.Stat(filepath.Join(root, "visual")); !os.IsNotExist(err) {
		t.Fatalf("empty visual root survived: %v", err)
	}
}
