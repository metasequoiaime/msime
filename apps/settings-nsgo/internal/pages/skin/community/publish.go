package community

import (
	"context"
	"encoding/base64"
	"slices"
	"strconv"
	"strings"

	"github.com/nsgo-dev/nsgo/base"
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"

	"msime/settings-nsgo/internal/pages/community/skins/kit"
	"msime/settings-nsgo/internal/pages/skin/community/locales"
	"msime/settings-nsgo/internal/pages/skin/editor"
	"msime/settings-nsgo/internal/platform"
	"msime/settings-nsgo/internal/rust"
	"msime/settings-nsgo/internal/widgets/candidatepreview"
)

// AssetLicenses are the asset licences offered to a public package without one; another is written by hand within assetLicenseLimit bytes.
var AssetLicenses = []string{"CC-BY-4.0", "CC0-1.0"}

const (
	licenseOther      = "other"
	assetLicenseLimit = 120
	packageLimit      = "2 MB"
)

// publication is the open publish dialog (useCandidateSkinPublication): the installed skin to publish, who sees it, the host's package check and its two repairs (a generated preview, an asset licence written into skin.toml), the metadata and the category.
type publication struct {
	v *gallery
	// cx is the dialog's scope, which outlives the parts of it that redraw while an action runs: an action's result is posted to it.
	cx *core.Scope

	packages    *core.Signal[[]candidatepreview.Package]
	loading     *core.Signal[bool]
	skinID      *core.Signal[string]
	visibility  *core.Signal[string]
	revision    *core.Signal[int]
	pack        *core.Signal[*PackPreview]
	packErr     *core.Signal[string]
	packCode    *core.Signal[string]
	packLoading *core.Signal[bool]
	packGen     int
	named       string

	drawing, drawFailed      *core.Signal[bool]
	license, customLicense   *core.Signal[string]
	writing, licenseFailed   *core.Signal[bool]
	meta                     kit.Publication
	category                 *core.Signal[string]
	failure                  *core.Signal[string]
	signIn, busy, openFailed *core.Signal[bool]
}

func (v *gallery) publishDialog(cx *core.Scope) core.Node {
	if !v.publishOpen.Get() {
		return core.View{}
	}
	p := &publication{v: v, cx: cx, packages: core.NewSignalFunc[[]candidatepreview.Package](cx, nil, never), loading: core.NewSignal(cx, true),
		skinID: core.NewSignal(cx, ""), visibility: core.NewSignal(cx, Public), revision: core.NewSignal(cx, 0),
		pack: core.NewSignalFunc[*PackPreview](cx, nil, never), packErr: core.NewSignal(cx, ""), packCode: core.NewSignal(cx, ""), packLoading: core.NewSignal(cx, false),
		drawing: core.NewSignal(cx, false), drawFailed: core.NewSignal(cx, false), license: core.NewSignal(cx, AssetLicenses[0]), customLicense: core.NewSignal(cx, ""),
		writing: core.NewSignal(cx, false), licenseFailed: core.NewSignal(cx, false), meta: kit.NewPublication(cx), category: core.NewSignal(cx, "other"),
		failure: core.NewSignal(cx, ""), signIn: core.NewSignal(cx, false), busy: core.NewSignal(cx, false), openFailed: core.NewSignal(cx, false)}
	p.loadOptions(cx)
	cx.Effect(func() {
		id, vis, _ := p.skinID.Get(), p.visibility.Get(), p.revision.Get()
		core.Untracked(cx, func() struct{} { p.check(cx, id, vis); return struct{}{} })
	})
	closeDialog := func() {
		if !p.busy.GetUntracked() {
			v.publishOpen.Set(false)
		}
	}
	return ui.Dialog{Open: v.publishOpen.Get, Title: locales.PublishTitle(cx), Label: locales.PublishTitle(cx), TestID: "publish-dialog",
		OnOpenChange: func(open bool, _ base.Reason) {
			if !open {
				closeDialog()
			}
		},
		Children: []core.Node{core.Dynamic(p.body)},
		Footer: []core.Node{
			ui.Button{Text: locales.Cancel(cx), Variant: ui.ButtonSecondary, TestID: "publish-cancel", Disabled: p.busy.Get, OnPress: closeDialog},
			core.Dynamic(p.primary),
		}}
}

// loadOptions reads the installed skins the dialog offers, choosing the first.
func (p *publication) loadOptions(cx *core.Scope) {
	dir := p.v.paths.PreferencesDirectory
	var cat candidatepreview.Catalog
	rust.Do(p.cx, func(ctx context.Context) error {
		var err error
		cat, err = candidatepreview.LoadCatalog(ctx, p.v.rust, dir)
		return err
	}, func(err error) {
		p.loading.Set(false)
		if err != nil {
			p.failure.Set(locales.LocalFailed(cx))
			return
		}
		p.v.catalog.Set(&cat)
		p.v.storeClient()
		p.packages.Set(cat.Packages)
		if len(cat.Packages) > 0 && !slices.ContainsFunc(cat.Packages, func(x candidatepreview.Package) bool { return x.ID == p.skinID.GetUntracked() }) {
			p.skinID.Set(cat.Packages[0].ID)
		}
	})
}

// check asks the host's packer whether the skin can be published with this visibility; only a public package needs an asset licence.
func (p *publication) check(cx *core.Scope, id, visibility string) {
	p.packGen++
	gen := p.packGen
	p.pack.Set(nil)
	p.packErr.Set("")
	p.packCode.Set("")
	p.drawFailed.Set(false)
	p.licenseFailed.Set(false)
	p.meta.Agreed.Set(false)
	p.meta.Reset()
	if id == "" {
		p.packLoading.Set(false)
		return
	}
	p.packLoading.Set(true)
	c := p.v.client()
	var pack PackPreview
	rust.Do(p.cx, func(ctx context.Context) error {
		return c.call(ctx, map[string]any{"operation": "candidate_skin_pack_preview", "skin_id": id, "visibility": visibility}, &pack)
	}, func(err error) {
		if gen != p.packGen {
			return
		}
		p.packLoading.Set(false)
		if err != nil {
			p.packErr.Set(kit.CandidateSkinMessage(cx, err, false))
			p.packCode.Set(kit.Code(err))
			return
		}
		p.pack.Set(&pack)
		if p.named != id {
			p.named = id
			p.meta.Name.Set(kit.BoundName(pack.SuggestedName))
		}
	})
}

// previewless is the package that lacks the preview the community shows, when a generated one may stand in: a package whose decoration is its preview would look different, and the host refuses that repair.
func (p *publication) previewless() *candidatepreview.Package {
	if p.packCode.Get() != "candidate_skin_preview_required" {
		return nil
	}
	for _, pkg := range p.packages.Get() {
		if pkg.ID == p.skinID.Get() {
			if pkg.DecorationTopDip > 0 && pkg.DecorationWidthDip > 0 && pkg.DecorationImage == nil {
				return nil
			}
			out := pkg
			return &out
		}
	}
	return nil
}

func (p *publication) licenseless() bool {
	return p.packCode.Get() == "candidate_skin_license_required" && p.skinID.Get() != ""
}

func (p *publication) licenseValue() string {
	if p.license.Get() == licenseOther {
		return strings.TrimSpace(p.customLicense.Get())
	}
	return p.license.Get()
}

func (p *publication) licenseValid() bool {
	v := p.licenseValue()
	return v != "" && len(v) <= assetLicenseLimit
}

func (p *publication) ready() bool {
	f := kit.PublishFields(p.meta.Name.Get(), p.meta.Description.Get())
	return p.pack.Get() != nil && !p.packLoading.Get() && f.NameValid && f.DescriptionOK && p.meta.Agreed.Get()
}

func (p *publication) body(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	muted := func(s string) core.Node { return ui.Text(s, 12, ui.Regular, colors.Muted) }
	var nodes []core.Node
	packages := p.packages.Get()
	switch {
	case p.loading.Get():
		nodes = append(nodes, muted(locales.LocalLoading(cx)))
	case len(packages) == 0:
		nodes = append(nodes, muted(locales.NoLocal(cx)))
	default:
		var opts []ui.Option[string]
		for _, pkg := range packages {
			label := pkg.ID
			if pkg.Name != pkg.ID {
				label = locales.SkinOption(cx, pkg.Name, pkg.ID)
			}
			opts = append(opts, ui.Option[string]{Value: pkg.ID, Label: label})
		}
		nodes = append(nodes, muted(locales.PublishSkin(cx)),
			ui.Select[string]{Options: opts, Value: p.skinID.Get, OnChange: p.skinID.Set, Disabled: p.busy.Get, Label: locales.PublishSkin(cx), TestID: "publish-skin"})
	}
	nodes = append(nodes, muted(locales.WhoSees(cx)), ui.RadioGroup{Label: locales.WhoSees(cx), Children: []core.Node{
		ui.Radio{Text: locales.VisibilityPublic(cx), TestID: "visibility-public", Disabled: p.busy.Get, Checked: func() bool { return p.visibility.Get() == Public },
			OnChange: func(on bool) {
				if on {
					p.visibility.Set(Public)
				}
			}},
		ui.Radio{Text: locales.VisibilityPrivate(cx), TestID: "visibility-private", Disabled: p.busy.Get, Checked: func() bool { return p.visibility.Get() == Private },
			OnChange: func(on bool) {
				if on {
					p.visibility.Set(Private)
				}
			}},
	}})
	if p.packLoading.Get() {
		nodes = append(nodes, muted(locales.Checking(cx)))
	}
	previewless, licenseless := p.previewless(), p.licenseless()
	if p.packErr.Get() != "" {
		switch {
		case previewless != nil:
			nodes = append(nodes, p.previewRepair(cx, *previewless))
		case licenseless:
			nodes = append(nodes, p.licenseRepair(cx))
		default:
			nodes = append(nodes, p.packProblem(cx))
		}
	}
	if pack := p.pack.Get(); pack != nil {
		size := ui.Text(locales.PackSize(cx, strconv.Itoa(pack.FileCount), megabytes(pack.Size), packageLimit), 12, ui.Regular, colors.Muted)
		size.TestID = "pack-size"
		license := ui.Text(licenseLine(cx, deref(pack.License.Assets), deref(pack.License.Code), deref(pack.License.Source)), 12, ui.Regular, colors.Muted)
		license.TestID, license.Label = "pack-license", locales.SkinLicense(cx)
		nodes = append(nodes, size, license)
		agreement := locales.AgreementPublic(cx)
		if p.visibility.Get() == Private {
			agreement = locales.AgreementPrivate(cx)
		}
		nodes = append(nodes, p.meta.Fields(cx, agreement, p.busy.Get),
			kit.CategorySelect(cx, locales.PublishCategory(cx), p.category.Get, p.busy.Get, func(c string) { p.meta.Reset(); p.category.Set(c) }, "publish-category"),
			muted(locales.PublishWarning(cx)))
	}
	nodes = append(nodes, kit.Feedback(cx, p.failure.Get, p.signIn.Get, "publish-error"))
	return core.View{TestID: "publish-body", Style: core.Style{Gap: 8, MinWidth: core.Pt(420)}, Children: nodes}
}

func deref(s *string) string {
	if s == nil {
		return ""
	}
	return *s
}

// megabytes writes a size in MB with one decimal (candidateSkinMegabytes).
func megabytes(n int) string { return strconv.FormatFloat(float64(n)/(1024*1024), 'f', 1, 64) + " MB" }

// openFolder reveals the skin root, where a package is fixed by hand.
func (p *publication) openFolder(cx *core.Scope) {
	sh := platform.Use(cx)
	cat := p.v.catalog.GetUntracked()
	if sh == nil || cat == nil {
		return
	}
	p.openFailed.Set(false)
	dir := cat.Directory
	rust.Do(p.cx, func(ctx context.Context) error { return sh.OpenDirectory(ctx, dir) }, func(err error) {
		if err != nil {
			p.openFailed.Set(true)
		}
	})
}

func (p *publication) folderButton(cx *core.Scope, disabled func() bool) []core.Node {
	if sh := platform.Use(cx); sh == nil || !sh.Can(platform.CanOpenDirectory) {
		return nil
	}
	return []core.Node{ui.Button{Text: locales.OpenFolder(cx), Variant: ui.ButtonSecondary, TestID: "open-folder", Disabled: disabled, OnPress: func() { p.openFolder(cx) }}}
}

func (p *publication) previewRepair(cx *core.Scope, pkg candidatepreview.Package) core.Node {
	colors := ui.ColorsOf(cx)
	text := locales.GeneratePreview(cx)
	if p.drawing.Get() {
		text = locales.Generating(cx)
	}
	actions := append(p.folderButton(cx, p.drawing.Get),
		ui.Button{Text: text, Variant: ui.ButtonPrimary, TestID: "draw-preview", Disabled: p.drawing.Get, OnPress: func() { p.drawPreview(cx, pkg) }})
	nodes := []core.Node{ui.Text(locales.NoPreview(cx), 12.5, ui.Regular, colors.Text)}
	if p.drawFailed.Get() {
		nodes = append(nodes, ui.Text(locales.PreviewDrawFailed(cx), 12.5, ui.Regular, colors.Danger))
	}
	nodes = append(nodes, core.View{Style: core.Style{Direction: core.Row, Gap: 6}, Children: actions})
	if p.openFailed.Get() {
		nodes = append(nodes, ui.Text(locales.OpenFolderFailed(cx), 12.5, ui.Regular, colors.Danger))
	}
	return core.View{TestID: "preview-repair", Role: core.RoleAlert, Style: core.Style{Gap: 6, Padding: core.All(10), CornerRadius: 8, Background: core.RGBA(0x808080, 0.08)}, Children: nodes}
}

// drawPreview draws the package in its own colours (its base under its palette, as resolve_theme draws it in a custom theme slot) with its images, writes it into the package and checks again.
func (p *publication) drawPreview(cx *core.Scope, pkg candidatepreview.Package) {
	if p.drawing.GetUntracked() {
		return
	}
	p.drawing.Set(true)
	p.drawFailed.Set(false)
	gen := p.packGen
	c := p.v.client()
	prefsDir := p.v.paths.PreferencesDirectory
	var cat candidatepreview.Catalog
	rust.Do(p.cx, func(ctx context.Context) error {
		dark := !slices.Contains(pkg.Themes, "light") && slices.Contains(pkg.Themes, "dark")
		custom := map[string]any{candidatepreview.CustomBase: pkg.Base, candidatepreview.CustomCandidateSkin: pkg.ID, candidatepreview.CustomCandidateSkinDk: pkg.ID}
		drawn, err := candidatepreview.ResolveDrawn(ctx, p.v.rust, prefsDir, candidatepreview.KeyOf(candidatepreview.ThemeCustom, custom, dark, "horizontal", 0))
		if err != nil {
			return err
		}
		root := drawn.Directory
		if root == "" {
			root = c.where.Skins
		}
		read := func(path string) []byte {
			data, err := candidatepreview.ReadResource(ctx, p.v.rust, root, pkg.ID, path)
			if err != nil {
				return nil
			}
			return data
		}
		png, err := editor.RenderPreview(editor.PackagePreview(pkg, drawn.Colors, dark, read))
		if err != nil {
			return err
		}
		if c.where.Skins == "" {
			c.where.Skins = root
		}
		return c.call(ctx, map[string]any{"operation": "candidate_skin_add_preview", "skin_id": pkg.ID, "image": base64.StdEncoding.EncodeToString(png)}, &cat)
	}, func(err error) {
		p.drawing.Set(false)
		if gen != p.packGen {
			return
		}
		if err != nil {
			p.drawFailed.Set(true)
			return
		}
		if len(cat.Packages) > 0 {
			p.packages.Set(cat.Packages)
		}
		p.revision.Set(p.revision.GetUntracked() + 1)
	})
}

func (p *publication) licenseRepair(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	var radios []core.Node
	labels := map[string]string{"CC-BY-4.0": locales.LicenseCCBY(cx), "CC0-1.0": locales.LicenseCC0(cx), licenseOther: locales.LicenseOther(cx)}
	for _, l := range append(append([]string(nil), AssetLicenses...), licenseOther) {
		value := l
		radios = append(radios, ui.Radio{Text: labels[value], TestID: "license-" + value, Disabled: p.writing.Get,
			Checked: func() bool { return p.license.Get() == value }, OnChange: func(on bool) {
				if on {
					p.license.Set(value)
				}
			}})
	}
	nodes := []core.Node{
		ui.Text(locales.AssetLicenseTitle(cx), 12, ui.Medium, colors.Muted),
		ui.Text(locales.AssetLicenseNote(cx), 12, ui.Regular, colors.Muted),
		ui.RadioGroup{Label: locales.AssetLicenseTitle(cx), Children: radios},
	}
	if p.license.Get() == licenseOther {
		nodes = append(nodes, ui.Input{Label: locales.OtherLicense(cx), Placeholder: locales.OtherLicensePlaceholder(cx), TestID: "license-custom",
			Value: p.customLicense.Get, OnChange: p.customLicense.Set, Disabled: p.writing.Get})
		nodes = append(nodes, core.Show{When: func() bool { return strings.TrimSpace(p.customLicense.Get()) != "" && !p.licenseValid() },
			Then: func(cx *core.Scope) core.Node {
				return ui.Text(locales.LicenseTooLong(cx), 12, ui.Regular, colors.Danger)
			}})
	}
	if p.licenseFailed.Get() {
		nodes = append(nodes, ui.Text(locales.LicenseFailed(cx), 12, ui.Regular, colors.Danger))
	}
	return core.View{TestID: "license-repair", Style: core.Style{Gap: 6}, Children: nodes}
}

// writeLicense writes the chosen asset licence into the package's manifest and checks again.
func (p *publication) writeLicense(cx *core.Scope) {
	if !p.licenseless() || !core.Untracked(cx, p.licenseValid) || p.writing.GetUntracked() {
		return
	}
	p.writing.Set(true)
	p.licenseFailed.Set(false)
	gen := p.packGen
	id, value := p.skinID.GetUntracked(), core.Untracked(cx, p.licenseValue)
	c := p.v.client()
	var cat candidatepreview.Catalog
	rust.Do(p.cx, func(ctx context.Context) error {
		return c.call(ctx, map[string]any{"operation": "candidate_skin_add_license", "skin_id": id, "assets": value}, &cat)
	}, func(err error) {
		p.writing.Set(false)
		if gen != p.packGen {
			return
		}
		if err != nil {
			p.licenseFailed.Set(true)
			return
		}
		if len(cat.Packages) > 0 {
			p.packages.Set(cat.Packages)
		}
		p.revision.Set(p.revision.GetUntracked() + 1)
	})
}

func (p *publication) packProblem(cx *core.Scope) core.Node {
	colors := ui.ColorsOf(cx)
	text := ui.Text(p.packErr.Get(), 12.5, ui.Regular, colors.Danger)
	text.TestID = "pack-error"
	nodes := []core.Node{text}
	if b := p.folderButton(cx, nil); len(b) > 0 {
		nodes = append(nodes, core.View{Style: core.Style{Direction: core.Row}, Children: b})
	}
	if p.openFailed.Get() {
		nodes = append(nodes, ui.Text(locales.OpenFolderFailed(cx), 12.5, ui.Regular, colors.Danger))
	}
	return core.View{Role: core.RoleAlert, Style: core.Style{Gap: 6}, Children: nodes}
}

func (p *publication) primary(cx *core.Scope) core.Node {
	if p.packErr.Get() != "" && p.licenseless() {
		text := locales.UseLicense(cx)
		if p.writing.Get() {
			text = locales.Writing(cx)
		}
		return ui.Button{Text: text, Variant: ui.ButtonPrimary, TestID: "write-license", OnPress: func() { p.writeLicense(cx) },
			Disabled: func() bool { return p.writing.Get() || !p.licenseValid() }}
	}
	if p.packErr.Get() != "" {
		return core.View{}
	}
	text := locales.PublishPublic(cx)
	switch {
	case p.busy.Get():
		text = locales.Publishing(cx)
	case p.visibility.Get() == Private:
		text = locales.PublishPrivate(cx)
	}
	return ui.Button{Text: text, Variant: ui.ButtonPrimary, TestID: "publish-submit", OnPress: func() { p.submit(cx) },
		Disabled: func() bool { return p.busy.Get() || !p.ready() }}
}

// submit publishes; a retry keeps the publication id, so the server does not list it twice.
func (p *publication) submit(cx *core.Scope) {
	if p.busy.GetUntracked() || !core.Untracked(cx, p.ready) {
		return
	}
	f := kit.PublishFields(p.meta.Name.GetUntracked(), p.meta.Description.GetUntracked())
	p.busy.Set(true)
	p.failure.Set("")
	p.signIn.Set(false)
	action := map[string]any{"operation": "candidate_skin_publish", "skin_id": p.skinID.GetUntracked(), "id": p.meta.ID.GetUntracked(),
		"name": f.Name, "description": f.Description, "visibility": p.visibility.GetUntracked(), "category": p.category.GetUntracked()}
	c := p.v.client()
	var published Skin
	rust.Do(p.cx, func(ctx context.Context) error { return c.call(ctx, action, &published) }, func(err error) {
		p.busy.Set(false)
		if err != nil {
			p.failure.Set(kit.CandidateSkinMessage(cx, err, true))
			p.signIn.Set(kit.NeedsSignIn(err))
			return
		}
		v := p.v
		v.publishOpen.Set(false)
		if published.Visibility == Private {
			v.g.Notice.Set(locales.SavedPrivately(v.cx))
		} else {
			v.g.Notice.Set(locales.Published(v.cx))
		}
		v.g.Reload()
	})
}
