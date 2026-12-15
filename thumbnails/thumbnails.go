// Package thumbnails renders uploaded assets to small jpeg previews. The API
// only stores the result: generation runs in the thumbnail worker, fed by S3
// object-created events, so no upload path has to know about it.
package thumbnails

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"image"
	"image/draw"
	"image/jpeg"
	"math"
	"mime"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"time"

	"github.com/google/uuid"
	xdraw "golang.org/x/image/draw"
	"golang.org/x/image/font"
	"golang.org/x/image/font/gofont/gomono"
	"golang.org/x/image/font/opentype"
	"golang.org/x/image/math/fixed"

	_ "golang.org/x/image/bmp"
	_ "golang.org/x/image/tiff"
	_ "golang.org/x/image/webp"
	_ "image/gif"
	_ "image/png"
)

const (
	// size is the longest edge of a thumbnail.
	size        = 320
	jpegQuality = 80
	textLines   = 10

	// commandTimeout bounds one ffmpeg/pdftoppm run on hostile input.
	commandTimeout = 30 * time.Second
)

// ErrUnsupported means the file type has no preview; the asset keeps a null
// thumbnail_key and the UI falls back to an icon.
var ErrUnsupported = errors.New("no thumbnail for this file type")

// textTypes are file types that are text but do not use a text/* content type.
var textTypes = map[string]bool{
	"application/json":   true,
	"application/xml":    true,
	"application/yaml":   true,
	"application/x-yaml": true,
	"application/csv":    true,
}

// Key is the S3 key of one asset's thumbnail. It lives under thumbnails/
// while originals live under workspaces/, so the bucket notification that
// feeds the worker can never re-trigger on a generated thumbnail.
func Key(workspaceID, assetID uuid.UUID) string {
	return fmt.Sprintf("thumbnails/%s/%s.jpg", workspaceID, assetID)
}

// Generate renders one asset to a jpeg. It is deterministic for the same
// bytes, so callers should not retry its errors.
func Generate(ctx context.Context, contentType string, data []byte) ([]byte, error) {
	mediaType, _, _ := mime.ParseMediaType(contentType)
	switch {
	case strings.HasPrefix(mediaType, "image/"):
		img, err := decodeImageBounded(data)
		if err != nil {
			return nil, err
		}
		return encodeJPEG(fit(img))
	case mediaType == "application/pdf":
		return pdfThumbnail(ctx, data)
	case strings.HasPrefix(mediaType, "video/"):
		return videoThumbnail(ctx, data)
	case strings.HasPrefix(mediaType, "text/") || textTypes[mediaType]:
		return textThumbnail(data)
	}
	return nil, ErrUnsupported
}

// maxImagePixels bounds a decoded image: a 4MB upload can still be a
// decompression bomb (a tiny PNG that decodes to gigabytes of pixels), and the
// downscale happens only after Decode.
const maxImagePixels = 50_000_000

// decodeImageBounded checks the declared dimensions before decoding.
func decodeImageBounded(data []byte) (image.Image, error) {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil {
		return nil, err
	}
	if cfg.Width <= 0 || cfg.Height <= 0 || cfg.Width*cfg.Height > maxImagePixels {
		return nil, errors.New("image dimensions exceed the thumbnail limit")
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	return img, err
}

// fit scales an image down so its longest edge is size; it never upscales.
func fit(src image.Image) image.Image {
	bounds := src.Bounds()
	width, height := bounds.Dx(), bounds.Dy()
	if width <= 0 || height <= 0 {
		return src
	}
	scale := math.Min(float64(size)/float64(width), float64(size)/float64(height))
	if scale >= 1 {
		return src
	}
	dst := image.NewRGBA(image.Rect(0, 0,
		max(1, int(math.Round(float64(width)*scale))),
		max(1, int(math.Round(float64(height)*scale)))))
	xdraw.CatmullRom.Scale(dst, dst.Bounds(), src, bounds, xdraw.Src, nil)
	return dst
}

// canvas centers a fitted image on a white size x size square, for
// document-like previews where cropping would hide content.
func canvas(src image.Image) image.Image {
	dst := image.NewRGBA(image.Rect(0, 0, size, size))
	draw.Draw(dst, dst.Bounds(), image.White, image.Point{}, draw.Src)
	fitted := fit(src)
	bounds := fitted.Bounds()
	offset := image.Pt((size-bounds.Dx())/2, (size-bounds.Dy())/2)
	draw.Draw(dst, bounds.Add(offset), fitted, bounds.Min, draw.Over)
	return dst
}

func encodeJPEG(img image.Image) ([]byte, error) {
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, img, &jpeg.Options{Quality: jpegQuality}); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

// pdfThumbnail renders the first page with poppler's pdftoppm.
func pdfThumbnail(ctx context.Context, data []byte) ([]byte, error) {
	if _, err := exec.LookPath("pdftoppm"); err != nil {
		return nil, fmt.Errorf("pdftoppm is not installed: %w", err)
	}
	dir, err := os.MkdirTemp("", "thumb-pdf-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	in, out := filepath.Join(dir, "in.pdf"), filepath.Join(dir, "out")
	if err := os.WriteFile(in, data, 0o600); err != nil {
		return nil, err
	}
	cmd := exec.CommandContext(ctx, "pdftoppm",
		"-jpeg", "-f", "1", "-l", "1", "-scale-to", strconv.Itoa(size), "-singlefile", in, out)
	if output, err := cmd.CombinedOutput(); err != nil {
		return nil, fmt.Errorf("pdftoppm: %w: %s", err, output)
	}
	page, err := os.ReadFile(out + ".jpg")
	if err != nil {
		return nil, err
	}
	img, _, err := image.Decode(bytes.NewReader(page))
	if err != nil {
		return nil, err
	}
	return encodeJPEG(canvas(img))
}

// videoThumbnail grabs a frame with ffmpeg. One second in avoids the black
// fade-in frame; shorter clips produce no frame there, so it falls back to
// the very first one.
func videoThumbnail(ctx context.Context, data []byte) ([]byte, error) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		return nil, fmt.Errorf("ffmpeg is not installed: %w", err)
	}
	dir, err := os.MkdirTemp("", "thumb-video-")
	if err != nil {
		return nil, err
	}
	defer os.RemoveAll(dir)
	in, out := filepath.Join(dir, "in"), filepath.Join(dir, "out.jpg")
	if err := os.WriteFile(in, data, 0o600); err != nil {
		return nil, err
	}
	var lastErr error
	for _, seek := range []string{"1", "0"} {
		_ = os.Remove(out)
		cmd := exec.CommandContext(ctx, "ffmpeg", "-y", "-loglevel", "error", "-ss", seek, "-i", in,
			"-frames:v", "1", "-vf", fmt.Sprintf("scale='min(%d,iw)':-2", size), out)
		if output, err := cmd.CombinedOutput(); err != nil {
			lastErr = fmt.Errorf("ffmpeg: %w: %s", err, output)
			continue
		}
		frame, err := os.ReadFile(out)
		if err != nil || len(frame) == 0 {
			lastErr = errors.New("ffmpeg produced no frame")
			continue
		}
		img, _, err := image.Decode(bytes.NewReader(frame))
		if err != nil {
			lastErr = err
			continue
		}
		return encodeJPEG(fit(img))
	}
	return nil, lastErr
}

// textThumbnail draws the first lines of a text file in monospace.
func textThumbnail(data []byte) ([]byte, error) {
	parsed, err := opentype.Parse(gomono.TTF)
	if err != nil {
		return nil, err
	}
	face, err := opentype.NewFace(parsed, &opentype.FaceOptions{Size: 13, DPI: 72, Hinting: font.HintingFull})
	if err != nil {
		return nil, err
	}
	defer face.Close()

	dst := image.NewRGBA(image.Rect(0, 0, size, size))
	draw.Draw(dst, dst.Bounds(), image.White, image.Point{}, draw.Src)
	drawer := &font.Drawer{Dst: dst, Src: image.Black, Face: face}
	const margin, lineHeight = 12, 20
	for i, line := range firstLines(data) {
		drawer.Dot = fixed.P(margin, margin+16+i*lineHeight)
		drawer.DrawString(clip(face, line, size-2*margin))
	}
	return encodeJPEG(dst)
}

// firstLines returns at most textLines lines from the start of a text file,
// capped in bytes so a huge log never gets fully scanned.
func firstLines(data []byte) []string {
	if len(data) > 4096 {
		data = data[:4096]
	}
	lines := strings.Split(strings.ToValidUTF8(string(data), "\uFFFD"), "\n")
	if len(lines) > textLines {
		lines = lines[:textLines]
	}
	for i, line := range lines {
		line = strings.TrimSuffix(line, "\r")
		lines[i] = strings.ReplaceAll(line, "\t", "    ")
	}
	return lines
}

// clip shortens a line with an ellipsis until it fits in width pixels.
func clip(face font.Face, line string, width int) string {
	if font.MeasureString(face, line).Ceil() <= width {
		return line
	}
	runes := []rune(line)
	for len(runes) > 0 && font.MeasureString(face, string(runes)+"…").Ceil() > width {
		runes = runes[:len(runes)-1]
	}
	return string(runes) + "…"
}
