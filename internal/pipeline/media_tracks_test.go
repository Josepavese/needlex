package pipeline

import (
	"bytes"
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"os"
	"path/filepath"
	"testing"
)

func mp4TestBox(kind string, payload []byte) []byte {
	box := make([]byte, 8+len(payload))
	binary.BigEndian.PutUint32(box[:4], uint32(len(box)))
	copy(box[4:8], kind)
	copy(box[8:], payload)
	return box
}

func mp4Track(handler string) []byte {
	hdlr := make([]byte, 20)
	copy(hdlr[8:12], handler)
	mdia := mp4TestBox("mdia", mp4TestBox("hdlr", hdlr))
	return mp4TestBox("trak", mdia)
}

func mp4Fixture(handlers ...string) []byte {
	ftyp := mp4TestBox("ftyp", []byte("isom\x00\x00\x02\x00isomiso2"))
	tracks := []byte{}
	for _, handler := range handlers {
		tracks = append(tracks, mp4Track(handler)...)
	}
	moov := mp4TestBox("moov", tracks)
	mdat := mp4TestBox("mdat", bytes.Repeat([]byte{0xAA}, 32))
	out := append([]byte{}, ftyp...)
	out = append(out, moov...)
	out = append(out, mdat...)
	return out
}

func writeMediaFixture(t *testing.T, data []byte) (string, string) {
	t.Helper()
	path := filepath.Join(t.TempDir(), "artifact.mp4")
	if err := os.WriteFile(path, data, 0o600); err != nil {
		t.Fatalf("write fixture: %v", err)
	}
	digest := sha256.Sum256(data)
	return path, hex.EncodeToString(digest[:])
}

func TestInspectMediaTracksDistinguishesVideoOnlyAudioAndUnknown(t *testing.T) {
	cases := []struct {
		name        string
		data        []byte
		wantState   string
		wantAudio   string
		wantVideo   int
		wantAudioCt int
	}{
		{name: "video only", data: mp4Fixture("vide"), wantState: MediaTrackAnalyzed, wantAudio: MediaTrackAbsent, wantVideo: 1},
		{name: "video with audio", data: mp4Fixture("vide", "soun"), wantState: MediaTrackAnalyzed, wantAudio: MediaTrackPresent, wantVideo: 1, wantAudioCt: 1},
		{name: "truncated mp4", data: mp4Fixture("vide")[:24], wantState: MediaTrackInvalid, wantAudio: MediaTrackUnknown},
		{name: "not mp4", data: []byte("plain text, not a media container"), wantState: MediaTrackUnsupported, wantAudio: MediaTrackUnknown},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			path, digest := writeMediaFixture(t, testCase.data)
			summary := InspectMediaTracks(path, digest)
			if summary.ArtifactSHA256 != digest {
				t.Fatalf("artifact_sha256 = %q, want the saved artifact digest %q", summary.ArtifactSHA256, digest)
			}
			if summary.State != testCase.wantState || summary.Audio != testCase.wantAudio {
				t.Fatalf("summary = %+v, want state=%s audio=%s", summary, testCase.wantState, testCase.wantAudio)
			}
			if summary.VideoTracks != testCase.wantVideo || summary.AudioTracks != testCase.wantAudioCt {
				t.Fatalf("track counts = %d video/%d audio, want %d/%d", summary.VideoTracks, summary.AudioTracks, testCase.wantVideo, testCase.wantAudioCt)
			}
		})
	}
}

func TestInspectMediaTracksRefusesDigestMismatch(t *testing.T) {
	path, _ := writeMediaFixture(t, mp4Fixture("vide"))
	summary := InspectMediaTracks(path, "0000000000000000000000000000000000000000000000000000000000000000")
	if summary.State != MediaTrackDigestMismatch || summary.Audio != MediaTrackUnknown {
		t.Fatalf("summary = %+v, want unknown audio on digest mismatch", summary)
	}
}
