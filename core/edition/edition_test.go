package edition

import (
	"errors"
	"fmt"
	"maps"
	"reflect"
	"slices"
	"strings"
	"testing"

	"msime"
	"msime/core/base/sjson"
	"msime/core/resources"
)

// editionTestTouchSchemes is TouchKeyboardScheme::ALL in picker order (crates/engine-runtime/src/prefs/types.rs:169-192).
var editionTestTouchSchemes = []string{
	"quanpin",
	"nine_key",
	"xiaohe",
	"ziranma",
	"microsoft",
	"shoudao",
	"wubi",
	"japanese_nine_key",
	"japanese",
	"handwriting",
	"korean",
	"cantonese",
	"zhuyin",
	"vietnamese",
	"tibetan",
	"stroke",
	"zhuyin_nine_key",
	"fourteen_key",
	"nine_key_shuangpin",
	"eighteen_key",
	"cantonese_shuangpin",
}

// editionTestChineseSchemes are the input schemes ChineseScheme::of maps (crates/engine-runtime/src/prefs/types.rs:226-242).
var editionTestChineseSchemes = []string{"quanpin", "shuangpin", "wubi", "cantonese", "zhuyin", "stroke"}

func editionTestByID(t *testing.T, id string) *Edition {
	t.Helper()
	edition := ByID(id)
	if edition == nil {
		t.Fatalf("no edition %q", id)
	}
	return edition
}

func editionTestOfferedTouch(edition *Edition) []string {
	var offered []string
	for _, scheme := range editionTestTouchSchemes {
		if edition.OffersTouchScheme(scheme) {
			offered = append(offered, scheme)
		}
	}
	return offered
}

func editionTestArtifactNames(set resources.ResourceSet) []string {
	names := make([]string, 0, len(set.Artifacts))
	for _, artifact := range set.Artifacts {
		names = append(names, artifact.Name)
	}
	slices.Sort(names)
	return slices.Compact(names)
}

func editionTestSorted(names ...string) []string {
	sorted := slices.Clone(names)
	slices.Sort(sorted)
	return sorted
}

func editionTestGeneration(t *testing.T, set resources.ResourceSet) string {
	t.Helper()
	generation, err := set.Generation()
	if err != nil {
		t.Fatal(err)
	}
	return generation
}

func editionTestResourceSet(t *testing.T, edition *Edition) resources.ResourceSet {
	t.Helper()
	set, err := edition.ResourceSet()
	if err != nil {
		t.Fatalf("%s: %v", edition.ID, err)
	}
	return set
}

// edition.rs:596
func TestEditionTheTableParsesAndFullComesFirst(t *testing.T) {
	var ids []string
	for _, edition := range All() {
		ids = append(ids, edition.ID)
	}
	if want := []string{"full", "pinyin", "wubi", "japanese", "vietnamese", "tibetan"}; !slices.Equal(ids, want) {
		t.Fatalf("ids = %v, want %v", ids, want)
	}
	if len(slices.Compact(editionTestSorted(ids...))) != len(ids) {
		t.Fatalf("duplicate ids in %v", ids)
	}
}

// edition.rs:616
func TestEditionFullMatchesTheProductAsItIsToday(t *testing.T) {
	full := Full()
	if full.ID != FullID {
		t.Fatalf("id = %q", full.ID)
	}
	if !slices.Equal(full.InputSchemes, InputSchemeIDs[:]) {
		t.Fatalf("input schemes = %v, want compiled_input_schemes %v", full.InputSchemes, InputSchemeIDs)
	}
	// Preferences::default().scheme is InputScheme's #[default], quanpin (types.rs:13-14).
	if full.DefaultScheme != "quanpin" {
		t.Fatalf("default scheme = %q", full.DefaultScheme)
	}
	if full.PreferenceDefaults != (PreferenceDefaults{}) {
		t.Fatalf("preference defaults = %+v", full.PreferenceDefaults)
	}
	if want := (EditionFeatures{TemporaryJapanese: true, NeuralKeyboard: true, OfflineGlosses: true, Handwriting: true}); full.Features != want {
		t.Fatalf("features = %+v", full.Features)
	}
	if full.DisplayName.ZhHans != "水杉输入法" || full.DisplayName.En != "MSIME" {
		t.Fatalf("display name = %+v", full.DisplayName)
	}
}

// edition.rs:637
func TestEditionPinyinOffersQuanpinAndShuangpinWithTemporaryJapanese(t *testing.T) {
	pinyin := editionTestByID(t, "pinyin")
	if !slices.Equal(pinyin.InputSchemes, []string{"quanpin", "shuangpin"}) {
		t.Fatalf("input schemes = %v", pinyin.InputSchemes)
	}
	if pinyin.DefaultScheme != "quanpin" || !pinyin.Features.TemporaryJapanese {
		t.Fatalf("pinyin = %+v", pinyin)
	}
	if pinyin.DisplayName.ZhHans != "水杉拼音" || pinyin.DisplayName.En != "MSIME Pinyin" {
		t.Fatalf("display name = %+v", pinyin.DisplayName)
	}
}

// edition.rs:650
func TestEditionWubiOffersOnlyWubiWithMixedPinyinOnByDefault(t *testing.T) {
	wubi := editionTestByID(t, "wubi")
	if !slices.Equal(wubi.InputSchemes, []string{"wubi"}) || wubi.DefaultScheme != "wubi" {
		t.Fatalf("wubi schemes = %v, default %q", wubi.InputSchemes, wubi.DefaultScheme)
	}
	if mixed := wubi.PreferenceDefaults.WubiMixedPinyin; mixed == nil || !*mixed {
		t.Fatalf("wubi_mixed_pinyin = %v", mixed)
	}
	if wubi.Features.TemporaryJapanese || !wubi.Features.OfflineGlosses || !wubi.Features.Handwriting {
		t.Fatalf("features = %+v", wubi.Features)
	}
	if !wubi.Offers("wubi") || wubi.Offers("quanpin") {
		t.Fatal("wubi must offer wubi and not quanpin")
	}
	if wubi.DisplayName.ZhHans != "水杉五笔" || wubi.DisplayName.En != "MSIME Wubi" {
		t.Fatalf("display name = %+v", wubi.DisplayName)
	}
}

// edition.rs:666
func TestEditionTheLanguageEditionsOfferOneSchemeEach(t *testing.T) {
	for _, c := range []struct{ id, scheme, zhHans, en string }{
		{"japanese", "japanese", "水杉日语", "MSIME Japanese"},
		{"vietnamese", "vietnamese", "水杉越南语", "MSIME Vietnamese"},
		{"tibetan", "tibetan", "水杉藏文", "MSIME Tibetan"},
	} {
		edition := editionTestByID(t, c.id)
		if !slices.Equal(edition.InputSchemes, []string{c.scheme}) || edition.DefaultScheme != c.scheme {
			t.Errorf("%s: schemes %v default %q", c.id, edition.InputSchemes, edition.DefaultScheme)
		}
		if edition.PreferenceDefaults != (PreferenceDefaults{}) {
			t.Errorf("%s: preference defaults %+v", c.id, edition.PreferenceDefaults)
		}
		if edition.Features != (EditionFeatures{}) {
			t.Errorf("%s: features %+v", c.id, edition.Features)
		}
		if len(edition.LanguageDictionaries) != 0 {
			t.Errorf("%s: language dictionaries %v", c.id, edition.LanguageDictionaries)
		}
		if edition.DisplayName.ZhHans != c.zhHans || edition.DisplayName.En != c.en {
			t.Errorf("%s: display name %+v", c.id, edition.DisplayName)
		}
		if got := edition.MCPServerName(); got != "msime-"+c.id {
			t.Errorf("%s: mcp server name %q", c.id, got)
		}
	}
}

// edition.rs:708
func TestEditionEveryEditionDefaultsToASchemeItOffers(t *testing.T) {
	for _, edition := range All() {
		if !edition.Offers(edition.DefaultScheme) {
			t.Errorf("%s does not offer its default %q", edition.ID, edition.DefaultScheme)
		}
		for _, scheme := range edition.InputSchemes {
			if !slices.Contains(InputSchemeIDs[:], scheme) {
				t.Errorf("%s offers %q outside compiled_input_schemes", edition.ID, scheme)
			}
		}
	}
}

// edition.rs:724
func TestEditionChineseOnlyFeaturesFollowTheChineseSchemes(t *testing.T) {
	for _, edition := range All() {
		writesChinese := slices.ContainsFunc(edition.InputSchemes, func(scheme string) bool {
			return slices.Contains(editionTestChineseSchemes, scheme)
		})
		if edition.Features.OfflineGlosses != writesChinese || edition.Features.Handwriting != writesChinese || edition.OffersTouchScheme("handwriting") != writesChinese {
			t.Errorf("%s: features %+v, writes Chinese %v", edition.ID, edition.Features, writesChinese)
		}
	}
}

// edition.rs:750
func TestEditionAnUnknownIDIsNotAnEdition(t *testing.T) {
	if ByID("unknown") != nil || ByID("") != nil {
		t.Fatal("an unknown id found an edition")
	}
}

// edition.rs:756
func TestEditionHostOptionsWithoutAnEditionAreFull(t *testing.T) {
	of := func(document string) string {
		t.Helper()
		var value any
		if err := sjson.Unmarshal([]byte(document), &value); err != nil {
			t.Fatal(err)
		}
		edition := OfHostOptions(value)
		if edition == nil {
			return "<none>"
		}
		return edition.ID
	}
	for document, want := range map[string]string{
		`{"api_version": 1}`:         "full",
		`{"edition": null}`:          "full",
		`{"edition": "full"}`:        "full",
		`{"edition": "wubi"}`:        "wubi",
		`{"edition": "pinyin"}`:      "pinyin",
		`{"edition": "japanese"}`:    "japanese",
		`{"edition": "vietnamese"}`:  "vietnamese",
		`{"edition": "tibetan"}`:     "tibetan",
		`{"edition": "klingon"}`:     "<none>",
		`{"edition": 3}`:             "<none>",
		`["edition"]`:                "full",
		`{"edition": {"id":"wubi"}}`: "<none>",
	} {
		if got := of(document); got != want {
			t.Errorf("%s: %s, want %s", document, got, want)
		}
	}
}

// edition.rs:774
func TestEditionFullKeepsTheMCPServerNameAndTheOthersGetTheirOwn(t *testing.T) {
	for id, want := range map[string]string{"full": "msime", "wubi": "msime-wubi", "pinyin": "msime-pinyin"} {
		if got := editionTestByID(t, id).MCPServerName(); got != want {
			t.Errorf("%s: %q, want %q", id, got, want)
		}
	}
}

// edition.rs:787
func TestEditionTouchSchemeEntriesFollowTheInputSchemesAndHandwritingNeedsAChineseScheme(t *testing.T) {
	if got := editionTestOfferedTouch(Full()); !slices.Equal(got, editionTestTouchSchemes) {
		t.Fatalf("full offers %v", got)
	}
	if got := editionTestOfferedTouch(editionTestByID(t, "wubi")); !slices.Equal(got, []string{"wubi", "handwriting"}) {
		t.Fatalf("wubi offers %v", got)
	}
	// Quanpin 14-key follows quanpin: the pinyin edition has it, wubi and japanese do not.
	pinyinWant := []string{"quanpin", "nine_key", "xiaohe", "ziranma", "microsoft", "shoudao", "handwriting", "fourteen_key", "nine_key_shuangpin", "eighteen_key"}
	if got := editionTestOfferedTouch(editionTestByID(t, "pinyin")); !slices.Equal(got, pinyinWant) {
		t.Fatalf("pinyin offers %v", got)
	}
	if got := editionTestOfferedTouch(editionTestByID(t, "japanese")); !slices.Equal(got, []string{"japanese_nine_key", "japanese"}) {
		t.Fatalf("japanese offers %v", got)
	}
	// The handwriting recognizer only knows Han characters, so editions without a Chinese scheme have no handwriting.
	for id, scheme := range map[string]string{"vietnamese": "vietnamese", "tibetan": "tibetan"} {
		if got := editionTestOfferedTouch(editionTestByID(t, id)); !slices.Equal(got, []string{scheme}) {
			t.Errorf("%s offers %v", id, got)
		}
	}
	if Full().OffersTouchScheme("klingon") {
		t.Fatal("an unknown touch scheme is offered")
	}
}

// edition.rs:857: full's lock is the original file byte for byte and keeps its generation, so the user dictionary directory user/dictionaries/<generation> does not change and an upgrade does not prepare it again. The expected value is the generation of the current lock (msime-dictionary dict-v2.1.2) and changes with it.
func TestEditionFullKeepsTheDesktopLockAndItsGeneration(t *testing.T) {
	full := Full()
	lock, ok := full.ResourceLock()
	original, err := msime.ResourceLocks.ReadFile("resources/desktop-dictionary.lock.json")
	if err != nil {
		t.Fatal(err)
	}
	if !ok || string(lock) != string(original) {
		t.Fatal("full's lock is not resources/desktop-dictionary.lock.json")
	}
	set := editionTestResourceSet(t, full)
	if len(set.Artifacts) != 12 {
		t.Fatalf("%d artifacts", len(set.Artifacts))
	}
	if got := editionTestGeneration(t, set); got != "905db0dd958a973b3d7abf67f28c75402162c1d9e16b0186952793ffa8c3d2b1" {
		t.Fatalf("generation = %s", got)
	}
}

// edition.rs:875
func TestEditionEveryEditionLockIsTheUnionOfItsComponents(t *testing.T) {
	var table struct {
		ResourceComponents map[string][]string `json:"resource_components"`
	}
	if err := sjson.Unmarshal(msime.EditionsJSON, &table); err != nil {
		t.Fatal(err)
	}
	full := editionTestResourceSet(t, Full())
	for _, edition := range All() {
		set := editionTestResourceSet(t, edition)
		var expected []string
		for _, component := range edition.Resources.Components {
			names, ok := table.ResourceComponents[component]
			if !ok {
				t.Fatalf("%s: unknown component %q", edition.ID, component)
			}
			expected = append(expected, names...)
		}
		if got, want := editionTestArtifactNames(set), slices.Compact(editionTestSorted(expected...)); !slices.Equal(got, want) {
			t.Errorf("%s: artifacts %v, want %v", edition.ID, got, want)
		}
		if set.SourceCommit != full.SourceCommit {
			t.Errorf("%s: source commit %s", edition.ID, set.SourceCommit)
		}
		for _, artifact := range set.Artifacts {
			index := slices.IndexFunc(full.Artifacts, func(candidate resources.Artifact) bool { return candidate.Name == artifact.Name })
			if index < 0 {
				t.Fatalf("%s: %s is not in full's lock", edition.ID, artifact.Name)
			}
			if original := full.Artifacts[index]; artifact.SHA256 != original.SHA256 || artifact.Size != original.Size || artifact.URL != original.URL {
				t.Errorf("%s: %s differs from full's entry", edition.ID, artifact.Name)
			}
		}
	}
}

// edition.rs:905
func TestEditionTheWubiLockLeavesOutJapaneseAndTheSentenceModel(t *testing.T) {
	set := editionTestResourceSet(t, editionTestByID(t, "wubi"))
	want := editionTestSorted(
		"msime-bigram.bin",
		"msime-dictionary-manifest.json",
		"msime-english.db",
		"msime-pinyin.db",
		"msime-others.db",
		"msime-scowl_Copyright.txt",
		"msime-trigram.bin",
		"msime-wubi.db",
	)
	if got := editionTestArtifactNames(set); !slices.Equal(got, want) {
		t.Fatalf("artifacts %v", got)
	}
	if editionTestGeneration(t, set) == editionTestGeneration(t, editionTestResourceSet(t, Full())) {
		t.Fatal("wubi shares full's generation")
	}
}

// edition.rs:932
func TestEditionTheLanguageEditionLocksCarryNoChineseDictionary(t *testing.T) {
	core := []string{"msime-dictionary-manifest.json", "msime-english.db", "msime-others.db", "msime-scowl_Copyright.txt"}
	japanese := append(slices.Clone(core), "msime-japanese.dat", "msime-mozc_dictionary_oss_README.txt", "msime-mozc_LICENSE.txt")
	fullGeneration := editionTestGeneration(t, editionTestResourceSet(t, Full()))
	generations := map[string]struct{}{}
	for _, c := range []struct {
		id       string
		expected []string
	}{{"japanese", japanese}, {"vietnamese", core}, {"tibetan", core}} {
		set := editionTestResourceSet(t, editionTestByID(t, c.id))
		if got := editionTestArtifactNames(set); !slices.Equal(got, editionTestSorted(c.expected...)) {
			t.Errorf("%s: artifacts %v", c.id, got)
		}
		generation := editionTestGeneration(t, set)
		if generation == fullGeneration {
			t.Errorf("%s shares full's generation", c.id)
		}
		generations[generation] = struct{}{}
	}
	// Vietnamese and Tibetan list the same files and share a generation; their state directories are separate, so they never share a generation directory.
	if len(generations) != 2 {
		t.Fatalf("generations %v", slices.Collect(maps.Keys(generations)))
	}
}

// An edition id without a lock file has no resource set (edition.rs:278,284).
func TestEditionAnEditionWithoutALockHasNoResourceSet(t *testing.T) {
	future := Edition{ID: "future"}
	if _, ok := future.ResourceLock(); ok {
		t.Fatal("future has a lock")
	}
	if _, err := future.ResourceSet(); !errors.Is(err, resources.ErrInvalidManifest) {
		t.Fatalf("err = %v", err)
	}
}

// edition.rs:967
func TestEditionAMisspelledPreferenceDefaultIsRejected(t *testing.T) {
	var defaults PreferenceDefaults
	err := sjson.Unmarshal([]byte(`{"wubi_mixed_pinyn": true}`), &defaults)
	if err == nil || !strings.Contains(err.Error(), "wubi_mixed_pinyn") {
		t.Fatalf("err = %v", err)
	}
	if err := sjson.Unmarshal([]byte(`{"wubi_mixed_pinyin": null}`), &defaults); err != nil || defaults.WubiMixedPinyin != nil {
		t.Fatalf("null default: %v %v", err, defaults.WubiMixedPinyin)
	}
}

// The table is read with serde's rules: required members, no unknown members in the denying sections, known schemes and the schema version (edition.rs:25-233).
func TestEditionTheTableIsReadWithSerdeRules(t *testing.T) {
	var original map[string]any
	if err := sjson.Unmarshal(msime.EditionsJSON, &original); err != nil {
		t.Fatal(err)
	}
	if _, err := editionsParse(msime.EditionsJSON); err != nil {
		t.Fatalf("the embedded table: %v", err)
	}
	mutate := func(change func(table map[string]any, full map[string]any)) error {
		var table map[string]any
		if err := sjson.Unmarshal(msime.EditionsJSON, &table); err != nil {
			t.Fatal(err)
		}
		change(table, table["editions"].([]any)[0].(map[string]any))
		data, err := sjson.Marshal(table)
		if err != nil {
			t.Fatal(err)
		}
		_, err = editionsParse(data)
		return err
	}
	platforms := func(full map[string]any) map[string]any { return full["platforms"].(map[string]any) }
	for name, c := range map[string]struct {
		change func(table, full map[string]any)
		ok     bool
	}{
		"unknown edition member":    {func(_, full map[string]any) { full["future"] = true }, true},
		"no platforms":              {func(_, full map[string]any) { delete(full, "platforms") }, true},
		"null platforms":            {func(_, full map[string]any) { full["platforms"] = nil }, true},
		"unknown platform":          {func(_, full map[string]any) { platforms(full)["future"] = map[string]any{"x": 1} }, true},
		"null macos":                {func(_, full map[string]any) { platforms(full)["macos"] = nil }, true},
		"missing id":                {func(_, full map[string]any) { delete(full, "id") }, false},
		"null id":                   {func(_, full map[string]any) { full["id"] = nil }, false},
		"missing features":          {func(_, full map[string]any) { delete(full, "features") }, false},
		"missing feature":           {func(_, full map[string]any) { delete(full["features"].(map[string]any), "handwriting") }, false},
		"unknown feature":           {func(_, full map[string]any) { full["features"].(map[string]any)["future"] = true }, false},
		"missing linux member":      {func(_, full map[string]any) { delete(platforms(full)["linux"].(map[string]any), "package") }, false},
		"unknown windows member":    {func(_, full map[string]any) { platforms(full)["windows"].(map[string]any)["future"] = "x" }, false},
		"missing display name":      {func(_, full map[string]any) { delete(full["display_name"].(map[string]any), "en") }, false},
		"unknown scheme":            {func(_, full map[string]any) { full["input_schemes"] = []any{"klingon"} }, false},
		"unknown default scheme":    {func(_, full map[string]any) { full["default_scheme"] = "klingon" }, false},
		"wrong schema version":      {func(table, _ map[string]any) { table["schema_version"] = uint64(2) }, false},
		"missing schema version":    {func(table, _ map[string]any) { delete(table, "schema_version") }, false},
		"missing editions":          {func(table, _ map[string]any) { delete(table, "editions") }, false},
		"missing resources members": {func(_, full map[string]any) { full["resources"] = map[string]any{} }, false},
	} {
		err := mutate(c.change)
		if (err == nil) != c.ok {
			t.Errorf("%s: err = %v, want ok %v", name, err, c.ok)
		}
	}
}

// edition.rs:1112
func TestEditionFullKeepsItsMacosIdentifiersAndEveryEditionHasItsOwn(t *testing.T) {
	full := Full().Macos()
	if full == nil {
		t.Fatal("full has no macOS section")
	}
	want := MacosIdentity{
		InputMethodBundleID: "app.msime.inputmethod.MetasequoiaIME",
		InputMethodName:     "水杉输入法",
		SettingsBundleID:    "app.msime.macos",
		KeychainService:     "com.metasequoia.msime.account",
		Cask:                "msime",
		DMGPrefix:           "msime-macos",
	}
	if *full != want || full.InputMethodBundleName() != "水杉输入法.app" {
		t.Fatalf("full = %+v", *full)
	}
	if got := editionTestByID(t, "wubi").Macos().InputMethodBundleName(); got != "水杉五笔.app" {
		t.Fatalf("wubi bundle = %q", got)
	}
	// Editions without a macOS section yet (null) are left out; the stage that adds the platform fills them in.
	var bundles, states []string
	for _, edition := range All() {
		if section := edition.Macos(); section != nil {
			bundles = append(bundles, strings.ToLower(section.InputMethodBundleID))
			states = append(states, strings.ToLower(section.SettingsBundleID))
		}
	}
	if len(bundles) < 3 || len(slices.Compact(editionTestSorted(bundles...))) != len(bundles) || len(slices.Compact(editionTestSorted(states...))) != len(states) {
		t.Fatalf("bundles %v states %v", bundles, states)
	}
}

// edition.rs:1141
func TestEditionEveryWindowsEditionIncludingFullAddsASuffixAndNoneIsMsimeWindows(t *testing.T) {
	full := Full().Windows()
	if full == nil {
		t.Fatal("full has no Windows section")
	}
	wubi := editionTestByID(t, "wubi").Windows()
	for _, c := range [][2]string{
		{full.CLSID, "{A1160FE1-DE82-4216-9F2A-BC8A8A76F8B9}"},
		{full.RegistryKey, `Software\Metasequoia\MetasequoiaIME-Full`},
		{full.StateDirectory, "MSIME-Client"},
		{full.DataDirEnvironmentVariable, "METASEQUOIA_IME_FULL_DATA_DIR"},
		{full.HostDLL, "msime_host_api.dll"},
		{full.PipeName("FanyImeAuxNamedPipe"), `\\.\pipe\FanyImeAuxNamedPipe.full`},
		{full.Named(`Local\MSIME.Client.ClipboardHistoryChanged`), `Local\MSIME.Client.ClipboardHistoryChanged.full`},
		{wubi.PipeName("FanyImeAuxNamedPipe"), `\\.\pipe\FanyImeAuxNamedPipe.wubi`},
		{wubi.StateDirectory, "MSIME-Client-wubi"},
	} {
		if c[0] != c[1] {
			t.Errorf("%q, want %q", c[0], c[1])
		}
	}
	if len(full.TSFGuids) != 14 {
		t.Errorf("%d TSF GUIDs", len(full.TSFGuids))
	}
	// Editions without a Windows section yet (null) are left out.
	var pipes, clsids []string
	for _, edition := range All() {
		section := edition.Windows()
		if section == nil {
			continue
		}
		pipes = append(pipes, section.PipeName("FanyImeNamedPipe"))
		clsids = append(clsids, strings.ToUpper(section.CLSID))
		// The unsuffixed pipe name, the CLSID from before editions and the old registry key belong to msime-windows (MSIME_WINDOWS in platforms/windows/scripts/edition_windows.py); an edition using one would touch msime-windows when installed or removed.
		if section.RegistryKey == `Software\Metasequoia\MetasequoiaIME` {
			t.Errorf("%s uses msime-windows' registry key", edition.ID)
		}
	}
	if len(pipes) < 3 || len(slices.Compact(editionTestSorted(pipes...))) != len(pipes) || len(slices.Compact(editionTestSorted(clsids...))) != len(clsids) {
		t.Fatalf("pipes %v clsids %v", pipes, clsids)
	}
	if slices.Contains(pipes, `\\.\pipe\FanyImeNamedPipe`) || slices.Contains(clsids, "{E3062E9A-D834-4637-8958-ED8CFA427D01}") {
		t.Fatal("an edition uses msime-windows' names")
	}
}

// edition.rs:1191
func TestEditionFullKeepsItsLinuxIdentifiersAndTheOthersDeriveTheirsFromTheID(t *testing.T) {
	full := Full().Linux()
	if full == nil {
		t.Fatal("full has no Linux section")
	}
	if want := (LinuxIdentity{Package: "msime-linux", InstallPrefix: "/usr", ClientDirectory: "msime-client", IBusEngine: "msime-linux", Fcitx5Addon: "msime", TauriIdentifier: "app.msime.linux"}); *full != want {
		t.Fatalf("full = %+v", *full)
	}
	if full.UserUnit("voice.socket") != "msime-linux-voice.socket" || full.SetupProgram() != "msime-linux-setup" || full.SettingsProgram() != "msime-linux-settings" {
		t.Fatal("full's derived names changed")
	}
	wubi := editionTestByID(t, "wubi").Linux()
	if wubi.Package != "msime-linux-wubi" || wubi.InstallPrefix != "/opt/msime-linux-wubi" || wubi.ClientDirectory != "msime-client-wubi" || wubi.IBusEngine != "msime-linux-wubi" || wubi.Fcitx5Addon != "msime-wubi" {
		t.Fatalf("wubi = %+v", *wubi)
	}
	if wubi.UserUnit("voice.socket") != "msime-linux-wubi-voice.socket" || wubi.SetupProgram() != "msime-linux-wubi-setup" {
		t.Fatal("wubi's derived names changed")
	}
	// Editions without a Linux section yet (null) are left out.
	var directories []string
	for _, edition := range All() {
		if section := edition.Linux(); section != nil {
			directories = append(directories, section.ClientDirectory)
		}
	}
	if len(directories) < 3 || len(slices.Compact(editionTestSorted(directories...))) != len(directories) {
		t.Fatalf("client directories %v", directories)
	}
}

// Every value the table gives each edition, as Rust's serde reads it: the platform sections are the table's own members, unchanged.
func TestEditionTheIdentitiesAreTheTableValues(t *testing.T) {
	var table struct {
		Editions []map[string]any `json:"editions"`
	}
	if err := sjson.Unmarshal(msime.EditionsJSON, &table); err != nil {
		t.Fatal(err)
	}
	editions := All()
	if len(editions) != len(table.Editions) {
		t.Fatalf("%d editions, table has %d", len(editions), len(table.Editions))
	}
	for i, raw := range table.Editions {
		edition := editions[i]
		sections := raw["platforms"].(map[string]any)
		for key, section := range map[string]any{"macos": edition.Macos(), "windows": edition.Windows(), "linux": edition.Linux()} {
			encoded, err := sjson.Marshal(section)
			if err != nil {
				t.Fatal(err)
			}
			if reflect.ValueOf(section).IsNil() {
				encoded = []byte("null")
			}
			original, err := sjson.Marshal(sections[key])
			if err != nil {
				t.Fatal(err)
			}
			var reencoded any
			if err := sjson.Unmarshal(encoded, &reencoded); err != nil {
				t.Fatal(err)
			}
			again, err := sjson.Marshal(reencoded)
			if err != nil {
				t.Fatal(err)
			}
			if string(again) != string(original) {
				t.Errorf("%s %s:\n got %s\nwant %s", edition.ID, key, again, original)
			}
		}
		if fmt.Sprint(raw["id"]) != edition.ID {
			t.Errorf("edition %d: %v", i, raw["id"])
		}
	}
}
