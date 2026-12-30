package transport

import (
	"net/http"
	"net/http/httptest"
	"testing"

	"github.com/josepavese/needlex/internal/pipeline"
)

func mediaTrackTestMP4(handler string) []byte {
	box := func(kind string, payload []byte) []byte {
		out := make([]byte, 8+len(payload))
		out[0] = byte(len(out) >> 24)
		out[1] = byte(len(out) >> 16)
		out[2] = byte(len(out) >> 8)
		out[3] = byte(len(out))
		copy(out[4:8], kind)
		copy(out[8:], payload)
		return out
	}
	hdlr := make([]byte, 20)
	copy(hdlr[8:12], handler)
	ftyp := box("ftyp", []byte("isom\x00\x00\x00\x00isom"))
	trak := box("trak", box("mdia", box("hdlr", hdlr)))
	moov := box("moov", trak)
	return append(ftyp, moov...)
}

func TestFetchCLIMediaTracksAreOptInAndDigestTied(t *testing.T) {
	videoOnly := mediaTrackTestMP4("vide")
	truncated := videoOnly[:24]
	site := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		w.Header().Set("Content-Type", "video/mp4")
		switch r.URL.Path {
		case "/video":
			_, _ = w.Write(videoOnly)
		case "/broken":
			_, _ = w.Write(truncated)
		default:
			http.NotFound(w, r)
		}
	}))
	defer site.Close()
	r := NewRunner()
	r.storeRoot = t.TempDir()
	plain := runFetchTestCLI(t, r, site.URL+"/video")
	if plain.Primary.MediaTracks != nil {
		t.Fatalf("media summary appeared without opt-in: %+v", plain.Primary.MediaTracks)
	}
	video := runFetchTestCLI(t, r, site.URL+"/video", "--media-tracks")
	if video.Primary.MediaTracks == nil {
		t.Fatal("--media-tracks did not add a track summary")
	}
	summary := video.Primary.MediaTracks
	if summary.Audio != pipeline.MediaTrackAbsent || summary.State != pipeline.MediaTrackAnalyzed ||
		summary.ArtifactSHA256 != video.Primary.SHA256 {
		t.Fatalf("video summary = %+v, want audio absent tied to %s", summary, video.Primary.SHA256)
	}
	broken := runFetchTestCLI(t, r, site.URL+"/broken", "--media-tracks")
	if broken.Primary.MediaTracks == nil || broken.Primary.MediaTracks.Audio != pipeline.MediaTrackUnknown ||
		broken.Primary.MediaTracks.State != pipeline.MediaTrackInvalid {
		t.Fatalf("truncated summary = %+v, want unknown audio, never audio-free", broken.Primary.MediaTracks)
	}
}
