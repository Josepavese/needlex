package store

import (
	"os"
	"strings"
	"testing"
	"time"
)

func TestExploreSessionRoundTrip(t *testing.T) {
	root := t.TempDir()
	store := NewExploreStore(root)
	saved, err := store.Save(ExploreSession{
		URL:   "https://example.com/docs",
		Title: "Docs",
		Elements: []ExploreElement{
			{Ref: "e1", Key: "abc12345", Kind: "link", Name: "Guide", Href: "/guide"},
			{Ref: "e2", Kind: "input", Name: "Search"},
		},
		Steps: []ExploreStep{{At: time.Now().UTC(), Action: "click", Ref: "e1", Navigated: true}},
	})
	if err != nil {
		t.Fatalf("save: %v", err)
	}
	if !exploreIDPattern.MatchString(saved.ID) {
		t.Fatalf("unexpected session id %q", saved.ID)
	}
	path := store.dir() + "/" + saved.ID + ".json"
	info, err := os.Stat(path)
	if err != nil {
		t.Fatalf("stat: %v", err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("session permissions = %o, want 600", info.Mode().Perm())
	}
	loaded, err := store.Load(saved.ID)
	if err != nil {
		t.Fatalf("load: %v", err)
	}
	if loaded.URL != "https://example.com/docs" || loaded.Title != "Docs" {
		t.Fatalf("loaded session = %+v", loaded)
	}
	if len(loaded.Elements) != 2 || loaded.Elements[0].Key != "abc12345" {
		t.Fatalf("loaded elements = %+v", loaded.Elements)
	}
	if len(loaded.Steps) != 1 || !loaded.Steps[0].Navigated {
		t.Fatalf("loaded steps = %+v", loaded.Steps)
	}
}

func TestExploreSessionRejectsUnsupportedSchema(t *testing.T) {
	root := t.TempDir()
	store := NewExploreStore(root)
	if err := os.MkdirAll(store.dir(), 0o700); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(store.dir()+"/exp_old0001.json", []byte(`{"schema":"needlex.explore.v0","id":"exp_old0001"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	_, err := store.Load("exp_old0001")
	if err == nil || !strings.Contains(err.Error(), "start a new session") {
		t.Fatalf("load error = %v, want schema refusal", err)
	}
}

func TestExploreSessionRejectsUnsafeID(t *testing.T) {
	store := NewExploreStore(t.TempDir())
	for _, id := range []string{"", "../escape", "exp_ok/../../x", "EXP_UPPER"} {
		if _, err := store.Load(id); err == nil {
			t.Fatalf("Load(%q) accepted an unsafe id", id)
		}
	}
}

func TestExploreStorePrunesRetiredSessions(t *testing.T) {
	root := t.TempDir()
	store := NewExploreStore(root)
	now := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	store.now = func() time.Time { return now }
	if err := os.MkdirAll(store.dir(), 0o700); err != nil {
		t.Fatal(err)
	}
	oldPath := store.dir() + "/exp_old0001.json"
	if err := os.WriteFile(oldPath, []byte(`{"schema":"needlex.explore.v1"}`), 0o600); err != nil {
		t.Fatal(err)
	}
	stale := now.Add(-exploreSessionTTL - time.Hour)
	if err := os.Chtimes(oldPath, stale, stale); err != nil {
		t.Fatal(err)
	}
	if _, err := store.Save(ExploreSession{URL: "https://example.com"}); err != nil {
		t.Fatalf("save: %v", err)
	}
	if _, err := os.Stat(oldPath); !os.IsNotExist(err) {
		t.Fatalf("expired session still present: %v", err)
	}
}

func TestExploreSessionExpiresOnLoad(t *testing.T) {
	root := t.TempDir()
	store := NewExploreStore(root)
	now := time.Date(2026, 12, 9, 12, 0, 0, 0, time.UTC)
	store.now = func() time.Time { return now }
	saved, err := store.Save(ExploreSession{URL: "https://example.com"})
	if err != nil {
		t.Fatalf("save: %v", err)
	}
	store.now = func() time.Time { return now.Add(exploreSessionTTL + time.Minute) }
	if _, err := store.Load(saved.ID); err == nil {
		t.Fatal("expired session loaded")
	}
	if _, err := os.Stat(store.dir() + "/" + saved.ID + ".json"); !os.IsNotExist(err) {
		t.Fatalf("expired session file still present: %v", err)
	}
}
