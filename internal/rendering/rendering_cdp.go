package rendering

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/coder/websocket"
	"github.com/josepavese/needlex/internal/platform"
)

func (r chromiumRenderer) renderWithCDP(ctx context.Context, req Request) (page Page, err error) {
	browserPath, err := platform.FindBrowserPath(r.cfg.BrowserPath)
	if err != nil {
		return Page{}, err
	}
	started := time.Now()
	lease, err := r.browser.Acquire(ctx, browserPath)
	if err != nil {
		return Page{}, err
	}
	healthy := false
	defer func() {
		// Cleanup failure after a successful capture is a warning, not a reason to
		// discard the captured page.
		if releaseErr := lease.Release(healthy); err != nil {
			err = errors.Join(err, releaseErr)
		}
	}()
	conn, _, err := websocket.Dial(ctx, lease.Endpoint(), nil)
	if err != nil {
		return Page{}, fmt.Errorf("connect renderer cdp: %w", err)
	}
	conn.SetReadLimit(req.NetworkMaxBytes + cdpEnvelopeHeadroomBytes)
	defer conn.CloseNow() //nolint:errcheck
	collector := newNetworkCollector(req.URL, req.NetworkMaxBytes, req.NetworkResourceMaxBytes, req.NetworkMaxResources, req.NetworkMaxMessages)
	cdp := &cdpClient{conn: conn}
	interceptor := &fetchInterceptor{cdp: cdp, ctx: ctx, targetURL: req.URL, session: req.Session}
	cdp.onEvent = func(msg cdpMessage) {
		collector.handleEvent(msg)
		interceptor.handleEvent(msg)
	}
	contextResult, err := cdp.command(ctx, "", "Target.createBrowserContext", map[string]any{"disposeOnDetach": true})
	if err != nil {
		return Page{}, err
	}
	var isolated struct {
		BrowserContextID string `json:"browserContextId"`
	}
	if err := json.Unmarshal(contextResult, &isolated); err != nil || isolated.BrowserContextID == "" {
		return Page{}, errors.New("renderer did not create an isolated browser context")
	}
	defer func() {
		cleanup, cancel := context.WithTimeout(context.Background(), browserContextCleanupTimeout)
		defer cancel()
		if _, cleanupErr := cdp.command(cleanup, "", "Target.disposeBrowserContext", map[string]any{"browserContextId": isolated.BrowserContextID}); cleanupErr != nil {
			healthy = false
			err = errors.Join(err, cleanupErr)
		}
	}()
	createResult, err := cdp.command(ctx, "", "Target.createTarget", map[string]any{"url": "about:blank", "browserContextId": isolated.BrowserContextID})
	if err != nil {
		return Page{}, err
	}
	var created struct {
		TargetID string `json:"targetId"`
	}
	if err := json.Unmarshal(createResult, &created); err != nil || strings.TrimSpace(created.TargetID) == "" {
		return Page{}, fmt.Errorf("parse cdp target id: %w", err)
	}
	attachResult, err := cdp.command(ctx, "", "Target.attachToTarget", map[string]any{"targetId": created.TargetID, "flatten": true})
	if err != nil {
		return Page{}, err
	}
	var attached struct {
		SessionID string `json:"sessionId"`
	}
	if err := json.Unmarshal(attachResult, &attached); err != nil || strings.TrimSpace(attached.SessionID) == "" {
		return Page{}, fmt.Errorf("parse cdp session id: %w", err)
	}
	sessionID := attached.SessionID

	_, _ = cdp.command(ctx, sessionID, "Network.enable", map[string]any{
		"maxTotalBufferSize":    req.NetworkMaxBytes,
		"maxResourceBufferSize": req.NetworkResourceMaxBytes,
	})
	_, _ = cdp.command(ctx, sessionID, "Page.enable", map[string]any{})
	// The viewport must be pinned before navigation: a responsive breakpoint
	// is decided during the first layout, not after it.
	if err := applyVisualViewport(ctx, cdp, sessionID, req.Visual); err != nil {
		return Page{}, err
	}
	interceptHeaders := req.Session != nil && req.Session.HasHeaders()
	interceptor.sessionID = sessionID
	if interceptHeaders {
		if _, err := cdp.command(ctx, sessionID, "Fetch.enable", map[string]any{
			"patterns": []map[string]any{{"urlPattern": "*", "requestStage": "Request"}},
		}); err != nil {
			return Page{}, err
		}
	}
	if req.UserAgent != "" {
		if _, err := cdp.command(ctx, sessionID, "Network.setUserAgentOverride", map[string]any{"userAgent": req.UserAgent}); err != nil {
			return Page{}, err
		}
	}
	if req.Session != nil {
		if cookies := req.Session.BrowserCookies(req.URL); len(cookies) > 0 {
			if _, err := cdp.command(ctx, sessionID, "Network.setCookies", map[string]any{"cookies": cookies}); err != nil {
				return Page{}, err
			}
		}
	}
	if _, err := cdp.command(ctx, sessionID, "Page.navigate", map[string]any{"url": req.URL}); err != nil {
		return Page{}, err
	}
	if err := interceptor.takeError(); err != nil {
		return Page{}, err
	}
	if err := waitForApplicationSettled(ctx, cdp, sessionID, collector, interceptor, req.NetworkIdle, renderSettleBudget(req.Timeout)); err != nil {
		collector.markSettleError(err)
	}
	if err := interceptor.takeError(); err != nil {
		return Page{}, err
	}
	var replay *ReplayResult
	if len(req.Replay) > 0 {
		// Journey replay rebuilds the transient state the action's map was
		// captured in. It runs after the page settles and before the action,
		// and reports what it could not rebuild instead of hiding it.
		replay = r.replayJourney(ctx, cdp, sessionID, collector, interceptor, req)
	}
	var action *ActionResult
	if req.Action != nil {
		action, err = r.performAction(ctx, cdp, sessionID, collector, interceptor, req)
		if err != nil {
			return Page{}, err
		}
	}
	snapshotCtx, cancelSnapshot := context.WithTimeout(ctx, renderSnapshotBudget(req.Timeout))
	defer cancelSnapshot()
	html, err := cdp.evaluateString(snapshotCtx, sessionID, `document.documentElement ? document.documentElement.outerHTML : ""`)
	if err != nil {
		return Page{}, err
	}
	finalURL, err := cdp.evaluateString(snapshotCtx, sessionID, `location.href`)
	if err != nil || strings.TrimSpace(finalURL) == "" {
		finalURL = req.URL
	} else if sanitized, sanitizeErr := platform.SanitizeURL(finalURL); sanitizeErr == nil {
		finalURL = sanitized
	}
	partial := int64(len([]byte(html))) > req.MaxBytes
	if partial {
		html = string([]byte(html)[:req.MaxBytes])
	}
	html = strings.TrimSpace(html)
	if html == "" {
		return Page{}, errors.New("renderer returned empty DOM")
	}
	networkResources, networkStats := collector.snapshot()
	var visual *VisualCapture
	if req.Visual.Mode != VisualOff {
		// Capture last: the text page is already secured, so a refused or
		// capped raster degrades the manifest instead of the read.
		visual = r.captureVisual(ctx, cdp, sessionID, req)
	}
	healthy = true
	return Page{
		BrowserReused:    lease.Reused(),
		URL:              req.URL,
		FinalURL:         strings.TrimSpace(finalURL),
		HTML:             html,
		Browser:          browserPath + " cdp",
		Duration:         time.Since(started),
		Partial:          partial,
		FetchedAt:        time.Now().UTC(),
		NetworkResources: networkResources,
		NetworkStats:     networkStats,
		Visual:           visual,
		Action:           action,
		Replay:           replay,
	}, nil
}

// applyVisualViewport pins the CSS viewport before navigation, so responsive
// breakpoints lay out at the requested size instead of being cropped after the
// fact. Zero dimensions keep the browser default; the capture manifest reports
// the effective viewport that measureVisualPage reads back from the layout.
func applyVisualViewport(ctx context.Context, cdp *cdpClient, sessionID string, visual VisualRequest) error {
	if visual.ViewportWidth == 0 && visual.ViewportHeight == 0 {
		return nil
	}
	if _, err := cdp.command(ctx, sessionID, "Emulation.setDeviceMetricsOverride", map[string]any{
		"width":             visual.ViewportWidth,
		"height":            visual.ViewportHeight,
		"deviceScaleFactor": 1,
		"mobile":            false,
	}); err != nil {
		return fmt.Errorf("set render viewport: %w", err)
	}
	return nil
}
