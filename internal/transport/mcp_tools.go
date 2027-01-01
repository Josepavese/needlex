package transport

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"strings"

	"github.com/josepavese/needlex/internal/config"
	coreservice "github.com/josepavese/needlex/internal/core/service"
	"github.com/josepavese/needlex/internal/intel"
	"github.com/josepavese/needlex/internal/memory"
	"github.com/josepavese/needlex/internal/platform"
	"github.com/josepavese/needlex/internal/store"
)

func (r Runner) callMCPTool(call mcpToolCall) (map[string]any, error) {
	handler, ok := mcpToolHandlersByName[call.Name]
	if !ok {
		return nil, fmt.Errorf("unsupported tool %q", call.Name)
	}
	return handler(r, call.Arguments)
}

var mcpToolHandlersByName = map[string]func(Runner, map[string]any) (map[string]any, error){
	"web_crawl":  Runner.callMCPCrawlTool,
	"web_query":  Runner.callMCPQueryTool,
	"web_read":   Runner.callMCPReadTool,
	"web_act":    Runner.callMCPActTool,
	webFetchTool: Runner.callMCPFetchTool,
	"web_replay": Runner.callMCPReplayTool,
	"web_diff":   Runner.callMCPDiffTool,
	"web_proof":  Runner.callMCPProofTool,
	"web_prune":  Runner.callMCPPruneTool,
	"memory":     Runner.callMCPMemoryTool,
	"analytics":  Runner.callMCPAnalyticsTool,
}

func (r Runner) callMCPReplayTool(args map[string]any) (map[string]any, error) {
	report, err := r.loadReplay(stringArg(args, "trace_id"))
	if err != nil {
		return nil, err
	}
	payload := map[string]any{"replay_report": report}
	return mcpToolResult(payload, payload), nil
}

func (r Runner) callMCPDiffTool(args map[string]any) (map[string]any, error) {
	report, err := r.loadDiff(stringArg(args, "trace_a"), stringArg(args, "trace_b"))
	if err != nil {
		return nil, err
	}
	payload := map[string]any{"diff_report": report}
	return mcpToolResult(payload, payload), nil
}

func (r Runner) callMCPProofTool(args map[string]any) (map[string]any, error) {
	candidates := []string{
		strings.TrimSpace(stringArg(args, "chunk_id")),
		strings.TrimSpace(stringArg(args, "proof_id")),
		strings.TrimSpace(stringArg(args, "trace_id")),
	}
	provided := candidates[:0]
	for _, candidate := range candidates {
		if candidate != "" {
			provided = append(provided, candidate)
		}
	}
	if len(provided) != 1 {
		return nil, fmt.Errorf("web_proof requires exactly one of trace_id, proof_id, or chunk_id; got %d", len(provided))
	}
	result, err := r.loadProof(provided[0])
	if err != nil {
		return nil, err
	}
	payload := map[string]any{
		"trace_id":      result.TraceID,
		"proof_records": result.Records,
	}
	if len(result.Records) == 1 {
		payload["proof"] = result.Records[0]
	}
	return mcpToolResult(payload, payload), nil
}

func (r Runner) callMCPPruneTool(args map[string]any) (map[string]any, error) {
	if boolArg(args, "embedding_cache") {
		cfg, err := config.Load("")
		if err != nil {
			cfg = config.Defaults()
		}
		layout := platform.NewStateLayout(r.storeRoot)
		policy := intel.EmbeddingCachePolicyFromConfigEnv(cfg.Semantic.EmbeddingURL, layout.EmbeddingCacheDir, cfg.Semantic.EmbeddingCache)
		report, err := intel.PruneEmbeddingCache(policy.Dir, boolArg(args, "dry_run"), timeNowUTC(), policy)
		if err != nil {
			return nil, err
		}
		payload := map[string]any{"prune_report": report}
		return mcpToolResult(payload, payload), nil
	}
	pruneAll := boolArg(args, "all")
	olderThanHours, _ := intArg(args, "older_than_hours")
	if !pruneAll && olderThanHours <= 0 {
		return nil, errors.New("web_prune requires all=true, older_than_hours>0, or embedding_cache=true")
	}
	report, err := store.Prune(r.storeRoot, durationHours(olderThanHours), pruneAll, timeNowUTC())
	if err != nil {
		return nil, err
	}
	payload := map[string]any{"prune_report": report}
	return mcpToolResult(payload, payload), nil
}

func (r Runner) callMCPCrawlTool(args map[string]any) (map[string]any, error) {
	cfg, err := config.Load(stringArg(args, "config_path"))
	if err != nil {
		return nil, fmt.Errorf("load config: %w", err)
	}
	if err := applyMCPRetrievalEffort(args, &cfg); err != nil {
		return nil, err
	}
	session, targetSeedURL, err := sessionFromMCPArgs(args, cfg, stringArg(args, "seed_url"))
	if err != nil {
		return nil, err
	}
	resp, artifacts, err := r.executeCrawlWithSurface(cfg, session, coreservice.CrawlRequest{
		SeedURL:    targetSeedURL,
		Profile:    stringArg(args, "profile"),
		UserAgent:  stringArg(args, "user_agent"),
		MaxPages:   intDefault(args, "max_pages", 0),
		MaxDepth:   intDefault(args, "max_depth", 0),
		SameDomain: boolArg(args, "same_domain"),
		RenderMode: stringArg(args, "render"),
	}, "mcp")
	if err != nil {
		return nil, err
	}
	compact := compactCrawlResponse(resp, artifacts)
	// One canonical crawl shape: kind, summary, documents and stored_runs once.
	return mcpToolResult(jsonObjectMap(compact), compact), nil
}

func (r Runner) callMCPQueryTool(args map[string]any) (map[string]any, error) {
	seedURL := stringArg(args, "seed_url")
	discoveryMode := stringArg(args, "discovery_mode")
	if strings.TrimSpace(seedURL) == "" && strings.TrimSpace(strings.ToLower(discoveryMode)) != coreservice.QueryDiscoveryWeb {
		return nil, fmt.Errorf("web_query requires seed_url for stable use; seedless discovery is experimental and requires explicit discovery_mode=%q", coreservice.QueryDiscoveryWeb)
	}
	cfg, err := config.Load(stringArg(args, "config_path"))
	if err != nil {
		return nil, fmt.Errorf("load config: %w", err)
	}
	if err := applyMCPRetrievalEffort(args, &cfg); err != nil {
		return nil, err
	}
	session, targetSeedURL, err := sessionFromMCPArgs(args, cfg, seedURL)
	if err != nil {
		return nil, err
	}
	resp, artifacts, err := r.executeQueryWithSurface(cfg, session, coreservice.QueryRequest{
		Goal:               stringArg(args, "goal"),
		Assertion:          stringArg(args, "assertion"),
		ObserveAcquisition: boolArg(args, "observe_acquisition"),
		SeedURL:            targetSeedURL,
		Profile:            stringArg(args, "profile"),
		UserAgent:          stringArg(args, "user_agent"),
		DiscoveryMode:      discoveryMode,
		RenderMode:         stringArg(args, "render"),
	}, "mcp")
	if err != nil {
		return nil, err
	}
	compact := compactQueryResponse(resp)
	var diagnostics map[string]any
	if boolArg(args, "include_diagnostics") {
		diagnostics = map[string]any{
			"document":      resp.Document,
			"web_ir":        resp.WebIR,
			"result_pack":   resp.ResultPack,
			"agent_context": resp.AgentContext,
			"plan":          resp.Plan,
		}
	}
	return mcpCompactResult(compact, artifacts, diagnostics), nil
}

func (r Runner) callMCPReadTool(args map[string]any) (map[string]any, error) {
	cfg, err := config.Load(stringArg(args, "config_path"))
	if err != nil {
		return nil, fmt.Errorf("load config: %w", err)
	}
	if err := applyMCPRetrievalEffort(args, &cfg); err != nil {
		return nil, err
	}
	session, targetURL, err := sessionFromMCPArgs(args, cfg, stringArg(args, "url"))
	if err != nil {
		return nil, err
	}
	visual, err := visualRequestFromMCP(args, cfg, r.storeRoot, targetURL)
	if err != nil {
		return nil, err
	}
	resp, artifacts, err := r.executeReadWithSurface(cfg, session, coreservice.ReadRequest{
		URL:                targetURL,
		Objective:          stringArg(args, "objective"),
		Assertion:          stringArg(args, "assertion"),
		ObserveAcquisition: boolArg(args, "observe_acquisition"),
		Profile:            stringArg(args, "profile"),
		UserAgent:          stringArg(args, "user_agent"),
		RenderMode:         stringArg(args, "render"),
		Visual:             visual,
		Explore:            boolArg(args, "explore"),
	}, "mcp")
	if err != nil {
		return nil, err
	}
	compact := compactReadResponse(resp)
	var diagnostics map[string]any
	if boolArg(args, "include_diagnostics") {
		diagnostics = map[string]any{
			"document":      resp.Document,
			"web_ir":        resp.WebIR,
			"result_pack":   resp.ResultPack,
			"agent_context": resp.AgentContext,
		}
		if resp.DocumentExtraction != nil {
			diagnostics["document_extraction"] = resp.DocumentExtraction
		}
	}
	return mcpCompactResult(compact, artifacts, diagnostics), nil
}

// mcpCompactResult returns one canonical compact packet: content.text and
// structuredContent both derive from the same compact value, structuredContent
// adds only provenance references and optional nested diagnostics. Heavy
// duplicates (document, web_ir, result_pack, agent_context, plan) are never
// serialized twice on the default path.
func mcpCompactResult(compact any, paths artifactPaths, diagnostics map[string]any) map[string]any {
	payload := jsonObjectMap(compact)
	payload["trace_path"] = paths.TracePath
	payload["proof_path"] = paths.ProofPath
	payload["fingerprint_path"] = paths.FingerprintPath
	if len(diagnostics) > 0 {
		payload["diagnostics"] = diagnostics
	}
	return mcpToolResult(payload, compact)
}

func jsonObjectMap(value any) map[string]any {
	data, err := json.Marshal(value)
	if err != nil {
		return map[string]any{}
	}
	out := map[string]any{}
	if err := json.Unmarshal(data, &out); err != nil {
		return map[string]any{}
	}
	return out
}

func mcpTools() []mcpTool {
	return []mcpTool{
		mcpCrawlTool(),
		mcpQueryTool(),
		mcpReadTool(),
		mcpActTool(),
		mcpFetchTool(),
		mcpReplayTool(),
		mcpDiffTool(),
		mcpProofTool(),
		mcpPruneTool(),
		mcpMemoryTool(),
		mcpAnalyticsTool(),
	}
}

func mcpCrawlTool() mcpTool {
	return mcpTool{
		Name:        "web_crawl",
		Description: "Traverse linked pages starting from one seed URL. Returns one compact crawl packet (kind, summary, documents, stored_runs) with no duplicate representations.",
		InputSchema: schemaExamples(toolSchema(withSessionToolSchema(map[string]any{
			"seed_url":         map[string]any{"type": "string"},
			"profile":          map[string]any{"type": "string"},
			"user_agent":       map[string]any{"type": "string"},
			"max_pages":        map[string]any{"type": "integer"},
			"max_depth":        map[string]any{"type": "integer"},
			"same_domain":      map[string]any{"type": "boolean"},
			"retrieval_effort": retrievalEffortSchema(),
			"render":           renderModeSchema(),
		}), "seed_url"),
			map[string]any{"seed_url": "https://example.com/docs", "same_domain": true, "max_pages": 5, "max_depth": 1, "retrieval_effort": "standard"},
		),
	}
}

func mcpQueryTool() mcpTool {
	schema := toolSchema(withSessionToolSchema(map[string]any{
		"goal":       map[string]any{"type": "string", "description": "Retrieval objective or question to answer."},
		"seed_url":   map[string]any{"type": "string", "description": "Starting URL for stable use. same_site_links expands from this site. When discovery_mode=off, this must be the exact canonical page and must already exist. Omit only for explicit experimental web_search."},
		"profile":    map[string]any{"type": "string"},
		"user_agent": map[string]any{"type": "string"},
		"discovery_mode": map[string]any{
			"type":        "string",
			"enum":        []string{"same_site_links", "web_search", "off"},
			"description": "Discovery strategy. same_site_links = follow links from the seed site. off = do not expand beyond an exact verified seed URL. web_search = EXPERIMENTAL seedless public bootstrap and must be selected explicitly when seed_url is omitted; never choose it automatically.",
		},
		"assertion":           assertionSchema(),
		"observe_acquisition": acquisitionObservationSchema(),
		"retrieval_effort":    retrievalEffortSchema(),
		"render":              renderModeSchema(),
		"include_diagnostics": includeDiagnosticsSchema("document, web_ir, result_pack, agent_context and plan"),
	}), "goal")
	schema["anyOf"] = []any{
		map[string]any{"required": []string{"seed_url"}},
		map[string]any{
			"required": []string{"discovery_mode"},
			"properties": map[string]any{
				"discovery_mode": map[string]any{"const": coreservice.QueryDiscoveryWeb},
			},
		},
	}
	return mcpTool{
		Name:        "web_query",
		Description: "Plan and execute a goal-oriented query from a seed URL. Use same_site_links to expand from a seed site, and off only when seed_url is the exact canonical page. Seedless web_search is experimental, explicit opt-in, and must never be selected automatically. Default output is the compact packet plus trace_path/proof_path/fingerprint_path; set include_diagnostics=true to also receive the full document, web_ir, result_pack, agent_context and plan.",
		InputSchema: schemaExamples(schema,
			map[string]any{"goal": "Find authentication flow details", "seed_url": "https://agentclientprotocol.com/protocol/overview", "discovery_mode": "same_site_links"},
			map[string]any{"goal": "Read the verified initialize method page", "seed_url": "https://agentclientprotocol.com/protocol/initialization", "discovery_mode": "off"},
			map[string]any{"goal": "Inspect the full compiled packet", "seed_url": "https://agentclientprotocol.com/protocol/overview", "include_diagnostics": true},
		),
	}
}

func mcpReadTool() mcpTool {
	return mcpTool{
		Name:        "web_read",
		Description: "Read one known URL and return compact proof-carrying context first. HTML, text, JSON, XML and public PDFs with embedded text are supported. PDF reads add a versioned document_extraction object with raw_sha256, source_bytes, page counts, coverage, truncation and limits; chunks and proof spans carry page numbers. OCR is not supported and PDFs are never browser-rendered. Set visual=viewport|full|region to also capture a raster of the same rendered page: the packet then carries visual_capture with the file path, pixel size, coverage, tiles and any degradation; by default the image is annotated with an interactive map (boxes colored by action kind, numbered refs, legend) and visual_capture.interactive lists every control with ref, kind, name, href and rect so a text-only agent gets the same map. Set visual_ready to a CSS selector when the page paints late: the capture waits, within visual_ready_timeout_ms and the render deadline, until that selector matches a painted element, and visual_capture.readiness reports satisfied, reason, deadline_ms and waited_ms — an expired wait returns the frame explicitly unready instead of silently showing the loading state. Set viewport_width/viewport_height (1-4096 CSS px, both together) to pin the layout viewport before navigation, so responsive breakpoints render at the requested size for mobile-versus-desktop comparisons; the receipt reports the effective viewport. Set visual_layout=true for a bounded layout projection of the same frame (visible heading geometry and computed font, header/nav box, media state with occlusion and video crop evidence, rendered section outlines with vertical bounds, and selected image/media URLs grouped with their placements) in visual_capture.layout; visual_layout_limit bounds section/media/asset lists and visual_layout_headings raises the 12-heading default up to its documented cap, both reporting truncation. Set visual_output_dir to write artifacts beneath a caller-owned directory instead of the persistent state visual tree, reported in visual_capture.output with caller_owned and persistent_copies. Visual capture is evidence of what the page painted; it is never OCR and never part of ranking. Default output is the compact packet plus trace_path/proof_path/fingerprint_path; set include_diagnostics=true to also receive the full document, document_extraction, web_ir, result_pack and agent_context. Successful reads preserve proof, trace, local reuse evidence, and analytics metadata.",
		InputSchema: schemaExamples(toolSchema(withSessionToolSchema(map[string]any{
			"url":                     map[string]any{"type": "string"},
			"profile":                 map[string]any{"type": "string"},
			"objective":               map[string]any{"type": "string"},
			"assertion":               assertionSchema(),
			"observe_acquisition":     acquisitionObservationSchema(),
			"user_agent":              map[string]any{"type": "string"},
			"retrieval_effort":        retrievalEffortSchema(),
			"render":                  renderModeSchema(),
			"visual":                  visualModeSchema(),
			"visual_region":           visualRegionSchema(),
			"visual_selector":         visualSelectorSchema(),
			"visual_tiles":            visualTilesSchema(),
			"visual_annotate":         visualAnnotateSchema(),
			"visual_ready":            visualReadySchema(),
			"visual_ready_timeout_ms": visualReadyTimeoutSchema(),
			"viewport_width":          visualViewportSchema("width"),
			"viewport_height":         visualViewportSchema("height"),
			"visual_layout":           visualLayoutSchema(),
			"visual_layout_limit":     visualLayoutLimitSchema(),
			"visual_layout_headings":  visualLayoutHeadingsSchema(),
			"visual_output_dir":       visualOutputDirSchema(),
			"explore":                 map[string]any{"type": "boolean", "description": "Start a dialog session: persist the annotated map and return explore.id plus explore.refs. Then use web_act with that session id to click a ref, fill an input or scroll the viewport; the current map refs are what act accepts."},
			"include_diagnostics":     includeDiagnosticsSchema("document, document_extraction, web_ir, result_pack and agent_context"),
		}), "url"),
			map[string]any{"url": "https://example.com", "objective": "Extract pricing and policy details", "retrieval_effort": "standard"},
			map[string]any{"url": "https://example.com/sample.pdf", "objective": "Extract the title and first sentence from page one", "render": "off"},
			map[string]any{"url": "https://example.com", "objective": "Verify what the landing page shows above the fold", "visual": "viewport"},
			map[string]any{"url": "https://example.com/launch", "objective": "Capture the hero only once its media has painted", "visual": "viewport", "visual_ready": "#hero-content", "visual_ready_timeout_ms": 8000},
			map[string]any{"url": "https://example.com", "objective": "Compare the mobile layout at a phone breakpoint", "visual": "viewport", "viewport_width": 390, "viewport_height": 844},
			map[string]any{"url": "https://example.com/launch", "objective": "Compare the hero's typography and media state", "visual": "viewport", "visual_layout": true},
			map[string]any{"url": "https://example.com/docs", "objective": "Capture the whole documentation page and read it in tiles", "visual": "full"},
			map[string]any{"url": "https://example.com/pricing", "objective": "Look only at the comparison table", "visual": "region", "visual_selector": "#compare"},
			map[string]any{"url": "https://example.com", "objective": "Inspect the full compiled packet", "include_diagnostics": true},
			map[string]any{"url": "https://example.com", "objective": "Open a dialog session and act on its map", "visual": "viewport", "explore": true},
		),
	}
}

func mcpActTool() mcpTool {
	return mcpTool{
		Name:        "web_act",
		Description: "Act on one control of an explore session's current map and return the resulting page as a fresh read with a new annotated map. Actions are limited to refs the map declared: click a link/button, type into an input, or scroll the viewport by a bounded delta (scroll targets no control and mutates nothing). Ref is e1 from the current map, or the same phrase a person would use (bottone 1, button 2, campo 3), resolved against the stored map; a ref the current map no longer contains is refused with explore_ref_unknown, an element that vanished from the page with action_ref_stale, and a control that changed kind with action_target_changed, instead of clicking something else. Every act opens the session URL fresh and first rebuilds the transient page state the map was captured in by re-applying the journey steps recorded since the last navigation (open menus, toggles, typed fields, lazy-loaded content); the journey receipt reports what was rebuilt, what was skipped and why, and a replayed step that lands on a different page stops the rebuild with journey_diverge. The response carries action (what happened, before/after URL), journey (the state rebuild receipt) and explore (same session id, refs of the new map, milestone and chain counts). Cookie state is preserved only when the same navigation session is passed; a click that only mutates transient page state reports navigated=false. A responsive dialog keeps the CSS viewport it has been rendering in (the effective viewport of the creating read); pass viewport_width/viewport_height to pin a different bounded size for this action.",
		InputSchema: schemaExamples(toolSchema(withSessionToolSchema(map[string]any{
			"session_id":      map[string]any{"type": "string", "description": "explore.id returned by web_read with explore=true"},
			"action":          map[string]any{"type": "string", "enum": []string{"click", "type", "scroll"}, "description": "click a control, type text into an input, or scroll the viewport"},
			"ref":             map[string]any{"type": "string", "description": "e1 from the current map, or a kind and position such as bottone 1, link 2, campo 3; required for click and type, unused by scroll"},
			"text":            map[string]any{"type": "string", "description": "text to enter; required with action=type"},
			"submit":          map[string]any{"type": "boolean", "description": "press Enter after typing so the form submits in the same page state; ignored for click and scroll"},
			"scroll_px":       map[string]any{"type": "integer", "description": "vertical viewport delta in CSS pixels, positive scrolls down; required with action=scroll"},
			"config_path":     map[string]any{"type": "string", "description": "Optional Needle-X JSON config path."},
			"viewport_width":  map[string]any{"type": "integer", "description": "Pin the render's CSS viewport width in pixels (1-4096) for this action, with viewport_height. Omit both to keep the session's retained viewport (the dimensions the explore read rendered in), so a responsive comparison survives the dialog. The receipt's viewport_width/viewport_height report the effective size."},
			"viewport_height": map[string]any{"type": "integer", "description": "Pin the render's CSS viewport height in pixels (1-4096) for this action, with viewport_width. Omit both to keep the session's retained viewport."},
		}), "session_id", "action"),
			map[string]any{"session_id": "exp_261209120000abcd", "action": "click", "ref": "e4"},
			map[string]any{"session_id": "exp_261209120000abcd", "action": "click", "ref": "bottone 1"},
			map[string]any{"session_id": "exp_261209120000abcd", "action": "type", "ref": "campo 2", "text": "Milano"},
			map[string]any{"session_id": "exp_261209120000abcd", "action": "scroll", "scroll_px": 800},
		),
	}
}

func (r Runner) callMCPActTool(args map[string]any) (map[string]any, error) {
	cfg, err := config.Load(stringArg(args, "config_path"))
	if err != nil {
		return nil, fmt.Errorf("load config: %w", err)
	}
	sessionID := strings.TrimSpace(stringArg(args, "session_id"))
	stored, err := r.loadExploreSession(sessionID)
	if err != nil {
		return nil, err
	}
	session, _, err := sessionFromMCPArgs(args, cfg, stored.URL)
	if err != nil {
		return nil, err
	}
	scrollDY, _ := intArg(args, "scroll_px")
	action, err := actionFromSurfaces(stringArg(args, "action"), stringArg(args, "ref"), stringArg(args, "text"), boolArg(args, "submit"), scrollDY)
	if err != nil {
		return nil, err
	}
	viewportWidth, _ := intArg(args, "viewport_width")
	viewportHeight, _ := intArg(args, "viewport_height")
	visual, err := r.actVisualRequest(cfg, stored, viewportWidth, viewportHeight)
	if err != nil {
		return nil, err
	}
	resp, artifacts, err := r.executeReadWithSurface(cfg, session, coreservice.ReadRequest{
		URL:       stored.URL,
		SessionID: sessionID,
		Action:    action,
		Visual:    visual,
	}, "mcp")
	if err != nil {
		return nil, err
	}
	return mcpCompactResult(compactReadResponse(resp), artifacts, nil), nil
}

func mcpReplayTool() mcpTool {
	return mcpTool{
		Name:        "web_replay",
		Description: "Audit a stored trace by replaying its saved deterministic stages. Report which stages complete and whether the recorded run is deterministic. Use it to reproduce or diagnose an audited run; it does not fetch live content or repair a failed read.",
		InputSchema: schemaExamples(toolSchema(map[string]any{
			"trace_id": map[string]any{"type": "string", "description": "Stored trace identifier returned by a successful read, query, or crawl."},
		}, "trace_id"), map[string]any{"trace_id": "trace_123"}),
	}
}

func mcpDiffTool() mcpTool {
	return mcpTool{
		Name:        "web_diff",
		Description: "Audit two stored traces by comparing their recorded stages. Report which stages changed. Use it when two runs disagree or a source appears to have changed between runs; it does not rerun retrieval or prove that the live source changed.",
		InputSchema: schemaExamples(toolSchema(map[string]any{
			"trace_a": map[string]any{"type": "string", "description": "First stored trace identifier."},
			"trace_b": map[string]any{"type": "string", "description": "Second stored trace identifier, compared against trace_a."},
		}, "trace_a", "trace_b"), map[string]any{"trace_a": "trace_a", "trace_b": "trace_b"}),
	}
}

func mcpProofTool() mcpTool {
	schema := toolSchema(map[string]any{
		"trace_id": map[string]any{"type": "string", "description": "Stored trace identifier; use exactly one of trace_id, proof_id, or chunk_id."},
		"proof_id": map[string]any{"type": "string", "description": "Stored proof identifier; use exactly one of trace_id, proof_id, or chunk_id."},
		"chunk_id": map[string]any{"type": "string", "description": "Stored chunk identifier; use exactly one of trace_id, proof_id, or chunk_id."},
	})
	schema["anyOf"] = []any{
		map[string]any{"required": []string{"trace_id"}},
		map[string]any{"required": []string{"proof_id"}},
		map[string]any{"required": []string{"chunk_id"}},
	}
	return mcpTool{
		Name:        "web_proof",
		Description: "Load saved proof records by exactly one of trace_id, proof_id, or chunk_id. Return the source span and recorded transformations behind an excerpt. Use it to verify a citation; it does not fetch the live page or create evidence that was not recorded.",
		InputSchema: schemaExamples(schema, map[string]any{"chunk_id": "chk_123"}, map[string]any{"trace_id": "trace_123"}),
	}
}

func mcpPruneTool() mcpTool {
	return mcpTool{
		Name:        "web_prune",
		Description: "Operator-only destructive maintenance. Remove local traces, proofs, fingerprints, genome files, and visual artifacts older than older_than_hours, or all of them with all=true. Set embedding_cache=true to target only disposable PAL embedding cache files; combine it with dry_run=true to preview. Never call during ordinary research.",
		InputSchema: func() map[string]any {
			schema := toolSchema(map[string]any{
				"all":              map[string]any{"type": "boolean", "description": "Remove all matching local artifacts instead of using an age threshold."},
				"older_than_hours": map[string]any{"type": "integer", "minimum": 1, "description": "Remove matching local artifacts older than this many hours."},
				"embedding_cache":  map[string]any{"type": "boolean", "description": "When true, target only PAL embedding cache files under NEEDLEX_HOME/data/embeddings/cache."},
				"dry_run":          map[string]any{"type": "boolean", "description": "When used with embedding_cache=true, report matching/reclaimable files without deleting them."},
			})
			schema["anyOf"] = []map[string]any{
				{"required": []string{"all"}, "properties": map[string]any{"all": map[string]any{"const": true}}},
				{"required": []string{"older_than_hours"}},
				{"required": []string{"embedding_cache"}, "properties": map[string]any{"embedding_cache": map[string]any{"const": true}}},
			}
			return schemaExamples(schema, map[string]any{"older_than_hours": 24}, map[string]any{"embedding_cache": true, "dry_run": true})
		}(),
	}
}

func (r Runner) callMCPMemoryTool(args map[string]any) (map[string]any, error) {
	switch strings.TrimSpace(stringArg(args, "action")) {
	case "stats":
		return r.callMCPMemoryStatsTool(args)
	case "search":
		return r.callMCPMemorySearchTool(args)
	case "prune":
		return r.callMCPMemoryPruneTool(args)
	case "export":
		return r.callMCPMemoryExportTool(args)
	case "import":
		return r.callMCPMemoryImportTool(args)
	case "rebuild_index":
		return r.callMCPMemoryRebuildIndexTool(args)
	default:
		return nil, fmt.Errorf("memory requires action: stats, search, prune, export, import, or rebuild_index")
	}
}

func mcpMemoryTool() mcpTool {
	return mcpTool{
		Name:        "memory",
		Description: "Advanced non-core Discovery Memory control. Use only when explicitly inspecting or maintaining Needle-X local semantic memory; normal web retrieval already uses memory automatically. Actions: stats shows counts/freshness; search checks local semantic recall; prune applies retention policy; export/import move canonical JSONL rows; rebuild_index refreshes acceleration state and can force semantic re-embedding.",
		InputSchema: schemaExamples(toolSchema(map[string]any{
			"action": map[string]any{
				"type":        "string",
				"enum":        []string{"stats", "search", "prune", "export", "import", "rebuild_index"},
				"description": "Required operation. Prefer stats or search for debugging; prune/export/import/rebuild_index are maintenance actions.",
			},
			"query":            map[string]any{"type": "string", "description": "Semantic query for action=search."},
			"limit":            map[string]any{"type": "integer", "description": "Maximum rows for action=search."},
			"domain_hints":     map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Optional host/domain hints for action=search."},
			"out_dir":          map[string]any{"type": "string", "description": "Destination directory for action=export."},
			"in_dir":           map[string]any{"type": "string", "description": "Source directory for action=import."},
			"force_embeddings": map[string]any{"type": "boolean", "description": "For action=rebuild_index only: recompute memory embeddings before rebuilding acceleration state."},
			"config_path":      map[string]any{"type": "string", "description": "Optional Needle-X JSON config path."},
		}, "action"),
			map[string]any{"action": "stats"},
			map[string]any{"action": "search", "query": "playwright installation", "limit": 5},
			map[string]any{"action": "export", "out_dir": "needlex-discovery-export"},
		),
	}
}

func (r Runner) callMCPMemoryStatsTool(args map[string]any) (map[string]any, error) {
	cfg, err := config.Load(stringArg(args, "config_path"))
	if err != nil {
		return nil, fmt.Errorf("load config: %w", err)
	}
	stats, err := r.loadMemoryStats(cfg)
	if err != nil {
		return nil, err
	}
	compact := compactStats(stats)
	return mcpToolResult(compactPayload(map[string]any{
		"kind":  "memory_stats",
		"stats": compact,
	}), compact), nil
}

func (r Runner) callMCPMemorySearchTool(args map[string]any) (map[string]any, error) {
	cfg, err := config.Load(stringArg(args, "config_path"))
	if err != nil {
		return nil, fmt.Errorf("load config: %w", err)
	}
	limit := intDefault(args, "limit", 5)
	query := stringArg(args, "query")
	domainHints, err := stringListArg(args, "domain_hints")
	if err != nil {
		return nil, err
	}
	candidates, err := r.searchMemory(cfg, query, limit, domainHints)
	if err != nil {
		return nil, err
	}
	items := compactMemoryCandidates(candidates)
	compact := map[string]any{
		"kind":       "memory_search",
		"query":      query,
		"candidates": items,
	}
	return mcpToolResult(compactPayload(compact), compact), nil
}

func (r Runner) callMCPMemoryPruneTool(args map[string]any) (map[string]any, error) {
	cfg, err := config.Load(stringArg(args, "config_path"))
	if err != nil {
		return nil, fmt.Errorf("load config: %w", err)
	}
	before, after, policy, err := r.pruneMemory(cfg)
	if err != nil {
		return nil, err
	}
	removed := map[string]int{
		"documents":  before.DocumentCount - after.DocumentCount,
		"edges":      before.EdgeCount - after.EdgeCount,
		"embeddings": before.EmbeddingCount - after.EmbeddingCount,
	}
	compact := map[string]any{
		"kind":    "memory_prune",
		"before":  compactStats(before),
		"after":   compactStats(after),
		"removed": removed,
	}
	payload := compactPayload(compact)
	payload["policy"] = policy
	return mcpToolResult(payload, compact), nil
}

func (r Runner) callMCPMemoryExportTool(args map[string]any) (map[string]any, error) {
	cfg, err := config.Load(stringArg(args, "config_path"))
	if err != nil {
		return nil, fmt.Errorf("load config: %w", err)
	}
	outDir := stringArg(args, "out_dir")
	if outDir == "" {
		return nil, fmt.Errorf("memory_export requires out_dir")
	}
	exported, err := r.exportMemory(cfg, outDir)
	if err != nil {
		return nil, err
	}
	compact := map[string]any{
		"kind":   "memory_export",
		"export": exported,
	}
	return mcpToolResult(compactPayload(compact), compact), nil
}

func (r Runner) callMCPMemoryImportTool(args map[string]any) (map[string]any, error) {
	cfg, err := config.Load(stringArg(args, "config_path"))
	if err != nil {
		return nil, fmt.Errorf("load config: %w", err)
	}
	inDir := stringArg(args, "in_dir")
	if inDir == "" {
		return nil, fmt.Errorf("memory_import requires in_dir")
	}
	imported, err := r.importMemory(cfg, inDir)
	if err != nil {
		return nil, err
	}
	compact := map[string]any{
		"kind":   "memory_import",
		"import": imported,
	}
	return mcpToolResult(compactPayload(compact), compact), nil
}

func (r Runner) callMCPMemoryRebuildIndexTool(args map[string]any) (map[string]any, error) {
	cfg, err := config.Load(stringArg(args, "config_path"))
	if err != nil {
		return nil, fmt.Errorf("load config: %w", err)
	}
	refresh := memory.EmbeddingRefreshStats{}
	if boolArg(args, "force_embeddings") {
		var err error
		refresh, err = r.refreshMemoryEmbeddings(cfg, true)
		if err != nil {
			return nil, err
		}
	}
	stats, err := r.rebuildMemoryIndex(cfg)
	if err != nil {
		return nil, err
	}
	compact := map[string]any{
		"kind":              "memory_rebuild_index",
		"stats":             compactStats(stats),
		"embedding_refresh": refresh,
	}
	return mcpToolResult(compactPayload(compact), compact), nil
}

func (r Runner) callMCPAnalyticsTool(args map[string]any) (map[string]any, error) {
	switch strings.TrimSpace(stringArg(args, "action")) {
	case "stats":
		return r.callMCPAnalyticsStatsTool(args)
	case "recent_runs":
		return r.callMCPAnalyticsRecentRunsTool(args)
	case "value_report":
		return r.callMCPAnalyticsValueReportTool(args)
	case "hosts":
		return r.callMCPAnalyticsHostsTool(args)
	case "providers":
		return r.callMCPAnalyticsProvidersTool(args)
	case "failures":
		return r.callMCPAnalyticsFailuresTool(args)
	case "daily":
		return r.callMCPAnalyticsDailyTool(args)
	case "export":
		return r.callMCPAnalyticsExportTool(args)
	default:
		return nil, fmt.Errorf("analytics requires action: stats, recent_runs, value_report, hosts, providers, failures, daily, or export")
	}
}

func mcpAnalyticsTool() mcpTool {
	return mcpTool{
		Name:        "analytics",
		Description: "Advanced non-core Analytics PAL control. Use only for diagnostics, value reporting, or maintenance; normal web_read/web_query/web_crawl record analytics automatically. Actions: value_report is the user-facing WOW report; stats/recent_runs are quick diagnostics; hosts/providers/failures/daily are maintainer rollups; export writes full analytics artifacts.",
		InputSchema: schemaExamples(toolSchema(map[string]any{
			"action": map[string]any{
				"type":        "string",
				"enum":        []string{"stats", "recent_runs", "value_report", "hosts", "providers", "failures", "daily", "export"},
				"description": "Required operation. Prefer value_report for product value, stats/recent_runs for quick debug, failures/providers for reliability analysis.",
			},
			"limit":   map[string]any{"type": "integer", "description": "Maximum rows for recent_runs, hosts, providers, failures, or daily."},
			"out_dir": map[string]any{"type": "string", "description": "Destination directory for action=export."},
		}, "action"),
			map[string]any{"action": "value_report"},
			map[string]any{"action": "recent_runs", "limit": 10},
			map[string]any{"action": "failures", "limit": 20},
			map[string]any{"action": "export", "out_dir": "needlex-analytics-export"},
		),
	}
}

func (r Runner) callMCPAnalyticsStatsTool(_ map[string]any) (map[string]any, error) {
	stats, err := r.analyticsStore(r.storeRoot).Stats(context.Background())
	if err != nil {
		return nil, err
	}
	compact := map[string]any{
		"kind":  "analytics_stats",
		"stats": stats,
	}
	return mcpToolResult(compactPayload(compact), compact), nil
}

func (r Runner) callMCPAnalyticsRecentRunsTool(args map[string]any) (map[string]any, error) {
	runs, err := r.analyticsStore(r.storeRoot).RecentRuns(context.Background(), intDefault(args, "limit", analyticsRecentLimit))
	if err != nil {
		return nil, err
	}
	compact := map[string]any{
		"kind": "analytics_recent_runs",
		"runs": runs,
	}
	return mcpToolResult(compactPayload(compact), compact), nil
}

func (r Runner) callMCPAnalyticsValueReportTool(_ map[string]any) (map[string]any, error) {
	report, err := r.analyticsStore(r.storeRoot).ValueReport(context.Background())
	if err != nil {
		return nil, err
	}
	compact := map[string]any{
		"kind":   "analytics_value_report",
		"report": report,
	}
	return mcpToolResult(compactPayload(compact), compact), nil
}

func (r Runner) callMCPAnalyticsHostsTool(args map[string]any) (map[string]any, error) {
	hosts, err := r.analyticsStore(r.storeRoot).Hosts(context.Background(), intDefault(args, "limit", analyticsRollupLimit))
	if err != nil {
		return nil, err
	}
	compact := map[string]any{
		"kind":  "analytics_hosts",
		"hosts": hosts,
	}
	return mcpToolResult(compactPayload(compact), compact), nil
}

func (r Runner) callMCPAnalyticsProvidersTool(args map[string]any) (map[string]any, error) {
	providers, err := r.analyticsStore(r.storeRoot).Providers(context.Background(), intDefault(args, "limit", analyticsRollupLimit))
	if err != nil {
		return nil, err
	}
	compact := map[string]any{
		"kind":      "analytics_providers",
		"providers": providers,
	}
	return mcpToolResult(compactPayload(compact), compact), nil
}

func (r Runner) callMCPAnalyticsFailuresTool(args map[string]any) (map[string]any, error) {
	failures, err := r.analyticsStore(r.storeRoot).Failures(context.Background(), intDefault(args, "limit", analyticsRollupLimit))
	if err != nil {
		return nil, err
	}
	compact := map[string]any{
		"kind":     "analytics_failures",
		"failures": failures,
	}
	return mcpToolResult(compactPayload(compact), compact), nil
}

func (r Runner) callMCPAnalyticsDailyTool(args map[string]any) (map[string]any, error) {
	days, err := r.analyticsStore(r.storeRoot).Daily(context.Background(), intDefault(args, "limit", analyticsDailyLimit))
	if err != nil {
		return nil, err
	}
	compact := map[string]any{
		"kind": "analytics_daily",
		"days": days,
	}
	return mcpToolResult(compactPayload(compact), compact), nil
}

func (r Runner) callMCPAnalyticsExportTool(args map[string]any) (map[string]any, error) {
	outDir := stringArg(args, "out_dir")
	if outDir == "" {
		return nil, fmt.Errorf("analytics_export requires out_dir")
	}
	exported, err := r.analyticsStore(r.storeRoot).ExportJSON(context.Background(), outDir)
	if err != nil {
		return nil, err
	}
	compact := map[string]any{
		"kind":   "analytics_export",
		"export": exported,
	}
	return mcpToolResult(compactPayload(compact), compact), nil
}

func compactPayload(compact map[string]any) map[string]any {
	payload := make(map[string]any, len(compact)+1)
	for key, value := range compact {
		payload[key] = value
	}
	payload["compact"] = compact
	return payload
}

func stringListArg(args map[string]any, key string) ([]string, error) {
	raw, ok := args[key]
	if !ok || raw == nil {
		return nil, nil
	}
	switch typed := raw.(type) {
	case []any:
		out := make([]string, 0, len(typed))
		for _, item := range typed {
			value, ok := item.(string)
			if !ok {
				return nil, fmt.Errorf("%s must be an array of strings", key)
			}
			if strings.TrimSpace(value) != "" {
				out = append(out, strings.TrimSpace(value))
			}
		}
		return out, nil
	case []string:
		return typed, nil
	default:
		return nil, fmt.Errorf("%s must be an array of strings", key)
	}
}

func toolSchema(properties map[string]any, required ...string) map[string]any {
	schema := map[string]any{
		"type":                 "object",
		"properties":           properties,
		"additionalProperties": false,
	}
	if len(required) > 0 {
		schema["required"] = required
	}
	return schema
}

func schemaExamples(schema map[string]any, examples ...map[string]any) map[string]any {
	if len(examples) == 0 {
		return schema
	}
	schema["examples"] = examples
	return schema
}

func intDefault(args map[string]any, key string, fallback int) int {
	value, ok := intArg(args, key)
	if !ok {
		return fallback
	}
	return value
}

// Assertion is an optional, source-scoped audit after retrieval; never a truth score.
const assertionHelp = "Optional explicit factual statement to assess against a semantically selected evidence unit. Requires local decision observation; reports disabled/unavailable otherwise. Advisory only: does not change content or certify truth. Omit for an ordinary read."

func assertionSchema() map[string]any {
	return map[string]any{"type": "string", "description": assertionHelp}
}

const (
	observeAcquisitionDefault  = false
	acquisitionObservationHelp = "Optional experimental acquisition-route observation. Requires an objective/goal and local decision observation. Runs after retrieval against the original HTTP snapshot; the unqualified proposal never changes actions, strict modes, content or proofs. Omit for ordinary reads."
)

func acquisitionObservationSchema() map[string]any {
	return map[string]any{"type": "boolean", "default": observeAcquisitionDefault, "description": acquisitionObservationHelp}
}

const includeDiagnosticsDefault = false

func includeDiagnosticsSchema(diagnosticsFields string) map[string]any {
	return map[string]any{
		"type":    "boolean",
		"default": includeDiagnosticsDefault,
		"description": "When true, structuredContent also carries a nested diagnostics object with the full " + diagnosticsFields +
			". Default false keeps structuredContent on the compact packet plus trace_path/proof_path/fingerprint_path, so an agent never has to receive duplicate bulky payloads by default.",
	}
}
