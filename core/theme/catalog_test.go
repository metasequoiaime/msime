package theme

import (
	"strings"
	"testing"

	"msime/core/base/hostplatform"
	"msime/core/base/sjson"
)

// themeCatalogAnswer is the value msime_client_theme_catalog answers (crates/host-api/src/ffi/host.rs:539-547) for platform, written by sjson.
func themeCatalogAnswer(t *testing.T, platform hostplatform.Platform) []byte {
	t.Helper()
	data, err := sjson.Marshal(struct {
		Themes  []CatalogEntry `json:"themes"`
		Default GlobalTheme    `json:"default"`
	}{CatalogFor(platform), GlobalTheme(0)})
	if err != nil {
		t.Fatal(err)
	}
	return data
}

func TestThemeCatalogEntryJSON(t *testing.T) {
	for _, row := range []struct {
		platform hostplatform.Platform
		ids      []GlobalTheme
	}{
		{hostplatform.Windows, []GlobalTheme{System, Shuishan, Light, Paper, Night, Ink, Custom}},
		{hostplatform.MacOS, []GlobalTheme{System, Shuishan, Light, Paper, Night, Ink, Custom}},
		{hostplatform.Linux, []GlobalTheme{System, Shuishan, Light, Paper, Night, Ink, Custom}},
		{hostplatform.Android, []GlobalTheme{System, Shuishan, Light, Paper, Night, Ink, Custom}},
		{hostplatform.Harmony, []GlobalTheme{System, Shuishan, Light, Paper, Night, Ink, Custom}},
		{hostplatform.IOS, []GlobalTheme{System, Native, Shuishan, Light, Paper, Night, Ink, Custom}},
	} {
		entries := CatalogFor(row.platform)
		if len(entries) != len(row.ids) {
			t.Fatalf("%v catalog has %d entries, want %d", row.platform, len(entries), len(row.ids))
		}
		for i, entry := range entries {
			if entry.ID != row.ids[i] {
				t.Errorf("%v catalog[%d] = %v, want %v", row.platform, i, entry.ID, row.ids[i])
			}
		}
	}
	entries := CatalogFor(hostplatform.IOS)
	for _, c := range []struct {
		entry CatalogEntry
		want  string
	}{
		{entries[0], `{"id":"system","title":"跟随系统","platforms":null,"appearance":null,"preview":null,"candidate":null,"keyboard":null}`},
		{entries[1], `{"id":"native","title":"原生","platforms":["ios"],"appearance":null,"preview":null,"candidate":null,"keyboard":null}`},
		{entries[7], `{"id":"custom","title":"自定义","platforms":null,"appearance":null,"preview":null,"candidate":null,"keyboard":null}`},
		{entries[2], `{"id":"shuishan","title":"水杉","platforms":null,"appearance":"dark","preview":` + themePaletteRows[0].preview + `,"candidate":` + themePaletteRows[0].candidate + `,"keyboard":` + themePaletteRows[0].keyboard + `}`},
		{entries[3], `{"id":"light","title":"浅色","platforms":null,"appearance":"light","preview":` + themePaletteRows[1].preview + `,"candidate":` + themePaletteRows[1].candidate + `,"keyboard":` + themePaletteRows[1].keyboard + `}`},
	} {
		if got := themeMarshal(t, c.entry); got != c.want {
			t.Errorf("entry %v = %s\nwant %s", c.entry.ID, got, c.want)
		}
	}
	if _, err := sjson.Marshal(CatalogEntry{Platforms: []hostplatform.Platform{0}}); err == nil {
		t.Error("an entry naming the zero platform was written")
	}
	if got := string(themeCatalogAnswer(t, hostplatform.MacOS)); !strings.HasPrefix(got, `{"themes":[{"id":"system",`) || !strings.HasSuffix(got, `}],"default":"system"}`) {
		t.Errorf("the catalog answer is framed as %s", got)
	}
}
