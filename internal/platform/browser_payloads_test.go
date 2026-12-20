package platform

import (
	"os"
	"path/filepath"
	"testing"
	"time"
)

func writePayloadFile(t *testing.T, path string, size int) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(path), 0o755); err != nil {
		t.Fatalf("mkdir: %v", err)
	}
	data := make([]byte, size)
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
}

func TestPruneBrowserPayloadsKeepsTheVersionInUse(t *testing.T) {
	root := t.TempDir()
	layout := NewStateLayout(root)
	oldDir := filepath.Join(layout.BrowsersDir, "chrome-headless-shell", "157.0.8103.78", "linux64")
	currentDir := filepath.Join(layout.BrowsersDir, "chrome-headless-shell", "159.0.8154.107", "linux64")
	writePayloadFile(t, filepath.Join(oldDir, "chrome-headless-shell"), 4096)
	writePayloadFile(t, filepath.Join(currentDir, "chrome-headless-shell"), 2048)
	keep := filepath.Join(currentDir, "chrome-headless-shell")

	report, err := PruneBrowserPayloads(root, keep, false)
	if err != nil {
		t.Fatalf("PruneBrowserPayloads: %v", err)
	}
	if report.RemovedDirs != 1 || report.RemovedBytes != 4096 {
		t.Fatalf("report = %+v, want one removed dir of 4096 bytes", report)
	}
	if _, err := os.Stat(oldDir); !os.IsNotExist(err) {
		t.Fatalf("superseded version still present: %v", err)
	}
	if _, err := os.Stat(currentDir); err != nil {
		t.Fatalf("version in use was removed: %v", err)
	}
	keptVersion := filepath.Join(layout.BrowsersDir, "chrome-headless-shell", "159.0.8154.107")
	if len(report.KeptPaths) != 1 || report.KeptPaths[0] != keptVersion {
		t.Fatalf("KeptPaths = %v, want [%s]", report.KeptPaths, keptVersion)
	}
}

func TestPruneBrowserPayloadsDryRunRemovesNothing(t *testing.T) {
	root := t.TempDir()
	layout := NewStateLayout(root)
	a := filepath.Join(layout.BrowsersDir, "chrome-headless-shell", "157.0", "linux64")
	b := filepath.Join(layout.BrowsersDir, "chrome-headless-shell", "159.0", "linux64")
	writePayloadFile(t, filepath.Join(a, "chrome-headless-shell"), 1024)
	writePayloadFile(t, filepath.Join(b, "chrome-headless-shell"), 1024)

	report, err := PruneBrowserPayloads(root, filepath.Join(b, "chrome-headless-shell"), true)
	if err != nil {
		t.Fatalf("PruneBrowserPayloads: %v", err)
	}
	if report.RemovedDirs != 1 || report.RemovedBytes != 1024 {
		t.Fatalf("report = %+v, want one reclaimable dir of 1024 bytes", report)
	}
	if _, err := os.Stat(a); err != nil {
		t.Fatalf("dry run removed %s: %v", a, err)
	}
}

func TestPruneBrowserPayloadsKeepsNewestWithoutConfiguredConsumer(t *testing.T) {
	root := t.TempDir()
	layout := NewStateLayout(root)
	base := filepath.Join(layout.BrowsersDir, "node")
	older := filepath.Join(base, "node-v22-old")
	newer := filepath.Join(base, "node-v24-new")
	writePayloadFile(t, filepath.Join(older, "bin", "node"), 1024)
	writePayloadFile(t, filepath.Join(newer, "bin", "node"), 1024)
	past := time.Now().Add(-time.Hour)
	if err := os.Chtimes(older, past, past); err != nil {
		t.Fatalf("chtimes: %v", err)
	}

	report, err := PruneBrowserPayloads(root, "", false)
	if err != nil {
		t.Fatalf("PruneBrowserPayloads: %v", err)
	}
	if report.RemovedDirs != 1 {
		t.Fatalf("report = %+v, want one removed node version", report)
	}
	if _, err := os.Stat(older); !os.IsNotExist(err) {
		t.Fatalf("older node version still present: %v", err)
	}
	if _, err := os.Stat(newer); err != nil {
		t.Fatalf("newest node version was removed: %v", err)
	}
}

func TestPruneBrowserPayloadsLeavesCachesAndSingleVersionsAlone(t *testing.T) {
	root := t.TempDir()
	layout := NewStateLayout(root)
	single := filepath.Join(layout.BrowsersDir, "chrome-headless-shell", "159.0", "linux64")
	cache := filepath.Join(layout.BrowsersDir, "npm-cache", "_cacache")
	writePayloadFile(t, filepath.Join(single, "chrome-headless-shell"), 1024)
	writePayloadFile(t, filepath.Join(cache, "content"), 2048)

	report, err := PruneBrowserPayloads(root, filepath.Join(single, "chrome-headless-shell"), false)
	if err != nil {
		t.Fatalf("PruneBrowserPayloads: %v", err)
	}
	if report.RemovedDirs != 0 {
		t.Fatalf("report = %+v, want nothing removed", report)
	}
	if _, err := os.Stat(cache); err != nil {
		t.Fatalf("npm cache was touched: %v", err)
	}
}
