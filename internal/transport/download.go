package transport

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"io"
	"strings"

	"github.com/josepavese/needlex/internal/config"
	"github.com/josepavese/needlex/internal/pipeline"
	"github.com/josepavese/needlex/internal/platform"
)

const (
	downloadUsage = "needlex fetch <url> [url...] [--config path] [--out-dir NEW_DIR] [--assets] [--asset-origin ORIGIN]... [--media-tracks] [--max-bytes N] [--session path] [--header NAME:VALUE]... [--cookie NAME=VALUE]... [--browser-profile DIR] [--browser-profile-name NAME]"
	webFetchTool  = "web_fetch"
)

func (r Runner) runFetch(args []string, stdout, stderr io.Writer) int {
	for _, arg := range args {
		for _, flagName := range []string{"render-cookie-origin", "render-header-origin"} {
			if arg == "-"+flagName || arg == "--"+flagName ||
				strings.HasPrefix(arg, "-"+flagName+"=") || strings.HasPrefix(arg, "--"+flagName+"=") {
				fmt.Fprintln(stderr, "fetch: render_cookie_origins and render_header_origins apply only to rendered reads (read, query, crawl, act); fetch does not render")
				return 2
			}
		}
	}
	fs := flag.NewFlagSet("fetch", flag.ContinueOnError)
	fs.SetOutput(stderr)
	fs.Usage = func() {
		writeUsage(fs.Output(), downloadUsage, "Save original HTTP(S) response bytes and print file paths as JSON. Two to eight URLs run as one bounded parallel batch: the result is one row per input URL, in input order, so failed items can be retried alone. Batch items write per-item directories under the managed downloads directory (--out-dir and per-request options need the single form). This HTTP-only surface does not render and does not accept render_cookie_origins or render_header_origins; use read, query, crawl or act for rendered pages.")
		fs.PrintDefaults()
	}
	var request pipeline.DownloadRequest
	var destination, configPath string
	var session sessionFlags
	fs.StringVar(&configPath, "config", "", "path to JSON config file")
	session.register(fs)
	fs.StringVar(&destination, "out-dir", "", "new output directory (default: a new directory under NEEDLEX_HOME/downloads)")
	fs.BoolVar(&request.Assets, "assets", false, "also download linked stylesheets, scripts, images, fonts, media and other binary assets")
	fs.BoolVar(&request.MediaTracks, "media-tracks", false, "add a bounded metadata-only media-track summary (audio present/absent/unknown) tied to each saved artifact digest")
	fs.Func("asset-origin", "allow an additional asset origin; repeat for multiple origins", func(origin string) error {
		request.AssetOrigins = append(request.AssetOrigins, origin)
		return nil
	})
	fs.Int64Var(&request.MaxBytes, "max-bytes", pipeline.DefaultDownloadMaxBytes, "maximum bytes for the entire download")
	if err := fs.Parse(normalizeArgs(fs, args)); err != nil {
		if errors.Is(err, flag.ErrHelp) {
			return 0
		}
		return 2
	}
	if fs.NArg() < 1 || fs.NArg() > pipeline.MaxDownloadBatchItems {
		fmt.Fprintf(stderr, "fetch: 1 to %d URLs per call, got %d\n", pipeline.MaxDownloadBatchItems, fs.NArg())
		writeUsage(stderr, downloadUsage)
		return 2
	}
	if request.MaxBytes <= 0 {
		fmt.Fprintln(stderr, "fetch: --max-bytes must be positive")
		return 2
	}
	if fs.NArg() > 1 && strings.TrimSpace(destination) != "" {
		fmt.Fprintln(stderr, "fetch: a batch writes per-item directories under the managed downloads directory; use the single-URL form for --out-dir")
		return 2
	}
	cfg, ok := r.loadConfigOrExit(configPath, stderr)
	if !ok {
		return 1
	}
	ctx, cancel := context.WithCancel(context.Background())
	defer cancel()
	stop := platform.WatchShutdown(cancel)
	defer stop()
	r.operationContext = ctx
	if fs.NArg() > 1 {
		requests := make([]pipeline.DownloadRequest, 0, fs.NArg())
		for _, rawURL := range fs.Args() {
			sessionRuntime, targetURL, loadErr := session.load(cfg, rawURL)
			if loadErr != nil {
				fmt.Fprintf(stderr, "fetch: code=%s error=%v\n", pipeline.DownloadErrorCode(loadErr), loadErr)
				return 1
			}
			if sessionRuntime != nil && (sessionRuntime.HasRenderCookieOrigins() || sessionRuntime.HasRenderHeaderOrigins()) {
				fmt.Fprintln(stderr, "fetch: render_cookie_origins and render_header_origins apply only to rendered reads (read, query, crawl, act); fetch does not render")
				return 2
			}
			item := request
			item.URL = targetURL
			item.Session = sessionRuntime
			item.Egress = platform.NewEgress(cfg.EgressPolicy())
			requests = append(requests, item)
		}
		batch, err := r.downloadBatch(requests)
		if err != nil {
			fmt.Fprintf(stderr, "fetch: code=%s error=%v\n", pipeline.DownloadErrorCode(err), err)
			return 1
		}
		// The rows are the batch contract; the exit code also tells a shell
		// that some items failed so their URLs can be retried alone.
		if code := r.writeJSON(stdout, stderr, "fetch", batch); code != 0 {
			return code
		}
		if batch.Failed > 0 {
			return 1
		}
		return 0
	}
	sessionRuntime, targetURL, err := session.load(cfg, fs.Arg(0))
	if err != nil {
		fmt.Fprintf(stderr, "fetch: code=%s error=%v\n", pipeline.DownloadErrorCode(err), err)
		return 1
	}
	if sessionRuntime != nil && (sessionRuntime.HasRenderCookieOrigins() || sessionRuntime.HasRenderHeaderOrigins()) {
		fmt.Fprintln(stderr, "fetch: render_cookie_origins and render_header_origins apply only to rendered reads (read, query, crawl, act); fetch does not render")
		return 2
	}
	request.URL = targetURL
	request.Session = sessionRuntime
	request.Egress = platform.NewEgress(cfg.EgressPolicy())
	result, err := r.download(request, destination)
	if err != nil {
		fmt.Fprintf(stderr, "fetch: code=%s error=%v\n", pipeline.DownloadErrorCode(err), err)
		return 1
	}
	return r.writeJSON(stdout, stderr, "fetch", result)
}

func (r Runner) download(request pipeline.DownloadRequest, destination string) (pipeline.DownloadResult, error) {
	parent := r.operationContext
	if parent == nil {
		parent = context.Background()
	}
	ctx, cancel := context.WithTimeout(parent, pipeline.DefaultDownloadTimeout)
	defer cancel()
	managedDirectory := platform.NewStateLayout(r.storeRoot).DownloadsDir
	return pipeline.Download(ctx, request, func() (platform.DownloadDirectory, error) {
		return platform.NewDownloadDirectory(managedDirectory, destination)
	})
}

// downloadBatch runs independent downloads with a bounded overlap. Every item
// gets its own managed directory and the exact single-download contract; the
// batch only schedules them and reports outcomes in input order.
func (r Runner) downloadBatch(requests []pipeline.DownloadRequest) (pipeline.DownloadBatchResult, error) {
	parent := r.operationContext
	if parent == nil {
		parent = context.Background()
	}
	managedDirectory := platform.NewStateLayout(r.storeRoot).DownloadsDir
	return pipeline.DownloadBatch(parent, requests, func() (platform.DownloadDirectory, error) {
		return platform.NewDownloadDirectory(managedDirectory, "")
	})
}

func (r Runner) callMCPFetchTool(args map[string]any) (map[string]any, error) {
	if value := args["assets"]; value != nil {
		if _, ok := value.(bool); !ok {
			return nil, errors.New("assets must be a boolean")
		}
	}
	origins, err := stringListArg(args, "asset_origins")
	if err != nil {
		return nil, err
	}
	mediaTracks := false
	if value := args["media_tracks"]; value != nil {
		flag, ok := value.(bool)
		if !ok {
			return nil, errors.New("media_tracks must be a boolean")
		}
		mediaTracks = flag
	}
	var maxBytes int
	if args["max_bytes"] != nil {
		var ok bool
		if maxBytes, ok = intArg(args, "max_bytes"); !ok || maxBytes <= 0 {
			return nil, errors.New("max_bytes must be a positive integer")
		}
	}
	cfg, err := config.Load("")
	if err != nil {
		return nil, fmt.Errorf("load config: %w", err)
	}
	urls, err := stringListArg(args, "urls")
	if err != nil {
		return nil, err
	}
	single := strings.TrimSpace(stringArg(args, "url"))
	if single != "" && len(urls) > 0 {
		return nil, errors.New("web_fetch takes exactly one of url or urls")
	}
	if single == "" && len(urls) == 0 {
		return nil, errors.New("web_fetch requires url for one download or urls for a bounded batch")
	}
	egress := platform.NewEgress(cfg.EgressPolicy())
	if len(urls) > 0 {
		if len(urls) < 2 || len(urls) > pipeline.MaxDownloadBatchItems {
			return nil, fmt.Errorf("urls must carry 2 to %d items; use url for a single download", pipeline.MaxDownloadBatchItems)
		}
		requests := make([]pipeline.DownloadRequest, 0, len(urls))
		for _, rawURL := range urls {
			itemSession, targetURL, sessionErr := sessionFromMCPArgs(args, cfg, rawURL)
			if sessionErr != nil {
				return nil, sessionErr
			}
			if itemSession != nil && (itemSession.HasRenderCookieOrigins() || itemSession.HasRenderHeaderOrigins()) {
				return nil, errors.New("render_cookie_origins and render_header_origins apply only to rendered reads (web_read, web_query, web_crawl, web_act); web_fetch does not render")
			}
			requests = append(requests, pipeline.DownloadRequest{
				URL: targetURL, Assets: boolArg(args, "assets"),
				AssetOrigins: origins, MaxBytes: int64(maxBytes), Session: itemSession,
				MediaTracks: mediaTracks,
				Egress:      egress,
			})
		}
		batch, err := r.downloadBatch(requests)
		if err != nil {
			return nil, fmt.Errorf("fetch failed: code=%s: %w", pipeline.DownloadErrorCode(err), err)
		}
		return mcpToolResult(map[string]any{"kind": "raw_download_batch", "download_batch": batch}, nil), nil
	}
	session, targetURL, err := sessionFromMCPArgs(args, cfg, single)
	if err != nil {
		return nil, err
	}
	if session != nil && (session.HasRenderCookieOrigins() || session.HasRenderHeaderOrigins()) {
		return nil, errors.New("render_cookie_origins and render_header_origins apply only to rendered reads (web_read, web_query, web_crawl, web_act); web_fetch does not render")
	}
	result, err := r.download(pipeline.DownloadRequest{
		URL: targetURL, Assets: boolArg(args, "assets"),
		AssetOrigins: origins, MaxBytes: int64(maxBytes), Session: session,
		MediaTracks: mediaTracks,
		Egress:      egress,
	}, "")
	if err != nil {
		return nil, fmt.Errorf("fetch failed: code=%s: %w", pipeline.DownloadErrorCode(err), err)
	}
	payload := map[string]any{"kind": "raw_download", "download": result}
	return mcpToolResult(payload, nil), nil
}

func mcpFetchTool() mcpTool {
	schema := toolSchema(withSessionToolSchema(map[string]any{
		"url":           map[string]any{"type": "string", "description": "Absolute HTTP(S) URL of the page or file."},
		"urls":          map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Bounded batch of 2-8 independent absolute HTTP(S) URLs, downloaded with a small overlap (at most 4 transfers in flight). The result is one row per input URL, in input order, each with its own outcome and artifact reference, so a caller can retry exactly the failed items. Each item runs the single-download contract (same policy, timeout, cancellation, per-item max_bytes and per-item file cleanup); a failed item never affects the others. Mutually exclusive with url."},
		"assets":        map[string]any{"type": "boolean", "default": false, "description": "Also download directly linked CSS, JavaScript, images, fonts, media and other binary assets from HTML. Only the final page origin and explicitly allowed origins are fetched."},
		"asset_origins": map[string]any{"type": "array", "items": map[string]any{"type": "string"}, "description": "Extra asset origins (scheme, host and optional port), for example a trusted CDN. Requires assets=true."},
		"max_bytes":     map[string]any{"type": "integer", "minimum": 1, "default": pipeline.DefaultDownloadMaxBytes, "description": "Maximum total bytes for the page and all downloaded assets. A failed download discards its files."},
		"media_tracks":  map[string]any{"type": "boolean", "default": false, "description": "Add a bounded metadata-only media-track summary to each saved artifact, tied to its SHA-256 digest. It distinguishes audio present, audio absent and unknown/unsupported/invalid, so a malformed or truncated MP4 is never reported as audio-free. Existing callers that omit it keep the same receipt."},
	}), "url")
	schema["anyOf"] = []any{
		map[string]any{"required": []string{"url"}},
		map[string]any{"required": []string{"urls"}},
	}
	// Fetch is HTTP-only; do not advertise render options it rejects.
	delete(schema["properties"].(map[string]any), "render_cookie_origins")
	delete(schema["properties"].(map[string]any), "render_header_origins")
	return mcpTool{
		Name:        webFetchTool,
		Description: "Download the original HTTP response body, including binary files, to the local Needle-X downloads directory. Returns file paths and HTTP metadata. Use for exact bytes; use web_read for evidence. Pass media_tracks=true for a bounded metadata-only MP4 track summary tied to the artifact digest (audio present/absent/unknown). Pass urls for a bounded parallel batch of 2-8 independent downloads (one result row per input URL, in input order). This tool does not render, so render_cookie_origins and render_header_origins are not accepted.",
		InputSchema: schemaExamples(schema, map[string]any{"url": "https://example.com", "assets": true}, map[string]any{"urls": []string{"https://example.com/a.zip", "https://example.com/b.zip"}}),
	}
}
