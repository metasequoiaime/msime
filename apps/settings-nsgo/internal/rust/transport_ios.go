//go:build ios

package rust

/*
#cgo CFLAGS: -I${SRCDIR}/../../../../crates/host-api/include
#include <stdlib.h>
#include <string.h>
#include "msime_client.h"

// The generic dispatch entry of wire contract v1. msime_client.h declares it too once the dispatch section is appended; repeating the prototype here keeps this file compiling against older headers and turns any drift from the contract into a conflicting-types error.
char *msime_client_call(const uint8_t *method, size_t method_length, const uint8_t *params, size_t params_length);
*/
import "C"

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"sync/atomic"
	"unsafe"

	"github.com/go-json-experiment/json/jsontext"
	"github.com/nsgo-dev/nsgo/core"

	"msime/core/account"
	"msime/core/svc"
	"msime/settings-nsgo/internal/hostenv"
)

// cgoTransport calls msime_client_call directly. The symbols stay undefined in the Go c-archive and are resolved when MSIMEApp links libmsime_host_api.a, so exactly one copy of the Rust core is in the app.
type cgoTransport struct {
	closed      atomic.Bool
	hostOptions []byte
}

// E2EEngine 让 iOS 的 Go 路由复用静态宿主库里的无状态端到端驱动。
func (t *cgoTransport) E2EEngine() account.E2ECodec { return cgoE2ECodec{transport: t} }

type cgoE2ECodec struct{ transport *cgoTransport }

var _ account.E2ECodec = cgoE2ECodec{}

func (e cgoE2ECodec) E2EDrive(request []byte) (jsontext.Value, error) {
	if e.transport.closed.Load() {
		return nil, ErrClosed
	}
	requestPointer := C.CBytes(request)
	defer C.free(requestPointer)
	out := C.msime_client_cloud_clipboard_e2e((*C.uint8_t)(requestPointer), C.size_t(len(request)))
	if out == nil {
		return nil, errors.New("rust: msime_client_cloud_clipboard_e2e returned a null envelope")
	}
	defer C.msime_client_string_free(out)
	data := C.GoBytes(unsafe.Pointer(out), C.int(C.strlen(out)))
	envelope, err := parseEnvelope(data)
	if err != nil {
		return nil, err
	}
	if !envelope.OK {
		return nil, envelope.Err
	}
	return jsontext.Value(envelope.Value), nil
}

func (e cgoE2ECodec) E2EHasIdentity(string, string) (bool, error) {
	return false, errors.New("rust: iOS E2E identity inspection is unavailable through host-api")
}

func (e cgoE2ECodec) E2EOtherIdentity(string, *string, string) (*string, error) {
	return nil, errors.New("rust: iOS E2E identity inspection is unavailable through host-api")
}

// VoiceHotwordsEngine 通过 iOS 启动时提供的完整 HostOptions 调用 Rust 热词 ABI。
func (t *cgoTransport) VoiceHotwordsEngine() svc.VoiceHotwordsEngine {
	return cgoVoiceHotwordsEngine{transport: t}
}

type cgoVoiceHotwordsEngine struct{ transport *cgoTransport }

var _ svc.VoiceHotwordsEngine = cgoVoiceHotwordsEngine{}

func (e cgoVoiceHotwordsEngine) UserDictionaryList(_, _, _, _ string, offset, limit uint32) ([]svc.VoiceDictionaryEntry, bool, error) {
	if e.transport.closed.Load() {
		return nil, false, ErrClosed
	}
	if offset != 0 {
		return nil, false, nil
	}
	if len(e.transport.hostOptions) == 0 {
		return nil, false, errors.New("rust: iOS host options are unavailable")
	}
	request, err := json.Marshal(struct {
		Options json.RawMessage `json:"options"`
		Limit   uint32          `json:"limit"`
	}{Options: e.transport.hostOptions, Limit: limit})
	if err != nil {
		return nil, false, err
	}
	requestPointer := C.CBytes(request)
	defer C.free(requestPointer)
	out := C.msime_client_voice_hotwords((*C.uint8_t)(requestPointer), C.size_t(len(request)))
	if out == nil {
		return nil, false, errors.New("rust: msime_client_voice_hotwords returned a null envelope")
	}
	defer C.msime_client_string_free(out)
	data := C.GoBytes(unsafe.Pointer(out), C.int(C.strlen(out)))
	envelope, err := parseEnvelope(data)
	if err != nil {
		return nil, false, err
	}
	if !envelope.OK {
		return nil, false, envelope.Err
	}
	var value struct {
		Hotwords []struct {
			Text   string `json:"text"`
			Pinyin string `json:"pinyin"`
		} `json:"hotwords"`
	}
	if err := json.Unmarshal(envelope.Value, &value); err != nil {
		return nil, false, fmt.Errorf("rust: invalid voice hotwords result: %w", err)
	}
	entries := make([]svc.VoiceDictionaryEntry, 0, len(value.Hotwords))
	for index, hotword := range value.Hotwords {
		entries = append(entries, svc.VoiceDictionaryEntry{Kind: "pinyin", Key: hotword.Pinyin, Value: hotword.Text, Weight: int64(len(value.Hotwords) - index)})
	}
	return entries, false, nil
}

// SnapshotVersionReader 让 Go 路由复用 iOS 静态宿主库的本地快照版本读取。
func (t *cgoTransport) SnapshotVersionReader() svc.SnapshotVersionReader {
	return cgoSnapshotVersionReader{transport: t}
}

type cgoSnapshotVersionReader struct {
	transport *cgoTransport
}

// SnapshotQueueEngine 将需要 native 回调的 process 请求整体交给 iOS 宿主库，避免在 Go 中伪造快照准备状态。
func (t *cgoTransport) SnapshotQueueEngine() svc.SnapshotQueueEngine {
	return cgoSnapshotQueueEngine{transport: t}
}

type cgoSnapshotQueueEngine struct{ transport *cgoTransport }

var _ svc.SnapshotQueueEngine = cgoSnapshotQueueEngine{}

func (e cgoSnapshotQueueEngine) SnapshotQueue(request []byte) ([]byte, error) {
	if e.transport.closed.Load() {
		return nil, ErrClosed
	}
	requestPointer := C.CBytes(request)
	defer C.free(requestPointer)
	out := C.msime_client_snapshot_queue((*C.uint8_t)(requestPointer), C.size_t(len(request)))
	if out == nil {
		return nil, errors.New("rust: msime_client_snapshot_queue returned a null envelope")
	}
	defer C.msime_client_string_free(out)
	return C.GoBytes(unsafe.Pointer(out), C.int(C.strlen(out))), nil
}

var _ svc.SnapshotVersionReader = cgoSnapshotVersionReader{}

func (r cgoSnapshotVersionReader) PreviewLocalVersion(options []byte) (string, error) {
	if r.transport.closed.Load() {
		return "", ErrClosed
	}
	optionsPointer := C.CBytes(options)
	defer C.free(optionsPointer)
	out := C.msime_client_snapshot_version((*C.uint8_t)(optionsPointer), C.size_t(len(options)))
	if out == nil {
		return "", errors.New("rust: msime_client_snapshot_version returned a null envelope")
	}
	defer C.msime_client_string_free(out)
	data := C.GoBytes(unsafe.Pointer(out), C.int(C.strlen(out)))
	envelope, err := parseEnvelope(data)
	if err != nil {
		return "", err
	}
	if !envelope.OK {
		return "", envelope.Err
	}
	var value struct {
		Version string `json:"version"`
	}
	if err := json.Unmarshal(envelope.Value, &value); err != nil || value.Version == "" {
		return "", errors.New("rust: invalid snapshot version result")
	}
	return value.Version, nil
}

// DictionaryValidationEngine 让 Go 路由复用 iOS 静态宿主库的词条规范化。
func (t *cgoTransport) DictionaryValidationEngine() svc.DictionaryValidationEngine {
	return cgoDictionaryValidationEngine{transport: t}
}

type cgoDictionaryValidationEngine struct {
	transport *cgoTransport
}

var _ svc.DictionaryValidationEngine = cgoDictionaryValidationEngine{}

// DictionaryRequestJSONEngine 让 Go 词库路由把完整读取请求交给 iOS Engine ABI。
func (t *cgoTransport) DictionaryRequestJSONEngine() svc.DictionaryRequestJSONEngine {
	return cgoDictionaryRequestJSONEngine{transport: t}
}

type cgoDictionaryRequestJSONEngine struct{ transport *cgoTransport }

var _ svc.DictionaryRequestJSONEngine = cgoDictionaryRequestJSONEngine{}

func (e cgoDictionaryRequestJSONEngine) DictionaryRequest(request []byte) ([]byte, error) {
	if e.transport.closed.Load() {
		return nil, ErrClosed
	}
	requestPointer := C.CBytes(request)
	defer C.free(requestPointer)
	out := C.msime_client_dictionary((*C.uint8_t)(requestPointer), C.size_t(len(request)))
	if out == nil {
		return nil, errors.New("rust: msime_client_dictionary returned a null envelope")
	}
	defer C.msime_client_string_free(out)
	return C.GoBytes(unsafe.Pointer(out), C.int(C.strlen(out))), nil
}

// DictionaryImportEntriesEngine 让 Go 导入预览路由复用 iOS 宿主 ABI。
func (t *cgoTransport) DictionaryImportEntriesEngine() svc.DictionaryImportEntriesEngine {
	return cgoDictionaryImportEntriesEngine{transport: t}
}

type cgoDictionaryImportEntriesEngine struct{ transport *cgoTransport }

var _ svc.DictionaryImportEntriesEngine = cgoDictionaryImportEntriesEngine{}

func (e cgoDictionaryImportEntriesEngine) DictionaryImportEntries(request, resources []byte) ([]byte, error) {
	if e.transport.closed.Load() {
		return nil, ErrClosed
	}
	requestPointer := C.CBytes(request)
	defer C.free(requestPointer)
	resourcesPointer := C.CBytes(resources)
	defer C.free(resourcesPointer)
	out := C.msime_client_dictionary_import_entries(
		(*C.uint8_t)(requestPointer), C.size_t(len(request)),
		(*C.uint8_t)(resourcesPointer), C.size_t(len(resources)),
	)
	if out == nil {
		return nil, errors.New("rust: msime_client_dictionary_import_entries returned a null envelope")
	}
	defer C.msime_client_string_free(out)
	return C.GoBytes(unsafe.Pointer(out), C.int(C.strlen(out))), nil
}

// DictionaryCollectionsEngine 让 Go 词库集合路由复用 iOS 宿主 ABI。
func (t *cgoTransport) DictionaryCollectionsEngine() svc.DictionaryCollectionsEngine {
	return cgoDictionaryCollectionsEngine{transport: t}
}

type cgoDictionaryCollectionsEngine struct{ transport *cgoTransport }

var _ svc.DictionaryCollectionsEngine = cgoDictionaryCollectionsEngine{}

func (e cgoDictionaryCollectionsEngine) DictionaryCollections(request []byte) ([]byte, error) {
	if e.transport.closed.Load() {
		return nil, ErrClosed
	}
	requestPointer := C.CBytes(request)
	defer C.free(requestPointer)
	out := C.msime_client_dictionary_collections((*C.uint8_t)(requestPointer), C.size_t(len(request)))
	if out == nil {
		return nil, errors.New("rust: msime_client_dictionary_collections returned a null envelope")
	}
	defer C.msime_client_string_free(out)
	return C.GoBytes(unsafe.Pointer(out), C.int(C.strlen(out))), nil
}

// UserWordsMirrorEngine 让 Go 个人词条镜像路由复用 iOS 宿主 ABI。
func (t *cgoTransport) UserWordsMirrorEngine() svc.UserWordsMirrorEngine {
	return cgoUserWordsMirrorEngine{transport: t}
}

type cgoUserWordsMirrorEngine struct{ transport *cgoTransport }

var _ svc.UserWordsMirrorEngine = cgoUserWordsMirrorEngine{}

func (e cgoUserWordsMirrorEngine) UserWordsMirror(request []byte) ([]byte, error) {
	if e.transport.closed.Load() {
		return nil, ErrClosed
	}
	requestPointer := C.CBytes(request)
	defer C.free(requestPointer)
	out := C.msime_client_user_words_mirror((*C.uint8_t)(requestPointer), C.size_t(len(request)))
	if out == nil {
		return nil, errors.New("rust: msime_client_user_words_mirror returned a null envelope")
	}
	defer C.msime_client_string_free(out)
	return C.GoBytes(unsafe.Pointer(out), C.int(C.strlen(out))), nil
}

// CommunityEngine 让 Go 社区路由复用 iOS 宿主 ABI。
func (t *cgoTransport) CommunityEngine() svc.CommunityEngine {
	return cgoCommunityEngine{transport: t}
}

type cgoCommunityEngine struct{ transport *cgoTransport }

var _ svc.CommunityEngine = cgoCommunityEngine{}

func (e cgoCommunityEngine) Community(request []byte) ([]byte, error) {
	if e.transport.closed.Load() {
		return nil, ErrClosed
	}
	requestPointer := C.CBytes(request)
	defer C.free(requestPointer)
	out := C.msime_client_community((*C.uint8_t)(requestPointer), C.size_t(len(request)))
	if out == nil {
		return nil, errors.New("rust: msime_client_community returned a null envelope")
	}
	defer C.msime_client_string_free(out)
	return C.GoBytes(unsafe.Pointer(out), C.int(C.strlen(out))), nil
}

// CloudDictionaryEngine 让 Go 云词库路由复用 iOS 宿主原生边界。
func (t *cgoTransport) CloudDictionaryEngine() svc.CloudDictionaryEngine {
	return cgoCloudDictionaryEngine{transport: t}
}

// CloudSyncEngine 让 Go 云同步路由复用 iOS 宿主的原生编排边界。
func (t *cgoTransport) CloudSyncEngine() svc.CloudSyncEngine {
	return cgoCloudSyncEngine{transport: t}
}

type cgoCloudSyncEngine struct{ transport *cgoTransport }

var _ svc.CloudSyncEngine = cgoCloudSyncEngine{}

func (e cgoCloudSyncEngine) CloudSync(request []byte) ([]byte, error) {
	if e.transport.closed.Load() {
		return nil, ErrClosed
	}
	requestPointer := C.CBytes(request)
	defer C.free(requestPointer)
	out := C.msime_client_cloud_sync((*C.uint8_t)(requestPointer), C.size_t(len(request)))
	if out == nil {
		return nil, errors.New("rust: msime_client_cloud_sync returned a null envelope")
	}
	defer C.msime_client_string_free(out)
	return C.GoBytes(unsafe.Pointer(out), C.int(C.strlen(out))), nil
}

// AccountGlossEngine 让 Go 账号释义路由复用 iOS 宿主的原生边界。
func (t *cgoTransport) AccountGlossEngine() svc.AccountGlossEngine {
	return cgoAccountGlossEngine{transport: t}
}

type cgoAccountGlossEngine struct{ transport *cgoTransport }

var _ svc.AccountGlossEngine = cgoAccountGlossEngine{}

func (e cgoAccountGlossEngine) AccountGloss(request []byte) ([]byte, error) {
	if e.transport.closed.Load() {
		return nil, ErrClosed
	}
	requestPointer := C.CBytes(request)
	defer C.free(requestPointer)
	out := C.msime_client_account_gloss((*C.uint8_t)(requestPointer), C.size_t(len(request)))
	if out == nil {
		return nil, errors.New("rust: msime_client_account_gloss returned a null envelope")
	}
	defer C.msime_client_string_free(out)
	return C.GoBytes(unsafe.Pointer(out), C.int(C.strlen(out))), nil
}

// AccountNameEngine 让 Go 昵称路由复用 iOS 宿主的原生纯计算边界。
func (t *cgoTransport) AccountNameEngine() svc.AccountNameEngine {
	return cgoAccountNameEngine{transport: t}
}

type cgoAccountNameEngine struct{ transport *cgoTransport }

var _ svc.AccountNameEngine = cgoAccountNameEngine{}

func (e cgoAccountNameEngine) AccountName(request []byte) ([]byte, error) {
	if e.transport.closed.Load() {
		return nil, ErrClosed
	}
	requestPointer := C.CBytes(request)
	defer C.free(requestPointer)
	out := C.msime_client_account_name((*C.uint8_t)(requestPointer), C.size_t(len(request)))
	if out == nil {
		return nil, errors.New("rust: msime_client_account_name returned a null envelope")
	}
	defer C.msime_client_string_free(out)
	return C.GoBytes(unsafe.Pointer(out), C.int(C.strlen(out))), nil
}

// CommonPhrasesEngine 让 Go 常用语路由复用 iOS 宿主的原生存储边界。
func (t *cgoTransport) CommonPhrasesEngine() svc.CommonPhrasesEngine {
	return cgoCommonPhrasesEngine{transport: t}
}

type cgoCommonPhrasesEngine struct{ transport *cgoTransport }

var _ svc.CommonPhrasesEngine = cgoCommonPhrasesEngine{}

func (e cgoCommonPhrasesEngine) CommonPhrases(request []byte) ([]byte, error) {
	if e.transport.closed.Load() {
		return nil, ErrClosed
	}
	requestPointer := C.CBytes(request)
	defer C.free(requestPointer)
	out := C.msime_client_common_phrases((*C.uint8_t)(requestPointer), C.size_t(len(request)))
	if out == nil {
		return nil, errors.New("rust: msime_client_common_phrases returned a null envelope")
	}
	defer C.msime_client_string_free(out)
	return C.GoBytes(unsafe.Pointer(out), C.int(C.strlen(out))), nil
}

// AccountIOSSettingsEngine 让 Go 设置同步路由复用 iOS 宿主的原生映射边界。
func (t *cgoTransport) AccountIOSSettingsEngine() svc.AccountIOSSettingsEngine {
	return cgoAccountIOSSettingsEngine{transport: t}
}

type cgoAccountIOSSettingsEngine struct{ transport *cgoTransport }

var _ svc.AccountIOSSettingsEngine = cgoAccountIOSSettingsEngine{}

func (e cgoAccountIOSSettingsEngine) AccountIOSSettingsExport(request []byte) ([]byte, error) {
	return e.call(request, false)
}

func (e cgoAccountIOSSettingsEngine) AccountIOSSettingsApply(request []byte) ([]byte, error) {
	return e.call(request, true)
}

func (e cgoAccountIOSSettingsEngine) call(request []byte, apply bool) ([]byte, error) {
	if e.transport.closed.Load() {
		return nil, ErrClosed
	}
	requestPointer := C.CBytes(request)
	defer C.free(requestPointer)
	var out *C.char
	if apply {
		out = C.msime_client_account_ios_settings_apply((*C.uint8_t)(requestPointer), C.size_t(len(request)))
	} else {
		out = C.msime_client_account_ios_settings_export((*C.uint8_t)(requestPointer), C.size_t(len(request)))
	}
	if out == nil {
		return nil, errors.New("rust: iOS account settings ABI returned a null envelope")
	}
	defer C.msime_client_string_free(out)
	return C.GoBytes(unsafe.Pointer(out), C.int(C.strlen(out))), nil
}

type cgoCloudDictionaryEngine struct{ transport *cgoTransport }

var _ svc.CloudDictionaryEngine = cgoCloudDictionaryEngine{}

func (e cgoCloudDictionaryEngine) CloudDictionary(request []byte) ([]byte, error) {
	if e.transport.closed.Load() {
		return nil, ErrClosed
	}
	requestPointer := C.CBytes(request)
	defer C.free(requestPointer)
	out := C.msime_client_cloud_dictionary((*C.uint8_t)(requestPointer), C.size_t(len(request)))
	if out == nil {
		return nil, errors.New("rust: msime_client_cloud_dictionary returned a null envelope")
	}
	defer C.msime_client_string_free(out)
	return C.GoBytes(unsafe.Pointer(out), C.int(C.strlen(out))), nil
}

// PersonalDictionaryRequestEngine 让 Go 个人词库路由复用 iOS 宿主的队列与 Engine ABI。
func (t *cgoTransport) PersonalDictionaryRequestEngine() svc.PersonalDictionaryRequestEngine {
	return cgoPersonalDictionaryRequestEngine{transport: t}
}

type cgoPersonalDictionaryRequestEngine struct{ transport *cgoTransport }

var _ svc.PersonalDictionaryRequestEngine = cgoPersonalDictionaryRequestEngine{}

func (e cgoPersonalDictionaryRequestEngine) PersonalDictionaryRequest(request []byte) ([]byte, error) {
	if e.transport.closed.Load() {
		return nil, ErrClosed
	}
	requestPointer := C.CBytes(request)
	defer C.free(requestPointer)
	out := C.msime_client_personal_dictionary_request((*C.uint8_t)(requestPointer), C.size_t(len(request)))
	if out == nil {
		return nil, errors.New("rust: msime_client_personal_dictionary_request returned a null envelope")
	}
	defer C.msime_client_string_free(out)
	return C.GoBytes(unsafe.Pointer(out), C.int(C.strlen(out))), nil
}

// PersonalDictionarySyncEngine 让 Go 个人词库同步路由复用 iOS 宿主 ABI。
func (t *cgoTransport) PersonalDictionarySyncEngine() svc.PersonalDictionarySyncEngine {
	return cgoPersonalDictionarySyncEngine{transport: t}
}

type cgoPersonalDictionarySyncEngine struct{ transport *cgoTransport }

var _ svc.PersonalDictionarySyncEngine = cgoPersonalDictionarySyncEngine{}

func (e cgoPersonalDictionarySyncEngine) PersonalDictionarySync(request []byte) ([]byte, error) {
	if e.transport.closed.Load() {
		return nil, ErrClosed
	}
	requestPointer := C.CBytes(request)
	defer C.free(requestPointer)
	out := C.msime_client_personal_dictionary_sync((*C.uint8_t)(requestPointer), C.size_t(len(request)))
	if out == nil {
		return nil, errors.New("rust: msime_client_personal_dictionary_sync returned a null envelope")
	}
	defer C.msime_client_string_free(out)
	return C.GoBytes(unsafe.Pointer(out), C.int(C.strlen(out))), nil
}

func (e cgoDictionaryValidationEngine) UserDictionaryValidate(entry svc.DictionaryValidationEntry) (svc.DictionaryValidationEntry, error) {
	if e.transport.closed.Load() {
		return svc.DictionaryValidationEntry{}, ErrClosed
	}
	request, err := json.Marshal(entry)
	if err != nil {
		return svc.DictionaryValidationEntry{}, err
	}
	requestPointer := C.CBytes(request)
	defer C.free(requestPointer)
	out := C.msime_client_dictionary_validate((*C.uint8_t)(requestPointer), C.size_t(len(request)))
	if out == nil {
		return svc.DictionaryValidationEntry{}, errors.New("rust: msime_client_dictionary_validate returned a null envelope")
	}
	defer C.msime_client_string_free(out)
	data := C.GoBytes(unsafe.Pointer(out), C.int(C.strlen(out)))
	envelope, err := parseEnvelope(data)
	if err != nil {
		return svc.DictionaryValidationEntry{}, err
	}
	if !envelope.OK {
		return svc.DictionaryValidationEntry{}, envelope.Err
	}
	var normalized svc.DictionaryValidationEntry
	if err := json.Unmarshal(envelope.Value, &normalized); err != nil {
		return svc.DictionaryValidationEntry{}, fmt.Errorf("rust: invalid dictionary validation result: %w", err)
	}
	return normalized, nil
}

func (t *cgoTransport) Call(ctx context.Context, method string, params []byte) ([]byte, error) {
	if err := ctx.Err(); err != nil {
		return nil, err
	}
	if t.closed.Load() {
		return nil, ErrClosed
	}
	m := C.CBytes([]byte(method))
	defer C.free(m)
	var p unsafe.Pointer
	if len(params) > 0 {
		p = C.CBytes(params)
		defer C.free(p)
	}
	out := C.msime_client_call((*C.uint8_t)(m), C.size_t(len(method)), (*C.uint8_t)(p), C.size_t(len(params)))
	if out == nil {
		return nil, errors.New("rust: msime_client_call returned a null envelope")
	}
	defer C.msime_client_string_free(out)
	return C.GoBytes(unsafe.Pointer(out), C.int(C.strlen(out))), nil
}

func (t *cgoTransport) Close() error {
	t.closed.Store(true)
	return nil
}

// TranslationGlossSaver 让 Go 路由复用 iOS 静态宿主库的释义持久化实现。
func (t *cgoTransport) TranslationGlossSaver() svc.TranslationGlossSaver {
	return cgoTranslationGlossSaver{transport: t}
}

type cgoTranslationGlossSaver struct {
	transport *cgoTransport
}

var _ svc.TranslationGlossSaver = cgoTranslationGlossSaver{}

func (s cgoTranslationGlossSaver) SaveTranslationGloss(request []byte, userData string) ([]byte, error) {
	if s.transport.closed.Load() {
		return nil, ErrClosed
	}
	requestPointer := C.CBytes(request)
	defer C.free(requestPointer)
	userDataBytes := []byte(userData)
	userDataPointer := C.CBytes(userDataBytes)
	defer C.free(userDataPointer)
	out := C.msime_client_translation_gloss_save(
		(*C.uint8_t)(requestPointer),
		C.size_t(len(request)),
		(*C.uint8_t)(userDataPointer),
		C.size_t(len(userDataBytes)),
	)
	if out == nil {
		return nil, errors.New("rust: msime_client_translation_gloss_save returned a null envelope")
	}
	defer C.msime_client_string_free(out)
	return C.GoBytes(unsafe.Pointer(out), C.int(C.strlen(out))), nil
}

// CandidateGlossProcessor 让 Go 路由复用 iOS 静态宿主库的候选释义查询。
func (t *cgoTransport) CandidateGlossProcessor() svc.CandidateGlossProcessor {
	return cgoCandidateGlossProcessor{transport: t}
}

type cgoCandidateGlossProcessor struct {
	transport *cgoTransport
}

var _ svc.CandidateGlossProcessor = cgoCandidateGlossProcessor{}

func (p cgoCandidateGlossProcessor) ProcessCandidateGloss(request []byte, resources string) ([]byte, error) {
	if p.transport.closed.Load() {
		return nil, ErrClosed
	}
	requestPointer := C.CBytes(request)
	defer C.free(requestPointer)
	resourcesBytes := []byte(resources)
	resourcesPointer := C.CBytes(resourcesBytes)
	defer C.free(resourcesPointer)
	out := C.msime_client_candidate_gloss_request(
		(*C.uint8_t)(requestPointer),
		C.size_t(len(request)),
		(*C.uint8_t)(resourcesPointer),
		C.size_t(len(resourcesBytes)),
	)
	if out == nil {
		return nil, errors.New("rust: msime_client_candidate_gloss_request returned a null envelope")
	}
	defer C.msime_client_string_free(out)
	return C.GoBytes(unsafe.Pointer(out), C.int(C.strlen(out))), nil
}

// GlossBreakdownEngine 让 Go 路由复用 iOS 静态宿主库的候选拆词释义查询。
func (t *cgoTransport) GlossBreakdownEngine() svc.GlossBreakdownEngine {
	return cgoGlossBreakdownEngine{transport: t}
}

type cgoGlossBreakdownEngine struct {
	transport *cgoTransport
}

var _ svc.GlossBreakdownEngine = cgoGlossBreakdownEngine{}

func (e cgoGlossBreakdownEngine) GlossBreakdown(request []byte, resources string) (json.RawMessage, error) {
	if e.transport.closed.Load() {
		return nil, ErrClosed
	}
	requestPointer := C.CBytes(request)
	defer C.free(requestPointer)
	resourcesBytes := []byte(resources)
	resourcesPointer := C.CBytes(resourcesBytes)
	defer C.free(resourcesPointer)
	out := C.msime_client_gloss_breakdown_request(
		(*C.uint8_t)(requestPointer),
		C.size_t(len(request)),
		(*C.uint8_t)(resourcesPointer),
		C.size_t(len(resourcesBytes)),
	)
	if out == nil {
		return nil, errors.New("rust: msime_client_gloss_breakdown_request returned a null envelope")
	}
	defer C.msime_client_string_free(out)
	return json.RawMessage(C.GoBytes(unsafe.Pointer(out), C.int(C.strlen(out)))), nil
}

// LearnedTranslationEngine 让 Go 路由复用 iOS 静态宿主库的已学习释义存取。
func (t *cgoTransport) LearnedTranslationEngine() svc.LearnedTranslationEngine {
	return cgoLearnedTranslationEngine{transport: t}
}

type cgoLearnedTranslationEngine struct {
	transport *cgoTransport
}

var _ svc.LearnedTranslationEngine = cgoLearnedTranslationEngine{}

func (e cgoLearnedTranslationEngine) LearnedTranslation(request []byte) (json.RawMessage, error) {
	if e.transport.closed.Load() {
		return nil, ErrClosed
	}
	requestPointer := C.CBytes(request)
	defer C.free(requestPointer)
	out := C.msime_client_learned_translation_request(
		(*C.uint8_t)(requestPointer),
		C.size_t(len(request)),
	)
	if out == nil {
		return nil, errors.New("rust: msime_client_learned_translation_request returned a null envelope")
	}
	defer C.msime_client_string_free(out)
	return json.RawMessage(C.GoBytes(unsafe.Pointer(out), C.int(C.strlen(out)))), nil
}

// DictionaryHansEngine 让 Go 路由复用 iOS 静态宿主库的汉字词条预览。
func (t *cgoTransport) DictionaryHansEngine() svc.DictionaryHansEngine {
	return cgoDictionaryHansEngine{transport: t}
}

type cgoDictionaryHansEngine struct {
	transport *cgoTransport
}

var _ svc.DictionaryHansEngine = cgoDictionaryHansEngine{}

func (e cgoDictionaryHansEngine) DictionaryHansEntries(text []byte, resources string) (json.RawMessage, error) {
	if e.transport.closed.Load() {
		return nil, ErrClosed
	}
	textPointer := C.CBytes(text)
	defer C.free(textPointer)
	resourcesBytes := []byte(resources)
	resourcesPointer := C.CBytes(resourcesBytes)
	defer C.free(resourcesPointer)
	out := C.msime_client_dictionary_hans_entries(
		(*C.uint8_t)(textPointer),
		C.size_t(len(text)),
		(*C.uint8_t)(resourcesPointer),
		C.size_t(len(resourcesBytes)),
	)
	if out == nil {
		return nil, errors.New("rust: msime_client_dictionary_hans_entries returned a null envelope")
	}
	defer C.msime_client_string_free(out)
	return json.RawMessage(C.GoBytes(unsafe.Pointer(out), C.int(C.strlen(out)))), nil
}

// PronunciationEngine 让 Go 路由复用 iOS 静态宿主库的发音查询。
func (t *cgoTransport) PronunciationEngine() svc.PronunciationEngine {
	return cgoPronunciationEngine{transport: t}
}

type cgoPronunciationEngine struct {
	transport *cgoTransport
}

var _ svc.PronunciationEngine = cgoPronunciationEngine{}

func (e cgoPronunciationEngine) Pronunciation(request []byte, resources string) (json.RawMessage, error) {
	if e.transport.closed.Load() {
		return nil, ErrClosed
	}
	requestPointer := C.CBytes(request)
	defer C.free(requestPointer)
	resourcesBytes := []byte(resources)
	resourcesPointer := C.CBytes(resourcesBytes)
	defer C.free(resourcesPointer)
	out := C.msime_client_pronunciation_request(
		(*C.uint8_t)(requestPointer),
		C.size_t(len(request)),
		(*C.uint8_t)(resourcesPointer),
		C.size_t(len(resourcesBytes)),
	)
	if out == nil {
		return nil, errors.New("rust: msime_client_pronunciation_request returned a null envelope")
	}
	defer C.msime_client_string_free(out)
	return json.RawMessage(C.GoBytes(unsafe.Pointer(out), C.int(C.strlen(out)))), nil
}

// EnglishCompletionsEngine 让 Go 路由复用 iOS 静态宿主库的英文补全查询。
func (t *cgoTransport) EnglishCompletionsEngine() svc.EnglishCompletionsEngine {
	return cgoEnglishCompletionsEngine{transport: t}
}

type cgoEnglishCompletionsEngine struct {
	transport *cgoTransport
}

var _ svc.EnglishCompletionsEngine = cgoEnglishCompletionsEngine{}

func (e cgoEnglishCompletionsEngine) EnglishCompletions(request []byte, resources string) (json.RawMessage, error) {
	if e.transport.closed.Load() {
		return nil, ErrClosed
	}
	requestPointer := C.CBytes(request)
	defer C.free(requestPointer)
	resourcesBytes := []byte(resources)
	resourcesPointer := C.CBytes(resourcesBytes)
	defer C.free(resourcesPointer)
	out := C.msime_client_english_completions_request(
		(*C.uint8_t)(requestPointer),
		C.size_t(len(request)),
		(*C.uint8_t)(resourcesPointer),
		C.size_t(len(resourcesBytes)),
	)
	if out == nil {
		return nil, errors.New("rust: msime_client_english_completions_request returned a null envelope")
	}
	defer C.msime_client_string_free(out)
	return json.RawMessage(C.GoBytes(unsafe.Pointer(out), C.int(C.strlen(out)))), nil
}

// EmojiCatalogEngine 让 Go 路由复用 iOS 静态宿主库的表情目录查询。
func (t *cgoTransport) EmojiCatalogEngine() svc.EmojiCatalogEngine {
	return cgoEmojiCatalogEngine{transport: t}
}

type cgoEmojiCatalogEngine struct {
	transport *cgoTransport
}

var _ svc.EmojiCatalogEngine = cgoEmojiCatalogEngine{}

func (e cgoEmojiCatalogEngine) EmojiCatalog(request []byte, resources string) (json.RawMessage, error) {
	if e.transport.closed.Load() {
		return nil, ErrClosed
	}
	requestPointer := C.CBytes(request)
	defer C.free(requestPointer)
	resourcesBytes := []byte(resources)
	resourcesPointer := C.CBytes(resourcesBytes)
	defer C.free(resourcesPointer)
	out := C.msime_client_emoji_catalog_request(
		(*C.uint8_t)(requestPointer),
		C.size_t(len(request)),
		(*C.uint8_t)(resourcesPointer),
		C.size_t(len(resourcesBytes)),
	)
	if out == nil {
		return nil, errors.New("rust: msime_client_emoji_catalog_request returned a null envelope")
	}
	defer C.msime_client_string_free(out)
	return json.RawMessage(C.GoBytes(unsafe.Pointer(out), C.int(C.strlen(out)))), nil
}

// platformTransport is the iOS transport: cgo into the app's statically linked Rust core.
func platformTransport(env hostenv.Env, _ *core.Scope) (Transport, error) {
	var hostOptions []byte
	if env.HostOptions != "" {
		var err error
		hostOptions, err = os.ReadFile(env.HostOptions)
		if err != nil {
			return nil, fmt.Errorf("rust: read iOS host options: %w", err)
		}
	}
	return &cgoTransport{hostOptions: hostOptions}, nil
}
