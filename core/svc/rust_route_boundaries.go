package svc

import (
	"context"
	"crypto/ecdh"
	"crypto/hmac"
	"crypto/sha256"
	"encoding/base64"
	"encoding/binary"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"
	"time"

	"msime/core/base/pathtrust"
	"msime/core/base/serde"
	"msime/core/base/sjson"
	"msime/core/base/storage"
	"msime/core/clipboard/webdav"
	"msime/core/netx"
	"msime/core/router"
	"msime/core/wire"
)

const (
	communityRequestLimit       = 9_000_000
	dictionarySyncRequestLimit  = 2 * 1024 * 1024
	cloudClipboardRelayLimit    = 131_072
	userWordsMirrorRequestLimit = MaxHostOptionsBytes + 64*1024
)

func init() { addArea("rust_route_boundaries", rustRouteBoundariesRegister) }

func rustRouteBoundariesRegister(c *wire.Core, d *Deps) {
	Handle(c, Spec{
		Name:  "community",
		Flags: FlagJobAllowed | FlagAcceptsStore,
		Shape: wire.ShapeBuf,
		Args:  []wire.Arg{{Name: "request", Enc: wire.EncJSON}},
	}, func(r *Request) []byte { return communityCall(r, d) })
	Handle(c, Spec{
		Name:  "dictionary_sync",
		Flags: FlagJobRequired,
		Shape: wire.ShapeBuf,
		Args:  []wire.Arg{{Name: "request", Enc: wire.EncJSON}},
	}, func(r *Request) []byte {
		return dictionarySyncBoundary(r, d)
	})
	Handle(c, Spec{
		Name:  "user_words_mirror",
		Shape: wire.ShapeBuf,
		Args:  []wire.Arg{{Name: "request", Enc: wire.EncJSON}},
	}, func(r *Request) []byte {
		return userWordsMirrorCall(r, d)
	})
}

type dictionarySyncBoundaryRequest struct {
	HostOptions      json.RawMessage `json:"host_options"`
	AccountDirectory string          `json:"account_directory"`
	Action           json.RawMessage `json:"action"`
	CreateIdentity   *bool           `json:"create_identity"`
}

type dictionarySyncRunAction struct {
	_                sjson.DenyUnknownFields
	Operation        string `json:"operation"`
	Trigger          string `json:"trigger"`
	ConfirmDeletions bool   `json:"confirm_deletions"`
	RestoreDeletions bool   `json:"restore_deletions"`
}

type dictionarySyncDeviceAction struct {
	_         sjson.DenyUnknownFields
	Operation string `json:"operation"`
	DeviceID  string `json:"device_id"`
}

type dictionarySyncSimpleAction struct {
	_         sjson.DenyUnknownFields
	Operation string `json:"operation"`
}

func dictionarySyncActionValid(raw []byte) bool {
	var object map[string]json.RawMessage
	if sjson.Unmarshal(raw, &object) != nil || object == nil {
		return false
	}
	var operation string
	if sjson.Unmarshal(object["operation"], &operation) != nil {
		return false
	}
	switch operation {
	case "probe":
		var action dictionarySyncProbeAction
		return sjson.Unmarshal(raw, &action) == nil && action.Operation == operation
	case "run":
		var action dictionarySyncRunAction
		if sjson.Unmarshal(raw, &action) != nil || action.Operation != operation {
			return false
		}
		switch action.Trigger {
		case "local_change", "opened", "periodic", "manual":
			return true
		default:
			return false
		}
	case "approve", "reject", "remove":
		var action dictionarySyncDeviceAction
		return sjson.Unmarshal(raw, &action) == nil && action.Operation == operation && dictionarySyncLowerHex(action.DeviceID, 32)
	case "status", "devices", "reset", "restart":
		var action dictionarySyncSimpleAction
		return sjson.Unmarshal(raw, &action) == nil && action.Operation == operation
	default:
		return false
	}
}

type dictionarySyncProbeAction struct {
	_           sjson.DenyUnknownFields
	Operation   string `json:"operation"`
	URL         string `json:"url"`
	Username    string `json:"username"`
	Password    string `json:"password"`
	TrustRemote bool   `json:"trust_remote"`
}

func dictionarySyncProbe(r *Request, network *netx.Service, directory string, action dictionarySyncProbeAction) []byte {
	if action.URL == "" || action.Username == "" || action.Password == "" {
		return Err("invalid_dictionary_sync", nil)
	}
	if err := webdav.ProbeDictionary(r.Ctx, network, action.URL, action.Username, action.Password); err != nil {
		return Err(dictionarySyncProbeError(err), nil)
	}
	if action.TrustRemote {
		if err := dictionarySyncTrustRemote(directory); err != nil {
			return Err("dictionary_sync_storage", nil)
		}
	}
	return OK(map[string]any{})
}

func dictionarySyncProbeError(err error) string {
	var codeError *webdav.CodeError
	if errors.As(err, &codeError) {
		switch codeError.Code {
		case "relay_not_configured":
			return "dictionary_sync_not_configured"
		case "invalid_cloud_clipboard":
			return "invalid_dictionary_sync"
		case "relay_unauthorized":
			return "dictionary_sync_unauthorized"
		case "webdav_unsupported":
			return "dictionary_sync_unsupported"
		case "relay_storage":
			return "dictionary_sync_storage"
		default:
			return "dictionary_sync_unavailable"
		}
	}
	return "dictionary_sync_unavailable"
}

func dictionarySyncBoundary(r *Request, d *Deps) []byte {
	if len(r.Params) == 0 || len(r.Params) > dictionarySyncRequestLimit {
		return Err("invalid_dictionary_sync", nil)
	}
	var request dictionarySyncBoundaryRequest
	if sjson.Unmarshal(r.Params, &request) != nil || len(request.HostOptions) == 0 || string(request.HostOptions) == "null" || len(request.Action) == 0 || string(request.Action) == "null" || len(request.AccountDirectory) > 16*1024 || !pathtrust.IsAbs(request.AccountDirectory) {
		return Err("invalid_dictionary_sync", nil)
	}
	if !dictionarySyncActionValid(request.Action) {
		return Err("invalid_dictionary_sync", nil)
	}
	var action dictionarySyncProbeAction
	if sjson.Unmarshal(request.Action, &action) == nil && action.Operation == "probe" {
		return dictionarySyncProbe(r, d.Network, request.AccountDirectory, action)
	}
	if action.Operation == "status" {
		if answer, handled := dictionarySyncEmptyStatus(request); handled {
			return answer
		}
		if answer, handled := dictionarySyncLocalStateStatus(request, dictionarySyncNowMS(d)); handled {
			return answer
		}
	}
	var runAction dictionarySyncRunAction
	if sjson.Unmarshal(request.Action, &runAction) == nil && runAction.Operation == "run" && request.CreateIdentity != nil && !*request.CreateIdentity {
		if answer, handled := dictionarySyncMissingIdentity(request, runAction, dictionarySyncNowMS(d)); handled {
			return answer
		}
	}
	if request.CreateIdentity != nil && !*request.CreateIdentity && dictionarySyncKeystoreMissingOrInvalid(request) {
		var identityAction struct {
			Operation string `json:"operation"`
		}
		if sjson.Unmarshal(request.Action, &identityAction) == nil {
			switch identityAction.Operation {
			case "devices", "approve", "reject", "remove", "reset", "restart":
				return Err("clipboard_identity_missing", nil)
			}
		}
	}
	if d.Rust == nil {
		return Err(wire.CodeHostUnavailable, nil)
	}
	answer, err := d.Rust.Call(context.WithoutCancel(r.Ctx), r.Method, r.Params)
	if err != nil {
		return Err(wire.CodeHostUnavailable, nil)
	}
	return answer
}

func rustJSONBoundary(r *Request, rust router.Caller, limit int, invalid string) []byte {
	if len(r.Params) == 0 || len(r.Params) > limit {
		return Err(invalid, nil)
	}
	var object map[string]json.RawMessage
	if sjson.Unmarshal(r.Params, &object) != nil || object == nil {
		return Err(invalid, nil)
	}
	if rust == nil {
		return Err(wire.CodeHostUnavailable, nil)
	}
	answer, err := rust.Call(context.WithoutCancel(r.Ctx), r.Method, r.Params)
	if err != nil {
		return Err(wire.CodeHostUnavailable, nil)
	}
	return answer
}

func dictionarySyncOptionsConfigured(request dictionarySyncBoundaryRequest) bool {
	var options dictionaryHostOptions
	return serde.Parse(request.HostOptions, &options) == nil && options.APIVersion == 1 && options.Preferences.Validate() == nil && options.Preferences.DictionarySyncWebDav.Validate() && options.Preferences.DictionarySyncWebDav.IsConfigured()
}

func dictionarySyncFilesAbsent(directory string) bool {
	if err := storage.RejectSymlink(directory); err != nil {
		return false
	}
	for _, name := range []string{"dictionary-sync-state", "cloud-clipboard-relay-keystore"} {
		_, err := os.Lstat(filepath.Join(directory, name))
		if err == nil || !os.IsNotExist(err) {
			return false
		}
	}
	return true
}

func dictionarySyncEmptyStatus(request dictionarySyncBoundaryRequest) ([]byte, bool) {
	if !dictionarySyncOptionsConfigured(request) {
		var raw dictionaryHostOptions
		if serde.Parse(request.HostOptions, &raw) == nil && raw.APIVersion == 1 && raw.Preferences.Validate() == nil && raw.Preferences.DictionarySyncWebDav.IsZero() {
			return Err("dictionary_sync_not_configured", nil), true
		}
		return nil, false
	}
	if !dictionarySyncFilesAbsent(request.AccountDirectory) {
		return nil, false
	}
	return OK(dictionarySyncEmptyStatusValue()), true
}

func dictionarySyncMissingIdentity(request dictionarySyncBoundaryRequest, action dictionarySyncRunAction, nowMS uint64) ([]byte, bool) {
	if action.Trigger != "local_change" && action.Trigger != "periodic" && action.Trigger != "opened" && action.Trigger != "manual" {
		return nil, false
	}
	if !dictionarySyncOptionsConfigured(request) || !dictionarySyncKeystoreMissingOrInvalid(request) {
		return nil, false
	}
	status := dictionarySyncEmptyStatusValue()
	if value, handled := dictionarySyncLocalStateValue(request, nowMS); handled {
		status = value
	}
	return OK(map[string]any{
		"network": false, "error": "clipboard_identity_missing", "next_check_ms": 30 * 60 * 1000,
		"status": status,
	}), true
}

type dictionarySyncStoredKeystore struct {
	_sjson   sjson.DenyUnknownFields
	Relay    string `json:"relay"`
	Space    string `json:"space"`
	Keystore string `json:"keystore"`
}

type dictionarySyncRelayCache struct {
	_sjson sjson.DenyUnknownFields
	Relay  string          `json:"relay"`
	Space  string          `json:"space"`
	Ledger json.RawMessage `json:"ledger"`
}

type dictionarySyncCacheLedger struct {
	_sjson sjson.DenyUnknownFields
	State  dictionarySyncCacheState `json:"state"`
}

type dictionarySyncCacheState struct {
	_sjson  sjson.DenyUnknownFields
	KeyID   *string                     `json:"key_id"`
	Devices []dictionarySyncCacheDevice `json:"devices"`
}

type dictionarySyncCacheDevice struct {
	_sjson   sjson.DenyUnknownFields
	DeviceID string `json:"device_id"`
}

type dictionarySyncIdentity struct {
	DeviceID string
	Code     string
	Approved bool
}

func dictionarySyncKeystoreMissingOrInvalid(request dictionarySyncBoundaryRequest) bool {
	if err := storage.RejectSymlink(request.AccountDirectory); err != nil {
		return false
	}
	private, err := storage.OpenPrivateDirectory(request.AccountDirectory)
	if err != nil {
		return false
	}
	defer private.Close()
	file, err := private.OpenFile("cloud-clipboard-relay-keystore")
	if err != nil {
		return os.IsNotExist(err)
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || info.Size() > 8192 {
		return true
	}
	data, err := io.ReadAll(io.LimitReader(file, 8193))
	if err != nil || len(data) > 8192 {
		return true
	}
	var stored dictionarySyncStoredKeystore
	if sjson.Unmarshal(data, &stored) != nil {
		return true
	}
	var options dictionaryHostOptions
	if serde.Parse(request.HostOptions, &options) != nil {
		return false
	}
	configURL := strings.TrimRight(options.Preferences.DictionarySyncWebDav.URL, "/")
	digest := sha256.New()
	digest.Write([]byte("webdav\x00"))
	digest.Write([]byte(configURL))
	digest.Write([]byte("\x00"))
	digest.Write([]byte(options.Preferences.DictionarySyncWebDav.Username))
	space := hex.EncodeToString(digest.Sum(nil)[:16])
	return stored.Relay != configURL || stored.Space != space || !dictionarySyncKeystoreValid(stored.Keystore)
}

func dictionarySyncKeystoreValid(value string) bool {
	parts := strings.Split(value, ".")
	if len(parts) != 2 && len(parts) != 4 || parts[0] != "v1" {
		return false
	}
	secret, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil || len(secret) != 32 {
		return false
	}
	if len(parts) == 2 {
		return true
	}
	if !dictionarySyncLowerHex(parts[2], 32) {
		return false
	}
	key, err := base64.RawURLEncoding.DecodeString(parts[3])
	if err != nil || len(key) != 32 {
		return false
	}
	extract := hmac.New(sha256.New, make([]byte, sha256.Size))
	_, _ = extract.Write(key)
	prk := extract.Sum(nil)
	expand := hmac.New(sha256.New, prk)
	_, _ = expand.Write([]byte("msime-clipboard-v1-key-id"))
	_, _ = expand.Write([]byte{1})
	derived := expand.Sum(nil)[:16]
	return hmac.Equal([]byte(parts[2]), []byte(hex.EncodeToString(derived)))
}

func dictionarySyncIdentityFromKeystore(value string) (dictionarySyncIdentity, bool) {
	parts := strings.Split(value, ".")
	if len(parts) != 2 && len(parts) != 4 || parts[0] != "v1" {
		return dictionarySyncIdentity{}, false
	}
	secret, err := base64.RawURLEncoding.DecodeString(parts[1])
	if err != nil || len(secret) != 32 {
		return dictionarySyncIdentity{}, false
	}
	private, err := ecdh.X25519().NewPrivateKey(secret)
	if err != nil {
		return dictionarySyncIdentity{}, false
	}
	public := private.PublicKey().Bytes()
	digest := sha256.Sum256(public)
	codeDigest := sha256.Sum256(append([]byte("msime-clipboard-v1-code"), public...))
	codeNumber := binary.BigEndian.Uint64(codeDigest[:8]) % 10_000_000_000_000_000
	identity := dictionarySyncIdentity{
		DeviceID: hex.EncodeToString(digest[:16]),
		Code:     fmt.Sprintf("%04d %04d %04d %04d", codeNumber/1_000_000_000_000, codeNumber/100_000_000%10_000, codeNumber/10_000%10_000, codeNumber%10_000),
	}
	if len(parts) == 4 && dictionarySyncKeystoreValid(value) {
		identity.Approved = true
	}
	return identity, true
}

func dictionarySyncLocalIdentity(request dictionarySyncBoundaryRequest) (dictionarySyncIdentity, bool) {
	private, err := storage.OpenPrivateDirectory(request.AccountDirectory)
	if err != nil {
		return dictionarySyncIdentity{}, false
	}
	defer private.Close()
	file, err := private.OpenFile("cloud-clipboard-relay-keystore")
	if err != nil {
		return dictionarySyncIdentity{}, false
	}
	defer file.Close()
	data, err := io.ReadAll(io.LimitReader(file, 8193))
	if err != nil || len(data) > 8192 {
		return dictionarySyncIdentity{}, false
	}
	var stored dictionarySyncStoredKeystore
	if sjson.Unmarshal(data, &stored) != nil {
		return dictionarySyncIdentity{}, false
	}
	var options dictionaryHostOptions
	if serde.Parse(request.HostOptions, &options) != nil {
		return dictionarySyncIdentity{}, false
	}
	configURL := strings.TrimRight(options.Preferences.DictionarySyncWebDav.URL, "/")
	digest := sha256.New()
	digest.Write([]byte("webdav\x00"))
	digest.Write([]byte(configURL))
	digest.Write([]byte("\x00"))
	digest.Write([]byte(options.Preferences.DictionarySyncWebDav.Username))
	space := hex.EncodeToString(digest.Sum(nil)[:16])
	if stored.Relay != configURL || stored.Space != space {
		return dictionarySyncIdentity{}, false
	}
	identity, ok := dictionarySyncIdentityFromKeystore(stored.Keystore)
	if !ok {
		return dictionarySyncIdentity{}, false
	}
	cacheFile, err := private.OpenFile("cloud-clipboard-webdav-state")
	if err != nil {
		return dictionarySyncIdentity{}, false
	}
	defer cacheFile.Close()
	cacheBytes, err := io.ReadAll(io.LimitReader(cacheFile, 4<<20+1))
	if err != nil || len(cacheBytes) > 4<<20 {
		return dictionarySyncIdentity{}, false
	}
	var cache dictionarySyncRelayCache
	if sjson.Unmarshal(cacheBytes, &cache) != nil || cache.Relay != configURL || cache.Space != space {
		return dictionarySyncIdentity{}, false
	}
	var ledger dictionarySyncCacheLedger
	if sjson.Unmarshal(cache.Ledger, &ledger) != nil {
		return dictionarySyncIdentity{}, false
	}
	for _, device := range ledger.State.Devices {
		if device.DeviceID == identity.DeviceID {
			return identity, true
		}
	}
	return dictionarySyncIdentity{}, false
}

func dictionarySyncEmptyStatusValue() map[string]any {
	return map[string]any{
		"device_id": nil, "code": nil, "approved": false, "joined": false,
		"words": 0, "pending_upload": 0, "pending_apply": 0, "held_deletions": nil,
		"clock_skew": false, "last_success_ms": nil, "last_error": nil, "budget_wait_until": nil,
	}
}

type dictionarySyncStoredState struct {
	Relay string          `json:"relay"`
	Space string          `json:"space"`
	State json.RawMessage `json:"state"`
}

type dictionarySyncLocalState struct {
	_sjson      sjson.DenyUnknownFields
	Format      uint32                     `json:"format"`
	Device      string                     `json:"device"`
	Clock       uint64                     `json:"clock"`
	Ledger      *dictionarySyncLedger      `json:"ledger"`
	Outbox      []dictionarySyncOutboxPair `json:"outbox"`
	Applied     *[]dictionarySyncTuple     `json:"applied"`
	Unappliable []json.RawMessage          `json:"unappliable"`
	Acked       uint64                     `json:"acked"`
	Retire      []string                   `json:"retire"`
	Keys        []dictionarySyncDataKey    `json:"keys"`
	Guard       *struct {
		_sjson    sjson.DenyUnknownFields
		Deletions uint64 `json:"deletions"`
	} `json:"guard"`
	Cleanup []struct {
		_sjson    sjson.DenyUnknownFields
		Epoch     uint64 `json:"epoch"`
		NotBefore int64  `json:"not_before"`
	} `json:"cleanup"`
	LastEventAt int64                            `json:"last_event_at"`
	Skew        bool                             `json:"skew"`
	Schedule    dictionarySyncLocalStateSchedule `json:"schedule"`
}

type dictionarySyncLocalStateSchedule struct {
	_sjson            sjson.DenyUnknownFields
	Requests          []uint64 `json:"requests"`
	AutomaticRequests []uint64 `json:"automatic_requests"`
	LastChangeMS      uint64   `json:"last_change_ms"`
	DirtySinceMS      uint64   `json:"dirty_since_ms"`
	LastPushMS        uint64   `json:"last_push_ms"`
	LastPullMS        uint64   `json:"last_pull_ms"`
	Failures          uint32   `json:"failures"`
	RetryAtMS         uint64   `json:"retry_at_ms"`
	BusyRetries       uint32   `json:"busy_retries"`
	ApplyRetryAtMS    uint64   `json:"apply_retry_at_ms"`
	LastSuccessMS     uint64   `json:"last_success_ms"`
	LastError         *string  `json:"last_error"`
}

type dictionarySyncLedger struct {
	_sjson     sjson.DenyUnknownFields
	Epoch      uint64                 `json:"epoch"`
	Seq        uint64                 `json:"seq"`
	Head       string                 `json:"head"`
	Events     uint32                 `json:"events"`
	Bytes      uint64                 `json:"bytes"`
	Sealed     *dictionarySyncSeal    `json:"sealed"`
	KeyID      string                 `json:"key_id"`
	Generation uint64                 `json:"generation"`
	Lineage    string                 `json:"lineage"`
	Replica    *dictionarySyncReplica `json:"replica"`
}

type dictionarySyncSeal struct {
	_sjson  sjson.DenyUnknownFields
	Upgrade *uint32 `json:"upgrade"`
}

type dictionarySyncReplica struct {
	_sjson  sjson.DenyUnknownFields
	Writers []string              `json:"writers"`
	Devices []dictionarySyncTuple `json:"devices"`
	Entries []dictionarySyncTuple `json:"entries"`
}

type dictionarySyncTuple []json.RawMessage
type dictionarySyncOutboxPair []json.RawMessage

type dictionarySyncRecord struct {
	Live   bool
	HLC    uint64
	Device string
}

type dictionarySyncPending struct {
	_sjson sjson.DenyUnknownFields
	Live   bool   `json:"live"`
	HLC    uint64 `json:"hlc"`
}

type dictionarySyncDataKey struct {
	_sjson     sjson.DenyUnknownFields
	KeyID      string `json:"key_id"`
	Event      string `json:"event"`
	Checkpoint string `json:"checkpoint"`
}

type dictionarySyncWordKey struct {
	Kind string
	Code string
	Word string
}

const (
	dictionarySyncMinHLC = uint64(1 << 10)
	dictionarySyncMaxHLC = uint64(1<<53) - 1
)

func dictionarySyncLowerHex(value string, length int) bool {
	if len(value) != length {
		return false
	}
	for _, ch := range value {
		if !(ch >= '0' && ch <= '9' || ch >= 'a' && ch <= 'f') {
			return false
		}
	}
	return true
}

func dictionarySyncWordKeyFromTuple(tuple dictionarySyncTuple) (dictionarySyncWordKey, bool) {
	if len(tuple) != 3 {
		return dictionarySyncWordKey{}, false
	}
	var values [3]string
	for index := range tuple {
		if sjson.Unmarshal(tuple[index], &values[index]) != nil {
			return dictionarySyncWordKey{}, false
		}
	}
	key := dictionarySyncWordKey{Kind: values[0], Code: values[1], Word: values[2]}
	return key, dictionarySyncWordKeyValid(key)
}

func dictionarySyncWordKeyValid(key dictionarySyncWordKey) bool {
	if len(key.Code) > 512 || key.Word == "" || len(key.Word) > 4096 || strings.IndexFunc(key.Word, func(r rune) bool {
		return r < 0x20 && !(key.Kind == "quick" && (r == '\n' || r == '\t')) || r == 0x7f
	}) >= 0 {
		return false
	}
	var codeOK bool
	switch key.Kind {
	case "pinyin":
		codeOK = key.Code != "" && strings.IndexFunc(key.Code, func(r rune) bool {
			return !(r >= 'a' && r <= 'z' || r == '\'')
		}) < 0 && !strings.HasPrefix(key.Code, "'") && !strings.HasSuffix(key.Code, "'") && !strings.Contains(key.Code, "''")
	case "cantonese":
		codeOK = key.Code != "" && strings.IndexFunc(key.Code, func(r rune) bool {
			return !(r >= 'a' && r <= 'z' || r == ' ')
		}) < 0 && !strings.HasPrefix(key.Code, " ") && !strings.HasSuffix(key.Code, " ") && !strings.Contains(key.Code, "  ")
		if codeOK {
			for _, syllable := range strings.Split(key.Code, " ") {
				if len(syllable) == 0 || len(syllable) > 8 {
					codeOK = false
					break
				}
			}
		}
	case "wubi", "wubi98", "wubixsj":
		codeOK = len(key.Code) > 0 && len(key.Code) <= 4
		if codeOK {
			for _, ch := range key.Code {
				codeOK = ch >= 'a' && ch <= 'z'
				if !codeOK {
					break
				}
			}
		}
	case "quick":
		codeOK = len(key.Code) > 0 && len(key.Code) <= 32
		if codeOK {
			for _, ch := range key.Code {
				codeOK = ch >= 'a' && ch <= 'z' || ch >= '0' && ch <= '9'
				if !codeOK {
					break
				}
			}
		}
	case "english":
		codeOK = len(key.Code) > 0 && len(key.Code) <= 64
		if codeOK {
			for _, ch := range key.Code {
				codeOK = ch >= 'a' && ch <= 'z' || ch == '-' || ch == '\''
				if !codeOK {
					break
				}
			}
		}
	default:
		return false
	}
	return codeOK
}

func dictionarySyncParseOutbox(state dictionarySyncLocalState) (map[dictionarySyncWordKey]dictionarySyncPending, bool) {
	outbox := make(map[dictionarySyncWordKey]dictionarySyncPending, len(state.Outbox))
	for _, pair := range state.Outbox {
		if len(pair) != 2 {
			return nil, false
		}
		var tuple dictionarySyncTuple
		if sjson.Unmarshal(pair[0], &tuple) != nil {
			return nil, false
		}
		key, ok := dictionarySyncWordKeyFromTuple(tuple)
		if !ok {
			return nil, false
		}
		var pending dictionarySyncPending
		if sjson.Unmarshal(pair[1], &pending) != nil || pending.HLC < dictionarySyncMinHLC || pending.HLC > dictionarySyncMaxHLC {
			return nil, false
		}
		outbox[key] = pending
	}
	return outbox, true
}

func dictionarySyncParseApplied(raw *[]dictionarySyncTuple) (map[dictionarySyncWordKey]struct{}, bool) {
	if raw == nil {
		return nil, true
	}
	applied := make(map[dictionarySyncWordKey]struct{}, len(*raw))
	for _, tuple := range *raw {
		key, ok := dictionarySyncWordKeyFromTuple(tuple)
		if !ok {
			return nil, false
		}
		applied[key] = struct{}{}
	}
	return applied, true
}

func dictionarySyncParseLedger(ledger *dictionarySyncLedger) (map[dictionarySyncWordKey]dictionarySyncRecord, bool) {
	if ledger == nil || ledger.Replica == nil || ledger.Head == "" || ledger.KeyID == "" || ledger.Lineage == "" {
		return nil, false
	}
	for _, writer := range ledger.Replica.Writers {
		if !dictionarySyncLowerHex(writer, 32) {
			return nil, false
		}
	}
	if len(ledger.Replica.Writers) > 64 || len(ledger.Replica.Devices) > 64 || len(ledger.Replica.Entries) > 300000 {
		return nil, false
	}
	devices := make(map[string]struct{}, len(ledger.Replica.Devices))
	for _, tuple := range ledger.Replica.Devices {
		if len(tuple) != 4 {
			return nil, false
		}
		var id string
		var ack uint64
		var seen int64
		var retired bool
		if sjson.Unmarshal(tuple[0], &id) != nil || sjson.Unmarshal(tuple[1], &ack) != nil || sjson.Unmarshal(tuple[2], &seen) != nil || sjson.Unmarshal(tuple[3], &retired) != nil || !dictionarySyncLowerHex(id, 32) || ack > ledger.Seq {
			return nil, false
		}
		if _, exists := devices[id]; exists {
			return nil, false
		}
		devices[id] = struct{}{}
	}
	records := make(map[dictionarySyncWordKey]dictionarySyncRecord, len(ledger.Replica.Entries))
	for _, tuple := range ledger.Replica.Entries {
		if len(tuple) != 7 {
			return nil, false
		}
		var key dictionarySyncWordKey
		var hlc uint64
		var writer uint64
		var seq uint64
		var live bool
		var values [3]string
		if sjson.Unmarshal(tuple[0], &values[0]) != nil || sjson.Unmarshal(tuple[1], &values[1]) != nil || sjson.Unmarshal(tuple[2], &values[2]) != nil || sjson.Unmarshal(tuple[3], &hlc) != nil || sjson.Unmarshal(tuple[4], &writer) != nil || sjson.Unmarshal(tuple[5], &seq) != nil || sjson.Unmarshal(tuple[6], &live) != nil {
			return nil, false
		}
		key = dictionarySyncWordKey{Kind: values[0], Code: values[1], Word: values[2]}
		if hlc < dictionarySyncMinHLC || hlc > dictionarySyncMaxHLC || seq > ledger.Seq || writer >= uint64(len(ledger.Replica.Writers)) {
			return nil, false
		}
		if key.Kind == "wubixsj" || !dictionarySyncKnownLedgerKind(key.Kind) {
			continue
		}
		if !dictionarySyncWordKeyValid(key) {
			return nil, false
		}
		if _, exists := records[key]; exists {
			return nil, false
		}
		records[key] = dictionarySyncRecord{Live: live, HLC: hlc, Device: ledger.Replica.Writers[writer]}
	}
	return records, true
}

func dictionarySyncKnownLedgerKind(kind string) bool {
	switch kind {
	case "pinyin", "cantonese", "english", "quick", "wubi", "wubi98":
		return true
	default:
		return false
	}
}

func dictionarySyncLocalStateView(state dictionarySyncLocalState, nowMS uint64) (map[string]any, bool) {
	if state.Format != 1 || !dictionarySyncLowerHex(state.Device, 32) || len(state.Unappliable) != 0 {
		return nil, false
	}
	outbox, ok := dictionarySyncParseOutbox(state)
	if !ok {
		return nil, false
	}
	applied, ok := dictionarySyncParseApplied(state.Applied)
	if !ok {
		return nil, false
	}
	records, ok := dictionarySyncParseLedger(state.Ledger)
	if !ok && state.Ledger != nil {
		return nil, false
	}
	if records == nil {
		records = map[dictionarySyncWordKey]dictionarySyncRecord{}
	}
	words := 0
	for _, record := range records {
		if record.Live {
			words++
		}
	}
	pendingApply := 0
	if state.Applied != nil {
		keys := make(map[dictionarySyncWordKey]struct{}, len(records)+len(outbox)+len(applied))
		for key := range records {
			keys[key] = struct{}{}
		}
		for key := range outbox {
			keys[key] = struct{}{}
		}
		for key := range applied {
			keys[key] = struct{}{}
		}
		for key := range keys {
			live := false
			record, hasRecord := records[key]
			if hasRecord {
				live = record.Live
			}
			if pending, hasPending := outbox[key]; hasPending && (!hasRecord || dictionarySyncPendingWins(record, pending, state.Device)) {
				live = pending.Live
			}
			_, wasApplied := applied[key]
			if live != wasApplied {
				pendingApply++
			}
		}
	}
	var lastSuccess any
	if state.Schedule.LastSuccessMS > 0 {
		lastSuccess = state.Schedule.LastSuccessMS
	}
	var held any
	if state.Guard != nil {
		held = state.Guard.Deletions
	}
	return map[string]any{
		"device_id": nil, "code": nil, "approved": false,
		"joined": state.Applied != nil, "words": words,
		"pending_upload": len(outbox), "pending_apply": pendingApply,
		"held_deletions": held, "clock_skew": state.Skew,
		"last_success_ms": lastSuccess, "last_error": state.Schedule.LastError,
		"budget_wait_until": dictionarySyncScheduleBudgetWait(state.Schedule, nowMS, state.Applied != nil),
	}, true
}

func dictionarySyncPendingWins(record dictionarySyncRecord, pending dictionarySyncPending, device string) bool {
	if pending.HLC != record.HLC {
		return pending.HLC > record.HLC
	}
	if device != record.Device {
		return device > record.Device
	}
	return pending.Live && !record.Live
}

const (
	dictionarySyncWindowMS          = uint64(30 * 60 * 1000)
	dictionarySyncAutomaticRequests = uint64(40)
	dictionarySyncManualRequests    = uint64(60)
	dictionarySyncMinRunRequests    = uint64(3)
)

func dictionarySyncNowMS(d *Deps) uint64 {
	now := time.Now()
	if d != nil && d.Now != nil {
		now = d.Now()
	}
	if now.UnixMilli() <= 0 {
		return 0
	}
	return uint64(now.UnixMilli())
}

func dictionarySyncReleasedAt(requests []uint64, nowMS, allowed uint64) uint64 {
	active := make([]uint64, 0, len(requests))
	for _, at := range requests {
		if at > nowMS {
			at = nowMS
		}
		if nowMS-at < dictionarySyncWindowMS {
			active = append(active, at)
		}
	}
	if uint64(len(active)) <= allowed {
		return nowMS
	}
	for index := 1; index < len(active); index++ {
		for position := index; position > 0 && active[position] < active[position-1]; position-- {
			active[position], active[position-1] = active[position-1], active[position]
		}
	}
	return active[len(active)-int(allowed)-1] + dictionarySyncWindowMS
}

func dictionarySyncScheduleBudgetWait(schedule dictionarySyncLocalStateSchedule, nowMS uint64, joined bool) any {
	chargeAutomatic := joined
	total := dictionarySyncReleasedAt(schedule.Requests, nowMS, dictionarySyncManualRequests-dictionarySyncMinRunRequests)
	until := total
	if chargeAutomatic {
		automatic := dictionarySyncReleasedAt(schedule.AutomaticRequests, nowMS, dictionarySyncAutomaticRequests-dictionarySyncMinRunRequests)
		if automatic > until {
			until = automatic
		}
	}
	if schedule.LastError != nil && *schedule.LastError == "dictionary_sync_rate_limited" {
		retryAt := schedule.RetryAtMS
		maxRetry := nowMS + dictionarySyncWindowMS
		if retryAt > maxRetry {
			retryAt = maxRetry
		}
		if retryAt > until {
			until = retryAt
		}
	}
	if until <= nowMS {
		return nil
	}
	return until
}

func dictionarySyncHasFields(raw json.RawMessage, fields ...string) (map[string]json.RawMessage, bool) {
	var object map[string]json.RawMessage
	if sjson.Unmarshal(raw, &object) != nil || object == nil {
		return nil, false
	}
	for _, field := range fields {
		if _, ok := object[field]; !ok {
			return nil, false
		}
	}
	return object, true
}

func dictionarySyncStateShape(raw json.RawMessage, state dictionarySyncLocalState) bool {
	object, ok := dictionarySyncHasFields(raw, "format", "device", "clock")
	if !ok {
		return false
	}
	if state.Ledger != nil {
		ledgerRaw, ok := object["ledger"]
		if !ok {
			return false
		}
		ledgerObject, ok := dictionarySyncHasFields(ledgerRaw, "epoch", "seq", "head", "events", "bytes", "sealed", "key_id", "generation", "lineage", "replica")
		if !ok || state.Ledger.Replica == nil {
			return false
		}
		replicaRaw, ok := ledgerObject["replica"]
		if !ok {
			return false
		}
		if _, ok := dictionarySyncHasFields(replicaRaw, "writers", "devices", "entries"); !ok {
			return false
		}
		if state.Ledger.Sealed != nil {
			sealedRaw, ok := ledgerObject["sealed"]
			if !ok {
				return false
			}
			if _, ok := dictionarySyncHasFields(sealedRaw, "upgrade"); !ok {
				return false
			}
		}
	}
	if state.Guard != nil {
		guardRaw, ok := object["guard"]
		if !ok {
			return false
		}
		if _, ok := dictionarySyncHasFields(guardRaw, "deletions"); !ok {
			return false
		}
	}
	for _, key := range state.Keys {
		if !dictionarySyncLowerHex(key.KeyID, 32) || !dictionarySyncLowerHex(key.Event, 64) || !dictionarySyncLowerHex(key.Checkpoint, 64) {
			return false
		}
	}
	return true
}

func dictionarySyncLocalStateValue(request dictionarySyncBoundaryRequest, nowMS uint64) (map[string]any, bool) {
	if !dictionarySyncOptionsConfigured(request) {
		return nil, false
	}
	private, err := storage.OpenPrivateDirectory(request.AccountDirectory)
	if err != nil {
		return nil, false
	}
	defer private.Close()
	file, err := private.OpenFile("dictionary-sync-state")
	if err != nil {
		return nil, false
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil || info.Size() > dictionarySyncMaxStateBytes {
		return nil, false
	}
	data, err := io.ReadAll(io.LimitReader(file, dictionarySyncMaxStateBytes+1))
	if err != nil || len(data) > dictionarySyncMaxStateBytes {
		return nil, false
	}
	var stored dictionarySyncStoredState
	if sjson.Unmarshal(data, &stored) != nil || len(stored.State) == 0 || string(stored.State) == "null" {
		return nil, false
	}
	var options dictionaryHostOptions
	if serde.Parse(request.HostOptions, &options) != nil {
		return nil, false
	}
	configURL := strings.TrimRight(options.Preferences.DictionarySyncWebDav.URL, "/")
	digest := sha256.New()
	digest.Write([]byte("webdav\x00"))
	digest.Write([]byte(configURL))
	digest.Write([]byte("\x00"))
	digest.Write([]byte(options.Preferences.DictionarySyncWebDav.Username))
	space := hex.EncodeToString(digest.Sum(nil)[:16])
	if stored.Relay != configURL || stored.Space != space {
		return nil, false
	}
	var state dictionarySyncLocalState
	if sjson.Unmarshal(stored.State, &state) != nil || !dictionarySyncStateShape(stored.State, state) {
		return nil, false
	}
	value, handled := dictionarySyncLocalStateView(state, nowMS)
	if !handled {
		return nil, false
	}
	if identity, registered := dictionarySyncLocalIdentity(request); registered {
		value["device_id"] = identity.DeviceID
		value["code"] = identity.Code
		value["approved"] = identity.Approved
	}
	return value, true
}

func dictionarySyncLocalStateStatus(request dictionarySyncBoundaryRequest, nowMS uint64) ([]byte, bool) {
	value, handled := dictionarySyncLocalStateValue(request, nowMS)
	if !handled {
		return nil, false
	}
	return OK(value), true
}
