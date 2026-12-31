package transport

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"io"
	"os"
	"runtime/debug"
	"strings"

	"github.com/josepavese/needlex/internal/analytics"
	"github.com/josepavese/needlex/internal/config"
	coreservice "github.com/josepavese/needlex/internal/core/service"
	"github.com/josepavese/needlex/internal/intel"
	"github.com/josepavese/needlex/internal/memory"
	"github.com/josepavese/needlex/internal/platform"
	"github.com/josepavese/needlex/internal/platform/buildinfo"
	"github.com/josepavese/needlex/internal/proof"
	"github.com/josepavese/needlex/internal/rendering"
	"github.com/josepavese/needlex/internal/store"
)

type Runner struct {
	operationContext   context.Context
	renderers          *renderRuntime
	services           *serviceRuntime
	newRenderRuntime   func(config.RenderConfig, platform.NetworkPolicy) (rendering.Runtime, error)
	newLocalState      func(string) store.LocalState
	newMemoryStore     func(string, string) memory.LocalStore
	newMemoryRuntime   func(config.Config) memory.Runtime
	newAnalyticsStore  func(string) analytics.Store
	loadConfig         func(path string) (config.Config, error)
	newSemanticAligner func(cfg config.Config) intel.SemanticAligner
	read               func(ctx context.Context, cfg config.Config, req coreservice.ReadRequest) (coreservice.ReadResponse, error)
	query              func(ctx context.Context, cfg config.Config, req coreservice.QueryRequest) (coreservice.QueryResponse, error)
	crawl              func(ctx context.Context, cfg config.Config, req coreservice.CrawlRequest) (coreservice.CrawlResponse, error)
	stdin              io.Reader
	storeRoot          string
}

func NewRunner() Runner {
	return Runner{
		loadConfig: config.Load,
		stdin:      os.Stdin,
		storeRoot:  platform.DefaultStateRoot(),
	}
}

// analyticsStore is the analytics composition point shared by every transport.
func (r Runner) analyticsStore(root string) analytics.Store {
	if r.newAnalyticsStore != nil {
		return r.newAnalyticsStore(root)
	}
	return analytics.NewSQLiteStore(root)
}

func (r Runner) localState() store.LocalState {
	if r.newLocalState != nil {
		return r.newLocalState(r.storeRoot)
	}
	return store.NewLocalState(r.storeRoot)
}

func (r Runner) memoryStore(root, path string) memory.LocalStore {
	if r.newMemoryStore != nil {
		return r.newMemoryStore(root, path)
	}
	return memory.NewSQLiteStore(root, path)
}

func (r Runner) memoryRuntime(cfg config.Config) memory.Runtime {
	if r.newMemoryRuntime != nil {
		return r.newMemoryRuntime(cfg)
	}
	return memory.NewService(cfg.Memory, r.memoryStore(r.storeRoot, cfg.Memory.Path), r.textEmbedder(cfg))
}

func (r Runner) newMCPRenderRuntime() *renderRuntime {
	factory := r.newRenderRuntime
	if factory == nil {
		factory = rendering.NewRuntime
	}
	return &renderRuntime{new: factory}
}

func (r Runner) runtimeService(cfg config.Config) (*coreservice.Service, error) {
	if r.renderers == nil {
		return coreservice.NewWithStateRoot(cfg, nil, r.storeRoot)
	}
	renderer, err := r.renderers.get(cfg.Render, cfg.EgressPolicy())
	if err != nil {
		return nil, err
	}
	if r.services != nil {
		return r.services.get(cfg, r.storeRoot, renderer)
	}
	return coreservice.NewWithRenderer(cfg, nil, r.storeRoot, renderer)
}

func (r Runner) Run(args []string, stdout, stderr io.Writer) (exitCode int) {
	defer r.recoverCLI(args, stderr, &exitCode)

	if len(args) == 0 {
		writeRootUsage(stderr)
		return 2
	}

	switch args[0] {
	case "crawl":
		return r.runCrawl(args[1:], stdout, stderr)
	case "query":
		return r.runQuery(args[1:], stdout, stderr)
	case "fetch":
		return r.runFetch(args[1:], stdout, stderr)
	case "read":
		return r.runRead(args[1:], stdout, stderr)
	case "act":
		return r.runAct(args[1:], stdout, stderr)
	case "journey":
		return r.runJourney(args[1:], stdout, stderr)
	case "replay":
		return r.runReplay(args[1:], stdout, stderr)
	case "diff":
		return r.runDiff(args[1:], stdout, stderr)
	case "proof":
		return r.runProof(args[1:], stdout, stderr)
	case "memory":
		return r.runMemory(args[1:], stdout, stderr)
	case "analytics":
		return r.runAnalytics(args[1:], stdout, stderr)
	case "config":
		return r.runConfig(args[1:], stdout, stderr)
	case "logs":
		return r.runLogs(args[1:], stdout, stderr)
	case "support":
		return r.runSupport(args[1:], stdout, stderr)
	case "prune":
		return r.runPrune(args[1:], stdout, stderr)
	case "mcp":
		return r.runMCP(args[1:], stdout, stderr)
	case "tool-catalog":
		return r.runToolCatalog(args[1:], stdout, stderr)
	case "session":
		return r.runSession(args[1:], stdout, stderr)
	case "doctor":
		return r.runDoctor(args[1:], stdout, stderr)
	case "version":
		return r.runVersion(args[1:], stdout, stderr)
	case "-h", "--help", "help":
		writeRootUsage(stdout)
		return 0
	default:
		fmt.Fprintf(stderr, "unknown command %q\n\n", args[0])
		writeRootUsage(stderr)
		return 2
	}
}

func (r Runner) recoverCLI(args []string, stderr io.Writer, exitCode *int) {
	recovered := recover()
	if recovered == nil {
		return
	}
	operation := "runtime"
	if len(args) > 0 {
		operation = args[0]
	}
	event := r.logRuntimeError(operation, "runtime.panic", fmt.Errorf("panic: %v", recovered), map[string]any{
		"panic": fmt.Sprint(recovered),
		"stack": string(debug.Stack()),
	})
	fmt.Fprintf(stderr, "%s failed. class=runtime_error diagnostic_id=%s log=%s\n", operation, event.ID, r.runtimeLogger().Path())
	*exitCode = 1
}

func (r Runner) runRead(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("read", flag.ContinueOnError)
	fs.SetOutput(stderr)

	var configPath string
	var session sessionFlags
	var objective, assertion string
	var profile string
	var userAgent string
	var retrievalEffort string
	var renderMode string
	var jsonOut, observeAcquisition, explore bool
	var jsonMode string

	fs.StringVar(&configPath, "config", "", "path to JSON config file")
	session.register(fs)
	session.registerRenderOrigins(fs)
	fs.StringVar(&objective, "objective", "", "optional read objective")
	fs.StringVar(&assertion, "assertion", "", assertionHelp)
	fs.BoolVar(&observeAcquisition, "observe-acquisition", observeAcquisitionDefault, acquisitionObservationHelp)
	fs.StringVar(&profile, "profile", "", "packing profile: tiny, standard, or deep")
	fs.StringVar(&userAgent, "user-agent", "", "override HTTP user agent")
	fs.StringVar(&retrievalEffort, "retrieval-effort", "", "retrieval effort: minimal, light, balanced, standard, or exhaustive")
	fs.StringVar(&renderMode, "render", "", "JS rendering mode: auto (default; renders and captures application data when the static surface is thin or does not cover the objective), off, or required")
	visualFlags := registerVisualFlags(fs)
	fs.BoolVar(&explore, "explore", false, "start a dialog session: return a session id and a map that act can address")
	fs.BoolVar(&jsonOut, "json", false, "emit JSON output")
	fs.StringVar(&jsonMode, "json-mode", jsonModeCompact, "json output mode: compact or full")

	if err := fs.Parse(normalizeArgs(fs, args)); err != nil {
		return 2
	}
	mode, err := normalizeJSONMode(jsonMode)
	if err != nil {
		return r.reportCLIError(stderr, "read", err, map[string]any{"phase": "parse_json_mode"})
	}
	if fs.NArg() != 1 {
		writeReadUsage(stderr)
		return 2
	}

	cfg, ok := r.loadConfigOrExit(configPath, stderr)
	if !ok {
		return 1
	}
	if err := applyRetrievalEffort(retrievalEffort, &cfg); err != nil {
		return r.reportCLIErrorCode(stderr, "read", err, map[string]any{"retrieval_effort": retrievalEffort}, 2)
	}
	sessionRuntime, targetURL, err := session.load(cfg, fs.Arg(0))
	if err != nil {
		return r.reportCLIErrorCode(stderr, "read", err, map[string]any{"phase": "session"}, 2)
	}

	visual, err := visualRequest(visualFlags.options(renderMode), cfg, r.storeRoot, targetURL)
	if err != nil {
		return r.reportCLIErrorCode(stderr, "read", err, map[string]any{"phase": "visual"}, 2)
	}
	resp, artifacts, err := r.executeReadWithSurface(cfg, sessionRuntime, coreservice.ReadRequest{
		URL:                targetURL,
		Objective:          objective,
		Assertion:          assertion,
		ObserveAcquisition: observeAcquisition,
		Profile:            profile,
		UserAgent:          userAgent,
		RenderMode:         renderMode,
		Visual:             visual,
		Explore:            explore,
	}, "cli")
	if err != nil {
		return r.reportCLIError(stderr, "read", err, map[string]any{"url": targetURL, "objective": objective})
	}

	if jsonOut {
		if mode == jsonModeFull {
			return r.writeJSON(stdout, stderr, "read", resp)
		}
		return r.writeJSON(stdout, stderr, "read", compactReadResponse(resp))
	}

	renderReadText(stdout, resp, artifacts)
	return 0
}

func writeRootUsage(w io.Writer) {
	fmt.Fprint(w, `Usage:
  needlex crawl <seed-url> [--json] [--json-mode compact|full] [--config path] [--profile name] [--max-pages N] [--max-depth N] [--same-domain] [--retrieval-effort name] [--render auto|off|required] [--session path] [--header NAME:VALUE]... [--cookie NAME=VALUE]... [--render-cookie-origin ORIGIN]... [--render-header-origin ORIGIN]... [--browser-profile DIR] [--browser-profile-name NAME]
  needlex query <seed-url> --goal text [--assertion statement] [--observe-acquisition] [--json] [--json-mode compact|full] [--config path] [--profile name] [--user-agent ua] [--discovery same_site_links|off] [--retrieval-effort name] [--render auto|off|required] [--session path] [--header NAME:VALUE]... [--cookie NAME=VALUE]... [--render-cookie-origin ORIGIN]... [--render-header-origin ORIGIN]... [--browser-profile DIR] [--browser-profile-name NAME]
  needlex read <url> [--explore] [--json] [--json-mode compact|full] [--config path] [--objective text] [--assertion statement] [--observe-acquisition] [--profile name] [--user-agent ua] [--retrieval-effort name] [--render auto|off|required] [--visual viewport|full|region] [--visual-region X,Y,W,H] [--visual-selector CSS] [--visual-annotate elements|off] [--visual-tiles=false] [--visual-ready CSS] [--visual-ready-timeout MS] [--visual-layout] [--visual-layout-limit N] [--visual-layout-headings N] [--visual-output-dir DIR] [--viewport-width PX] [--viewport-height PX] [--session path] [--header NAME:VALUE]... [--cookie NAME=VALUE]... [--render-cookie-origin ORIGIN]... [--render-header-origin ORIGIN]... [--browser-profile DIR] [--browser-profile-name NAME]
  needlex act <session-id> (--click REF | --type REF --text TEXT [--enter] | --scroll PX) [--json] [--json-mode compact|full] [--config path] [--viewport-width PX] [--viewport-height PX] [--session path] [--header NAME:VALUE]... [--cookie NAME=VALUE]... [--render-cookie-origin ORIGIN]... [--render-header-origin ORIGIN]... [--browser-profile DIR] [--browser-profile-name NAME]
  needlex journey <session-id> [--json]
  `+downloadUsage+`
  needlex replay <trace-id> [--json]
  needlex diff <trace-a> <trace-b> [--json]
  needlex proof <trace-id|proof-id|chunk-id> [--json]
  needlex memory <stats|search|prune|export|import|rebuild-index> [args]
  needlex analytics <stats|recent|value-report|hosts|providers|failures|daily|export> [args]
  needlex config <path|show|init|set> [args]
  needlex logs <path|stats|tail> [args]
  needlex support bundle --out DIR [args]
  needlex prune (--all | --older-than-hours N | --embedding-cache | --browser-payloads) [--dry-run] [--json]
  needlex mcp [--help]
  needlex tool-catalog --provider openai|anthropic [--strict]
  needlex session login --profile DIR --url URL [--session PATH] [--browser PATH] [--profile-name Default] [--credentials-file PATH] [--render-cookie-origin ORIGIN]... [--config PATH]
  needlex doctor [--json]
  needlex version

Hint:
  needlex mcp --help    Show MCP transport notes and client integration details
  experimental query without seed-url requires --discovery web_search
`)
}

func (r Runner) runVersion(args []string, stdout, stderr io.Writer) int {
	if len(args) != 0 {
		fmt.Fprintln(stderr, "version does not accept positional arguments")
		return 2
	}
	_, _ = fmt.Fprintln(stdout, buildinfo.Version)
	return 0
}

func writeQueryUsage(w io.Writer) {
	writeUsage(w, "needlex query <seed-url> --goal text [--assertion statement] [--observe-acquisition] [--json] [--json-mode compact|full] [--config path] [--profile name] [--user-agent ua] [--discovery same_site_links|off] [--retrieval-effort minimal|light|balanced|standard|exhaustive] [--render auto|off|required] [--session path] [--header NAME:VALUE]... [--cookie NAME=VALUE]... [--render-cookie-origin ORIGIN]... [--render-header-origin ORIGIN]... [--browser-profile DIR] [--browser-profile-name NAME]", "experimental opt-in: omit seed-url only with --discovery web_search")
}

func writeReadUsage(w io.Writer) {
	writeUsage(w, "needlex read <url> [--explore] [--json] [--json-mode compact|full] [--config path] [--objective text] [--assertion statement] [--observe-acquisition] [--profile name] [--user-agent ua] [--retrieval-effort minimal|light|balanced|standard|exhaustive] [--render auto|off|required] [--visual viewport|full|region] [--visual-region X,Y,W,H] [--visual-selector CSS] [--visual-annotate elements|off] [--visual-tiles=false] [--visual-ready CSS] [--visual-ready-timeout MS] [--visual-layout] [--visual-layout-limit N] [--visual-layout-headings N] [--visual-output-dir DIR] [--viewport-width PX] [--viewport-height PX] [--session path] [--header NAME:VALUE]... [--cookie NAME=VALUE]... [--render-cookie-origin ORIGIN]... [--render-header-origin ORIGIN]... [--browser-profile DIR] [--browser-profile-name NAME]")
}

func writeReplayUsage(w io.Writer) {
	writeUsage(w, "needlex replay <trace-id> [--json]")
	writeUsageNote(w, "Replay the deterministic stages recorded in a stored trace. This is an audit path; it does not fetch the live page or replace a failed read.")
}

func writeDiffUsage(w io.Writer) {
	writeUsage(w, "needlex diff <trace-a> <trace-b> [--json]")
	writeUsageNote(w, "Compare the recorded stages of two stored traces. This is an audit path; it does not rerun retrieval or prove that the live source changed.")
}

func (r Runner) runReplay(args []string, stdout, stderr io.Writer) int {
	if len(args) == 1 && (args[0] == "-h" || args[0] == "--help") {
		writeReplayUsage(stdout)
		return 0
	}
	fs := flag.NewFlagSet("replay", flag.ContinueOnError)
	fs.SetOutput(stderr)
	var jsonOut bool
	fs.BoolVar(&jsonOut, "json", false, "emit JSON output")

	if err := fs.Parse(normalizeArgs(fs, args)); err != nil {
		return 2
	}
	if fs.NArg() != 1 {
		writeReplayUsage(stderr)
		return 2
	}

	report, err := r.loadReplay(fs.Arg(0))
	if err != nil {
		return r.reportCLIError(stderr, "replay", err, map[string]any{"trace_id": fs.Arg(0)})
	}

	if jsonOut {
		return r.writeJSON(stdout, stderr, "replay", report)
	}

	renderReplayText(stdout, report)
	return 0
}

func (r Runner) runDiff(args []string, stdout, stderr io.Writer) int {
	if len(args) == 1 && (args[0] == "-h" || args[0] == "--help") {
		writeDiffUsage(stdout)
		return 0
	}
	fs := flag.NewFlagSet("diff", flag.ContinueOnError)
	fs.SetOutput(stderr)
	var jsonOut bool
	fs.BoolVar(&jsonOut, "json", false, "emit JSON output")

	if err := fs.Parse(normalizeArgs(fs, args)); err != nil {
		return 2
	}
	if fs.NArg() != 2 {
		writeDiffUsage(stderr)
		return 2
	}

	report, err := r.loadDiff(fs.Arg(0), fs.Arg(1))
	if err != nil {
		return r.reportCLIError(stderr, "diff", err, map[string]any{"trace_a": fs.Arg(0), "trace_b": fs.Arg(1)})
	}

	if jsonOut {
		return r.writeJSON(stdout, stderr, "diff", report)
	}

	renderDiffText(stdout, report)
	return 0
}

func tracePackMetadata(trace proof.RunTrace) map[string]string {
	for _, stage := range trace.Stages {
		if stage.Stage != "pack" || len(stage.Metadata) == 0 {
			continue
		}
		return stage.Metadata
	}
	return nil
}

func firstNonEmptyValue(value, fallback string) string {
	value = strings.TrimSpace(value)
	if value == "" {
		return fallback
	}
	return value
}

func renderReplayText(w io.Writer, report proof.ReplayReport) {
	fmt.Fprintf(w, "Trace ID: %s\nRun ID: %s\nStages: %d\nEvents: %d\nDeterministic: %t\n", report.TraceID, report.RunID, report.StageCount, report.EventCount, report.Deterministic)
	if len(report.CompletedStages) > 0 {
		fmt.Fprintf(w, "Completed: %s\n", strings.Join(report.CompletedStages, ", "))
	}
}

func renderDiffText(w io.Writer, report proof.DiffReport) {
	fmt.Fprintf(w, "Trace A: %s\nTrace B: %s\nChanged Stages: %d\n", report.TraceA, report.TraceB, len(report.ChangedStages))
	for _, stage := range report.ChangedStages {
		fmt.Fprintf(w, "- %s: %s\n", stage.Stage, stage.Status)
	}
}

func renderPackMetadata(w io.Writer, pack map[string]string, includePolicy bool) {
	fmt.Fprintf(w, "IR Selection: embedded=%s heading=%s shallow=%s\n", firstNonEmptyValue(pack["selected_ir_embedded_hits"], "0"), firstNonEmptyValue(pack["selected_ir_heading_hits"], "0"), firstNonEmptyValue(pack["selected_ir_shallow_hits"], "0"))
	if includePolicy {
		fmt.Fprintf(w, "IR Policy: embedded_required=%s embedded_applied=%s heading_required=%s heading_applied=%s noise_swap=%s\n",
			firstNonEmptyValue(pack["web_ir_policy_embedded_required"], "false"),
			firstNonEmptyValue(pack["web_ir_policy_embedded_applied"], "false"),
			firstNonEmptyValue(pack["web_ir_policy_heading_required"], "false"),
			firstNonEmptyValue(pack["web_ir_policy_heading_applied"], "false"),
			firstNonEmptyValue(pack["web_ir_policy_noise_swap"], "false"),
		)
	}
}

func (r Runner) writeJSON(stdout, stderr io.Writer, operation string, value any) int {
	if err := writeIndentedJSON(stdout, value); err != nil {
		return r.reportCLIError(stderr, operation, fmt.Errorf("encode output: %w", err), nil)
	}
	return 0
}

func writeIndentedJSON(w io.Writer, value any) error {
	enc := json.NewEncoder(w)
	enc.SetIndent("", "  ")
	return enc.Encode(value)
}

func writeUsage(w io.Writer, lines ...string) {
	fmt.Fprintln(w, "Usage:")
	for _, line := range lines {
		fmt.Fprintf(w, "  %s\n", line)
	}
}

func writeUsageNote(w io.Writer, note string) {
	fmt.Fprintln(w, "Note:")
	fmt.Fprintf(w, "  %s\n", note)
}

func (r Runner) loadConfigOrExit(path string, stderr io.Writer) (config.Config, bool) {
	cfg, err := r.loadConfig(path)
	if err != nil {
		r.reportCLIError(stderr, "load_config", err, map[string]any{"config_path": path})
		return config.Config{}, false
	}
	return cfg, true
}

// normalizeArgs permits interspersed positionals while preserving values using
// the registered flag schema. No second list of value-taking options is needed.
func normalizeArgs(fs *flag.FlagSet, args []string) []string {
	flags := make([]string, 0, len(args))
	positionals := make([]string, 0, len(args))
	for i := 0; i < len(args); i++ {
		arg := args[i]
		if arg == "--" {
			flags = append(flags, "--")
			positionals = append(positionals, args[i+1:]...)
			break
		}
		if !strings.HasPrefix(arg, "-") || arg == "-" {
			positionals = append(positionals, arg)
			continue
		}
		flags = append(flags, arg)
		name, _, assigned := strings.Cut(strings.TrimPrefix(strings.TrimPrefix(arg, "-"), "-"), "=")
		option := fs.Lookup(name)
		if option == nil || assigned || i+1 == len(args) {
			continue
		}
		if boolean, ok := option.Value.(interface{ IsBoolFlag() bool }); ok && boolean.IsBoolFlag() {
			continue
		}
		i++
		flags = append(flags, args[i])
	}
	return append(flags, positionals...)
}
