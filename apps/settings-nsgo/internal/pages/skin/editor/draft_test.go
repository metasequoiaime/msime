package editor

import (
	"bytes"
	"encoding/base64"
	"encoding/binary"
	"encoding/json"
	"hash/crc32"
	"image"
	"image/color"
	"image/png"
	"math/rand/v2"
	"strings"
	"testing"

	"msime/settings-nsgo/internal/widgets/candidatepreview/previewtest"
)

func bases() Bases { return Bases{themes: previewtest.Themes()} }

func TestDeriveIDFollowsTheCatalogRule(t *testing.T) {
	taken := map[string]bool{"autumn-sun": true, "autumn-sun-2": true}
	cases := map[string]string{
		"秋日暖阳":       "my-skin",
		"Autumn Sun": "autumn-sun-3",
		"Café  Noir": "cafe-noir",
		"ink":        "ink-skin",
		"ＡＢＣ１２３":     "abc123",
		"--Hello--":  "hello",
	}
	for name, want := range cases {
		if got := DeriveID(name, taken); got != want {
			t.Errorf("DeriveID(%q) = %q, want %q", name, got, want)
		}
	}
	long := DeriveID(strings.Repeat("ab-", 30), nil)
	if len(long) > 48 || strings.HasSuffix(long, "-") {
		t.Errorf("a long name derives %q, want at most 48 bytes without a trailing hyphen", long)
	}
}

func TestCheckIDRefusesWhatTheCatalogRefuses(t *testing.T) {
	installed := map[string]string{"mine": "我的", "other": "别人的"}
	for id, want := range map[string]string{
		"":                      ProblemIDEmpty,
		strings.Repeat("a", 65): ProblemIDLong,
		"Upper":                 ProblemIDChars,
		"-dash":                 ProblemIDChars,
		"wechat":                ProblemIDReserved,
		"default":               ProblemIDReserved,
		"fine.id_2":             "",
		strings.Repeat("a", 64): "",
	} {
		if got := CheckID(id, installed, "").Problem; got != want {
			t.Errorf("CheckID(%q) = %q, want %q", id, got, want)
		}
	}
	if c := CheckID("other", installed, "mine"); c.Replaces != "别人的" {
		t.Errorf("an installed id of another skin reports %+v, want it to name 别人的", c)
	}
	if c := CheckID("mine", installed, "mine"); c != (IDCheck{}) {
		t.Errorf("the edit's own saved id reports %+v, want nothing", c)
	}
}

func TestProblemsKeepRoomForThePreview(t *testing.T) {
	d := Blank()
	d.Name, d.ID = "暖阳", "warm"
	if p := Problems(d, nil, ""); len(p) != 0 {
		t.Fatalf("a named blank draft has problems %v", p)
	}
	d.Layouts, d.Modes = nil, nil
	d.Background = &Background{Image: Image{FileName: "bg.png", ContentType: "image/png", ByteLength: 900 << 10, Width: 3000, Height: 10}, Fit: "cover", Opacity: 1}
	d.Decoration = &Decoration{Image: Image{FileName: "deco.png", ContentType: "image/png", ByteLength: 1100 << 10, Width: 10, Height: 10}, TopInset: 24, Width: 96, Align: "right", Motion: "none"}
	codes := map[string]bool{}
	for _, p := range Problems(d, nil, "") {
		codes[p.Code+":"+p.File] = true
	}
	for _, want := range []string{ProblemLayouts + ":", ProblemModes + ":", ProblemImageSide + ":bg.png", ProblemImageLarge + ":deco.png", ProblemImagesTooLarge + ":"} {
		if !codes[want] {
			t.Errorf("problems %v lack %s", codes, want)
		}
	}
	d = Blank()
	d.Name = strings.Repeat("长", 27)
	d.ID = "x"
	if p := Problems(d, nil, ""); len(p) != 1 || p[0].Code != ProblemNameLong {
		t.Errorf("an 81-byte name gives %v, want name_long", p)
	}
}

func TestManifestWritesEveryChosenModeAndOnlySchemaTwoWhenItMoves(t *testing.T) {
	d := Blank()
	d.ID, d.Name, d.Description = "warm", "  暖阳 \"晚\" ", "第一行\n第二行"
	d.Modes = []string{ModeDark}
	d.Carried.Details[ModeDark]["selected_text"] = "#FFFFFF"
	m := d.Manifest("preview.png")
	for _, want := range []string{
		"schema_version = 1\n", `id = "warm"`, `name = "暖阳 \"晚\""`, `description = "第一行\n第二行"`, `preview = "preview.png"`,
		`layouts = ["horizontal", "vertical"]`, `themes = ["dark"]`, "min_width_dip = 0", "corner_radius_dip = 8",
		"[candidate.dark]", `surface = "#202020"`, "show_selected_bar = true", `selected_text = "#FFFFFF"`,
	} {
		if !strings.Contains(m, want) {
			t.Errorf("manifest lacks %q:\n%s", want, m)
		}
	}
	if strings.Contains(m, "[candidate.light]") || strings.Contains(m, "[animation]") {
		t.Errorf("manifest writes an unchosen mode or motion:\n%s", m)
	}
	d.Decoration = &Decoration{Image: Image{ContentType: "image/png", Data: "AA=="}, TopInset: 24, Width: 96, Align: "left", Motion: "sway", MotionPeriodMs: 2500}
	m = d.Manifest("preview.png")
	for _, want := range []string{"schema_version = 2\n", "[candidate_window.decoration]", `image = "decoration.png"`, `motion = "sway"`, "motion_period_ms = 2500",
		"[animation]", `enter = "none"`, `exit = "none"`, `selection = "none"`} {
		if !strings.Contains(m, want) {
			t.Errorf("an idling decoration's manifest lacks %q:\n%s", want, m)
		}
	}
	if strings.Contains(m, "duration_ms") {
		t.Errorf("motion that is off writes its timing:\n%s", m)
	}
	d.Animation = lively
	m = d.Manifest("preview.png")
	for _, want := range []string{`enter = "fade_scale"`, "duration_ms = 180", "stagger_ms = 14"} {
		if !strings.Contains(m, want) {
			t.Errorf("motion that is on lacks %q:\n%s", want, m)
		}
	}
}

func TestFromThemeTakesTheThemesPaletteForItsOwnModeOnly(t *testing.T) {
	d := bases().FromTheme("night")
	if len(d.Modes) != 1 || d.Modes[0] != ModeDark {
		t.Fatalf("a dark theme's draft is used in %v, want only dark", d.Modes)
	}
	if got := d.Palettes[ModeDark].Colors["surface"]; got != "#101418" {
		t.Errorf("the dark palette's surface is %s, want the theme's #101418", got)
	}
	if got := d.Palettes[ModeLight].Colors["surface"]; got != blankPalettes[ModeLight].Colors["surface"] {
		t.Errorf("the other mode's surface is %s, want the blank one", got)
	}
}

func TestFromSkinCarriesWhatTheEditorDoesNotEdit(t *testing.T) {
	raw := `{"schemaVersion":2,"id":"src","name":"源","version":"2.1","base":"system","author":"作者","layouts":["vertical"],"themes":["light","dark"],
		"minWidthDip":1200,"cornerRadiusDip":40,"decorationTopDip":0,"decorationWidthDip":0,"decorationAlign":"right","decorationMotion":"none",
		"candidate":{"light":{"surface":"#abc","text":"rgba(1,2,3,0.5)","menu":{"background":"#111111","evil":"x"},"selected_text":"#FFFFFF","backdrop_opacity":0.4,"showSelectedBar":false},"dark":{}},
		"animation":{"enter":"glow","exit":"bogus","selection":"spring","durationMs":900,"staggerMs":5},
		"license":{"code":"MIT","assets":null,"source":"me"}}`
	var s Scanned
	if err := json.Unmarshal([]byte(raw), &s); err != nil {
		t.Fatal(err)
	}
	d := bases().FromSkin(s, nil, nil, "")
	if d.Palettes[ModeLight].Colors["surface"] != "#AABBCC" || d.Palettes[ModeLight].Colors["text"] != "#01020380" {
		t.Errorf("declared colours read %v", d.Palettes[ModeLight].Colors)
	}
	if d.Palettes[ModeLight].ShowSelectedBar {
		t.Error("the declared selected bar is lost")
	}
	if d.Palettes[ModeDark].Colors["surface"] != blankPalettes[ModeDark].Colors["surface"] {
		t.Error("an undeclared colour does not fall back to the blank palette")
	}
	if *d.CornerRadius != 32 || d.MinWidth != 1000 {
		t.Errorf("geometry is not bounded: radius %v width %v", *d.CornerRadius, d.MinWidth)
	}
	if !d.Animation.Enabled || d.Animation.Enter != "glow" || d.Animation.Exit != lively.Exit || d.Animation.DurationMs != 600 {
		t.Errorf("animation reads %+v", d.Animation)
	}
	details := d.Carried.Details[ModeLight]
	if details["selected_text"] != "#FFFFFF" || details["backdrop_opacity"] != 0.4 {
		t.Errorf("details %v lose the finer colours", details)
	}
	if menu, _ := details["menu"].(map[string]any); menu["background"] != "#111111" || menu["evil"] != nil {
		t.Errorf("the menu table reads %v", details["menu"])
	}
	if d.Carried.Version != "2.1" || d.Carried.Author != "作者" || d.Carried.License == nil || d.Carried.License.Code != "MIT" {
		t.Errorf("carried %+v", d.Carried)
	}
	m := d.Manifest("preview.png")
	for _, want := range []string{`version = "2.1"`, `author = "作者"`, "[license]", `code = "MIT"`, `source = "me"`, "[candidate.light.menu]", "backdrop_opacity = 0.4"} {
		if !strings.Contains(m, want) {
			t.Errorf("a copy's manifest lacks %q:\n%s", want, m)
		}
	}
}

func TestContrastMeasuresOverTheSurface(t *testing.T) {
	p := Palette{Colors: map[string]string{"surface": "#FFFFFF", "selected": "#000000", "text": "#000000", "number": "#777777", "translation": "#FFFFFF"}}
	readings := Contrast(p, ModeLight)
	if len(readings) != 6 {
		t.Fatalf("%d readings, want 6", len(readings))
	}
	if r := readings[0]; r.Text != "text" || r.Place != "surface" || r.Ratio < 20 || !r.OK() {
		t.Errorf("black on white reads %+v", r)
	}
	if r := readings[1]; r.Place != "selected" || r.OK() {
		t.Errorf("black on a black selection reads %+v, want low", r)
	}
	if r := readings[2]; r.OK() {
		t.Errorf("#777777 on white reads %+v, want below 4.5", r)
	}
}

func TestNormalizedColorReadsTheManifestForms(t *testing.T) {
	for in, want := range map[string]string{"#abc": "#AABBCC", "#abcd": "#AABBCCDD", "#A1B2C3": "#A1B2C3", "transparent": "#00000000",
		"rgb(255, 0, 16)": "#FF0010", "rgba(0,0,0,0.5)": "#00000080"} {
		if got, ok := normalizedColor(in); !ok || got != want {
			t.Errorf("normalizedColor(%q) = %q %v, want %q", in, got, ok, want)
		}
	}
	for _, bad := range []string{"#12", "rgb(256,0,0)", "rgba(0,0,0,2)", "red", "rgb(1,2)"} {
		if got, ok := normalizedColor(bad); ok {
			t.Errorf("normalizedColor(%q) = %q, want refused", bad, got)
		}
	}
}

func noisy(w, h int) []byte {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	r := rand.New(rand.NewPCG(1, 2))
	for i := range img.Pix {
		img.Pix[i] = uint8(r.UintN(256))
	}
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}

func solid(w, h int) []byte {
	img := image.NewNRGBA(image.Rect(0, 0, w, h))
	for i := 0; i < len(img.Pix); i += 4 {
		img.Pix[i], img.Pix[i+3] = 200, 255
	}
	var buf bytes.Buffer
	_ = png.Encode(&buf, img)
	return buf.Bytes()
}

func TestReadImageShrinksAStillImageAndRefusesAMovingOne(t *testing.T) {
	if _, err := ReadImage("a.txt", []byte("hello"), 0, 0); err != (ImageError{ImageUnsupported}) {
		t.Errorf("text reads %v", err)
	}
	small, err := ReadImage("s.png", solid(20, 10), 0, 0)
	if err != nil || small.Width != 20 || small.Height != 10 || small.ContentType != "image/png" || small.Animated {
		t.Fatalf("a small PNG reads %+v %v", small, err)
	}
	big, err := ReadImage("big.png", noisy(2400, 300), 0, 0)
	if err != nil {
		t.Fatal(err)
	}
	if big.Width > imageSide || big.ByteLength > imageBytes || big.ContentType != "image/png" {
		t.Errorf("an oversized PNG reads %dx%d %d bytes %s", big.Width, big.Height, big.ByteLength, big.ContentType)
	}
	apng := animatedPNG(noisy(2100, 20))
	if !IsAnimated(apng, "image/png") {
		t.Fatal("acTL before IDAT is not seen as animated")
	}
	if _, err := ReadImage("m.png", apng, 0, 0); err != (ImageError{ImageAnimatedTooBig}) {
		t.Errorf("an oversized APNG reads %v, want animated_too_large", err)
	}
}

// animatedPNG inserts an acTL chunk after a PNG's IHDR.
func animatedPNG(p []byte) []byte {
	ihdrEnd := 8 + 4 + 4 + 13 + 4
	var chunk bytes.Buffer
	_ = binary.Write(&chunk, binary.BigEndian, uint32(8))
	body := append([]byte("acTL"), 0, 0, 0, 2, 0, 0, 0, 0)
	chunk.Write(body)
	_ = binary.Write(&chunk, binary.BigEndian, crc32.ChecksumIEEE(body))
	return append(append(append([]byte(nil), p[:ihdrEnd]...), chunk.Bytes()...), p[ihdrEnd:]...)
}

func TestRenderPreviewIsAPictureOfTheDraftWithinTheLimit(t *testing.T) {
	d := Blank()
	d.Palettes[ModeLight].Colors["surface"] = "#102030"
	d.Decoration = &Decoration{Image: Image{ContentType: "image/png", Data: base64.StdEncoding.EncodeToString(solid(40, 20))}, TopInset: 24, Width: 48, Align: "center", Motion: "none"}
	out, err := RenderPreview(DraftPreview(d))
	if err != nil {
		t.Fatal(err)
	}
	if len(out) > previewBytes {
		t.Fatalf("preview is %d bytes", len(out))
	}
	img, err := png.Decode(bytes.NewReader(out))
	if err != nil {
		t.Fatalf("preview is not a PNG: %v", err)
	}
	b := img.Bounds()
	if b.Dx() != (340+32)*previewScale || b.Dy() != (24+68+32)*previewScale {
		t.Errorf("preview is %v", b)
	}
	// Inside the card, right of the samples, the surface shows.
	c := color.NRGBAModel.Convert(img.At(b.Dx()-40, (16+24+60)*previewScale)).(color.NRGBA)
	if c.R != 0x10 || c.G != 0x20 || c.B != 0x30 {
		t.Errorf("the card's surface draws %v, want #102030", c)
	}
	req, err := BuildPackage(func() Draft { d.ID, d.Name = "x", "x"; return d }())
	if err != nil {
		t.Fatal(err)
	}
	if _, ok := req.Files["preview.png"]; !ok || req.Files["decoration.png"] == "" || !strings.Contains(req.Manifest, `preview = "preview.png"`) {
		t.Errorf("package %v lacks its preview or decoration", req.Manifest)
	}
}
