package svc

import (
	"encoding/json"
	"os"
	"runtime"
	"strings"

	"msime/core/base/hostplatform"
	"msime/core/base/pathtrust"
	"msime/core/edition"
	"msime/core/hostsurface"
	"msime/core/prefs"
	"msime/core/resources"
	"msime/core/wire"
)

// This file is the settings_capabilities area: settings.host_capabilities {platform}, what the Tauri host_capabilities command answers (crates/settings-host/src/settings.rs:106-334): HostCapabilities.ForPlatform with what the running process finds out filled in (system fonts, the OS release, the CPU architecture, on Linux the candidate panel report and the desktop environment), the Cantonese, Zhuyin and Stroke schemes narrowed to the dictionaries this install can use, and everything narrowed to the edition Init named, else the HostOptions document's. The value is written as serde_json::to_value writes the struct, keys sorted at every level. The process reads are per build target (settings_capabilities_darwin.go, settings_capabilities_linux.go, settings_capabilities_other.go). settings-host registers the method on the desktop only (register_desktop), so the area registers it where Init accepts a platform. The C export row host_capabilities, which answers ForPlatform alone, is the pure area's.

func init() {
	addArea("settings_capabilities", settingsCapabilitiesRegister)
}

// settingsCapabilitiesParams is PlatformParams (settings.rs:302-306).
type settingsCapabilitiesParams struct {
	_        Serde  `serde:"PlatformParams,deny_unknown_fields"`
	Platform string `serde:"platform"`
}

func settingsCapabilitiesRegister(c *wire.Core, d *Deps) {
	if _, ok := compiledPlatform(); !ok {
		return
	}
	// settings.rs:574-577: no flags, with the one text argument platform.
	Handle(c, Spec{Name: "settings.host_capabilities", Shape: wire.ShapeMulti, Args: []wire.Arg{{Name: "platform", Enc: wire.EncText}}}, func(r *Request) []byte {
		return settingsCapabilitiesAnswer(r, d.HostParams, d.Getenv)
	})
}

// settingsCapabilitiesAnswer is host_capabilities (settings.rs:308-322): the params as PlatformParams, the platform as HostPlatform::parse reads it ("unknown platform" otherwise), and the capabilities for the edition Init named and the HostOptions document it named.
func settingsCapabilitiesAnswer(r *Request, hostParams func() (HostParams, bool), getenv func(string) string) []byte {
	var params settingsCapabilitiesParams
	if env := r.Parse(&params); env != nil {
		return env
	}
	platform, err := hostplatform.Parse(params.Platform)
	if err != nil {
		return InvalidParams(r.Method, "unknown platform")
	}
	var ed *edition.Edition
	var document any
	hasDocument := false
	if p, ok := hostParams(); ok {
		ed = p.Edition
		if p.HostOptionsPath != "" {
			document, hasDocument = ReadHostOptions(p.HostOptionsPath)
		}
	}
	capabilities := settingsCapabilitiesFor(platform, ed, document, hasDocument, getenv)
	raw, err := capabilities.MarshalJSON()
	if err != nil {
		return internalFailure()
	}
	sorted, err := CanonicalJSON(raw)
	if err != nil {
		return internalFailure()
	}
	return OK(json.RawMessage(sorted))
}

// settingsCapabilitiesFor is capabilities (settings.rs:270-300) for this build target: the platform's capabilities, the runtime fields, the language schemes narrowed, and the edition narrowing.
func settingsCapabilitiesFor(platform hostplatform.Platform, ed *edition.Edition, document any, hasDocument bool, getenv func(string) string) hostsurface.HostCapabilities {
	c := hostsurface.ForPlatform(platform)
	// msime_host_api::system_fonts::supported() (crates/host-api/src/system_fonts.rs:37-43): every desktop target, the only ones this area registers on.
	c.SystemFonts = true
	if arch, ok := settingsCapabilitiesArch(runtime.GOARCH); ok {
		c.Arch = &arch
	}
	settingsCapabilitiesFillRuntime(&c, getenv)
	// macOS, and Windows and Linux installs that left the language dictionaries out, download them as a resource pack, so those schemes stay selectable before the download unless the lock file does not pin them; an install that ships them offers what it ships.
	downloads := runtime.GOOS == "darwin" ||
		((runtime.GOOS == "windows" || runtime.GOOS == "linux") && (!hasDocument || !settingsCapabilitiesPackaged(document)))
	if downloads {
		settingsCapabilitiesDropUnpinned(&c)
	} else {
		settingsCapabilitiesDropUninstalled(&c, document, hasDocument, runtime.GOOS == "windows")
	}
	if ed == nil && hasDocument {
		ed = edition.OfHostOptions(document)
	}
	if ed != nil {
		c.NarrowToEdition(ed)
	}
	return c
}

// settingsCapabilitiesPackaged is msime_host_api::packaged_language_dictionaries (crates/host-api/src/lib.rs:1843-1862), with recorded_bundled_resources' baseline the resource set of the document's edition (lib.rs:1890-1896).
func settingsCapabilitiesPackaged(document any) bool {
	return resources.PackagedLanguageDictionaries(document, func() (resources.ResourceSet, bool) {
		ed := edition.OfHostOptions(document)
		if ed == nil {
			return resources.ResourceSet{}, false
		}
		set, err := ed.ResourceSet()
		return set, err == nil
	})
}

// settingsCapabilitiesLanguageScheme names the dictionary-backed schemes: their scheme id and their dictionary; ok false for every other scheme, which needs no dictionary of its own.
func settingsCapabilitiesLanguageScheme(scheme prefs.InputScheme) (name, dictionary string, ok bool) {
	switch scheme {
	case prefs.InputSchemeCantonese:
		return "cantonese", resources.LanguageDictionaryCantonese, true
	case prefs.InputSchemeZhuyin:
		return "zhuyin", resources.LanguageDictionaryZhuyin, true
	case prefs.InputSchemeStroke:
		return "stroke", resources.LanguageDictionaryStroke, true
	}
	return "", "", false
}

// settingsCapabilitiesRetain is Vec::retain over the schemes, into a new slice so the platform's own list is never changed.
func settingsCapabilitiesRetain(c *hostsurface.HostCapabilities, keep func(prefs.InputScheme) bool) {
	kept := make([]prefs.InputScheme, 0, len(c.InputSchemes))
	for _, scheme := range c.InputSchemes {
		if keep(scheme) {
			kept = append(kept, scheme)
		}
	}
	c.InputSchemes = kept
}

// settingsCapabilitiesDropUnpinned is drop_unpinned_language_schemes (settings.rs:254-268): where the language dictionaries are downloaded as a resource pack, a scheme whose dictionary the lock file does not pin could never be used, so it is not offered.
func settingsCapabilitiesDropUnpinned(c *hostsurface.HostCapabilities) {
	pinned := resources.LanguageDictionaryPackSchemes()
	settingsCapabilitiesRetain(c, func(scheme prefs.InputScheme) bool {
		name, _, ok := settingsCapabilitiesLanguageScheme(scheme)
		if !ok {
			return true
		}
		for _, p := range pinned {
			if p == name {
				return true
			}
		}
		return false
	})
}

// settingsCapabilitiesDocumentString is document.get(key).and_then(Value::as_str).
func settingsCapabilitiesDocumentString(document any, key string) (string, bool) {
	object, ok := document.(map[string]any)
	if !ok {
		return "", false
	}
	value, ok := object[key].(string)
	return value, ok
}

// settingsCapabilitiesDropUninstalled is drop_uninstalled_language_schemes (settings.rs:208-252): Cantonese, Zhuyin and Stroke each need their dictionary in the directory the document names in language_dictionaries, or, with besideResources (Windows, whose runtime-options.json is written once at first run), in the language-dictionaries directory beside its absolute resources when the document names none. The directory must be absolute and the dictionary a file, following symbolic links.
func settingsCapabilitiesDropUninstalled(c *hostsurface.HostCapabilities, document any, hasDocument, besideResources bool) {
	directory, ok := "", false
	if hasDocument {
		directory, ok = settingsCapabilitiesDocumentString(document, "language_dictionaries")
		if !ok && besideResources {
			if res, isString := settingsCapabilitiesDocumentString(document, "resources"); isString && pathtrust.IsAbs(res) {
				if parent, hasParent := pathtrust.Parent(res); hasParent {
					directory, ok = pathtrust.Join(parent, resources.LanguageDictionariesDirectoryName), true
				}
			}
		}
	}
	ok = ok && pathtrust.IsAbs(directory)
	settingsCapabilitiesRetain(c, func(scheme prefs.InputScheme) bool {
		_, dictionary, isLanguage := settingsCapabilitiesLanguageScheme(scheme)
		if !isLanguage {
			return true
		}
		if !ok {
			return false
		}
		info, err := os.Stat(pathtrust.Join(directory, dictionary))
		return err == nil && info.Mode().IsRegular()
	})
}

// settingsCapabilitiesArch is std::env::consts::ARCH for a GOARCH: the names Rust gives the targets Go also builds for.
func settingsCapabilitiesArch(goarch string) (string, bool) {
	switch goarch {
	case "amd64":
		return "x86_64", true
	case "arm64":
		return "aarch64", true
	case "386":
		return "x86", true
	case "arm":
		return "arm", true
	case "riscv64":
		return "riscv64", true
	case "loong64":
		return "loongarch64", true
	case "ppc64", "ppc64le":
		return "powerpc64", true
	case "s390x":
		return "s390x", true
	case "mips", "mipsle":
		return "mips", true
	case "mips64", "mips64le":
		return "mips64", true
	case "wasm":
		return "wasm32", true
	}
	return "", false
}

// settingsCapabilitiesProductVersion is product_version_from_plist (settings.rs:108-123): the ProductVersion string of SystemVersion.plist, trimmed, when it is a release number of at most 32 bytes (digits and dots); false rather than a guess otherwise.
func settingsCapabilitiesProductVersion(plist string) (string, bool) {
	_, rest, found := strings.Cut(plist, "<key>ProductVersion</key>")
	if !found {
		return "", false
	}
	_, rest, found = strings.Cut(rest, "<string>")
	if !found {
		return "", false
	}
	value, _, found := strings.Cut(rest, "</string>")
	if !found {
		return "", false
	}
	value = strings.TrimSpace(value)
	if value == "" || len(value) > 32 {
		return "", false
	}
	for i := range len(value) {
		if (value[i] < '0' || value[i] > '9') && value[i] != '.' {
			return "", false
		}
	}
	return value, true
}
