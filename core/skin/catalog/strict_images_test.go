package catalog

import (
	"bytes"
	"encoding/base64"
	"errors"
	"image"
	"image/jpeg"
	"testing"
)

func TestCheckPackageImageDecodesJPEGWithManyProgressiveScans(t *testing.T) {
	data, err := base64.StdEncoding.DecodeString(manyScanJPEG)
	if err != nil {
		t.Fatal(err)
	}
	if pixels, err := CheckPackageImage("image/jpeg", data, 1024); pixels != 1024 || err != nil {
		t.Fatalf("multi-scan JPEG pixels = %d, err = %v", pixels, err)
	}
	if _, err := CheckPackageImage("image/jpeg", data, 1023); !errors.Is(err, ErrImageLimit) {
		t.Fatalf("multi-scan JPEG over budget: %v", err)
	}
}

const manyScanJPEG = "/9j/4AAQSkZJRgABAQAAAQABAAD/2wBDAAgGBgcGBQgHBwcJCQgKDBQNDAsLDBkSEw8UHRofHh0aHBwgJC4nICIsIxwcKDcpLDAxNDQ0Hyc5PTgyPC4zNDL/2wBDAQkJCQwLDBgNDRgyIRwhMjIyMjIyMjIyMjIyMjIyMjIyMjIyMjIyMjIyMjIyMjIyMjIyMjIyMjIyMjIyMjIyMjL/wgARCAAgACADASIAAhEBAxEB/8QAFQABAQAAAAAAAAAAAAAAAAAAAAb/xAAWAQEBAQAAAAAAAAAAAAAAAAAABgf/2gAMAwEAAhADEAAAAIsTO4gAAf/EABQQAQAAAAAAAAAAAAAAAAAAAED/2gAIAQEAAQEAB//EABQQAQAAAAAAAAAAAAAAAAAAAED/2gAIAQEAAgIAB//EABQQAQAAAAAAAAAAAAAAAAAAAED/2gAIAQEAAwMAB//EABQQAQAAAAAAAAAAAAAAAAAAAED/2gAIAQEABAQAB//EABQQAQAAAAAAAAAAAAAAAAAAAED/2gAIAQEABQUAB//EABQQAQAAAAAAAAAAAAAAAAAAAED/2gAIAQEABgYAB//EABQQAQAAAAAAAAAAAAAAAAAAAED/2gAIAQEABwcAB//EABQQAQAAAAAAAAAAAAAAAAAAAED/2gAIAQEACAgAB//EABQQAQAAAAAAAAAAAAAAAAAAAED/2gAIAQEACQkAB//EABQQAQAAAAAAAAAAAAAAAAAAAED/2gAIAQEACgoAB//EABQQAQAAAAAAAAAAAAAAAAAAAED/2gAIAQEACwsAB//EABQQAQAAAAAAAAAAAAAAAAAAAED/2gAIAQEADAwAB//EABQQAQAAAAAAAAAAAAAAAAAAAED/2gAIAQEADQ0AB//EABQQAQAAAAAAAAAAAAAAAAAAAED/2gAIAQEADg4AB//EABQQAQAAAAAAAAAAAAAAAAAAAED/2gAIAQEADw8AB//EABQQAQAAAAAAAAAAAAAAAAAAAED/2gAIAQEAEBAAB//EABQQAQAAAAAAAAAAAAAAAAAAAED/2gAIAQEAEREAB//EABQQAQAAAAAAAAAAAAAAAAAAAED/2gAIAQEAEhIAB//EABQQAQAAAAAAAAAAAAAAAAAAAED/2gAIAQEAExMAB//EABQQAQAAAAAAAAAAAAAAAAAAAED/2gAIAQEAFBQAB//EABQQAQAAAAAAAAAAAAAAAAAAAED/2gAIAQEAFRUAB//EABQQAQAAAAAAAAAAAAAAAAAAAED/2gAIAQEAFhYAB//EABQQAQAAAAAAAAAAAAAAAAAAAED/2gAIAQEAFxcAB//EABQQAQAAAAAAAAAAAAAAAAAAAED/2gAIAQEAGBgAB//EABQQAQAAAAAAAAAAAAAAAAAAAED/2gAIAQEAGRkAB//EABQQAQAAAAAAAAAAAAAAAAAAAED/2gAIAQEAGhoAB//EABQQAQAAAAAAAAAAAAAAAAAAAED/2gAIAQEAGxsAB//EABQQAQAAAAAAAAAAAAAAAAAAAED/2gAIAQEAHBwAB//EABQQAQAAAAAAAAAAAAAAAAAAAED/2gAIAQEAHR0AB//EABQQAQAAAAAAAAAAAAAAAAAAAED/2gAIAQEAHh4AB//EABQQAQAAAAAAAAAAAAAAAAAAAED/2gAIAQEAHx8AB//EABQQAQAAAAAAAAAAAAAAAAAAAED/2gAIAQEAICAAB//Z"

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
