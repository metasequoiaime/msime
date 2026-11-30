//go:build unix

package credentials

import (
	"errors"
	"io"
	"io/fs"
	"maps"
	"os"
	"os/exec"
	"slices"
	"strings"
	"sync"
	"unicode/utf8"

	"golang.org/x/sys/unix"

	"msime/core/base/pathtrust"
	"msime/core/base/sjson"
	"msime/core/base/storage"
	"msime/core/base/text"
	"msime/core/base/weburl"
	"msime/core/edition"
	"msime/core/prefs"
)

const (
	// maxProviderConfigBytes is MAX_PROVIDER_CONFIG_BYTES (credentials_file.rs:26): the provider's load_private_config reads at most this many bytes.
	maxProviderConfigBytes = 16 * 1024
	// maxAIProfiles is MAX_AI_PROFILES (credentials_file.rs:28): load_ai_config rejects more profiles than this.
	maxAIProfiles = 16
	// AIFile, TencentFile and VoiceFile are the three files in ConfigDirectory (credentials_file.rs:29-31).
	AIFile      = "ai-provider.json"
	TencentFile = "tencent-provider.json"
	VoiceFile   = "voice-provider.json"
	// localASRProvider is LOCAL_ASR_PROVIDER (credentials_file.rs:33), the voice provider's on-device recognition, whose file entry carries only the provider name.
	localASRProvider = "local"
	// doubaoDefaultResource is DOUBAO_DEFAULT_RESOURCE (credentials_file.rs:46).
	doubaoDefaultResource = "volc.seedasr.sauc.duration"
	// maxDoubaoField is MAX_DOUBAO_FIELD (credentials_file.rs:48).
	maxDoubaoField = 512
)

// asrProviders and polishProviders are ASR_PROVIDERS and POLISH_PROVIDERS (credentials_file.rs:35-44), the voice provider's own lists.
var (
	asrProviders    = []string{"openai", "groq", "siliconflow", "everyapi", "mistral", "bailian", "doubao"}
	polishProviders = []string{"openai", "groq", "siliconflow", "deepseek"}
)

// writeLock is WRITE_LOCK (credentials_file.rs:51): it serialises read-modify-write of the files within this process. There is no file lock, as in Rust (inventory lock kind none).
var writeLock sync.Mutex

// Error is CredentialError (credentials_file.rs:53-87); Code gives the code the settings pages map to a message (credential-utils.ts).
type Error uint8

const (
	// ErrLocation: no usable $XDG_CONFIG_HOME or $HOME.
	ErrLocation Error = iota + 1
	// ErrExisting: the existing file is not one this host or the provider would accept: wrong owner or mode, a symbolic link, too large, or not the expected JSON.
	ErrExisting
	ErrStorage
	ErrInvalidProvider
	ErrInvalidEndpoint
	ErrInvalidModel
	ErrInvalidToken
	ErrTokenRequired
	ErrTooManyProfiles
	ErrInvalidSecret
	ErrInvalidRegion
)

// Code is CredentialError::code.
func (e Error) Code() string {
	switch e {
	case ErrLocation:
		return "provider_credentials_location"
	case ErrExisting:
		return "provider_credentials_existing_invalid"
	case ErrStorage:
		return "provider_credentials_storage"
	case ErrInvalidProvider:
		return "provider_credentials_invalid_provider"
	case ErrInvalidEndpoint:
		return "provider_credentials_invalid_endpoint"
	case ErrInvalidModel:
		return "provider_credentials_invalid_model"
	case ErrInvalidToken:
		return "provider_credentials_invalid_token"
	case ErrTokenRequired:
		return "provider_credentials_token_required"
	case ErrTooManyProfiles:
		return "provider_credentials_too_many_profiles"
	case ErrInvalidSecret:
		return "provider_credentials_invalid_secret"
	case ErrInvalidRegion:
		return "provider_credentials_invalid_region"
	}
	return "provider_credentials_unknown"
}

func (e Error) Error() string { return e.Code() }

// AICredentialStatus is AiCredentialStatus (credentials_file.rs:89-95).
type AICredentialStatus struct {
	Provider string `json:"provider"`
	Endpoint string `json:"endpoint"`
	Model    string `json:"model"`
}

// TencentCredentialStatus is TencentCredentialStatus (credentials_file.rs:97-101).
type TencentCredentialStatus struct {
	Region string `json:"region"`
}

// Status is ProviderCredentialStatus (credentials_file.rs:103-115). AIInvalid and VoiceInvalid report a file the provider would refuse, so no AI provider, or no voice input, works until it is saved again or removed.
type Status struct {
	AI             []AICredentialStatus     `json:"ai"`
	AIInvalid      bool                     `json:"aiInvalid"`
	Tencent        *TencentCredentialStatus `json:"tencent"`
	TencentInvalid bool                     `json:"tencentInvalid"`
	VoiceASR       []VoiceCredentialStatus  `json:"voiceAsr"`
	VoicePolish    []VoiceCredentialStatus  `json:"voicePolish"`
	VoiceInvalid   bool                     `json:"voiceInvalid"`
}

// VoiceCredentialStatus is VoiceCredentialStatus (credentials_file.rs:117-127): a stored voice entry as the settings page may see it. Model and Endpoint are what the file holds, empty when the entry leaves them to the provider's defaults; ResourceID and AuthMode are set for Doubao recognition only.
type VoiceCredentialStatus struct {
	Provider   string  `json:"provider"`
	Model      string  `json:"model"`
	Endpoint   string  `json:"endpoint"`
	ResourceID *string `json:"resourceId"`
	AuthMode   *string `json:"authMode"`
}

// VoiceSaveResponse is VoiceSaveResponse (credentials_file.rs:129-135). ServiceUpdated is whether systemctl --user accepted enabling the voice socket unit after a save; always true after a removal, which leaves the unit alone. The file is saved either way.
type VoiceSaveResponse struct {
	Status         Status `json:"status"`
	ServiceUpdated bool   `json:"serviceUpdated"`
}

// VoiceKind is VoiceKind (credentials_file.rs:137-171).
type VoiceKind uint8

const (
	VoiceASR VoiceKind = iota
	VoicePolish
)

// ParseVoiceKind is VoiceKind::parse: the kind the settings page names, asr or polish.
func ParseVoiceKind(value string) (VoiceKind, error) {
	switch value {
	case "asr":
		return VoiceASR, nil
	case "polish":
		return VoicePolish, nil
	}
	return 0, ErrInvalidProvider
}

func (k VoiceKind) key() string {
	if k == VoiceASR {
		return "asr"
	}
	return "polish"
}

func (k VoiceKind) providers() []string {
	if k == VoiceASR {
		return asrProviders
	}
	return polishProviders
}

// maxEntries is the most entries of this kind the provider accepts: one per credential provider, plus the local recognition entry a user may have written by hand.
func (k VoiceKind) maxEntries() int {
	if k == VoiceASR {
		return len(asrProviders) + 1
	}
	return len(polishProviders)
}

// VoiceCredential is VoiceCredential (credentials_file.rs:173-184), one voice credential as the settings page submits it. A nil Token or AppKey keeps the stored value; AppKey is for Doubao's legacy console authentication only.
type VoiceCredential struct {
	Kind       VoiceKind
	Provider   string
	Endpoint   string
	Model      string
	Token      *string
	AppKey     *string
	ResourceID string
	AuthMode   string
}

// ConfigDirectory is config_directory (credentials_file.rs:258-275): $XDG_CONFIG_HOME/<client_directory> of this package's edition, resolved the way msime-linux-provider-session resolves it. A relative XDG_CONFIG_HOME is ErrLocation, not a fallback to $HOME/.config.
func ConfigDirectory() (string, error) {
	return configDirectory(os.LookupEnv, edition.LinuxPackageIdentityOrFull().ClientDirectory)
}

func configDirectory(lookup func(string) (string, bool), clientDirectory string) (string, error) {
	xdg, ok := lookup("XDG_CONFIG_HOME")
	if ok && xdg != "" && !pathtrust.IsAbs(xdg) {
		return "", ErrLocation
	}
	base, ok := configHome(xdg, lookup)
	if !ok {
		return "", ErrLocation
	}
	return pathtrust.Join(base, clientDirectory), nil
}

// configHome is config_home (credentials_file.rs:186-195): an absolute $XDG_CONFIG_HOME, else $HOME/.config with an absolute $HOME.
func configHome(xdg string, lookup func(string) (string, bool)) (string, bool) {
	if xdg != "" && pathtrust.IsAbs(xdg) {
		return xdg, true
	}
	if home, ok := lookup("HOME"); ok && pathtrust.IsAbs(home) {
		return pathtrust.Join(home, ".config"), true
	}
	return "", false
}

// document is a JSON object as serde_json::Map holds it: sjson decodes into it and writes it back with sorted keys, as serde_json without preserve_order does.
type document = map[string]any

// directoryControl runs operation on the descriptor of an opened private directory.
func directoryControl(directory *storage.Directory, operation func(fd int) error) error {
	conn, err := directory.File().SyscallConn()
	if err != nil {
		return err
	}
	var result error
	if err := conn.Control(func(fd uintptr) { result = operation(int(fd)) }); err != nil {
		return err
	}
	return result
}

// errNotPrivateFile marks what open_private_at reports as InvalidInput (credentials_file.rs:210-246): a symbolic link, or not a regular file with a single link.
var errNotPrivateFile = errors.New("private input is not a single-link regular file")

// openPrivateAt is open_private_at (credentials_file.rs:211-246): name in the private directory parent, read-only, without following a symbolic link, and only a regular file with a single link. storage.Directory.OpenFile accepts several links in a trusted directory, which the Rust reader does not, so the open is done here.
func openPrivateAt(parent, name string) (*os.File, error) {
	directory, err := storage.OpenPrivateDirectory(parent)
	if err != nil {
		if errors.Is(err, storage.ErrSymlinkDirectory) || errors.Is(err, storage.ErrNotDirectory) || errors.Is(err, storage.ErrUnsupportedPrefix) {
			return nil, errNotPrivateFile
		}
		return nil, err
	}
	defer directory.Close()
	var opened int
	err = directoryControl(directory, func(fd int) error {
		var err error
		opened, err = unix.Openat(fd, name, unix.O_RDONLY|unix.O_NOFOLLOW|unix.O_CLOEXEC|unix.O_NONBLOCK, 0)
		if errors.Is(err, unix.ELOOP) {
			return errNotPrivateFile
		}
		if err != nil {
			return &fs.PathError{Op: "openat", Path: name, Err: err}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	var status unix.Stat_t
	if err := unix.Fstat(opened, &status); err != nil {
		unix.Close(opened)
		return nil, err
	}
	if status.Mode&unix.S_IFMT != unix.S_IFREG || status.Nlink != 1 {
		unix.Close(opened)
		return nil, errNotPrivateFile
	}
	unix.SetNonblock(opened, false)
	return os.NewFile(uintptr(opened), name), nil
}

// readPrivate is read_private (credentials_file.rs:277-314): the document at path, found false when there is none. A file the provider's reader would refuse is ErrExisting rather than something to overwrite: the user may have put it there by hand.
func readPrivate(path string) (document, bool, error) {
	parent, ok := pathtrust.Parent(path)
	if !ok {
		return nil, false, ErrStorage
	}
	if storage.RejectSymlink(parent) != nil {
		return nil, false, ErrStorage
	}
	name, ok := pathtrust.FileName(path)
	if !ok {
		return nil, false, ErrStorage
	}
	file, err := openPrivateAt(parent, name)
	switch {
	case err == nil:
	case errors.Is(err, fs.ErrNotExist):
		return nil, false, nil
	case errors.Is(err, errNotPrivateFile):
		return nil, false, ErrExisting
	default:
		return nil, false, ErrStorage
	}
	defer file.Close()
	var status unix.Stat_t
	if err := fstatFile(file, &status); err != nil {
		return nil, false, ErrStorage
	}
	if status.Mode&unix.S_IFMT != unix.S_IFREG || status.Uid != uint32(os.Geteuid()) || status.Mode&0o077 != 0 || status.Size > maxProviderConfigBytes {
		return nil, false, ErrExisting
	}
	// The file can grow after the size check; the bounded read keeps a concurrent replacement from turning it into an unbounded allocation.
	contents, err := io.ReadAll(io.LimitReader(file, maxProviderConfigBytes+1))
	if err != nil {
		return nil, false, ErrStorage
	}
	if len(contents) > maxProviderConfigBytes {
		return nil, false, ErrExisting
	}
	if !utf8.Valid(contents) {
		return nil, false, ErrStorage
	}
	var value any
	if err := sjson.Unmarshal(contents, &value); err != nil {
		return nil, false, ErrExisting
	}
	object, ok := value.(map[string]any)
	if !ok {
		return nil, false, ErrExisting
	}
	return object, true, nil
}

// fstatFile is fstat(2) on an opened file, as file.metadata() is in read_private.
func fstatFile(file *os.File, status *unix.Stat_t) error {
	conn, err := file.SyscallConn()
	if err != nil {
		return err
	}
	var result error
	if err := conn.Control(func(fd uintptr) { result = unix.Fstat(int(fd), status) }); err != nil {
		return err
	}
	return result
}

// writePrivateAt is write_private_at (credentials_file.rs:317-357): value goes to <name>.new created exclusively 0600 in the opened directory (a stale one is removed first, and O_EXCL keeps a concurrent symbolic link from redirecting the create), is synced, and is renamed over name. The temporary name is the Rust writer's, so the two never leave different leftovers behind.
func writePrivateAt(directory *storage.Directory, name string, value []byte) error {
	if len(value) > maxProviderConfigBytes {
		return ErrTooManyProfiles
	}
	temporary := name + ".new"
	directory.RemoveFile(temporary)
	var created int
	err := directoryControl(directory, func(fd int) error {
		var err error
		created, err = unix.Openat(fd, temporary, unix.O_WRONLY|unix.O_CREAT|unix.O_EXCL|unix.O_CLOEXEC, 0o600)
		return err
	})
	if err != nil {
		return ErrStorage
	}
	file := os.NewFile(uintptr(created), temporary)
	_, err = file.Write(value)
	if err == nil {
		err = file.Sync()
	}
	file.Close()
	if err != nil {
		directory.RemoveFile(temporary)
		return ErrStorage
	}
	if storage.Rename(directory, temporary, directory, name) != nil {
		directory.RemoveFile(temporary)
		return ErrStorage
	}
	return nil
}

// writePrivate is write_private (credentials_file.rs:359-383): publish value (a JSON object) at path owner-only in a 0700 directory, or remove the file when value is nil. The bytes are serde_json::to_vec_pretty's and a final line feed (credentials_file.rs:369-370).
func writePrivate(path string, value any) error {
	parent, ok := pathtrust.Parent(path)
	if !ok {
		return ErrStorage
	}
	if storage.RejectSymlink(parent) != nil {
		return ErrStorage
	}
	if value == nil {
		if err := storage.RemovePrivateFile(path); err != nil && !errors.Is(err, fs.ErrNotExist) {
			return ErrStorage
		}
		return nil
	}
	encoded, err := sjson.MarshalPretty(value)
	if err != nil {
		return ErrStorage
	}
	encoded = append(encoded, '\n')
	if len(encoded) > maxProviderConfigBytes {
		return ErrTooManyProfiles
	}
	if isDirectory, err := storage.CreateDirectoryAndCheck(parent); err != nil || !isDirectory {
		return ErrStorage
	}
	directory, err := storage.OpenPrivateDirectory(parent)
	if err != nil {
		return ErrStorage
	}
	defer directory.Close()
	if directory.File().Chmod(0o700) != nil {
		return ErrStorage
	}
	name, ok := pathtrust.FileName(path)
	if !ok {
		return ErrStorage
	}
	return writePrivateAt(directory, name, encoded)
}

// trimPasted is trim_pasted (credentials_file.rs:386-388): the surrounding whitespace the provider strips before it validates.
func trimPasted(value string) string {
	return strings.Trim(value, " \t\r\n")
}

// validSecret is valid_secret (credentials_file.rs:391-396): printable ASCII, and not an obvious placeholder.
func validSecret(value string) bool {
	return value != "" && text.IsASCIIGraphic(value) && !strings.HasPrefix(value, "<") && !strings.HasPrefix(value, "FAKESECRET_")
}

// entryText is entry_text (credentials_file.rs:437-439): the string at key, empty when it is missing or not a string.
func entryText(entry document, key string) string {
	value, _ := entry[key].(string)
	return value
}

// aiEntries is ai_entries (credentials_file.rs:405-435): every AI entry in the document keyed by provider, whether it sits at the top level or under profiles. Extra keys in an entry are kept so a hand-written field survives a save.
func aiEntries(doc document) (map[string]document, error) {
	entries := map[string]document{}
	if raw, ok := doc["provider"]; ok {
		provider, ok := raw.(string)
		if !ok {
			return nil, ErrExisting
		}
		entry := maps.Clone(doc)
		delete(entry, "profiles")
		entries[provider] = entry
	}
	if raw, ok := doc["profiles"]; ok {
		profiles, ok := raw.(map[string]any)
		if !ok {
			return nil, ErrExisting
		}
		for _, provider := range slices.Sorted(maps.Keys(profiles)) {
			object, ok := profiles[provider].(map[string]any)
			if !ok {
				return nil, ErrExisting
			}
			if _, taken := entries[provider]; taken {
				return nil, ErrExisting
			}
			entry := maps.Clone(object)
			entry["provider"] = provider
			entries[provider] = entry
		}
	}
	return entries, nil
}

// validateAIEntry is validate_ai_entry (credentials_file.rs:441-459), the checks load_ai_config applies to each entry.
func validateAIEntry(entry document) error {
	provider := trimPasted(entryText(entry, "provider"))
	if provider == "" || !text.IsBoundedChars(provider, 64) {
		return ErrInvalidProvider
	}
	endpoint := trimPasted(entryText(entry, "endpoint"))
	if text.HasDisallowedControlWithOptions(endpoint, false) || !isAllowedAIEndpoint(endpoint) {
		return ErrInvalidEndpoint
	}
	model := trimPasted(entryText(entry, "model"))
	if model == "" || text.HasDisallowedControlWithOptions(model, false) {
		return ErrInvalidModel
	}
	if !validSecret(trimPasted(entryText(entry, "token"))) {
		return ErrInvalidToken
	}
	return nil
}

// aiDocument is ai_document (credentials_file.rs:461-478): {"profiles": {...}}, one shape for any number of providers, which load_ai_config reads the same as a top-level entry; nil when nothing is left.
func aiDocument(entries map[string]document) (any, error) {
	if len(entries) == 0 {
		return nil, nil
	}
	if len(entries) > maxAIProfiles {
		return nil, ErrTooManyProfiles
	}
	profiles := map[string]any{}
	for _, provider := range slices.Sorted(maps.Keys(entries)) {
		entry := entries[provider]
		if err := validateAIEntry(entry); err != nil {
			return nil, err
		}
		delete(entry, "provider")
		profiles[provider] = entry
	}
	return document{"profiles": profiles}, nil
}

// aiStatus is ai_status (credentials_file.rs:480-501).
func aiStatus(doc document) ([]AICredentialStatus, error) {
	entries, err := aiEntries(doc)
	if err != nil {
		return nil, err
	}
	if len(entries) > maxAIProfiles {
		return nil, ErrExisting
	}
	status := make([]AICredentialStatus, 0, len(entries))
	for _, provider := range slices.Sorted(maps.Keys(entries)) {
		entry := entries[provider]
		if validateAIEntry(entry) != nil {
			return nil, ErrExisting
		}
		endpoint := trimPasted(entryText(entry, "endpoint"))
		model := trimPasted(entryText(entry, "model"))
		// The preferences already read a retired Volcengine Ark model as its successor, and the online provider swaps it by the same table when it reads this file (load_ai_config); the binding reported to the settings page follows, or the page would say the credential does not match the settings above. The file itself is rewritten on the next save only.
		if provider == "volcengine" {
			if successor, ok := prefs.VolcengineSuccessorModel(endpoint, model); ok {
				model = successor
			}
		}
		status = append(status, AICredentialStatus{Provider: provider, Endpoint: endpoint, Model: model})
	}
	return status, nil
}

// tencentStatus is tencent_status (credentials_file.rs:503-524).
func tencentStatus(doc document) (*TencentCredentialStatus, error) {
	for _, key := range []string{"secret_id", "secret_key"} {
		if !validSecret(trimPasted(entryText(doc, key))) {
			return nil, ErrExisting
		}
	}
	region := ""
	if raw, ok := doc["region"]; ok {
		value, ok := raw.(string)
		if !ok || !validRegion(value) {
			return nil, ErrExisting
		}
		region = value
	}
	if region == "" {
		region = "ap-guangzhou"
	}
	return &TencentCredentialStatus{Region: region}, nil
}

// validRegion is valid_region (credentials_file.rs:526-531).
func validRegion(region string) bool {
	if len(region) > 64 {
		return false
	}
	for i := 0; i < len(region); i++ {
		b := region[i]
		if !(b >= 'a' && b <= 'z') && !(b >= '0' && b <= '9') && b != '-' {
			return false
		}
	}
	return true
}

// StatusIn is status_in (credentials_file.rs:533-570): which providers have a credential in directory, and which files the provider would refuse, without any secret.
func StatusIn(directory string) (Status, error) {
	status := Status{AI: []AICredentialStatus{}, VoiceASR: []VoiceCredentialStatus{}, VoicePolish: []VoiceCredentialStatus{}}
	switch doc, found, err := readPrivate(pathtrust.Join(directory, AIFile)); {
	case err == ErrExisting:
		status.AIInvalid = true
	case err != nil:
		return Status{}, err
	case found:
		if ai, err := aiStatus(doc); err == nil {
			status.AI = ai
		} else {
			status.AIInvalid = true
		}
	}
	switch doc, found, err := readPrivate(pathtrust.Join(directory, TencentFile)); {
	case err == ErrExisting:
		status.TencentInvalid = true
	case err != nil:
		return Status{}, err
	case found:
		if tencent, err := tencentStatus(doc); err == nil {
			status.Tencent = tencent
		} else {
			status.TencentInvalid = true
		}
	}
	switch doc, found, err := readPrivate(pathtrust.Join(directory, VoiceFile)); {
	case err == ErrExisting:
		status.VoiceInvalid = true
	case err != nil:
		return Status{}, err
	case found:
		if asr, polish, err := voiceStatus(doc); err == nil {
			status.VoiceASR, status.VoicePolish = asr, polish
		} else {
			status.VoiceInvalid = true
		}
	}
	return status, nil
}

// voiceProviderID is voice_provider_id (credentials_file.rs:572-575), the voice provider's provider_id: ASCII, compared case-insensitively.
func voiceProviderID(value string) (string, bool) {
	if !isASCII(value) {
		return "", false
	}
	return strings.ToLower(value), true
}

// voiceEntries is VoiceEntries (credentials_file.rs:577-581): the entries of one kind keyed by provider, and which of them sits in the asr / polish slot rather than under <kind>_profiles.
type voiceEntries struct {
	defaultProvider string
	hasDefault      bool
	entries         map[string]document
}

// readVoiceEntries is voice_entries (credentials_file.rs:583-623).
func readVoiceEntries(doc document, kind VoiceKind) (voiceEntries, error) {
	voice := voiceEntries{entries: map[string]document{}}
	if raw, ok := doc[kind.key()]; ok {
		object, ok := raw.(map[string]any)
		if !ok {
			return voiceEntries{}, ErrExisting
		}
		name, ok := object["provider"].(string)
		if !ok {
			return voiceEntries{}, ErrExisting
		}
		provider, ok := voiceProviderID(name)
		if !ok {
			return voiceEntries{}, ErrExisting
		}
		entry := maps.Clone(object)
		entry["provider"] = provider
		voice.entries[provider] = entry
		voice.defaultProvider, voice.hasDefault = provider, true
	}
	if raw, ok := doc[kind.key()+"_profiles"]; ok {
		profiles, ok := raw.(map[string]any)
		if !ok {
			return voiceEntries{}, ErrExisting
		}
		for _, original := range slices.Sorted(maps.Keys(profiles)) {
			provider, ok := voiceProviderID(original)
			if !ok {
				return voiceEntries{}, ErrExisting
			}
			object, ok := profiles[original].(map[string]any)
			if !ok {
				return voiceEntries{}, ErrExisting
			}
			if _, taken := voice.entries[provider]; taken {
				return voiceEntries{}, ErrExisting
			}
			entry := maps.Clone(object)
			entry["provider"] = provider
			voice.entries[provider] = entry
		}
	}
	return voice, nil
}

// doubaoAuthMode is doubao_auth_mode (credentials_file.rs:625-638), the voice provider's normalize_doubao_auth_mode: legacy, or api_key for anything else, absent and empty included.
func doubaoAuthMode(entry document) string {
	if mode, ok := entry["doubao_auth_mode"].(string); ok && asciiLower(mode) == "legacy" {
		return "legacy"
	}
	return "api_key"
}

// asciiLower is str::to_ascii_lowercase.
func asciiLower(value string) string {
	bytes := []byte(value)
	for i, b := range bytes {
		if b >= 'A' && b <= 'Z' {
			bytes[i] = b + ('a' - 'A')
		}
	}
	return string(bytes)
}

// doubaoFieldOK is doubao_field_ok (credentials_file.rs:640-642).
func doubaoFieldOK(value string) bool {
	return len(value) <= maxDoubaoField && text.IsASCIIGraphic(value)
}

// isLocalASREntry is is_local_asr_entry (credentials_file.rs:644-647): the provider's on-device recognition entry, which load_config accepts without a credential.
func isLocalASREntry(kind VoiceKind, entry document) bool {
	return kind == VoiceASR && entryText(entry, "provider") == localASRProvider
}

// validateVoiceEntry is validate_voice_entry (credentials_file.rs:649-711), the checks the voice provider's load_config applies to each entry, with its defaults for an absent endpoint or model.
func validateVoiceEntry(kind VoiceKind, entry document) error {
	if isLocalASREntry(kind, entry) {
		// Nothing to authenticate and no endpoint: the provider takes the model from each request.
		return nil
	}
	provider := entryText(entry, "provider")
	if !slices.Contains(kind.providers(), provider) {
		return ErrInvalidProvider
	}
	for _, key := range []string{"endpoint", "model", "app_key", "resource_id"} {
		if raw, ok := entry[key]; ok {
			if _, isString := raw.(string); !isString {
				return ErrExisting
			}
		}
	}
	endpoint := trimPasted(entryText(entry, "endpoint"))
	model := trimPasted(entryText(entry, "model"))
	if text.HasDisallowedControlWithOptions(endpoint, false) || text.HasDisallowedControlWithOptions(model, false) {
		return ErrInvalidEndpoint
	}
	doubao := kind == VoiceASR && provider == "doubao"
	if endpoint != "" {
		scheme := "https"
		if doubao {
			scheme = "wss"
		}
		if !voiceEndpointShape(endpoint, scheme) {
			return ErrInvalidEndpoint
		}
	}
	if doubao {
		appKey := trimPasted(entryText(entry, "app_key"))
		resourceID := doubaoDefaultResource
		if _, ok := entry["resource_id"]; ok {
			resourceID = trimPasted(entryText(entry, "resource_id"))
		}
		if !doubaoFieldOK(model) || !doubaoFieldOK(resourceID) || resourceID == "" {
			return ErrInvalidModel
		}
		if !doubaoFieldOK(appKey) || strings.HasPrefix(appKey, "<") || strings.HasPrefix(appKey, "FAKESECRET_") {
			return ErrInvalidSecret
		}
		if doubaoAuthMode(entry) == "legacy" && appKey == "" {
			return ErrTokenRequired
		}
	}
	if !validSecret(trimPasted(entryText(entry, "token"))) {
		return ErrInvalidToken
	}
	return nil
}

// voiceEndpointShape is the endpoint check of validate_voice_entry (credentials_file.rs:675-687): a URL of scheme with a non-empty host and no user name, password or fragment.
func voiceEndpointShape(endpoint, scheme string) bool {
	url, err := weburl.Parse(endpoint)
	if err != nil || url.Scheme() != scheme {
		return false
	}
	host, ok := url.Host()
	_, password := url.Password()
	_, fragment := url.Fragment()
	return ok && host != "" && url.Username() == "" && !password && !fragment
}

// voiceStatusOf is voice_status_of (credentials_file.rs:713-740).
func voiceStatusOf(kind VoiceKind, voice voiceEntries) ([]VoiceCredentialStatus, error) {
	if len(voice.entries) > kind.maxEntries() {
		return nil, ErrExisting
	}
	status := make([]VoiceCredentialStatus, 0, len(voice.entries))
	for _, provider := range slices.Sorted(maps.Keys(voice.entries)) {
		entry := voice.entries[provider]
		if validateVoiceEntry(kind, entry) != nil {
			return nil, ErrExisting
		}
		// Not a credential: the settings page has nothing to show or clear for it.
		if isLocalASREntry(kind, entry) {
			continue
		}
		item := VoiceCredentialStatus{
			Provider: provider,
			Model:    trimPasted(entryText(entry, "model")),
			Endpoint: trimPasted(entryText(entry, "endpoint")),
		}
		if kind == VoiceASR && provider == "doubao" {
			resourceID := doubaoDefaultResource
			if _, ok := entry["resource_id"]; ok {
				resourceID = trimPasted(entryText(entry, "resource_id"))
			}
			mode := doubaoAuthMode(entry)
			item.ResourceID, item.AuthMode = &resourceID, &mode
		}
		status = append(status, item)
	}
	return status, nil
}

// voiceStatus is voice_status (credentials_file.rs:744-755): load_config needs a recognition or a polishing entry in its slot; either alone is a file it accepts.
func voiceStatus(doc document) ([]VoiceCredentialStatus, []VoiceCredentialStatus, error) {
	asr, err := readVoiceEntries(doc, VoiceASR)
	if err != nil {
		return nil, nil, err
	}
	polish, err := readVoiceEntries(doc, VoicePolish)
	if err != nil {
		return nil, nil, err
	}
	if !asr.hasDefault && !polish.hasDefault {
		return nil, nil, ErrExisting
	}
	asrStatus, err := voiceStatusOf(VoiceASR, asr)
	if err != nil {
		return nil, nil, err
	}
	polishStatus, err := voiceStatusOf(VoicePolish, polish)
	if err != nil {
		return nil, nil, err
	}
	return asrStatus, polishStatus, nil
}

// placeVoiceEntries is place_voice_entries (credentials_file.rs:757-787): one kind's entries laid out the way load_config requires, one in the asr / polish slot (keeping the one that was there, else the first provider) and the rest under <kind>_profiles.
func placeVoiceEntries(doc document, kind VoiceKind, voice voiceEntries) error {
	profilesKey := kind.key() + "_profiles"
	delete(doc, kind.key())
	delete(doc, profilesKey)
	if len(voice.entries) > kind.maxEntries() {
		return ErrTooManyProfiles
	}
	providers := slices.Sorted(maps.Keys(voice.entries))
	defaultProvider, hasDefault := voice.defaultProvider, voice.hasDefault
	if _, present := voice.entries[defaultProvider]; !hasDefault || !present {
		hasDefault = len(providers) > 0
		if hasDefault {
			defaultProvider = providers[0]
		}
	}
	profiles := map[string]any{}
	for _, provider := range providers {
		entry := voice.entries[provider]
		if err := validateVoiceEntry(kind, entry); err != nil {
			return err
		}
		if hasDefault && provider == defaultProvider {
			doc[kind.key()] = entry
		} else {
			delete(entry, "provider")
			profiles[provider] = entry
		}
	}
	if len(profiles) > 0 {
		doc[profilesKey] = profiles
	}
	return nil
}

// SaveVoiceIn is save_voice_in (credentials_file.rs:789-867): store one voice credential in directory, keyed by provider and bound to the model the settings page shows (the provider only uses an entry whose model matches the request's).
func SaveVoiceIn(directory string, credential VoiceCredential) error {
	writeLock.Lock()
	defer writeLock.Unlock()
	path := pathtrust.Join(directory, VoiceFile)
	doc, found, err := readPrivate(path)
	if err != nil {
		return err
	}
	if !found {
		doc = document{}
	}
	kind := credential.Kind
	voice, err := readVoiceEntries(doc, kind)
	if err != nil {
		return err
	}
	provider, ok := voiceProviderID(trimPasted(credential.Provider))
	// On-device recognition has no credential to store.
	if !ok || !slices.Contains(kind.providers(), provider) {
		return ErrInvalidProvider
	}
	entry := voice.entries[provider]
	delete(voice.entries, provider)
	if entry == nil {
		entry = document{}
	}
	var token string
	if credential.Token != nil {
		token = trimPasted(*credential.Token)
	} else {
		token = trimPasted(entryText(entry, "token"))
	}
	if token == "" {
		return ErrTokenRequired
	}
	entry["provider"] = provider
	entry["token"] = token
	for _, field := range [...][2]string{{"endpoint", credential.Endpoint}, {"model", credential.Model}} {
		if value := trimPasted(field[1]); value == "" {
			delete(entry, field[0])
		} else {
			entry[field[0]] = value
		}
	}
	if kind == VoiceASR && provider == "doubao" {
		mode := "api_key"
		if credential.AuthMode == "legacy" {
			mode = "legacy"
		}
		entry["doubao_auth_mode"] = mode
		if mode == "legacy" {
			if credential.AppKey != nil {
				entry["app_key"] = trimPasted(*credential.AppKey)
			}
		} else {
			delete(entry, "app_key")
		}
		if resourceID := trimPasted(credential.ResourceID); resourceID == "" {
			delete(entry, "resource_id")
		} else {
			entry["resource_id"] = resourceID
		}
	} else {
		for _, key := range []string{"app_key", "resource_id", "doubao_auth_mode"} {
			delete(entry, key)
		}
	}
	if err := validateVoiceEntry(kind, entry); err != nil {
		return err
	}
	voice.entries[provider] = entry
	if err := placeVoiceEntries(doc, kind, voice); err != nil {
		if err == ErrTooManyProfiles {
			return err
		}
		return ErrExisting
	}
	// The other kind is carried over untouched, but it still has to pass: the provider rejects the whole file for one bad entry.
	other := VoicePolish
	if kind == VoicePolish {
		other = VoiceASR
	}
	otherEntries, err := readVoiceEntries(doc, other)
	if err != nil {
		return err
	}
	if _, err := voiceStatusOf(other, otherEntries); err != nil {
		return ErrExisting
	}
	return writePrivate(path, doc)
}

// ClearVoiceIn is clear_voice_in (credentials_file.rs:869-893): remove one voice credential. Either kind may go on its own, since the provider accepts a file with only recognition or only polishing entries; removing the last entry of all removes the file.
func ClearVoiceIn(directory string, kind VoiceKind, provider string) error {
	writeLock.Lock()
	defer writeLock.Unlock()
	path := pathtrust.Join(directory, VoiceFile)
	doc, found, err := readPrivate(path)
	if err != nil || !found {
		return err
	}
	voice, err := readVoiceEntries(doc, kind)
	if err != nil {
		return err
	}
	id, ok := voiceProviderID(trimPasted(provider))
	if !ok {
		return ErrInvalidProvider
	}
	if _, present := voice.entries[id]; !present {
		return nil
	}
	delete(voice.entries, id)
	if placeVoiceEntries(doc, kind, voice) != nil {
		return ErrExisting
	}
	_, hasASR := doc["asr"]
	_, hasPolish := doc["polish"]
	if !hasASR && !hasPolish {
		return writePrivate(path, nil)
	}
	return writePrivate(path, doc)
}

// SystemctlUser runs systemctl --user with args, its standard streams on the null device, and reports whether it ran and exited with status 0. It is the runner EnableVoiceService is given outside tests.
func SystemctlUser(args ...string) bool {
	return exec.Command("systemctl", append([]string{"--user"}, args...)...).Run() == nil
}

// EnableVoiceService is enable_voice_service (credentials_file.rs:895-915): enable and start this edition's voice socket unit through systemctl (normally SystemctlUser), after clearing a failed earlier start of its service so the next connection tries again. The unit is never disabled from here: without any credential the service still serves on-device recognition, and msime-linux-setup enables it for that reason.
func EnableVoiceService(systemctl func(args ...string) bool) bool {
	identity := edition.LinuxPackageIdentityOrFull()
	systemctl("reset-failed", identity.UserUnit("voice.service"))
	return systemctl("enable", "--now", identity.UserUnit("voice.socket"))
}

// SaveVoiceAndEnable is save_voice_and_enable (credentials_file.rs:917-928): store one voice credential, then enable the voice socket unit through systemctl; the answer both settings pages show after a save. The file is saved whether or not the user manager accepts the unit.
func SaveVoiceAndEnable(directory string, credential VoiceCredential, systemctl func(args ...string) bool) (VoiceSaveResponse, error) {
	if err := SaveVoiceIn(directory, credential); err != nil {
		return VoiceSaveResponse{}, err
	}
	updated := EnableVoiceService(systemctl)
	status, err := StatusIn(directory)
	if err != nil {
		return VoiceSaveResponse{}, err
	}
	return VoiceSaveResponse{Status: status, ServiceUpdated: updated}, nil
}

// ClearVoiceAndReport is clear_voice_and_report (credentials_file.rs:930-941): remove one voice credential; the answer both settings pages show after a removal, which leaves the voice unit alone.
func ClearVoiceAndReport(directory string, kind VoiceKind, provider string) (VoiceSaveResponse, error) {
	if err := ClearVoiceIn(directory, kind, provider); err != nil {
		return VoiceSaveResponse{}, err
	}
	status, err := StatusIn(directory)
	if err != nil {
		return VoiceSaveResponse{}, err
	}
	return VoiceSaveResponse{Status: status, ServiceUpdated: true}, nil
}

// SaveAIIn is save_ai_in (credentials_file.rs:943-984): store the credential for provider, bound to endpoint and model. A nil token keeps the stored one, so the user can rebind an endpoint or model without pasting the key again.
func SaveAIIn(directory, provider, endpoint, model string, token *string) error {
	writeLock.Lock()
	defer writeLock.Unlock()
	path := pathtrust.Join(directory, AIFile)
	entries := map[string]document{}
	doc, found, err := readPrivate(path)
	if err != nil {
		return err
	}
	if found {
		if entries, err = aiEntries(doc); err != nil {
			return err
		}
	}
	provider = trimPasted(provider)
	var stored string
	if token != nil {
		stored = trimPasted(*token)
	} else {
		if existing, ok := entries[provider]; ok {
			stored = trimPasted(entryText(existing, "token"))
		}
		if stored == "" {
			return ErrTokenRequired
		}
	}
	entry := entries[provider]
	delete(entries, provider)
	if entry == nil {
		entry = document{}
	}
	entry["provider"] = provider
	entry["endpoint"] = trimPasted(endpoint)
	entry["model"] = trimPasted(model)
	entry["token"] = stored
	// The new entry is validated on its own first so the error names what the user just typed rather than an older profile.
	if err := validateAIEntry(entry); err != nil {
		return err
	}
	entries[provider] = entry
	value, err := aiDocument(entries)
	if err != nil {
		if err == ErrTooManyProfiles {
			return err
		}
		return ErrExisting
	}
	return writePrivate(path, value)
}

// ClearAIIn is clear_ai_in (credentials_file.rs:986-1000).
func ClearAIIn(directory, provider string) error {
	writeLock.Lock()
	defer writeLock.Unlock()
	path := pathtrust.Join(directory, AIFile)
	doc, found, err := readPrivate(path)
	if err != nil || !found {
		return err
	}
	entries, err := aiEntries(doc)
	if err != nil {
		return err
	}
	provider = trimPasted(provider)
	if _, present := entries[provider]; !present {
		return nil
	}
	delete(entries, provider)
	value, err := aiDocument(entries)
	if err != nil {
		return ErrExisting
	}
	return writePrivate(path, value)
}

// SaveTencentIn is save_tencent_in (credentials_file.rs:1002-1037): store the Tencent Cloud credential. A nil secret keeps the stored value, so the region can change without entering both again.
func SaveTencentIn(directory string, secretID, secretKey *string, region string) error {
	writeLock.Lock()
	defer writeLock.Unlock()
	path := pathtrust.Join(directory, TencentFile)
	doc, found, err := readPrivate(path)
	if err != nil {
		return err
	}
	if !found {
		doc = document{}
	}
	for _, field := range [...]struct {
		key   string
		value *string
	}{{"secret_id", secretID}, {"secret_key", secretKey}} {
		var value string
		if field.value != nil {
			value = trimPasted(*field.value)
		} else {
			value = trimPasted(entryText(doc, field.key))
		}
		if value == "" {
			return ErrTokenRequired
		}
		if !validSecret(value) {
			return ErrInvalidSecret
		}
		doc[field.key] = value
	}
	region = strings.TrimSpace(region)
	if !validRegion(region) {
		return ErrInvalidRegion
	}
	if region == "" {
		delete(doc, "region")
	} else {
		doc["region"] = region
	}
	return writePrivate(path, doc)
}

// ClearTencentIn is clear_tencent_in (credentials_file.rs:1039-1047). A file this host would not have written is refused rather than deleted: the user put it there.
func ClearTencentIn(directory string) error {
	writeLock.Lock()
	defer writeLock.Unlock()
	path := pathtrust.Join(directory, TencentFile)
	if _, _, err := readPrivate(path); err != nil {
		return err
	}
	return writePrivate(path, nil)
}
