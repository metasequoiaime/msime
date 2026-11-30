package catalog

import (
	"bytes"
	"encoding/binary"
	"errors"
	"image"
	"image/color"
	"image/png"
	"testing"
)

func TestCheckPackageImageFullyDecodesAPNG(t *testing.T) {
	for _, tc := range []struct {
		name           string
		defaultIsFrame bool
		pixels         uint64
	}{
		{name: "separate default", pixels: 18},
		{name: "animated default", defaultIsFrame: true, pixels: 12},
	} {
		t.Run(tc.name, func(t *testing.T) {
			data := testAPNG(t, tc.defaultIsFrame, false)
			if pixels, err := CheckPackageImage("image/png", data, tc.pixels); pixels != tc.pixels || err != nil {
				t.Fatalf("APNG pixels=%d, err=%v", pixels, err)
			}
			if _, err := CheckPackageImage("image/png", data, tc.pixels-1); !errors.Is(err, ErrImageLimit) {
				t.Fatalf("APNG over budget: %v", err)
			}
			if _, err := CheckPackageImage("image/png", testAPNG(t, tc.defaultIsFrame, true), tc.pixels); !errors.Is(err, errInvalidImage) {
				t.Fatalf("APNG with invalid last frame: %v", err)
			}
		})
	}
}

func testAPNG(t *testing.T, defaultIsFrame, damageLastFrame bool) []byte {
	t.Helper()
	defaultHeader, defaultIDAT := testAPNGImage(t, 3, 2)
	_, frameIDAT := testAPNGImage(t, 2, 1)
	data := appendPNGChunk([]byte("\x89PNG\r\n\x1a\n"), "IHDR", defaultHeader)
	data = appendPNGChunk(data, "acTL", []byte{0, 0, 0, 2, 0, 0, 0, 0})

	var sequence uint32
	appendControl := func(width, height, x, y uint32) {
		var body [26]byte
		binary.BigEndian.PutUint32(body[0:4], sequence)
		binary.BigEndian.PutUint32(body[4:8], width)
		binary.BigEndian.PutUint32(body[8:12], height)
		binary.BigEndian.PutUint32(body[12:16], x)
		binary.BigEndian.PutUint32(body[16:20], y)
		data = appendPNGChunk(data, "fcTL", body[:])
		sequence++
	}
	appendFrame := func(pixels []byte) {
		appendControl(2, 1, 1, 1)
		for _, half := range [][]byte{pixels[:len(pixels)/2], pixels[len(pixels)/2:]} {
			body := binary.BigEndian.AppendUint32(nil, sequence)
			data = appendPNGChunk(data, "fdAT", append(body, half...))
			sequence++
		}
	}

	if defaultIsFrame {
		appendControl(3, 2, 0, 0)
	}
	data = appendPNGChunk(data, "IDAT", defaultIDAT)
	if !defaultIsFrame {
		appendFrame(frameIDAT)
	}
	if damageLastFrame {
		frameIDAT = frameIDAT[:len(frameIDAT)-3]
	}
	appendFrame(frameIDAT)
	return appendPNGChunk(data, "IEND", nil)
}

func testAPNGImage(t *testing.T, width, height int) (header, compressed []byte) {
	t.Helper()
	var encoded bytes.Buffer
	pixels := image.NewNRGBA(image.Rect(0, 0, width, height))
	pixels.SetNRGBA(0, 0, color.NRGBA{R: 255, A: 128})
	if err := png.Encode(&encoded, pixels); err != nil {
		t.Fatal(err)
	}
	for chunks := encoded.Bytes()[8:]; len(chunks) >= 12; {
		end := int(binary.BigEndian.Uint32(chunks[:4])) + 8
		switch string(chunks[4:8]) {
		case "IHDR":
			header = chunks[8:end]
		case "IDAT":
			compressed = append(compressed, chunks[8:end]...)
		}
		chunks = chunks[end+4:]
	}
	return header, compressed
}
