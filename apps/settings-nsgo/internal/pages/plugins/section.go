package plugins

import (
	"context"
	"os"
	"slices"
	"strings"
	"sync"
	"time"

	"github.com/nsgo-dev/nsgo/core"

	"msime/settings-nsgo/internal/caps"
	"msime/settings-nsgo/internal/hostenv"
	"msime/settings-nsgo/internal/pages/input/habits"
	"msime/settings-nsgo/internal/pages/plugins/locales"
	"msime/settings-nsgo/internal/pages/plugins/pluginkit"
	"msime/settings-nsgo/internal/pages/vocabulary"
	"msime/settings-nsgo/internal/prefs"
	"msime/settings-nsgo/internal/rust"
	"msime/settings-nsgo/internal/shell"
)

// Methods this page calls besides pluginkit.Method.
const (
	methodStatistics = "typing_statistics_enabled"
	methodVocabulary = "vocabulary.review"
)

// The catalog's first read: until it loaded, an empty catalog says nothing about what is installed.
const (
	catalogLoading = iota
	catalogLoaded
	catalogFailed
)

// The views of 我的插件: each names a pack by kind and id only and finds it in the latest catalog, falling back to the list when it is gone (PluginView).
const (
	viewList     = "list"
	viewPack     = "pack"
	viewMissing  = "missing"
	viewSound    = "sound-effects"
	viewMentions = "mentions"
	viewCreate   = "create"
	viewEdit     = "edit"
)

// View is the open view of 我的插件.
type View struct {
	Kind     string
	PackKind string
	ID       string
}

// Mention is one entry of the @ list (client-services' MentionEntry); Phone is a contact's number a phone imported, kept as read and sent back on save.
type Mention struct {
	Text  string `json:"text"`
	Key   string `json:"key"`
	Phone string `json:"phone"`
}

// flags are what the host does with packs (settings-capabilities.ts).
type flags struct {
	keySound, music, triggers                    bool
	typingEffects, effectStyles, effectPacks     bool
	effectIntensity, helpcode, wordbooks, symbol bool
	touch, scripts, hasClient, mentions          bool
	authoring, vocabulary, community             bool
	platform                                     string
}

func flagsOf(c caps.Caps, client *rust.Client, paths hostenv.Paths, env hostenv.Env) flags {
	f := flags{
		keySound: c.Bool("key_sound", false), music: c.Bool("music", false), triggers: c.Bool("plugin_triggers", false),
		typingEffects: c.Bool("typing_effects", false), wordbooks: c.Bool("wordbook_packs", false), symbol: c.Bool("symbol_set_packs", false),
		touch: c.Bool("touch_plugin_packs", false), platform: c.Platform,
	}
	// Linux shows the combo count only, drawing no flash or sparks, so styles, effect packs and the intensity do nothing there.
	f.effectStyles = f.typingEffects && c.Platform != hostenv.PlatformLinux
	f.effectPacks = f.effectStyles
	_, fixed := c.Host["fixed_effect_intensity"]
	f.effectIntensity = !fixed
	f.helpcode = pluginkit.HelpcodeShown(c)
	f.hasClient = client != nil && client.Has(pluginkit.Method) && paths.PreferencesDirectory != ""
	f.scripts = !c.Mobile && c.Bool("script_plugins", false) && f.hasClient
	f.mentions = f.triggers && f.hasClient
	f.authoring = f.hasClient
	f.vocabulary = client != nil && client.Has(methodVocabulary) && env.HostOptions != "" && c.Page(vocabulary.ID)
	f.community = f.hasClient && client.Has("community")
	return f
}

// question is a confirmation before something that cannot be undone.
type question struct {
	title, message, confirm string
	danger                  bool
	yes                     func()
}

// section is 我的插件: the catalog, the grants, the @ list and every operation on them, one at a time (usePluginsSection).
type section struct {
	cx     *core.Scope
	client *rust.Client
	st     *prefs.Store
	env    hostenv.Env
	paths  hostenv.Paths
	f      flags

	rootsOnce sync.Once
	roots     pluginkit.Roots

	catalog      *core.Signal[pluginkit.Catalog]
	catalogState *core.Signal[int]
	grants       *core.Signal[*pluginkit.Grants]
	mentions     *core.Signal[[]Mention]
	saved        *core.Signal[[]Mention]
	notice       *core.Signal[string]
	failure      *core.Signal[string]
	working      *core.Signal[bool]
	view         *core.Signal[View]
	justSaved    *core.Signal[*View]
	filterKind   *core.Signal[string]
	filterQuery  *core.Signal[string]
	asking       *core.Signal[*question]
	statsEnabled *core.Signal[*bool]
	grant        grantState
}

func never[T any](T, T) bool { return false }

func newSection(cx *core.Scope) *section {
	client := rust.Use(cx)
	env := hostenv.Use(cx)
	paths := hostenv.UsePaths(cx)
	s := &section{cx: cx, client: client, st: prefs.Use(cx), env: env, paths: paths, f: flagsOf(caps.Use(cx), client, paths, env),
		catalog:      core.NewSignalFunc(cx, pluginkit.Catalog{}, never[pluginkit.Catalog]),
		catalogState: core.NewSignal(cx, catalogLoading),
		grants:       core.NewSignalFunc[*pluginkit.Grants](cx, nil, never[*pluginkit.Grants]),
		mentions:     core.NewSignalFunc[[]Mention](cx, nil, never[[]Mention]),
		saved:        core.NewSignalFunc[[]Mention](cx, nil, never[[]Mention]),
		notice:       core.NewSignal(cx, ""), failure: core.NewSignal(cx, ""), working: core.NewSignal(cx, false),
		view: core.NewSignal(cx, View{Kind: viewList}), justSaved: core.NewSignalFunc[*View](cx, nil, never[*View]),
		filterKind: core.NewSignal(cx, ""), filterQuery: core.NewSignal(cx, ""),
		asking:       core.NewSignalFunc[*question](cx, nil, never[*question]),
		statsEnabled: core.NewSignalFunc[*bool](cx, nil, never[*bool]),
		grant:        newGrantState(cx),
	}
	return s
}

// rootsNow resolves the plugin roots once; it reads files, so it runs on the goroutines rust.Do starts.
func (s *section) rootsNow() pluginkit.Roots {
	s.rootsOnce.Do(func() { s.roots = pluginkit.ResolveRoots(s.env, s.paths, s.f.scripts) })
	return s.roots
}

func (s *section) call(ctx context.Context, action map[string]any, out any) error {
	return pluginkit.Call(ctx, s.client, s.rootsNow(), action, out)
}

// prefs reads the plugin preferences, tracked.
func (s *section) prefs() Prefs { return ReadPrefs(s.st) }

// change writes what next changes against the preferences now.
func (s *section) change(next Prefs) {
	old := core.Untracked(s.cx, s.prefs)
	if ch := Changes(old, next); len(ch) > 0 {
		s.st.SetMany(ch)
	}
}

// edit changes the preferences now by fn.
func (s *section) edit(fn func(Prefs) Prefs) { s.change(fn(core.Untracked(s.cx, s.prefs))) }

// scheme is the current input scheme.
func (s *section) scheme() string { return prefs.String(s.st, pathScheme, "")() }

// localMode reads one quick mode switch; a document without local_modes reads the defaults, under which K mode is on and / and @ are off.
func (s *section) localMode(key string, def bool) bool {
	m, _ := s.st.Get(pathLocalModes).(map[string]any)
	if v, ok := m[key].(bool); ok {
		return v
	}
	return def
}

func (s *section) quickPhraseMode() bool { return s.localMode("quick_phrase", true) }
func (s *section) commandMode() bool     { return s.localMode("command", false) }
func (s *section) mentionMode() bool     { return s.localMode("mention", false) }

// enableLocalMode turns on / or @ in place, the same key the input page's 快捷模式 switch writes: the whole local_modes object, as that page writes it.
func (s *section) enableLocalMode(key string) {
	m := map[string]any{}
	for k, v := range habits.DefaultLocalModes {
		m[k] = v
	}
	if cur, ok := core.Untracked(s.cx, func() any { return s.st.Get(pathLocalModes) }).(map[string]any); ok {
		for k, v := range cur {
			if v != nil {
				m[k] = v
			}
		}
	}
	m[key] = true
	s.st.Set(pathLocalModes, m)
}

// modes are the table modes for markers and notes.
func (s *section) modes() Modes {
	sc := s.scheme()
	return Modes{QuickPhrase: s.quickPhraseMode(), Command: s.commandMode(), SchemeOpens: sc == "" || SchemeOpensTableModes(sc)}
}

// actedKinds are the kinds the host acts on: only they are marked in use and reported missing.
func (s *section) actedKinds() map[string]bool {
	k := map[string]bool{}
	if s.f.keySound || s.f.touch {
		k[pluginkit.KindSound] = true
	}
	if s.f.music {
		k[pluginkit.KindMusic] = true
	}
	if s.f.triggers {
		k[pluginkit.KindCommandTable] = true
		k[pluginkit.KindPhraseTable] = true
	}
	if s.effectPacksDrawn() {
		k[pluginkit.KindEffect] = true
	}
	if s.f.helpcode {
		k[pluginkit.KindHelpcode] = true
	}
	return k
}

func (s *section) effectPacksDrawn() bool {
	return s.f.typingEffects && s.f.effectStyles && s.f.effectPacks
}

// listed reports whether a catalog was read from a pack store, so a selection it lacks is missing rather than merely unlisted.
func (s *section) listed() bool { return s.f.hasClient && s.catalogState.Get() == catalogLoaded }

// missing are the selections naming packs the catalog lacks.
func (s *section) missing() []Missing {
	if !s.listed() {
		return nil
	}
	return MissingSelections(s.prefs(), s.catalog.Get().Packages, s.actedKinds(), !s.f.touch)
}

// touchKinds are the kinds a touch 插件 page lists.
func (s *section) touchKinds() []string {
	return pluginkit.TouchKinds(pluginkit.TouchFlags{Triggers: s.f.triggers, Helpcode: s.f.helpcode, Wordbooks: s.f.wordbooks, SymbolSets: s.f.symbol})
}

// shownPack reports whether a touch page lists p: kinds the touch keyboard uses, and of the sound packs only key packs. Desktops list everything.
func (s *section) shownPack(p pluginkit.Package) bool {
	if !s.f.touch {
		return true
	}
	return slices.Contains(s.touchKinds(), p.Kind) && (p.Kind != pluginkit.KindSound || SoundUse(p) == "keys")
}

// listedCatalog is the catalog as the list shows it, and the packs a touch page leaves out.
func (s *section) listedCatalog() (pluginkit.Catalog, []pluginkit.Package) {
	c := s.catalog.Get()
	if !s.f.touch {
		return c, nil
	}
	kinds := s.touchKinds()
	var out pluginkit.Catalog
	var unlisted []pluginkit.Package
	for _, p := range c.Packages {
		if s.shownPack(p) {
			out.Packages = append(out.Packages, p)
		} else {
			unlisted = append(unlisted, p)
		}
	}
	for _, i := range c.Issues {
		if slices.Contains(kinds, i.Kind) {
			out.Issues = append(out.Issues, i)
		}
	}
	return out, unlisted
}

// scriptPacks are the script packs, where the host runs them.
func (s *section) scriptPacks() []pluginkit.Package {
	if !s.f.scripts {
		return nil
	}
	var out []pluginkit.Package
	for _, p := range s.catalog.Get().Packages {
		if p.Kind == pluginkit.KindScript {
			out = append(out, p)
		}
	}
	return out
}

func (s *section) running() []string {
	return pluginkit.RunningScripts(s.grants.Get(), s.scriptPacks())
}

// load reads the catalog, the grants and the @ list, as each visit does, so a pack copied in by hand shows on the next one. A catalog already listed stays while it is read again.
func (s *section) load() {
	if !s.f.hasClient {
		return
	}
	if s.catalogState.GetUntracked() != catalogLoaded {
		s.catalogState.Set(catalogLoading)
	}
	var catalog pluginkit.Catalog
	rust.Do(s.cx, func(ctx context.Context) error { return s.call(ctx, map[string]any{"operation": "catalog"}, &catalog) }, func(err error) {
		if err != nil {
			if s.catalogState.GetUntracked() != catalogLoaded {
				s.catalogState.Set(catalogFailed)
			}
			s.failure.Set(pluginkit.ErrorMessage(s.cx, err, locales.CatalogFailed(s.cx)))
			return
		}
		s.catalog.Set(catalog)
		s.catalogState.Set(catalogLoaded)
	})
	if s.f.scripts {
		s.loadGrants(nil)
	}
	if s.f.mentions {
		var list []Mention
		rust.Do(s.cx, func(ctx context.Context) error {
			return s.call(ctx, map[string]any{"operation": "load_mentions"}, &list)
		}, func(err error) {
			if err != nil {
				s.failure.Set(pluginkit.ErrorMessage(s.cx, err, locales.MentionsLoadFailed(s.cx)))
				return
			}
			if list == nil {
				list = []Mention{}
			}
			if !s.mentionsDirty() {
				s.mentions.Set(list)
			}
			s.saved.Set(list)
		})
	}
	if s.f.keySound && s.client.Has(methodStatistics) {
		// 成就音效 counts through the typing statistics; read their switch on every visit. Without an answer it counts as on.
		var n int
		dir := s.paths.PreferencesDirectory
		rust.Do(s.cx, func(ctx context.Context) error { return s.client.Call(ctx, methodStatistics, dir, &n) }, func(err error) {
			if err == nil {
				on := n == 1
				s.statsEnabled.Set(&on)
			}
		})
	}
}

func (s *section) loadGrants(done func()) {
	var g pluginkit.Grants
	rust.Do(s.cx, func(ctx context.Context) error { return s.call(ctx, map[string]any{"operation": "script_grants"}, &g) }, func(err error) {
		if err != nil {
			s.failure.Set(pluginkit.ErrorMessage(s.cx, err, locales.GrantsLoadFailed(s.cx)))
		} else {
			s.grants.Set(&g)
		}
		if done != nil {
			done()
		}
	})
}

// refresh reads the catalog again after an import, a removal or a save that already succeeded, with the grants, which the host changes under the same lock when a script pack comes or goes. A failed read is reported as a failed read.
func (s *section) refresh(ctx context.Context) (pluginkit.Catalog, *pluginkit.Grants, error) {
	var c pluginkit.Catalog
	if err := s.call(ctx, map[string]any{"operation": "catalog"}, &c); err != nil {
		return c, nil, err
	}
	if !s.f.scripts {
		return c, nil, nil
	}
	var g pluginkit.Grants
	if err := s.call(ctx, map[string]any{"operation": "script_grants"}, &g); err != nil {
		return c, nil, err
	}
	return c, &g, nil
}

// refreshed applies what refresh read.
func (s *section) refreshed(c pluginkit.Catalog, g *pluginkit.Grants) {
	s.catalog.Set(c)
	s.catalogState.Set(catalogLoaded)
	if g != nil {
		s.grants.Set(g)
	}
}

// run runs one action at a time: work off the graph goroutine, then done on it; a failure shows the page's error in fallback's words unless done takes it (done returns true).
func (s *section) run(work func(ctx context.Context) error, done func(err error) bool, fallback string) {
	if s.working.GetUntracked() {
		return
	}
	s.working.Set(true)
	s.failure.Set("")
	rust.Do(s.cx, work, func(err error) {
		s.working.Set(false)
		if done != nil && done(err) {
			return
		}
		if err != nil {
			s.failure.Set(pluginkit.ErrorMessage(s.cx, err, fallback))
		}
	})
}

// importPack installs the pack at path, a folder or a .zip, and reads the catalog again; temporary is a phone's copy of the picked file, deleted afterwards.
func (s *section) importPack(path string, temporary bool) {
	var imported pluginkit.Package
	var c pluginkit.Catalog
	var g *pluginkit.Grants
	var refreshErr error
	s.notice.Set("")
	s.run(func(ctx context.Context) error {
		if temporary {
			defer os.Remove(path)
		}
		if err := s.call(ctx, map[string]any{"operation": "import", "source": path}, &imported); err != nil {
			return err
		}
		c, g, refreshErr = s.refresh(ctx)
		return nil
	}, func(err error) bool {
		if err != nil {
			return false
		}
		s.notice.Set(locales.Imported(s.cx, pluginkit.PackKindLabel(s.cx, imported), imported.Name, imported.Version))
		if refreshErr != nil {
			s.failure.Set(pluginkit.ErrorMessage(s.cx, refreshErr, locales.CatalogFailed(s.cx)))
		} else {
			s.refreshed(c, g)
		}
		return true
	}, locales.ImportFailed(s.cx))
}

// pickImport shows the platform's picker for a pack folder or a .zip and installs what was picked. Phones and tablets cannot pick folders, so a touch page takes .zip files only.
func (s *section) pickImport(folder bool) {
	if s.working.GetUntracked() {
		return
	}
	s.failure.Set("")
	if folder {
		s.cx.PickDirectories(core.PickDirectoriesOptions{}, func(dirs []core.Directory, err error) {
			switch {
			case err != nil:
				s.failure.Set(locales.PickFailed(s.cx, err.Error()))
			case len(dirs) == 0:
			case dirs[0].Path == "":
				s.failure.Set(pluginkit.ErrorMessage(s.cx, &rust.Error{Code: "plugin_unsupported_source"}, ""))
			default:
				s.importPack(dirs[0].Path, false)
			}
		})
		return
	}
	s.cx.PickFiles(core.PickFilesOptions{Types: []string{".zip", "application/zip"}}, func(files []core.File, err error) {
		switch {
		case err != nil:
			s.failure.Set(locales.PickFailed(s.cx, err.Error()))
		case len(files) == 0:
		case files[0].Path == "":
			s.failure.Set(pluginkit.ErrorMessage(s.cx, &rust.Error{Code: "plugin_unsupported_source"}, ""))
		default:
			s.importPack(files[0].Path, files[0].Temporary)
		}
	})
}

// removePack asks, then deletes the pack, drops what selected it and goes back to the list.
func (s *section) removePack(p pluginkit.Package) {
	label := pluginkit.PackKindLabel(s.cx, p)
	s.asking.Set(&question{title: locales.RemoveTitle(s.cx, label), message: locales.RemoveMessage(s.cx, p.Name), confirm: locales.Remove(s.cx), danger: true,
		yes: func() {
			var c pluginkit.Catalog
			var g *pluginkit.Grants
			var refreshErr error
			s.run(func(ctx context.Context) error {
				if err := s.call(ctx, map[string]any{"operation": "remove", "kind": p.Kind, "id": p.ID}, nil); err != nil {
					return err
				}
				c, g, refreshErr = s.refresh(ctx)
				return nil
			}, func(err error) bool {
				if err != nil {
					return false
				}
				s.edit(func(pr Prefs) Prefs { return WithoutRemovedPack(pr, p.Kind, p.ID) })
				if refreshErr != nil {
					s.failure.Set(pluginkit.ErrorMessage(s.cx, refreshErr, locales.CatalogFailed(s.cx)))
				} else {
					s.refreshed(c, g)
				}
				s.open(View{Kind: viewList})
				return true
			}, locales.RemoveFailed(s.cx))
		}})
}

// saveAuthored saves the editor's pack and opens its detail; a failure goes back to the editor, which words it in place.
func (s *section) saveAuthored(pack AuthoredPack, replace bool, done func(error)) {
	var saved pluginkit.Package
	var c pluginkit.Catalog
	var g *pluginkit.Grants
	var refreshErr error
	rust.Do(s.cx, func(ctx context.Context) error {
		if err := s.call(ctx, map[string]any{"operation": "authoring_save", "pack": pack, "replace": replace}, &saved); err != nil {
			return err
		}
		c, g, refreshErr = s.refresh(ctx)
		return nil
	}, func(err error) {
		done(err)
		if err != nil {
			return
		}
		s.notice.Set(locales.Saved(s.cx, pluginkit.PackKindLabel(s.cx, saved), saved.Name))
		if refreshErr != nil {
			s.failure.Set(pluginkit.ErrorMessage(s.cx, refreshErr, locales.CatalogFailed(s.cx)))
		} else {
			s.refreshed(c, g)
		}
		v := View{Kind: viewPack, PackKind: saved.Kind, ID: saved.ID}
		s.justSaved.Set(&v)
		s.open(v)
	})
}

// writeGrant writes a script grant; a pack replaced since the page read it (plugin_script_changed) makes the page read the catalog and grants again, so it shows the new content hash, and the error still goes to the caller.
func (s *section) writeGrant(ctx context.Context, p pluginkit.Package, enabled bool, granted []string) (*pluginkit.Grants, *pluginkit.Catalog, error) {
	var g pluginkit.Grants
	if granted == nil {
		granted = []string{}
	}
	err := s.call(ctx, map[string]any{"operation": "set_script_grant", "id": p.ID, "hash": p.ContentHash, "enabled": enabled, "granted": granted}, &g)
	if err == nil {
		return &g, nil, nil
	}
	if pluginkit.Code(err) == "plugin_script_changed" {
		if c, fresh, rerr := s.refresh(ctx); rerr == nil {
			return fresh, &c, err
		}
	}
	return nil, nil, err
}

// grantScript writes the grant dialog's capabilities and enables the plugin; done hears the failure, which the dialog words.
func (s *section) grantScript(p pluginkit.Package, granted []string, done func(error)) {
	var g *pluginkit.Grants
	var c *pluginkit.Catalog
	rust.Do(s.cx, func(ctx context.Context) error {
		var err error
		g, c, err = s.writeGrant(ctx, p, true, granted)
		return err
	}, func(err error) {
		if c != nil {
			s.refreshed(*c, g)
		} else if g != nil {
			s.grants.Set(g)
		}
		done(err)
	})
}

// revokeScript disables the plugin and withdraws every grant.
func (s *section) revokeScript(p pluginkit.Package) {
	var g *pluginkit.Grants
	var c *pluginkit.Catalog
	s.run(func(ctx context.Context) error {
		var err error
		g, c, err = s.writeGrant(ctx, p, false, nil)
		return err
	}, func(error) bool {
		if c != nil {
			s.refreshed(*c, g)
		} else if g != nil {
			s.grants.Set(g)
		}
		return false
	}, locales.RevokeFailed(s.cx))
}

// moveScript swaps a running plugin with its neighbour in the execution order.
func (s *section) moveScript(id string, offset int) {
	order := core.Untracked(s.cx, s.running)
	i := slices.Index(order, id)
	j := i + offset
	if i < 0 || j < 0 || j >= len(order) {
		return
	}
	order = slices.Clone(order)
	order[i], order[j] = order[j], order[i]
	var g pluginkit.Grants
	s.run(func(ctx context.Context) error {
		return s.call(ctx, map[string]any{"operation": "reorder_scripts", "ids": order}, &g)
	}, func(err error) bool {
		if err == nil {
			s.grants.Set(&g)
		}
		return false
	}, locales.ReorderScriptsFailed(s.cx))
}

// setTable enables or disables a command or phrase table.
func (s *section) setTable(kind, id string, enabled bool) {
	s.edit(func(p Prefs) Prefs { return SetTable(p, kind, id, enabled) })
}

// reorder moves a pack in the list's saved order.
func (s *section) reorder(source, target string) {
	packs := core.Untracked(s.cx, func() []pluginkit.Package { return s.catalog.Get().Packages })
	s.edit(func(p Prefs) Prefs {
		next, _ := Reorder(p, packs, source, target)
		return next
	})
}

func (s *section) mentionsDirty() bool {
	return !slices.Equal(s.mentions.GetUntracked(), s.saved.GetUntracked())
}

// saveMentions saves the @ list, each name trimmed as the host compares them.
func (s *section) saveMentions() {
	list := core.Untracked(s.cx, s.mentions.Get)
	if MentionIssue(s.cx, list) != "" {
		return
	}
	trimmed := make([]Mention, len(list))
	for i, m := range list {
		m.Text = strings.TrimSpace(m.Text)
		trimmed[i] = m
	}
	s.run(func(ctx context.Context) error {
		return s.call(ctx, map[string]any{"operation": "save_mentions", "entries": trimmed}, nil)
	}, func(err error) bool {
		if err == nil {
			s.mentions.Set(trimmed)
			s.saved.Set(trimmed)
		}
		return false
	}, locales.MentionsSaveFailed(s.cx))
}

// openWordbook selects a word book in 背单词 and opens it.
func (s *section) openWordbook(book string) {
	params := func(action map[string]any) map[string]any {
		return map[string]any{"host_options": s.env.HostOptions, "directory": s.paths.PreferencesDirectory, "day": time.Now().Format("2006-01-02"), "action": action}
	}
	s.run(func(ctx context.Context) error {
		var st vocabulary.Status
		if err := s.client.Call(ctx, methodVocabulary, params(map[string]any{"operation": "load"}), &st); err != nil {
			return err
		}
		return s.client.Call(ctx, methodVocabulary, params(map[string]any{"operation": "set_settings", "wordbook": book,
			"new_per_day": st.Settings.NewPerDay, "session_limit": st.Settings.SessionLimit}), nil)
	}, func(err error) bool {
		if err != nil {
			s.failure.Set(locales.WordbookFailed(s.cx))
			return true
		}
		shell.Navigate(s.cx, "settings:"+vocabulary.ID)
		return true
	}, locales.WordbookFailed(s.cx))
}

// openPage opens another settings page: the input page (quick modes and the helpcode), 背单词 or the touch keyboard's feedback.
func (s *section) openPage(id string) { shell.Navigate(s.cx, "settings:"+id) }

// open shows a view.
func (s *section) open(v View) {
	s.closeGrant()
	s.view.Set(v)
}

// backToList leaves any view for the list.
func (s *section) backToList() {
	s.justSaved.Set(nil)
	s.open(View{Kind: viewList})
}
