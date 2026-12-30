package pipeline

import (
	"crypto/sha256"
	"encoding/binary"
	"encoding/hex"
	"fmt"
	"io"
	"os"
)

// Media track summary states. Audio distinguishes a file with no audio track
// from one with audio and from one whose tracks could not be established; a
// malformed or truncated file is never reported as audio-free.
const (
	MediaTrackPresent        = "present"
	MediaTrackAbsent         = "absent"
	MediaTrackUnknown        = "unknown"
	MediaTrackAnalyzed       = "analyzed"
	MediaTrackUnsupported    = "unsupported"
	MediaTrackInvalid        = "invalid"
	MediaTrackDigestMismatch = "digest_mismatch"
)

const (
	maxMP4Boxes  = 4096
	maxMP4Tracks = 256
)

// MediaTrackSummary is the bounded metadata-only inspection of one downloaded
// artifact, tied to the digest of the exact bytes saved in the receipt.
type MediaTrackSummary struct {
	ArtifactSHA256 string `json:"artifact_sha256"`
	Container      string `json:"container,omitempty"`
	State          string `json:"state"`
	Audio          string `json:"audio"`
	VideoTracks    int    `json:"video_tracks"`
	AudioTracks    int    `json:"audio_tracks"`
	Reason         string `json:"reason,omitempty"`
}

// InspectMediaTracks reads only MP4 box headers and handler metadata. It never
// decodes media payloads, fetches anything, or changes the artifact.
func InspectMediaTracks(path, expectedSHA256 string) *MediaTrackSummary {
	summary := &MediaTrackSummary{ArtifactSHA256: expectedSHA256, State: MediaTrackInvalid, Audio: MediaTrackUnknown}
	if path == "" {
		summary.Reason = "artifact_unavailable"
		return summary
	}
	digest, err := fileSHA256(path)
	if err != nil {
		summary.Reason = "artifact_unreadable"
		return summary
	}
	summary.ArtifactSHA256 = digest
	if expectedSHA256 != "" && digest != expectedSHA256 {
		summary.State = MediaTrackDigestMismatch
		summary.Reason = "digest_mismatch"
		return summary
	}
	file, err := os.Open(path)
	if err != nil {
		summary.Reason = "artifact_unreadable"
		return summary
	}
	defer func() { _ = file.Close() }()
	info, err := file.Stat()
	if err != nil {
		summary.Reason = "artifact_unreadable"
		return summary
	}
	video, audio, reason, state := inspectMP4(file, info.Size())
	if state != "" {
		summary.State = state
		summary.Reason = reason
		if state != MediaTrackUnsupported {
			summary.Container = "mp4"
		}
		return summary
	}
	summary.Container = "mp4"
	summary.State = MediaTrackAnalyzed
	summary.VideoTracks = video
	summary.AudioTracks = audio
	if audio > 0 {
		summary.Audio = MediaTrackPresent
		return summary
	}
	if video > 0 {
		summary.Audio = MediaTrackAbsent
		return summary
	}
	summary.State = MediaTrackInvalid
	summary.Reason = "no_audio_or_video_track"
	return summary
}

func fileSHA256(path string) (string, error) {
	file, err := os.Open(path)
	if err != nil {
		return "", err
	}
	defer func() { _ = file.Close() }()
	digest := sha256.New()
	if _, err := io.Copy(digest, file); err != nil {
		return "", err
	}
	return hex.EncodeToString(digest.Sum(nil)), nil
}

type mp4Box struct {
	start  int64
	end    int64
	header int64
	kind   string
}

func readMP4Box(file *os.File, offset, limit int64) (mp4Box, error) {
	if offset < 0 || limit-offset < 8 {
		return mp4Box{}, io.ErrUnexpectedEOF
	}
	var header [16]byte
	if _, err := file.ReadAt(header[:8], offset); err != nil {
		return mp4Box{}, err
	}
	size := uint64(binary.BigEndian.Uint32(header[:4]))
	box := mp4Box{start: offset, header: 8, kind: string(header[4:8])}
	if size == 1 {
		if limit-offset < 16 {
			return mp4Box{}, io.ErrUnexpectedEOF
		}
		if _, err := file.ReadAt(header[8:16], offset+8); err != nil {
			return mp4Box{}, err
		}
		size = binary.BigEndian.Uint64(header[8:16])
		box.header = 16
	} else if size == 0 {
		size = uint64(limit - offset)
	}
	if size < uint64(box.header) {
		return mp4Box{}, fmt.Errorf("invalid mp4 box %q size %d", box.kind, size)
	}
	remaining := uint64(limit - offset)
	if size > remaining {
		return mp4Box{}, fmt.Errorf("truncated mp4 box %q", box.kind)
	}
	box.end = offset + int64(size)
	return box, nil
}

// inspectMP4 walks the top-level boxes, finds moov, and counts video/audio
// handlers under each trak/mdia/hdlr. An empty state means the walk was
// conclusive; otherwise state and reason report why it was not.
func inspectMP4(file *os.File, size int64) (video, audio int, reason, state string) {
	ftyp, moov := false, false
	boxes := 0
	for offset := int64(0); offset < size; {
		box, err := readMP4Box(file, offset, size)
		if err != nil {
			if !ftyp && !moov {
				return 0, 0, "not_mp4", MediaTrackUnsupported
			}
			return 0, 0, "truncated_or_invalid_box", MediaTrackInvalid
		}
		boxes++
		if boxes > maxMP4Boxes {
			return 0, 0, "sample_limit_exceeded", MediaTrackUnsupported
		}
		switch box.kind {
		case "ftyp":
			ftyp = true
		case "moov":
			moov = true
			tracks, trackAudio, trackVideo, err := inspectMoov(file, box)
			if err != nil {
				return 0, 0, err.Error(), MediaTrackInvalid
			}
			if tracks > maxMP4Tracks {
				return 0, 0, "track_limit_exceeded", MediaTrackUnsupported
			}
			video += trackVideo
			audio += trackAudio
		}
		offset = box.end
	}
	if !ftyp {
		return 0, 0, "not_mp4", MediaTrackUnsupported
	}
	if !moov {
		return 0, 0, "missing_moov", MediaTrackInvalid
	}
	return video, audio, "", ""
}

func inspectMoov(file *os.File, moov mp4Box) (tracks, audio, video int, err error) {
	children, err := mp4Children(file, moov)
	if err != nil {
		return 0, 0, 0, err
	}
	for _, child := range children {
		if child.kind != "trak" {
			continue
		}
		tracks++
		if tracks > maxMP4Tracks {
			return tracks, audio, video, nil
		}
		handler, err := mp4TrackHandler(file, child)
		if err != nil {
			return 0, 0, 0, err
		}
		switch handler {
		case "vide":
			video++
		case "soun":
			audio++
		}
	}
	return tracks, audio, video, nil
}

func mp4TrackHandler(file *os.File, trak mp4Box) (string, error) {
	mdia, err := mp4Child(file, trak, "mdia")
	if err != nil {
		return "", err
	}
	hdlr, err := mp4Child(file, mdia, "hdlr")
	if err != nil {
		return "", err
	}
	if hdlr.end-hdlr.start-hdlr.header < 12 {
		return "", fmt.Errorf("invalid mp4 hdlr %q", hdlr.kind)
	}
	var payload [12]byte
	if _, err := file.ReadAt(payload[:], hdlr.start+hdlr.header); err != nil {
		return "", fmt.Errorf("read mp4 hdlr: %w", err)
	}
	return string(payload[8:12]), nil
}

func mp4Child(file *os.File, parent mp4Box, kind string) (mp4Box, error) {
	children, err := mp4Children(file, parent)
	if err != nil {
		return mp4Box{}, err
	}
	for _, child := range children {
		if child.kind == kind {
			return child, nil
		}
	}
	return mp4Box{}, fmt.Errorf("missing mp4 %s box", kind)
}

func mp4Children(file *os.File, parent mp4Box) ([]mp4Box, error) {
	children := make([]mp4Box, 0)
	for offset := parent.start + parent.header; offset < parent.end; {
		child, err := readMP4Box(file, offset, parent.end)
		if err != nil {
			return nil, fmt.Errorf("invalid mp4 %s payload: %w", parent.kind, err)
		}
		if len(children) >= maxMP4Boxes {
			return nil, fmt.Errorf("sample_limit_exceeded")
		}
		children = append(children, child)
		offset = child.end
	}
	return children, nil
}
