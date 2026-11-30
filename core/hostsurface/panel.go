package hostsurface

import (
	"fmt"
	"os"
	"path/filepath"
	"unicode/utf8"

	"msime/core/base/sjson"
	"msime/core/edition"
)

// CandidatePanelLimit is why a Linux desktop's candidate panel ignores the candidate font, colour and skin settings (host_surface.rs:163-175). The Linux hosts do not draw the candidate list: IBus hands it to whichever panel the desktop runs and Fcitx5 to whichever user interface it loaded, and some of those draw it their own way. The spellings are the serde snake_case names.
type CandidatePanelLimit uint8

const (
	// PanelLimitGnomeShell: GNOME Shell starts IBus with its panel disabled and draws the candidate popup itself, styled by the shell theme; it reads neither the IBus panel font nor the text attributes that carry the colours.
	PanelLimitGnomeShell CandidatePanelLimit = iota
	// PanelLimitFcitxTheme: Fcitx5's classic UI is drawing a theme the user picked, which the host never replaces, so the colours and skin do not reach it. The font still does.
	PanelLimitFcitxTheme
	// PanelLimitKimpanel: Fcitx5 hands the list to the desktop's Kimpanel, which draws it with the desktop's own font and theme.
	PanelLimitKimpanel
	// PanelLimitIbusPanel: the desktop panel IBus hands the list to (ibus-ui-gtk3 and the like) only gets the candidate text and RGB foreground and background attributes, so font and colours apply but the corner radius, border colour and an external skin's decorations cannot be drawn.
	PanelLimitIbusPanel
)

var hostsurfacePanelLimitNames = [...]string{
	PanelLimitGnomeShell: "gnome_shell",
	PanelLimitFcitxTheme: "fcitx_theme",
	PanelLimitKimpanel:   "kimpanel",
	PanelLimitIbusPanel:  "ibus_panel",
}

// String is the serde name; empty for a value outside the enum.
func (l CandidatePanelLimit) String() string {
	if int(l) < len(hostsurfacePanelLimitNames) {
		return hostsurfacePanelLimitNames[l]
	}
	return ""
}

// ParseCandidatePanelLimit reads a serde name; ok is false for anything else.
func ParseCandidatePanelLimit(name string) (CandidatePanelLimit, bool) {
	for i, known := range hostsurfacePanelLimitNames {
		if known == name {
			return CandidatePanelLimit(i), true
		}
	}
	return 0, false
}

// MarshalText writes the serde name.
func (l CandidatePanelLimit) MarshalText() ([]byte, error) {
	name := l.String()
	if name == "" {
		return nil, fmt.Errorf("hostsurface: CandidatePanelLimit %d has no name", uint8(l))
	}
	return []byte(name), nil
}

// UnmarshalText reads what serde's derived Deserialize reads from a string: exactly one of the names.
func (l *CandidatePanelLimit) UnmarshalText(data []byte) error {
	limit, ok := ParseCandidatePanelLimit(string(data))
	if !ok {
		return fmt.Errorf("unknown variant `%s`", data)
	}
	*l = limit
	return nil
}

// CandidatePanelStatusFileName is the file the running Linux host writes its candidate panel finding to, under its runtime directory.
const CandidatePanelStatusFileName = "candidate-panel.json"

// CandidatePanelStatusFile is CandidatePanelLimit::status_file (host_surface.rs:177-188): candidate-panel.json under $XDG_RUNTIME_DIR/<client directory>, the per-session directory that goes away with the session the finding describes. The client directory is the one of this process's installed Linux package (edition.LinuxPackageIdentityOrFull, msime-client for full), so it reads the copy the host of the same edition wrote. runtimeDirectory is the value of XDG_RUNTIME_DIR; empty (unset or empty, both of which Rust treats as no path) or relative yields ok false.
//
// The path is joined as Rust's PathBuf::join does, without cleaning: a separator is added only when runtimeDirectory does not already end in one.
func CandidatePanelStatusFile(runtimeDirectory string) (path string, ok bool) {
	if runtimeDirectory == "" || !filepath.IsAbs(runtimeDirectory) {
		return "", false
	}
	directory := hostsurfaceJoin(runtimeDirectory, edition.LinuxPackageIdentityOrFull().ClientDirectory)
	return hostsurfaceJoin(directory, CandidatePanelStatusFileName), true
}

// hostsurfaceJoin appends name to base the way PathBuf::push does for a relative name: one separator between them unless base already ends in one.
func hostsurfaceJoin(base, name string) string {
	if os.IsPathSeparator(base[len(base)-1]) {
		return base + name
	}
	return base + string(filepath.Separator) + name
}

// hostsurfaceStatusMember parses document as serde_json::from_str::<Value> does and returns the named member of a top-level object. ok is false when the document is not JSON, not an object or lacks the member, as Value::get finds nothing there. sjson rejects a duplicate key that serde_json would resolve to its last value; no Linux host writes one (platforms/linux candidate_panel_status_document writes each key once), and such a document reads as no report.
func hostsurfaceStatusMember(document, name string) (value any, ok bool) {
	if !utf8.ValidString(document) {
		return nil, false
	}
	var parsed any
	if err := sjson.Unmarshal([]byte(document), &parsed); err != nil {
		return nil, false
	}
	object, isObject := parsed.(map[string]any)
	if !isObject {
		return nil, false
	}
	value, ok = object[name]
	return value, ok
}

// CandidatePanelLimitFromHostStatus is CandidatePanelLimit::from_host_status (host_surface.rs:190-194): it reads the host's report, {"host": "ibus" | "fcitx5", "limit": <name> | null}. Anything else - no file, a panel that honours the settings, a name this build does not know - reads as no limit (ok false), so the page never warns on a guess.
func CandidatePanelLimitFromHostStatus(document string) (limit CandidatePanelLimit, ok bool) {
	value, ok := hostsurfaceStatusMember(document, "limit")
	if !ok {
		return 0, false
	}
	switch value := value.(type) {
	case string:
		return ParseCandidatePanelLimit(value)
	case map[string]any:
		// serde_json::from_value also reads a unit variant from its externally tagged map form, {"<name>": null}.
		if len(value) != 1 {
			return 0, false
		}
		for name, content := range value {
			if content != nil {
				return 0, false
			}
			return ParseCandidatePanelLimit(name)
		}
	}
	return 0, false
}

// LinuxNativeCanvasRenderer is linux_native_canvas_renderer (host_surface.rs:197-208): whether the running Fcitx5 host's status file says it draws the candidate window on its own native canvas in an X11 session ("renderer": "native_canvas"). Only that path can draw the expanded candidate grid, the pinyin font size and the selection appearance, so those are decided by this report rather than by platform.
func LinuxNativeCanvasRenderer(document string) bool {
	value, ok := hostsurfaceStatusMember(document, "renderer")
	if !ok {
		return false
	}
	renderer, isString := value.(string)
	return isString && renderer == "native_canvas"
}
