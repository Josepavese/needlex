package transport

import (
	"bytes"
	"database/sql"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/josepavese/needlex/internal/config"
	"github.com/josepavese/needlex/internal/platform"

	_ "modernc.org/sqlite"
)

func TestSessionLoginWritesReusableBrowserProfile(t *testing.T) {
	profile := t.TempDir()
	profileDir := filepath.Join(profile, "Default")
	if err := os.MkdirAll(profileDir, 0o700); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", filepath.Join(profileDir, "Cookies"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`CREATE TABLE cookies (host_key TEXT, name TEXT, value TEXT, encrypted_value BLOB, path TEXT, expires_utc INTEGER, is_secure INTEGER, is_httponly INTEGER, samesite INTEGER)`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO cookies VALUES ('.example.com','sid','login-cookie','','/',0,1,1,1)`); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "session.json")
	runner := Runner{loadConfig: config.Load, storeRoot: t.TempDir()}
	var stdout, stderr bytes.Buffer
	code := runner.Run([]string{
		"session", "login",
		"--profile", profile,
		"--url", "https://example.com/private",
		"--browser", "/bin/true",
		"--session", out,
	}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("login failed: %d stdout=%q stderr=%q", code, stdout.String(), stderr.String())
	}
	info, err := os.Stat(out)
	if err != nil {
		t.Fatal(err)
	}
	if info.Mode().Perm() != 0o600 {
		t.Fatalf("session mode=%o", info.Mode().Perm())
	}
	data, err := os.ReadFile(out)
	if err != nil {
		t.Fatal(err)
	}
	var payload struct {
		BrowserProfile struct {
			Path    string `json:"path"`
			Profile string `json:"profile"`
		} `json:"browser_profile"`
	}
	if err := json.Unmarshal(data, &payload); err != nil {
		t.Fatal(err)
	}
	if payload.BrowserProfile.Path != profile || payload.BrowserProfile.Profile != "Default" {
		t.Fatalf("profile=%+v", payload.BrowserProfile)
	}
	loaded, err := config.LoadSession(out)
	if err != nil {
		t.Fatal(err)
	}
	if loaded.BrowserProfile == nil {
		t.Fatalf("loaded session lost browser profile: %+v", loaded)
	}
	session, err := platform.NewSession(loaded)
	if err != nil {
		t.Fatal(err)
	}
	if len(session.BrowserCookies("https://example.com/")) == 0 {
		t.Fatal("loaded session did not import profile cookies")
	}
	if stdout.String() == "" {
		t.Fatal("expected login summary")
	}
}

func TestSessionLoginFailedBrowserLaunchDoesNotWriteSession(t *testing.T) {
	profile := t.TempDir()
	profileDir := filepath.Join(profile, "Default")
	if err := os.MkdirAll(profileDir, 0o700); err != nil {
		t.Fatal(err)
	}
	db, err := sql.Open("sqlite", filepath.Join(profileDir, "Cookies"))
	if err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`CREATE TABLE cookies (host_key TEXT, name TEXT, value TEXT, encrypted_value BLOB, path TEXT, expires_utc INTEGER, is_secure INTEGER, is_httponly INTEGER, samesite INTEGER)`); err != nil {
		t.Fatal(err)
	}
	if _, err := db.Exec(`INSERT INTO cookies VALUES ('.example.com','sid','login-cookie','','/',0,1,1,1)`); err != nil {
		t.Fatal(err)
	}
	if err := db.Close(); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "session.json")
	runner := Runner{loadConfig: config.Load, storeRoot: t.TempDir()}
	var stdout, stderr bytes.Buffer
	code := runner.Run([]string{
		"session", "login",
		"--profile", profile,
		"--url", "https://example.com/",
		"--browser", filepath.Join(t.TempDir(), "missing-browser"),
		"--session", out,
	}, &stdout, &stderr)
	if code == 0 {
		t.Fatalf("login unexpectedly succeeded: stdout=%q", stdout.String())
	}
	if _, err := os.Stat(out); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("session file written after failed launch: %v", err)
	}
}

func TestReadLoginCredentialsRequiresTwoLines(t *testing.T) {
	path := filepath.Join(t.TempDir(), "credentials.txt")
	cases := []struct {
		name    string
		content string
		wantErr bool
	}{
		{name: "valid", content: "alice\ncorrect horse\n"},
		{name: "blank lines", content: "\n", wantErr: true},
		{name: "extra line", content: "alice\npassword\nextra\n", wantErr: true},
		{name: "empty password", content: "alice\n\n", wantErr: true},
	}
	for _, tc := range cases {
		t.Run(tc.name, func(t *testing.T) {
			if err := os.WriteFile(path, []byte(tc.content), 0o600); err != nil {
				t.Fatal(err)
			}
			username, password, err := readLoginCredentials(path)
			if tc.wantErr {
				if err == nil {
					t.Fatalf("expected error for %q", tc.content)
				}
				return
			}
			if err != nil || username != "alice" || password != "correct horse" {
				t.Fatalf("valid credentials were not parsed (err=%v, username_ok=%t, password_ok=%t)", err, username == "alice", password == "correct horse")
			}
		})
	}
}

func TestNormalizeLoginOriginsRules(t *testing.T) {
	origins, err := normalizeLoginOrigins([]string{"https://Hub.Example.com:443/", "https://hub.example.com"})
	if err != nil || len(origins) != 1 || origins[0] != "https://hub.example.com" {
		t.Fatalf("origins=%v err=%v", origins, err)
	}
	for _, raw := range []string{"https://hub.example.com/path", "https://user@hub.example.com", "https://hub.example.com?x=1", "ftp://hub.example.com", "https://*.example.com"} {
		if _, err := normalizeLoginOrigins([]string{raw}); err == nil {
			t.Fatalf("accepted invalid origin %q", raw)
		}
	}
}

func TestSessionLoginAutomatesUsernamePassword(t *testing.T) {
	browserPath, err := platform.FindBrowserPath("")
	if err != nil {
		t.Skipf("no Chromium available: %v", err)
	}
	const form = `<html><title>Login test</title><form method="post" action="/login">
<label>Username <input id="username" name="username" autocomplete="username"></label>
<label>Password <input id="password" name="password" type="password" autocomplete="current-password"></label>
<button id="submit_button" type="submit">Accedi</button></form></html>`
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/dashboard" {
			fmt.Fprint(w, `<html><title>Dashboard test</title><p>logged in</p></html>`)
			return
		}
		fmt.Fprint(w, form)
	})
	mux.HandleFunc("/login", func(w http.ResponseWriter, r *http.Request) {
		_ = r.ParseForm()
		if r.PostForm.Get("username") != "alice" || r.PostForm.Get("password") != "correct horse" {
			w.WriteHeader(http.StatusUnauthorized)
			fmt.Fprint(w, form+`<p>Credenziali non valide</p>`)
			return
		}
		http.SetCookie(w, &http.Cookie{Name: "sid", Value: "logged-in", Path: "/", HttpOnly: true})
		http.Redirect(w, r, "/dashboard", http.StatusSeeOther)
	})
	server := httptest.NewServer(mux)
	defer server.Close()
	credentials := filepath.Join(t.TempDir(), "credentials.txt")
	if err := os.WriteFile(credentials, []byte("alice\ncorrect horse\n"), 0o600); err != nil {
		t.Fatal(err)
	}
	out := filepath.Join(t.TempDir(), "session.json")
	runner := Runner{loadConfig: config.Load, storeRoot: t.TempDir()}
	var stdout, stderr bytes.Buffer
	code := runner.Run([]string{
		"session", "login",
		"--profile", t.TempDir(),
		"--url", server.URL + "/",
		"--browser", browserPath,
		"--session", out,
		"--credentials-file", credentials,
	}, &stdout, &stderr)
	if code != 0 {
		t.Fatalf("automated login failed: code=%d stderr=%q", code, stderr.String())
	}
	if !strings.Contains(stdout.String(), "Session saved") {
		t.Fatalf("stdout=%q", stdout.String())
	}
	loaded, err := config.LoadSession(out)
	if err != nil {
		t.Fatal(err)
	}
	session, err := platform.NewSession(loaded)
	if err != nil {
		t.Fatal(err)
	}
	if len(session.BrowserCookies(server.URL+"/dashboard")) == 0 {
		t.Fatal("automated login did not import the authenticated cookie")
	}
}
