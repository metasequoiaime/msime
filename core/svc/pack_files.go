package svc

import (
	"errors"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/BurntSushi/toml"
	"msime/core/base/pathtrust"
	"msime/core/base/sjson"
	"msime/core/base/text"
	"msime/core/wire"
)

const (
	packFilesRequestLimit = 65_536
	packManifestLimit     = 256 * 1024
	packMaxFiles          = 16
	packMaxNoticeBytes    = 64 * 1024
	packMaxSoundBytes     = 512 * 1024
	packMaxSoundTotal     = 4 * 1024 * 1024
	packMaxMusicBytes     = 16 * 1024 * 1024
	packMaxMusicTotal     = 64 * 1024 * 1024
	packMaxTracks         = 8
	packMaxSemitones      = 128
)

func init() { addArea("pack_files", packFilesRegister) }

type packFilesRequest struct {
	sjson.DenyUnknownFields
	StateRoot  *string `json:"state_root"`
	SoundPacks *string `json:"sound_packs"`
	Pack       string  `json:"pack"`
}

func packFilesRegister(c *wire.Core, _ *Deps) {
	Handle(c, Spec{Name: "key_sound_pack", Shape: wire.ShapeBuf, Args: []wire.Arg{{Name: "request", Enc: wire.EncJSON}}}, func(r *Request) []byte {
		return packFiles(r, false)
	})
	Handle(c, Spec{Name: "music_pack", Shape: wire.ShapeBuf, Args: []wire.Arg{{Name: "request", Enc: wire.EncJSON}}}, func(r *Request) []byte {
		return packFiles(r, true)
	})
}

func packFiles(r *Request, music bool) []byte {
	invalid := "invalid sound pack request"
	if music {
		invalid = "invalid music pack request"
	}
	if len(r.Params) == 0 || len(r.Params) > packFilesRequestLimit {
		return Err(invalid, nil)
	}
	var request packFilesRequest
	if err := sjson.Unmarshal(r.Params, &request); err != nil {
		return Err(invalid, nil)
	}
	if request.StateRoot != nil && !pathtrust.IsAbs(*request.StateRoot) || request.SoundPacks != nil && !pathtrust.IsAbs(*request.SoundPacks) {
		if music {
			return Err("music pack paths must be absolute", nil)
		}
		return Err("sound pack paths must be absolute", nil)
	}
	if !text.SafeID(request.Pack) {
		return Err("plugin is not available", nil)
	}
	directory, builtin, err := packDirectory(request, music)
	if err != nil {
		return Err(err.Error(), nil)
	}
	manifest, files, err := readPackManifest(directory)
	if err != nil {
		return Err("plugin is not available", nil)
	}
	if music {
		value, err := musicPackValue(directory, request.Pack, builtin, manifest, files)
		if err != nil {
			return Err("plugin is not available", nil)
		}
		return OK(value)
	}
	value, err := soundPackValue(directory, request.Pack, builtin, manifest, files)
	if err != nil {
		return Err("plugin is not available", nil)
	}
	return OK(value)
}

func packDirectory(request packFilesRequest, music bool) (string, bool, error) {
	builtin := packFilesBuiltinID(request.Pack, music)
	if builtin {
		if request.SoundPacks == nil {
			return "", false, errors.New("plugin is not available")
		}
		return filepath.Join(*request.SoundPacks, request.Pack), true, nil
	}
	if request.StateRoot == nil {
		return "", false, errors.New("sound packs need a state root")
	}
	kind := "sound"
	if music {
		kind = "music"
	}
	return filepath.Join(*request.StateRoot, "plugins", kind, request.Pack), false, nil
}

func packFilesBuiltinID(id string, music bool) bool {
	if music {
		return id == "msime-music-lofi" || id == "msime-music-ambient"
	}
	switch id {
	case "default", "twinkle", "msime-typewriter", "msime-bubble", "msime-8bit", "msime-woodblock", "msime-pentatonic", "msime-canon", "msime-ode-to-joy":
		return true
	default:
		return false
	}
}

func readPackManifest(directory string) (map[string]any, map[string]os.FileInfo, error) {
	if err := pathtrust.RejectSymlinkedComponents(directory); err != nil {
		return nil, nil, err
	}
	info, err := os.Lstat(directory)
	if err != nil || !info.IsDir() || info.Mode()&os.ModeSymlink != 0 {
		return nil, nil, errors.New("package directory unavailable")
	}
	entries, err := os.ReadDir(directory)
	if err != nil {
		return nil, nil, err
	}
	files := make(map[string]os.FileInfo, len(entries))
	for _, entry := range entries {
		if strings.HasPrefix(entry.Name(), ".") {
			continue
		}
		if len(files) >= packMaxFiles {
			return nil, nil, errors.New("too many files")
		}
		if !packValidFileName(entry.Name()) && entry.Name() != "plugin.toml" {
			return nil, nil, errors.New("invalid file name")
		}
		info, err := entry.Info()
		if err != nil || !info.Mode().IsRegular() || info.Mode()&os.ModeSymlink != 0 {
			return nil, nil, errors.New("invalid pack file")
		}
		files[entry.Name()] = info
	}
	manifestInfo, ok := files["plugin.toml"]
	if !ok || manifestInfo.Size() > packManifestLimit {
		return nil, nil, errors.New("manifest unavailable")
	}
	data, err := os.ReadFile(filepath.Join(directory, "plugin.toml"))
	if err != nil {
		return nil, nil, errors.New("manifest unavailable")
	}
	var manifest map[string]any
	if _, err := toml.Decode(string(data), &manifest); err != nil {
		return nil, nil, err
	}
	return manifest, files, nil
}

func packString(manifest map[string]any, key string) (string, bool) {
	value, ok := manifest[key].(string)
	return value, ok && value != ""
}

func validatePackManifest(manifest map[string]any, files map[string]os.FileInfo, id, kind string) (string, string, error) {
	schema, ok := manifest["schema_version"].(int64)
	if !ok || schema != 1 {
		return "", "", errors.New("unsupported schema version")
	}
	manifestKind, ok := packString(manifest, "kind")
	if !ok || manifestKind != kind {
		return "", "", errors.New("wrong kind")
	}
	manifestID, ok := packString(manifest, "id")
	if !ok || manifestID != id {
		return "", "", errors.New("manifest id mismatch")
	}
	name, ok := packString(manifest, "name")
	if !ok || len(name) > 80 || !text.IsBoundedText(name, 80) || strings.TrimSpace(name) == "" {
		return "", "", errors.New("invalid name")
	}
	version, ok := packString(manifest, "version")
	if !ok || len(version) > 32 || !text.IsBoundedText(version, 32) || strings.TrimSpace(version) == "" {
		return "", "", errors.New("invalid version")
	}
	license, ok := packString(manifest, "license")
	if !ok || len(license) > 64 || !text.IsBoundedText(license, 64) || strings.TrimSpace(license) == "" {
		return "", "", errors.New("invalid license")
	}
	for key, limit := range map[string]int{"author": 120, "description": 500} {
		if value, exists := manifest[key]; exists {
			textValue, ok := value.(string)
			if !ok || len(textValue) > limit || !text.IsBoundedText(textValue, limit) || strings.TrimSpace(textValue) == "" {
				return "", "", errors.New("invalid metadata")
			}
		}
	}
	for _, b := range license {
		if !(b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' || b >= '0' && b <= '9' || strings.ContainsRune(".-+() ", b)) {
			return "", "", errors.New("invalid license")
		}
	}
	if permissions, exists := manifest["permissions"]; exists {
		items, ok := permissions.([]any)
		if !ok || len(items) != 0 {
			return "", "", errors.New("invalid permissions")
		}
	}
	allowed := map[string]bool{
		"schema_version": true, "kind": true, "id": true, "name": true, "version": true,
		"license": true, "author": true, "description": true, "permissions": true,
	}
	if kind == "sound" {
		allowed["mode"], allowed["sounds"], allowed["sequence"] = true, true, true
	} else {
		allowed["music"] = true
	}
	for key := range manifest {
		if !allowed[key] {
			return "", "", errors.New("unknown manifest key")
		}
	}
	if _, ok := files["plugin.toml"]; !ok {
		return "", "", errors.New("missing manifest")
	}
	return name, license, nil
}

func packValidFileName(name string) bool {
	if name == "" || len(name) > 64 || strings.ContainsAny(name, `/\\`) || !isASCIIAlphanumeric(name[0]) {
		return false
	}
	stem := strings.ToLower(strings.SplitN(name, ".", 2)[0])
	if stem == "con" || stem == "prn" || stem == "aux" || stem == "nul" || (len(stem) == 4 && (strings.HasPrefix(stem, "com") || strings.HasPrefix(stem, "lpt")) && stem[3] >= '0' && stem[3] <= '9') {
		return false
	}
	for i := 0; i < len(name); i++ {
		b := name[i]
		if !(isASCIIAlphanumeric(b) || b == '.' || b == '-' || b == '_') {
			return false
		}
	}
	return true
}

func isASCIIAlphanumeric(b byte) bool {
	return b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' || b >= '0' && b <= '9'
}

func packAudioSignature(path, extension string) bool {
	file, err := os.Open(path)
	if err != nil {
		return false
	}
	defer file.Close()
	var header [12]byte
	if _, err := io.ReadFull(file, header[:]); err != nil {
		return false
	}
	if strings.EqualFold(extension, ".wav") {
		return string(header[:4]) == "RIFF" && string(header[8:12]) == "WAVE"
	}
	return strings.EqualFold(extension, ".ogg") && string(header[:4]) == "OggS"
}

func packCheckUnusedFiles(files map[string]os.FileInfo, used map[string]bool) error {
	for name, info := range files {
		if name == "plugin.toml" || used[name] {
			continue
		}
		ext := strings.ToLower(filepath.Ext(name))
		if ext != ".txt" && ext != ".md" {
			return errors.New("unlisted pack file")
		}
		if info.Size() > packMaxNoticeBytes {
			return errors.New("notice too large")
		}
	}
	return nil
}

func packOnlyKeys(table map[string]any, allowed ...string) bool {
	keys := make(map[string]bool, len(allowed))
	for _, key := range allowed {
		keys[key] = true
	}
	for key := range table {
		if !keys[key] {
			return false
		}
	}
	return true
}

func packFile(directory, name, extension string, files map[string]os.FileInfo, maxFileBytes, maxTotalBytes uint64, totalBytes *uint64) (string, bool) {
	if !packValidFileName(name) || !strings.EqualFold(filepath.Ext(name), extension) {
		return "", false
	}
	info, ok := files[name]
	if !ok || info.Size() <= 0 || uint64(info.Size()) > maxFileBytes {
		return "", false
	}
	*totalBytes += uint64(info.Size())
	if *totalBytes > maxTotalBytes {
		return "", false
	}
	if !packAudioSignature(filepath.Join(directory, name), extension) {
		return "", false
	}
	return filepath.Join(directory, name), true
}

func soundPackValue(directory, id string, builtin bool, manifest map[string]any, files map[string]os.FileInfo) (map[string]any, error) {
	name, license, err := validatePackManifest(manifest, files, id, "sound")
	if err != nil {
		return nil, err
	}
	mode, _ := packString(manifest, "mode")
	if mode == "" {
		mode = "keys"
	}
	if mode != "keys" && mode != "sequence" {
		return nil, errors.New("invalid sound mode")
	}
	sounds := map[string]any{"default": nil, "space": nil, "enter": nil, "backspace": nil, "commit": nil, "achievement": nil}
	used := map[string]bool{}
	var total uint64
	if table, ok := manifest["sounds"].(map[string]any); ok {
		if !packOnlyKeys(table, "default", "space", "enter", "backspace", "commit", "achievement") {
			return nil, errors.New("unknown sounds key")
		}
		for _, key := range []string{"default", "space", "enter", "backspace", "commit", "achievement"} {
			if value, ok := table[key].(string); ok {
				countedTotal := total
				if used[value] {
					countedTotal = 0
				}
				path, valid := packFile(directory, value, ".wav", files, packMaxSoundBytes, packMaxSoundTotal, &countedTotal)
				if !valid {
					return nil, errors.New("invalid sound file")
				}
				if !used[value] {
					total = countedTotal
				}
				used[value] = true
				sounds[key] = path
			}
		}
	} else if manifest["sounds"] != nil {
		return nil, errors.New("invalid sounds")
	}
	if mode == "keys" {
		if sounds["default"] == nil {
			return nil, errors.New("missing default sound")
		}
	} else if manifest["sounds"] != nil {
		return nil, errors.New("sequence cannot have sounds")
	}
	if mode == "sequence" && manifest["sounds"] != nil {
		return nil, errors.New("sequence cannot have sounds")
	}
	var sequence any
	if table, ok := manifest["sequence"].(map[string]any); ok {
		if !packOnlyKeys(table, "sample", "semitones", "advance") {
			return nil, errors.New("unknown sequence key")
		}
		sample, ok := table["sample"].(string)
		path, valid := packFile(directory, sample, ".wav", files, packMaxSoundBytes, packMaxSoundTotal, &total)
		if !ok || !valid {
			return nil, errors.New("invalid sequence sample")
		}
		used[sample] = true
		semitones, ok := table["semitones"].([]any)
		if !ok || len(semitones) == 0 || len(semitones) > packMaxSemitones {
			return nil, errors.New("invalid semitones")
		}
		values := make([]int64, 0, len(semitones))
		for _, value := range semitones {
			number, ok := value.(int64)
			if !ok || number < -24 || number > 24 {
				return nil, errors.New("invalid semitones")
			}
			values = append(values, number)
		}
		advance, _ := table["advance"].(string)
		if advance == "" {
			advance = "key"
		}
		if advance != "key" && advance != "commit" {
			return nil, errors.New("invalid sequence advance")
		}
		sequence = map[string]any{"sample": path, "semitones": values, "advance": advance}
	} else if mode == "sequence" {
		return nil, errors.New("missing sequence")
	}
	if mode == "keys" && manifest["sequence"] != nil {
		return nil, errors.New("keys mode cannot have sequence")
	}
	if err := packCheckUnusedFiles(files, used); err != nil {
		return nil, err
	}
	return map[string]any{"id": id, "name": name, "license": license, "builtin": builtin, "mode": mode, "sounds": sounds, "sequence": sequence, "max_sample_millis": 1500, "melody_idle_reset_millis": 3000}, nil
}

func musicPackValue(directory, id string, builtin bool, manifest map[string]any, files map[string]os.FileInfo) (map[string]any, error) {
	packName, license, err := validatePackManifest(manifest, files, id, "music")
	if err != nil {
		return nil, err
	}
	table, ok := manifest["music"].(map[string]any)
	if !ok {
		return nil, errors.New("missing music")
	}
	if !packOnlyKeys(table, "tracks") {
		return nil, errors.New("unknown music key")
	}
	items, ok := table["tracks"].([]any)
	if !ok || len(items) == 0 || len(items) > 8 {
		return nil, errors.New("invalid tracks")
	}
	tracks := make([]string, 0, len(items))
	var total uint64
	seen := map[string]bool{}
	used := map[string]bool{}
	for _, item := range items {
		trackName, ok := item.(string)
		if !ok || seen[trackName] {
			return nil, errors.New("invalid track")
		}
		seen[trackName] = true
		path, valid := packFile(directory, trackName, ".wav", files, packMaxMusicBytes, packMaxMusicTotal, &total)
		if !valid {
			path, valid = packFile(directory, trackName, ".ogg", files, packMaxMusicBytes, packMaxMusicTotal, &total)
		}
		if !valid {
			return nil, errors.New("invalid track")
		}
		used[trackName] = true
		tracks = append(tracks, path)
	}
	if err := packCheckUnusedFiles(files, used); err != nil {
		return nil, err
	}
	return map[string]any{"id": id, "name": packName, "license": license, "builtin": builtin, "tracks": tracks, "max_track_seconds": 900}, nil
}
