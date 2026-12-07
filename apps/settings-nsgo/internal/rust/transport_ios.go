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
	"io"
	"os"
	"sync/atomic"
	"time"
	"unsafe"

	"github.com/go-json-experiment/json/jsontext"
	"github.com/nsgo-dev/nsgo/core"

	"msime/core/account"
	"msime/core/dictionary/query"
	"msime/core/svc"
	msimeengine "msime/engine-go"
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

func (e cgoE2ECodec) E2EHasIdentity(domain, value string) (bool, error) {
	if e.transport.closed.Load() {
		return false, ErrClosed
	}
	return msimeengine.E2EHasIdentity(domain, value)
}

func (e cgoE2ECodec) E2EOtherIdentity(domain string, stored *string, value string) (*string, error) {
	if e.transport.closed.Load() {
		return nil, ErrClosed
	}
	return msimeengine.E2EOtherIdentity(domain, stored, value)
}

// VoiceHotwordsEngine 复用个人词库的 Go Engine 适配器。
func (t *cgoTransport) VoiceHotwordsEngine() svc.VoiceHotwordsEngine {
	return cgoVoiceHotwordsEngine{engine: cgoPersonalDictionaryEngine{transport: t}}
}

type cgoVoiceHotwordsEngine struct{ engine cgoPersonalDictionaryEngine }

var _ svc.VoiceHotwordsEngine = cgoVoiceHotwordsEngine{}

func (e cgoVoiceHotwordsEngine) UserDictionaryList(resources, userData, cache, dictionaries string, offset, limit uint32) ([]svc.VoiceDictionaryEntry, bool, error) {
	entries, more, err := e.engine.UserDictionaryList(resources, userData, cache, dictionaries, offset, limit)
	if err != nil {
		return nil, false, err
	}
	rows := make([]svc.VoiceDictionaryEntry, len(entries))
	for index, entry := range entries {
		rows[index] = svc.VoiceDictionaryEntry{Kind: entry.Kind, Key: entry.Key, Value: entry.Value, Weight: entry.Weight}
	}
	return rows, more, nil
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

// DictionaryLearningCountEngine 让 Go 个人词库请求复用 iOS 宿主的学习记录计数 ABI。
func (t *cgoTransport) DictionaryLearningCountEngine() svc.DictionaryLearningCountEngine {
	return cgoDictionaryLearningCountEngine{transport: t}
}

type cgoDictionaryLearningCountEngine struct{ transport *cgoTransport }

var _ svc.DictionaryLearningCountEngine = cgoDictionaryLearningCountEngine{}

func (e cgoDictionaryLearningCountEngine) DictionaryLearningCount(resources, userData, cache, dictionaries string) (uint64, *uint64, error) {
	if e.transport.closed.Load() {
		return 0, nil, ErrClosed
	}
	if len(e.transport.hostOptions) == 0 {
		return 0, nil, errors.New("rust: iOS host options are unavailable")
	}
	var options map[string]json.RawMessage
	if err := json.Unmarshal(e.transport.hostOptions, &options); err != nil || options == nil {
		return 0, nil, errors.New("rust: invalid iOS host options")
	}
	for name, value := range map[string]string{"resources": resources, "user_data": userData, "cache": cache, "dictionaries": dictionaries} {
		encoded, err := json.Marshal(value)
		if err != nil {
			return 0, nil, err
		}
		options[name] = encoded
	}
	action, err := json.Marshal(map[string]any{"operation": "learning_count"})
	if err != nil {
		return 0, nil, err
	}
	request, err := json.Marshal(map[string]any{"options": options, "action": json.RawMessage(action)})
	if err != nil {
		return 0, nil, err
	}
	answer, err := (cgoDictionaryRequestJSONEngine{transport: e.transport}).DictionaryRequest(request)
	if err != nil {
		return 0, nil, err
	}
	envelope, err := parseEnvelope(answer)
	if err != nil {
		return 0, nil, err
	}
	if !envelope.OK {
		return 0, nil, envelope.Err
	}
	var value struct {
		Count  uint64  `json:"count"`
		Habits *uint64 `json:"habits"`
	}
	if err := json.Unmarshal(envelope.Value, &value); err != nil {
		return 0, nil, err
	}
	return value.Count, value.Habits, nil
}

// DictionaryCountEngine 让 Go count 路由复用 iOS 宿主的只读 dictionary ABI。
func (t *cgoTransport) DictionaryCountEngine() svc.DictionaryCountEngine {
	return cgoDictionaryCountEngine{transport: t}
}

type cgoDictionaryCountEngine struct{ transport *cgoTransport }

var _ svc.DictionaryCountEngine = cgoDictionaryCountEngine{}

func (e cgoDictionaryCountEngine) DictionaryCount(request []byte) ([]byte, error) {
	return (cgoDictionaryRequestJSONEngine{transport: e.transport}).DictionaryRequest(request)
}

// DictionaryRequestEngine 让 Go 词典查询复用 iOS 宿主的只读 dictionary ABI。
func (t *cgoTransport) DictionaryRequestEngine() svc.DictionaryRequestEngine {
	return cgoDictionaryQueryEngine{transport: t}
}

type cgoDictionaryQueryEngine struct{ transport *cgoTransport }

var _ svc.DictionaryRequestEngine = cgoDictionaryQueryEngine{}

func (e cgoDictionaryQueryEngine) OpenDictionaryReader(paths query.Paths) (query.Reader, error) {
	if e.transport.closed.Load() {
		return nil, ErrClosed
	}
	return &cgoDictionaryReader{transport: e.transport, paths: paths}, nil
}

type cgoDictionaryReader struct {
	transport *cgoTransport
	paths     query.Paths
}

func (r *cgoDictionaryReader) Close() error { return nil }

func (r *cgoDictionaryReader) Read(request query.ReadRequest) (query.RawPage, error) {
	if r.transport.closed.Load() {
		return query.RawPage{}, ErrClosed
	}
	action := map[string]any{"offset": request.Offset, "limit": request.Limit}
	switch request.Operation {
	case "personal", "table":
		action["operation"] = "list"
		if request.Kind != "" {
			action["kind"] = request.Kind
		}
		if request.Query != "" {
			action["query"] = request.Query
		}
		if request.Operation == "personal" {
			action["user_only"] = true
		}
	case "resource":
		action["operation"] = "browse"
		action["kind"] = request.Kind
		action["query"] = request.Query
	case "export":
		action["operation"] = "export"
		action["kind"] = request.Kind
		action["format"] = "standard"
	case "export_all":
		return query.RawPage{}, query.ErrRead
	default:
		return query.RawPage{}, query.ErrRead
	}
	options, err := r.options()
	if err != nil {
		return query.RawPage{}, err
	}
	requestBytes, err := json.Marshal(map[string]any{"options": options, "action": action})
	if err != nil {
		return query.RawPage{}, err
	}
	answer, err := (cgoDictionaryRequestJSONEngine{transport: r.transport}).DictionaryRequest(requestBytes)
	if err != nil {
		return query.RawPage{}, err
	}
	envelope, err := parseEnvelope(answer)
	if err != nil {
		return query.RawPage{}, err
	}
	if !envelope.OK {
		return query.RawPage{}, cgoDictionaryQueryError(envelope.Err)
	}
	var value struct {
		Entries []struct {
			Kind   string `json:"kind"`
			Key    string `json:"key"`
			Value  string `json:"value"`
			Weight int64  `json:"weight"`
			Source string `json:"source"`
		} `json:"entries"`
		HasMore   bool `json:"has_more"`
		Available bool `json:"available"`
	}
	if err := json.Unmarshal(envelope.Value, &value); err != nil {
		return query.RawPage{}, err
	}
	page := query.RawPage{HasMore: value.HasMore, Available: value.Available}
	for _, entry := range value.Entries {
		page.Entries = append(page.Entries, query.RawEntry{Kind: entry.Kind, Key: entry.Key, Value: entry.Value, Weight: entry.Weight, UserInserted: entry.Source == "user"})
	}
	return page, nil
}

func (r *cgoDictionaryReader) options() (map[string]json.RawMessage, error) {
	if len(r.transport.hostOptions) == 0 {
		return nil, errors.New("rust: iOS host options are unavailable")
	}
	var options map[string]json.RawMessage
	if err := json.Unmarshal(r.transport.hostOptions, &options); err != nil || options == nil {
		return nil, errors.New("rust: invalid iOS host options")
	}
	for name, value := range map[string]string{"resources": r.paths.Resources, "user_data": r.paths.UserData, "cache": r.paths.Cache, "dictionaries": r.paths.Dictionaries} {
		encoded, err := json.Marshal(value)
		if err != nil {
			return nil, err
		}
		options[name] = encoded
	}
	return options, nil
}

func cgoDictionaryQueryError(err *Error) error {
	if err == nil {
		return query.ErrRead
	}
	switch err.Code {
	case "dictionary maintenance busy":
		return query.ErrBusy
	case "dictionary access unavailable":
		return query.ErrAccess
	case "invalid dictionary page":
		return query.ErrPage
	case "invalid dictionary export":
		return query.ErrExport
	default:
		return query.ErrRead
	}
}

// WubiCodesEngine 让 Go 五笔查码路由复用 iOS 宿主的只读词库 ABI。
func (t *cgoTransport) WubiCodesEngine() svc.WubiCodesEngine {
	return cgoWubiCodesEngine{transport: t}
}

type cgoWubiCodesEngine struct{ transport *cgoTransport }

var _ svc.WubiCodesEngine = cgoWubiCodesEngine{}

func (e cgoWubiCodesEngine) WubiCodes(resources, userData, cache, dictionaries, text string) (json.RawMessage, error) {
	if e.transport.closed.Load() {
		return nil, ErrClosed
	}
	if len(e.transport.hostOptions) == 0 {
		return nil, errors.New("rust: iOS host options are unavailable")
	}
	var options map[string]json.RawMessage
	if err := json.Unmarshal(e.transport.hostOptions, &options); err != nil || options == nil {
		return nil, errors.New("rust: invalid iOS host options")
	}
	for name, value := range map[string]string{"resources": resources, "user_data": userData, "cache": cache, "dictionaries": dictionaries} {
		encoded, err := json.Marshal(value)
		if err != nil {
			return nil, err
		}
		options[name] = encoded
	}
	action, err := json.Marshal(map[string]any{"operation": "wubi_codes", "text": text})
	if err != nil {
		return nil, err
	}
	request, err := json.Marshal(struct {
		Options map[string]json.RawMessage `json:"options"`
		Action  json.RawMessage            `json:"action"`
	}{Options: options, Action: action})
	if err != nil {
		return nil, err
	}
	answer, err := (cgoDictionaryRequestJSONEngine{transport: e.transport}).DictionaryRequest(request)
	if err != nil {
		return nil, err
	}
	envelope, err := parseEnvelope(answer)
	if err != nil {
		return nil, err
	}
	if !envelope.OK {
		return nil, envelope.Err
	}
	return envelope.Value, nil
}

// PersonalDictionaryEngine 让 Go 个人词库同步复用 iOS 宿主的列表和编辑 ABI。
func (t *cgoTransport) PersonalDictionaryEngine() svc.PersonalDictionaryEngine {
	return cgoPersonalDictionaryEngine{transport: t}
}

type cgoPersonalDictionaryEngine struct{ transport *cgoTransport }

var _ svc.PersonalDictionaryEngine = cgoPersonalDictionaryEngine{}

func (e cgoPersonalDictionaryEngine) UserDictionaryList(resources, userData, cache, dictionaries string, offset, limit uint32) ([]svc.PersonalDictionaryEntry, bool, error) {
	data, err := e.dictionaryRequest(resources, userData, cache, dictionaries, map[string]any{"operation": "list", "offset": offset, "limit": limit})
	if err != nil {
		return nil, false, err
	}
	var value struct {
		Entries []svc.PersonalDictionaryEntry `json:"entries"`
		HasMore bool                          `json:"has_more"`
	}
	if err := json.Unmarshal(data, &value); err != nil {
		return nil, false, fmt.Errorf("rust: invalid personal dictionary list result: %w", err)
	}
	return value.Entries, value.HasMore, nil
}

func (e cgoPersonalDictionaryEngine) UserDictionaryEdit(resources, userData, cache, dictionaries string, previous, replacement *svc.PersonalDictionaryEntry, requestID string) error {
	_, err := e.dictionaryRequest(resources, userData, cache, dictionaries, map[string]any{"operation": "edit", "previous": previous, "replacement": replacement, "request_id": requestID})
	return err
}

func (e cgoPersonalDictionaryEngine) UserDictionaryReset(resources, userData, cache, dictionaries string) error {
	_, err := e.dictionaryRequestWithOptions(resources, userData, cache, dictionaries, map[string]any{"operation": "reset"}, true)
	return err
}

func (e cgoPersonalDictionaryEngine) dictionaryRequest(resources, userData, cache, dictionaries string, action any) ([]byte, error) {
	return e.dictionaryRequestWithOptions(resources, userData, cache, dictionaries, action, false)
}

func (e cgoPersonalDictionaryEngine) dictionaryRequestWithOptions(resources, userData, cache, dictionaries string, action any, reset bool) ([]byte, error) {
	if e.transport.closed.Load() {
		return nil, ErrClosed
	}
	if len(e.transport.hostOptions) == 0 {
		return nil, errors.New("rust: iOS host options are unavailable")
	}
	var options map[string]json.RawMessage
	if err := json.Unmarshal(e.transport.hostOptions, &options); err != nil || options == nil {
		return nil, errors.New("rust: invalid iOS host options")
	}
	for name, value := range map[string]string{"resources": resources, "user_data": userData, "cache": cache, "dictionaries": dictionaries} {
		encoded, err := json.Marshal(value)
		if err != nil {
			return nil, err
		}
		options[name] = encoded
	}
	if reset {
		// Go owns pending-learning cleanup and collection requeue around this call.
		delete(options, "preferences_directory")
	}
	actionBytes, err := json.Marshal(action)
	if err != nil {
		return nil, err
	}
	request, err := json.Marshal(struct {
		Options map[string]json.RawMessage `json:"options"`
		Action  json.RawMessage            `json:"action"`
	}{Options: options, Action: actionBytes})
	if err != nil {
		return nil, err
	}
	answer, err := (cgoDictionaryRequestJSONEngine{transport: e.transport}).DictionaryRequest(request)
	if err != nil {
		return nil, err
	}
	envelope, err := parseEnvelope(answer)
	if err != nil {
		return nil, err
	}
	if !envelope.OK {
		return nil, envelope.Err
	}
	return envelope.Value, nil
}

type cgoNoopMaintenanceLease struct{}

func (cgoNoopMaintenanceLease) Close() error { return nil }

// AcquireMaintenanceLease 保持 Go 批处理边界，实际词库占用由每次 msime_client_dictionary 写入取得。
func (t *cgoTransport) AcquireMaintenanceLease(_, _ string, _ time.Duration) (io.Closer, error) {
	if t.closed.Load() {
		return nil, ErrClosed
	}
	return cgoNoopMaintenanceLease{}, nil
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

// LocalTranslationEngine 让 Go 路由通过 iOS 宿主的通用 dispatch ABI 执行本地翻译任务。
func (t *cgoTransport) LocalTranslationEngine() svc.LocalTranslationEngine { return t }

var _ svc.LocalTranslationEngine = (*cgoTransport)(nil)

func (t *cgoTransport) LocalTranslation(ctx context.Context, method string, request []byte) ([]byte, error) {
	return t.Call(ctx, method, request)
}

func (t *cgoTransport) SessionStoreEngine() svc.SessionStoreEngine { return t }

var _ svc.SessionStoreEngine = (*cgoTransport)(nil)

func (t *cgoTransport) SessionStore(ctx context.Context, request []byte) ([]byte, error) {
	return t.Call(ctx, "session_store", request)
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
