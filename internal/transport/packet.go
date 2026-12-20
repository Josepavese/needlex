package transport

import (
	"fmt"
	"strings"

	"github.com/josepavese/needlex/internal/analytics"
	"github.com/josepavese/needlex/internal/core"
	"github.com/josepavese/needlex/internal/core/discovery"
	coreservice "github.com/josepavese/needlex/internal/core/service"
	"github.com/josepavese/needlex/internal/proof"
	"github.com/josepavese/needlex/internal/rendering"
)

type compactChunk struct {
	Text           string   `json:"text"`
	HeadingPath    []string `json:"heading_path,omitempty"`
	SourceURL      string   `json:"source_url,omitempty"`
	SourceSelector string   `json:"source_selector,omitempty"`
	ProofRef       string   `json:"proof_ref,omitempty"`
	PageStart      int      `json:"page_start,omitempty"`
	PageEnd        int      `json:"page_end,omitempty"`
}

type compactCandidate struct {
	URL    string   `json:"url"`
	Label  string   `json:"label,omitempty"`
	Reason []string `json:"reason,omitempty"`
}

type compactWebIRSummary struct {
	NodeCount         int     `json:"node_count"`
	HeadingRatio      float64 `json:"heading_ratio,omitempty"`
	ShortTextRatio    float64 `json:"short_text_ratio,omitempty"`
	EmbeddedNodeCount int     `json:"embedded_node_count,omitempty"`
	SubstrateClass    string  `json:"substrate_class,omitempty"`
}

type compactSignals struct {
	Confidence       float64 `json:"confidence,omitempty"`
	SubstrateClass   string  `json:"substrate_class,omitempty"`
	ContentSource    string  `json:"content_source,omitempty"`
	NetworkResources int     `json:"network_resources,omitempty"`
	NetworkBytes     int64   `json:"network_bytes,omitempty"`
	NetworkTruncated bool    `json:"network_truncated,omitempty"`
	RenderDegraded   bool    `json:"render_degraded,omitempty"`
}

type compactUncertainty struct {
	Level   string   `json:"level"`
	Reasons []string `json:"reasons,omitempty"`
}

// compactEvidence reports limited extraction coverage. It is emitted only when
// the delivered chunks cannot stand in for the page body, so ordinary pages
// stay free of the field.
type compactEvidence struct {
	Coverage string `json:"coverage"`
	Reason   string `json:"reason,omitempty"`
}

const (
	evidenceCoverageTitleOnly = "title_only"
	evidenceCoverageThin      = "thin"
	evidenceCoverageNone      = "none"

	// Evidence thresholds are deliberately conservative: title-only needs the
	// leftover body text to be negligible, and thin needs the whole delivered
	// body to stay below a sentence or two. Normal pages clear both.
	evidenceTitleOnlyBodyRunes = 24
	evidenceThinBodyRunes      = 160
)

type compactAnalyticsFooter struct {
	CharsSaved           int     `json:"chars_saved"`
	TokensSavedEstimated int64   `json:"tokens_saved_estimated"`
	CompressionRatio     float64 `json:"compression_ratio"`
	ProofBacked          bool    `json:"proof_backed"`
	PublicBootstrapUsed  bool    `json:"public_bootstrap_used"`
	LocalMemoryUsed      bool    `json:"local_memory_used"`
	TopicNodeUsed        bool    `json:"topic_node_used"`
}

type compactReadOutput struct {
	Kind               string                   `json:"kind"`
	URL                string                   `json:"url"`
	Title              string                   `json:"title,omitempty"`
	DocumentExtraction *core.DocumentExtraction `json:"document_extraction,omitempty"`
	Summary            string                   `json:"summary,omitempty"`
	Uncertainty        compactUncertainty       `json:"uncertainty"`
	Evidence           *compactEvidence         `json:"evidence,omitempty"`
	Profile            string                   `json:"profile,omitempty"`
	TraceID            string                   `json:"trace_id,omitempty"`
	Outline            []string                 `json:"outline,omitempty"`
	Chunks             []compactChunk           `json:"chunks"`
	Links              []string                 `json:"links,omitempty"`
	Signals            compactSignals           `json:"signals,omitempty"`
	WebIRSummary       compactWebIRSummary      `json:"web_ir_summary"`
	Analytics          compactAnalyticsFooter   `json:"analytics"`
	CostReport         core.CostReport          `json:"cost_report"`
	Decision           *compactDecision         `json:"decision_observation,omitempty"`
	Acquisition        *compactAcquisition      `json:"acquisition_observation,omitempty"`
	VisualCapture      *rendering.VisualCapture `json:"visual_capture,omitempty"`
	Explore            *coreservice.ExploreView `json:"explore,omitempty"`
	Action             *rendering.ActionResult  `json:"action,omitempty"`
	Journey            *compactJourney          `json:"journey,omitempty"`
}

// compactJourney is the state-rebuild receipt an agent acts on: whether the
// transient page state the map was captured in is actually there, and what is
// missing when it is not. Per-step detail stays in the full payload.
type compactJourney struct {
	Rebuilt     string   `json:"rebuilt"`
	Replayed    int      `json:"replayed"`
	Skipped     int      `json:"skipped"`
	Diverged    bool     `json:"diverged,omitempty"`
	Partial     string   `json:"partial,omitempty"`
	SkippedRefs []string `json:"skipped_refs,omitempty"`
}

func compactJourneyFor(journey *rendering.ReplayResult) *compactJourney {
	if journey == nil {
		return nil
	}
	rebuilt := "full"
	if journey.Diverged || journey.Skipped > 0 || journey.Partial != "" {
		rebuilt = "partial"
	}
	out := &compactJourney{
		Rebuilt:  rebuilt,
		Replayed: journey.Replayed,
		Skipped:  journey.Skipped,
		Diverged: journey.Diverged,
		Partial:  journey.Partial,
	}
	for _, step := range journey.Steps {
		if step.Outcome != rendering.ReplayOutcomeOK && step.Ref != "" {
			out.SkippedRefs = append(out.SkippedRefs, step.Ref)
		}
	}
	return out
}

type compactQueryOutput struct {
	Kind         string                 `json:"kind"`
	Goal         string                 `json:"goal"`
	SeedURL      string                 `json:"seed_url,omitempty"`
	SelectedURL  string                 `json:"selected_url"`
	Summary      string                 `json:"summary,omitempty"`
	Uncertainty  compactUncertainty     `json:"uncertainty"`
	Evidence     *compactEvidence       `json:"evidence,omitempty"`
	SelectionWhy []string               `json:"selection_why,omitempty"`
	Provider     string                 `json:"provider,omitempty"`
	Profile      string                 `json:"profile,omitempty"`
	TraceID      string                 `json:"trace_id,omitempty"`
	Outline      []string               `json:"outline,omitempty"`
	Chunks       []compactChunk         `json:"chunks"`
	Candidates   []compactCandidate     `json:"candidates,omitempty"`
	Signals      compactSignals         `json:"signals,omitempty"`
	WebIRSummary compactWebIRSummary    `json:"web_ir_summary"`
	Analytics    compactAnalyticsFooter `json:"analytics"`
	CostReport   core.CostReport        `json:"cost_report"`
	Decision     *compactDecision       `json:"decision_observation,omitempty"`
	Acquisition  *compactAcquisition    `json:"acquisition_observation,omitempty"`
}

type compactCrawlDocument struct {
	URL   string `json:"url"`
	Title string `json:"title,omitempty"`
}

type compactCrawlOutput struct {
	Kind       string                   `json:"kind"`
	Summary    coreservice.CrawlSummary `json:"summary"`
	Documents  []compactCrawlDocument   `json:"documents"`
	StoredRuns int                      `json:"stored_runs"`
}

func compactReadResponse(resp coreservice.ReadResponse) compactReadOutput {
	selectedChunks := compactChunkSelection(resp.AgentContext.Chunks)
	evidence := deriveEvidenceCoverage(firstNonEmptyTrimmed(resp.Document.Title, resp.AgentContext.Title), selectedChunks)
	return compactReadOutput{
		Kind:               "page_read",
		URL:                firstNonEmptyTrimmed(resp.Document.FinalURL, resp.Document.URL),
		Title:              cleanDisplayString(resp.Document.Title),
		DocumentExtraction: resp.DocumentExtraction,
		Summary:            deriveSummary(resp.AgentContext.Title, selectedChunks),
		Uncertainty:        deriveReadUncertainty(selectedChunks, resp.WebIR, evidence),
		Evidence:           evidence,
		Profile:            resp.ResultPack.Profile,
		TraceID:            resp.Trace.TraceID,
		Outline:            cleanDisplayPath(resp.ResultPack.Outline),
		Chunks:             compactChunks(selectedChunks),
		Links:              append([]string{}, resp.ResultPack.Links...),
		Signals:            compactReadSignals(selectedChunks, resp),
		WebIRSummary:       compactWebIR(resp.WebIR),
		Analytics:          compactAnalyticsForRead(resp),
		CostReport:         resp.ResultPack.CostReport,
		Decision:           compactDecisionFor(resp.AgentContext.Decision),
		Acquisition:        compactAcquisitionFor(resp.AgentContext.Acquisition),
		VisualCapture:      resp.Visual,
		Explore:            resp.Explore,
		Action:             resp.Action,
		Journey:            compactJourneyFor(resp.Journey),
	}
}

func compactQueryResponse(resp coreservice.QueryResponse) compactQueryOutput {
	selectedChunks := compactChunkSelection(resp.AgentContext.Chunks)
	evidence := deriveEvidenceCoverage(firstNonEmptyTrimmed(resp.Document.Title, resp.AgentContext.Title), selectedChunks)
	return compactQueryOutput{
		Kind:         "goal_query",
		Goal:         resp.Plan.Goal,
		SeedURL:      resp.Plan.SeedURL,
		SelectedURL:  firstNonEmptyTrimmed(resp.Document.FinalURL, resp.Plan.SelectedURL),
		Summary:      deriveSummary(resp.AgentContext.Title, selectedChunks),
		Uncertainty:  deriveQueryUncertainty(selectedChunks, resp.AgentContext.Candidates, resp.Plan.SelectedURL, resp.WebIR, evidence),
		Evidence:     evidence,
		SelectionWhy: topCandidateReasons(resp.Plan.SelectedURL, resp.AgentContext.Candidates),
		Provider:     resp.Plan.DiscoveryProvider,
		Profile:      resp.ResultPack.Profile,
		TraceID:      resp.TraceID,
		Outline:      cleanDisplayPath(resp.ResultPack.Outline),
		Chunks:       compactChunks(selectedChunks),
		Candidates:   compactCandidates(resp.AgentContext.Candidates),
		Signals:      compactSignalsFor(selectedChunks, resp.WebIR, resp.Trace),
		WebIRSummary: compactWebIR(resp.WebIR),
		Analytics:    compactAnalyticsForQuery(resp),
		CostReport:   resp.CostReport,
		Decision:     compactDecisionFor(resp.AgentContext.Decision),
		Acquisition:  compactAcquisitionFor(resp.AgentContext.Acquisition),
	}
}

func compactCrawlResponse(resp coreservice.CrawlResponse, artifacts crawlArtifacts) compactCrawlOutput {
	documents := make([]compactCrawlDocument, 0, len(resp.Documents))
	for _, doc := range resp.Documents {
		documents = append(documents, compactCrawlDocument{
			URL:   firstNonEmptyTrimmed(doc.FinalURL, doc.URL),
			Title: strings.TrimSpace(doc.Title),
		})
	}
	return compactCrawlOutput{
		Kind:       "bounded_crawl",
		Summary:    resp.Summary,
		Documents:  documents,
		StoredRuns: artifacts.StoredRuns,
	}
}

func compactChunks(chunks []coreservice.AgentChunk) []compactChunk {
	out := make([]compactChunk, 0, len(chunks))
	for _, chunk := range chunks {
		out = append(out, compactChunk{
			Text:           cleanDisplayString(chunk.Text),
			HeadingPath:    cleanDisplayPath(chunk.HeadingPath),
			SourceURL:      chunk.SourceURL,
			SourceSelector: chunk.SourceSelector,
			ProofRef:       chunk.ProofRef,
			PageStart:      chunk.PageStart,
			PageEnd:        chunk.PageEnd,
		})
	}
	return out
}

func compactCandidates(candidates []coreservice.AgentCandidate) []compactCandidate {
	out := make([]compactCandidate, 0, len(candidates))
	for _, candidate := range candidates {
		out = append(out, compactCandidate{
			URL:    candidate.URL,
			Label:  candidate.Label,
			Reason: append([]string{}, candidate.Reason...),
		})
	}
	return out
}

func compactWebIR(webIR core.WebIR) compactWebIRSummary {
	return compactWebIRSummary{
		NodeCount:         webIR.NodeCount,
		HeadingRatio:      webIR.Signals.HeadingRatio,
		ShortTextRatio:    webIR.Signals.ShortTextRatio,
		EmbeddedNodeCount: webIR.Signals.EmbeddedNodeCount,
		SubstrateClass:    webIR.Signals.SubstrateClass,
	}
}

func compactAnalyticsForRead(resp coreservice.ReadResponse) compactAnalyticsFooter {
	return compactAnalyticsFromTrace(resp.Trace, len(resp.ResultPack.ProofRefs), "")
}

func compactAnalyticsForQuery(resp coreservice.QueryResponse) compactAnalyticsFooter {
	return compactAnalyticsFromTrace(resp.Trace, len(resp.ResultPack.ProofRefs), resp.Plan.DiscoveryProvider)
}

func compactAnalyticsFromTrace(trace proof.RunTrace, proofRefCount int, provider string) compactAnalyticsFooter {
	rawChars := 0
	packetChars := 0
	topicNodeUsed := false
	for _, stage := range trace.Stages {
		switch stage.Stage {
		case "acquire":
			rawChars = atoiSafe(stage.Metadata["raw_chars"])
		case "pack":
			packetChars = atoiSafe(stage.Metadata["packet_chars"])
		}
		for key, value := range stage.Metadata {
			if strings.Contains(key, "reason") && strings.Contains(value, "topic_node_retrieval") {
				topicNodeUsed = true
			}
		}
	}
	charsSaved := rawChars - packetChars
	if charsSaved < 0 {
		charsSaved = 0
	}
	compressionRatio := 0.0
	if rawChars > 0 {
		compressionRatio = float64(charsSaved) / float64(rawChars)
	}
	usage := discovery.ClassifyProviderUsage(provider)
	return compactAnalyticsFooter{
		CharsSaved:           charsSaved,
		TokensSavedEstimated: analytics.TokenEstimateFromChars(int64(charsSaved)),
		CompressionRatio:     compressionRatio,
		ProofBacked:          proofRefCount > 0,
		PublicBootstrapUsed:  usage.PublicBootstrap,
		LocalMemoryUsed:      usage.LocalMemory,
		TopicNodeUsed:        topicNodeUsed,
	}
}

func atoiSafe(raw string) int {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return 0
	}
	value := 0
	_, _ = fmt.Sscanf(raw, "%d", &value)
	return value
}

func compactReadSignals(chunks []coreservice.AgentChunk, resp coreservice.ReadResponse) compactSignals {
	signals := compactSignalsFor(chunks, resp.WebIR, resp.Trace)
	if resp.DocumentExtraction != nil {
		signals.ContentSource = "pdf_text"
	}
	return signals
}
