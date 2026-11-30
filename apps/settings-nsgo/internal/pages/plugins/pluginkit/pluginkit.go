// Package pluginkit is what the 插件 page and the plugin community gallery share: the packs msime_client_plugins lists (client-services' PluginSummary), the kind names every page shows, the sentences for the plugin failure codes, the script plugin capabilities in plain words, and the one request every plugins operation sends with the directories the host resolves (plugin-types.ts, plugin-catalog-helpers.ts and plugin-script-model.ts of packages/ui).
package pluginkit

import (
	"context"
	"encoding/json"
	"errors"
	"slices"
	"sync"

	"github.com/nsgo-dev/nsgo/core"

	"msime/settings-nsgo/internal/caps"
	"msime/settings-nsgo/internal/pages/plugins/pluginkit/locales"
	"msime/settings-nsgo/internal/rust"
)

// Method is the Rust method behind every operation of the 插件 page: msime_client_plugins, one JSON request.
const Method = "plugins"

// The pack kinds, client-services' PluginKind. Script packs exist only on the desktops and only where the host has a grant page.
const (
	KindSound        = "sound"
	KindMusic        = "music"
	KindCommandTable = "command_table"
	KindEffect       = "effect"
	KindPhraseTable  = "phrase_table"
	KindHelpcode     = "helpcode"
	KindWordbook     = "wordbook"
	KindSymbolSet    = "symbol_set"
	KindScript       = "script"
)

// KindOrder is the order 我的插件 groups the installed data packs in. Script packs are not among them: they have their own 脚本插件（实验） group, shown only where the host runs them.
var KindOrder = []string{KindSound, KindEffect, KindMusic, KindCommandTable, KindPhraseTable, KindHelpcode, KindWordbook, KindSymbolSet}

// DataKinds are the kinds every platform shares in the community (client-services' community PUBLISHABLE_KINDS without script).
var DataKinds = []string{KindSound, KindMusic, KindCommandTable, KindEffect, KindPhraseTable, KindHelpcode, KindWordbook, KindSymbolSet}

// CommunityKinds are the kinds this host shares: a desktop that runs script plugins adds script.
func CommunityKinds(scripts bool) []string {
	if scripts {
		return append(append([]string(nil), DataKinds...), KindScript)
	}
	return append([]string(nil), DataKinds...)
}

// TouchFlags are what a touch keyboard can use of the packs: the / and K modes (plugin_triggers), the helpcode, word books in 背单词 and symbol sets in the symbol panel.
type TouchFlags struct {
	Triggers, Helpcode, Wordbooks, SymbolSets bool
}

// TouchKinds are the kinds a phone's 插件 page lists and its community offers (touchPluginKinds): key sound packs always, tables where the host routes / and K, helpcode tables where settings show the helpcode, word books and symbol sets where 背单词 and the symbol panel read them. Effects, music and scripts do nothing on a touch keyboard.
func TouchKinds(f TouchFlags) []string {
	var out []string
	for _, k := range KindOrder {
		switch k {
		case KindSound:
			out = append(out, k)
		case KindCommandTable, KindPhraseTable:
			if f.Triggers {
				out = append(out, k)
			}
		case KindHelpcode:
			if f.Helpcode {
				out = append(out, k)
			}
		case KindWordbook:
			if f.Wordbooks {
				out = append(out, k)
			}
		case KindSymbolSet:
			if f.SymbolSets {
				out = append(out, k)
			}
		}
	}
	return out
}

// Command is one entry of a command table; a script pack's / commands come in the same list without a template, and with arguments "extended" when they take digits and operators after the trigger.
type Command struct {
	Trigger   string `json:"trigger"`
	Title     string `json:"title"`
	Template  string `json:"template,omitempty"`
	Arguments string `json:"arguments,omitempty"`
}

// Phrase is one row of a phrase table.
type Phrase struct {
	Key  string `json:"key"`
	Text string `json:"text"`
}

// HelpcodeEntry is one row of a helpcode table's preview.
type HelpcodeEntry struct {
	Character string `json:"character"`
	Code      string `json:"code"`
}

// SymbolGroup is one group of a symbol set.
type SymbolGroup struct {
	Tab      string   `json:"tab"`
	Title    string   `json:"title"`
	Keywords string   `json:"keywords"`
	Items    []string `json:"items"`
}

// Choice is one option of a script setting of type choice.
type Choice struct {
	Value string `json:"value"`
	Title string `json:"title"`
}

// Setting is one [[script.settings]] entry of a script pack, its type's members side by side: Default is a bool, a string or a number by Type; Min and Max bound a number, MaxLength (UTF-16 code units) a text.
type Setting struct {
	Key         string   `json:"key"`
	Title       string   `json:"title"`
	Description string   `json:"description,omitempty"`
	Type        string   `json:"type"`
	Default     any      `json:"default"`
	Options     []Choice `json:"options,omitempty"`
	Min         int64    `json:"min,omitempty"`
	Max         int64    `json:"max,omitempty"`
	MaxLength   int      `json:"max_length,omitempty"`
}

// Package is one installed or built-in pack, client-services' PluginSummary: the manifest's members and its kind's content laid flat.
type Package struct {
	ID          string  `json:"id"`
	Name        string  `json:"name"`
	Version     string  `json:"version"`
	License     string  `json:"license"`
	Author      *string `json:"author"`
	Description *string `json:"description"`
	// Builtin is shipped in the bundle rather than installed, and cannot be removed.
	Builtin bool   `json:"builtin"`
	Kind    string `json:"kind"`
	// Mode is a sound pack's: keys (a sample per key class) or sequence (a melody).
	Mode     string          `json:"mode,omitempty"`
	Tracks   []string        `json:"tracks,omitempty"`
	Commands []Command       `json:"commands,omitempty"`
	Phrases  []Phrase        `json:"phrases,omitempty"`
	Table    string          `json:"table,omitempty"`
	Entries  *int            `json:"entries,omitempty"`
	Preview  []HelpcodeEntry `json:"preview,omitempty"`
	File     string          `json:"file,omitempty"`
	Words    *int            `json:"word_count,omitempty"`
	First    []string        `json:"first_words,omitempty"`
	Groups   []SymbolGroup   `json:"groups,omitempty"`
	// An effect pack's style and parameters.
	Style     string   `json:"style,omitempty"`
	Intensity *int     `json:"intensity,omitempty"`
	Colors    []string `json:"colors,omitempty"`
	Duration  *int     `json:"duration_ms,omitempty"`
	Particles *int     `json:"particles,omitempty"`
	// A script pack's ABI, module, hooks, requested capabilities, memory pages and content hash (grants are bound to it), its settings and its read-only data files.
	ABI         int       `json:"abi,omitempty"`
	Module      string    `json:"module,omitempty"`
	Hooks       []string  `json:"hooks,omitempty"`
	Permissions []string  `json:"permissions,omitempty"`
	MemoryPages int       `json:"memory_pages,omitempty"`
	ContentHash string    `json:"content_hash,omitempty"`
	Settings    []Setting `json:"settings,omitempty"`
	Data        []string  `json:"data,omitempty"`
	DataBytes   int64     `json:"data_bytes,omitempty"`
}

// AuthorName is the pack's author, "" without one.
func (p Package) AuthorName() string {
	if p.Author == nil {
		return ""
	}
	return *p.Author
}

// About is the pack's description, "" without one.
func (p Package) About() string {
	if p.Description == nil {
		return ""
	}
	return *p.Description
}

// Key is the pack's ordering key, kind/id, so packs of different kinds with one id never collide (pluginKey).
func (p Package) Key() string { return Key(p.Kind, p.ID) }

// Key is the ordering key of the pack of kind and id.
func Key(kind, id string) string { return kind + "/" + id }

// Issue is a folder under the plugins directory that is not a loadable pack, and why.
type Issue struct {
	Kind   string `json:"kind"`
	Folder string `json:"folder"`
	Reason string `json:"reason"`
}

// Catalog is the catalog operation's value.
type Catalog struct {
	Packages []Package `json:"packages"`
	Issues   []Issue   `json:"issues"`
}

// Has reports whether a pack of kind and id is in the catalog.
func (c Catalog) Has(kind, id string) bool {
	for _, p := range c.Packages {
		if p.Kind == kind && p.ID == id {
			return true
		}
	}
	return false
}

// Find returns the pack of kind and id.
func (c Catalog) Find(kind, id string) (Package, bool) {
	for _, p := range c.Packages {
		if p.Kind == kind && p.ID == id {
			return p, true
		}
	}
	return Package{}, false
}

// KindLabel is a kind's name in the settings, the community, the admin site and the website alike; a kind this client does not know is 插件.
func KindLabel(cx *core.Scope, kind string) string {
	switch kind {
	case KindSound:
		return locales.KindSound(cx)
	case KindMusic:
		return locales.KindMusic(cx)
	case KindCommandTable:
		return locales.KindCommandTable(cx)
	case KindEffect:
		return locales.KindEffect(cx)
	case KindPhraseTable:
		return locales.KindPhraseTable(cx)
	case KindHelpcode:
		return locales.KindHelpcode(cx)
	case KindWordbook:
		return locales.KindWordbook(cx)
	case KindSymbolSet:
		return locales.KindSymbolSet(cx)
	case KindScript:
		return locales.KindScript(cx)
	}
	return locales.KindUnknown(cx)
}

// PackKindLabel is a pack's kind name: a melody sound pack is 音效包·旋律, the rest KindLabel.
func PackKindLabel(cx *core.Scope, p Package) string {
	if p.Kind == KindSound && p.Mode == "sequence" {
		return locales.KindMelody(cx)
	}
	return KindLabel(cx, p.Kind)
}

// Code is err's envelope code, "" for anything else.
func Code(err error) string {
	var e *rust.Error
	if errors.As(err, &e) {
		return e.Code
	}
	return ""
}

// Detail is the rule a failure names (the envelope's detail), "" without one.
func Detail(err error) string {
	var e *rust.Error
	if errors.As(err, &e) {
		return e.String("detail")
	}
	return ""
}

// ErrorMessage words a failed plugins operation (pluginErrorMessage): the code is client-services' PluginFailure, and the detail, where it has one, the rule the pack or entry broke, in Chinese for the page. Anything else is fallback.
func ErrorMessage(cx *core.Scope, err error, fallback string) string {
	reason := ""
	if d := Detail(err); d != "" {
		reason = locales.Reason(cx, d)
	}
	switch Code(err) {
	case "plugin_invalid":
		return locales.ErrInvalid(cx, reason)
	case "plugin_archive":
		return locales.ErrArchive(cx, reason)
	case "plugin_unsupported_source":
		return locales.ErrUnsupportedSource(cx)
	case "plugin_reserved":
		return locales.ErrReserved(cx)
	case "plugin_storage":
		return locales.ErrStorage(cx)
	case "plugin_exists":
		return locales.ErrExists(cx)
	case "plugin_not_editable":
		return locales.ErrNotEditable(cx, reason)
	case "plugin_script_memory":
		return locales.ErrScriptMemory(cx)
	case "plugin_script_limit":
		return locales.ErrScriptLimit(cx)
	case "plugin_script_changed":
		return locales.ErrScriptChanged(cx)
	case "plugin_script_grants_format":
		return locales.ErrGrantsFormat(cx)
	case "plugin_script_grant_invalid":
		return locales.ErrGrantInvalid(cx, reason)
	case "plugin_script_missing":
		return locales.ErrScriptMissing(cx, reason)
	case "plugin_script_setting_invalid":
		return locales.ErrSettingInvalid(cx, reason)
	case "plugin_script_settings_format":
		return locales.ErrSettingsFormat(cx)
	case "storage":
		return locales.ErrDataStorage(cx)
	case "mention_invalid":
		return locales.ErrMentionInvalid(cx, reason)
	case "mention_format":
		return locales.ErrMentionFormat(cx)
	case "mention_storage":
		return locales.ErrMentionStorage(cx)
	}
	return fallback
}

// Call runs one plugins operation with roots' directories. It reads and writes files: call it off the graph goroutine.
func Call(ctx context.Context, c *rust.Client, roots Roots, action map[string]any, out any) error {
	return c.Call(ctx, Method, roots.Request(action), out)
}

// OpenRequest asks the 插件 page to open a pack's detail: after the community installs a script plugin, the user is taken to its grant page, as no script runs before it is granted.
type OpenRequest struct {
	Kind, ID string
}

var (
	openMu  sync.Mutex
	pending *OpenRequest
)

// RequestOpen leaves r for the 插件 page, which takes it the next time it shows its list.
func RequestOpen(r OpenRequest) {
	openMu.Lock()
	defer openMu.Unlock()
	pending = &r
}

// TakeOpen returns and forgets the request RequestOpen left, nil without one.
func TakeOpen() *OpenRequest {
	openMu.Lock()
	defer openMu.Unlock()
	r := pending
	pending = nil
	return r
}

// edition is settings.host_capabilities' edition: which schemes it offers.
type edition struct {
	InputSchemes []string `json:"input_schemes"`
}

// HelpcodeShown reports whether the settings show the helpcode (settings-page-model-visibility.ts): desktops, and phones whose keyboard enters it with Shift, of an edition that offers quanpin or shuangpin, the only schemes the Engine uses a helpcode in. Without an edition it does.
func HelpcodeShown(c caps.Caps) bool {
	if c.Mobile && !c.Bool("helpcode_shift_entry", false) {
		return false
	}
	raw, ok := c.Host["edition"]
	if !ok {
		return true
	}
	var e edition
	if json.Unmarshal(raw, &e) != nil || e.InputSchemes == nil {
		return true
	}
	return slices.Contains(e.InputSchemes, "quanpin") || slices.Contains(e.InputSchemes, "shuangpin")
}

// TouchFlagsOf reads what a touch keyboard does with packs from the host's capabilities.
func TouchFlagsOf(c caps.Caps) TouchFlags {
	return TouchFlags{Triggers: c.Bool("plugin_triggers", false), Helpcode: HelpcodeShown(c), Wordbooks: c.Bool("wordbook_packs", false), SymbolSets: c.Bool("symbol_set_packs", false)}
}
