# Expose the effective video crop in the visual layout receipt

Source: external integration report for Needle-X v0.1.73 on Linux (GitHub #15).

## Report

`visual_layout.media.rect` reported the element box only. An oversized video
clipped by its parent and an element that filled the same region while
cropping its decoded frame with `object-fit: cover` looked identical in the
receipt, so a responsive comparison could detect playback and still miss a
materially different opening frame.

## Resolution

The optional same-frame media projection now carries:

1. `intrinsic` (`width`, `height`) when video metadata exposes the natural
   dimensions; the field is omitted before metadata is ready and
   `ready_state` remains the readiness signal.
2. Computed `object_fit` and `object_position` for visible video.
3. Tri-state `clipping` (`clipped`, `unclipped`, `unknown`) and
   `visible_bounds` in page coordinates only when the clipping intersection is
   measurable, distinguishing an unavailable measurement from an unclipped
   frame.
4. A bounded same-frame list: `media` remains the first visible item,
   `media_items` carries visible media in rendered order (bounded by
   `visual_layout_limit`), and `media_total`/`media_truncated` report coverage.

Existing `rect`, `ready_state`, `playback`, `muted` and `occluded` fields are
preserved. The sampler is the existing bounded evaluation: no extra
navigation, playback command, screenshot or asset download.

Evidence: `internal/rendering/visual_layout_test.go` renders two muted playing
videos from the same synthetic source at 390×844 and 1440×900: one with
`object-fit: cover` and off-center `object-position`, one oversized inside an
`overflow: hidden` wrapper with `object-fit: contain`; it asserts intrinsic
dimensions, fit/position, clipping state, visible bounds and the pre-metadata
and no-video cases.

Status: closed in v0.1.74.
