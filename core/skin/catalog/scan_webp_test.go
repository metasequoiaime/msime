package catalog

import (
	"encoding/binary"
	"encoding/hex"
	"testing"
)

// 两张 2×2 的纯色 WebP 夹具，分别使用无损编码与带透明度的有损编码。
const (
	testWebPLossless = "524946461e000000574542505650384c110000002f014000000750a38a54adff8188e87f0000"
	testWebPLossy    = "524946465200000057454250565038580a00000010000000010000010000414c50480500000000808080800056503820260000009001009d012a0200020002003425880274ba00039800fef3df67a8888292d4be2177b2030000"
)

func TestScanWebPReadsStaticAndAnimatedImages(t *testing.T) {
	for _, static := range []string{testWebPLossless, testWebPLossy} {
		file := testWebPBytes(t, static)
		metrics, err := scanImage(file, maxPackagePixels)
		if err != nil || metrics != (scanImageMetrics{width: 2, height: 2, frames: 1, images: 1}) {
			t.Fatalf("static metrics=%#v err=%v", metrics, err)
		}

		chunks := file[12:]
		if string(chunks[:4]) == "VP8X" {
			chunks = chunks[18:]
		}
		animation := testWebPAnimation(1000, 1000, 8, chunks)
		root := writeWindowManifest(t, 2, "system", `
[candidate_window.decoration]
top_inset_dip = 24
width_dip = 48
image = "motion.webp"
`, map[string][]byte{"motion.webp": animation})
		summary, err := Load(root, "window-test")
		if err != nil || summary.DecorationFrames != 8 {
			t.Fatalf("animation summary=%#v err=%v", summary, err)
		}
	}
}

func TestScanWebPChecksAllFrameGeometryAndBudget(t *testing.T) {
	chunks := testWebPBytes(t, testWebPLossless)[12:]
	oversizedStream := append([]byte(nil), chunks...)
	binary.LittleEndian.PutUint32(oversizedStream[9:13], 4095|1<<14)
	for _, tc := range []struct {
		name string
		data []byte
		want error
	}{
		{"nested stream dimensions", testWebPAnimation(1000, 1000, 2, oversizedStream), errImageDimensions},
		{"too many frames", testWebPAnimation(2, 2, 121, chunks), errImageDimensions},
		{"canvas pixels", testWebPAnimation(1000, 1000, 9, chunks), errImageDimensions},
		{"frame outside canvas", testWebPAnimation(1, 2, 1, chunks), errWebPGeometry},
	} {
		t.Run(tc.name, func(t *testing.T) {
			if _, err := scanImage(tc.data, maxPackagePixels); err != tc.want {
				t.Fatalf("err=%v want=%v", err, tc.want)
			}
		})
	}
}

func TestScanWebPKeepsFramesBeforeDamagedPayload(t *testing.T) {
	chunks := testWebPBytes(t, testWebPLossless)[12:]
	animation := testWebPAnimation(2, 2, 3, chunks)
	lastFrame := len(animation) - len(chunks) - 24
	body := append([]byte(nil), animation[lastFrame+8:lastFrame+24]...)
	body = append(body, testWebPChunk("VP8L", chunks[8:13])...)
	animation = append(animation[:lastFrame], testWebPChunk("ANMF", body)...)
	binary.LittleEndian.PutUint32(animation[4:8], uint32(len(animation)-8))
	if got, err := scanImage(animation, maxPackagePixels); err != nil || got.frames != 2 || got.images != 2 {
		t.Fatalf("metrics=%#v err=%v", got, err)
	}
}

func testWebPBytes(t *testing.T, input string) []byte {
	t.Helper()
	data, err := hex.DecodeString(input)
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func testWebPAnimation(width, height, frames int, frameImage []byte) []byte {
	var ext [10]byte
	ext[0] = 0x02
	if string(frameImage[:4]) == "ALPH" {
		ext[0] |= 0x10
	}
	putWebPUint24(ext[4:7], width-1)
	putWebPUint24(ext[7:10], height-1)
	payload := append([]byte("WEBP"), testWebPChunk("VP8X", ext[:])...)
	payload = append(payload, testWebPChunk("ANIM", make([]byte, 6))...)
	frame := make([]byte, 16, 16+len(frameImage))
	frame[6], frame[9], frame[12] = 1, 1, 20
	frame = append(frame, frameImage...)
	for range frames {
		payload = append(payload, testWebPChunk("ANMF", frame)...)
	}
	result := binary.LittleEndian.AppendUint32([]byte("RIFF"), uint32(len(payload)))
	return append(result, payload...)
}

func testWebPChunk(kind string, data []byte) []byte {
	chunk := binary.LittleEndian.AppendUint32([]byte(kind), uint32(len(data)))
	chunk = append(chunk, data...)
	if len(data)%2 != 0 {
		chunk = append(chunk, 0)
	}
	return chunk
}
