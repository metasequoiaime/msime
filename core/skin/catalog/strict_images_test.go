package catalog

import (
	"bytes"
	"errors"
	"image"
	"image/jpeg"
	"testing"
)

func TestCheckPackageImageDecodesCompleteJPEGWithBudget(t *testing.T) {
	var encoded bytes.Buffer
	if err := jpeg.Encode(&encoded, image.NewGray(image.Rect(0, 0, 12, 8)), nil); err != nil {
		t.Fatal(err)
	}
	data := encoded.Bytes()
	if pixels, err := CheckPackageImage("image/jpeg", data, 96); pixels != 96 || err != nil {
		t.Fatalf("JPEG pixels = %d, err = %v", pixels, err)
	}
	if _, err := CheckPackageImage("image/jpeg", data, 95); !errors.Is(err, ErrImageLimit) {
		t.Fatalf("JPEG over budget: %v", err)
	}
	if _, err := CheckPackageImage("image/jpeg", data[:len(data)-2], 96); !errors.Is(err, errInvalidImage) {
		t.Fatalf("JPEG without EOI: %v", err)
	}
	if _, err := CheckPackageImage("image/png", data, 96); !errors.Is(err, errInvalidImage) {
		t.Fatalf("JPEG named as PNG: %v", err)
	}
}

func TestCheckPackageImageRejectsInvalidGIFFrames(t *testing.T) {
	data := testSkinGIF(t, 6, 4, 3)
	if pixels, err := CheckPackageImage("image/gif", data, 72); pixels != 72 || err != nil {
		t.Fatalf("GIF pixels = %d, err=%v", pixels, err)
	}
	if _, err := CheckPackageImage("image/gif", data, 71); !errors.Is(err, ErrImageLimit) {
		t.Fatalf("GIF over budget: %v", err)
	}
	if _, err := CheckPackageImage("image/gif", data[:len(data)-1], 72); !errors.Is(err, errInvalidImage) {
		t.Fatalf("GIF with incomplete trailer: %v", err)
	}
}

func TestCheckPackageImageFullyDecodesWebP(t *testing.T) {
	for _, encoded := range []string{testWebPLossless, testWebPLossy} {
		data := testWebPBytes(t, encoded)
		if pixels, err := CheckPackageImage("image/webp", data, 4); pixels != 4 || err != nil {
			t.Fatalf("static WebP pixels = %d, err=%v", pixels, err)
		}
	}
	chunks := testWebPBytes(t, testWebPLossless)[12:]
	data := testWebPAnimation(6, 4, 3, chunks)
	if pixels, err := CheckPackageImage("image/webp", data, 72); pixels != 72 || err != nil {
		t.Fatalf("WebP pixels = %d, err=%v", pixels, err)
	}
	if _, err := CheckPackageImage("image/webp", data, 71); !errors.Is(err, ErrImageLimit) {
		t.Fatalf("WebP over budget: %v", err)
	}
	badPixels := testWebPChunk("VP8L", chunks[8:13])
	badFrame := testWebPAnimation(6, 4, 1, badPixels)
	if _, err := CheckPackageImage("image/webp", badFrame, 72); !errors.Is(err, errInvalidImage) {
		t.Fatalf("WebP with truncated frame pixels: %v", err)
	}
}
