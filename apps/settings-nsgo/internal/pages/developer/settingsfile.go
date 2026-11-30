package developer

import (
	"context"
	"io"

	"github.com/nsgo-dev/nsgo/core"
	"github.com/nsgo-dev/nsgo/ui"

	"msime/settings-nsgo/internal/caps"
	"msime/settings-nsgo/internal/hostenv"
	"msime/settings-nsgo/internal/pages/developer/locales"
	"msime/settings-nsgo/internal/prefs"
	"msime/settings-nsgo/internal/rust"
	"msime/settings-nsgo/internal/widgets/row"
)

// Settings file exports: export_settings {directory} -> the file's text; import_settings {directory, expected_revision, document} -> the new snapshot, document being the file's text.
const (
	MethodExportSettings = "export_settings"
	MethodImportSettings = "import_settings"
)

// MaxSettingsDocument is the largest settings file read (client-core settings_document.rs MAX_DOCUMENT_BYTES).
const MaxSettingsDocument = 1 << 20

// importFailure is what the page says about a refused import (platforms/windows/settings/SettingsDocumentFile.h). Nothing was written then; the store reads the file again either way.
func importFailure(cx *core.Scope, err error) string {
	switch {
	case rust.IsCode(err, "settings_document_invalid"):
		return locales.ImportInvalid(cx)
	case rust.IsCode(err, "settings_document_macos"):
		return locales.ImportMacOS(cx)
	case rust.IsCode(err, "settings_document_unsupported"):
		return locales.ImportUnsupported(cx)
	case rust.IsCode(err, "settings_conflict"):
		return locales.ImportConflict(cx)
	}
	return locales.ImportFailed(cx)
}

// readDocument reads a picked settings file, nil when it cannot be read or is larger than MaxSettingsDocument, which is then no file to import.
func readDocument(f core.File) []byte {
	r, err := f.Open()
	if err != nil {
		return nil
	}
	defer r.Close()
	data, err := io.ReadAll(io.LimitReader(r, MaxSettingsDocument+1))
	if err != nil || len(data) > MaxSettingsDocument {
		return nil
	}
	return data
}

// settingsFileGroup is Windows' 设置文件: the saved settings exported to a file the user picks, and a file imported over them at the revision this window read.
func settingsFileGroup(cx *core.Scope, c caps.Caps) core.Node {
	client := rust.Use(cx)
	store := prefs.Use(cx)
	if c.Platform != hostenv.PlatformWindows || client == nil || store == nil || !client.Has(MethodExportSettings) || !client.Has(MethodImportSettings) {
		return nil
	}
	dir := store.Directory()
	status := core.NewSignal(cx, "")
	exportProblem := core.NewSignal(cx, "")
	importProblem := core.NewSignal(cx, "")
	clear := func() {
		status.Set("")
		exportProblem.Set("")
		importProblem.Set("")
	}
	export := func() {
		clear()
		report := func(ok, failed string) {
			status.Set(ok)
			exportProblem.Set(failed)
		}
		var document string
		rust.Do(cx, func(ctx context.Context) error {
			return client.Call(ctx, MethodExportSettings, dir, &document)
		}, func(err error) {
			if err != nil {
				report("", locales.ExportFailedRead(cx))
				return
			}
			cx.SaveFile(core.SaveOptions{Name: locales.SettingsFileName(cx), MIME: "application/json", Data: []byte(document)}, func(saved bool, path string, err error) {
				switch {
				case err != nil:
					report("", locales.ExportFailedWrite(cx))
				case !saved:
				case path != "":
					report(locales.Exported(cx, path), "")
				default:
					report(locales.ExportedHere(cx), "")
				}
			})
		})
	}
	importFile := func() {
		clear()
		report := func(ok, failed string) {
			status.Set(ok)
			importProblem.Set(failed)
		}
		cx.PickFiles(core.PickFilesOptions{Types: []string{".json"}}, func(files []core.File, err error) {
			if err != nil || len(files) == 0 {
				return
			}
			file := files[0]
			revision := store.Revision()
			rust.Do(cx, func(ctx context.Context) error {
				data := readDocument(file)
				if data == nil {
					return errUnreadable
				}
				return client.Call(ctx, MethodImportSettings, map[string]any{"directory": dir, "expected_revision": revision, "document": string(data)}, nil)
			}, func(err error) {
				// The controls show what was imported, and after a conflict what was saved elsewhere, so the store reads the file again either way.
				store.Reload()
				switch {
				case err == errUnreadable:
					report("", locales.ImportUnreadable(cx))
				case err != nil:
					report("", importFailure(cx, err))
				default:
					report(locales.Imported(cx), "")
				}
			})
		})
	}
	return row.Group{Title: locales.FileGroup(cx), TestID: "settings-file", Note: status.Get, Rows: []core.Node{
		row.Row{Title: locales.Export(cx), Help: []string{locales.ExportHelp(cx)}, Problem: exportProblem.Get, TestID: "export",
			Control: ui.Button{Text: locales.ExportButton(cx), Variant: ui.ButtonSecondary, TestID: "export-button", OnPress: export}},
		row.Row{Title: locales.Import(cx), Help: []string{locales.ImportHelp(cx)}, Problem: importProblem.Get, TestID: "import",
			Control: ui.Button{Text: locales.ImportButton(cx), Variant: ui.ButtonSecondary, TestID: "import-button",
				Disabled: func() bool { return store.State() != prefs.Ready }, OnPress: importFile}},
	}}
}

type unreadable struct{}

func (unreadable) Error() string { return "settings file unreadable" }

var errUnreadable error = unreadable{}
