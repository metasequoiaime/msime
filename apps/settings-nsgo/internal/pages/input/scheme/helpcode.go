package scheme

import (
	"context"
	"encoding/json"
	"strings"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"

	"msime/settings-nsgo/internal/hostenv"
	"msime/settings-nsgo/internal/pages/input/scheme/locales"
	"msime/settings-nsgo/internal/rust"
	"msime/settings-nsgo/internal/widgets/row"
	"msime/settings-nsgo/internal/widgets/selectrow"
	"msime/settings-nsgo/internal/widgets/switchrow"
)

// The methods the helpcode group reads its choices with.
const (
	methodHelpcodeSchemas = "helpcode_schemas"
	methodPlugins         = "plugins"
)

// Helpcode families, the preferences members they live under.
const (
	familyQuanpin   = "quanpin_helpcode"
	familyShuangpin = "shuangpin_helpcode"
)

// packKeys are the plugins members naming the helpcode table plugin a family uses instead of its schema.
var packKeys = map[string]string{familyQuanpin: "helpcode_pack_quanpin", familyShuangpin: "helpcode_pack_shuangpin"}

// packPrefix marks a helpcode table plugin among the schema select's values.
const packPrefix = "pack:"

// helpcodeModes are the shuangpin-only trigger switches in their order, with client-core's ShuangpinHelpcodeModes::default (Windows v0.11.1's factory values).
var helpcodeModes = []struct {
	key string
	def bool
}{
	{"manual_tab", false}, {"direct", true}, {"trigger_semicolon", true}, {"trigger_backtick", false}, {"trigger_uppercase", false},
	{"mid_sentence", false}, {"mid_sentence_backtick", true}, {"mid_sentence_semicolon", false}, {"mid_sentence_uppercase", false},
	{"direct_helpcode", false}, {"direct_helpcode_slash", true}, {"direct_helpcode_uppercase", false},
}

// helpcodeDefaults are the core's quanpin and shuangpin defaults.
func helpcodeDefaults(family string) map[string]any {
	if family == familyShuangpin {
		modes := map[string]any{}
		for _, m := range helpcodeModes {
			modes[m.key] = m.def
		}
		return map[string]any{"enabled": true, "schema": "lantian", "show_in_candidate_window": true, "strict_filter": false, "modes": modes}
	}
	return map[string]any{"enabled": true, "schema": "ziranma", "show_in_candidate_window": false, "strict_filter": false}
}

// helpcodeOf is a family's settings with the defaults under the document's members, as the React group's currentOf.
func (t *tab) helpcodeOf(family string) map[string]any {
	out := helpcodeDefaults(family)
	if m, ok := t.st.Get(family).(map[string]any); ok {
		for k, v := range m {
			out[k] = v
		}
	}
	return out
}

func (t *tab) helpcodeBool(family, key string) bool {
	v, _ := t.helpcodeOf(family)[key].(bool)
	return v
}

// helpcodeMode is a shuangpin trigger switch with its default under the stored modes.
func (t *tab) helpcodeMode(key string) bool {
	modes, _ := t.helpcodeOf(familyShuangpin)["modes"].(map[string]any)
	if v, ok := modes[key].(bool); ok {
		return v
	}
	for _, m := range helpcodeModes {
		if m.key == key {
			return m.def
		}
	}
	return false
}

// setHelpcode writes the whole family with one member changed, as the React group wrote {...current, member}.
func (t *tab) setHelpcode(family, key string, value any) {
	next := t.helpcodeOf(family)
	next[key] = value
	t.st.Set(family, next)
}

func (t *tab) setHelpcodeMode(key string, on bool) {
	next := t.helpcodeOf(familyShuangpin)
	modes := map[string]any{}
	for _, m := range helpcodeModes {
		modes[m.key] = t.helpcodeMode(m.key)
	}
	modes[key] = on
	next["modes"] = modes
	t.st.Set(familyShuangpin, next)
}

// customSchema is a helpcode table the host found in its resources (client-core's CustomHelpcodeSchema).
type customSchema struct {
	Schema   string `json:"schema"`
	FileStem string `json:"file_stem"`
	Name     string `json:"name"`
	NameEn   string `json:"name_en"`
}

func (s customSchema) label() string {
	if s.Name != "" && s.NameEn != "" && s.Name != s.NameEn {
		return s.Name + " (" + s.NameEn + ")"
	}
	for _, v := range []string{s.Name, s.NameEn, s.FileStem} {
		if v != "" {
			return v
		}
	}
	return s.Schema
}

// helpcodePack is an installed helpcode table plugin.
type helpcodePack struct {
	ID   string `json:"id"`
	Name string `json:"name"`
	Kind string `json:"kind"`
}

func builtinHelpcodeSchemas(cx *core.Scope) [][2]string {
	return [][2]string{{"lantian", locales.SchemaLantian(cx)}, {"ziranma", locales.SchemaZiranma(cx)}, {"shouyou2_0", locales.SchemaShouyou20(cx)},
		{"shouyouplus", locales.SchemaShouyouPlus(cx)}, {"xiaohe", locales.SchemaXiaohe(cx)}, {"jiajia", locales.SchemaJiajia(cx)},
		{"wubi86", locales.SchemaWubi86(cx)}}
}

func familyLabel(cx *core.Scope, family string) string {
	if family == familyShuangpin {
		return locales.FamilyShuangpin(cx)
	}
	return locales.FamilyQuanpin(cx)
}

// helpcodeGroup is 辅助码. On desktop it shows the family the current scheme uses (shuangpin's for shuangpin, quanpin's otherwise) and keeps the other one under 更多选项, where its settings do not change what the current scheme does; on phones it lists both families.
func (t *tab) helpcodeGroup(cx *core.Scope) core.Node {
	schemas := anySignal[[]customSchema](cx, nil)
	packs := anySignal[[]helpcodePack](cx, nil)
	t.loadHelpcodeChoices(cx, schemas.Set, packs.Set)
	var note func() string
	if t.h.helpcodeShift {
		note = func() string { return locales.HelpcodeShiftNote(cx) }
	}
	if t.caps.Mobile {
		var rows []core.Node
		for _, family := range []string{familyQuanpin, familyShuangpin} {
			rows = append(rows, t.familyRows(cx, family, schemas.Get, packs.Get, true)...)
		}
		return row.Group{Title: locales.HelpcodeGroup(cx), Note: note, Rows: rows, TestID: "helpcode-group"}
	}
	active := core.NewMemo(cx, func() string {
		if t.scheme() == Shuangpin {
			return familyShuangpin
		}
		return familyQuanpin
	})
	more := core.NewSignal(cx, false)
	return core.Dynamic(func(cx *core.Scope) core.Node {
		family := active.Get()
		other := familyQuanpin
		if family == familyQuanpin {
			other = familyShuangpin
		}
		rows := t.familyRows(cx, family, schemas.Get, packs.Get, true)
		otherRows := t.familyRows(cx, other, schemas.Get, packs.Get, false)
		rows = append(rows, core.View{Style: core.Style{Padding: core.Symmetric(8, 12)}, Children: []core.Node{
			ui.Collapsible{Text: locales.HelpcodeMore(cx), Open: more.Get, OnOpenChange: more.Set, TestID: "helpcode-more",
				Content: core.View{Style: core.Style{Padding: core.Edges{Top: 6}}, Children: []core.Node{ui.FormSection{Children: otherRows}}}},
		}})
		return row.Group{Title: locales.HelpcodeGroup(cx), Note: note, Rows: rows, TestID: "helpcode-group"}
	})
}

// loadHelpcodeChoices reads the custom tables in the resources and the installed helpcode table plugins. Either failing leaves its list empty: the built-in schemas stay selectable.
func (t *tab) loadHelpcodeChoices(cx *core.Scope, setSchemas func([]customSchema), setPacks func([]helpcodePack)) {
	root, resources := t.paths.PreferencesDirectory, t.paths.Resources
	if resources == "" {
		resources = t.env.Resources
	}
	if t.has(methodHelpcodeSchemas) && resources != "" {
		var list []customSchema
		params := map[string]any{"resources": resources, "state_root": nil}
		if root != "" {
			params["state_root"] = root
		}
		rust.Do(cx, func(ctx context.Context) error {
			return t.client.Call(ctx, methodHelpcodeSchemas, params, &list)
		}, func(err error) {
			if err == nil {
				setSchemas(list)
			}
		})
	}
	if t.has(methodPlugins) && root != "" {
		options := t.env.HostOptions
		var catalog struct {
			Packages []helpcodePack `json:"packages"`
		}
		rust.Do(cx, func(ctx context.Context) error {
			params := map[string]any{"state_root": root, "action": map[string]any{"operation": "catalog"}}
			// The bundled official packs, where the HostOptions document names them, as the Tauri catalog lists them.
			if options != "" {
				if doc, err := readHostOptions(options); err == nil {
					var dirs struct {
						SoundPacks  string `json:"sound_packs"`
						PluginPacks string `json:"plugin_packs"`
					}
					if json.Unmarshal(doc, &dirs) == nil {
						if dirs.SoundPacks != "" {
							params["sound_packs"] = dirs.SoundPacks
						}
						if dirs.PluginPacks != "" {
							params["plugin_packs"] = dirs.PluginPacks
						}
					}
				}
			}
			return t.client.Call(ctx, methodPlugins, params, &catalog)
		}, func(err error) {
			if err != nil {
				return
			}
			var helpcode []helpcodePack
			for _, p := range catalog.Packages {
				if p.Kind == "helpcode" {
					helpcode = append(helpcode, p)
				}
			}
			setPacks(helpcode)
		})
	}
}

// familyRows are one family's rows: on, its schema or plugin, the trigger key where the host takes one, showing the codes, strict filtering and, for shuangpin with withModes, its trigger switches.
func (t *tab) familyRows(cx *core.Scope, family string, schemas func() []customSchema, packs func() []helpcodePack, withModes bool) []core.Node {
	label := familyLabel(cx, family)
	off := func() bool { return t.notReady() || !t.helpcodeBool(family, "enabled") }
	rows := []core.Node{
		switchrow.Row{Title: locales.HelpcodeEnabled(cx, label), TestID: family + "-enabled", Disabled: t.notReady,
			Checked: func() bool { return t.helpcodeBool(family, "enabled") }, OnChange: func(on bool) { t.setHelpcode(family, "enabled", on) }},
		core.Dynamic(func(cx *core.Scope) core.Node { return t.schemaRow(cx, family, label, schemas(), packs(), off) }),
	}
	if t.h.helpcodeTrigger {
		options := []ui.Option[string]{{Value: "", Label: locales.TriggerShift(cx)}}
		for _, k := range []string{";", "/", "\\", "`", "="} {
			options = append(options, ui.Option[string]{Value: k, Label: k})
		}
		rows = append(rows, selectrow.Row[string]{Title: locales.HelpcodeTrigger(cx, label), Help: []string{locales.HelpcodeTriggerHelp(cx)},
			TestID: family + "-trigger", Options: options, Disabled: off,
			Value:    func() string { v, _ := t.helpcodeOf(family)["trigger_key"].(string); return v },
			OnChange: func(v string) { t.setHelpcode(family, "trigger_key", v) }})
	}
	show := locales.HelpcodeShowDesktop(cx, label)
	if t.caps.Mobile {
		show = locales.HelpcodeShowMobile(cx, label)
	}
	rows = append(rows,
		switchrow.Row{Title: show, TestID: family + "-show", Disabled: t.notReady,
			Checked:  func() bool { return t.helpcodeBool(family, "show_in_candidate_window") },
			OnChange: func(on bool) { t.setHelpcode(family, "show_in_candidate_window", on) }},
		switchrow.Row{Title: locales.HelpcodeStrict(cx, label), Help: []string{locales.HelpcodeStrictHelp(cx)}, TestID: family + "-strict", Disabled: off,
			Checked:  func() bool { return t.helpcodeBool(family, "strict_filter") },
			OnChange: func(on bool) { t.setHelpcode(family, "strict_filter", on) }},
	)
	if family == familyShuangpin && withModes {
		rows = append(rows, t.modeRows(cx, label)...)
	}
	return rows
}

// schemaRow picks the family's schema: the built-in tables, the custom ones the host found, a schema stored but no longer found, and the installed helpcode table plugins, which replace the schema while chosen.
func (t *tab) schemaRow(cx *core.Scope, family, label string, schemas []customSchema, packs []helpcodePack, off func() bool) core.Node {
	var options []ui.Option[string]
	seen := map[string]bool{}
	for _, s := range builtinHelpcodeSchemas(cx) {
		options = append(options, ui.Option[string]{Value: s[0], Label: s[1]})
		seen[s[0]] = true
	}
	for _, s := range schemas {
		if !seen[s.Schema] {
			options = append(options, ui.Option[string]{Value: s.Schema, Label: s.label()})
			seen[s.Schema] = true
		}
	}
	current, _ := core.Untracked(cx, func() map[string]any { return t.helpcodeOf(family) })["schema"].(string)
	// A custom table stays listed while the resources are swapped or unavailable, so the select still shows it.
	if strings.HasPrefix(current, "custom/") && !seen[current] {
		options = append(options, ui.Option[string]{Value: current, Label: current})
	}
	packKey := "plugins." + packKeys[family]
	selected, _ := core.Untracked(cx, func() any { return t.st.Get(packKey) }).(string)
	found := false
	for _, p := range packs {
		options = append(options, ui.Option[string]{Value: packPrefix + p.ID, Label: locales.PackOption(cx, p.Name)})
		found = found || p.ID == selected
	}
	if selected != "" && !found {
		options = append(options, ui.Option[string]{Value: packPrefix + selected, Label: locales.PackOptionMissing(cx, selected)})
	}
	for i := range options {
		options[i].TestID = family + "-schema-" + options[i].Value
	}
	return selectrow.Row[string]{Title: locales.HelpcodeSchema(cx, label), TestID: family + "-schema", Options: options, Disabled: off,
		Value: func() string {
			if p, _ := t.st.Get(packKey).(string); p != "" {
				return packPrefix + p
			}
			v, _ := t.helpcodeOf(family)["schema"].(string)
			return v
		},
		OnChange: func(v string) {
			if id, ok := strings.CutPrefix(v, packPrefix); ok {
				t.st.Set(packKey, id)
				return
			}
			// A built-in or custom schema stops using the plugin.
			next := t.helpcodeOf(family)
			next["schema"] = v
			patch := map[string]any{family: next}
			if p, _ := t.st.Get(packKey).(string); p != "" {
				patch[packKey] = ""
			}
			t.st.SetMany(patch)
		}}
}

// modeRows are shuangpin's trigger switches (Windows v0.11.1's). Manual Tab, which only the macOS input method implements, overrides the rest; the end-of-syllable indirect triggers only count while both direct modes are off, as the engine reads them.
func (t *tab) modeRows(cx *core.Scope, label string) []core.Node {
	manualTab := t.caps.Platform == hostenv.PlatformMacOS
	off := func() bool {
		return t.notReady() || !t.helpcodeBool(familyShuangpin, "enabled") || (manualTab && t.helpcodeMode("manual_tab"))
	}
	endOff := func() bool { return off() || t.helpcodeMode("direct") || t.helpcodeMode("direct_helpcode") }
	midOff := func() bool { return off() || !t.helpcodeMode("mid_sentence") }
	directOff := func() bool { return off() || !t.helpcodeMode("direct_helpcode") }
	mode := func(key, title, help string, disabled func() bool) core.Node {
		return switchrow.Row{Title: title, Help: []string{help}, TestID: "mode-" + key, Disabled: disabled,
			Checked: func() bool { return t.helpcodeMode(key) }, OnChange: func(on bool) { t.setHelpcodeMode(key, on) }}
	}
	var rows []core.Node
	if manualTab {
		rows = append(rows, mode("manual_tab", locales.ModeManualTab(cx, label), locales.ModeManualTabHelp(cx),
			func() bool { return t.notReady() || !t.helpcodeBool(familyShuangpin, "enabled") }))
	}
	return append(rows,
		mode("direct", locales.ModeDirect(cx, label), locales.ModeDirectHelp(cx), off),
		mode("trigger_semicolon", locales.ModeTriggerSemicolon(cx, label), locales.ModeTriggerSemicolonHelp(cx), endOff),
		mode("trigger_backtick", locales.ModeTriggerBacktick(cx, label), locales.ModeTriggerBacktickHelp(cx), endOff),
		mode("trigger_uppercase", locales.ModeTriggerUppercase(cx, label), locales.ModeTriggerUppercaseHelp(cx), endOff),
		mode("mid_sentence", locales.ModeMidSentence(cx, label), locales.ModeMidSentenceHelp(cx), off),
		mode("mid_sentence_backtick", locales.ModeMidBacktick(cx, label), locales.ModeMidBacktickHelp(cx), midOff),
		mode("mid_sentence_semicolon", locales.ModeMidSemicolon(cx, label), locales.ModeMidSemicolonHelp(cx), midOff),
		mode("mid_sentence_uppercase", locales.ModeMidUppercase(cx, label), locales.ModeMidUppercaseHelp(cx), midOff),
		mode("direct_helpcode", locales.ModeDirectHelpcode(cx, label), locales.ModeDirectHelpcodeHelp(cx), off),
		mode("direct_helpcode_slash", locales.ModeDirectSlash(cx, label), locales.ModeDirectSlashHelp(cx), directOff),
		mode("direct_helpcode_uppercase", locales.ModeDirectUppercase(cx, label), locales.ModeDirectUppercaseHelp(cx), directOff),
	)
}
