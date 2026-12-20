package transport

import (
	"fmt"
	"io"
	"strings"

	coreservice "github.com/josepavese/needlex/internal/core/service"
	"github.com/josepavese/needlex/internal/rendering"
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
	renderJourneyText(w, resp.Journey)
	renderExploreText(w, compact.Explore)
	renderVisualText(w, compact.VisualCapture)
	if pack := tracePackMetadata(resp.Trace); len(pack) > 0 {
		renderPackMetadata(w, pack, true)
	}
	renderChunkTexts(w, resp.ResultPack.Chunks, true)
}

// renderVisualText keeps the human-readable read output honest about the
// artifact: dimensions, coverage, degradation and the file to open.
func renderVisualText(w io.Writer, visual *rendering.VisualCapture) {
	if visual == nil {
		return
	}
	if visual.Error != "" {
		fmt.Fprintf(w, "Visual: unavailable (%s)\n", visual.Error)
		return
	}
	fmt.Fprintf(w, "Visual: %s %dx%d %s", visual.Mode, visual.Width, visual.Height, humanByteSize(visual.Bytes))
	if visual.ViewportWidth > 0 && (visual.ViewportWidth != visual.Width || visual.ViewportHeight != visual.Height) {
		fmt.Fprintf(w, " viewport=%dx%d", visual.ViewportWidth, visual.ViewportHeight)
	}
	if visual.Complete {
		fmt.Fprint(w, " complete")
	} else if visual.CappedBy != "" {
		fmt.Fprintf(w, " capped=%s", visual.CappedBy)
	}
	if readiness := visual.Readiness; readiness != nil {
		if readiness.Satisfied {
			fmt.Fprint(w, " ready")
		} else {
			fmt.Fprintf(w, " unready=%s", readiness.Reason)
		}
	}
	if layout := visual.Layout; layout != nil {
		fmt.Fprint(w, " layout")
		if layout.Media != nil {
			fmt.Fprintf(w, " media=%s", layout.Media.State)
		}
	}
	if visual.Degraded {
		fmt.Fprintf(w, " degraded=%s", visual.DegradeReason)
	}
	if len(visual.Tiles) > 0 {
		fmt.Fprintf(w, " tiles=%d", len(visual.Tiles))
	}
	fmt.Fprintf(w, " Path: %s\n", visual.Path)
	renderInteractiveText(w, visual)
}

// renderInteractiveText explains the map in the same place the operator looks
// for the image: totals per kind, whether it is drawn, and where the full list
// lives. The legend itself is carried by the manifest and the skills.
func renderInteractiveText(w io.Writer, visual *rendering.VisualCapture) {
	interactive := visual.Interactive
	if interactive == nil {
		return
	}
	if interactive.Error != "" {
		fmt.Fprintf(w, "Interactive: unavailable (%s)\n", interactive.Error)
		return
	}
	fmt.Fprintf(w, "Interactive: %d visible", interactive.Total)
	if len(interactive.Elements) > 0 {
		fmt.Fprintf(w, ", %d boxed", len(interactive.Elements))
	}
	for _, legend := range interactive.Legend {
		if count := interactive.Counts[legend.Kind]; count > 0 {
			fmt.Fprintf(w, " %s=%d", strings.ToLower(legend.Kind), count)
		}
	}
	if interactive.Annotated {
		fmt.Fprint(w, " annotated")
	}
	if interactive.Truncated {
		fmt.Fprint(w, " truncated")
	}
	if interactive.Path != "" {
		fmt.Fprintf(w, " Map: %s", interactive.Path)
	}
	fmt.Fprintln(w)
}

func humanByteSize(bytes int64) string {
	const unit = 1024
	if bytes < unit {
		return fmt.Sprintf("%dB", bytes)
	}
	value := float64(bytes)
	for _, suffix := range []string{"KB", "MB", "GB"} {
		value /= unit
		if value < unit {
			return fmt.Sprintf("%.1f%s", value, suffix)
		}
	}
	return fmt.Sprintf("%.1fTB", value/unit)
}
