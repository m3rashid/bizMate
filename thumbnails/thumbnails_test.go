package thumbnails

import (
	"bytes"
	"context"
	"errors"
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"os/exec"
	"testing"

	"github.com/google/uuid"
)

func pngBytes(t *testing.T, width, height int) []byte {
	t.Helper()
	img := image.NewRGBA(image.Rect(0, 0, width, height))
	for x := 0; x < width; x++ {
		for y := 0; y < height; y++ {
			img.Set(x, y, color.RGBA{R: 200, G: 40, B: 40, A: 255})
		}
	}
	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		t.Fatalf("encode png: %v", err)
	}
	return buf.Bytes()
}

func decodeJPEG(t *testing.T, data []byte) image.Image {
	t.Helper()
	img, err := jpeg.Decode(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("generated thumbnail is not a jpeg: %v", err)
	}
	return img
}

func TestGenerateImageFitsWithinSize(t *testing.T) {
	thumb, err := Generate(context.Background(), "image/png", pngBytes(t, 1000, 500))
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	bounds := decodeJPEG(t, thumb).Bounds()
	if bounds.Dx() != size || bounds.Dy() != size/2 {
		t.Fatalf("thumbnail bounds = %v, want %dx%d", bounds, size, size/2)
	}
}

func TestGenerateImageDoesNotUpscale(t *testing.T) {
	thumb, err := Generate(context.Background(), "image/png", pngBytes(t, 40, 20))
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	bounds := decodeJPEG(t, thumb).Bounds()
	if bounds.Dx() != 40 || bounds.Dy() != 20 {
		t.Fatalf("thumbnail bounds = %v, want 40x20", bounds)
	}
}

func TestGenerateText(t *testing.T) {
	data := []byte("first line\nsecond line\n" + string(bytes.Repeat([]byte("x"), 2000)))
	thumb, err := Generate(context.Background(), "text/plain", data)
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	bounds := decodeJPEG(t, thumb).Bounds()
	if bounds.Dx() != size || bounds.Dy() != size {
		t.Fatalf("thumbnail bounds = %v, want %dx%d", bounds, size, size)
	}
}

func TestGenerateUnsupported(t *testing.T) {
	if _, err := Generate(context.Background(), "application/zip", []byte("PK")); !errors.Is(err, ErrUnsupported) {
		t.Fatalf("generate zip = %v, want ErrUnsupported", err)
	}
}

func TestGenerateVideo(t *testing.T) {
	if _, err := exec.LookPath("ffmpeg"); err != nil {
		t.Skip("ffmpeg not installed")
	}
	video := t.TempDir() + "/in.mp4"
	cmd := exec.Command("ffmpeg", "-y", "-loglevel", "error", "-f", "lavfi", "-i", "testsrc=duration=2:size=64x48:rate=5", video)
	if output, err := cmd.CombinedOutput(); err != nil {
		t.Skipf("could not build a test video: %v: %s", err, output)
	}
	data, err := os.ReadFile(video)
	if err != nil {
		t.Fatalf("read video: %v", err)
	}
	thumb, err := Generate(context.Background(), "video/mp4", data)
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	if bounds := decodeJPEG(t, thumb).Bounds(); bounds.Dx() != 64 {
		t.Fatalf("thumbnail bounds = %v, want width 64", bounds)
	}
}

func TestGeneratePDF(t *testing.T) {
	if _, err := exec.LookPath("pdftoppm"); err != nil {
		t.Skip("pdftoppm not installed")
	}
	data, err := os.ReadFile("testdata/sample.pdf")
	if err != nil {
		t.Fatalf("read fixture: %v", err)
	}
	thumb, err := Generate(context.Background(), "application/pdf", data)
	if err != nil {
		t.Fatalf("generate: %v", err)
	}
	bounds := decodeJPEG(t, thumb).Bounds()
	if bounds.Dx() != size || bounds.Dy() != size {
		t.Fatalf("thumbnail bounds = %v, want %dx%d", bounds, size, size)
	}
}

func TestObjectKeys(t *testing.T) {
	body := []byte(`{"Records":[
		{"s3":{"object":{"key":"workspaces/ws-1/assets/asset-1"}}},
		{"s3":{"object":{"key":"workspaces%2Fws-2%2Fassets%2Fasset+2"}}},
		{"s3":{"object":{"key":""}}}
	]}`)
	keys, err := ObjectKeys(body)
	if err != nil {
		t.Fatalf("object keys: %v", err)
	}
	want := []string{"workspaces/ws-1/assets/asset-1", "workspaces/ws-2/assets/asset 2"}
	if len(keys) != len(want) {
		t.Fatalf("keys = %v, want %v", keys, want)
	}
	for i := range want {
		if keys[i] != want[i] {
			t.Fatalf("keys = %v, want %v", keys, want)
		}
	}
}

func TestObjectKeysRejectsGarbage(t *testing.T) {
	if _, err := ObjectKeys([]byte("not json")); err == nil {
		t.Fatal("garbage body decoded without error")
	}
}

func TestKey(t *testing.T) {
	workspaceID, assetID := uuid.MustParse("018f0000-0000-7000-8000-000000000001"), uuid.MustParse("018f0000-0000-7000-8000-000000000002")
	want := "thumbnails/018f0000-0000-7000-8000-000000000001/018f0000-0000-7000-8000-000000000002.jpg"
	if got := Key(workspaceID, assetID); got != want {
		t.Fatalf("Key = %q, want %q", got, want)
	}
}
