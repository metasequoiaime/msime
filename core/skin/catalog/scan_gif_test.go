package catalog

import (
	"bytes"
	"image"
	"image/color"
	"image/gif"
	"testing"
)

func TestLoadCountsGIFDecorationByLogicalCanvas(t *testing.T) {
	root := writeWindowManifest(t, 2, "system", `
[candidate_window.decoration]
top_inset_dip = 24
width_dip = 60
image = "animation.gif"
`, map[string][]byte{"animation.gif": testSkinGIF(t, 1000, 1000, 8)})
	value, err := Load(root, "window-test")
	if err != nil || value.DecorationFrames != 8 {
		t.Fatalf("summary=%#v err=%v", value, err)
	}
}

func TestScanGIFChecksAnimationBudget(t *testing.T) {
	for _, tc := range []struct {
		name  string
		data  []byte
		limit uint64
		want  error
	}{
		{"canvas side", testSkinGIF(t, 2049, 1, 1), maxPackagePixels, errImageDimensions},
		{"canvas pixels", testSkinGIF(t, 1000, 1000, 9), maxPackagePixels, errImageDimensions},
		{"remaining pixels", testSkinGIF(t, 1000, 1000, 4), maxPackagePixels - 2048*2048, errImageDimensions},
		{"frame count", testSkinGIF(t, 1, 1, 121), maxPackagePixels, errTooManyFrames},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := scanImage(tc.data, tc.limit); err != tc.want {
				t.Fatalf("err=%v want=%v", err, tc.want)
			}
		})
	}
}

func TestScanGIFKeepsFramesBeforeDamagedTail(t *testing.T) {
	data := testSkinGIF(t, 6, 4, 3)
	data = append(data[:len(data)-1], 0x99, 0x00, 0x3b)
	if got, err := scanImage(data, maxPackagePixels); err != nil || got.frames != 3 || got.images != 3 {
		t.Fatalf("metrics=%#v err=%v", got, err)
	}
}

func TestScanGIFClipsFramesButRejectsUnboundedAllocation(t *testing.T) {
	data := testSkinGIF(t, 6, 4, 3)
	// 缩小逻辑画布，保留原帧坐标，旧解码器只在合成时裁剪。
	data[6] = 2
	if got, err := scanImage(data, maxPackagePixels); err != nil || got.frames != 3 || got.width != 2 {
		t.Fatalf("metrics=%#v err=%v", got, err)
	}

	oversized := []byte("GIF89a")
	oversized = append(oversized, 64, 0, 64, 0, 0x80, 0, 0)
	oversized = append(oversized, 0, 0, 0, 255, 255, 255)
	oversized = append(oversized, 0x2c, 0, 0, 0, 0, 0xff, 0xff, 0xff, 0xff, 0)
	oversized = append(oversized, 2, 2, 0x44, 1, 0, 0x3b)
	if _, err := scanImage(oversized, maxPackagePixels); err != errImageDimensions {
		t.Fatalf("err=%v, want %v", err, errImageDimensions)
	}
}

func testSkinGIF(t *testing.T, width, height, frames int) []byte {
	t.Helper()
	palette := color.Palette{color.Black, color.White}
	frame := image.NewPaletted(image.Rect(width-1, height-1, width, height), palette)
	animation := gif.GIF{
		Config: image.Config{ColorModel: palette, Width: width, Height: height},
		Image:  make([]*image.Paletted, frames),
		Delay:  make([]int, frames),
	}
	for i := range animation.Image {
		animation.Image[i] = frame
		animation.Delay[i] = 1
	}
	var file bytes.Buffer
	if err := gif.EncodeAll(&file, &animation); err != nil {
		t.Fatal(err)
	}
	return file.Bytes()
}
