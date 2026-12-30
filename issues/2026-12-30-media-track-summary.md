# Audio-track presence for a downloaded video artifact

Source: external integration report for Needle-X v0.1.70 on Linux (GitHub #12).

## Report

The download receipt documented bytes, HTTP metadata and SHA-256, but not
whether the acquired file contained an audio track. Muted playback could not
establish track presence, and a consumer needed to distinguish "no audio
track", "audio present" and "unknown/unsupported".

## Resolution

`fetch` / `web_fetch` accept the opt-in `--media-tracks` / `media_tracks`
flag. When set, each saved artifact receives a bounded metadata-only
`media_tracks` summary tied to its receipt digest:

1. `artifact_sha256` is the digest of the saved bytes and is checked against
   the receipt digest; a mismatch is reported as `digest_mismatch` with
   `audio: unknown`.
2. The ISO-BMFF MP4 parser walks box headers and `moov`/`trak`/`mdia`/`hdlr`
   handler metadata, never media payloads or network fetches.
3. `state` is `analyzed`, `unsupported`, `invalid` or `digest_mismatch`;
   `audio` is `present`, `absent` or `unknown`, with `video_tracks` and
   `audio_tracks`. A truncated or malformed MP4 is `unknown`, never
   `absent`.
4. Callers that omit the flag keep the existing receipt contract.

Evidence: `internal/pipeline/media_tracks_test.go` covers generated video-only,
video-plus-audio, truncated and non-MP4 fixtures plus digest mismatch;
`internal/transport/media_tracks_test.go` confirms the opt-in receipt over
CLI and the digest tie.

Status: closed in v0.1.72.
