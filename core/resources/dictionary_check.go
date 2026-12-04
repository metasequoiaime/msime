package resources

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"msime"
	"msime/core/base/filelock"
	"msime/core/base/pathtrust"
	"msime/core/base/sjson"
	"msime/core/base/storage"
)

const (
	dictionaryDownloadPrefix = "https://github.com/metasequoiaime/msime-dictionary/releases/download/"
	dictionaryReleaseAPI     = "https://api.github.com/repos/metasequoiaime/msime-dictionary/releases?per_page=100"
	dictionaryManifestName   = "msime-dictionary-manifest.json"
)

type DictionaryUpdateStatus struct {
	_               sjson.DenyUnknownFields
	Enabled         bool    `json:"enabled"`
	Version         string  `json:"version"`
	Phase           string  `json:"phase"`
	CheckedAt       uint64  `json:"checked_at"`
	DownloadedBytes uint64  `json:"downloaded_bytes"`
	TotalBytes      uint64  `json:"total_bytes"`
	Error           *string `json:"error"`
	CanRollback     bool    `json:"can_rollback"`
	PendingRestart  bool    `json:"pending_restart"`
}

type DictionaryUpdateContext struct {
	StateRoot      string
	Resources      string
	Baseline       ResourceSet
	Languages      string
	Format         int
	OnDemand       []string
	Mirrors        []string
	Fetch          DictionaryUpdateFetch
	RangeFetch     DictionaryUpdateRangeFetch
	Now            func() time.Time
	EnabledAtStart bool
}

type DictionaryUpdateFetch func(context.Context, string) (io.ReadCloser, error)
type DictionaryUpdateRangeFetch func(context.Context, string, uint64) (io.ReadCloser, bool, error)

var (
	ErrDictionaryUpdateNetwork      = errors.New("dictionary_update_network")
	ErrDictionaryUpdateInvalid      = errors.New("dictionary_update_invalid")
	ErrDictionaryUpdateIntegrity    = errors.New("dictionary_update_integrity")
	ErrDictionaryUpdateIncompatible = errors.New("dictionary_update_incompatible")
	ErrDictionaryUpdateStorage      = errors.New("dictionary_update_storage")
	ErrDictionaryUpdateCancelled    = errors.New("dictionary_update_cancelled")
)

type dictionaryUpdateRelease struct {
	TagName    string                  `json:"tag_name"`
	Draft      bool                    `json:"draft"`
	Prerelease bool                    `json:"prerelease"`
	Assets     []dictionaryUpdateAsset `json:"assets"`
}

type dictionaryUpdateAsset struct {
	Name        string `json:"name"`
	Size        uint64 `json:"size"`
	Digest      string `json:"digest"`
	DownloadURL string `json:"browser_download_url"`
}

type dictionaryUpdateManifest struct {
	_                      sjson.DenyUnknownFields
	ManifestVersion        uint32 `json:"manifest_version"`
	Profile                string `json:"profile"`
	FormatVersion          int    `json:"format_version"`
	CustomDictionaryCommit string `json:"custom_dictionary_commit"`
	EngineCompatibility    struct {
		DictionaryFormat   int    `json:"dictionary_format"`
		JapaneseModelMagic string `json:"japanese_model_magic"`
	} `json:"engine_compatibility"`
	Licensing struct {
		IncludesUnlicensedInputs bool `json:"includes_unlicensed_inputs"`
	} `json:"licensing"`
	Files map[string]struct {
		SHA256 string `json:"sha256"`
		Size   uint64 `json:"size"`
	} `json:"files"`
}

type dictionaryUpdateSelection struct {
	_                  sjson.DenyUnknownFields
	BaselineGeneration string       `json:"baseline_generation"`
	Version            string       `json:"version"`
	Desktop            ResourceSet  `json:"desktop"`
	Languages          *ResourceSet `json:"languages"`
	BundledResources   string       `json:"bundled_resources"`
}

type dictionaryUpdateInstalled struct {
	_        sjson.DenyUnknownFields
	Active   *dictionaryUpdateSelection `json:"active"`
	Previous *dictionaryUpdateSelection `json:"previous"`
}

func CheckDictionaryUpdate(ctx context.Context, update DictionaryUpdateContext, automatic bool) (DictionaryUpdateStatus, error) {
	if update.Fetch == nil || !pathtrust.IsAbs(update.StateRoot) || update.Baseline.Validate() != nil {
		return DictionaryUpdateStatus{}, ErrDictionaryUpdateInvalid
	}
	if update.Now == nil {
		update.Now = time.Now
	}
	folder := filepath.Join(update.StateRoot, languagedictsUpdatesDirectory)
	if _, err := storage.CreateDirectoryAndCheck(folder); err != nil {
		return DictionaryUpdateStatus{}, ErrDictionaryUpdateStorage
	}
	lockFile, err := storage.OpenPrivateLockFile(filepath.Join(folder, "update.lock"))
	if err != nil {
		return DictionaryUpdateStatus{}, ErrDictionaryUpdateStorage
	}
	lock, err := filelock.TryExclusive(lockFile)
	if err != nil {
		return DictionaryUpdateStatus{}, ErrDictionaryUpdateStorage
	}
	if lock == nil {
		return dictionaryUpdateStatus(update), nil
	}
	defer lock.Release()
	status := dictionaryUpdateStatus(update)
	update.EnabledAtStart = status.Enabled
	if automatic && !dictionaryUpdateDue(status, uint64(update.Now().Unix())) {
		return status, nil
	}
	status.CheckedAt = uint64(update.Now().Unix())
	status.Phase = "checking"
	status.Error = nil
	status.DownloadedBytes = 0
	status.TotalBytes = 0
	if err := writeDictionaryUpdateStatus(folder, status); err != nil {
		return status, ErrDictionaryUpdateStorage
	}
	result, err := dictionaryPerformUpdate(ctx, update, status)
	if err != nil {
		if errors.Is(err, ErrDictionaryUpdateCancelled) {
			result.Phase = "cancelled"
			result.Error = nil
			_ = writeDictionaryUpdateStatus(folder, result)
			return result, nil
		}
		code := err.Error()
		result.Phase = "failed"
		result.Error = &code
		_ = writeDictionaryUpdateStatus(folder, result)
		return result, err
	}
	_ = CleanupRetainedDictionaryGenerations(update.StateRoot)
	_ = writeDictionaryUpdateStatus(folder, result)
	return result, nil
}

func CleanupRetainedDictionaryGenerations(state string) error {
	retained, ok := retainedDictionaryGenerations(state)
	if !ok {
		return ErrDictionaryUpdateStorage
	}
	generations := filepath.Join(state, languagedictsUpdatesDirectory, "generations")
	if storage.RejectSymlink(generations) != nil {
		return ErrDictionaryUpdateStorage
	}
	entries, err := os.ReadDir(generations)
	if os.IsNotExist(err) {
		return nil
	}
	if err != nil {
		return ErrDictionaryUpdateStorage
	}
	for _, entry := range entries {
		name := entry.Name()
		if len(name) != 64 || strings.Trim(name, "0123456789abcdef") != "" {
			continue
		}
		if _, keep := retained[name]; keep {
			continue
		}
		lockPath := filepath.Join(generations, name+".lock")
		lockFile, openErr := storage.OpenPrivateLockFile(lockPath)
		if openErr != nil {
			continue
		}
		lock, lockErr := filelock.TryExclusive(lockFile)
		if lockErr != nil || lock == nil {
			continue
		}
		_ = os.RemoveAll(filepath.Join(generations, name))
		_ = os.Remove(filepath.Join(generations, name+".json"))
		_ = os.Remove(lockPath)
		_ = lock.Release()
	}
	return nil
}

func retainedDictionaryGenerations(state string) (map[string]struct{}, bool) {
	retained := make(map[string]struct{})
	installed, ok := readDictionaryUpdateInstalled(state)
	if _, statErr := os.Stat(filepath.Join(state, languagedictsUpdatesDirectory, "installed.json")); !ok && statErr == nil {
		return nil, false
	}
	if installed != nil {
		for _, selection := range []*dictionaryUpdateSelection{installed.Active, installed.Previous} {
			if selection == nil {
				continue
			}
			if generation, err := selection.Desktop.Generation(); err == nil {
				retained[generation] = struct{}{}
			}
			if selection.Languages != nil {
				if generation, err := selection.Languages.Generation(); err == nil {
					retained[generation] = struct{}{}
				}
			}
		}
	}
	loadedPath := filepath.Join(state, languagedictsUpdatesDirectory, "loaded.json")
	if data, err := os.ReadFile(loadedPath); err == nil {
		var loaded struct {
			Resources string `json:"resources"`
		}
		if sjson.Unmarshal(data, &loaded) != nil {
			return nil, false
		}
		if name := filepath.Base(loaded.Resources); len(name) == 64 && strings.Trim(name, "0123456789abcdef") == "" {
			retained[name] = struct{}{}
		}
	} else if !os.IsNotExist(err) {
		return nil, false
	}
	return retained, true
}

func dictionaryUpdateDue(status DictionaryUpdateStatus, now uint64) bool {
	return status.Enabled && (now < status.CheckedAt || now-status.CheckedAt >= 24*60*60)
}

func dictionaryUpdateStatus(update DictionaryUpdateContext) DictionaryUpdateStatus {
	status := DictionaryUpdateStatus{Enabled: true, Version: baselineVersionText(update.Baseline)}
	folder := filepath.Join(update.StateRoot, languagedictsUpdatesDirectory)
	if data, err := os.ReadFile(filepath.Join(folder, "status.json")); err == nil {
		_ = sjson.Unmarshal(data, &status)
	}
	configEnabled := true
	if data, err := os.ReadFile(filepath.Join(folder, "config.json")); err == nil {
		var config struct {
			Enabled bool `json:"enabled"`
		}
		if sjson.Unmarshal(data, &config) == nil {
			configEnabled = config.Enabled
		}
	}
	status.Enabled = configEnabled
	if installed, ok := readDictionaryUpdateInstalled(update.StateRoot); ok && installed.Active != nil {
		status.Version = installed.Active.Version
		status.CanRollback = installed.Previous != nil
	}
	if status.Version == "" {
		status.Version = baselineVersionText(update.Baseline)
	}
	return status
}

func baselineVersionText(baseline ResourceSet) string {
	version, ok := languagedictsBaselineVersion(baseline)
	if !ok {
		return "随应用安装"
	}
	return fmt.Sprintf("dict-v%d.%d.%d", version[0], version[1], version[2])
}

func writeDictionaryUpdateStatus(folder string, status DictionaryUpdateStatus) error {
	data, err := sjson.Marshal(status)
	if err != nil {
		return err
	}
	return storage.ReplacePrivateFile(filepath.Join(folder, "status.json"), data)
}

func readDictionaryUpdateInstalled(state string) (*dictionaryUpdateInstalled, bool) {
	path := filepath.Join(state, languagedictsUpdatesDirectory, "installed.json")
	if storage.RejectSymlink(path) != nil {
		return nil, false
	}
	file, err := storage.OpenPrivateFile(path)
	if err != nil {
		return nil, false
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, 2*1024*1024+1))
	if err != nil || len(data) > 2*1024*1024 {
		return nil, false
	}
	var installed dictionaryUpdateInstalled
	if sjson.Unmarshal(data, &installed) != nil {
		return nil, false
	}
	return &installed, true
}

func dictionaryPerformUpdate(ctx context.Context, update DictionaryUpdateContext, status DictionaryUpdateStatus) (DictionaryUpdateStatus, error) {
	api, err := dictionaryFetchBytes(ctx, update.Fetch, dictionaryReleaseAPI, 16*1024*1024)
	if err != nil {
		if errors.Is(err, ErrDictionaryUpdateCancelled) {
			return status, err
		}
		return status, ErrDictionaryUpdateNetwork
	}
	var releases []dictionaryUpdateRelease
	if json.Unmarshal(api, &releases) != nil {
		return status, ErrDictionaryUpdateInvalid
	}
	for i := range releases {
		for j := i + 1; j < len(releases); j++ {
			if compareDictionaryVersions(releases[j].TagName, releases[i].TagName) > 0 {
				releases[i], releases[j] = releases[j], releases[i]
			}
		}
	}
	installed, _ := readDictionaryUpdateInstalled(update.StateRoot)
	for _, release := range releases {
		if release.Draft || release.Prerelease || !validDictionaryVersion(release.TagName) {
			continue
		}
		comparison := compareDictionaryVersions(release.TagName, status.Version)
		if comparison < 0 || (comparison == 0 && installed == nil) {
			continue
		}
		selection, err := dictionaryPlanSelection(ctx, update, release)
		if err == ErrDictionaryUpdateIncompatible {
			continue
		}
		if err != nil {
			return status, err
		}
		if installed != nil && installed.Active != nil && installed.Active.Version == selection.Version && dictionarySameGeneration(installed.Active.Desktop, selection.Desktop) {
			status.Phase = "current"
			return status, nil
		}
		return dictionaryInstallSelection(ctx, update, status, selection)
	}
	status.Phase = "current"
	return status, nil
}

func validDictionaryVersion(value string) bool {
	_, ok := languagedictsVersion(value)
	return ok
}

func compareDictionaryVersions(a, b string) int {
	va, oka := languagedictsVersion(a)
	vb, okb := languagedictsVersion(b)
	if !oka || !okb {
		return 0
	}
	for i := range va {
		if va[i] < vb[i] {
			return -1
		}
		if va[i] > vb[i] {
			return 1
		}
	}
	return 0
}

func dictionarySameGeneration(a, b ResourceSet) bool {
	left, leftErr := a.Generation()
	right, rightErr := b.Generation()
	return leftErr == nil && rightErr == nil && left == right
}

func dictionaryAsset(release dictionaryUpdateRelease, name string) (Artifact, error) {
	var found *dictionaryUpdateAsset
	for i := range release.Assets {
		if release.Assets[i].Name == name {
			if found != nil {
				return Artifact{}, ErrDictionaryUpdateInvalid
			}
			found = &release.Assets[i]
		}
	}
	if found == nil || !strings.HasPrefix(found.Digest, "sha256:") || !strings.HasPrefix(found.DownloadURL, dictionaryDownloadPrefix) {
		return Artifact{}, ErrDictionaryUpdateInvalid
	}
	expected := dictionaryDownloadPrefix + release.TagName + "/" + name
	if found.DownloadURL != expected || len(found.Digest) != len("sha256:")+64 {
		return Artifact{}, ErrDictionaryUpdateInvalid
	}
	return Artifact{Name: name, URL: expected, SHA256: found.Digest[7:], Size: found.Size}, nil
}

func dictionaryFetchBytes(ctx context.Context, fetch DictionaryUpdateFetch, url string, limit uint64) ([]byte, error) {
	if ctx.Err() != nil {
		return nil, ErrDictionaryUpdateCancelled
	}
	body, err := fetch(ctx, url)
	if err != nil {
		if ctx.Err() != nil {
			return nil, ErrDictionaryUpdateCancelled
		}
		return nil, err
	}
	defer body.Close()
	data, err := io.ReadAll(io.LimitReader(body, int64(limit)+1))
	if ctx.Err() != nil {
		return nil, ErrDictionaryUpdateCancelled
	}
	if err != nil || uint64(len(data)) > limit {
		return nil, ErrDictionaryUpdateNetwork
	}
	return data, nil
}

func dictionaryFetchVerified(ctx context.Context, fetch DictionaryUpdateFetch, artifact Artifact, mirrors []string) ([]byte, error) {
	urls := make([]string, 0, len(mirrors)+2)
	for _, mirror := range mirrors {
		if mirror != "" {
			urls = append(urls, mirror+artifact.URL)
		}
	}
	urls = append(urls, "https://dl.msime.app/gh/"+artifact.URL, artifact.URL)
	for _, url := range urls {
		if ctx.Err() != nil {
			return nil, ErrDictionaryUpdateCancelled
		}
		data, err := dictionaryFetchBytes(ctx, fetch, url, artifact.Size)
		if err != nil {
			continue
		}
		digest := sha256.Sum256(data)
		if uint64(len(data)) == artifact.Size && strings.EqualFold(hex.EncodeToString(digest[:]), artifact.SHA256) {
			return data, nil
		}
	}
	return nil, ErrDictionaryUpdateIntegrity
}

func dictionaryPlanSelection(ctx context.Context, update DictionaryUpdateContext, release dictionaryUpdateRelease) (*dictionaryUpdateSelection, error) {
	manifestArtifact, err := dictionaryAsset(release, dictionaryManifestName)
	if err != nil || manifestArtifact.Size > 2*1024*1024 {
		return nil, ErrDictionaryUpdateInvalid
	}
	manifestBytes, err := dictionaryFetchVerified(ctx, update.Fetch, manifestArtifact, update.Mirrors)
	if err != nil {
		return nil, err
	}
	var manifest dictionaryUpdateManifest
	if sjson.Unmarshal(manifestBytes, &manifest) != nil || manifest.ManifestVersion != 1 || manifest.Profile != "desktop" || manifest.FormatVersion != update.Format || manifest.EngineCompatibility.DictionaryFormat != update.Format || manifest.EngineCompatibility.JapaneseModelMagic != "MSJPDT1" || manifest.Licensing.IncludesUnlicensedInputs {
		return nil, ErrDictionaryUpdateIncompatible
	}
	desktop := update.Baseline
	desktop.SourceCommit = manifest.CustomDictionaryCommit
	desktop.Artifacts = append([]Artifact(nil), desktop.Artifacts...)
	filtered := desktop.Artifacts[:0]
	for _, artifact := range desktop.Artifacts {
		keep := true
		for _, name := range update.OnDemand {
			if artifact.Name == name {
				keep = false
				break
			}
		}
		if !keep && update.Resources != "" {
			if info, statErr := os.Stat(filepath.Join(update.Resources, artifact.Name)); statErr == nil && info.Mode().IsRegular() {
				keep = true
			}
		}
		if keep {
			filtered = append(filtered, artifact)
		}
	}
	desktop.Artifacts = filtered
	for i := range desktop.Artifacts {
		if !strings.HasPrefix(desktop.Artifacts[i].URL, dictionaryDownloadPrefix) {
			continue
		}
		incoming, assetErr := dictionaryAsset(release, desktop.Artifacts[i].Name)
		if assetErr != nil {
			return nil, assetErr
		}
		described, ok := manifest.Files[desktop.Artifacts[i].Name]
		if desktop.Artifacts[i].Name != dictionaryManifestName && (!ok || described.SHA256 != incoming.SHA256 || described.Size != incoming.Size) {
			return nil, ErrDictionaryUpdateIntegrity
		}
		desktop.Artifacts[i] = incoming
	}
	generation, err := update.Baseline.Generation()
	if err != nil {
		return nil, ErrDictionaryUpdateInvalid
	}
	selection := &dictionaryUpdateSelection{BaselineGeneration: generation, Version: release.TagName, Desktop: desktop, BundledResources: update.Resources}
	if update.Languages != "" {
		if info, statErr := os.Stat(update.Languages); statErr == nil && info.IsDir() {
			data, readErr := msime.ResourceLocks.ReadFile("resources/language-dictionaries.lock.json")
			language, decodeErr := DecodeResourceSet(data)
			if readErr != nil || decodeErr != nil {
				return nil, ErrDictionaryUpdateInvalid
			}
			language.SourceCommit = manifest.CustomDictionaryCommit
			for i := range language.Artifacts {
				incoming, assetErr := dictionaryAsset(release, language.Artifacts[i].Name)
				if assetErr != nil {
					return nil, assetErr
				}
				language.Artifacts[i] = incoming
			}
			selection.Languages = &language
		}
	}
	internal := &languagedictsSelection{BaselineGeneration: &selection.BaselineGeneration, Version: &selection.Version, Desktop: &selection.Desktop, BundledResources: &selection.BundledResources}
	if selection.Languages != nil {
		internal.Languages = selection.Languages
	}
	if !languagedictsValidSelection(internal, update.Baseline) {
		return nil, ErrDictionaryUpdateInvalid
	}
	return selection, nil
}

func dictionaryInstallSelection(ctx context.Context, update DictionaryUpdateContext, status DictionaryUpdateStatus, selection *dictionaryUpdateSelection) (DictionaryUpdateStatus, error) {
	folder := filepath.Join(update.StateRoot, languagedictsUpdatesDirectory)
	generations := filepath.Join(folder, "generations")
	if err := storage.RejectSymlink(generations); err != nil {
		return status, ErrDictionaryUpdateStorage
	}
	if err := os.MkdirAll(generations, 0o700); err != nil {
		return status, ErrDictionaryUpdateStorage
	}
	temporary, err := os.MkdirTemp(generations, ".incoming-")
	if err != nil {
		return status, ErrDictionaryUpdateStorage
	}
	defer os.RemoveAll(temporary)
	sets := []*ResourceSet{&selection.Desktop}
	if selection.Languages != nil {
		sets = append(sets, selection.Languages)
	}
	var total uint64
	for _, set := range sets {
		for _, artifact := range set.Artifacts {
			total += artifact.Size
		}
	}
	status.Phase = "downloading"
	status.TotalBytes = total
	status.DownloadedBytes = 0
	if err := writeDictionaryUpdateStatus(folder, status); err != nil {
		return status, ErrDictionaryUpdateStorage
	}
	for index, set := range sets {
		directory := filepath.Join(temporary, fmt.Sprintf("set-%d", index))
		if err := os.Mkdir(directory, 0o700); err != nil {
			return status, ErrDictionaryUpdateStorage
		}
		for _, artifact := range set.Artifacts {
			if err := dictionaryInstallArtifact(ctx, update, directory, artifact); err != nil {
				return status, err
			}
			status.DownloadedBytes += artifact.Size
			_ = writeDictionaryUpdateStatus(folder, status)
		}
	}
	for index, set := range sets {
		if err := NewResourceStore(filepath.Join(temporary, fmt.Sprintf("set-%d", index))).Verify(filepath.Join(temporary, fmt.Sprintf("set-%d", index)), *set); err != nil {
			return status, ErrDictionaryUpdateIntegrity
		}
	}
	generation, err := selection.Desktop.Generation()
	if err != nil {
		return status, ErrDictionaryUpdateInvalid
	}
	destination := filepath.Join(generations, generation)
	if err := storage.RejectSymlink(destination); err != nil {
		return status, ErrDictionaryUpdateStorage
	}
	if _, statErr := os.Lstat(destination); statErr == nil {
		if removeErr := os.RemoveAll(destination); removeErr != nil {
			return status, ErrDictionaryUpdateStorage
		}
	}
	if err := os.Rename(filepath.Join(temporary, "set-0"), destination); err != nil {
		return status, ErrDictionaryUpdateStorage
	}
	if selection.Languages != nil {
		languageGeneration, generationErr := selection.Languages.Generation()
		if generationErr != nil {
			return status, ErrDictionaryUpdateInvalid
		}
		if err := os.Rename(filepath.Join(temporary, "set-1"), filepath.Join(generations, languageGeneration)); err != nil {
			return status, ErrDictionaryUpdateStorage
		}
	}
	temporary = ""
	manifest, err := sjson.Marshal(selection)
	if err != nil || storage.ReplacePrivateFile(filepath.Join(generations, generation+".json"), manifest) != nil {
		return status, ErrDictionaryUpdateStorage
	}
	installed, _ := readDictionaryUpdateInstalled(update.StateRoot)
	next := dictionaryUpdateInstalled{Active: selection}
	if installed != nil {
		next.Previous = installed.Active
	}
	installedBytes, err := sjson.Marshal(next)
	if err != nil || storage.ReplacePrivateFile(filepath.Join(folder, "installed.json"), installedBytes) != nil {
		return status, ErrDictionaryUpdateStorage
	}
	status.Phase = "ready"
	status.Version = selection.Version
	status.CanRollback = true
	status.PendingRestart = true
	status.Error = nil
	return status, nil
}

func dictionaryInstallArtifact(ctx context.Context, update DictionaryUpdateContext, destination string, artifact Artifact) error {
	data, err := dictionarySourceBytes(ctx, update, artifact)
	if err != nil {
		return err
	}
	path := filepath.Join(destination, artifact.Name)
	if filepath.Dir(path) != destination {
		return ErrDictionaryUpdateInvalid
	}
	if err := os.WriteFile(path, data, 0o600); err != nil {
		return ErrDictionaryUpdateStorage
	}
	return nil
}

func dictionarySourceBytes(ctx context.Context, update DictionaryUpdateContext, artifact Artifact) ([]byte, error) {
	if update.EnabledAtStart && !dictionaryUpdateConfigEnabled(update.StateRoot) {
		return nil, ErrDictionaryUpdateCancelled
	}
	candidates := []string{}
	if update.Resources != "" {
		candidates = append(candidates, filepath.Join(update.Resources, artifact.Name))
	}
	if update.Languages != "" {
		candidates = append(candidates, filepath.Join(update.Languages, artifact.Name))
	}
	for _, candidate := range candidates {
		if data, err := os.ReadFile(candidate); err == nil && dictionaryBytesMatch(data, artifact) {
			return data, nil
		}
	}
	return dictionaryFetchPartial(ctx, update, artifact)
}

func dictionaryUpdateConfigEnabled(state string) bool {
	data, err := os.ReadFile(filepath.Join(state, languagedictsUpdatesDirectory, "config.json"))
	if err != nil {
		return true
	}
	var config struct {
		Enabled bool `json:"enabled"`
	}
	return sjson.Unmarshal(data, &config) == nil && config.Enabled
}

func dictionaryBytesMatch(data []byte, artifact Artifact) bool {
	digest := sha256.Sum256(data)
	return uint64(len(data)) == artifact.Size && strings.EqualFold(hex.EncodeToString(digest[:]), artifact.SHA256)
}

func dictionaryFetchPartial(ctx context.Context, update DictionaryUpdateContext, artifact Artifact) ([]byte, error) {
	folder := filepath.Join(update.StateRoot, languagedictsUpdatesDirectory, "downloads")
	if err := storage.RejectSymlink(folder); err != nil {
		return nil, ErrDictionaryUpdateStorage
	}
	if err := os.MkdirAll(folder, 0o700); err != nil {
		return nil, ErrDictionaryUpdateStorage
	}
	partial := filepath.Join(folder, artifact.SHA256+".partial")
	if err := storage.RejectSymlink(partial); err != nil {
		return nil, ErrDictionaryUpdateStorage
	}
	data, err := os.ReadFile(partial)
	if err != nil && !os.IsNotExist(err) {
		return nil, ErrDictionaryUpdateStorage
	}
	if uint64(len(data)) > artifact.Size {
		data = nil
	}
	if dictionaryBytesMatch(data, artifact) {
		_ = os.Remove(partial)
		return data, nil
	}
	urls := make([]string, 0, len(update.Mirrors)+2)
	for _, mirror := range update.Mirrors {
		if mirror != "" {
			urls = append(urls, mirror+artifact.URL)
		}
	}
	urls = append(urls, "https://dl.msime.app/gh/"+artifact.URL, artifact.URL)
	for _, url := range urls {
		if ctx.Err() != nil {
			return nil, ErrDictionaryUpdateCancelled
		}
		offset := uint64(len(data))
		var body io.ReadCloser
		var ranged bool
		if update.RangeFetch != nil {
			body, ranged, err = update.RangeFetch(ctx, url, offset)
		} else {
			body, err = update.Fetch(ctx, url)
			ranged = offset == 0
		}
		if err != nil {
			continue
		}
		if offset > 0 && ranged {
			// Continue with the existing prefix.
		} else {
			data = nil
			offset = 0
		}
		flags := os.O_CREATE | os.O_WRONLY | os.O_TRUNC
		if offset > 0 {
			flags = os.O_CREATE | os.O_WRONLY | os.O_APPEND
		}
		file, openErr := os.OpenFile(partial, flags, 0o600)
		if openErr != nil {
			body.Close()
			return nil, ErrDictionaryUpdateStorage
		}
		if offset == 0 {
			data = nil
		}
		_, copyErr := io.Copy(file, io.LimitReader(body, int64(artifact.Size-offset)+1))
		body.Close()
		file.Close()
		if copyErr != nil {
			continue
		}
		data, err = os.ReadFile(partial)
		if err != nil {
			return nil, ErrDictionaryUpdateStorage
		}
		if dictionaryBytesMatch(data, artifact) {
			_ = os.Remove(partial)
			return data, nil
		}
		if uint64(len(data)) > artifact.Size {
			data = nil
			_ = os.WriteFile(partial, nil, 0o600)
		}
	}
	return nil, ErrDictionaryUpdateIntegrity
}
