package transport

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"net/url"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/josepavese/needlex/internal/config"
	"github.com/josepavese/needlex/internal/platform"
	"github.com/josepavese/needlex/internal/rendering"
)

func writeSessionUsage(w io.Writer) {
	writeUsage(w, "needlex session login --profile DIR --url URL [--session PATH] [--browser PATH] [--profile-name Default] [--credentials-file PATH] [--render-cookie-origin ORIGIN]... [--config PATH]")
}

func (r Runner) runSession(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		writeSessionUsage(stderr)
		return 2
	}
	if args[0] != "login" {
		writeSessionUsage(stderr)
		return 2
	}
	return r.runSessionLogin(args[1:], stdout, stderr)
}

func (r Runner) runSessionLogin(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("session login", flag.ContinueOnError)
	fs.SetOutput(stderr)
	var profile, profileName, targetURL, sessionPath, browserPath, configPath, credentialsFile string
	var cookieOrigins headerValues
	fs.StringVar(&profile, "profile", "", "Chromium user-data directory to use for the login")
	fs.StringVar(&profileName, "profile-name", "Default", "profile directory inside the user-data directory")
	fs.StringVar(&targetURL, "url", "", "login URL to open in the browser")
	fs.StringVar(&sessionPath, "session", "", "session JSON file to write (default: NEEDLEX_SESSION)")
	fs.StringVar(&browserPath, "browser", "", "Chromium executable; --credentials-file permits headless, otherwise a non-headless browser is required")
	fs.StringVar(&credentialsFile, "credentials-file", "", "automate username/password login in headless Chromium; line 1 is the username, line 2 the password; MFA and passkey are not automated")
	fs.Var(&cookieOrigins, "render-cookie-origin", "with --credentials-file, visit this exact origin after login so its cookie is established; repeat for multiple sibling origins")
	fs.StringVar(&configPath, "config", "", "PAL config supplying render.browser_path when --browser is omitted")
	if err := fs.Parse(normalizeArgs(fs, args)); err != nil {
		return 2
	}
	if fs.NArg() != 0 || strings.TrimSpace(profile) == "" || strings.TrimSpace(targetURL) == "" {
		writeSessionUsage(stderr)
		return 2
	}
	if parsed, err := platform.SanitizeURL(targetURL); err != nil || parsed == "" {
		fmt.Fprintln(stderr, "session login: --url must be an absolute HTTP(S) URL")
		return 2
	}
	profileName = strings.TrimSpace(profileName)
	if profileName == "" || strings.ContainsAny(profileName, `/\`) || profileName == "." || profileName == ".." {
		fmt.Fprintln(stderr, "session login: --profile-name is invalid")
		return 2
	}
	profile, err := filepath.Abs(strings.TrimSpace(profile))
	if err != nil {
		return r.reportCLIError(stderr, "session", err, nil)
	}
	if err := os.MkdirAll(profile, 0o700); err != nil {
		return r.reportCLIError(stderr, "session", err, nil)
	}
	cfg, ok := r.loadConfigOrExit(configPath, stderr)
	if !ok {
		return 1
	}
	if strings.TrimSpace(browserPath) == "" {
		browserPath, err = platform.FindBrowserPath(cfg.Render.BrowserPath)
		if err != nil {
			return r.reportCLIError(stderr, "session", err, nil)
		}
	}

	output := config.SessionPath(strings.TrimSpace(sessionPath), cfg.SessionFile)
	if output == "" {
		fmt.Fprintln(stderr, "session login: --session or NEEDLEX_SESSION is required to save the reusable session")
		return 2
	}
	output, err = filepath.Abs(output)
	if err != nil {
		return r.reportCLIError(stderr, "session", err, nil)
	}
	if _, err := os.Stat(output); err == nil {
		fmt.Fprintf(stderr, "session login: refusing to overwrite existing session file %s; choose a new --session path\n", output)
		return 1
	} else if !errors.Is(err, os.ErrNotExist) {
		return r.reportCLIError(stderr, "session", err, nil)
	}
	ctx, cancel := context.WithTimeout(context.Background(), 24*time.Hour)
	defer cancel()
	automated := strings.TrimSpace(credentialsFile) != ""
	origins, err := normalizeLoginOrigins(cookieOrigins)
	if err != nil {
		fmt.Fprintf(stderr, "session login: %v\n", err)
		return r.reportCLIErrorCode(stderr, "session", err, map[string]any{"phase": "cookie_origins"}, 2)
	}
	if len(origins) > 0 && !automated {
		fmt.Fprintln(stderr, "session login: --render-cookie-origin requires --credentials-file because automated login owns the browser session")
		return 2
	}
	var loginResult rendering.LoginAutomationResult
	if automated {
		username, password, err := readLoginCredentials(credentialsFile)
		if err != nil {
			fmt.Fprintf(stderr, "session login: %v\n", err)
			return r.reportCLIErrorCode(stderr, "session", err, map[string]any{"phase": "credentials"}, 2)
		}
		process, err := platform.LaunchBrowserForLogin(ctx, browserPath, profile, profileName)
		if err != nil {
			return r.reportCLIError(stderr, "session", err, nil)
		}
		loginResult, err = rendering.AutomateLogin(ctx, rendering.LoginAutomationRequest{
			Endpoint: process.Endpoint(),
			URL:      targetURL,
			Username: username,
			Password: password,
			Origins:  origins,
		})
		// Browser.close is asynchronous. Wait for Chromium to finish so the
		// cookie database is flushed before the profile is imported; closing
		// early is a kill and loses the login cookie.
		if err == nil {
			for deadline := time.Now().Add(5 * time.Second); process.Alive() && time.Now().Before(deadline); {
				time.Sleep(100 * time.Millisecond)
			}
		}
		closeErr := process.Close()
		if err != nil {
			fmt.Fprintf(stderr, "session login: %v\n", err)
			return r.reportCLIError(stderr, "session", err, map[string]any{"phase": "automated_login"})
		}
		if closeErr != nil {
			fmt.Fprintf(stderr, "session login: browser close: %v\n", closeErr)
		}
		if loginResult.URL != "" {
			fmt.Fprintf(stdout, "Automated login completed: %s\n", sanitizedSessionLoginURL(loginResult.URL))
		}
	} else if err := platform.LaunchBrowserLogin(ctx, browserPath, profile, profileName, targetURL); err != nil {
		if errors.Is(err, platform.ErrBrowserLaunchFailed) {
			return r.reportCLIError(stderr, "session", err, nil)
		}
		// A browser window closed by the user normally exits non-zero; the
		// cookie import below is the useful result, so record but do not abort.
		fmt.Fprintf(stderr, "session login: browser exited: %v\n", err)
	}
	imported, err := platform.ImportBrowserCookies(platform.BrowserProfileConfig{Path: profile, Profile: profileName})
	if err != nil {
		return r.reportCLIError(stderr, "session", err, nil)
	}
	if len(imported.Cookies) == 0 {
		printImportNotes(stderr, imported.Notes)
		fmt.Fprintln(stderr, "session login: no cookies were imported; the provider may use session-only cookies that the headless browser discarded. Retry with --browser /path/to/google-chrome, or use guided login without --credentials-file")
		return 1
	}
	if len(origins) > 0 {
		if _, err := platform.NewSession(platform.SessionConfig{BrowserProfile: &platform.BrowserProfileConfig{Path: profile, Profile: profileName}, RenderCookieOrigins: origins}); err != nil {
			return r.reportCLIError(stderr, "session", err, map[string]any{"phase": "cookie_origins"})
		}
	}
	if err := writeBrowserProfileSession(output, profile, profileName, origins); err != nil {
		return r.reportCLIError(stderr, "session", err, nil)
	}
	fmt.Fprintf(stdout, "Session saved: %s\nBrowser profile: %s (profile %s)\nCookies imported: %d\n", output, profile, profileName, len(imported.Cookies))
	printImportNotes(stdout, imported.Notes)
	fmt.Fprintf(stdout, "Next: needlex read %s --session %s\n", sanitizedSessionLoginURL(targetURL), output)
	return 0
}

// readLoginCredentials reads exactly the two non-empty lines the automated
// login contract expects. The password is kept byte-for-byte after its line
// ending, so leading or trailing spaces are not silently changed.
func readLoginCredentials(path string) (string, string, error) {
	data, err := os.ReadFile(strings.TrimSpace(path))
	if err != nil {
		return "", "", fmt.Errorf("read credentials file: %w", err)
	}
	lines := strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n")
	if len(lines) < 2 {
		return "", "", errors.New("credentials file must contain username on line 1 and password on line 2")
	}
	for _, extra := range lines[2:] {
		if strings.TrimSpace(extra) != "" {
			return "", "", errors.New("credentials file must contain exactly two non-empty lines")
		}
	}
	username := strings.TrimSpace(lines[0])
	password := strings.TrimSuffix(lines[1], "\r")
	if username == "" || password == "" {
		return "", "", errors.New("credentials file must contain a non-empty username and password")
	}
	return username, password, nil
}

func writeBrowserProfileSession(path, profile, profileName string, origins []string) error {
	if err := os.MkdirAll(filepath.Dir(path), 0o700); err != nil {
		return err
	}
	payload := map[string]any{
		"browser_profile": map[string]any{"path": profile, "profile": profileName},
	}
	if len(origins) > 0 {
		payload["render_cookie_origins"] = origins
	}
	data, err := json.MarshalIndent(payload, "", "  ")
	if err != nil {
		return err
	}
	data = append(data, '\n')
	file, err := os.OpenFile(path, os.O_WRONLY|os.O_CREATE|os.O_EXCL, 0o600)
	if err != nil {
		return err
	}
	if _, err := file.Write(data); err != nil {
		file.Close() //nolint:errcheck
		return err
	}
	return file.Close()
}

func normalizeLoginOrigins(raw []string) ([]string, error) {
	if len(raw) > 16 {
		return nil, errors.New("at most 16 render cookie origins are allowed")
	}
	seen := map[string]struct{}{}
	out := make([]string, 0, len(raw))
	for _, value := range raw {
		parsed, err := url.Parse(strings.TrimSpace(value))
		if err != nil {
			return nil, fmt.Errorf("parse render cookie origin: %w", err)
		}
		if parsed.User != nil || parsed.RawQuery != "" || parsed.Fragment != "" || (parsed.Path != "" && parsed.Path != "/") || strings.Contains(parsed.Hostname(), "*") {
			return nil, errors.New("render cookie origin must contain only scheme, host and optional port, without wildcards")
		}
		origin := platform.Origin(parsed)
		if origin == "" {
			return nil, errors.New("render cookie origin must be an absolute http or https origin")
		}
		if _, ok := seen[origin]; ok {
			continue
		}
		seen[origin] = struct{}{}
		out = append(out, origin)
	}
	return out, nil
}

func printImportNotes(w io.Writer, notes []string) {
	for index, note := range notes {
		if index == 8 {
			fmt.Fprintf(w, "Warning: %d additional skipped-cookie notes omitted\n", len(notes)-index)
			return
		}
		fmt.Fprintf(w, "Warning: %s\n", note)
	}
}

func sanitizedSessionLoginURL(raw string) string {
	sanitized, err := platform.SanitizeURL(raw)
	if err != nil || sanitized == "" {
		return "<url>"
	}
	if parsed, err := url.Parse(sanitized); err == nil && parsed.Host != "" {
		return parsed.Scheme + "://" + parsed.Host + "/"
	}
	return sanitized
}
