package keyboard

import (
	"bytes"
	"encoding/base64"
	"errors"
	"image"
	"image/color"
	_ "image/gif" // GIF photos and artwork
	"image/jpeg"
	_ "image/png" // PNG photos and artwork
)

// PhotoMaxBytes bounds a design's photo (TOUCH_SKIN_IMAGE_MAX_BYTES; client-core's validate accepts 512,000 bytes).
const PhotoMaxBytes = 512_000

// PhotoMaxSide is the longest side a compressed photo keeps.
const PhotoMaxSide = 1024

// ErrPhoto is why a photo could not be prepared: it does not decode, or it is still too large at the lowest quality.
var ErrPhoto = errors.New("keyboard: the photo cannot be decoded or compressed")

// Sniff names the image type the bytes start with: image/png, image/jpeg, image/gif or image/webp, "" for anything else (sniffImageType).
func Sniff(b []byte) string {
	switch {
	case bytes.HasPrefix(b, []byte("\x89PNG\r\n\x1a\n")):
		return "image/png"
	case bytes.HasPrefix(b, []byte{0xFF, 0xD8, 0xFF}):
		return "image/jpeg"
	case bytes.HasPrefix(b, []byte("GIF8")):
		return "image/gif"
	case len(b) >= 12 && string(b[:4]) == "RIFF" && string(b[8:12]) == "WEBP":
		return "image/webp"
	}
	return ""
}

// PreparePhoto turns picked bytes into a design photo (readAndCompressTouchSkinPhoto): scaled to PhotoMaxSide and stored as a JPEG at the highest of 0.8, 0.6, 0.4 and 0.2 that fits PhotoMaxBytes. A WebP, which this build cannot decode, is kept as it is when it already fits.
func PreparePhoto(data []byte) (string, error) {
	if Sniff(data) == "image/webp" {
		if len(data) <= PhotoMaxBytes {
			return base64.StdEncoding.EncodeToString(data), nil
		}
		return "", ErrPhoto
	}
	img, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return "", ErrPhoto
	}
	return compress(img)
}

// BoundArtwork is an AI proposal's artwork as a design photo (boundTouchSkinArtwork): kept when it fits PhotoMaxBytes, else compressed as a picked photo is.
func BoundArtwork(b64 string) (string, error) {
	data, err := base64.StdEncoding.DecodeString(b64)
	if err != nil || len(data) == 0 {
		return "", ErrPhoto
	}
	if len(data) <= PhotoMaxBytes {
		return b64, nil
	}
	return PreparePhoto(data)
}

func compress(img image.Image) (string, error) {
	b := img.Bounds()
	if b.Dx() <= 0 || b.Dy() <= 0 {
		return "", ErrPhoto
	}
	scale := min(1, float64(PhotoMaxSide)/float64(max(b.Dx(), b.Dy())))
	scaled := Scale(img, max(1, int(float64(b.Dx())*scale+0.5)), max(1, int(float64(b.Dy())*scale+0.5)))
	for _, q := range []int{80, 60, 40, 20} {
		out, err := EncodeJPEG(scaled, q)
		if err != nil {
			return "", ErrPhoto
		}
		if len(out) <= PhotoMaxBytes {
			return base64.StdEncoding.EncodeToString(out), nil
		}
	}
	return "", ErrPhoto
}

// EncodeJPEG encodes img at quality q (1-100) over black, as a canvas exports a transparent image to JPEG.
func EncodeJPEG(img image.Image, q int) ([]byte, error) {
	var buf bytes.Buffer
	if err := jpeg.Encode(&buf, opaque(img), &jpeg.Options{Quality: q}); err != nil {
		return nil, err
	}
	return buf.Bytes(), nil
}

func opaque(img image.Image) image.Image {
	b := img.Bounds()
	out := image.NewRGBA(b)
	for y := b.Min.Y; y < b.Max.Y; y++ {
		for x := b.Min.X; x < b.Max.X; x++ {
			r, g, bl, _ := img.At(x, y).RGBA()
			out.SetRGBA(x, y, color.RGBA{uint8(r >> 8), uint8(g >> 8), uint8(bl >> 8), 0xFF})
		}
	}
	return out
}

// Scale resamples img to w×h with bilinear filtering, keeping alpha.
func Scale(img image.Image, w, h int) *image.NRGBA {
	src := image.NewNRGBA(img.Bounds())
	sb := src.Bounds()
	for y := sb.Min.Y; y < sb.Max.Y; y++ {
		for x := sb.Min.X; x < sb.Max.X; x++ {
			src.Set(x, y, img.At(x, y))
		}
	}
	dst := image.NewNRGBA(image.Rect(0, 0, w, h))
	sw, sh := sb.Dx(), sb.Dy()
	if sw == w && sh == h {
		copy(dst.Pix, src.Pix)
		return dst
	}
	fx, fy := float64(sw)/float64(w), float64(sh)/float64(h)
	for y := range h {
		sy := (float64(y)+0.5)*fy - 0.5
		y0 := clampInt(int(sy), 0, sh-1)
		y1 := clampInt(y0+1, 0, sh-1)
		wy := sy - float64(y0)
		if wy < 0 {
			wy = 0
		}
		for x := range w {
			sx := (float64(x)+0.5)*fx - 0.5
			x0 := clampInt(int(sx), 0, sw-1)
			x1 := clampInt(x0+1, 0, sw-1)
			wx := sx - float64(x0)
			if wx < 0 {
				wx = 0
			}
			o := dst.PixOffset(x, y)
			for c := range 4 {
				p := func(px, py int) float64 { return float64(src.Pix[src.PixOffset(px+sb.Min.X, py+sb.Min.Y)+c]) }
				top := p(x0, y0)*(1-wx) + p(x1, y0)*wx
				bottom := p(x0, y1)*(1-wx) + p(x1, y1)*wx
				dst.Pix[o+c] = uint8(top*(1-wy) + bottom*wy + 0.5)
			}
		}
	}
	return dst
}

func clampInt(v, lo, hi int) int { return min(max(v, lo), hi) }

// PixelSize is the size of a PNG, JPEG or GIF in pixels; ok is false for anything this build cannot read, a WebP included.
func PixelSize(data []byte) (w, h int, ok bool) {
	cfg, _, err := image.DecodeConfig(bytes.NewReader(data))
	if err != nil || cfg.Width <= 0 || cfg.Height <= 0 {
		return 0, 0, false
	}
	return cfg.Width, cfg.Height, true
}
