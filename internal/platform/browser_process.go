package platform

import (
	"context"
	"errors"
	"fmt"
	"net/url"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

const (
	browserDiagnosticBytes = 500
	browserStartupPoll     = 100 * time.Millisecond
	browserShutdownGrace   = time.Second
	cdpLoopbackHost        = "127.0.0.1"
	devToolsAnnouncement   = "DevTools listening on "
)

type browserOutput struct {
	mu            sync.Mutex
	limit         int
	data          []byte
	watchEndpoint bool
	pending       []byte
	endpoint      string
}

func (b *browserOutput) Write(data []byte) (int, error) {
	b.mu.Lock()
	defer b.mu.Unlock()
	b.data = append(b.data, data[:min(len(data), max(0, b.limit-len(b.data)))]...)
	if b.watchEndpoint && b.endpoint == "" {
		for _, c := range data {
			if c == '\n' {
				if value, ok := strings.CutPrefix(strings.TrimSpace(string(b.pending)), devToolsAnnouncement); ok {
					if u, err := url.Parse(value); err == nil && u.Scheme == "ws" && u.Hostname() == cdpLoopbackHost && strings.HasPrefix(u.Path, "/devtools/browser/") {
						if port, err := strconv.ParseUint(u.Port(), 10, 16); err == nil && port != 0 {
							b.endpoint = value
						}
					}
				}
				b.pending = b.pending[:0]
			} else if len(b.pending) < b.limit {
				b.pending = append(b.pending, c)
			}
		}
	}
	return len(data), nil
}

func (b *browserOutput) browserEndpoint() string {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.endpoint
}

func (b *browserOutput) bytes() []byte {
	b.mu.Lock()
	defer b.mu.Unlock()
	return append([]byte(nil), b.data...)
}

type browserProcess struct {
	cmd        *exec.Cmd
	endpoint   string
	done       chan struct{}
	cleanupErr error
	waitErr    error
	once       sync.Once
}

func (p *browserProcess) Endpoint() string { return p.endpoint }
func (p *browserProcess) Alive() bool {
	select {
	case <-p.done:
		return false
	default:
		return true
	}
}

func (p *browserProcess) Close() error {
	p.once.Do(func() { _ = killBrowserProcess(p.cmd) })
	<-p.done
	return p.cleanupErr
}

func browserArgs(path, profile, proxyURL string) []string {
	return browserArgsWithTLS(path, profile, proxyURL, false)
}

func browserArgsWithTLS(path, profile, proxyURL string, insecureTLS bool) []string {
	args := []string{}
	if !IsHeadlessShell(path) {
		args = append(args, "--headless=new")
	}
	args = append(args, "--no-sandbox", "--disable-gpu", "--no-first-run",
		"--no-default-browser-check", "--disable-dev-shm-usage",
		"--disable-background-networking", "--disable-sync", "--hide-scrollbars",
		"--mute-audio", "--user-data-dir="+profile)
	if insecureTLS {
		args = append(args, "--ignore-certificate-errors")
	}
	return append(browserProxyArgs(proxyURL), args...)
}

// browserProxyArgs routes every browser request, including autonomous fetches,
// SSE and WebSocket traffic, through the loopback policy proxy. <-loopback>
// removes Chromium's implicit loopback bypass so no destination escapes it.
func browserProxyArgs(proxyURL string) []string {
	if strings.TrimSpace(proxyURL) == "" {
		return nil
	}
	return []string{
		"--proxy-server=" + proxyURL,
		"--proxy-bypass-list=<-loopback>",
		"--disable-quic",
		"--force-webrtc-ip-handling-policy=disable_non_proxied_udp",
	}
}

// LaunchBrowserLogin opens an interactive browser for a human login. It is
// deliberately not used by automated rendering: the caller keeps the profile,
// the user enters credentials, and Needle-X only imports the resulting cookies.
// --password-store=basic keeps Chromium's Linux cookie encryption on the
// legacy v10/v11 key that the profile importer can read.
var ErrBrowserLaunchFailed = errors.New("browser launch failed")

func LaunchBrowserLogin(ctx context.Context, path, profile, profileName, targetURL string) error {
	path, err := FindBrowserPath(path)
	if err != nil {
		return fmt.Errorf("%w: %w", ErrBrowserLaunchFailed, err)
	}
	if IsHeadlessShell(path) {
		return fmt.Errorf("%w: guided login requires a non-headless Chromium browser", ErrBrowserLaunchFailed)
	}
	if _, err := os.Lstat(filepath.Join(profile, "SingletonLock")); err == nil {
		return fmt.Errorf("%w: browser profile is already in use; close the browser or remove %s if the lock is stale", ErrBrowserLaunchFailed, filepath.Join(profile, "SingletonLock"))
	}
	cmd := exec.CommandContext(ctx, path,
		"--user-data-dir="+profile,
		"--profile-directory="+profileName,
		"--password-store=basic",
		"--no-first-run",
		"--no-default-browser-check",
		"--new-window",
		targetURL,
	)
	cmd.Stdin = os.Stdin
	cmd.Stdout = os.Stdout
	cmd.Stderr = os.Stderr
	if err := cmd.Start(); err != nil {
		return fmt.Errorf("%w: %w", ErrBrowserLaunchFailed, err)
	}
	return cmd.Wait()
}

func launchBrowser(ctx context.Context, path, proxyURL string) (BrowserProcess, error) {
	return launchBrowserWithTLS(ctx, path, proxyURL, false)
}

func launchBrowserWithTLS(ctx context.Context, path, proxyURL string, insecureTLS bool) (BrowserProcess, error) {
	path, err := FindBrowserPath(path)
	if err != nil {
		return nil, err
	}
	profile, err := os.MkdirTemp("", "needlex-render-cdp-*")
	if err != nil {
		return nil, fmt.Errorf("create render profile: %w", err)
	}
	return launchBrowserAtProfile(ctx, path, profile, proxyURL, insecureTLS, nil, true)
}

// LaunchBrowserForLogin starts a headless browser with a persistent profile so
// the caller can complete an automated login through CDP and import the
// resulting cookies. It never removes the profile: that profile is the login
// artifact, not disposable render state.
func LaunchBrowserForLogin(ctx context.Context, path, profile, profileName string) (BrowserProcess, error) {
	path, err := FindBrowserPath(path)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrBrowserLaunchFailed, err)
	}
	profile, err = filepath.Abs(strings.TrimSpace(profile))
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrBrowserLaunchFailed, err)
	}
	if err := os.MkdirAll(profile, 0o700); err != nil {
		return nil, fmt.Errorf("%w: %w", ErrBrowserLaunchFailed, err)
	}
	if _, err := os.Lstat(filepath.Join(profile, "SingletonLock")); err == nil {
		return nil, fmt.Errorf("%w: browser profile is already in use; close the browser or remove %s if the lock is stale", ErrBrowserLaunchFailed, filepath.Join(profile, "SingletonLock"))
	}
	extra := []string{"--password-store=basic", "--profile-directory=" + profileName}
	p, err := launchBrowserAtProfile(ctx, path, profile, "", false, extra, false)
	if err != nil {
		return nil, fmt.Errorf("%w: %w", ErrBrowserLaunchFailed, err)
	}
	return p, nil
}

func launchBrowserAtProfile(ctx context.Context, path, profile, proxyURL string, insecureTLS bool, extra []string, cleanupProfile bool) (BrowserProcess, error) {
	args := append(browserArgsWithTLS(path, profile, proxyURL, insecureTLS), extra...)
	args = append(args, "--remote-debugging-port=0", "--remote-debugging-address="+cdpLoopbackHost, "about:blank")
	cmd := exec.Command(path, args...)
	cleanup, err := prepareBrowserProcess(cmd)
	if err != nil {
		if cleanupProfile {
			err = errors.Join(err, os.RemoveAll(profile))
		}
		return nil, err
	}
	cleanupState := func() error {
		if cleanupProfile {
			return errors.Join(os.RemoveAll(profile), cleanup())
		}
		return cleanup()
	}
	cmd.WaitDelay = browserShutdownGrace
	stderr := &browserOutput{limit: browserDiagnosticBytes, watchEndpoint: true}
	cmd.Stderr = stderr
	if err := cmd.Start(); err != nil {
		err = errors.Join(fmt.Errorf("start renderer %s: %w", filepath.Base(path), err), cleanupState())
		return nil, err
	}
	p := &browserProcess{cmd: cmd, done: make(chan struct{})}
	go func() {
		p.waitErr = cmd.Wait()
		_ = killBrowserProcess(cmd)
		p.cleanupErr = cleanupState()
		close(p.done)
	}()
	tick := time.NewTicker(browserStartupPoll)
	defer tick.Stop()
	for {
		if endpoint := stderr.browserEndpoint(); endpoint != "" {
			p.endpoint = endpoint
			return p, nil
		}
		select {
		case <-ctx.Done():
			return nil, errors.Join(fmt.Errorf("renderer %s startup: %w: %s", filepath.Base(path), ctx.Err(), strings.TrimSpace(string(stderr.bytes()))), p.Close())
		case <-p.done:
			cause := p.waitErr
			if cause == nil {
				cause = errors.New("browser exited without a CDP endpoint")
			}
			return nil, fmt.Errorf("renderer stopped before CDP was ready: %s: %w", strings.TrimSpace(string(stderr.bytes())), cause)
		case <-tick.C:
		}
	}
}

// BrowserDOMRequest is the degraded dump-DOM transport, not a second CDP path.
type BrowserDOMRequest struct {
	Path, URL, UserAgent, ProxyURL string
	MaxBytes                       int64
	VirtualTime                    time.Duration
	InsecureTLS                    bool
}

func captureBrowserDOM(ctx context.Context, req BrowserDOMRequest) (data []byte, err error) {
	profile, err := os.MkdirTemp("", "needlex-render-*")
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, os.RemoveAll(profile)) }()
	args := append(browserArgsWithTLS(req.Path, profile, req.ProxyURL, req.InsecureTLS),
		"--virtual-time-budget="+strconv.FormatInt(req.VirtualTime.Milliseconds(), 10), "--dump-dom")
	if req.UserAgent != "" {
		args = append(args, "--user-agent="+req.UserAgent)
	}
	cmd := exec.CommandContext(ctx, req.Path, append(args, req.URL)...)
	cmd.Cancel = func() error { return killBrowserProcess(cmd) }
	cleanup, err := prepareBrowserProcess(cmd)
	if err != nil {
		return nil, err
	}
	defer func() { err = errors.Join(err, cleanup()) }()
	cmd.WaitDelay = browserShutdownGrace
	stdout := &browserOutput{limit: int(req.MaxBytes) + 1}
	stderr := &browserOutput{limit: browserDiagnosticBytes}
	cmd.Stdout, cmd.Stderr = stdout, stderr
	err = cmd.Run()
	if cmd.Process != nil {
		_ = killBrowserProcess(cmd)
	}
	if err != nil {
		return nil, fmt.Errorf("renderer failed: %s: %w", strings.TrimSpace(string(stderr.bytes())), err)
	}
	return stdout.bytes(), nil
}

func FindBrowserPath(configured string) (string, error) {
	if strings.TrimSpace(configured) != "" {
		if _, err := os.Stat(strings.TrimSpace(configured)); err != nil {
			return "", fmt.Errorf("configured browser path unavailable: %w", err)
		}
		return strings.TrimSpace(configured), nil
	}
	for _, name := range []string{"chrome-headless-shell", "chromium", "chromium-browser", "google-chrome", "google-chrome-stable", "chrome", "msedge"} {
		if path, err := exec.LookPath(name); err == nil {
			return path, nil
		}
	}
	return "", errors.New("no Chrome/Chromium executable found for JS rendering")
}

func IsHeadlessShell(path string) bool {
	base := strings.ToLower(filepath.Base(path))
	return strings.Contains(base, "chrome-headless-shell") || base == "headless_shell"
}
