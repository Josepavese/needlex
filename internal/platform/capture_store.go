package platform

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
)

// WriteCaptureArtifact persists one visual artifact. Native filesystem effects
// for the renderer belong to the platform layer, together with every other
// native effect the renderer triggers.
func WriteCaptureArtifact(dir, name string, data []byte) (string, error) {
	dir = strings.TrimSpace(dir)
	name = strings.TrimSpace(name)
	if dir == "" || name == "" {
		return "", fmt.Errorf("capture artifact requires a directory and a name")
	}
	if strings.ContainsAny(name, `/\`) || name == "." || name == ".." {
		return "", fmt.Errorf("capture artifact name %q must be a plain file name", name)
	}
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return "", fmt.Errorf("create capture directory: %w", err)
	}
	path := filepath.Join(dir, name)
	if err := os.WriteFile(path, data, 0o640); err != nil { //nolint:gosec
		return "", fmt.Errorf("write capture artifact: %w", err)
	}
	return path, nil
}
