package transport

import (
	"bytes"
	"context"
	"fmt"
	"testing"

	"github.com/josepavese/needlex/internal/config"
	coreservice "github.com/josepavese/needlex/internal/core/service"
	"github.com/josepavese/needlex/internal/store"
)

// actViewportSession seeds an explore session the way startExplore does: with
// the effective viewport of the capture that created it.
func actViewportSession(t *testing.T, width, height int) (string, *Runner, *coreservice.ReadRequest) {
	t.Helper()
	root := t.TempDir()
	saved, err := store.NewExploreStore(root).Save(store.ExploreSession{
		URL:            "https://example.com/fixture",
		ViewportWidth:  width,
		ViewportHeight: height,
		Elements:       []store.ExploreElement{{Ref: "e1", Key: "k1", Kind: "button", Name: "Decline cookies"}},
	})
	if err != nil {
		t.Fatalf("seed explore session: %v", err)
	}
	seen := &coreservice.ReadRequest{}
	runner := &Runner{
		storeRoot:  root,
		loadConfig: func(string) (config.Config, error) { return config.Defaults(), nil },
		read: func(_ context.Context, _ config.Config, req coreservice.ReadRequest) (coreservice.ReadResponse, error) {
			*seen = req
			return fakeResponse(), nil
		},
	}
	return saved.ID, runner, seen
}

func TestActKeepsTheSessionViewportAcrossSurfaces(t *testing.T) {
	cases := []struct {
		name       string
		sessionW   int
		sessionH   int
		overrideW  int
		overrideH  int
		wantWidth  int
		wantHeight int
	}{
		{name: "phone session kept", sessionW: 390, sessionH: 844, wantWidth: 390, wantHeight: 844},
		{name: "desktop session kept", sessionW: 1440, sessionH: 900, wantWidth: 1440, wantHeight: 900},
		{name: "explicit override wins", sessionW: 390, sessionH: 844, overrideW: 1024, overrideH: 768, wantWidth: 1024, wantHeight: 768},
		{name: "no viewport stays default", wantWidth: 0, wantHeight: 0},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			sessionID, runner, seen := actViewportSession(t, testCase.sessionW, testCase.sessionH)
			args := []string{sessionID, "--click", "e1", "--json"}
			if testCase.overrideW > 0 {
				args = append(args, "--viewport-width", fmt.Sprint(testCase.overrideW), "--viewport-height", fmt.Sprint(testCase.overrideH))
			}
			var out, errOut bytes.Buffer
			if code := runner.runAct(args, &out, &errOut); code != 0 {
				t.Fatalf("CLI act failed: %s", errOut.String())
			}
			if seen.Visual.ViewportWidth != testCase.wantWidth || seen.Visual.ViewportHeight != testCase.wantHeight {
				t.Fatalf("CLI act visual viewport = %dx%d, want %dx%d", seen.Visual.ViewportWidth, seen.Visual.ViewportHeight, testCase.wantWidth, testCase.wantHeight)
			}

			*seen = coreservice.ReadRequest{}
			params := map[string]any{"session_id": sessionID, "action": "click", "ref": "e1"}
			if testCase.overrideW > 0 {
				params["viewport_width"] = testCase.overrideW
				params["viewport_height"] = testCase.overrideH
			}
			if _, err := runner.callMCPTool(mcpToolCall{Name: "web_act", Arguments: params}); err != nil {
				t.Fatalf("MCP act failed: %v", err)
			}
			if seen.Visual.ViewportWidth != testCase.wantWidth || seen.Visual.ViewportHeight != testCase.wantHeight {
				t.Fatalf("MCP act visual viewport = %dx%d, want %dx%d", seen.Visual.ViewportWidth, seen.Visual.ViewportHeight, testCase.wantWidth, testCase.wantHeight)
			}
		})
	}
}

func TestActRejectsInvalidViewportOverrides(t *testing.T) {
	cases := []struct {
		name string
		args []string
		mcp  map[string]any
		want string
	}{
		{
			name: "half override",
			args: []string{"--viewport-width", "390"},
			mcp:  map[string]any{"viewport_width": 390},
			want: "must be set together",
		},
		{
			name: "out of bounds",
			args: []string{"--viewport-width", "5000", "--viewport-height", "900"},
			mcp:  map[string]any{"viewport_width": 5000, "viewport_height": 900},
			want: "between 1 and 4096",
		},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			sessionID, runner, _ := actViewportSession(t, 390, 844)
			args := append([]string{sessionID, "--click", "e1", "--json"}, testCase.args...)
			var out, errOut bytes.Buffer
			if code := runner.runAct(args, &out, &errOut); code != 2 {
				t.Fatalf("exit code = %d, want 2; stderr=%s", code, errOut.String())
			}
			if !bytes.Contains([]byte(runtimeLogText(t, errOut.String())), []byte(testCase.want)) {
				t.Fatalf("diagnostic for %v is missing %q: %s", testCase.args, testCase.want, errOut.String())
			}
			params := map[string]any{"session_id": sessionID, "action": "click", "ref": "e1"}
			for key, value := range testCase.mcp {
				params[key] = value
			}
			if _, err := runner.callMCPTool(mcpToolCall{Name: "web_act", Arguments: params}); err == nil || !bytes.Contains([]byte(err.Error()), []byte(testCase.want)) {
				t.Fatalf("MCP error = %v, want %q", err, testCase.want)
			}
		})
	}
}
