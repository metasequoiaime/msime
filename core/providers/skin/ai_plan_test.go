package skin

import (
	"encoding/base64"
	"strings"
	"testing"

	"msime/core/base/sjson"
)

func TestComposeRequestKeepsSharedPromptAndBounds(t *testing.T) {
	value, ok := ComposeRequest("晨雾里的竹林", "fast")
	if !ok {
		t.Fatal("compose request rejected a valid prompt")
	}
	raw, err := sjson.Marshal(value)
	if err != nil {
		t.Fatal(err)
	}
	if string(raw) == "" || string(raw[:1]) != "{" {
		t.Fatalf("compose response = %s", raw)
	}
	for _, prompt := range []string{"", "线\x07索", strings.Repeat("x", 501)} {
		if _, ok := ComposeRequest(prompt, "fast"); ok {
			t.Fatalf("accepted invalid prompt %q", prompt)
		}
	}
}

func TestParsePlansRepairsContrastAndRejectsDuplicates(t *testing.T) {
	makeDesign := func(shape, material, accent, prompt string) string {
		return `{"name":"晨雾","description":"竹林里的薄雾","artworkPrompt":"` + prompt + `","background":"#E8F0EB","keyBackground":"#FFFFFF","keyForeground":"#17251D","accent":"` + accent + `","actionBackground":"` + accent + `","gradientEnd":null,"gradientHorizontal":false,"keyShape":"` + shape + `","keyMaterial":"` + material + `","cornerRadius":8,"borderWidth":0,"shadow":0.1,"pattern":0,"monospaced":false}`
	}
	prompt := func(s string) string {
		return "远山薄雾中的竹林与流水，主体靠近画面边缘，中央留白远山薄雾中的竹林与流水，主体靠近画面边缘，中央留白" + s
	}
	raw := `{"skins":[` + makeDesign("pebble", "raised", "#185C47", prompt("甲")) + `,` + makeDesign("capsule", "glass", "#1C3F6E", prompt("乙")) + `,` + makeDesign("ticket", "paper", "#6E2C1C", prompt("丙")) + `]}`
	plans, ok := ParsePlans([]byte(raw))
	if !ok || len(plans) != 3 || plans[1].Design.KeyShape == nil || *plans[1].Design.KeyShape != "capsule" {
		t.Fatalf("plans = %#v, ok=%v", plans, ok)
	}
	if plans[0].Design.KeyForeground != 0x17251D {
		t.Fatalf("unexpected foreground repair: %#x", plans[0].Design.KeyForeground)
	}
	same := `{"skins":[` + makeDesign("pebble", "raised", "#185C47", prompt("甲")) + `,` + makeDesign("pebble", "glass", "#1C3F6E", prompt("乙")) + `,` + makeDesign("ticket", "paper", "#6E2C1C", prompt("丙")) + `]}`
	if _, ok := ParsePlans([]byte(same)); ok {
		t.Fatal("accepted plans with duplicate key shape")
	}
}

func TestValidateArtworkChecksActualHeader(t *testing.T) {
	png := base64.StdEncoding.EncodeToString([]byte("\x89PNG\r\n\x1a\nrest"))
	if !ValidateArtwork(AiSkinArtwork{B64JSON: png, MimeType: "image/png", Width: 512, Height: 512}) {
		t.Fatal("valid PNG rejected")
	}
	jpeg := base64.StdEncoding.EncodeToString([]byte("\xff\xd8\xffrest"))
	if ValidateArtwork(AiSkinArtwork{B64JSON: jpeg, MimeType: "image/png", Width: 512, Height: 512}) {
		t.Fatal("JPEG accepted as PNG")
	}
}
