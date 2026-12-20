package platform

import (
	"os"
	"path/filepath"
	"strings"
)

// Browser payload retention. The installer stages render browser payloads
// under <state>/browsers as version directories: one per Chrome for Testing
// version, Playwright build or Node runtime it has ever installed. A new
// install adds a version; the superseded ones are regenerable and lose their
// consumer the moment the config points at the new one. PruneBrowserPayloads
// keeps exactly one version directory per family - the one the configured
// render browser lives in, or the newest when no configured consumer exists -
// and removes the superseded ones. Cache directories (npm-cache, npm-home) are
// not versioned payloads and are never touched.
var browserPayloadFamilies = []string{"chrome-headless-shell", "node", "playwright"}

type BrowserPayloadPruneReport struct {
	KeptPaths    []string `json:"kept_paths"`
	MatchedDirs  int      `json:"matched_dirs"`
	MatchedBytes int64    `json:"matched_bytes"`
	RemovedDirs  int      `json:"removed_dirs"`
	RemovedBytes int64    `json:"removed_bytes"`
	DryRun       bool     `json:"dry_run,omitempty"`
	RemovedPaths []string `json:"removed_paths,omitempty"`
}

// PruneBrowserPayloads retires superseded browser payload versions under the
// state root. browserPath is the render browser in use (config render.browser_path);
// the version directory containing it is always kept. Removals stay strictly
// inside the browsers directory, so a misconfigured root cannot reach state
// that belongs to another owner.
func PruneBrowserPayloads(stateRoot, browserPath string, dryRun bool) (BrowserPayloadPruneReport, error) {
	report := BrowserPayloadPruneReport{DryRun: dryRun}
	browsersDir := NewStateLayout(stateRoot).BrowsersDir
	keep := filepath.Clean(strings.TrimSpace(browserPath))
	for _, family := range browserPayloadFamilies {
		familyDir := filepath.Join(browsersDir, family)
		versions, err := payloadVersionDirs(familyDir)
		if err != nil || len(versions) <= 1 {
			continue
		}
		superseded := supersededPayloadVersions(familyDir, versions, keep)
		for _, version := range versions {
			size, sizeErr := dirSize(version)
			if sizeErr != nil {
				continue
			}
			report.MatchedDirs++
			report.MatchedBytes += size
		}
		for _, version := range superseded {
			size, sizeErr := dirSize(version)
			if sizeErr != nil {
				continue
			}
			report.RemovedDirs++
			report.RemovedBytes += size
			report.RemovedPaths = append(report.RemovedPaths, version)
			if !dryRun {
				_ = os.RemoveAll(version)
			}
		}
		for _, version := range versions {
			if !containsString(superseded, version) {
				report.KeptPaths = append(report.KeptPaths, version)
			}
		}
	}
	return report, nil
}

// payloadVersionDirs lists the immediate version directories of one payload
// family. Symlinks are not directories here and are left alone.
func payloadVersionDirs(familyDir string) ([]string, error) {
	entries, err := os.ReadDir(familyDir)
	if err != nil {
		return nil, err
	}
	var versions []string
	for _, entry := range entries {
		if !entry.IsDir() {
			continue
		}
		versions = append(versions, filepath.Join(familyDir, entry.Name()))
	}
	return versions, nil
}

// supersededPayloadVersions decides what loses its consumer: every version
// directory that does not contain the configured browser. When the configured
// browser lives outside the family (or is unset), the newest version is the
// current one and the older ones are superseded.
func supersededPayloadVersions(familyDir string, versions []string, keep string) []string {
	inUse := ""
	if keep != "" && keep != "." && strings.HasPrefix(keep, familyDir+string(os.PathSeparator)) {
		for _, version := range versions {
			if keep == version || strings.HasPrefix(keep, version+string(os.PathSeparator)) {
				inUse = version
				break
			}
		}
	}
	if inUse == "" {
		inUse = newestDir(versions)
	}
	var superseded []string
	for _, version := range versions {
		if version != inUse {
			superseded = append(superseded, version)
		}
	}
	return superseded
}

func newestDir(paths []string) string {
	newest := ""
	var newestTime int64
	for _, path := range paths {
		info, err := os.Stat(path)
		if err != nil {
			continue
		}
		stamp := info.ModTime().UnixNano()
		if newest == "" || stamp > newestTime {
			newest, newestTime = path, stamp
		}
	}
	return newest
}

func dirSize(root string) (int64, error) {
	var total int64
	err := filepath.Walk(root, func(_ string, info os.FileInfo, err error) error {
		if err != nil {
			return err
		}
		if !info.IsDir() {
			total += info.Size()
		}
		return nil
	})
	return total, err
}

func containsString(values []string, want string) bool {
	for _, value := range values {
		if value == want {
			return true
		}
	}
	return false
}
