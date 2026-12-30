package platform

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCaptureStoreConfinesWritesToCallerRoot(t *testing.T) {
	root := t.TempDir()
	dir := filepath.Join(root, "20261230", "capture")
	store, err := OpenCaptureStore(dir, root)
	if err != nil {
		t.Fatalf("open capture store: %v", err)
	}
	defer store.Close()
	path, err := store.Write("viewport.png", []byte("pixels"))
	if err != nil {
		t.Fatalf("write artifact: %v", err)
	}
	if !strings.HasPrefix(path, dir+string(filepath.Separator)) {
		t.Fatalf("artifact path %q escaped %q", path, dir)
	}
	if data, err := os.ReadFile(path); err != nil || string(data) != "pixels" {
		t.Fatalf("artifact = %q err=%v", data, err)
	}
	if _, err := store.Write("../escape.png", []byte("x")); err == nil {
		t.Fatal("traversal name was accepted")
	}
}

func TestCaptureStoreRefusesDirectoryOutsideRootAndSymlinkEscape(t *testing.T) {
	root := t.TempDir()
	outside := t.TempDir()
	if _, err := OpenCaptureStore(outside, root); err == nil {
		t.Fatal("capture directory outside the confinement root was accepted")
	}
	if err := os.Symlink(outside, filepath.Join(root, "link")); err != nil {
		t.Skipf("symlink unsupported: %v", err)
	}
	store, err := OpenCaptureStore(filepath.Join(root, "link"), root)
	if err == nil {
		defer store.Close()
		if _, err := store.Write("escape.png", []byte("x")); err == nil {
			t.Fatal("write through a symlink escaping the confinement root was accepted")
		}
	}
	if entries, _ := os.ReadDir(outside); len(entries) != 0 {
		t.Fatalf("outside directory gained files: %v", entries)
	}
}
