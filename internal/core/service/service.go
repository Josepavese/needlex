package service

import (
	"context"
	"fmt"
	"net/http"
	"strings"
	"time"

	"github.com/josepavese/needlex/internal/config"
	"github.com/josepavese/needlex/internal/core"
	"github.com/josepavese/needlex/internal/core/fetchpolicy"
	"github.com/josepavese/needlex/internal/core/webirbuilder"
	"github.com/josepavese/needlex/internal/intel"
	"github.com/josepavese/needlex/internal/pipeline"
	"github.com/josepavese/needlex/internal/platform"
	"github.com/josepavese/needlex/internal/proof"
	"github.com/josepavese/needlex/internal/rendering"
	"github.com/josepavese/needlex/internal/store"
)

type ReadRequest struct {
	URL, Objective, Assertion, Profile, UserAgent string
	FetchProfile, FetchRetryProfile               string
	ForceLane                                     int
	RenderHint                                    bool
	RenderMode                                    string
	AgentReadableMode                             string
	StableFingerprints                            []string
	ObserveAcquisition                            bool
	// Visual asks for a raster of the same render, kept as separate evidence
	// from the compiled text.
	Visual rendering.VisualRequest
	// Explore persists the captured map as a session an agent can act on.
	Explore bool
	// SessionID continues a session started by Explore.
	SessionID string
	// Action is executed on the stored map before the page is read.
	Action *rendering.ActionRequest
	// Replay carries the journey steps whose transient page state is rebuilt
	// before Action, so the action lands in the map it was chosen from.
	Replay []rendering.ActionRequest
}

type ReadResponse struct {
	Document           core.Document            `json:"document"`
	DocumentExtraction *core.DocumentExtraction `json:"document_extraction,omitempty"`
	WebIR              core.WebIR               `json:"web_ir"`
	ResultPack         core.ResultPack          `json:"result_pack"`
	AgentContext       AgentContext             `json:"agent_context,omitempty"`
	ProofRecords       []proof.ProofRecord      `json:"proof_records"`
	Trace              proof.RunTrace           `json:"trace"`
	Replay             proof.ReplayReport       `json:"replay"`
	Visual             *rendering.VisualCapture `json:"visual_capture,omitempty"`
	Explore            *ExploreView             `json:"explore,omitempty"`
	Action             *rendering.ActionResult  `json:"action,omitempty"`
	Journey            *rendering.ReplayResult  `json:"journey,omitempty"`
	acquisitionPage    *pipeline.RawPage
	acquisitionBudget  *time.Duration
}

type Service struct {
	cfg                 config.Config
	httpClient          *http.Client
	acquirer            pipeline.Acquirer
	reducer             pipeline.Reducer
	segmenter           pipeline.Segmenter
	renderer            rendering.Renderer
	runtime             intel.ModelRuntime
	semantic            intel.SemanticAligner
	decisionObserver    intel.DecisionObserver
	acquisitionObserver intel.AcquisitionObserver
	now                 func() time.Time
	storeRoot           string
	webDiscoverBaseURL  string
	discoveryProviders  store.DiscoveryProviderStateStore
	explore             *store.ExploreStore
}

func New(cfg config.Config, client *http.Client) (*Service, error) {
	return NewWithStateRoot(cfg, client, platform.DefaultStateRoot())
}

func NewWithStateRoot(cfg config.Config, client *http.Client, storeRoot string) (*Service, error) {
	return NewWithRenderer(cfg, client, storeRoot, rendering.New(cfg.Render, cfg.EgressPolicy()))
}

// NewWithRenderer borrows a renderer whose lifetime belongs to the caller.
func NewWithRenderer(cfg config.Config, client *http.Client, storeRoot string, renderer rendering.Renderer) (*Service, error) {
	if err := cfg.Validate(); err != nil {
		return nil, err
	}
	cleanRoot := strings.TrimSpace(storeRoot)
	if cleanRoot == "" {
		cleanRoot = platform.DefaultStateRoot()
	}
	cacheDir := platform.NewStateLayout(cleanRoot).EmbeddingCacheDir
	observer := intel.NewDecisionObserver(cfg.Decision, client, intel.NewSemanticAlignerWithCacheDir(cfg, client, cacheDir))
	// Only web acquisition is subject to the network policy; technical endpoints
	// (embedding/model clients) keep the caller-provided client unchanged.
	egress := platform.NewEgress(cfg.EgressPolicy())
	acquisitionClient := client
	if egress != nil {
		acquisitionClient = egress.HTTPClient(client)
	}
	return &Service{
		cfg:        cfg,
		httpClient: client,
		acquirer:   pipeline.Acquirer{Client: acquisitionClient, BaseClient: client, Egress: egress},
		reducer:    pipeline.Reducer{},
		segmenter:  pipeline.Segmenter{},
		renderer:   renderer,
		runtime:    intel.NewRuntime(cfg, client),
		// Advisory cancellation must not trip the retrieval aligner's cooldown.
		decisionObserver:    observer,
		acquisitionObserver: observer,
		semantic:            intel.NewSemanticAlignerWithCacheDir(cfg, client, cacheDir),
		now:                 time.Now,
		storeRoot:           cleanRoot,
		explore:             store.NewExploreStore(cleanRoot),
		webDiscoverBaseURL:  strings.TrimSpace(cfg.Discovery.ProviderChain),
		discoveryProviders:  store.NewDiscoveryProviderStateStore(cleanRoot),
	}, nil
}

func (s *Service) SetWebDiscoverBaseURL(baseURL string) {
	s.webDiscoverBaseURL = strings.TrimSpace(baseURL)
}

func (s *Service) Read(ctx context.Context, req ReadRequest) (ReadResponse, error) {
	var session store.ExploreSession
	var journey journeyState
	continuing := strings.TrimSpace(req.SessionID) != ""
	if continuing {
		var err error
		session, journey, err = s.prepareExploreAction(&req)
		if err != nil {
			return ReadResponse{}, err
		}
	}
	response, err := s.read(ctx, req)
	if err != nil {
		return response, err
	}
	if continuing {
		if err := s.completeExploreAction(&response, session, req.Action, journey); err != nil {
			return response, err
		}
	} else if req.Explore {
		if err := s.startExplore(&response); err != nil {
			return response, err
		}
	}
	if err == nil && !continuing {
		err = s.observeReadDecisions(ctx, req, &response)
	}
	return response, err
}

// read is the operational pipeline. Composite operations audit only after their
// final source selection so advisory latency cannot consume fallback budgets.
func (s *Service) read(ctx context.Context, req ReadRequest) (ReadResponse, error) {
	var err error
	req.Profile, err = resolveProfile(req.Profile)
	if err != nil {
		return ReadResponse{}, err
	}
	if err := validateReadRequest(req); err != nil {
		return ReadResponse{}, err
	}

	startedAt := s.now().UTC()
	runID := prefixedHash("run", req.URL, startedAt.Format(time.RFC3339Nano))
	traceID := prefixedHash("trace", runID)
	recorder := proof.NewRecorder(runID, traceID, startedAt)

	rawPage, err := s.acquire(ctx, recorder, req, startedAt)
	if err != nil {
		return ReadResponse{}, err
	}
	var acquisitionPage *pipeline.RawPage
	var acquisitionBudget *time.Duration
	if req.ObserveAcquisition {
		copy := rawPage
		acquisitionPage = &copy
		if deadline, ok := ctx.Deadline(); ok {
			remaining := max(deadline.Sub(s.now()), 0)
			acquisitionBudget = &remaining
		}
	}
	var dom pipeline.SimplifiedDOM
	if pipeline.IsDocumentRawPage(rawPage) {
		if strings.EqualFold(strings.TrimSpace(req.RenderMode), "required") {
			return ReadResponse{}, fmt.Errorf("render_not_applicable: %s documents have no DOM; use render=auto or render=off", rawPage.ContentType)
		}
		dom, err = s.reduceDocument(ctx, recorder, rawPage)
		if err != nil {
			return ReadResponse{}, err
		}
	} else {
		resolver := s.sourceResolver()
		resolutionReq := sourceResolutionRequest(req)
		rawPage, err = resolver.ResolveAgentReadable(ctx, recorder, resolutionReq, rawPage)
		if err != nil {
			return ReadResponse{}, err
		}

		dom, err = s.reduce(recorder, rawPage)
		if err != nil {
			return ReadResponse{}, err
		}
		rawPage, dom, err = resolver.MaybeRender(ctx, recorder, resolutionReq, rawPage, dom)
		if err != nil {
			return ReadResponse{}, err
		}
	}
	dom = webirbuilder.EnsureMinimum(dom)
	webIR := webirbuilder.Build(dom)
	if err := webIR.Validate(); err != nil {
		return ReadResponse{}, err
	}

	builtDocument := buildDocument(rawPage, dom.Title)

	segments, err := s.segment(recorder, dom)
	if err != nil {
		return ReadResponse{}, err
	}

	resultPack, proofRecords, err := s.pack(ctx, recorder, req, builtDocument, dom, webIR, segments)
	if err != nil {
		return ReadResponse{}, err
	}

	trace := recorder.Finish(s.now().UTC())
	replay, err := trace.ReplayReport()
	if err != nil {
		return ReadResponse{}, err
	}
	resultPack.CostReport = buildCostReport(trace, resultPack.CostReport.LanePath)

	response := ReadResponse{
		acquisitionPage:    acquisitionPage,
		acquisitionBudget:  acquisitionBudget,
		Document:           builtDocument,
		DocumentExtraction: buildDocumentExtraction(dom),
		WebIR:              webIR,
		ResultPack:         resultPack,
		AgentContext:       buildAgentContext(builtDocument, resultPack, proofRecords, nil),
		ProofRecords:       proofRecords,
		Trace:              trace,
		Replay:             replay,
		Visual:             rawPage.Visual,
		Action:             rawPage.Action,
		Journey:            rawPage.Replay,
	}
	if err := response.Validate(); err != nil {
		return ReadResponse{}, err
	}
	return response, nil
}

func (r ReadResponse) Validate() error {
	if err := r.Document.Validate(); err != nil {
		return err
	}
	if r.DocumentExtraction != nil {
		if err := r.DocumentExtraction.Validate(); err != nil {
			return err
		}
	}
	if err := r.WebIR.Validate(); err != nil {
		return err
	}
	if err := r.ResultPack.Validate(); err != nil {
		return err
	}
	for i, record := range r.ProofRecords {
		if err := record.Validate(); err != nil {
			return fmt.Errorf("proof_records[%d]: %w", i, err)
		}
	}
	if err := r.Trace.Validate(); err != nil {
		return err
	}
	return nil
}

func (s *Service) acquire(ctx context.Context, recorder *proof.Recorder, req ReadRequest, at time.Time) (pipeline.RawPage, error) {
	const stage = "acquire"
	if err := recorder.StageStarted(stage, req, at); err != nil {
		return pipeline.RawPage{}, err
	}

	page, err := s.acquirer.Acquire(ctx, fetchpolicy.Input(s.cfg, req.URL, pipeline.EffectiveUserAgent(req.UserAgent, req.RenderHint), req.FetchProfile, req.FetchRetryProfile, ""))
	if err != nil {
		recorder.Error(stage, "NX_FETCH_FAILED", err.Error(), nil, s.now().UTC())
		return pipeline.RawPage{}, err
	}

	effectiveRetryProfile := req.FetchRetryProfile
	if effectiveRetryProfile == "" {
		effectiveRetryProfile = s.cfg.Fetch.RetryProfile
	}
	metadata := map[string]string{
		"fetch_mode":     page.FetchMode,
		"fetch_profile":  page.FetchProfile,
		"retry_profile":  effectiveRetryProfile,
		"final_url":      page.FinalURL,
		"content_type":   page.ContentType,
		"retry_count":    fmt.Sprintf("%d", page.RetryCount),
		"retry_sleep_ms": fmt.Sprintf("%d", page.RetrySleepMS),
		"host_pacing_ms": fmt.Sprintf("%d", page.HostPacingMS),
		"raw_chars":      fmt.Sprintf("%d", len(page.HTML)),
		"raw_bytes":      fmt.Sprintf("%d", len([]byte(page.HTML))),
		"partial_body":   fmt.Sprintf("%t", page.Partial),
	}
	if page.RetryReason != "" {
		metadata["retry_reason"] = page.RetryReason
	}
	if err := recorder.StageCompleted(stage, page, 1, metadata, s.now().UTC()); err != nil {
		return pipeline.RawPage{}, err
	}
	return page, nil
}
