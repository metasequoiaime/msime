// Package filerow is a settings row that picks a file or folder with the system's picker and shows the current choice.
package filerow

import (
	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"

	"msime/settings-nsgo/internal/widgets/row"
	"msime/settings-nsgo/locales"
)

// Row picks one file, or one folder when Directory is set.
type Row struct {
	Title string
	Help  []string
	// Value is the current path, shown under the title; "" shows that nothing is chosen.
	Value func() string
	// Types limit the files offered (media types, families such as image/*, or extensions such as .zip).
	Types     []string
	Directory bool
	// OnPick receives the picked file, or folder, as the platform hands it over; Path may be a temporary copy on phones.
	OnPick          func(core.File)
	OnPickDirectory func(core.Directory)
	// OnError hears why the picker failed.
	OnError  func(error)
	Disabled func() bool
	TestID   string
}

// Render implements core.Node.
func (r Row) Render(cx *core.Scope) core.Node {
	status := func() string {
		if v := r.Value(); v != "" {
			return v
		}
		return locales.NotChosen(cx)
	}
	pick := func() {
		if r.Directory {
			cx.PickDirectories(core.PickDirectoriesOptions{}, func(dirs []core.Directory, err error) {
				switch {
				case err != nil && r.OnError != nil:
					r.OnError(err)
				case len(dirs) > 0 && r.OnPickDirectory != nil:
					r.OnPickDirectory(dirs[0])
				}
			})
			return
		}
		cx.PickFiles(core.PickFilesOptions{Types: r.Types}, func(files []core.File, err error) {
			switch {
			case err != nil && r.OnError != nil:
				r.OnError(err)
			case len(files) > 0 && r.OnPick != nil:
				r.OnPick(files[0])
			}
		})
	}
	button := ui.Button{Text: locales.Choose(cx), Variant: ui.ButtonSecondary, OnPress: pick, Disabled: r.Disabled}
	if r.TestID != "" {
		button.TestID = r.TestID + "-choose"
	}
	return row.Row{Title: r.Title, Help: r.Help, Status: status, Disabled: r.Disabled, TestID: r.TestID, Control: button}
}
