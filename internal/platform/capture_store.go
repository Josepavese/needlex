package platform

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// CaptureStore confines every visual artifact write beneath its directory. A
// caller-owned capture also opens the supplied root with os.Root, so a symlink
// inside the caller tree can never redirect a raster outside that tree.
type CaptureStore struct {
	root   *os.Root
	rel    string
	dir    string
	closed bool
}

// OpenCaptureStore prepares one capture directory. An empty confineRoot keeps the
// historical contract where dir itself is created and owned by the caller;
// otherwise dir must lie beneath confineRoot and every write is relative to
// that root.
func OpenCaptureStore(dir, confineRoot string) (*CaptureStore, error) {
	dir = strings.TrimSpace(dir)
	if dir == "" {
		return nil, fmt.Errorf("capture artifact requires a directory")
	}
	confineRoot = strings.TrimSpace(confineRoot)
	if confineRoot == "" {
		if err := os.MkdirAll(dir, 0o750); err != nil {
			return nil, fmt.Errorf("create capture directory: %w", err)
		}
		root, err := os.OpenRoot(dir)
		if err != nil {
			return nil, fmt.Errorf("open capture directory: %w", err)
		}
		return &CaptureStore{root: root, dir: dir}, nil
	}
	absRoot, err := filepath.Abs(confineRoot)
	if err != nil {
		return nil, fmt.Errorf("resolve capture root: %w", err)
	}
	absDir, err := filepath.Abs(dir)
	if err != nil {
		return nil, fmt.Errorf("resolve capture directory: %w", err)
	}
	rel, err := filepath.Rel(absRoot, absDir)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
		return nil, fmt.Errorf("capture directory %q escapes its caller-owned root %q", dir, confineRoot)
	}
	if err := os.MkdirAll(absRoot, 0o750); err != nil {
		return nil, fmt.Errorf("create capture root: %w", err)
	}
	root, err := os.OpenRoot(absRoot)
	if err != nil {
		return nil, fmt.Errorf("open capture root: %w", err)
	}
	if err := root.MkdirAll(rel, 0o750); err != nil {
		_ = root.Close()
		return nil, fmt.Errorf("create capture directory: %w", err)
	}
	return &CaptureStore{root: root, rel: rel, dir: absDir}, nil
}

// Write stores one plain artifact name beside the raster. The returned path is
// always inside Dir, never a symlink target outside the confinement root.
func (s *CaptureStore) Write(name string, data []byte) (string, error) {
	name = strings.TrimSpace(name)
	if name == "" || strings.ContainsAny(name, `/\`) || name == "." || name == ".." {
		return "", fmt.Errorf("capture artifact name %q must be a plain file name", name)
	}
	target := name
	if s.rel != "" && s.rel != "." {
		target = filepath.Join(s.rel, name)
	}
	file, err := s.root.OpenFile(target, os.O_WRONLY|os.O_CREATE|os.O_TRUNC, 0o640)
	if err != nil {
		return "", fmt.Errorf("write capture artifact: %w", err)
	}
	if _, err := file.Write(data); err != nil {
		return "", fmt.Errorf("write capture artifact: %w", err)
	}
	if err := file.Close(); err != nil {
		return "", fmt.Errorf("close capture artifact: %w", err)
	}
	return filepath.Join(s.dir, name), nil
}

// RemoveEmptyDrop retires the directory when no artifact was written. A
// non-empty directory is kept, so a partial capture never loses evidence.
func (s *CaptureStore) RemoveEmptyDir() {
	if s == nil || s.root == nil || s.rel == "" || s.rel == "." {
		return
	}
	_ = s.root.Remove(s.rel)
}

// Close releases the confinement handle.
func (s *CaptureStore) Close() error {
	if s == nil || s.root == nil || s.closed {
		return nil
	}
	s.closed = true
	return s.root.Close()
}

// WriteCaptureArtifact persists one visual artifact. Native filesystem effects
// for the renderer belong to the platform layer, together with every other
// native effect the renderer triggers.
func WriteCaptureArtifact(dir, name string, data []byte) (string, error) {
	store, err := OpenCaptureStore(dir, "")
	if err != nil {
		return "", err
	}
	defer func() { _ = store.Close() }()
	return store.Write(name, data)
}

// PrepareCallerCaptureRoot validates and creates the caller-owned visual
// output directory, resolving symlinks before any capture writes beneath it.
func PrepareCallerCaptureRoot(dir string) (string, error) {
	dir = strings.TrimSpace(dir)
	if dir == "" {
		return "", fmt.Errorf("visual output directory must not be empty")
	}
	abs, err := filepath.Abs(dir)
	if err != nil {
		return "", fmt.Errorf("resolve visual output directory: %w", err)
	}
	info, err := os.Stat(abs)
	switch {
	case err == nil && !info.IsDir():
		return "", fmt.Errorf("visual output path %q is not a directory", dir)
	case err == nil:
	case os.IsNotExist(err):
		if mkdirErr := os.MkdirAll(abs, 0o700); mkdirErr != nil {
			return "", fmt.Errorf("create visual output directory: %w", mkdirErr)
		}
	default:
		return "", fmt.Errorf("inspect visual output directory: %w", err)
	}
	resolved, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return "", fmt.Errorf("resolve visual output directory: %w", err)
	}
	return resolved, nil
}
