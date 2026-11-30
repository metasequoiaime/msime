package plugins

import (
	"context"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"

	"msime/settings-nsgo/internal/pages/community/plugins/locales"
	"msime/settings-nsgo/internal/pages/community/skins/kit"
	"msime/settings-nsgo/internal/pages/plugins/pluginkit"
	"msime/settings-nsgo/internal/rust"
)

// archiveLimit is the server's bound of one published archive.
const archiveLimit = "8 MB"

// PackPreview is what the host packs from an installed pack before uploading (plugin_pack_preview).
type PackPreview struct {
	SuggestedName        string `json:"suggestedName"`
	SuggestedDescription string `json:"suggestedDescription"`
	Version              string `json:"version"`
	License              string `json:"license"`
	FileCount            int    `json:"fileCount"`
	Size                 int64  `json:"size"`
}

// localOption is one installed pack that can be published: not built in, of a kind this host shares.
type localOption struct {
	key, kind, label, id, name string
}

// Message words a plugin community failure (communityPluginMessage); publishing picks the sentences of a publication.
func Message(cx *core.Scope, err error, publishing bool) string {
	if m := kit.ModerationMessage(cx, err); m != "" {
		return m
	}
	switch kit.Code(err) {
	case "community_forbidden":
		return locales.RateForbidden(cx)
	case "community_conflict":
		if publishing {
			return locales.PublishConflict(cx)
		}
		return locales.StatusConflict(cx)
	case "community_rate_limited":
		if publishing {
			return locales.PublishRateLimited(cx)
		}
		return locales.StatusRateLimited(cx)
	case "community_invalid":
		if publishing {
			return locales.PublishInvalid(cx)
		}
		return locales.StatusInvalid(cx)
	case "community_unauthorized":
		return locales.StatusUnauthorized(cx)
	case "community_not_found":
		return locales.StatusNotFound(cx)
	case "community_cancelled":
		return locales.StatusCancelled(cx)
	case "community_storage":
		return locales.StatusStorage(cx)
	case "plugin_community_too_large":
		return locales.TooLarge(cx)
	case "plugin_community_checksum":
		return locales.Checksum(cx)
	case "plugin_community_mismatch":
		return locales.Mismatch(cx)
	case "plugin_community_script_unsupported":
		return locales.ScriptUnsupported(cx)
	case "storage":
		return locales.Storage(cx)
	}
	return pluginkit.ErrorMessage(cx, err, locales.Unavailable(cx))
}

// publishDialog publishes a pack installed here: the host checks and packs it by kind and id; a retry of the same publication keeps its id.
func (v *gallery) publishDialog(cx *core.Scope) core.Node {
	if !v.publishOpen.Get() {
		return core.View{}
	}
	colors := ui.ColorsOf(cx)
	options := core.NewSignalFunc[[]localOption](cx, nil, func(a, b []localOption) bool { return false })
	loading := core.NewSignal(cx, true)
	selection := core.NewSignal(cx, "")
	pack := core.NewSignalFunc[*PackPreview](cx, nil, func(a, b *PackPreview) bool { return false })
	packErr := core.NewSignal(cx, "")
	packLoading := core.NewSignal(cx, false)
	name := core.NewSignal(cx, "")
	description := core.NewSignal(cx, "")
	agreed := core.NewSignal(cx, false)
	pubID := core.NewSignal(cx, kit.UUID())
	busy := core.NewSignal(cx, false)
	failure := core.NewSignal(cx, "")
	signIn := core.NewSignal(cx, false)
	publishable := pluginkit.CommunityKinds(v.scripts)
	chosen := func() *localOption {
		for _, o := range options.Get() {
			if o.key == selection.Get() {
				out := o
				return &out
			}
		}
		return nil
	}
	packGen := 0
	preview := func() {
		packGen++
		gen := packGen
		pack.Set(nil)
		packErr.Set("")
		agreed.Set(false)
		pubID.Set(kit.UUID())
		o := core.Untracked(cx, chosen)
		if o == nil {
			packLoading.Set(false)
			return
		}
		packLoading.Set(true)
		var out PackPreview
		kind, id := o.kind, o.id
		rust.Do(cx, func(ctx context.Context) error {
			return v.call(ctx, map[string]any{"operation": "plugin_pack_preview", "kind": kind, "plugin_id": id}, &out)
		}, func(err error) {
			if gen != packGen {
				return
			}
			packLoading.Set(false)
			if err != nil {
				packErr.Set(Message(cx, err, false))
				return
			}
			pack.Set(&out)
			name.Set(kit.BoundName(out.SuggestedName))
			description.Set(out.SuggestedDescription)
		})
	}
	var catalog pluginkit.Catalog
	rust.Do(cx, func(ctx context.Context) error {
		var err error
		catalog, err = v.catalog(ctx)
		return err
	}, func(err error) {
		loading.Set(false)
		if err != nil {
			failure.Set(locales.LocalFailed(cx))
			return
		}
		var loaded []localOption
		for _, p := range catalog.Packages {
			if p.Builtin || !slices.Contains(publishable, p.Kind) {
				continue
			}
			loaded = append(loaded, localOption{key: pluginkit.Key(p.Kind, p.ID), kind: p.Kind, label: pluginkit.PackKindLabel(cx, p), id: p.ID, name: p.Name})
		}
		options.Set(loaded)
		if len(loaded) > 0 {
			selection.Set(loaded[0].key)
		}
		preview()
	})
	fields := func() kit.Fields { return kit.PublishFields(name.Get(), description.Get()) }
	ready := func() bool {
		f := fields()
		return pack.Get() != nil && !packLoading.Get() && f.NameValid && f.DescriptionOK && agreed.Get()
	}
	script := func() bool {
		o := chosen()
		return o != nil && o.kind == pluginkit.KindScript
	}
	closeDialog := func() {
		if !busy.GetUntracked() {
			v.publishOpen.Set(false)
		}
	}
	submit := func() {
		o := core.Untracked(cx, chosen)
		if busy.GetUntracked() || o == nil || !core.Untracked(cx, ready) {
			return
		}
		f := core.Untracked(cx, fields)
		busy.Set(true)
		failure.Set("")
		signIn.Set(false)
		var published Plugin
		action := map[string]any{"operation": "plugin_publish", "kind": o.kind, "plugin_id": o.id, "id": pubID.GetUntracked(), "name": f.Name, "description": f.Description}
		rust.Do(cx, func(ctx context.Context) error { return v.call(ctx, action, &published) }, func(err error) {
			busy.Set(false)
			if err != nil {
				failure.Set(Message(cx, err, true))
				signIn.Set(kit.NeedsSignIn(err))
				return
			}
			v.publishOpen.Set(false)
			if published.Kind == pluginkit.KindScript {
				v.g.Notice.Set(locales.SubmittedForReview(v.cx))
			} else {
				v.g.Notice.Set(locales.Published(v.cx))
			}
			v.g.Reload()
		})
	}
	label := func(s string) core.Node { return ui.Text(s, 12, ui.Medium, colors.Muted) }
	body := core.Dynamic(func(cx *core.Scope) core.Node {
		if loading.Get() {
			return ui.Text(locales.LocalLoading(cx), 12.5, ui.Regular, colors.Muted)
		}
		opts := options.Get()
		if len(opts) == 0 {
			text := locales.NothingToPublish(cx)
			if v.scripts {
				text = locales.NothingToPublishScripts(cx)
			}
			return ui.Text(text, 12.5, ui.Regular, colors.Muted)
		}
		var choices []ui.Option[string]
		for _, o := range opts {
			shown := o.name
			if o.name != o.id {
				shown = locales.NameWithID(cx, o.name, o.id)
			}
			choices = append(choices, ui.Option[string]{Value: o.key, Label: o.label + " · " + shown})
		}
		return core.View{Style: core.Style{Gap: 8}, Children: []core.Node{
			label(locales.PublishPlugin(cx)),
			ui.Select[string]{Options: choices, Value: selection.Get, Label: locales.PublishPlugin(cx), TestID: "publish-plugin", Disabled: busy.Get,
				OnChange: func(k string) { selection.Set(k); preview() }},
			core.Show{When: packLoading.Get, Then: func(cx *core.Scope) core.Node { return ui.Text(locales.Checking(cx), 12.5, ui.Regular, colors.Muted) }},
			kit.Text(cx, packErr.Get, "pack-error", true),
			core.Dynamic(func(cx *core.Scope) core.Node {
				pk := pack.Get()
				if pk == nil {
					return core.View{}
				}
				var metrics []string
				metrics = append(metrics, "v"+pk.Version)
				if pk.License != "" {
					metrics = append(metrics, locales.License(cx, pk.License))
				}
				metrics = append(metrics, locales.Files(cx, strconv.Itoa(pk.FileCount)), size(pk.Size)+" / "+archiveLimit)
				agreement := locales.AgreementData(cx)
				if script() {
					agreement = locales.AgreementScript(cx)
				}
				nodes := []core.Node{
					ui.Text(strings.Join(metrics, " · "), 12, ui.Regular, colors.Muted),
					label(locales.Name(cx)),
					ui.Input{Label: locales.NameLabel(cx), TestID: "publish-name", Value: name.Get, Disabled: busy.Get,
						OnChange: func(s string) { pubID.Set(kit.UUID()); name.Set(kit.BoundName(s)) }},
					label(locales.Description(cx)),
					ui.Input{Multiline: true, Label: locales.DescriptionLabel(cx), TestID: "publish-description", Value: description.Get, Disabled: busy.Get,
						OnChange: func(s string) { pubID.Set(kit.UUID()); description.Set(s) }},
					ui.Checkbox{Text: agreement, TestID: "publish-agree", Checked: agreed.Get, OnChange: agreed.Set, Disabled: busy.Get},
					ui.Text(locales.PublishWarning(cx), 12, ui.Regular, colors.Muted),
				}
				if script() {
					nodes = append(nodes, ui.Text(locales.ScriptReviewWarning(cx), 12, ui.Regular, colors.Muted))
				}
				return core.View{Style: core.Style{Gap: 8}, Children: nodes}
			}),
		}}
	})
	submitLabel := func() string {
		switch {
		case busy.Get():
			return locales.Publishing(cx)
		case script():
			return locales.SubmitReview(cx)
		}
		return locales.PublishPublic(cx)
	}
	return ui.Dialog{Open: v.publishOpen.Get, Title: locales.PublishTitle(cx), TestID: "publish-dialog",
		OnOpenChange: func(open bool, _ base.Reason) {
			if !open {
				closeDialog()
			}
		},
		Children: []core.Node{body, kit.Feedback(cx, failure.Get, signIn.Get, "publish-error")},
		Footer: []core.Node{
			ui.Button{Text: locales.Cancel(cx), Variant: ui.ButtonSecondary, TestID: "publish-cancel", Disabled: busy.Get, OnPress: closeDialog},
			core.Show{When: func() bool { return packErr.Get() == "" }, Then: func(cx *core.Scope) core.Node {
				return core.Dynamic(func(cx *core.Scope) core.Node {
					return ui.Button{Text: submitLabel(), Variant: ui.ButtonPrimary, TestID: "publish-submit", OnPress: submit,
						Disabled: func() bool { return busy.Get() || !ready() }}
				})
			}},
		}}
}
