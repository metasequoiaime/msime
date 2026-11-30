package resources

import (
	"path/filepath"
	"runtime"
	"strings"

	"msime/core/base/pathtrust"
)

// This file is the read side of the dictionary update selection that runtime_resources_ready needs: host-api's dictionary_updates::selected_resources (crates/host-api/src/dictionary_updates.rs:265-273) over client-providers' dictionary_updates::selected and directory (crates/client-providers/src/dictionary_updates.rs:301-312, :422-429). Nothing here writes: dictionary-updates/installed.json (inventory entry dictionary-updates-state) is read by languagedictsReadInstalled, as dictionary_updates::read reads it, and validated by languagedictsValidSelection.

const (
	// selectedGenerationsDirectory is the directory under dictionary-updates the downloaded generations are installed in (dictionary_updates.rs:304-306, :307-312).
	selectedGenerationsDirectory = "generations"
)

// selectedCanonicalize is std::fs::canonicalize: the absolute path with every symbolic link resolved, failing when a level does not exist. On Windows Rust answers the extended-length form (\\?\C:\... or \\?\UNC\server\share\...), which this reproduces so that a path compared with it compares as Rust's does.
func selectedCanonicalize(path string) (string, error) {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return "", err
	}
	resolved, err := filepath.EvalSymlinks(absolute)
	if err != nil {
		return "", err
	}
	if runtime.GOOS == "windows" && !strings.HasPrefix(resolved, `\\?\`) {
		if rest, ok := strings.CutPrefix(resolved, `\\`); ok {
			return `\\?\UNC\` + rest, nil
		}
		return `\\?\` + resolved, nil
	}
	return resolved, nil
}

// selectedDirectory is dictionary_updates::directory (dictionary_updates.rs:307-312): the directory the generation of set is installed in, <canonical state>/dictionary-updates/generations/<generation>. It fails when state has a symbolic link at any level, cannot be canonicalized, or set is not a valid resource set.
func selectedDirectory(state string, set ResourceSet) (string, bool) {
	if pathtrust.RejectSymlinkedComponents(state) != nil {
		return "", false
	}
	canonical, err := selectedCanonicalize(state)
	if err != nil {
		return "", false
	}
	generation, err := set.Generation()
	if err != nil {
		return "", false
	}
	return pathtrust.Join(pathtrust.Join(pathtrust.Join(canonical, languagedictsUpdatesDirectory), selectedGenerationsDirectory), generation), true
}

// selectedActive is dictionary_updates::selected (dictionary_updates.rs:422-429): the active selection of the update record when it is valid for baseline and its generation directory has no symbolic link at any level; false otherwise. It does not touch the network and does not verify the files.
func selectedActive(state string, baseline ResourceSet) (*languagedictsSelection, bool) {
	installed, ok := languagedictsReadInstalled(state)
	if !ok || installed.Active == nil {
		return nil, false
	}
	active := installed.Active
	if !languagedictsValidSelection(active, baseline) {
		return nil, false
	}
	directory, ok := selectedDirectory(state, *active.Desktop)
	if !ok || pathtrust.RejectSymlinkedComponents(directory) != nil {
		return nil, false
	}
	return active, true
}

// SelectedResources is host-api's dictionary_updates::selected_resources (dictionary_updates.rs:265-273): the generation directory and the desktop resource set of the dictionary update selected under the state root state for baseline; false when no valid update is selected. The bundled resources stay the source a failed verification falls back on; nothing is written and the files are not verified here.
func SelectedResources(state string, baseline ResourceSet) (string, ResourceSet, bool) {
	selection, ok := selectedActive(state, baseline)
	if !ok {
		return "", ResourceSet{}, false
	}
	directory, ok := selectedDirectory(state, *selection.Desktop)
	if !ok {
		return "", ResourceSet{}, false
	}
	return directory, *selection.Desktop, true
}
