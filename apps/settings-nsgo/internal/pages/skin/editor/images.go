package editor

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"image"
	_ "image/gif" // GIF decorations and backgrounds
	_ "image/jpeg"
	"image/png"

	"msime/settings-nsgo/internal/pages/skin/editor/keyboard"
)

// ImageError is why a picked image cannot go into the draft, by code; the page words it.
type ImageError struct{ Code string }

func (e ImageError) Error() string { return "editor: image " + e.Code }

// Image error codes.
const (
	ImageUnsupported     = "unsupported"
	ImageUndecodable     = "undecodable"
	ImageAnimatedTooBig  = "animated_too_large"
	ImageCannotShrink    = "cannot_shrink"
	ImageStillTooLarge   = "still_too_large"
	imageShrinkAttempts  = 12
	imageShrinkFactor    = 0.8
	imageJPEGQuality     = 88
	pngChunkHeaderLength = 8
)

func containsASCII(b []byte, s string, limit int) bool {
	if limit > len(b) {
		limit = len(b)
	}
	return bytes.Contains(b[:limit], []byte(s))
}

// IsAnimated reports whether an image moves (isAnimatedImage): an APNG has acTL before its first IDAT, an animated WebP an ANIM chunk, an animated GIF the NETSCAPE loop extension. A moving image cannot be shrunk on the page without losing all but its first frame.
func IsAnimated(b []byte, contentType string) bool {
	switch contentType {
	case "image/png":
		for off := 8; off+pngChunkHeaderLength <= len(b); {
			length := int(binary.BigEndian.Uint32(b[off : off+4]))
			name := string(b[off+4 : off+8])
			if name == "acTL" {
				return true
			}
			if name == "IDAT" {
				return false
			}
			off += 12 + length
		}
		return false
	case "image/webp":
		return containsASCII(b, "ANIM", 4096)
	case "image/gif":
		return containsASCII(b, "NETSCAPE2.0", len(b))
	}
	return false
}

// ReadImage takes a picked image into the draft (readDraftImage): PNG (APNG too), JPEG, GIF and WebP by their header. A still image over 1 MB or 2048 pixels a side is shrunk in proportion, a PNG staying a PNG for its transparency and the rest becoming JPEG; a moving one is refused, since shrinking would drop its frames. width and height are the picker's, 0 when it did not say; the host checks every frame against the same limits on save.
func ReadImage(name string, data []byte, width, height int) (Image, error) {
	contentType := keyboard.Sniff(data)
	if contentType == "" {
		return Image{}, ImageError{ImageUnsupported}
	}
	if name == "" {
		name = "image"
	}
	if w, h, ok := keyboard.PixelSize(data); ok {
		width, height = w, h
	}
	if width <= 0 || height <= 0 {
		return Image{}, ImageError{ImageUndecodable}
	}
	animated := IsAnimated(data, contentType)
	if len(data) <= imageBytes && width <= imageSide && height <= imageSide {
		return Image{FileName: name, ContentType: contentType, Data: base64.StdEncoding.EncodeToString(data), ByteLength: len(data),
			Width: width, Height: height, Animated: animated}, nil
	}
	if animated {
		return Image{}, ImageError{ImageAnimatedTooBig}
	}
	src, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return Image{}, ImageError{ImageCannotShrink}
	}
	output := "image/jpeg"
	if contentType == "image/png" {
		output = "image/png"
	}
	scale := min(1, float64(imageSide)/float64(max(width, height)))
	for range imageShrinkAttempts {
		w, h := max(1, int(float64(width)*scale+0.5)), max(1, int(float64(height)*scale+0.5))
		scaled := keyboard.Scale(src, w, h)
		var out []byte
		if output == "image/png" {
			var buf bytes.Buffer
			if err := png.Encode(&buf, scaled); err != nil {
				return Image{}, ImageError{ImageCannotShrink}
			}
			out = buf.Bytes()
		} else if out, err = keyboard.EncodeJPEG(scaled, imageJPEGQuality); err != nil {
			return Image{}, ImageError{ImageCannotShrink}
		}
		if len(out) <= imageBytes {
			return Image{FileName: name, ContentType: output, Data: base64.StdEncoding.EncodeToString(out), ByteLength: len(out), Width: w, Height: h}, nil
		}
		scale *= imageShrinkFactor
	}
	return Image{}, ImageError{ImageStillTooLarge}
}
