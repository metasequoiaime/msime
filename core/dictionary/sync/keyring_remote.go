package sync

import (
	"crypto/ecdh"
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"sort"
	"strings"
	"time"

	"golang.org/x/crypto/chacha20poly1305"
	"golang.org/x/crypto/hkdf"
	"msime/core/base/sjson"
	"msime/core/base/storage"
)

const (
	keyringFlatRoot    = "msime-dictionary/keyring/v1/"
	keyringLegacyRoot  = "msime-dictionary/keyring/msime-clipboard/v1/"
	maxKeyringSnapshot = 4 << 20
	maxKeyringEvent    = 128 << 10
)

// KeyringRemote 是密钥环日志读取所需的最小 WebDAV 接口。
type KeyringRemote interface {
	List(path string) ([]string, error)
	Get(path string, limit int64) ([]byte, error)
	Create(path string, body []byte) (bool, error)
}

type KeyringInitializer interface {
	KeyringRemote
	Mkcol(path string) error
}

type KeyringRotation struct {
	Cache    []byte
	Keystore string
}

var (
	ErrKeyringNotFound = errors.New("not_found")
	ErrKeyringConflict = errors.New("clipboard_key_conflict")
	ErrKeyringPending  = errors.New("clipboard_device_pending")
)

// RegisterInitialKeyring 创建首台设备、第一把密钥和对应的本机封装。
func RegisterInitialKeyring(remote KeyringInitializer, relay, space, name string) (string, []byte, error) {
	if remote == nil {
		return "", nil, errors.New("invalid keyring initializer")
	}
	secret := make([]byte, 32)
	if _, err := rand.Read(secret); err != nil {
		return "", nil, err
	}
	private, err := ecdh.X25519().NewPrivateKey(secret)
	if err != nil {
		return "", nil, err
	}
	public := private.PublicKey().Bytes()
	digest := sha256.Sum256(public)
	deviceID := hex.EncodeToString(digest[:16])
	root, names, err := keyringRoot(remote)
	if err != nil {
		return "", nil, err
	}
	if len(names) == 0 {
		root = keyringFlatRoot
		if err := remote.Mkcol(root); err != nil {
			return "", nil, err
		}
		if err := remote.Mkcol(EpochDir(0)); err != nil {
			return "", nil, err
		}
		snapshot := []byte(`{"format":"msime-clipboard","version":1,"epoch":0,"seq":0,"head":"` + strings.Repeat("0", 64) + `","state":{"enabled":true,"retention_days":0,"key_id":null,"generation":0,"devices":[],"wraps":{},"items":[]}}`)
		if created, err := remote.Create(EpochDir(0)+"snapshot.json", snapshot); err != nil || !created {
			if err != nil {
				return "", nil, err
			}
		}
	}
	_, ledger, err := readKeyringLedger(remote)
	if err != nil {
		return "", nil, err
	}
	if !keyringHasDevice(ledger.State, deviceID) {
		event, err := keyringRegisterEvent(ledger, deviceID, base64.RawURLEncoding.EncodeToString(public), name)
		if err != nil {
			return "", nil, err
		}
		created, err := remote.Create(EventPath(ledger.Epoch, ledger.Seq+1), event)
		if err != nil || !created {
			return "", nil, ErrKeyringConflict
		}
		var parsed keyringEvent
		if sjson.Unmarshal(event, &parsed) != nil || applyKeyringEvent(&ledger.State, parsed) != nil {
			return "", nil, errors.New("invalid keyring registration")
		}
		ledger.Seq++
		hash := hashBytes(event)
		ledger.Head = hex.EncodeToString(hash[:])
	}
	keyMaterial := make([]byte, 32)
	if _, err := rand.Read(keyMaterial); err != nil {
		return "", nil, err
	}
	var material [32]byte
	copy(material[:], keyMaterial)
	keyID := dataKeyID(material)
	wrap, err := makeKeyWrap(keyID, base64.RawURLEncoding.EncodeToString(keyMaterial), public, deviceID)
	if err != nil {
		return "", nil, err
	}
	event, err := keyringRotateEvent(ledger, "", keyID, deviceID, wrap, nil)
	if err != nil {
		return "", nil, err
	}
	created, err := remote.Create(EventPath(ledger.Epoch, ledger.Seq+1), event)
	if err != nil || !created {
		return "", nil, ErrKeyringConflict
	}
	var parsed keyringEvent
	if sjson.Unmarshal(event, &parsed) != nil || applyKeyringEvent(&ledger.State, parsed) != nil {
		return "", nil, errors.New("invalid keyring initialization")
	}
	ledger.Seq++
	hash := hashBytes(event)
	ledger.Head = hex.EncodeToString(hash[:])
	cache, err := encodeCachedKeyring(relay, space, ledger)
	if err != nil {
		return "", nil, err
	}
	return "v1." + base64.RawURLEncoding.EncodeToString(secret) + "." + keyID + "." + base64.RawURLEncoding.EncodeToString(keyMaterial), cache, nil
}

func keyringRegisterEvent(ledger keyringSnapshot, deviceID, publicKey, name string) ([]byte, error) {
	return keyringEventBytes(ledger.Seq+1, ledger.Head, "register", map[string]any{"device_id": deviceID, "public_key": publicKey, "name": name})
}

func keyringRotateEvent(ledger keyringSnapshot, previous, keyID, deviceID, wrap string, revoke []string) ([]byte, error) {
	return keyringEventBytes(ledger.Seq+1, ledger.Head, "rotate", map[string]any{"previous_key_id": nilIfEmpty(previous), "key_id": keyID, "wraps": []any{map[string]any{"device_id": deviceID, "wrap": wrap}}, "revoke": revokeOrEmpty(revoke)})
}

func keyringEventBytes(seq uint64, previous, op string, fields map[string]any) ([]byte, error) {
	nonce := make([]byte, 16)
	if _, err := rand.Read(nonce); err != nil {
		return nil, err
	}
	value := map[string]any{"seq": seq, "prev": previous, "nonce": hex.EncodeToString(nonce), "at": time.Now().Unix(), "op": op}
	for key, item := range fields {
		value[key] = item
	}
	return sjson.Marshal(value)
}

func nilIfEmpty(value string) any {
	if value == "" {
		return nil
	}
	return value
}
func revokeOrEmpty(value []string) []string {
	if value == nil {
		return []string{}
	}
	return value
}

// RefreshCachedKeyring 从 WebDAV 密钥环日志读取最新状态，并编码成本机缓存文件。
// 它只读取远端，不生成身份，也不修改本机文件。
func RefreshCachedKeyring(remote KeyringRemote, relay, space string) ([]byte, error) {
	if remote == nil || relay == "" || space == "" {
		return nil, errors.New("invalid keyring remote")
	}
	_, ledger, err := readKeyringLedger(remote)
	if err != nil {
		return nil, err
	}
	return encodeCachedKeyring(relay, space, ledger)
}

func readKeyringLedger(remote KeyringRemote) (string, keyringSnapshot, error) {
	root, names, err := keyringRoot(remote)
	if err != nil {
		return "", keyringSnapshot{}, err
	}
	epochs := make([]uint64, 0)
	for _, name := range names {
		if epoch, ok := keyringEpoch(name); ok {
			epochs = append(epochs, epoch)
		}
	}
	sort.Slice(epochs, func(i, j int) bool { return epochs[i] > epochs[j] })
	if len(epochs) == 0 {
		return "", keyringSnapshot{}, errors.New("keyring log is empty")
	}
	for _, epoch := range epochs {
		path := fmt.Sprintf("%sepoch-%06d/snapshot.json", root, epoch)
		data, err := remote.Get(path, maxKeyringSnapshot)
		if err != nil {
			return "", keyringSnapshot{}, err
		}
		if data == nil {
			continue
		}
		ledger, ok := parseKeyringSnapshot(data, epoch)
		if !ok {
			return "", keyringSnapshot{}, errors.New("invalid keyring snapshot")
		}
		if err := applyKeyringEvents(remote, root, &ledger); err != nil {
			return "", keyringSnapshot{}, err
		}
		return root, ledger, nil
	}
	return "", keyringSnapshot{}, errors.New("keyring snapshot is unavailable")
}

// RejectKeyringDevice 删除一台待批准设备并把事件写入远端日志。
func RejectKeyringDevice(remote KeyringRemote, relay, space, deviceID string) ([]byte, error) {
	if remote == nil || !ValidLowerHex(deviceID, 32) {
		return nil, errors.New("invalid keyring device")
	}
	for attempt := 0; attempt < 6; attempt++ {
		root, ledger, err := readKeyringLedger(remote)
		if err != nil {
			return nil, err
		}
		if !keyringHasDevice(ledger.State, deviceID) {
			return nil, ErrKeyringNotFound
		}
		nonce := make([]byte, 16)
		if _, err := rand.Read(nonce); err != nil {
			return nil, err
		}
		event, err := sjson.Marshal(struct {
			Seq      uint64 `json:"seq"`
			Prev     string `json:"prev"`
			Nonce    string `json:"nonce"`
			At       int64  `json:"at"`
			Op       string `json:"op"`
			DeviceID string `json:"device_id"`
		}{ledger.Seq + 1, ledger.Head, hex.EncodeToString(nonce), time.Now().Unix(), "reject", deviceID})
		if err != nil {
			return nil, err
		}
		path := fmt.Sprintf("%sepoch-%06d/e-%012d.json", root, ledger.Epoch, ledger.Seq+1)
		created, err := remote.Create(path, event)
		if err != nil {
			return nil, err
		}
		if !created {
			continue
		}
		var parsed keyringEvent
		if sjson.Unmarshal(event, &parsed) != nil || applyKeyringEvent(&ledger.State, parsed) != nil {
			return nil, errors.New("invalid keyring event")
		}
		ledger.Seq++
		hash := hashBytes(event)
		ledger.Head = hex.EncodeToString(hash[:])
		ledger.Events++
		return encodeCachedKeyring(relay, space, ledger)
	}
	return nil, ErrKeyringConflict
}

// ApproveKeyringDevice 用本机当前密钥给目标设备生成封装，并追加 approve 事件。
func ApproveKeyringDevice(remote KeyringRemote, relay, space, deviceID, keystore string) ([]byte, error) {
	if remote == nil || !ValidLowerHex(deviceID, 32) || !ValidKeystore(keystore) {
		return nil, errors.New("invalid keyring approval")
	}
	parts := splitKeystore(keystore)
	if len(parts) != 4 {
		return nil, ErrKeyringPending
	}
	identity, ok := IdentityFromKeystore(keystore)
	if !ok {
		return nil, errors.New("invalid keyring approval")
	}
	for attempt := 0; attempt < 6; attempt++ {
		root, ledger, err := readKeyringLedger(remote)
		if err != nil {
			return nil, err
		}
		if !keyringApproved(ledger.State, identity.DeviceID) || ledger.State.KeyID == nil || *ledger.State.KeyID != parts[2] {
			return nil, ErrKeyringPending
		}
		var target cacheDevice
		found := false
		for _, device := range ledger.State.Devices {
			if device.DeviceID == deviceID {
				target, found = device, true
				break
			}
		}
		if !found {
			return nil, ErrKeyringNotFound
		}
		public, err := decodePublicKey(target.PublicKey, target.DeviceID)
		if err != nil {
			return nil, err
		}
		wrap, err := makeKeyWrap(parts[2], parts[3], public, deviceID)
		if err != nil {
			return nil, err
		}
		nonce := make([]byte, 16)
		if _, err := rand.Read(nonce); err != nil {
			return nil, err
		}
		event, err := sjson.Marshal(struct {
			Seq      uint64 `json:"seq"`
			Prev     string `json:"prev"`
			Nonce    string `json:"nonce"`
			At       int64  `json:"at"`
			Op       string `json:"op"`
			KeyID    string `json:"key_id"`
			DeviceID string `json:"device_id"`
			Wrap     string `json:"wrap"`
		}{ledger.Seq + 1, ledger.Head, hex.EncodeToString(nonce), time.Now().Unix(), "approve", parts[2], deviceID, wrap})
		if err != nil {
			return nil, err
		}
		path := fmt.Sprintf("%sepoch-%06d/e-%012d.json", root, ledger.Epoch, ledger.Seq+1)
		created, err := remote.Create(path, event)
		if err != nil {
			return nil, err
		}
		if !created {
			continue
		}
		var parsed keyringEvent
		if sjson.Unmarshal(event, &parsed) != nil || applyKeyringEvent(&ledger.State, parsed) != nil {
			return nil, errors.New("invalid keyring event")
		}
		ledger.Seq++
		hash := hashBytes(event)
		ledger.Head = hex.EncodeToString(hash[:])
		ledger.Events++
		return encodeCachedKeyring(relay, space, ledger)
	}
	return nil, ErrKeyringConflict
}

// RotateKeyring 换一把只封装给本机的新密钥，可选地撤销一台设备。
func RotateKeyring(remote KeyringRemote, relay, space, keystore, revoke string) (KeyringRotation, error) {
	var result KeyringRotation
	if remote == nil || !ValidKeystore(keystore) {
		return result, errors.New("invalid keyring rotation")
	}
	parts := splitKeystore(keystore)
	if len(parts) != 4 {
		return result, ErrKeyringPending
	}
	identity, ok := IdentityFromKeystore(keystore)
	if !ok {
		return result, errors.New("invalid keyring rotation")
	}
	if revoke != "" && (!ValidLowerHex(revoke, 32) || revoke == identity.DeviceID) {
		return result, errors.New("invalid keyring rotation")
	}
	material := make([]byte, 32)
	if _, err := rand.Read(material); err != nil {
		return result, err
	}
	var keyMaterial [32]byte
	copy(keyMaterial[:], material)
	keyID := dataKeyID(keyMaterial)
	for attempt := 0; attempt < 6; attempt++ {
		root, ledger, err := readKeyringLedger(remote)
		if err != nil {
			return result, err
		}
		if ledger.State.KeyID == nil || *ledger.State.KeyID != parts[2] || !keyringApproved(ledger.State, identity.DeviceID) {
			return result, ErrKeyringPending
		}
		public, err := decodePublicKey(findDevicePublicKey(ledger.State, identity.DeviceID), identity.DeviceID)
		if err != nil {
			return result, err
		}
		wrap, err := makeKeyWrap(keyID, base64.RawURLEncoding.EncodeToString(material), public, identity.DeviceID)
		if err != nil {
			return result, err
		}
		wraps := []cacheWrapEntry{{DeviceID: identity.DeviceID, Wrap: wrap}}
		revokeIDs := []string{}
		if revoke != "" {
			revokeIDs = append(revokeIDs, revoke)
		}
		nonce := make([]byte, 16)
		if _, err := rand.Read(nonce); err != nil {
			return result, err
		}
		event, err := sjson.Marshal(struct {
			Seq           uint64           `json:"seq"`
			Prev          string           `json:"prev"`
			Nonce         string           `json:"nonce"`
			At            int64            `json:"at"`
			Op            string           `json:"op"`
			PreviousKeyID string           `json:"previous_key_id"`
			KeyID         string           `json:"key_id"`
			Wraps         []cacheWrapEntry `json:"wraps"`
			Revoke        []string         `json:"revoke"`
		}{ledger.Seq + 1, ledger.Head, hex.EncodeToString(nonce), time.Now().Unix(), "rotate", parts[2], keyID, wraps, revokeIDs})
		if err != nil {
			return result, err
		}
		path := fmt.Sprintf("%sepoch-%06d/e-%012d.json", root, ledger.Epoch, ledger.Seq+1)
		created, err := remote.Create(path, event)
		if err != nil {
			return result, err
		}
		if !created {
			continue
		}
		var parsed keyringEvent
		if sjson.Unmarshal(event, &parsed) != nil || applyKeyringEvent(&ledger.State, parsed) != nil {
			return result, errors.New("invalid keyring event")
		}
		ledger.Seq++
		hash := hashBytes(event)
		ledger.Head = hex.EncodeToString(hash[:])
		ledger.Events++
		cache, err := encodeCachedKeyring(relay, space, ledger)
		if err != nil {
			return result, err
		}
		result.Cache = cache
		result.Keystore = "v1." + parts[1] + "." + keyID + "." + base64.RawURLEncoding.EncodeToString(material)
		return result, nil
	}
	return result, ErrKeyringConflict
}

func findDevicePublicKey(state cacheState, deviceID string) string {
	for _, device := range state.Devices {
		if device.DeviceID == deviceID {
			return device.PublicKey
		}
	}
	return ""
}

func decodePublicKey(value, deviceID string) ([]byte, error) {
	public, err := base64.RawURLEncoding.DecodeString(value)
	if err != nil || len(public) != 32 {
		return nil, errors.New("invalid keyring device")
	}
	digest := sha256.Sum256(public)
	if hex.EncodeToString(digest[:16]) != deviceID {
		return nil, errors.New("invalid keyring device")
	}
	if _, err := ecdh.X25519().NewPublicKey(public); err != nil {
		return nil, err
	}
	return public, nil
}

func makeKeyWrap(keyID, keyMaterial string, targetPublic []byte, deviceID string) (string, error) {
	material, err := base64.RawURLEncoding.DecodeString(keyMaterial)
	if err != nil || len(material) != 32 {
		return "", errors.New("invalid keyring key")
	}
	ephemeral, err := ecdh.X25519().GenerateKey(rand.Reader)
	if err != nil {
		return "", err
	}
	target, err := ecdh.X25519().NewPublicKey(targetPublic)
	if err != nil {
		return "", err
	}
	shared, err := ephemeral.ECDH(target)
	if err != nil {
		return "", err
	}
	salt := append(append([]byte{}, ephemeral.PublicKey().Bytes()...), targetPublic...)
	reader := hkdf.New(sha256.New, shared, salt, []byte("msime-clipboard-v1-wrap"))
	wrapKey := make([]byte, 32)
	if _, err := io.ReadFull(reader, wrapKey); err != nil {
		return "", err
	}
	nonce := make([]byte, chacha20poly1305.NonceSizeX)
	if _, err := rand.Read(nonce); err != nil {
		return "", err
	}
	aead, err := chacha20poly1305.NewX(wrapKey)
	if err != nil {
		return "", err
	}
	aad := append([]byte("msime-clipboard-v1-wrap\x00"), keyID...)
	aad = append(aad, 0)
	aad = append(aad, deviceID...)
	sealed := aead.Seal(nil, nonce, material, aad)
	envelope := append(append(append([]byte{}, ephemeral.PublicKey().Bytes()...), nonce...), sealed...)
	return "v1." + base64.RawURLEncoding.EncodeToString(envelope), nil
}

// WriteCachedKeyring 原子替换本机密钥环缓存。
func WriteCachedKeyring(directory string, data []byte) error {
	if len(data) == 0 || len(data) > 4<<20 {
		return errors.New("keyring cache is too large")
	}
	if _, err := storage.CreateDirectoryAndCheck(directory); err != nil {
		return err
	}
	private, err := storage.OpenPrivateDirectory(directory)
	if err != nil {
		return err
	}
	defer private.Close()
	return private.WriteFile("cloud-clipboard-webdav-state", data)
}

type keyringSnapshot struct {
	_sjson  sjson.DenyUnknownFields
	Format  string     `json:"format"`
	Version uint32     `json:"version"`
	Epoch   uint64     `json:"epoch"`
	Seq     uint64     `json:"seq"`
	Head    string     `json:"head"`
	State   cacheState `json:"state"`
	Events  uint32     `json:"-"`
	Sealed  bool       `json:"-"`
	Compact bool       `json:"-"`
}

type keyringEvent struct {
	_sjson        sjson.DenyUnknownFields
	Seq           uint64           `json:"seq"`
	Prev          string           `json:"prev"`
	Nonce         string           `json:"nonce"`
	At            int64            `json:"at"`
	Op            string           `json:"op"`
	DeviceID      string           `json:"device_id"`
	PublicKey     string           `json:"public_key"`
	Name          string           `json:"name"`
	KeyID         string           `json:"key_id"`
	PreviousKeyID *string          `json:"previous_key_id"`
	Wraps         []cacheWrapEntry `json:"wraps"`
	Revoke        []string         `json:"revoke"`
	Wrap          string           `json:"wrap"`
	ID            string           `json:"id"`
	Ciphertext    string           `json:"ciphertext"`
	Dedup         string           `json:"dedup"`
	Pinned        *bool            `json:"pinned"`
	Days          *int64           `json:"days"`
	Enabled       *bool            `json:"enabled"`
	NextEpoch     *uint64          `json:"next_epoch"`
}

type cacheWrapEntry struct {
	_sjson   sjson.DenyUnknownFields
	DeviceID string `json:"device_id"`
	Wrap     string `json:"wrap"`
}

func keyringRoot(remote KeyringRemote) (string, []string, error) {
	names, err := remote.List(keyringFlatRoot)
	if err != nil {
		return "", nil, err
	}
	if len(names) != 0 {
		return keyringFlatRoot, names, nil
	}
	names, err = remote.List(keyringLegacyRoot)
	if err != nil {
		return "", nil, err
	}
	return keyringLegacyRoot, names, nil
}

func keyringEpoch(name string) (uint64, bool) {
	name = strings.TrimSuffix(name, "/")
	if !strings.HasPrefix(name, "epoch-") || len(name) != len("epoch-000000") {
		return 0, false
	}
	for _, b := range name[len("epoch-"):] {
		if b < '0' || b > '9' {
			return 0, false
		}
	}
	var epoch uint64
	_, err := fmt.Sscanf(name, "epoch-%d", &epoch)
	return epoch, err == nil
}

func parseKeyringSnapshot(data []byte, epoch uint64) (keyringSnapshot, bool) {
	var snapshot keyringSnapshot
	if len(data) == 0 || len(data) > maxKeyringSnapshot || sjson.Unmarshal(data, &snapshot) != nil {
		return keyringSnapshot{}, false
	}
	if snapshot.Format != "msime-clipboard" || snapshot.Version != 1 || snapshot.Epoch != epoch || !ValidLowerHex(snapshot.Head, 64) || !validKeyringState(snapshot.State) {
		return keyringSnapshot{}, false
	}
	return snapshot, true
}

func applyKeyringEvents(remote KeyringRemote, root string, ledger *keyringSnapshot) error {
	names, err := remote.List(fmt.Sprintf("%sepoch-%06d/", root, ledger.Epoch))
	if err != nil {
		return err
	}
	seqs := make(map[uint64]struct{}, len(names))
	for _, name := range names {
		if seq, ok := keyringEventName(name); ok {
			seqs[seq] = struct{}{}
		}
	}
	for {
		next := ledger.Seq + 1
		if _, ok := seqs[next]; !ok {
			return nil
		}
		path := fmt.Sprintf("%sepoch-%06d/e-%012d.json", root, ledger.Epoch, next)
		data, err := remote.Get(path, maxKeyringEvent)
		if err != nil {
			return err
		}
		if data == nil {
			return nil
		}
		var event keyringEvent
		if len(data) == 0 || len(data) > maxKeyringEvent || sjson.Unmarshal(data, &event) != nil || event.Seq != next || event.Prev != ledger.Head || !ValidLowerHex(event.Prev, 64) {
			return errors.New("invalid keyring event chain")
		}
		if err := applyKeyringEvent(&ledger.State, event); err != nil {
			return err
		}
		ledger.Seq = event.Seq
		hash := hashBytes(data)
		ledger.Head = hex.EncodeToString(hash[:])
		ledger.Events++
		if event.Op == "seal" {
			if event.NextEpoch == nil || *event.NextEpoch != ledger.Epoch+1 {
				return errors.New("invalid keyring seal")
			}
			ledger.Sealed = true
			return nil
		}
	}
}

func applyKeyringEvent(state *cacheState, event keyringEvent) error {
	switch event.Op {
	case "register":
		for i := range state.Devices {
			if state.Devices[i].DeviceID == event.DeviceID {
				state.Devices[i].Name = event.Name
				return nil
			}
		}
		if len(state.Devices) >= 20 {
			index := -1
			for i, device := range state.Devices {
				if !keyringApproved(*state, device.DeviceID) {
					index = i
					break
				}
			}
			if index < 0 {
				return nil
			}
			state.Devices = append(state.Devices[:index], state.Devices[index+1:]...)
		}
		state.Devices = append(state.Devices, cacheDevice{DeviceID: event.DeviceID, PublicKey: event.PublicKey, Name: event.Name, CreatedAt: rfc3339(event.At)})
		if state.Wraps != nil {
			delete(state.Wraps, event.DeviceID)
		}
	case "reject":
		devices := state.Devices[:0]
		for _, device := range state.Devices {
			if device.DeviceID != event.DeviceID {
				devices = append(devices, device)
			}
		}
		state.Devices = devices
		if state.Wraps != nil {
			delete(state.Wraps, event.DeviceID)
		}
	case "rotate":
		if state.KeyID != nil && (event.PreviousKeyID == nil || *event.PreviousKeyID != *state.KeyID) {
			return errors.New("invalid keyring rotation")
		}
		if state.KeyID == nil && event.PreviousKeyID != nil {
			return errors.New("invalid keyring rotation")
		}
		state.KeyID = stringPtr(event.KeyID)
		state.Generation++
		state.Wraps = make(map[string]cacheWrap)
		for _, wrap := range event.Wraps {
			state.Wraps[wrap.DeviceID] = cacheWrap{KeyID: event.KeyID, Wrap: wrap.Wrap}
		}
		if len(event.Revoke) != 0 {
			for _, id := range event.Revoke {
				for i, device := range state.Devices {
					if device.DeviceID == id {
						state.Devices = append(state.Devices[:i], state.Devices[i+1:]...)
						break
					}
				}
			}
		}
		state.Items = nil
	case "approve":
		if state.KeyID == nil || *state.KeyID != event.KeyID || !keyringHasDevice(*state, event.DeviceID) {
			return errors.New("invalid keyring approval")
		}
		if state.Wraps == nil {
			state.Wraps = make(map[string]cacheWrap)
		}
		state.Wraps[event.DeviceID] = cacheWrap{KeyID: event.KeyID, Wrap: event.Wrap}
	case "add":
		state.Items = append(state.Items, json.RawMessage(`{}`))
	case "clear":
		state.Items = nil
	case "delete", "pin", "retention":
	case "settings":
		if event.Enabled == nil {
			return errors.New("invalid keyring settings")
		}
		state.Enabled = event.Enabled
		if !*event.Enabled {
			state.KeyID = nil
			state.Wraps = nil
			state.Devices = nil
			state.Items = nil
		}
	case "seal":
	default:
		return errors.New("unknown keyring event")
	}
	return nil
}

func encodeCachedKeyring(relay, space string, ledger keyringSnapshot) ([]byte, error) {
	state := ledger.State
	ledgerData, err := sjson.Marshal(cacheLedger{
		Epoch:   ledger.Epoch,
		Seq:     ledger.Seq,
		Head:    ledger.Head,
		Events:  ledger.Events,
		Sealed:  ledger.Sealed,
		Compact: ledger.Compact,
		State:   state,
	})
	if err != nil {
		return nil, err
	}
	return sjson.Marshal(relayCache{Relay: strings.TrimRight(relay, "/"), Space: space, Ledger: ledgerData})
}

func validKeyringState(state cacheState) bool {
	if len(state.Devices) > 20 || len(state.Wraps) > 40 || len(state.Items) > 50 {
		return false
	}
	for _, device := range state.Devices {
		if !ValidLowerHex(device.DeviceID, 32) || !validLowerHexDeviceKey(device) {
			return false
		}
	}
	return true
}

func validLowerHexDeviceKey(device cacheDevice) bool {
	if device.PublicKey == "" {
		return false
	}
	_, ok := CodeFromPublicKey(device.DeviceID, device.PublicKey)
	return ok
}

func keyringApproved(state cacheState, deviceID string) bool {
	if state.KeyID == nil {
		return false
	}
	wrap, ok := state.Wraps[deviceID]
	return ok && wrap.KeyID == *state.KeyID
}

func keyringHasDevice(state cacheState, deviceID string) bool {
	for _, device := range state.Devices {
		if device.DeviceID == deviceID {
			return true
		}
	}
	return false
}

func keyringEventName(name string) (uint64, bool) {
	name = strings.TrimSuffix(name, ".json")
	if !strings.HasPrefix(name, "e-") || len(name) != len("e-000000000000") {
		return 0, false
	}
	for _, b := range name[2:] {
		if b < '0' || b > '9' {
			return 0, false
		}
	}
	var sequence uint64
	_, err := fmt.Sscanf(name, "e-%d", &sequence)
	return sequence, err == nil
}

func rfc3339(unix int64) string {
	return time.Unix(unix, 0).UTC().Format(time.RFC3339)
}

func hashBytes(data []byte) [32]byte { return sha256.Sum256(data) }

func stringPtr(value string) *string { return &value }
