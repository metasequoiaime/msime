package scheme

import (
	"context"
	"encoding/json"
	"errors"
	"maps"
	"strings"

	"github.com/nsgo-dev/nsgo/core"

	"msime/settings-nsgo/internal/pages/input/scheme/locales"
	"msime/settings-nsgo/internal/prefs"
	"msime/settings-nsgo/internal/rust"
	"msime/settings-nsgo/internal/widgets/packrow"
	"msime/settings-nsgo/internal/widgets/textrow"
)

// Resource pack ids, client-providers' ResourcePack::id.
const (
	PackJapanese             = "japanese"
	PackLanguageDictionaries = "language-dictionaries"
	PackHandwriting          = "handwriting"
	PackSettledModel         = "settled-model"
	PackGrammarWanxiang      = "grammar-model-wanxiang"
	PackGrammarBaguwen       = "grammar-model-baguwen"
	PackGrammarBaguwenSmall  = "grammar-model-baguwen-compact"
	PackGrammarBaishuang     = "grammar-model-baishuang"
	PackWubi                 = "wubi"
	PackVoiceRuntimeMacos    = "voice-runtime-macos"
	PackPronunciations       = "pronunciations"
	PackTargetPronunciations = "target-pronunciations"
)

// The Rust methods behind the packs.
const (
	methodPackList    = "input.resource_packs"
	methodPackInstall = "resource_pack_install"
	methodPackRemove  = "resource_pack_remove"
	methodGrammar     = "resource_pack_check_grammar_updates"
)

// PackStatus is one pack this install offers (client-providers' ResourcePackStatus). State is missing, installed or outdated: outdated files no longer match the lock file and the input method stops using them.
type PackStatus struct {
	ID      string   `json:"id"`
	State   string   `json:"state"`
	Size    float64  `json:"size"`
	Schemes []string `json:"schemes"`
}

// GrammarUpdate is an optional newer grammar model resource_pack_check_grammar_updates found.
type GrammarUpdate struct {
	Pack         string  `json:"pack"`
	SourceCommit string  `json:"source_commit"`
	Size         float64 `json:"size"`
}

// packProgress is resource_pack_install's job.progress: {phase, done, total}.
type packProgress struct {
	Phase string  `json:"phase"`
	Done  float64 `json:"done"`
	Total float64 `json:"total"`
}

// Packs is the desktop's on-demand resource packs for one page: the list this install offers (input.resource_packs), downloads as resource_pack_install jobs with their progress, cancellation through job.cancel (resource_pack_cancel), removal, and the grammar model update check. Downloads use the saved update channel and download mirror (voice_input.asr_model_mirror), as the Tauri settings did. Its methods run on the graph goroutine.
type Packs struct {
	cx      *core.Scope
	client  *rust.Client
	store   *prefs.Store
	root    string
	edition string
	options string

	loaded   *core.Signal[bool]
	statuses *core.Signal[[]PackStatus]
	// progress holds the running downloads' progress getters; a download is running while its id is here.
	progress *core.Signal[map[string]func() json.RawMessage]
	errs     *core.Signal[map[string]string]
	removing *core.Signal[map[string]bool]

	jobs    map[string]*rust.Job
	pending map[string]bool // ensures asked before the list arrived
	// cancels holds the downloads cancelled before their job.start answered; the job is cancelled as soon as it is known.
	cancels map[string]bool
	lists   uint64
}

// NewPacks follows the packs of the install whose preferences live in stateRoot, for the edition id the host reports ("" for full) and the HostOptions document at hostOptions ("" when there is none). Without the input.resource_packs method (phones) it lists nothing.
func NewPacks(cx *core.Scope, client *rust.Client, store *prefs.Store, stateRoot, edition, hostOptions string) *Packs {
	p := &Packs{cx: cx, client: client, store: store, root: stateRoot, edition: edition, options: hostOptions,
		loaded:   core.NewSignal(cx, false),
		statuses: anySignal[[]PackStatus](cx, nil),
		progress: anySignal(cx, map[string]func() json.RawMessage{}),
		errs:     anySignal(cx, map[string]string{}),
		removing: anySignal(cx, map[string]bool{}),
		jobs:     map[string]*rust.Job{},
		pending:  map[string]bool{},
		cancels:  map[string]bool{},
	}
	if p.Available() {
		p.Refresh()
	}
	return p
}

// Available reports whether this host lists packs.
func (p *Packs) Available() bool {
	return p.client != nil && p.client.Has(methodPackList) && p.root != ""
}

// Status is pack id's status, tracked; false while the list is not read or the install does not offer it.
func (p *Packs) Status(id string) (PackStatus, bool) {
	for _, s := range p.statuses.Get() {
		if s.ID == id {
			return s, true
		}
	}
	return PackStatus{}, false
}

// Running reports whether a download of id runs, tracked.
func (p *Packs) Running(id string) bool {
	_, ok := p.progress.Get()[id]
	return ok
}

// Err is why the last action on id failed, tracked; "" when it did not.
func (p *Packs) Err(id string) string { return p.errs.Get()[id] }

func (p *Packs) listParams() map[string]any {
	params := map[string]any{"state_root": p.root}
	if p.edition != "" {
		params["edition"] = p.edition
	}
	if p.options != "" {
		params["host_options_path"] = p.options
	}
	return params
}

// Refresh reads the list again. A list that cannot be read keeps the page without download rows; the input method degrades as it does without the resources.
func (p *Packs) Refresh() {
	if !p.Available() {
		return
	}
	p.lists++
	gen := p.lists
	params := p.listParams()
	var list []PackStatus
	rust.Do(p.cx, func(ctx context.Context) error {
		return p.client.Call(ctx, methodPackList, params, &list)
	}, func(err error) {
		if gen != p.lists || err != nil {
			return
		}
		p.statuses.Set(list)
		p.loaded.Set(true)
		pending := p.pending
		p.pending = map[string]bool{}
		for id := range pending {
			p.Ensure(id)
		}
	})
}

// Ensure downloads id when it is offered, not installed and not downloading. Asked before the list arrived, it waits for the list and decides then.
func (p *Packs) Ensure(id string) {
	if !p.Available() || id == "" {
		return
	}
	if !p.loaded.GetUntracked() {
		p.pending[id] = true
		return
	}
	var status PackStatus
	found := false
	for _, s := range p.statuses.GetUntracked() {
		if s.ID == id {
			status, found = s, true
		}
	}
	if !found || status.State == "installed" {
		return
	}
	p.Install(id)
}

func (p *Packs) setErr(id, message string) {
	next := maps.Clone(p.errs.GetUntracked())
	if message == "" {
		delete(next, id)
	} else {
		next[id] = message
	}
	p.errs.Set(next)
}

func (p *Packs) setProgress(id string, get func() json.RawMessage) {
	next := maps.Clone(p.progress.GetUntracked())
	if get == nil {
		delete(next, id)
	} else {
		next[id] = get
	}
	p.progress.Set(next)
}

func (p *Packs) installParams(id string) map[string]any {
	params := map[string]any{"state_root": p.root, "pack": id}
	if p.store != nil {
		if channel, ok := p.store.Get("update_channel").(string); ok && channel != "" {
			params["channel"] = channel
		}
		if mirror, ok := p.store.Get("voice_input.asr_model_mirror").(string); ok && strings.TrimSpace(mirror) != "" {
			params["sources"] = []string{strings.TrimSpace(mirror)}
		}
	}
	return params
}

// Install downloads id as a job; its progress shows until it ends, then the list is read again.
func (p *Packs) Install(id string) {
	if !p.Available() || p.Running(id) {
		return
	}
	size := 0.0
	if s, ok := p.Status(id); ok {
		size = s.Size
	}
	initial, _ := json.Marshal(packProgress{Phase: "download", Total: size})
	p.setErr(id, "")
	p.setProgress(id, func() json.RawMessage { return initial })
	params := p.installParams(id)
	var ctx context.Context
	p.cx.Run(func() { ctx = p.cx.Context() })
	go func() {
		job, err := p.client.Start(ctx, methodPackInstall, params)
		if err == nil {
			p.cx.Post(func() {
				p.jobs[id] = job
				if p.cancels[id] {
					delete(p.cancels, id)
					p.cancel(job)
				}
				var get func() json.RawMessage
				p.cx.Run(func() { get = job.Progress(p.cx) })
				p.setProgress(id, func() json.RawMessage {
					if raw := get(); len(raw) > 0 {
						return raw
					}
					return initial
				})
			})
			err = job.Wait(ctx, nil)
		}
		p.cx.Post(func() {
			delete(p.jobs, id)
			delete(p.cancels, id)
			p.setProgress(id, nil)
			if err != nil && !errors.Is(err, context.Canceled) {
				p.setErr(id, packErrorMessage(p.cx, err))
			}
			p.Refresh()
		})
	}()
}

// Cancel stops id's download; the job then ends with local_model_cancelled, which is no failure. The cancel button shows as soon as the download is asked for, so a press before job.start answered is kept until the job is known.
func (p *Packs) Cancel(id string) {
	job := p.jobs[id]
	if job == nil {
		if core.Untracked(p.cx, func() bool { return p.Running(id) }) {
			p.cancels[id] = true
		}
		return
	}
	p.cancel(job)
}

func (p *Packs) cancel(job *rust.Job) {
	rust.Do(p.cx, func(ctx context.Context) error {
		_, err := job.Cancel(ctx)
		return err
	}, nil)
}

// Remove deletes the installed id and reads the list again.
func (p *Packs) Remove(id string) {
	if !p.Available() || p.Running(id) || p.removing.GetUntracked()[id] {
		return
	}
	busy := maps.Clone(p.removing.GetUntracked())
	busy[id] = true
	p.removing.Set(busy)
	p.setErr(id, "")
	params := map[string]any{"state_root": p.root, "pack": id}
	rust.Do(p.cx, func(ctx context.Context) error {
		return p.client.Call(ctx, methodPackRemove, params, nil)
	}, func(err error) {
		done := maps.Clone(p.removing.GetUntracked())
		delete(done, id)
		p.removing.Set(done)
		if err != nil {
			p.setErr(id, packErrorMessage(p.cx, err))
		}
		p.Refresh()
	})
}

// CheckGrammarUpdates asks the official grammar model catalog, as a job, which installed models have a newer version, without downloading or replacing anything, and calls done with the answer on the graph goroutine. Call it on the graph goroutine. A failure is the caller's to show; it never affects the models in use.
func (p *Packs) CheckGrammarUpdates(done func([]GrammarUpdate, error)) {
	params := map[string]any{"state_root": p.root}
	if p.store != nil {
		if channel, ok := p.store.Get("update_channel").(string); ok && channel != "" {
			params["channel"] = channel
		}
	}
	var updates []GrammarUpdate
	rust.Do(p.cx, func(ctx context.Context) error {
		job, err := p.client.Start(ctx, methodGrammar, params)
		if err != nil {
			return err
		}
		return job.Wait(ctx, &updates)
	}, func(err error) {
		if err != nil {
			updates = nil
		}
		done(updates, err)
	})
}

// packErrorMessage says why a pack action failed (the voice model page's localModelErrorMessage over host-api's codes); "" for a cancelled download.
func packErrorMessage(cx *core.Scope, err error) string {
	var re *rust.Error
	if !errors.As(err, &re) {
		return locales.ErrorRetry(cx)
	}
	code, _, _ := strings.Cut(re.Code, ":")
	switch strings.TrimSpace(code) {
	case "local_model_cancelled":
		return ""
	case "local_model_network":
		return locales.ErrorNetwork(cx)
	case "local_model_http_status":
		return locales.ErrorHttpStatus(cx)
	case "local_model_checksum_mismatch", "local_model_size_mismatch", "local_model_format_mismatch":
		return locales.ErrorChecksum(cx)
	case "local_model_invalid_archive", "local_model_unsafe_archive", "local_model_missing_file":
		return locales.ErrorArchive(cx)
	case "local_model_invalid_mirror":
		return locales.ErrorMirror(cx)
	case "local_model_io":
		return locales.ErrorIO(cx)
	case "resource_pack_busy", "busy":
		return locales.ErrorBusy(cx)
	case "resource_pack_unknown", "local_model_unknown":
		return locales.ErrorUnknownPack(cx)
	case "local_model_invalid_root", "invalid state root", "unavailable":
		return locales.ErrorRoot(cx)
	}
	return locales.ErrorRetry(cx)
}

// packTitle is pack id's name.
func packTitle(cx *core.Scope, id string) string {
	switch id {
	case PackJapanese:
		return locales.PackJapanese(cx)
	case PackLanguageDictionaries:
		return locales.PackLanguageDictionaries(cx)
	case PackHandwriting:
		return locales.PackHandwriting(cx)
	case PackSettledModel:
		return locales.PackSettledModel(cx)
	case PackGrammarWanxiang:
		return locales.PackGrammarWanxiang(cx)
	case PackGrammarBaguwen:
		return locales.PackGrammarBaguwen(cx)
	case PackGrammarBaguwenSmall:
		return locales.PackGrammarBaguwenCompact(cx)
	case PackGrammarBaishuang:
		return locales.PackGrammarBaishuang(cx)
	case PackWubi:
		return locales.PackWubi(cx)
	case PackVoiceRuntimeMacos:
		return locales.PackVoiceRuntimeMacos(cx)
	case PackPronunciations:
		return locales.PackPronunciations(cx)
	case PackTargetPronunciations:
		return locales.PackTargetPronunciations(cx)
	}
	return id
}

func stageLabel(cx *core.Scope, phase string) string {
	switch phase {
	case "download":
		return locales.StageDownload(cx)
	case "import":
		return locales.StageImport(cx)
	case "verify":
		return locales.StageVerify(cx)
	case "extract":
		return locales.StageExtract(cx)
	case "done":
		return locales.StageDone(cx)
	}
	return locales.StagePrepare(cx)
}

// PackRow is one offered pack: its size, its download with progress and cancel, retry with the download mirror after a failure, and removal once installed. It shows nothing while the pack is not offered here. Note, when set, says what needs the pack and joins the "?".
type PackRow struct {
	Packs  *Packs
	ID     string
	Note   string
	TestID string
}

// Render implements core.Node.
func (r PackRow) Render(cx *core.Scope) core.Node {
	p := r.Packs
	return core.Show{When: func() bool { _, ok := p.Status(r.ID); return ok }, Then: func(cx *core.Scope) core.Node {
		help := []string{locales.PackHelp(cx)}
		if r.Note != "" {
			help = append(help, r.Note)
		}
		state := func() packrow.State {
			s, _ := p.Status(r.ID)
			st := packrow.State{Installed: s.State == "installed" || s.State == "outdated", Update: s.State == "outdated",
				Problem: p.Err(r.ID), Progress: -1}
			if get, ok := p.progress.Get()[r.ID]; ok {
				st.Busy = true
				var pr packProgress
				if json.Unmarshal(get(), &pr) == nil && pr.Total > 0 {
					st.Progress = min(max(pr.Done/pr.Total, 0), 1)
					if pr.Phase == "done" {
						st.Progress = 1
					}
				}
			}
			if p.removing.Get()[r.ID] {
				st.Busy = true
			}
			return st
		}
		meta := func() string {
			if get, ok := p.progress.Get()[r.ID]; ok {
				var pr packProgress
				_ = json.Unmarshal(get(), &pr)
				return stageLabel(cx, pr.Phase)
			}
			s, _ := p.Status(r.ID)
			size := formatBytes(s.Size)
			if size == "" {
				size = locales.PackSizeUnknown(cx)
			}
			return locales.PackSize(cx, size)
		}
		title := packTitle(cx, r.ID)
		nodes := []core.Node{packrow.Row{Title: title, Help: help, Meta: meta, State: state, TestID: r.TestID,
			OnInstall: func() { p.Install(r.ID) },
			OnUpdate:  func() { p.Install(r.ID) },
			OnCancel:  func() { p.Cancel(r.ID) },
			OnRemove: func() {
				cx.ShowAlert(core.AlertConfig{Title: locales.PackRemoveTitle(cx, title), Message: locales.PackRemoveMessage(cx),
					Actions: []core.AlertAction{{Label: locales.Cancel(cx), Role: core.AlertCancel},
						{Label: locales.PackRemoveConfirm(cx), Role: core.AlertDestructive}}},
					func(i int) {
						if i == 1 {
							p.Remove(r.ID)
						}
					})
			},
		}}
		if p.store != nil {
			nodes = append(nodes, core.Show{When: func() bool { return p.Err(r.ID) != "" && !p.Running(r.ID) }, Then: func(*core.Scope) core.Node {
				return mirrorRow(cx, p.store, testID(r.TestID, "mirror"))
			}})
		}
		return core.View{Children: nodes}
	}}
}

// mirrorRow edits the download mirror a failed download can retry through (voice_input.asr_model_mirror, shared with the local voice models).
func mirrorRow(cx *core.Scope, st *prefs.Store, id string) core.Node {
	return textrow.Row{Title: locales.Mirror(cx), Help: []string{locales.MirrorHelp(cx)}, Placeholder: locales.MirrorPlaceholder(cx),
		Value: prefs.String(st, "voice_input.asr_model_mirror", ""),
		Validate: func(s string) string {
			if validModelMirror(strings.TrimSpace(s)) {
				return ""
			}
			return locales.MirrorInvalid(cx)
		},
		OnCommit: func(s string) { st.Set("voice_input.asr_model_mirror", strings.TrimSpace(s)) },
		TestID:   id,
	}
}

func testID(base, part string) string {
	if base == "" {
		return ""
	}
	return base + "-" + part
}
