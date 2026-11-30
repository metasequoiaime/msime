package catalog

import (
	"bytes"
	"encoding/binary"
	"hash/crc32"
	"image"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func TestLoadReadsWindowImagesAndCountsSharedPreviewOnce(t *testing.T) {
	preview := testSkinPNG(t, 2048, 2048)
	var background bytes.Buffer
	if err := jpeg.Encode(&background, image.NewGray(image.Rect(0, 0, 64, 64)), nil); err != nil {
		t.Fatal(err)
	}
	root := writeImageManifest(t, `
[candidate_window.decoration]
top_inset_dip = 24
width_dip = 60
motion = "float"

[candidate_window.background]
image = "background.jpg"
fit = "contain"
opacity = 0.5
`, map[string][]byte{"preview.png": preview, "background.jpg": background.Bytes()})
	value, err := Load(root, "images")
	if err != nil {
		t.Fatalf("err=%v", err)
	}
	want := SkinBackground{Image: "background.jpg", Fit: BackgroundFitContain, Opacity: 0.5}
	if value.DecorationImage == nil || *value.DecorationImage != "preview.png" ||
		value.DecorationFrames != 1 || value.DecorationMotion != DecorationMotionFloat ||
		value.Background == nil || *value.Background != want {
		t.Fatalf("images = %#v", value)
	}
}

func TestLoadChecksWindowImageBudgets(t *testing.T) {
	for _, tc := range []struct {
		name    string
		preview []byte
		want    error
	}{
		{"side", testSkinPNG(t, 2049, 1), errImageDimensions},
		{"default image excluded from animation", testSkinAPNG(t, 1000, 1000, 8, false), errImageDimensions},
		{"too many animation frames", testSkinAPNG(t, 1, 1, 121, true), errTooManyFrames},
		{"file size", make([]byte, MaxResourceBytes+1), errImageTooLarge},
	} {
		t.Run(tc.name, func(t *testing.T) {
			root := writeImageManifest(t, "", map[string][]byte{"preview.png": tc.preview})
			if _, err := Load(root, "images"); err != tc.want {
				t.Fatalf("err=%v, want %v", err, tc.want)
			}
		})
	}
}

func TestLoadReadsAPNGDecorationAtPixelBudget(t *testing.T) {
	root := writeImageManifest(t, `
[candidate_window.decoration]
top_inset_dip = 24
width_dip = 60
image = "preview.png"
`, map[string][]byte{"preview.png": testSkinAPNG(t, 1000, 1000, 8, true)})
	value, err := Load(root, "images")
	if err != nil || value.DecorationFrames != 8 {
		t.Fatalf("summary=%#v err=%v", value, err)
	}
}

func writeImageManifest(t *testing.T, window string, images map[string][]byte) string {
	t.Helper()
	root := t.TempDir()
	directory := filepath.Join(root, "images")
	if err := os.Mkdir(directory, 0o700); err != nil {
		t.Fatal(err)
	}
	manifest := `schema_version = 2
id = "images"
name = "Images"
version = "1"
base = "system"
preview = "preview.png"
[supports]
layouts = ["horizontal"]
themes = ["light"]
[candidate_window]
` + window
	if err := os.WriteFile(filepath.Join(directory, "skin.toml"), []byte(manifest), 0o600); err != nil {
		t.Fatal(err)
	}
	for name, contents := range images {
		if err := os.WriteFile(filepath.Join(directory, name), contents, 0o600); err != nil {
			t.Fatal(err)
		}
	}
	return root
}

func testSkinPNG(t *testing.T, width, height int) []byte {
	t.Helper()
	var file bytes.Buffer
	if err := png.Encode(&file, image.NewGray(image.Rect(0, 0, width, height))); err != nil {
		t.Fatal(err)
	}
	return file.Bytes()
}

func testSkinAPNG(t *testing.T, width, height, frames int, defaultIsFrame bool) []byte {
	t.Helper()
	static := testSkinPNG(t, width, height)
	file := bytes.NewBuffer(bytes.Clone(static[:33]))
	var animation [8]byte
	binary.BigEndian.PutUint32(animation[:4], uint32(frames))
	writePNGTestChunk(file, "acTL", animation[:])

	var frame [26]byte
	binary.BigEndian.PutUint32(frame[4:8], uint32(width))
	binary.BigEndian.PutUint32(frame[8:12], uint32(height))
	frame[21] = 1
	frame[23] = 10
	sequence := uint32(0)
	if defaultIsFrame {
		writePNGTestChunk(file, "fcTL", frame[:])
		sequence++
		frames--
	}

	idat := static[33 : len(static)-12]
	file.Write(idat)
	for range frames {
		binary.BigEndian.PutUint32(frame[:4], sequence)
		writePNGTestChunk(file, "fcTL", frame[:])
		sequence++
		for chunks := idat; len(chunks) > 0; {
			length := int(binary.BigEndian.Uint32(chunks[:4]))
			body := binary.BigEndian.AppendUint32(nil, sequence)
			body = append(body, chunks[8:8+length]...)
			writePNGTestChunk(file, "fdAT", body)
			sequence++
			chunks = chunks[12+length:]
		}
	}
	file.Write(static[len(static)-12:])
	return file.Bytes()
}

func writePNGTestChunk(file *bytes.Buffer, kind string, body []byte) {
	data := binary.BigEndian.AppendUint32(nil, uint32(len(body)))
	data = append(data, kind...)
	data = append(data, body...)
	file.Write(binary.BigEndian.AppendUint32(data, crc32.ChecksumIEEE(data[4:])))
}
