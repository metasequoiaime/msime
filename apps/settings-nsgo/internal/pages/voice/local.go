package voice

import (
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"

	"msime/settings-nsgo/internal/pages/voice/locales"
	applocales "msime/settings-nsgo/locales"
)

// localRows are local recognition's rows of the 识别服务 group (VoiceLocalModelSettingsSection): the macOS runtime's download row when the release left it out, the model store, and under 更多选项 the download mirror and the model directory; a host without a store has only the directory.
func (p *page) localRows(cx *core.Scope, s shape) []core.Node {
	if !s.local {
		return nil
	}
	var rows []core.Node
	if p.runtime != nil {
		rows = append(rows, p.runtime.row(cx))
	}
	path := p.modelPathRow(cx)
	if p.models == nil {
		return append(rows, path)
	}
	rows = append(rows, p.models.rows(cx)...)
	mirror := field{Title: locales.MirrorTitle(cx), Help: []string{locales.MirrorHelp(cx)}, Placeholder: "https://mirror.example.com", MaxBytes: 2048,
		Value: func() string { return p.str("asr_model_mirror") }, Check: p.modelSettingCheck("asr_model_mirror", locales.ModelErrorMirror(cx)),
		OnCommit: p.setString("asr_model_mirror"), Disabled: p.busy, TestID: "model-mirror"}
	return append(rows, more{State: p.folded("models", func() bool { return false }), Rows: []core.Node{mirror, path}, TestID: "models-more"})
}

// modelPathRow is the directory of an installed model (VoiceModelPathSection), typed or, on desktops, picked with the system's folder picker; closing the picker keeps the path that worked.
func (p *page) modelPathRow(cx *core.Scope) core.Node {
	var pick core.Node
	if !p.mobile {
		pick = ui.Button{Text: applocales.Choose(cx), Variant: ui.ButtonSecondary, Size: ui.SizeSmall, TestID: "model-path-choose", Disabled: p.busy,
			OnPress: func() {
				cx.PickDirectories(core.PickDirectoriesOptions{}, func(dirs []core.Directory, err error) {
					if err != nil || len(dirs) == 0 || dirs[0].Path == "" {
						return
					}
					p.set(map[string]any{"asr_model_path": dirs[0].Path})
				})
			}}
	}
	return field{Title: locales.ModelPath(cx), Help: []string{locales.ModelPathHelp(cx)}, Placeholder: "/path/to/voice-models/<model>",
		Value: func() string { return p.str("asr_model_path") }, Check: p.modelSettingCheck("asr_model_path", locales.ModelPathInvalid(cx)),
		OnCommit: p.setString("asr_model_path"), Disabled: p.busy, Trailing: pick, TestID: "model-path"}
}

// watchRuntime downloads the macOS runtime when the user has just chosen local recognition, or a model under it, never merely because the page opened: the input method fetches a saved choice's runtime itself when it starts. The factory provider is local, so choosing a model counts too.
func (p *page) watchRuntime(cx *core.Scope) {
	if p.runtime == nil {
		return
	}
	type state struct{ local, model bool }
	current := func() state { return state{p.localVoice(), p.str("asr_model_path") != ""} }
	last := core.Untracked(cx, current)
	cx.Effect(func() {
		now := current()
		if now.local && (!last.local || (now.model && !last.model)) {
			core.Untracked(cx, func() bool { p.runtime.ensure(); return true })
		}
		last = now
	})
}
