package rendering

import (
	"bytes"
	"context"
	"encoding/binary"
	"fmt"
	"image"
	"net/http"
	"net/http/httptest"
	"os"
	"testing"
	"time"

	"github.com/josepavese/needlex/internal/config"
)

func TestResolveVisualFillsReadyTimeout(t *testing.T) {
	t.Parallel()
	policy := config.RenderVisualConfig{Enabled: true, ReadyTimeoutMS: 2500}
	fromPolicy := Request{Visual: VisualRequest{Mode: VisualViewport, ReadyCondition: "#hero"}}.resolveVisual(policy)
	if fromPolicy.Visual.ReadyTimeout != 2500*time.Millisecond {
		t.Fatalf("resolved ready timeout = %v, want the configured 2500ms", fromPolicy.Visual.ReadyTimeout)
	}
	callerWins := Request{Visual: VisualRequest{Mode: VisualViewport, ReadyCondition: "#hero", ReadyTimeout: 700 * time.Millisecond}}.resolveVisual(policy)
	if callerWins.Visual.ReadyTimeout != 700*time.Millisecond {
		t.Fatalf("caller ready timeout = %v, want 700ms", callerWins.Visual.ReadyTimeout)
	}
}

// visualReadyWAV is a minimal valid PCM WAV: a real media pipeline that any
// Chromium build decodes, so `loadeddata` fires without codec assumptions.
func visualReadyWAV() []byte {
	const sampleRate = 8000
	pcm := make([]byte, sampleRate/5) // 0.1 s of 16-bit mono silence
	buffer := new(bytes.Buffer)
	buffer.WriteString("RIFF")
	_ = binary.Write(buffer, binary.LittleEndian, uint32(36+len(pcm)))
	buffer.WriteString("WAVEfmt ")
	_ = binary.Write(buffer, binary.LittleEndian, uint32(16))
	_ = binary.Write(buffer, binary.LittleEndian, uint16(1)) // PCM
	_ = binary.Write(buffer, binary.LittleEndian, uint16(1)) // mono
	_ = binary.Write(buffer, binary.LittleEndian, uint32(sampleRate))
	_ = binary.Write(buffer, binary.LittleEndian, uint32(sampleRate*2)) // byte rate
	_ = binary.Write(buffer, binary.LittleEndian, uint16(2))            // block align
	_ = binary.Write(buffer, binary.LittleEndian, uint16(16))           // bits per sample
	buffer.WriteString("data")
	_ = binary.Write(buffer, binary.LittleEndian, uint32(len(pcm)))
	buffer.Write(pcm)
	return buffer.Bytes()
}

// visualReadyTestPage reproduces the reported failure shape: a hero region
// that shows a loading layer until a delayed video fires `loadeddata`, which
// replaces the layer with the painted content. The media source is attached
// after mediaDelay so the paint lands after the generic network settle — the
// case where capture used to return the loading state as if it were the page.
func visualReadyTestPage(t *testing.T, mediaDelay time.Duration) *httptest.Server {
	t.Helper()
	mux := http.NewServeMux()
	mux.HandleFunc("/", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "text/html; charset=utf-8")
		fmt.Fprintf(w, `<!doctype html><html><head><style>
body{margin:0;background:#f2f4f7}
#hero{position:relative;height:420px;overflow:hidden;background:#d9e2ec}
#loading{position:absolute;inset:0;display:flex;align-items:center;justify-content:center;font:24px sans-serif;color:#486581}
#hero-content{position:absolute;inset:0;display:none;align-items:center;justify-content:center;font:28px sans-serif;color:#fff;background:#274c77}
</style></head><body>
<div id="hero">
  <div id="loading">loading…</div>
  <video id="hero-video" preload="auto" style="position:absolute;inset:0;opacity:0"></video>
  <div id="hero-content">Hero painted</div>
</div>
<script>
const video = document.getElementById('hero-video');
const reveal = () => {
  document.getElementById('loading').remove();
  document.getElementById('hero-content').style.display = 'flex';
};
video.addEventListener('loadeddata', reveal, {once: true});
setTimeout(() => { video.src = '/hero-media'; }, %d);
</script>
</body></html>`, mediaDelay.Milliseconds())
	})
	mux.HandleFunc("/hero-media", func(w http.ResponseWriter, _ *http.Request) {
		w.Header().Set("Content-Type", "audio/wav")
		_, _ = w.Write(visualReadyWAV())
	})
	server := httptest.NewServer(mux)
	t.Cleanup(server.Close)
	return server
}

func requireDecodableCapture(t *testing.T, capture *VisualCapture) {
	t.Helper()
	if capture == nil || capture.Path == "" {
		t.Fatalf("capture manifest = %+v, want a written artifact", capture)
	}
	file, err := os.Open(capture.Path)
	if err != nil {
		t.Fatalf("open capture %q: %v", capture.Path, err)
	}
	defer file.Close()
	if _, _, err := image.DecodeConfig(file); err != nil {
		t.Fatalf("decode capture %q: %v", capture.Path, err)
	}
}

func TestExecRendererVisualReadyWaitsForDelayedPaint(t *testing.T) {
	browserPath := runnableBrowserOrSkip(t)
	server := visualReadyTestPage(t, 4*time.Second)
	renderer := testRenderer(browserPath, 60*time.Second)
	page, err := renderer.Render(context.Background(), Request{
		URL:     server.URL,
		Timeout: 60 * time.Second,
		Visual: VisualRequest{
			Mode:           VisualViewport,
			Dir:            t.TempDir(),
			ReadyCondition: "#hero-content",
			ReadyTimeout:   15 * time.Second,
		},
	})
	if err != nil {
		t.Fatalf("render with readiness: %v", err)
	}
	visual := page.Visual
	if visual == nil || visual.Error != "" {
		t.Fatalf("visual manifest = %+v", visual)
	}
	ready := visual.Readiness
	if ready == nil {
		t.Fatal("the readiness condition produced no manifest entry")
	}
	if !ready.Satisfied || ready.Reason != VisualReadySatisfied {
		t.Fatalf("readiness = %+v, want satisfied after the delayed paint", ready)
	}
	if ready.WaitedMS < 1200 {
		t.Fatalf("waited %dms, want the wait to have caught the delayed paint (>= 1200ms)", ready.WaitedMS)
	}
	if ready.DeadlineMS != 15000 {
		t.Fatalf("deadline = %dms, want the requested 15000ms", ready.DeadlineMS)
	}
	if visual.Degraded {
		t.Fatalf("a satisfied capture reported degradation: %s", visual.DegradeReason)
	}
	if !visual.Complete {
		t.Fatal("readiness must not change the geometry coverage field")
	}
	requireDecodableCapture(t, visual)
}

func TestExecRendererVisualReadyExpiresExplicitly(t *testing.T) {
	browserPath := runnableBrowserOrSkip(t)
	server := visualReadyTestPage(t, 4*time.Second)
	renderer := testRenderer(browserPath, 60*time.Second)
	page, err := renderer.Render(context.Background(), Request{
		URL:     server.URL,
		Timeout: 60 * time.Second,
		Visual: VisualRequest{
			Mode:           VisualViewport,
			Dir:            t.TempDir(),
			ReadyCondition: "#hero-content",
			ReadyTimeout:   500 * time.Millisecond,
		},
	})
	if err != nil {
		t.Fatalf("render with readiness: %v", err)
	}
	visual := page.Visual
	if visual == nil || visual.Error != "" {
		t.Fatalf("visual manifest = %+v", visual)
	}
	ready := visual.Readiness
	if ready == nil || ready.Satisfied {
		t.Fatalf("readiness = %+v, want an explicit unready result", ready)
	}
	if ready.Reason != VisualReadyDeadlineExpired {
		t.Fatalf("reason = %q, want %q", ready.Reason, VisualReadyDeadlineExpired)
	}
	if ready.DeadlineMS != 500 {
		t.Fatalf("deadline = %dms, want the requested 500ms", ready.DeadlineMS)
	}
	if ready.WaitedMS < 300 {
		t.Fatalf("waited %dms, want the bounded wait to have run (>= 300ms)", ready.WaitedMS)
	}
	if !visual.Degraded || visual.DegradeReason != "readiness: deadline_expired" {
		t.Fatalf("expired capture = %+v, want degraded with the readiness reason", visual)
	}
	if !visual.Complete {
		t.Fatal("readiness must not change the geometry coverage field")
	}
	requireDecodableCapture(t, visual)
}

func TestExecRendererVisualReadyRejectsInvalidCondition(t *testing.T) {
	browserPath := runnableBrowserOrSkip(t)
	server := visualReadyTestPage(t, 0)
	renderer := testRenderer(browserPath, 60*time.Second)
	page, err := renderer.Render(context.Background(), Request{
		URL:     server.URL,
		Timeout: 60 * time.Second,
		Visual: VisualRequest{
			Mode:           VisualViewport,
			Dir:            t.TempDir(),
			ReadyCondition: "##not-a-selector",
			ReadyTimeout:   2 * time.Second,
		},
	})
	if err != nil {
		t.Fatalf("render with readiness: %v", err)
	}
	visual := page.Visual
	if visual == nil || visual.Error != "" {
		t.Fatalf("visual manifest = %+v", visual)
	}
	ready := visual.Readiness
	if ready == nil || ready.Satisfied {
		t.Fatalf("readiness = %+v, want an explicit evaluation error", ready)
	}
	if ready.Reason != VisualReadyEvaluationError || ready.Error == "" {
		t.Fatalf("readiness = %+v, want %q with an error message", ready, VisualReadyEvaluationError)
	}
	if !visual.Degraded {
		t.Fatal("an evaluation error must degrade the capture explicitly")
	}
	requireDecodableCapture(t, visual)
}
