package pluginkit

import (
	"regexp"
	"slices"
	"strconv"
	"strings"
	"unicode/utf16"

	"github.com/nsgo-dev/nsgo/core"

	"msime/settings-nsgo/internal/pages/plugins/pluginkit/locales"
)

// The script plugin capabilities, in msime_script_runtime::Capability::ALL's order.
const (
	CapReadComposition  = "read_composition"
	CapReadCommit       = "read_commit"
	CapReadCandidates   = "read_candidates"
	CapRewriteCommit    = "rewrite_commit"
	CapRerankCandidates = "rerank_candidates"
	CapAnnotate         = "annotate_candidates"
	CapFilter           = "filter_candidates"
	CapProvideCommands  = "provide_commands"
	CapInsertCandidates = "insert_candidates"
	CapPersistData      = "persist_data"
)

// Capabilities are every capability in their order.
var Capabilities = []string{CapReadComposition, CapReadCommit, CapReadCandidates, CapRewriteCommit, CapRerankCandidates, CapAnnotate, CapFilter,
	CapProvideCommands, CapInsertCandidates, CapPersistData}

// Requires names the capability a capability cannot be granted without (Capability::requires).
var Requires = map[string]string{
	CapRewriteCommit:    CapReadCommit,
	CapRerankCandidates: CapReadCandidates,
	CapAnnotate:         CapReadCandidates,
	CapFilter:           CapReadCandidates,
	CapInsertCandidates: CapReadCandidates,
}

// Exclusive are the pairs never granted together (CapabilitySet::check_rules): a plugin that rewrites the commit reads no composition and keeps no data, so it cannot smuggle an abandoned composition or text typed elsewhere into a commit.
var Exclusive = [][2]string{{CapRewriteCommit, CapReadComposition}, {CapPersistData, CapRewriteCommit}}

// CapabilityGroup is one group of the grant dialog.
type CapabilityGroup struct {
	Title        func(cx *core.Scope) string
	Capabilities []string
}

// CapabilityGroups are the grant dialog's groups: reading text, changing it, and keeping data on its own, since that lets a plugin carry what it read out of the field.
var CapabilityGroups = []CapabilityGroup{
	{Title: locales.GroupRead, Capabilities: []string{CapReadComposition, CapReadCommit, CapReadCandidates}},
	{Title: locales.GroupChange, Capabilities: []string{CapRewriteCommit, CapRerankCandidates, CapAnnotate, CapFilter, CapProvideCommands, CapInsertCandidates}},
	{Title: locales.GroupKeep, Capabilities: []string{CapPersistData}},
}

// KnownCapability reports whether this client knows capability name.
func KnownCapability(name string) bool { return slices.Contains(Capabilities, name) }

// CapabilityTitle says what a capability lets a plugin do; "" for one this client does not know.
func CapabilityTitle(cx *core.Scope, name string) string {
	switch name {
	case CapReadComposition:
		return locales.CapReadCompositionTitle(cx)
	case CapReadCommit:
		return locales.CapReadCommitTitle(cx)
	case CapReadCandidates:
		return locales.CapReadCandidatesTitle(cx)
	case CapRewriteCommit:
		return locales.CapRewriteCommitTitle(cx)
	case CapRerankCandidates:
		return locales.CapRerankTitle(cx)
	case CapAnnotate:
		return locales.CapAnnotateTitle(cx)
	case CapFilter:
		return locales.CapFilterTitle(cx)
	case CapProvideCommands:
		return locales.CapProvideCommandsTitle(cx)
	case CapInsertCandidates:
		return locales.CapInsertTitle(cx)
	case CapPersistData:
		return locales.CapPersistTitle(cx)
	}
	return ""
}

// CapabilityText says what a capability means the plugin sees or changes, word for word as the Windows page and docs/plugins.md say it; "" for one this client does not know.
func CapabilityText(cx *core.Scope, name string) string {
	switch name {
	case CapReadComposition:
		return locales.CapReadCompositionText(cx)
	case CapReadCommit:
		return locales.CapReadCommitText(cx)
	case CapReadCandidates:
		return locales.CapReadCandidatesText(cx)
	case CapRewriteCommit:
		return locales.CapRewriteCommitText(cx)
	case CapRerankCandidates:
		return locales.CapRerankText(cx)
	case CapAnnotate:
		return locales.CapAnnotateText(cx)
	case CapFilter:
		return locales.CapFilterText(cx)
	case CapProvideCommands:
		return locales.CapProvideCommandsText(cx)
	case CapInsertCandidates:
		return locales.CapInsertText(cx)
	case CapPersistData:
		return locales.CapPersistText(cx)
	}
	return ""
}

// HasExtendedCommand reports whether a script pack declares a / command that takes digits and operators after its trigger.
func HasExtendedCommand(p Package) bool {
	for _, c := range ScriptCommands(p) {
		if c.Arguments == "extended" {
			return true
		}
	}
	return false
}

// CapabilityDescription is a capability's text on p's grant page: a pack with an extended / command says digits and operators reach it too.
func CapabilityDescription(cx *core.Scope, name string, p Package) string {
	if name == CapProvideCommands && HasExtendedCommand(p) {
		return locales.CapProvideCommandsExtendedText(cx)
	}
	return CapabilityText(cx, name)
}

// ScriptCommands are a script pack's declared / commands, in manifest order; none for other kinds.
func ScriptCommands(p Package) []Command {
	if p.Kind != KindScript {
		return nil
	}
	return p.Commands
}

// SortCapabilities keeps the known capabilities of caps in Capabilities' order, once each.
func SortCapabilities(caps []string) []string {
	var out []string
	for _, c := range Capabilities {
		if slices.Contains(caps, c) {
			out = append(out, c)
		}
	}
	return out
}

// ExclusivePartners are the capabilities never granted with c, in order.
func ExclusivePartners(c string) []string {
	var partners []string
	for _, pair := range Exclusive {
		switch c {
		case pair[0]:
			partners = append(partners, pair[1])
		case pair[1]:
			partners = append(partners, pair[0])
		}
	}
	return SortCapabilities(partners)
}

// ToggleCapability is the grant after checking or unchecking c, changed only among the requested capabilities: checking adds what c requires and drops what excludes it (and what depends on that); unchecking drops what depends on c. The result is sorted, so it always passes the host's dependency and exclusion checks.
func ToggleCapability(current []string, c string, checked bool, requested []string) []string {
	next := map[string]bool{}
	for _, x := range current {
		if slices.Contains(requested, x) {
			next[x] = true
		}
	}
	removeWithDependents := func(target string) {
		delete(next, target)
		for _, item := range Capabilities {
			if Requires[item] == target {
				delete(next, item)
			}
		}
	}
	if checked {
		if !slices.Contains(requested, c) {
			return sortedSet(next)
		}
		next[c] = true
		required := Requires[c]
		if required != "" && slices.Contains(requested, required) {
			next[required] = true
		}
		for _, p := range ExclusivePartners(c) {
			removeWithDependents(p)
		}
		if required != "" {
			for _, p := range ExclusivePartners(required) {
				removeWithDependents(p)
			}
		}
	} else {
		removeWithDependents(c)
	}
	return sortedSet(next)
}

func sortedSet(m map[string]bool) []string {
	var out []string
	for _, c := range Capabilities {
		if m[c] {
			out = append(out, c)
		}
	}
	return out
}

// Grant is one entry of script-grants.json (script_grants::ScriptGrantView).
type Grant struct {
	ID      string   `json:"id"`
	Hash    string   `json:"hash"`
	Enabled bool     `json:"enabled"`
	Granted []string `json:"granted"`
}

// Health is a script the input method disabled (script-health.json): invalid, init, failed or slow.
type Health struct {
	ID       string `json:"id"`
	Hash     string `json:"hash"`
	Disabled string `json:"disabled"`
}

// CommandState is one plugin / command as the input method resolves it (script_commands::ResolvedCommand): active, shadowed_by_user_table or shadowed_by_plugin, with the trigger it lost to and, for a plugin, which.
type CommandState struct {
	ID         string `json:"id"`
	Trigger    string `json:"trigger"`
	Title      string `json:"title"`
	Status     string `json:"status"`
	Conflict   string `json:"conflict,omitempty"`
	ConflictID string `json:"conflict_id,omitempty"`
}

// Grants is the whole grant view (script_grants::ScriptGrantsView): Plugins in execution order.
type Grants struct {
	Revision uint64         `json:"revision"`
	Plugins  []Grant        `json:"plugins"`
	Health   []Health       `json:"health"`
	Commands []CommandState `json:"commands"`
}

// Grant returns the entry of id.
func (g *Grants) Grant(id string) *Grant {
	if g == nil {
		return nil
	}
	for i := range g.Plugins {
		if g.Plugins[i].ID == id {
			return &g.Plugins[i]
		}
	}
	return nil
}

// The grant states of a script pack, in the order the page tells them.
const (
	GrantUngranted = "ungranted"
	GrantStale     = "stale"
	GrantEnabled   = "enabled"
	GrantDisabled  = "disabled"
)

// GrantState is where p stands with g: never granted, granted to other content (stale), enabled or disabled.
func GrantState(p Package, g *Grant) string {
	switch {
	case g == nil:
		return GrantUngranted
	case g.Hash != p.ContentHash:
		return GrantStale
	case g.Enabled:
		return GrantEnabled
	}
	return GrantDisabled
}

// MaxRunningScripts is how many enabled scripts the input method runs (ScriptGrants::enabled).
const MaxRunningScripts = 8

// RunningScripts are the ids the input method runs, in execution order: enabled entries whose hash matches the pack, the first eight.
func RunningScripts(g *Grants, packs []Package) []string {
	if g == nil {
		return nil
	}
	var enabled []Grant
	for _, e := range g.Plugins {
		if e.Enabled {
			enabled = append(enabled, e)
		}
	}
	if len(enabled) > MaxRunningScripts {
		enabled = enabled[:MaxRunningScripts]
	}
	var out []string
	for _, e := range enabled {
		for _, p := range packs {
			if p.Kind == KindScript && p.ID == e.ID && p.ContentHash == e.Hash {
				out = append(out, e.ID)
				break
			}
		}
	}
	return out
}

// HealthOf is the input method's record of disabling this version of p, nil without one.
func HealthOf(g *Grants, p Package) *Health {
	if g == nil {
		return nil
	}
	for i := range g.Health {
		if g.Health[i].ID == p.ID && g.Health[i].Hash == p.ContentHash {
			return &g.Health[i]
		}
	}
	return nil
}

// StaleLabel says a pack changed since it was granted; a built-in one changes only with the input method.
func StaleLabel(cx *core.Scope, p Package) string {
	if p.Builtin {
		return locales.StaleBuiltin(cx)
	}
	return locales.Stale(cx)
}

// ScriptMarker is the list's marker of a script pack.
func ScriptMarker(cx *core.Scope, p Package, g *Grants, running []string) string {
	switch GrantState(p, g.Grant(p.ID)) {
	case GrantUngranted:
		return locales.MarkerUngranted(cx)
	case GrantStale:
		return StaleLabel(cx, p)
	case GrantDisabled:
		return locales.MarkerDisabled(cx)
	}
	if HealthOf(g, p) != nil {
		return locales.MarkerHealthDisabled(cx)
	}
	i := slices.Index(running, p.ID)
	if i < 0 {
		return locales.MarkerOverLimit(cx)
	}
	return locales.MarkerRunning(cx, itoa(i+1))
}

// ResidualRisk is the grant page's platform warning: the grant file is not signed, so any program running as the user can write grants past this page. "" on a platform the page does not know.
func ResidualRisk(cx *core.Scope, platform string) string {
	switch platform {
	case "macos":
		return locales.RiskMacOS(cx)
	case "windows":
		return locales.RiskWindows(cx)
	case "linux":
		return locales.RiskLinux(cx)
	}
	return ""
}

// ShortHash is a content hash's first 12 characters, enough to tell two versions apart.
func ShortHash(hash string) string {
	if len(hash) > 12 {
		return hash[:12]
	}
	return hash
}

// GrantDeletesData reports whether writing next deletes the plugin's stored data: the host deletes it when the written grant lacks persist_data while the saved entry had it or the storage holds data.
func GrantDeletesData(saved *Grant, next []string, storageBytes int64) bool {
	if slices.Contains(next, CapPersistData) {
		return false
	}
	return (saved != nil && slices.Contains(saved.Granted, CapPersistData)) || storageBytes > 0
}

// Kilobytes writes a size in KB rounded up, so a little data never shows as 0 KB.
func Kilobytes(bytes int64) string {
	if bytes <= 0 {
		return "0 KB"
	}
	return itoa(int((bytes+1023)/1024)) + " KB"
}

// DataDeletionNote is the sentence before stored data is deleted.
func DataDeletionNote(cx *core.Scope, storageBytes int64) string {
	if storageBytes > 0 {
		return locales.DataDeletedSized(cx, Kilobytes(storageBytes))
	}
	return locales.DataDeleted(cx)
}

// ScriptState is one plugin's settings and storage on its detail page (script_settings::ScriptPluginStateView).
type ScriptState struct {
	ID           string         `json:"id"`
	Values       map[string]any `json:"values"`
	StorageBytes int64          `json:"storage_bytes"`
}

// SettingValue is s's value on the page: a stored value of the wrong type reads as the default, as the host's ScriptSetting::value does.
func SettingValue(s Setting, values map[string]any) any {
	v, ok := values[s.Key]
	switch s.Type {
	case "bool":
		if b, isBool := v.(bool); ok && isBool {
			return b
		}
	case "number":
		if n, isNumber := number(v); ok && isNumber {
			return n
		}
		if n, isNumber := number(s.Default); isNumber {
			return n
		}
		return int64(0)
	default:
		if str, isString := v.(string); ok && isString {
			return str
		}
	}
	return s.Default
}

func number(v any) (int64, bool) {
	switch n := v.(type) {
	case float64:
		if n == float64(int64(n)) {
			return int64(n), true
		}
	case int64:
		return n, true
	case int:
		return int64(n), true
	}
	return 0, false
}

// UTF16Len counts s in UTF-16 code units, which text settings and the Windows candidate pipe bound.
func UTF16Len(s string) int { return len(utf16.Encode([]rune(s))) }

var settingKey = regexp.MustCompile(`设置项 ([a-z0-9_]+)`)

// SettingErrorKey is the setting a plugin_script_setting_invalid detail names ("设置项 level 的值不合规"), "" when it names none.
func SettingErrorKey(detail string) string {
	if m := settingKey.FindStringSubmatch(detail); m != nil {
		return m[1]
	}
	return ""
}

// CapabilitySummary is a card's line of the capabilities a community script plugin requests.
func CapabilitySummary(cx *core.Scope, permissions []string) string {
	if len(permissions) == 0 {
		return locales.NoCapabilities(cx)
	}
	names := make([]string, len(permissions))
	for i, p := range permissions {
		if t := CapabilityTitle(cx, p); t != "" {
			names[i] = t
		} else {
			names[i] = p
		}
	}
	return strings.Join(names, "、")
}

// Flagged are the capabilities installs and reviews call out: changing what reaches the application, and keeping what was read on this computer.
var Flagged = []string{CapRewriteCommit, CapPersistData}

func itoa(n int) string { return strconv.Itoa(n) }
