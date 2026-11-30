package expression

import (
	"context"
	"encoding/json"
	"errors"
	"math"
	"strconv"
	"strings"

	"github.com/nsgo-dev/nsgo/core"

	"msime/settings-nsgo/internal/pages/expression/locales"
	"msime/settings-nsgo/internal/rust"
	"msime/settings-nsgo/internal/widgets/packrow"
)

// The resource pack methods: input.resource_packs lists the packs this install offers (dispatch/ext/input.rs), the resource_pack_* exports install, remove and cancel them. Installs run as jobs, cancelled through resource_pack_cancel.
const (
	MethodResourcePacks       = "input.resource_packs"
	MethodResourcePackInstall = "resource_pack_install"
	MethodResourcePackRemove  = "resource_pack_remove"
)

// packStatus is one entry of resource_packs.
type packStatus struct {
	ID    string `json:"id"`
	State string `json:"state"`
	Size  int64  `json:"size"`
}

// packProgress is resource_pack_install's progress, as the dispatcher normalizes it.
type packProgress struct {
	Phase string `json:"phase"`
	Done  int64  `json:"done"`
	Total int64  `json:"total"`
}

// packs reads and installs this page's resource packs (the Linux reading tables, the offline translation model) in the preferences directory, the state root host-api looks for them in. Every operation runs on the page's scope, which outlives the rows that start them. A failure stays until the user retries.
type packs struct {
	cx       *core.Scope
	p        *page
	root     string
	statuses *core.Signal[[]packStatus]
	running  *core.Signal[map[string]bool]
	jobs     map[string]*rust.Job
	// cancels are the installs cancelled before their job.start answered.
	cancels  map[string]bool
	progress *core.Signal[map[string]packProgress]
	errs     *core.Signal[map[string]string]
	loads    int
}

// newPacks starts reading the list; nil where the core offers no resource packs (phones).
func newPacks(cx *core.Scope, p *page) *packs {
	if p.client == nil || p.mobile || p.st == nil || !p.client.Has(MethodResourcePacks) || !p.client.Has(MethodResourcePackInstall) {
		return nil
	}
	k := &packs{cx: cx, p: p, root: p.st.Directory(), statuses: core.NewSignalFunc[[]packStatus](cx, nil, nil),
		running: core.NewSignalFunc(cx, map[string]bool{}, nil), jobs: map[string]*rust.Job{}, cancels: map[string]bool{},
		progress: core.NewSignalFunc(cx, map[string]packProgress{}, nil), errs: core.NewSignalFunc(cx, map[string]string{}, nil)}
	k.refresh()
	return k
}

// refresh reads the list again; an older read's answer is dropped.
func (k *packs) refresh() {
	k.loads++
	gen := k.loads
	params := map[string]any{"state_root": k.root}
	// The running edition narrows the list to what it offers, as the input page's packs send it.
	if raw, ok := k.p.caps.Host["edition"]; ok {
		var e struct {
			ID string `json:"id"`
		}
		if json.Unmarshal(raw, &e) == nil && e.ID != "" {
			params["edition"] = e.ID
		}
	}
	if k.p.env.HostOptions != "" {
		params["host_options_path"] = k.p.env.HostOptions
	}
	var list []packStatus
	client := k.p.client
	rust.Do(k.cx, func(ctx context.Context) error {
		return client.Call(ctx, MethodResourcePacks, params, &list)
	}, func(err error) {
		if gen == k.loads && err == nil {
			k.statuses.Set(list)
		}
	})
}

// status is pack id's entry, tracked; ok is false while it is not listed.
func (k *packs) status(id string) (packStatus, bool) {
	for _, s := range k.statuses.Get() {
		if s.ID == id {
			return s, true
		}
	}
	return packStatus{}, false
}

// installed reports whether pack id is installed, tracked.
func (k *packs) installed(id string) bool {
	s, ok := k.status(id)
	return ok && s.State == "installed"
}

func (k *packs) busy(id string) bool { return k.running.Get()[id] }

// install downloads, verifies and publishes id, or imports it from files, with the saved download mirror (voice_input.asr_model_mirror) and update channel, as the desktop hosts install it.
func (k *packs) install(id string, files []string) {
	if k.running.GetUntracked()[id] {
		return
	}
	cx := k.cx
	request := map[string]any{"state_root": k.root, "pack": id}
	if len(files) > 0 {
		request["files"] = files
	}
	if mirror, _ := core.Untracked(cx, func() any { return k.p.st.Get("voice_input.asr_model_mirror") }).(string); strings.TrimSpace(mirror) != "" {
		request["sources"] = []string{strings.TrimSpace(mirror)}
	}
	if channel, _ := core.Untracked(cx, func() any { return k.p.st.Get("update_channel") }).(string); channel != "" {
		request["channel"] = channel
	}
	k.setErr(id, "")
	s := core.Untracked(cx, func() packStatus { s, _ := k.status(id); return s })
	size := s.Size
	k.setProgress(id, &packProgress{Phase: "download", Total: size})
	k.setRunning(id, true)
	client := k.p.client
	var stop func()
	rust.Do(cx, func(ctx context.Context) error {
		job, err := client.Start(ctx, MethodResourcePackInstall, request)
		if err == nil {
			cx.Post(func() {
				k.jobs[id] = job
				if k.cancels[id] {
					delete(k.cancels, id)
					k.cancelJob(job)
				}
				cx.Run(func() {
					follow := job.Progress(cx)
					stop = cx.Effect(func() {
						var pr packProgress
						if raw := follow(); len(raw) > 0 && json.Unmarshal(raw, &pr) == nil && k.jobs[id] == job {
							k.setProgress(id, &pr)
						}
					})
				})
			})
			err = job.Wait(ctx, nil)
		}
		cx.Post(func() {
			if stop != nil {
				stop()
			}
			delete(k.jobs, id)
			delete(k.cancels, id)
			k.setRunning(id, false)
			k.setProgress(id, nil)
			if msg := packErrorMessage(cx, err); msg != "" {
				k.setErr(id, msg)
			}
			k.refresh()
		})
		return nil
	}, nil)
}

// cancel stops id's install; its job then fails as cancelled, which shows no error.
func (k *packs) cancel(id string) {
	job := k.jobs[id]
	if job == nil {
		// 取消 shows as soon as the install is asked for; a press before job.start answered cancels the job once it is known.
		if k.running.GetUntracked()[id] {
			k.cancels[id] = true
		}
		return
	}
	k.cancelJob(job)
}

func (k *packs) cancelJob(job *rust.Job) {
	rust.Do(k.cx, func(ctx context.Context) error {
		_, err := job.Cancel(ctx)
		return err
	}, nil)
}

// remove deletes the installed pack, then runs done on the graph goroutine.
func (k *packs) remove(id string, done func(error)) {
	if k.running.GetUntracked()[id] {
		return
	}
	k.setErr(id, "")
	k.setRunning(id, true)
	client := k.p.client
	request := map[string]string{"state_root": k.root, "pack": id}
	rust.Do(k.cx, func(ctx context.Context) error {
		return client.Call(ctx, MethodResourcePackRemove, request, nil)
	}, func(err error) {
		k.setRunning(id, false)
		if msg := packErrorMessage(k.cx, err); msg != "" {
			k.setErr(id, msg)
		}
		k.refresh()
		if done != nil {
			done(err)
		}
	})
}

func (k *packs) setRunning(id string, on bool) {
	next := map[string]bool{}
	for key, v := range k.running.GetUntracked() {
		next[key] = v
	}
	if on {
		next[id] = true
	} else {
		delete(next, id)
	}
	k.running.Set(next)
}

func (k *packs) setProgress(id string, pr *packProgress) {
	next := map[string]packProgress{}
	for key, v := range k.progress.GetUntracked() {
		next[key] = v
	}
	if pr == nil {
		delete(next, id)
	} else {
		next[id] = *pr
	}
	k.progress.Set(next)
}

func (k *packs) setErr(id, msg string) {
	next := map[string]string{}
	for key, v := range k.errs.GetUntracked() {
		next[key] = v
	}
	if msg == "" {
		delete(next, id)
	} else {
		next[id] = msg
	}
	k.errs.Set(next)
}

// state is pack id as packrow shows it.
func (k *packs) state(id string) packrow.State {
	s, _ := k.status(id)
	st := packrow.State{Installed: s.State == "installed", Problem: k.errs.Get()[id]}
	if k.busy(id) {
		st.Busy = true
		st.Progress = -1
		if pr, ok := k.progress.Get()[id]; ok && pr.Total > 0 {
			st.Progress = math.Min(1, float64(pr.Done)/float64(pr.Total))
			if pr.Phase == "done" {
				st.Progress = 1
			}
		}
	}
	return st
}

// meta is pack id's phase while it installs, else its download size while it is not installed.
func (k *packs) meta(cx *core.Scope, id string) string {
	s, _ := k.status(id)
	if pr, ok := k.progress.Get()[id]; ok && k.busy(id) {
		return packPhase(cx, pr.Phase)
	}
	if s.State == "installed" {
		return ""
	}
	return locales.PackSize(cx, FormatBytes(s.Size))
}

// row is pack id's download row, shown while the pack is listed and not installed, busy or failed (ResourcePackRow).
func (k *packs) row(cx *core.Scope, id, title string, help []string, removable bool) core.Node {
	return core.Show{
		When: func() bool {
			s, ok := k.status(id)
			return ok && (s.State != "installed" || removable || k.busy(id) || k.errs.Get()[id] != "")
		},
		Then: func(cx *core.Scope) core.Node {
			r := packrow.Row{Title: title, Help: help, TestID: "pack-" + id,
				Meta: func() string { return k.meta(cx, id) }, State: func() packrow.State { return k.state(id) },
				OnInstall: func() { k.install(id, nil) }, OnCancel: func() { k.cancel(id) }, Disabled: k.p.busy}
			if removable {
				r.OnRemove = func() { k.remove(id, nil) }
			}
			return r
		},
	}
}

// packPhase names an install phase as local-model-helpers.ts does.
func packPhase(cx *core.Scope, phase string) string {
	switch phase {
	case "download":
		return locales.PhaseDownload(cx)
	case "import":
		return locales.PhaseImport(cx)
	case "verify":
		return locales.PhaseVerify(cx)
	case "done":
		return locales.PhaseDone(cx)
	}
	return locales.PhasePreparing(cx)
}

// FormatBytes writes a download size as formatModelBytes does: GB with one decimal, whole MB, at least 1 KB, and 未知 for none.
func FormatBytes(n int64) string {
	switch {
	case n <= 0:
		return "未知"
	case n >= 1e9:
		return strconv.FormatFloat(float64(n)/1e9, 'f', 1, 64) + " GB"
	case n >= 1e6:
		return strconv.FormatInt(int64(math.Round(float64(n)/1e6)), 10) + " MB"
	}
	return strconv.FormatInt(max(1, int64(math.Round(float64(n)/1e3))), 10) + " KB"
}

// packErrorMessage is what the user reads for a failed install or removal, "" for none: a cancel is no failure, nor an install another part of the input method already runs. Codes may carry a detail after a colon.
func packErrorMessage(cx *core.Scope, err error) string {
	if err == nil {
		return ""
	}
	code := err.Error()
	var re *rust.Error
	if errors.As(err, &re) {
		code = re.Code
	}
	if i := strings.Index(code, ":"); i >= 0 {
		code = code[:i]
	}
	switch code {
	case "local_model_cancelled", "busy", "resource_pack_busy", rust.CodeCancelled:
		return ""
	case "privacy_consent_required":
		return locales.PackErrorConsent(cx)
	case "local_model_network":
		return locales.PackErrorNetwork(cx)
	case "local_model_http_status":
		return locales.PackErrorHTTP(cx)
	case "local_model_checksum_mismatch":
		return locales.PackErrorChecksum(cx)
	case "local_model_invalid_archive":
		return locales.PackErrorArchive(cx)
	case "local_model_invalid_mirror":
		return locales.PackErrorMirror(cx)
	case "local_model_io":
		return locales.PackErrorIO(cx)
	case "local_model_unknown", "resource_pack_unknown":
		return locales.PackErrorUnknown(cx)
	case "local_model_invalid_root", "invalid state root", "unavailable":
		return locales.PackErrorRoot(cx)
	}
	return locales.PackErrorOther(cx)
}
