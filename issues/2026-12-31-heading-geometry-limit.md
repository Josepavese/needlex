# Bounded heading geometry beyond the first 12 headings

Source: external integration report for Needle-X v0.1.72 on Linux (GitHub #14).

## Report

A rendered page with 24 visible headings returned `headings_total=24`,
`headings_truncated=true` and only 12 heading boxes at both 1440×900 and
390×844. All returned headings were near the beginning of the document; pages
with generic wrappers also reported `sections_total=0`, leaving the lower half
uncovered. The fixed heading cap had no caller control.

## Resolution

The heading list now has its own bounded policy:

1. `render.visual.max_layout_headings` defaults to 12, preserving the existing
   default and truncation metadata.
2. `visual_layout_headings` / `--visual-layout-headings` overrides it per call,
   bounded to 1–500 and only with `visual_layout=true`.
3. `primary_heading` still comes from the whole DOM scan, and
   `headings_total`, `headings_truncated` and `limits.headings` report the
   effective bound and whether more headings exist.
4. The projection remains one bounded evaluation of the existing capture with
   no navigation, screenshot or extra network request.

Evidence: `internal/rendering/visual_layout_test.go` renders a 24-heading
document of generic wrappers at 390 and 1440 CSS px; the default returns 12
with truncation, an explicit 24 returns all headings including the last
lower-page heading, and an explicit 20 reports truthful truncation.
`internal/transport/visual_test.go` exercises the option on CLI and MCP and
the rejection paths. `internal/config` validates the configured bound.

Status: closed in v0.1.73.
