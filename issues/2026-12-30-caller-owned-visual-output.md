# Caller-owned bounded output for visual capture rasters

Source: external integration report for Needle-X v0.1.70 on Linux (GitHub #13).

## Report

Repeated visual captures accumulated rasters under the persistent state root.
Exporting returned files did not release those source copies, and the
persistent allowance later blocked invocations including `doctor`. The broad
prune action also covered historical evidence that needed to be preserved.

## Resolution

`read` / `web_read` accept `--visual-output-dir` / `visual_output_dir`:

1. When set, the capture directory is created beneath the caller-owned
   directory, resolved through symlinks, and every artifact write is confined
   with `os.Root`; names stay plain and traversal escapes are rejected.
2. `visual_capture.output` reports `directory`, `caller_owned` and
   `persistent_copies`. Caller-owned captures report `caller_owned: true`
   with `persistent_copies: false` and never write under the state `visual/`
   tree. Managed captures keep `persistent_copies: true`.
3. Trace, proof and fingerprint reading metadata remain in the state root, so
   deleting the caller directory retires the rasters without losing history.
4. A failed capture before raster materialization leaves no empty output
   directory.

Evidence: `internal/platform/capture_store_test.go` checks confinement and
symlink escape; `internal/rendering/visual_capture_test.go` runs repeated
caller-owned captures and a failed capture against a real browser;
`internal/transport/visual_test.go` checks both public transports and the
manifest contract.

Status: closed in v0.1.72.
