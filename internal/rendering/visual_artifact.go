package rendering

import (
	"bytes"
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"image/jpeg"
	"image/png"
	"strings"

	"github.com/josepavese/needlex/internal/platform"
)

const (
	visualJPEGQuality   = 82
	visualTileMinHeight = 240
)

type visualShot struct {
	data          []byte
	format        string
	degraded      bool
	degradeReason string
}

// captureVisualPNG captures the PNG once. Everything after it (annotation,
// byte-budget downgrade) works on those pixels instead of asking Chrome for a
// second shot.
func captureVisualPNG(ctx context.Context, cdp *cdpClient, sessionID string, mode VisualMode, clip *VisualRect) ([]byte, error) {
	shotCtx, cancel := context.WithTimeout(ctx, visualCaptureBudget)
	defer cancel()
	return cdpCaptureScreenshot(shotCtx, cdp, sessionID, mode, clip)
}

// finalizeVisualShot applies the byte budget. A PNG over budget is re-encoded
// locally instead of captured again: one CDP round trip is both cheaper and
// deterministic, and the downgrade is still reported.
func finalizeVisualShot(pngData []byte, maxBytes int64) visualShot {
	if maxBytes <= 0 || int64(len(pngData)) <= maxBytes {
		return visualShot{data: pngData, format: "png"}
	}
	if jpegData, encodeErr := encodeVisualJPEG(pngData); encodeErr == nil && int64(len(jpegData)) < maxBytes {
		return visualShot{
			data:          jpegData,
			format:        "jpeg",
			degraded:      true,
			degradeReason: "png_over_byte_budget",
		}
	}
	return visualShot{
		data:          pngData,
		format:        "png",
		degraded:      true,
		degradeReason: "over_byte_budget",
	}
}

func cdpCaptureScreenshot(ctx context.Context, cdp *cdpClient, sessionID string, mode VisualMode, clip *VisualRect) ([]byte, error) {
	params := map[string]any{
		"format":                "png",
		"fromSurface":           true,
		"captureBeyondViewport": mode != VisualViewport,
	}
	if clip != nil {
		params["clip"] = map[string]any{
			"x":      clip.X,
			"y":      clip.Y,
			"width":  clip.Width,
			"height": clip.Height,
			"scale":  1,
		}
	}
	result, err := cdp.command(ctx, sessionID, "Page.captureScreenshot", params)
	if err != nil {
		return nil, err
	}
	var shot struct {
		Data string `json:"data"`
	}
	if err := json.Unmarshal(result, &shot); err != nil {
		return nil, fmt.Errorf("decode screenshot envelope: %w", err)
	}
	if strings.TrimSpace(shot.Data) == "" {
		return nil, errors.New("renderer returned an empty screenshot")
	}
	data, err := base64.StdEncoding.DecodeString(shot.Data)
	if err != nil {
		return nil, fmt.Errorf("decode screenshot pixels: %w", err)
	}
	return data, nil
}

func visualCaptureName(mode VisualMode) string {
	if mode == VisualViewport {
		return "viewport"
	}
	return "beyond_viewport"
}

func writeVisualCapture(dir string, mode VisualMode, format string, data []byte) (string, error) {
	extension := ".png"
	if format == "jpeg" {
		extension = ".jpg"
	}
	return platform.WriteCaptureArtifact(dir, string(mode)+extension, data)
}

// writeVisualTiles slices a tall capture into readable frames. Each tile keeps
// the full width so reading order stays intact, and bodyHeight excludes the
// legend band appended by annotation.
func writeVisualTiles(dir string, data []byte, bodyHeight, tileHeight, maxTiles int) ([]VisualTile, error) {
	imageData, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	bounds := imageData.Bounds()
	width, height := bounds.Dx(), bounds.Dy()
	if bodyHeight > 0 && bodyHeight < height {
		height = bodyHeight
	}
	if tileHeight < visualTileMinHeight {
		return nil, fmt.Errorf("tile height %d is below %d", tileHeight, visualTileMinHeight)
	}
	tiles := make([]VisualTile, 0, height/tileHeight+1)
	for index, y := 0, 0; y < height && len(tiles) < maxTiles; index, y = index+1, y+tileHeight {
		bottom := min(y+tileHeight, height)
		crop := image.NewRGBA(image.Rect(0, 0, width, bottom-y))
		draw.Draw(crop, crop.Bounds(), imageData, image.Pt(bounds.Min.X, bounds.Min.Y+y), draw.Src)
		var buffer bytes.Buffer
		if err := png.Encode(&buffer, crop); err != nil {
			return nil, err
		}
		path, err := platform.WriteCaptureArtifact(dir, fmt.Sprintf("tile-%03d.png", index+1), buffer.Bytes())
		if err != nil {
			return nil, err
		}
		tiles = append(tiles, VisualTile{
			Path:       path,
			Y:          y,
			Height:     bottom - y,
			Bytes:      int64(buffer.Len()),
			Downscaled: width*(bottom-y) > visualConsumerPixels,
		})
	}
	return tiles, nil
}

// encodeVisualJPEG is the byte-budget downgrade: PNG keeps text crisp, JPEG
// keeps a full page inside a byte cap when the caller asks for one.
func encodeVisualJPEG(data []byte) ([]byte, error) {
	decoded, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	// Chrome PNGs decode to NRGBA, which the JPEG encoder cannot take
	// directly; JPEG has no alpha, and capture pixels are opaque anyway.
	bounds := decoded.Bounds()
	opaque := image.NewRGBA(bounds)
	draw.Draw(opaque, bounds, decoded, bounds.Min, draw.Src)
	var buffer bytes.Buffer
	if err := jpeg.Encode(&buffer, opaque, &jpeg.Options{Quality: visualJPEGQuality}); err != nil {
		return nil, err
	}
	return buffer.Bytes(), nil
}

func imageSize(data []byte) (int, int, error) {
	config, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return 0, 0, fmt.Errorf("read visual image size: %w", err)
	}
	return config.Width, config.Height, nil
}
