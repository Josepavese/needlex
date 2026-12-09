package transport

import (
	"fmt"
	"io"
	"strings"

	coreservice "github.com/josepavese/needlex/internal/core/service"
)

func renderReadText(w io.Writer, resp coreservice.ReadResponse, artifacts artifactPaths) {
	compact := compactReadResponse(resp)
	renderDecisionText(w, compact.Decision)
	renderAcquisitionText(w, compact.Acquisition)
	title := strings.TrimSpace(compact.Title)
	if title == "" {
		title = "(untitled)"
	}

	fmt.Fprintf(w, "Kind: %s\n", compact.Kind)
	fmt.Fprintf(w, "Title: %s\n", title)
	fmt.Fprintf(w, "URL: %s\n", compact.URL)
	if compact.Summary != "" {
		fmt.Fprintf(w, "Summary: %s\n", compact.Summary)
	}
	fmt.Fprintf(w, "Uncertainty: %s\n", compact.Uncertainty.Level)
	fmt.Fprintf(w, "Chunks: %d\n", len(compact.Chunks))
	renderWebIRSummary(w, resp.WebIR.NodeCount, resp.WebIR.Signals)
	if compact.Profile != "" {
		fmt.Fprintf(w, "Profile: %s\n", compact.Profile)
	}
	fmt.Fprintf(w, "Latency: %dms\n", compact.CostReport.LatencyMS)
	fmt.Fprintf(w, "Trace ID: %s\n", compact.TraceID)
	renderArtifactPaths(w, artifacts)
	renderActionText(w, compact.Action)
	renderExploreText(w, compact.Explore)
	renderVisualText(w, compact.VisualCapture)
	if pack := tracePackMetadata(resp.Trace); len(pack) > 0 {
		renderPackMetadata(w, pack, true)
	}
	renderChunkTexts(w, resp.ResultPack.Chunks, true)
}
