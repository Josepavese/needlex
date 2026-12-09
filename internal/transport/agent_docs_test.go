package transport

import (
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"testing"
)

var markdownLinkPattern = regexp.MustCompile(`\[[^\]]+\]\(([^)]+)\)`)

func TestAgentDocsCoverEveryMCPTool(t *testing.T) {
	root := filepath.Join("..", "..")
	docs := map[string]string{
		"README.md":                             "",
		"skills/needlex-web-retrieval/SKILL.md": "",
		"docs/wiki/MCP-And-Tool-Calling.md":     "",
	}
	for path := range docs {
		data, err := os.ReadFile(filepath.Join(root, path))
		if err != nil {
			t.Fatalf("read %s: %v", path, err)
		}
		docs[path] = string(data)
	}
	for _, tool := range mcpTools() {
		for path, content := range docs {
			if !strings.Contains(content, "`"+tool.Name+"`") {
				t.Errorf("%s does not document MCP tool %q", path, tool.Name)
			}
		}
	}
}

func TestDocumentationRelativeLinksResolve(t *testing.T) {
	root := filepath.Join("..", "..")
	files := []string{
		filepath.Join(root, "README.md"),
		filepath.Join(root, "skills", "needlex-web-retrieval", "SKILL.md"),
	}
	wikiFiles, err := filepath.Glob(filepath.Join(root, "docs", "wiki", "*.md"))
	if err != nil {
		t.Fatalf("glob wiki docs: %v", err)
	}
	files = append(files, wikiFiles...)
	for _, file := range files {
		assertMarkdownLinks(t, file)
	}
}

func assertMarkdownLinks(t *testing.T, file string) {
	t.Helper()
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatalf("read %s: %v", file, err)
	}
	for _, match := range markdownLinkPattern.FindAllStringSubmatch(string(data), -1) {
		target := strings.TrimSpace(match[1])
		if target == "" || strings.HasPrefix(target, "http://") || strings.HasPrefix(target, "https://") || strings.HasPrefix(target, "mailto:") || strings.HasPrefix(target, "<") {
			continue
		}
		path, anchor, _ := strings.Cut(target, "#")
		targetFile := file
		if path != "" {
			targetFile = filepath.Join(filepath.Dir(file), path)
			if _, err := os.Stat(targetFile); err != nil {
				t.Errorf("%s: link %q does not resolve: %v", file, target, err)
				continue
			}
		}
		if anchor != "" && strings.HasSuffix(targetFile, ".md") {
			assertMarkdownAnchor(t, file, target, targetFile, anchor)
		}
	}
}

func assertMarkdownAnchor(t *testing.T, source, target, file, anchor string) {
	t.Helper()
	data, err := os.ReadFile(file)
	if err != nil {
		t.Fatalf("read %s: %v", file, err)
	}
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "#") {
			continue
		}
		heading := strings.TrimSpace(strings.TrimLeft(line, "#"))
		if markdownAnchor(heading) == anchor {
			return
		}
	}
	t.Errorf("%s: link %q points to missing anchor in %s", source, target, file)
}

func markdownAnchor(heading string) string {
	heading = strings.ToLower(heading)
	var b strings.Builder
	for _, r := range heading {
		switch {
		case r >= 'a' && r <= 'z', r >= '0' && r <= '9', r == '-':
			b.WriteRune(r)
		case r == ' ':
			b.WriteByte('-')
		}
	}
	return b.String()
}
