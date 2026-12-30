# Bounded rendered inventory of selected assets and section positions

Source: external integration report for Needle-X v0.1.70 on Linux (GitHub #11).

## Report

A responsive page review needed the image URL the browser actually selected
at each viewport (not every `srcset` candidate), repeated placements of that
URL, and the rendered section outlines with vertical bounds. A follow-up added
the horizontally clipped card-rail case: the projection must locate each
sampled card within the rail and distinguish a horizontal rail from a vertical
stack.

## Resolution

`visual_layout` now extends the bounded projection of the same captured frame
with:

1. `sections` in document order (`ordinal`, `label`, `rect` with vertical
   bounds) for primary visible `section`/`role=region` outlines; nested
   duplicates are skipped and responsive hidden sections contribute nothing.
2. `assets` grouped by the browser-selected URL (`img.currentSrc`,
   `video`/`audio.currentSrc`, resolved absolute), so a `picture`/`srcset`
   reports only the chosen variant. Repeated URLs keep every placement with
   its `rect`, containing `section`/`section_ordinal`, `loaded`/`state`
   (`loaded`/`unobserved`/`failed`) and `visible`/`clipped` against the
   viewport and clipping rails.
3. Explicit bounds: `sections_total`, `assets_total`,
   `asset_placements_total`, `sections_truncated`, `assets_truncated` and
   `limits`; `visual_layout_limit` (`--visual-layout-limit` /
   `render.visual.max_layout_samples`) lowers the cap and reports truncation.

The collector is one bounded runtime evaluation in the existing render. It
performs no navigation and no extra asset fetch, so responsive variants are
not requested by the projection.

Evidence: `internal/rendering/visual_layout_test.go` exercises mobile and
desktop `picture` selection, repeated images, labelled sections, an unloaded
image, a horizontally clipped card rail and an explicit low limit against a
real browser render.

Status: closed in v0.1.72.
