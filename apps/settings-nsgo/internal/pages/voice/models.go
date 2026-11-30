package voice

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"os"
	"strconv"
	"strings"
	"sync"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"

	"msime/settings-nsgo/internal/pages/voice/locales"
	"msime/settings-nsgo/internal/platform"
	"msime/settings-nsgo/internal/rust"
	"msime/settings-nsgo/internal/widgets/packrow"
	"msime/settings-nsgo/internal/widgets/row"
)

// localModel is one entry of voice_local_models (client-providers LocalModelStatus).
type localModel struct {
	ID            string       `json:"id"`
	Title         string       `json:"title"`
	Description   string       `json:"description"`
	Languages     []string     `json:"languages"`
	Streaming     bool         `json:"streaming"`
	Default       bool         `json:"default"`
	DesktopOnly   bool         `json:"desktop_only"`
	Installed     bool         `json:"installed"`
	Path          string       `json:"path"`
	InstalledSize int64        `json:"installed_size"`
	ArchiveSize   int64        `json:"archive_size"`
	Memory        int64        `json:"memory"`
	LicenseSPDX   string       `json:"license_spdx"`
	LicenseSource string       `json:"license_source"`
	LicenseTerms  string       `json:"license_terms"`
	LicenseNotice string       `json:"license_notice"`
	Hotwords      string       `json:"hotwords"`
	ImportFiles   []importFile `json:"import_files"`
}

// importFile is a file to download for an offline install, with where upstream serves it.
type importFile struct {
	Name string `json:"name"`
	URL  string `json:"url"`
	Size int64  `json:"size"`
}

// modelProgress is voice_local_model_install's progress.
type modelProgress struct {
	ID         string `json:"id"`
	Stage      string `json:"stage"`
	Downloaded int64  `json:"downloaded"`
	Total      int64  `json:"total"`
}

// The kinds of work on a model.
const (
	workDownload = "download"
	workImport   = "import"
	workRemove   = "remove"
)

// maxImportFiles is how many files one offline install takes (h:694).
const maxImportFiles = 16

// installRun is an install the core is running, kept for the life of the client so a page shown again follows it (its progress, its cancel, its end) instead of offering to start it again.
type installRun struct {
	job  *rust.Job
	kind string
}

var installs = struct {
	sync.Mutex
	runs map[*rust.Client]map[string]installRun
}{runs: map[*rust.Client]map[string]installRun{}}

func registerInstall(c *rust.Client, id string, run installRun) {
	installs.Lock()
	if installs.runs[c] == nil {
		installs.runs[c] = map[string]installRun{}
	}
	installs.runs[c][id] = run
	installs.Unlock()
	go func() {
		// Takes the result once, so the core's result table lets it go even when no page waits; pages waiting read the kept result.
		_ = run.job.Wait(context.Background(), nil)
		installs.Lock()
		if installs.runs[c][id].job == run.job {
			delete(installs.runs[c], id)
			if len(installs.runs[c]) == 0 {
				delete(installs.runs, c)
			}
		}
		installs.Unlock()
	}()
}

func runningInstalls(c *rust.Client) map[string]installRun {
	installs.Lock()
	defer installs.Unlock()
	out := map[string]installRun{}
	for id, run := range installs.runs[c] {
		out[id] = run
	}
	return out
}

// models is the on-device model store (LocalModelManager) where the core can install models here: the desktop settings host names the directory the Tauri settings installed them in (desktop.voice_model_root). Phones keep their models in the app container, which only the native app knows, so they have no store here. Use only sets asr_model_path, saved at once like every field of the page.
type models struct {
	p        *page
	cx       *core.Scope
	root     *core.Signal[string]
	list     *core.Signal[[]localModel]
	listed   *core.Signal[bool]
	notice   *core.Signal[string]
	work     *core.Signal[map[string]string]
	progress *core.Signal[map[string]modelProgress]
	hotwords *core.Signal[int]
	jobs     map[string]*rust.Job
	// cancels are the installs cancelled before their job.start answered.
	cancels map[string]bool
	loads   int
}

func newModels(cx *core.Scope, p *page) *models {
	if p.mobile || !p.has(MethodModelRoot) || !p.has(MethodLocalModels) || !p.has(MethodModelInstall) {
		return nil
	}
	m := &models{p: p, cx: cx,
		root:     core.NewSignal(cx, ""),
		list:     core.NewSignalFunc[[]localModel](cx, nil, nil),
		listed:   core.NewSignal(cx, false),
		notice:   core.NewSignal(cx, ""),
		work:     core.NewSignalFunc(cx, map[string]string{}, nil),
		progress: core.NewSignalFunc(cx, map[string]modelProgress{}, nil),
		hotwords: core.NewSignal(cx, 0),
		jobs:     map[string]*rust.Job{},
		cancels:  map[string]bool{},
	}
	client := p.client
	var root struct {
		Root string `json:"root"`
	}
	rust.Do(cx, func(ctx context.Context) error {
		return client.Call(ctx, MethodModelRoot, nil, &root)
	}, func(err error) {
		if err != nil {
			m.notice.Set(locales.ModelErrorRoot(cx))
			return
		}
		m.root.Set(root.Root)
		for id, run := range runningInstalls(client) {
			m.follow(id, run)
		}
		m.refresh()
		m.readHotwords()
	})
	return m
}

// refresh reads the list again; an older read's answer is dropped.
func (m *models) refresh() {
	root := m.root.GetUntracked()
	if root == "" {
		return
	}
	m.loads++
	gen := m.loads
	client := m.p.client
	var out struct {
		Models []localModel `json:"models"`
	}
	rust.Do(m.cx, func(ctx context.Context) error {
		return client.Call(ctx, MethodLocalModels, map[string]string{"root": root}, &out)
	}, func(err error) {
		if gen != m.loads {
			return
		}
		if err != nil {
			m.notice.Set(modelError(m.cx, err, false))
			return
		}
		m.list.Set(out.Models)
		m.listed.Set(true)
	})
}

// readHotwords counts the user's dictionary words that on-device recognition sends as hotwords (voice_hotwords), from the HostOptions document the launcher handed over; nothing is shown when the dictionary cannot be read now.
func (m *models) readHotwords() {
	p := m.p
	if !p.has(MethodHotwords) {
		return
	}
	path := p.env.HostOptions
	client := p.client
	var out struct {
		Hotwords []json.RawMessage `json:"hotwords"`
	}
	rust.Do(m.cx, func(ctx context.Context) error {
		options := hostOptions(path, os.ReadFile)
		if options == nil {
			return errors.New("no host options")
		}
		return client.Call(ctx, MethodHotwords, map[string]any{"options": options, "limit": 200}, &out)
	}, func(err error) {
		if err == nil {
			m.hotwords.Set(len(out.Hotwords))
		}
	})
}

func (m *models) setWork(id, kind string) {
	next := map[string]string{}
	for k, v := range m.work.GetUntracked() {
		next[k] = v
	}
	if kind == "" {
		delete(next, id)
	} else {
		next[id] = kind
	}
	m.work.Set(next)
}

func (m *models) setProgress(id string, pr *modelProgress) {
	next := map[string]modelProgress{}
	for k, v := range m.progress.GetUntracked() {
		next[k] = v
	}
	if pr == nil {
		delete(next, id)
	} else {
		next[id] = *pr
	}
	m.progress.Set(next)
}

// modelPath is the chosen model directory.
func (m *models) modelPath() string { return m.p.str("asr_model_path") }

// inUse reports whether model is the chosen one, trailing separators aside (localModelInUse).
func inUse(model localModel, path string) bool {
	norm := func(s string) string { return strings.TrimRight(strings.TrimSpace(s), `\/`) }
	p := norm(path)
	return p != "" && p == norm(model.Path)
}

// visible are the models the page lists: phones leave out the desktop-only ones unless one is in use.
func visible(list []localModel, mobile bool, path string) []localModel {
	var out []localModel
	for _, model := range list {
		if !mobile || !model.DesktopOnly || inUse(model, path) {
			out = append(out, model)
		}
	}
	return out
}

// install downloads model, or with files installs it from the user's own downloads without the network, as a job cancelled through voice_local_model_cancel {id}. The mirror is the saved asr_model_mirror. A first model is what the user installed it for, so it is used at once; a later one waits to be picked.
func (m *models) install(model localModel, files []string) {
	if m.work.GetUntracked()[model.ID] != "" {
		return
	}
	cx := m.cx
	kind := workDownload
	request := map[string]any{"root": m.root.GetUntracked(), "id": model.ID}
	if files != nil {
		kind = workImport
		request["files"] = files
	} else if mirror := strings.TrimSpace(core.Untracked(cx, func() string { return m.p.str("asr_model_mirror") })); mirror != "" {
		request["mirror"] = mirror
	}
	m.notice.Set("")
	m.setWork(model.ID, kind)
	m.setProgress(model.ID, &modelProgress{ID: model.ID, Stage: kind, Total: model.ArchiveSize})
	client := m.p.client
	rust.Do(cx, func(ctx context.Context) error {
		job, err := client.Start(ctx, MethodModelInstall, request)
		if err != nil {
			cx.Post(func() { m.finish(model.ID, model.Title, kind, "", err) })
			return nil
		}
		run := installRun{job: job, kind: kind}
		registerInstall(client, model.ID, run)
		cx.Post(func() { m.follow(model.ID, run) })
		return nil
	}, nil)
}

// follow shows a running install's progress and takes its end.
func (m *models) follow(id string, run installRun) {
	cx := m.cx
	m.jobs[id] = run.job
	if m.cancels[id] {
		delete(m.cancels, id)
		m.cancelJob(run.job)
	}
	m.setWork(id, run.kind)
	var stop func()
	cx.Run(func() {
		progress := run.job.Progress(cx)
		stop = cx.Effect(func() {
			var pr modelProgress
			if raw := progress(); len(raw) > 0 && json.Unmarshal(raw, &pr) == nil && m.jobs[id] == run.job {
				m.setProgress(id, &pr)
			}
		})
	})
	rust.Do(cx, func(ctx context.Context) error {
		var out struct {
			Path string `json:"path"`
		}
		err := run.job.Wait(ctx, &out)
		cx.Post(func() {
			if stop != nil {
				stop()
			}
			if m.jobs[id] != run.job {
				return
			}
			delete(m.jobs, id)
			title := id
			for _, model := range m.list.GetUntracked() {
				if model.ID == id {
					title = model.Title
				}
			}
			m.finish(id, title, run.kind, out.Path, err)
		})
		return nil
	}, nil)
}

// finish ends an install on the page: its notice, the first model used, the list read again.
func (m *models) finish(id, title, kind, path string, err error) {
	cx := m.cx
	delete(m.cancels, id)
	m.setWork(id, "")
	m.setProgress(id, nil)
	imported := kind == workImport
	switch {
	case err == nil:
		if imported {
			m.notice.Set(locales.ModelImported(cx, title))
		} else {
			m.notice.Set(locales.ModelDownloaded(cx, title))
		}
		if path != "" && strings.TrimSpace(core.Untracked(cx, m.modelPath)) == "" {
			m.p.set(map[string]any{"asr_model_path": path})
		}
	case errorCode(err) == "local_model_cancelled":
		if imported {
			m.notice.Set(locales.ModelImportCancelled(cx, title))
		} else {
			m.notice.Set(locales.ModelDownloadCancelled(cx, title))
		}
	default:
		m.notice.Set(modelError(cx, err, imported))
	}
	m.refresh()
}

// cancel stops a running install; the install then ends as cancelled.
func (m *models) cancel(id string) {
	job := m.jobs[id]
	if job == nil {
		// 取消 shows as soon as the install is asked for; a press before job.start answered cancels the job once it is known.
		if w := m.work.GetUntracked()[id]; w == workDownload || w == workImport {
			m.cancels[id] = true
		}
		return
	}
	m.cancelJob(job)
}

func (m *models) cancelJob(job *rust.Job) {
	rust.Do(m.cx, func(ctx context.Context) error {
		_, err := job.Cancel(ctx)
		return err
	}, nil)
}

// importFiles lets the user pick the files they downloaded (any names: the core recognizes them by length and SHA-256) and installs model from them. Closing the picker is no failure.
func (m *models) importFiles(cx *core.Scope, model localModel) {
	if m.work.GetUntracked()[model.ID] != "" {
		return
	}
	m.notice.Set("")
	cx.PickFiles(core.PickFilesOptions{Multiple: true, Limit: maxImportFiles}, func(files []core.File, err error) {
		if err != nil {
			m.notice.Set(locales.ModelImportPickFailed(m.cx, err.Error()))
			return
		}
		if len(files) == 0 {
			return
		}
		var paths []string
		for _, f := range files {
			if f.Path != "" {
				paths = append(paths, f.Path)
			}
		}
		if len(paths) == 0 {
			m.notice.Set(locales.ModelErrorImportUnreadable(m.cx))
			return
		}
		m.install(model, paths)
	})
}

// remove deletes an installed model after the user confirms, clearing asr_model_path when it was the one in use.
func (m *models) remove(cx *core.Scope, model localModel) {
	if m.work.GetUntracked()[model.ID] != "" {
		return
	}
	message := locales.ModelRemoveMessage(cx, model.Title)
	if inUse(model, core.Untracked(cx, m.modelPath)) {
		message = locales.ModelRemoveInUseMessage(cx, model.Title)
	}
	cx.ShowAlert(core.AlertConfig{Title: locales.ModelRemoveTitle(cx), Message: message, Cancelable: true,
		Actions: []core.AlertAction{{Label: locales.Cancel(cx), Role: core.AlertCancel}, {Label: locales.Remove(cx), Role: core.AlertDestructive}}},
		func(index int) {
			if index != 1 {
				return
			}
			m.notice.Set("")
			m.setWork(model.ID, workRemove)
			client := m.p.client
			request := map[string]string{"root": m.root.GetUntracked(), "id": model.ID}
			rust.Do(m.cx, func(ctx context.Context) error {
				return client.Call(ctx, MethodModelRemove, request, nil)
			}, func(err error) {
				m.setWork(model.ID, "")
				if err != nil {
					m.notice.Set(modelError(m.cx, err, false))
				} else if inUse(model, core.Untracked(m.cx, m.modelPath)) {
					m.p.set(map[string]any{"asr_model_path": ""})
				}
				m.refresh()
			})
		})
}

// errorCode is a core error's stable code, without the detail after a colon.
func errorCode(err error) string {
	code := err.Error()
	var re *rust.Error
	if errors.As(err, &re) {
		code = re.Code
	}
	if i := strings.Index(code, ":"); i >= 0 {
		code = code[:i]
	}
	return strings.TrimSpace(code)
}

// modelError is what the user reads for a failed model operation (localModelErrorMessage, localModelImportErrorMessage for an import).
func modelError(cx *core.Scope, err error, imported bool) string {
	code := errorCode(err)
	if imported {
		switch code {
		case "local_model_import_missing":
			return locales.ModelErrorImportMissing(cx)
		case "local_model_import_unreadable":
			return locales.ModelErrorImportUnreadable(cx)
		case "local_model_checksum_mismatch", "local_model_size_mismatch", "local_model_format_mismatch":
			return locales.ModelErrorImportChecksum(cx)
		case "local_model_unsafe_archive", "local_model_missing_file", "local_model_invalid_archive":
			return locales.ModelErrorImportArchive(cx)
		case "local_model_install_running", "busy":
			return locales.ModelErrorImportBusy(cx)
		}
	}
	switch code {
	case "local_model_network":
		return locales.ModelErrorNetwork(cx)
	case "local_model_http_status":
		return locales.ModelErrorHTTP(cx)
	case "local_model_checksum_mismatch", "local_model_size_mismatch", "local_model_format_mismatch":
		return locales.ModelErrorChecksum(cx)
	case "local_model_unsafe_archive", "local_model_missing_file", "local_model_invalid_archive":
		return locales.ModelErrorArchive(cx)
	case "local_model_invalid_mirror":
		return locales.ModelErrorMirror(cx)
	case "local_model_io":
		return locales.ModelErrorIO(cx)
	case "local_model_install_running", "busy":
		return locales.ModelErrorBusy(cx)
	case "local_model_unknown":
		return locales.ModelErrorUnknown(cx)
	case "local_model_invalid_root", "invalid local model root", "unavailable":
		return locales.ModelErrorRoot(cx)
	}
	return locales.ModelErrorOther(cx)
}

// formatBytes writes a size as formatModelBytes does: GB with one decimal, whole MB, at least 1 KB, 未知 for none.
func formatBytes(cx *core.Scope, n int64) string {
	switch {
	case n <= 0:
		return locales.SizeUnknown(cx)
	case n >= 1e9:
		return strconv.FormatFloat(float64(n)/1e9, 'f', 1, 64) + " GB"
	case n >= 1e6:
		return strconv.FormatInt(int64(math.Round(float64(n)/1e6)), 10) + " MB"
	}
	return strconv.FormatInt(max(1, int64(math.Round(float64(n)/1e3))), 10) + " KB"
}

// languageNames name a model's languages (localModelLanguages).
func languageNames(cx *core.Scope, codes []string) string {
	names := make([]string, 0, len(codes))
	for _, c := range codes {
		switch c {
		case "zh":
			c = locales.LangZh(cx)
		case "en":
			c = locales.LangEn(cx)
		case "ja":
			c = locales.LangJa(cx)
		case "ko":
			c = locales.LangKo(cx)
		case "yue":
			c = locales.LangYue(cx)
		}
		names = append(names, c)
	}
	return strings.Join(names, locales.ListSeparator(cx))
}

// stageLabel names an install stage (localModelStageLabel).
func stageLabel(cx *core.Scope, stage string) string {
	switch stage {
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
	return locales.StagePreparing(cx)
}

// fraction is an install's progress in [0, 1] (localModelProgressPercent), -1 while its size is unknown.
func fraction(pr modelProgress, ok bool) float64 {
	if !ok || pr.Total <= 0 {
		return -1
	}
	if pr.Stage == "done" {
		return 1
	}
	return math.Min(1, math.Max(0, math.Floor(float64(pr.Downloaded)/float64(pr.Total)*100)/100))
}

// rows are the store's rows in the 识别服务 group: its heading with what it is doing, then a card per model.
func (m *models) rows(cx *core.Scope) []core.Node {
	head := row.Row{Title: locales.ModelsTitle(cx), Help: []string{locales.ModelsHelp(cx)}, TestID: "models",
		Status: func() string {
			if n := m.notice.Get(); n != "" {
				return n
			}
			if !m.listed.Get() {
				return locales.ModelsLoading(cx)
			}
			if n := m.hotwords.Get(); n > 0 {
				return locales.ModelsHotwords(cx, strconv.Itoa(n))
			}
			return ""
		}}
	list := core.Dynamic(func(cx *core.Scope) core.Node {
		list := visible(m.list.Get(), m.p.mobile, core.Untracked(cx, m.modelPath))
		cards := make([]core.Node, 0, len(list))
		for _, model := range list {
			cards = append(cards, m.card(cx, model))
		}
		return core.View{TestID: "models-list", Children: cards}
	})
	return []core.Node{head, list}
}

// card is one model: packrow carries its state, download, cancel and removal, with what it is behind its "?"; under it 使用 or 从文件导入, the license source and the files of an offline install.
func (m *models) card(cx *core.Scope, model localModel) core.Node {
	id := "model-" + model.ID
	work := func() string { return m.work.Get()[model.ID] }
	help := []string{model.Description, locales.ModelLicense(cx, model.LicenseSPDX, model.LicenseNotice)}
	if model.LicenseTerms != "" {
		help = append(help, locales.ModelLicenseTerms(cx, model.LicenseTerms))
	}
	importable := !model.Installed && len(model.ImportFiles) > 0
	if importable {
		help = append(help, locales.ModelImportHelp(cx))
	}
	meta := func() string {
		var parts []string
		if inUse(model, m.modelPath()) {
			parts = append(parts, locales.ModelInUse(cx))
		}
		if model.Default {
			parts = append(parts, locales.ModelRecommended(cx))
		}
		if model.Streaming {
			parts = append(parts, locales.ModelStreaming(cx))
		}
		if w := work(); w == workDownload || w == workImport {
			pr, ok := m.progress.Get()[model.ID]
			if ok {
				parts = append(parts, stageLabel(cx, pr.Stage))
			}
		}
		parts = append(parts, locales.ModelMeta(cx, languageNames(cx, model.Languages), formatBytes(cx, model.ArchiveSize),
			formatBytes(cx, model.InstalledSize), formatBytes(cx, model.Memory)))
		return strings.Join(parts, " · ")
	}
	state := func() packrow.State {
		w := work()
		st := packrow.State{Installed: model.Installed}
		if w != "" {
			st.Busy = true
			st.Progress = -1
			if w != workRemove {
				pr, ok := m.progress.Get()[model.ID]
				st.Progress = fraction(pr, ok)
			}
		}
		return st
	}
	pack := packrow.Row{Title: model.Title, Help: help, Meta: meta, State: state, TestID: id, Disabled: m.p.busy,
		OnInstall: func() { m.install(model, nil) },
		OnRemove:  func() { m.remove(cx, model) },
		OnCancel: func() {
			if w := core.Untracked(cx, work); w == workDownload || w == workImport {
				m.cancel(model.ID)
			}
		}}
	extra := core.Dynamic(func(cx *core.Scope) core.Node {
		var nodes []core.Node
		busy := work() != ""
		switch {
		case busy:
		case model.Installed:
			used := inUse(model, m.modelPath())
			label := locales.Use(cx)
			if used {
				label = locales.InUse(cx)
			}
			nodes = append(nodes, ui.Button{Text: label, Variant: ui.ButtonPrimary, Size: ui.SizeSmall, TestID: id + "-use",
				Disabled: func() bool { return used || m.p.busy() },
				OnPress:  func() { m.p.set(map[string]any{"asr_model_path": model.Path}) }})
		default:
			nodes = append(nodes, ui.Button{Text: locales.ImportFromFiles(cx), Variant: ui.ButtonSecondary, Size: ui.SizeSmall, TestID: id + "-import",
				Disabled: m.p.busy, OnPress: func() { m.importFiles(cx, model) }})
		}
		if m.p.shell != nil && m.p.shell.Can(platform.CanOpenURL) {
			if model.LicenseSource != "" {
				src := model.LicenseSource
				nodes = append(nodes, ui.Link{Text: locales.LicenseSource(cx), Label: locales.LicenseSourceOf(cx, model.Title), TestID: id + "-license",
					OnPress: func() { m.p.openURL(src, func(r string) { m.notice.Set(locales.OpenFailed(cx, r)) }) }})
			}
			if importable && !busy {
				for i, f := range model.ImportFiles {
					url := f.URL
					nodes = append(nodes, ui.Link{Text: locales.ImportFile(cx, f.Name, formatBytes(cx, f.Size)), TestID: id + "-file-" + strconv.Itoa(i),
						OnPress: func() { m.p.openURL(url, func(r string) { m.notice.Set(locales.OpenFailed(cx, r)) }) }})
				}
			}
		}
		return core.View{Style: core.Style{Direction: core.Row, AlignItems: core.AlignCenter, Gap: 10, Wrap: core.Wrap, Padding: core.Edges{Left: 12, Right: 12, Bottom: 8}},
			Children: nodes}
	})
	return core.View{TestID: id + "-card", Children: []core.Node{pack, extra}}
}

// runtimePack is the macOS voice runtime, a resource pack only a release that left it out lists (voice-runtime-macos): choosing local recognition, or a model under it, downloads it, and its row shows while it is listed and not installed, or busy, or failed. A failed download waits for the user's retry.
type runtimePack struct {
	p        *page
	cx       *core.Scope
	status   *core.Signal[string]
	size     *core.Signal[int64]
	listed   *core.Signal[bool]
	running  *core.Signal[bool]
	progress *core.Signal[float64]
	problem  *core.Signal[string]
	pending  bool
	job      *rust.Job
	// cancelled is a cancel pressed before job.start answered.
	cancelled bool
}

// The resource pack methods the runtime row uses (dispatch/ext/input.rs and msime_client.h).
const (
	runtimePackID         = "voice-runtime-macos"
	methodResourcePacks   = "input.resource_packs"
	methodResourceInstall = "resource_pack_install"
)

func newRuntimePack(cx *core.Scope, p *page) *runtimePack {
	if !p.macos || !p.has(methodResourcePacks) || !p.has(methodResourceInstall) {
		return nil
	}
	r := &runtimePack{p: p, cx: cx, status: core.NewSignal(cx, ""), size: core.NewSignal(cx, int64(0)), listed: core.NewSignal(cx, false),
		running: core.NewSignal(cx, false), progress: core.NewSignal(cx, -1.0), problem: core.NewSignal(cx, "")}
	r.refresh()
	return r
}

func (r *runtimePack) refresh() {
	p := r.p
	params := map[string]any{"state_root": p.dir}
	var ed struct {
		ID string `json:"id"`
	}
	if raw, ok := p.caps.Host["edition"]; ok && json.Unmarshal(raw, &ed) == nil && ed.ID != "" {
		params["edition"] = ed.ID
	}
	if p.env.HostOptions != "" {
		params["host_options_path"] = p.env.HostOptions
	}
	client := p.client
	var list []struct {
		ID    string `json:"id"`
		State string `json:"state"`
		Size  int64  `json:"size"`
	}
	rust.Do(r.cx, func(ctx context.Context) error {
		return client.Call(ctx, methodResourcePacks, params, &list)
	}, func(err error) {
		if err != nil {
			return
		}
		r.status.Set("")
		for _, s := range list {
			if s.ID == runtimePackID {
				r.status.Set(s.State)
				r.size.Set(s.Size)
			}
		}
		r.listed.Set(true)
		if r.pending {
			r.pending = false
			r.ensure()
		}
	})
}

// ensure downloads the runtime when it is listed and neither installed nor downloading; before the list came it remembers the request.
func (r *runtimePack) ensure() {
	if !r.listed.GetUntracked() {
		r.pending = true
		return
	}
	if s := r.status.GetUntracked(); s == "" || s == "installed" || r.running.GetUntracked() {
		return
	}
	r.install()
}

// install downloads the runtime with the saved download mirror, as the desktop hosts install packs.
func (r *runtimePack) install() {
	if r.running.GetUntracked() {
		return
	}
	cx := r.cx
	request := map[string]any{"state_root": r.p.dir, "pack": runtimePackID}
	if mirror := strings.TrimSpace(core.Untracked(cx, func() string { return r.p.str("asr_model_mirror") })); mirror != "" {
		request["sources"] = []string{mirror}
	}
	if channel := core.Untracked(cx, func() string {
		v, _ := r.p.st.Get("update_channel").(string)
		return v
	}); channel != "" {
		request["channel"] = channel
	}
	r.problem.Set("")
	r.running.Set(true)
	r.progress.Set(-1)
	client := r.p.client
	rust.Do(cx, func(ctx context.Context) error {
		job, err := client.Start(ctx, methodResourceInstall, request)
		if err == nil {
			cx.Post(func() {
				r.job = job
				if r.cancelled {
					r.cancelled = false
					r.cancelJob(job)
				}
				cx.Run(func() {
					follow := job.Progress(cx)
					cx.Effect(func() {
						var pr struct {
							Done  int64 `json:"done"`
							Total int64 `json:"total"`
						}
						if raw := follow(); len(raw) > 0 && json.Unmarshal(raw, &pr) == nil && pr.Total > 0 {
							r.progress.Set(math.Min(1, float64(pr.Done)/float64(pr.Total)))
						}
					})
				})
			})
			err = job.Wait(ctx, nil)
		}
		cx.Post(func() {
			r.job = nil
			r.cancelled = false
			r.running.Set(false)
			if err != nil && errorCode(err) != "local_model_cancelled" && errorCode(err) != "resource_pack_busy" && errorCode(err) != "busy" {
				r.problem.Set(modelError(cx, err, false))
			}
			r.refresh()
		})
		return nil
	}, nil)
}

func (r *runtimePack) cancel() {
	job := r.job
	if job == nil {
		// 取消 shows as soon as the install is asked for; a press before job.start answered cancels the job once it is known.
		if r.running.GetUntracked() {
			r.cancelled = true
		}
		return
	}
	r.cancelJob(job)
}

func (r *runtimePack) cancelJob(job *rust.Job) {
	rust.Do(r.cx, func(ctx context.Context) error {
		_, err := job.Cancel(ctx)
		return err
	}, nil)
}

// row is the runtime's download row.
func (r *runtimePack) row(cx *core.Scope) core.Node {
	return core.Show{
		When: func() bool {
			s := r.status.Get()
			return s != "" && (s != "installed" || r.running.Get() || r.problem.Get() != "")
		},
		Then: func(cx *core.Scope) core.Node {
			return packrow.Row{Title: locales.RuntimeTitle(cx), Help: []string{locales.RuntimeHelp(cx)}, TestID: "voice-runtime",
				Meta: func() string {
					if r.status.Get() == "installed" {
						return ""
					}
					return formatBytes(cx, r.size.Get())
				},
				State: func() packrow.State {
					return packrow.State{Installed: r.status.Get() == "installed", Update: r.status.Get() == "outdated",
						Busy: r.running.Get(), Progress: r.progress.Get(), Problem: r.problem.Get()}
				},
				OnInstall: r.install, OnUpdate: r.install, OnCancel: r.cancel, Disabled: r.p.busy}
		},
	}
}
