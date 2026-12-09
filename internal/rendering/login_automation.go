package rendering

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/coder/websocket"
)

const loginFormPoll = 250 * time.Millisecond

// LoginAutomationRequest performs the username/password step of a login in an
// already-running browser. The caller owns the browser profile and imports its
// cookies after this returns; credentials are never written to diagnostics.
type LoginAutomationRequest struct {
	Endpoint string
	URL      string
	Username string
	Password string
	// Origins are visited after login so their cookies are established in the
	// same persistent profile. They are seeded later by render_cookie_origins.
	Origins []string
	Timeout time.Duration
}

// LoginAutomationResult reports where the login landed without exposing page
// content or credentials.
type LoginAutomationResult struct {
	URL   string
	Title string
}

type loginFormState struct {
	Ready  bool   `json:"ready"`
	Error  string `json:"error"`
	HasBtn bool   `json:"hasButton"`
}

type loginWaitState struct {
	URL      string `json:"url"`
	Title    string `json:"title"`
	Password bool   `json:"password"`
	Error    bool   `json:"error"`
	MFA      bool   `json:"mfa"`
	Ready    bool   `json:"ready"`
}

const loginFormExpression = `(() => {
  const visible = (e) => !!(e && e.offsetParent !== null && !e.disabled && e.type !== 'hidden');
  const inputs = Array.from(document.querySelectorAll('input'));
  const user = inputs.find((e) => visible(e) && (
    e.type === 'email' ||
    e.autocomplete === 'username' ||
    /^(username|email|user)$/i.test(e.name || '') ||
    /^(username|email|user)$/i.test(e.id || '')
  ));
  const pass = inputs.find((e) => visible(e) && e.type === 'password');
  if (!user || !pass) return {ready: false};
  if (!user.form || !user.form.contains(pass)) return {ready: false, error: 'password field is outside the username form'};
  const form = user.form;
  const button = Array.from(form.querySelectorAll('button,input[type=submit]')).find((e) => visible(e) && (
    e.type === 'submit' || /accedi|sign in|log in|login|continua|continue/i.test((e.innerText || e.value || ''))
  ));
  window.__needlexLogin = {user: user, pass: pass, button: button || null, form: form};
  return {ready: true, hasButton: !!button};
})()`

const loginWaitExpression = `(() => {
  const password = Array.from(document.querySelectorAll('input[type=password]')).some((e) => e.offsetParent !== null);
  const body = document.body ? document.body.innerText.slice(0, 1500).toLowerCase() : '';
  const forgot = /password dimenticata|forgot password/.test(body);
  const error = /invalid credentials|incorrect password|credenziali non valide|password errata|autenticazione fallita|login failed|failed to log in/.test(body) && !forgot;
  const mfa = /one-time code|verification code|codice di verifica|autenticazione a due fattori|due passaggi|two-factor authentication|sign in with a passkey|use your passkey/.test(body);
  return {url: location.href, title: document.title, password: password, error: error, mfa: mfa, ready: document.readyState === 'complete'};
})()`

// AutomateLogin fills the first visible username/password form, submits it and
// waits for the login to leave the password step. It supports the ordinary
// username/password flow only; MFA, passkey and captcha challenges are reported
// as explicit errors rather than being mistaken for success.
func AutomateLogin(ctx context.Context, req LoginAutomationRequest) (LoginAutomationResult, error) {
	if strings.TrimSpace(req.Endpoint) == "" || strings.TrimSpace(req.URL) == "" {
		return LoginAutomationResult{}, errors.New("login automation requires a browser endpoint and target URL")
	}
	if req.Username == "" || req.Password == "" {
		return LoginAutomationResult{}, errors.New("login automation requires a username and password")
	}
	if req.Timeout <= 0 {
		req.Timeout = 45 * time.Second
	}
	ctx, cancel := context.WithTimeout(ctx, req.Timeout)
	defer cancel()
	conn, _, err := websocket.Dial(ctx, req.Endpoint, nil)
	if err != nil {
		return LoginAutomationResult{}, fmt.Errorf("connect login browser: %w", err)
	}
	defer conn.CloseNow() //nolint:errcheck
	conn.SetReadLimit(4 << 20)
	cdp := &cdpClient{conn: conn}
	sessionID, err := createLoginTarget(ctx, cdp, req.URL)
	if err != nil {
		return LoginAutomationResult{}, err
	}
	for _, method := range []string{"Page.enable", "Runtime.enable"} {
		if _, err := cdp.command(ctx, sessionID, method, map[string]any{}); err != nil {
			return LoginAutomationResult{}, fmt.Errorf("prepare login page: %w", err)
		}
	}
	if err := waitForLoginForm(ctx, cdp, sessionID); err != nil {
		return LoginAutomationResult{}, err
	}
	if _, err := cdp.evaluate(ctx, sessionID, `(() => { const l = window.__needlexLogin; l.user.focus(); l.user.select(); return true; })()`, false); err != nil {
		return LoginAutomationResult{}, fmt.Errorf("focus login username: %w", err)
	}
	if _, err := cdp.command(ctx, sessionID, "Input.insertText", map[string]any{"text": req.Username}); err != nil {
		return LoginAutomationResult{}, fmt.Errorf("fill login username: %w", err)
	}
	if _, err := cdp.evaluate(ctx, sessionID, `(() => { const l = window.__needlexLogin; l.pass.focus(); l.pass.select(); return true; })()`, false); err != nil {
		return LoginAutomationResult{}, fmt.Errorf("focus login password: %w", err)
	}
	if _, err := cdp.command(ctx, sessionID, "Input.insertText", map[string]any{"text": req.Password}); err != nil {
		return LoginAutomationResult{}, fmt.Errorf("fill login password: %w", err)
	}
	if _, err := cdp.evaluate(ctx, sessionID, `(() => { const l = window.__needlexLogin; if (l.button) { l.button.click(); } else { l.form.requestSubmit(); } return true; })()`, false); err != nil {
		return LoginAutomationResult{}, fmt.Errorf("submit login form: %w", err)
	}
	result, err := waitForLoginCompletion(ctx, cdp, sessionID)
	if err != nil {
		return LoginAutomationResult{}, err
	}
	for _, origin := range req.Origins {
		if _, err := cdp.command(ctx, sessionID, "Page.navigate", map[string]any{"url": origin}); err != nil {
			return LoginAutomationResult{}, fmt.Errorf("visit cookie origin %s: %w", origin, err)
		}
		if err := waitForPageReady(ctx, cdp, sessionID); err != nil {
			return LoginAutomationResult{}, fmt.Errorf("wait for cookie origin %s: %w", origin, err)
		}
	}
	// Ask Chromium to shut down cleanly so it flushes the cookie database
	// before the profile is imported. A hard process kill can lose the cookie
	// that was just set in memory.
	_ = cdp.send(ctx, "", "Browser.close", map[string]any{})
	return result, nil
}

func createLoginTarget(ctx context.Context, cdp *cdpClient, targetURL string) (string, error) {
	created, err := cdp.command(ctx, "", "Target.createTarget", map[string]any{"url": targetURL})
	if err != nil {
		return "", fmt.Errorf("open login page: %w", err)
	}
	var target struct {
		TargetID string `json:"targetId"`
	}
	if err := json.Unmarshal(created, &target); err != nil || target.TargetID == "" {
		return "", errors.New("login browser did not create a page")
	}
	attached, err := cdp.command(ctx, "", "Target.attachToTarget", map[string]any{"targetId": target.TargetID, "flatten": true})
	if err != nil {
		return "", fmt.Errorf("attach login page: %w", err)
	}
	var session struct {
		SessionID string `json:"sessionId"`
	}
	if err := json.Unmarshal(attached, &session); err != nil || session.SessionID == "" {
		return "", errors.New("login browser did not attach a page")
	}
	return session.SessionID, nil
}

func waitForLoginForm(ctx context.Context, cdp *cdpClient, sessionID string) error {
	var lastError string
	for {
		raw, err := cdp.evaluate(ctx, sessionID, loginFormExpression, false)
		if err == nil && len(raw) > 0 {
			var state loginFormState
			if json.Unmarshal(raw, &state) == nil {
				if state.Ready {
					return nil
				}
				if state.Error != "" {
					lastError = state.Error
				}
			}
		}
		select {
		case <-ctx.Done():
			if lastError != "" {
				return fmt.Errorf("login form: %s", lastError)
			}
			return errors.New("login form with username and password did not appear before timeout; complete MFA, passkey or captcha interactively with session login without --credentials-file")
		case <-time.After(loginFormPoll):
		}
	}
}

func waitForLoginCompletion(ctx context.Context, cdp *cdpClient, sessionID string) (LoginAutomationResult, error) {
	stable := 0
	for {
		raw, err := cdp.evaluate(ctx, sessionID, loginWaitExpression, false)
		if err == nil && len(raw) > 0 {
			var state loginWaitState
			if json.Unmarshal(raw, &state) == nil {
				if state.Error {
					return LoginAutomationResult{}, errors.New("login was rejected; verify the credentials or complete the provider challenge interactively")
				}
				if state.MFA && !state.Password {
					return LoginAutomationResult{}, errors.New("login requires MFA, passkey or captcha; use session login without --credentials-file once")
				}
				if !state.Password && state.Ready {
					stable++
					if stable >= 2 {
						return LoginAutomationResult{URL: state.URL, Title: state.Title}, nil
					}
				} else {
					stable = 0
				}
			}
		}
		select {
		case <-ctx.Done():
			return LoginAutomationResult{}, errors.New("login did not complete before timeout; the provider may require MFA, passkey or captcha")
		case <-time.After(loginFormPoll):
		}
	}
}

func waitForPageReady(ctx context.Context, cdp *cdpClient, sessionID string) error {
	stable := 0
	for {
		raw, err := cdp.evaluate(ctx, sessionID, `({ready: document.readyState === 'complete', url: location.href})`, false)
		if err == nil {
			var state struct {
				Ready bool   `json:"ready"`
				URL   string `json:"url"`
			}
			if json.Unmarshal(raw, &state) == nil && state.Ready {
				stable++
				if stable >= 2 {
					return nil
				}
			} else {
				stable = 0
			}
		}
		select {
		case <-ctx.Done():
			return ctx.Err()
		case <-time.After(loginFormPoll):
		}
	}
}
