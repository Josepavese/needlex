package transport

import (
	"flag"
	"fmt"
	"io"
	"strings"

	coreservice "github.com/josepavese/needlex/internal/core/service"
	"github.com/josepavese/needlex/internal/rendering"
)

func (r Runner) runAct(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("act", flag.ContinueOnError)
	fs.SetOutput(stderr)

	var configPath, clickRef, typeRef, text, jsonMode string
	var enter bool
	var session sessionFlags
	var jsonOut bool
	var viewportWidth, viewportHeight, scrollDY int
	fs.StringVar(&configPath, "config", "", "path to JSON config file")
	session.register(fs)
	session.registerRenderOrigins(fs)
	fs.StringVar(&clickRef, "click", "", "ref to click: e1, or a kind and position such as bottone 1")
	fs.StringVar(&typeRef, "type", "", "ref of the field to fill: e3, or campo 2")
	fs.StringVar(&text, "text", "", "text to enter with --type")
	fs.BoolVar(&enter, "enter", false, "press Enter after --type, submitting the form in the same page state")
	fs.IntVar(&scrollDY, "scroll", 0, "move the viewport by this many CSS pixels (positive scrolls down); targets no control")
	fs.IntVar(&viewportWidth, "viewport-width", 0, "pin the render's CSS viewport width in pixels (1-4096, requires --viewport-height); default: the session's retained viewport")
	fs.IntVar(&viewportHeight, "viewport-height", 0, "pin the render's CSS viewport height in pixels (1-4096, requires --viewport-width)")
	fs.BoolVar(&jsonOut, "json", false, "emit JSON output")
	fs.StringVar(&jsonMode, "json-mode", jsonModeCompact, "json output mode: compact or full")

	if err := fs.Parse(normalizeArgs(fs, args)); err != nil {
		return 2
	}
	mode, err := normalizeJSONMode(jsonMode)
	if err != nil {
		return r.reportCLIError(stderr, "act", err, map[string]any{"phase": "parse_json_mode"})
	}
	if fs.NArg() != 1 {
		writeActUsage(stderr)
		return 2
	}
	actionKinds := 0
	for _, set := range []bool{strings.TrimSpace(clickRef) != "", strings.TrimSpace(typeRef) != "", scrollDY != 0} {
		if set {
			actionKinds++
		}
	}
	if actionKinds != 1 {
		return r.reportCLIErrorCode(stderr, "act", fmt.Errorf("act requires exactly one of --click, --type or --scroll"), map[string]any{"phase": "action"}, 2)
	}
	actionName := rendering.ActionClick
	ref := clickRef
	if strings.TrimSpace(typeRef) != "" {
		actionName = rendering.ActionType
		ref = typeRef
	}
	if scrollDY != 0 {
		actionName = rendering.ActionScroll
		ref = ""
	}
	action, err := actionFromSurfaces(actionName, ref, text, enter, scrollDY)
	if err != nil {
		return r.reportCLIErrorCode(stderr, "act", err, map[string]any{"phase": "action"}, 2)
	}
	sessionID := strings.TrimSpace(fs.Arg(0))
	stored, err := r.loadExploreSession(sessionID)
	if err != nil {
		return r.reportCLIErrorCode(stderr, "act", err, map[string]any{"session": sessionID}, 2)
	}
	cfg, ok := r.loadConfigOrExit(configPath, stderr)
	if !ok {
		return 1
	}
	sessionRuntime, _, err := session.load(cfg, stored.URL)
	if err != nil {
		return r.reportCLIErrorCode(stderr, "act", err, map[string]any{"phase": "session"}, 2)
	}
	visual, err := r.actVisualRequest(cfg, stored, viewportWidth, viewportHeight)
	if err != nil {
		return r.reportCLIErrorCode(stderr, "act", err, map[string]any{"phase": "visual"}, 2)
	}
	resp, artifacts, err := r.executeReadWithSurface(cfg, sessionRuntime, coreservice.ReadRequest{
		URL:       stored.URL,
		SessionID: sessionID,
		Action:    action,
		Visual:    visual,
	}, "cli")
	if err != nil {
		return r.reportCLIError(stderr, "act", err, map[string]any{"session": sessionID, "ref": action.Ref})
	}
	if jsonOut {
		if mode == jsonModeFull {
			return r.writeJSON(stdout, stderr, "act", resp)
		}
		return r.writeJSON(stdout, stderr, "act", compactReadResponse(resp))
	}
	renderReadText(stdout, resp, artifacts)
	return 0
}

func writeActUsage(w io.Writer) {
	writeUsage(w, "needlex act <session-id> (--click REF | --type REF --text TEXT [--enter] | --scroll PX) [--json] [--json-mode compact|full] [--config path] [--viewport-width PX] [--viewport-height PX] [--session path] [--header NAME:VALUE]... [--cookie NAME=VALUE]... [--render-cookie-origin ORIGIN]... [--render-header-origin ORIGIN]... [--browser-profile DIR] [--browser-profile-name NAME]", "REF is e1 from the map or a kind and position: bottone 1, link 2, campo 3; --scroll moves the viewport by PX CSS pixels (positive down) and targets no control", "Each act reopens the session URL and rebuilds the transient state the map was captured in from the journey; the journey receipt reports what was rebuilt and what was not.")
}
