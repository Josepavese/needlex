package service

import (
	"strings"
	"testing"

	"github.com/josepavese/needlex/internal/rendering"
)

func TestReadRequestVisualRequiresRenderedSurface(t *testing.T) {
	t.Parallel()
	err := validateReadRequest(ReadRequest{
		URL:        "https://example.com",
		RenderMode: "off",
		Visual:     rendering.VisualRequest{Mode: rendering.VisualViewport},
	})
	if err == nil || !strings.Contains(err.Error(), "render=off") {
		t.Fatalf("visual with render=off = %v, want a strict-mode error", err)
	}
	for _, mode := range []string{"", "auto", "required"} {
		if err := validateReadRequest(ReadRequest{
			URL:        "https://example.com",
			RenderMode: mode,
			Visual:     rendering.VisualRequest{Mode: rendering.VisualFull},
		}); err != nil {
			t.Fatalf("visual with render=%q rejected: %v", mode, err)
		}
	}
	if err := validateReadRequest(ReadRequest{URL: "https://example.com"}); err != nil {
		t.Fatalf("ordinary read rejected: %v", err)
	}
}
