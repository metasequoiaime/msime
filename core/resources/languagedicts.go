package resources

import (
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"strconv"
	"strings"

	"msime"
	"msime/core/base/pathtrust"
	"msime/core/base/sjson"
	"msime/core/base/storage"
)

// This file is the read side the settings host needs to tell whether an install ships the Cantonese, Zhuyin and Stroke dictionaries: host-api's packaged_language_dictionaries (crates/host-api/src/lib.rs:1843-1862) with what it reaches, LanguageDictionaries::resolve without downloaded dictionaries (lib.rs:1297-1333), inside_dictionary_updates (lib.rs:1907-1916), language_dictionaries_directory (lib.rs:1968-1970), and client-providers dictionary_updates::bundled_resources with the record validation it applies (crates/client-providers/src/dictionary_updates.rs:301-445). Nothing here writes: dictionary-updates/installed.json (inventory entry dictionary-updates-state) is read as dictionary_updates::read reads it, without a lock, through storage.OpenPrivateFile after refusing a symbolic link at any level, at most 2 MiB.

// The three language dictionaries, in the order LanguageDictionaries holds them.
const (
	LanguageDictionaryCantonese = "msime-cantonese.db"
	LanguageDictionaryZhuyin    = "msime-zhuyin.db"
	LanguageDictionaryStroke    = "msime-stroke.db"
)

// LanguageDictionariesDirectoryName is the directory beside a resource bundle the language dictionaries are installed in.
const LanguageDictionariesDirectoryName = "language-dictionaries"

const (
	// languagedictsUpdatesDirectory is dictionary_updates::root's name under the state root (dictionary_updates.rs:301-303).
	languagedictsUpdatesDirectory = "dictionary-updates"
	// languagedictsInstalledFile is the update record under that directory.
	languagedictsInstalledFile = "installed.json"
	// languagedictsDocumentLimit is DOCUMENT_LIMIT (dictionary_updates.rs:20).
	languagedictsDocumentLimit = 2 * 1024 * 1024
	// languagedictsDownload is DOWNLOAD (dictionary_updates.rs:17), the release download prefix of the dictionary repository.
	languagedictsDownload = "https://github.com/metasequoiaime/msime-dictionary/releases/download/"
)

// LanguageDictionaries are the paths of the language dictionaries found, empty where one is missing (the Option fields of LanguageDictionaries, crates/engine-runtime/src/session/options.rs:450-458, without wubi_missing, which resolve always leaves false).
type LanguageDictionaries struct {
	Cantonese string
	Zhuyin    string
	Stroke    string
}

// Complete reports whether all three dictionaries were found.
func (d LanguageDictionaries) Complete() bool {
	return d.Cantonese != "" && d.Zhuyin != "" && d.Stroke != ""
}

// LanguageDictionariesDirectory is language_dictionaries_directory (lib.rs:1968-1970): the language-dictionaries directory beside resources; false when resources has no parent.
func LanguageDictionariesDirectory(resources string) (string, bool) {
	parent, ok := pathtrust.Parent(resources)
	if !ok {
		return "", false
	}
	return pathtrust.Join(parent, LanguageDictionariesDirectoryName), true
}

// languagedictsTrustedRegularFile is trusted_regular_file (lib.rs:1292-1294): no symbolic link at any level and a regular file.
func languagedictsTrustedRegularFile(path string) bool {
	if pathtrust.RejectSymlinkedComponents(path) != nil {
		return false
	}
	info, err := os.Stat(path)
	return err == nil && info.Mode().IsRegular()
}

// ResolveLanguageDictionaries is LanguageDictionaries::resolve(None, recorded) (lib.rs:1297-1326) for a caller without downloaded dictionaries: each dictionary is the file of that name in the recorded directory when the directory is absolute and the file is a trusted regular file. An empty recorded means none.
func ResolveLanguageDictionaries(recorded string) LanguageDictionaries {
	find := func(name string) string {
		if recorded == "" || !pathtrust.IsAbs(recorded) {
			return ""
		}
		path := pathtrust.Join(recorded, name)
		if !languagedictsTrustedRegularFile(path) {
			return ""
		}
		return path
	}
	return LanguageDictionaries{
		Cantonese: find(LanguageDictionaryCantonese),
		Zhuyin:    find(LanguageDictionaryZhuyin),
		Stroke:    find(LanguageDictionaryStroke),
	}
}

// PackagedLanguageDictionaries is packaged_language_dictionaries (lib.rs:1843-1862): whether the install the HostOptions document describes ships the Cantonese, Zhuyin and Stroke dictionaries, that is whether all three are in the directory its language_dictionaries records. document is the document as svc.ParseValue reads it. When that directory is a downloaded language generation under <preferences_directory>/dictionary-updates, the generation does not count: the language-dictionaries directory beside the bundled resources the update record names counts instead, and none is found when the record holds no selection valid for baseline. baseline is the resource set of the document's edition (recorded_bundled_resources, lib.rs:1890-1896); it is called only then, and false means the document names no known edition or its set cannot be read.
func PackagedLanguageDictionaries(document any, baseline func() (ResourceSet, bool)) bool {
	recorded, hasRecorded := languagedictsMember(document, "language_dictionaries")
	state, hasState := languagedictsMember(document, "preferences_directory")
	hasState = hasState && pathtrust.IsAbs(state)
	if hasRecorded && hasState && languagedictsInsideUpdates(recorded, state) {
		recorded, hasRecorded = "", false
		if set, ok := baseline(); ok {
			if bundled, ok := BundledResources(state, set); ok && pathtrust.IsAbs(bundled) && languagedictsIsDir(bundled) {
				recorded, hasRecorded = LanguageDictionariesDirectory(bundled)
			}
		}
	}
	if !hasRecorded {
		recorded = ""
	}
	return ResolveLanguageDictionaries(recorded).Complete()
}

// languagedictsMember is document.get(key).and_then(Value::as_str).
func languagedictsMember(document any, key string) (string, bool) {
	object, ok := document.(map[string]any)
	if !ok {
		return "", false
	}
	value, ok := object[key].(string)
	return value, ok
}

func languagedictsIsDir(path string) bool {
	info, err := os.Stat(path)
	return err == nil && info.IsDir()
}

// languagedictsCanonical is std::fs::canonicalize(path) falling back to path itself when it fails, as inside_dictionary_updates uses it.
func languagedictsCanonical(path string) string {
	absolute, err := filepath.Abs(path)
	if err != nil {
		return path
	}
	resolved, err := filepath.EvalSymlinks(absolute)
	if err != nil {
		return path
	}
	return resolved
}

// languagedictsStartsWith is Path::starts_with: base's components are a prefix of path's.
func languagedictsStartsWith(path, base string) bool {
	parts, prefix := pathtrust.Components(path), pathtrust.Components(base)
	if len(prefix) > len(parts) {
		return false
	}
	for i := range prefix {
		if parts[i].Kind != prefix[i].Kind || (prefix[i].Kind != pathtrust.RootDir && parts[i].Name != prefix[i].Name) {
			return false
		}
	}
	return true
}

// languagedictsInsideUpdates is inside_dictionary_updates (lib.rs:1907-1916): whether path is under state's dictionary-updates directory, comparing path and state each as written and canonicalized, so /var and /private/var on macOS are recognized as the same.
func languagedictsInsideUpdates(path, state string) bool {
	paths := []string{path, languagedictsCanonical(path)}
	for _, root := range []string{state, languagedictsCanonical(state)} {
		updates := pathtrust.Join(root, languagedictsUpdatesDirectory)
		for _, p := range paths {
			if languagedictsStartsWith(p, updates) {
				return true
			}
		}
	}
	return false
}

// languagedictsSelection is dictionary_updates::Selection (dictionary_updates.rs:60-68) as serde reads it: unknown members fail, every member but languages is required and not null.
type languagedictsSelection struct {
	_                  sjson.DenyUnknownFields
	BaselineGeneration *string      `json:"baseline_generation"`
	Version            *string      `json:"version"`
	Desktop            *ResourceSet `json:"desktop"`
	Languages          *ResourceSet `json:"languages"`
	BundledResources   *string      `json:"bundled_resources"`
}

// languagedictsInstalled is dictionary_updates::Installed (dictionary_updates.rs:70-75).
type languagedictsInstalled struct {
	_        sjson.DenyUnknownFields
	Active   *languagedictsSelection `json:"active"`
	Previous *languagedictsSelection `json:"previous"`
}

// complete reports whether the members serde requires are all there.
func (s *languagedictsSelection) complete() bool {
	return s.BaselineGeneration != nil && s.Version != nil && s.Desktop != nil && s.BundledResources != nil
}

// languagedictsReadInstalled is dictionary_updates::read::<Installed> (dictionary_updates.rs:314-323) of <state>/dictionary-updates/installed.json: no symbolic link at any level, a private regular file, at most 2 MiB, JSON that reads as the record.
func languagedictsReadInstalled(state string) (*languagedictsInstalled, bool) {
	path := pathtrust.Join(pathtrust.Join(state, languagedictsUpdatesDirectory), languagedictsInstalledFile)
	var installed languagedictsInstalled
	if !readDictionaryUpdateDocument(path, &installed) {
		return nil, false
	}
	for _, s := range []*languagedictsSelection{installed.Active, installed.Previous} {
		if s != nil && !s.complete() {
			return nil, false
		}
	}
	return &installed, true
}

func readDictionaryUpdateDocument(path string, value any) bool {
	if pathtrust.RejectSymlinkedComponents(path) != nil {
		return false
	}
	file, err := storage.OpenPrivateFile(path)
	if err != nil {
		return false
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, languagedictsDocumentLimit+1))
	return err == nil && len(data) <= languagedictsDocumentLimit && sjson.Unmarshal(data, value) == nil
}

// BundledResources is dictionary_updates::bundled_resources (dictionary_updates.rs:431-440): the bundled resources directory of the first of the update record's active and previous selections that is valid for baseline; false without a record, or when neither selection is valid.
func BundledResources(state string, baseline ResourceSet) (string, bool) {
	installed, ok := languagedictsReadInstalled(state)
	if !ok {
		return "", false
	}
	for _, s := range []*languagedictsSelection{installed.Active, installed.Previous} {
		if s != nil && languagedictsValidSelection(s, baseline) {
			return *s.BundledResources, true
		}
	}
	return "", false
}

// languagedictsVersion is version (dictionary_updates.rs:331-345): the three numbers of a dict-vX.Y.Z tag; false for anything else, a number that overflows u64 included.
func languagedictsVersion(tag string) ([3]uint64, bool) {
	var out [3]uint64
	rest, ok := strings.CutPrefix(tag, "dict-v")
	if !ok {
		return out, false
	}
	parts := strings.Split(rest, ".")
	if len(parts) != 3 {
		return out, false
	}
	for i, part := range parts {
		if part == "" || strings.TrimLeft(part, "0123456789") != "" {
			return out, false
		}
		n, err := strconv.ParseUint(part, 10, 64)
		if err != nil {
			return out, false
		}
		out[i] = n
	}
	return out, true
}

// languagedictsBaselineVersion is version(&baseline_version(baseline)) (dictionary_updates.rs:347-357): the highest dict-v tag among the baseline's download URLs; false when there is none (the tag is then 随应用安装, which is no version).
func languagedictsBaselineVersion(baseline ResourceSet) ([3]uint64, bool) {
	var best [3]uint64
	found := false
	for _, artifact := range baseline.Artifacts {
		rest, ok := strings.CutPrefix(artifact.URL, languagedictsDownload)
		if !ok {
			continue
		}
		tag, _, _ := strings.Cut(rest, "/")
		if v, ok := languagedictsVersion(tag); ok && (!found || languagedictsCompare(v, best) >= 0) {
			best, found = v, true
		}
	}
	return best, found
}

func languagedictsCompare(a, b [3]uint64) int {
	for i := range a {
		switch {
		case a[i] < b[i]:
			return -1
		case a[i] > b[i]:
			return 1
		}
	}
	return 0
}

// languagedictsOnDemand is on_demand_pack(name).is_some() (dictionary_updates.rs:359-368): the Japanese dictionary group and the Wubi table may be left out of a selection.
func languagedictsOnDemand(name string) bool {
	for _, n := range OnDemandJapaneseArtifacts {
		if n == name {
			return true
		}
	}
	for _, n := range OnDemandWubiArtifacts {
		if n == name {
			return true
		}
	}
	return false
}

// languagedictsLanguageLock is the language dictionaries lock validate_selection compares a selection's languages with (dictionary_updates.rs:405-407); false when it does not read, which fails the selection as Rust's map_err does.
func languagedictsLanguageLock() (ResourceSet, bool) {
	data, err := fs.ReadFile(msime.ResourceLocks, packsLanguageLockPath)
	if err != nil {
		return ResourceSet{}, false
	}
	set, err := DecodeResourceSet(data)
	return set, err == nil
}

// languagedictsValidSelection is validate_selection(selection, baseline).is_ok() (dictionary_updates.rs:370-421).
func languagedictsValidSelection(s *languagedictsSelection, baseline ResourceSet) bool {
	generation, err := baseline.Generation()
	if err != nil || *s.BaselineGeneration != generation {
		return false
	}
	version, ok := languagedictsVersion(*s.Version)
	if !ok {
		return false
	}
	// Rust compares Option values: no baseline version is below every version.
	if baselineVersion, ok := languagedictsBaselineVersion(baseline); ok && languagedictsCompare(version, baselineVersion) < 0 {
		return false
	}
	if !pathtrust.IsAbs(*s.BundledResources) {
		return false
	}
	if s.Desktop.Validate() != nil {
		return false
	}
	for _, file := range s.Desktop.Artifacts {
		var pinned *Artifact
		for i := range baseline.Artifacts {
			if baseline.Artifacts[i].Name == file.Name {
				pinned = &baseline.Artifacts[i]
				break
			}
		}
		if pinned == nil {
			return false
		}
		if strings.HasPrefix(pinned.URL, languagedictsDownload) {
			if file.URL != languagedictsDownload+*s.Version+"/"+file.Name {
				return false
			}
		} else if file.URL != pinned.URL || file.SHA256 != pinned.SHA256 || file.Size != pinned.Size {
			return false
		}
	}
	for _, p := range baseline.Artifacts {
		if languagedictsOnDemand(p.Name) {
			continue
		}
		present := false
		for _, a := range s.Desktop.Artifacts {
			if a.Name == p.Name {
				present = true
				break
			}
		}
		if !present {
			return false
		}
	}
	if s.Languages != nil {
		if s.Languages.Validate() != nil {
			return false
		}
		pinned, ok := languagedictsLanguageLock()
		if !ok || len(s.Languages.Artifacts) != len(pinned.Artifacts) {
			return false
		}
		for _, a := range s.Languages.Artifacts {
			known := false
			for _, p := range pinned.Artifacts {
				if p.Name == a.Name {
					known = true
					break
				}
			}
			if !known || a.URL != languagedictsDownload+*s.Version+"/"+a.Name {
				return false
			}
		}
	}
	return true
}
