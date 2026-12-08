package svc

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"unicode/utf8"

	"msime/core/account"
	"msime/core/base/pathtrust"
	"msime/core/base/sjson"
	"msime/core/base/text"
	"msime/core/wire"
)

const cloudDictionaryGoRequestLimit = 4 * 1024 * 1024

type cloudDictionaryCall struct {
	sjson.DenyUnknownFields
	Directory       *string         `json:"directory"`
	LegacyDirectory *string         `json:"legacy_directory"`
	SessionStore    *uint64         `json:"session_store"`
	Options         json.RawMessage `json:"options"`
	SnapshotDir     *string         `json:"snapshot_directory"`
	Action          json.RawMessage `json:"action"`
}

func init() { addArea("cloud_dictionary", cloudDictionaryRegister) }

func cloudDictionaryRegister(c *wire.Core, d *Deps) {
	snapshots := newCloudSnapshotApplications()
	c.OnClose(snapshots.close)
	Handle(c, Spec{
		Name:  "cloud_dictionary",
		Flags: FlagJobAllowed | FlagAcceptsStore,
		Shape: wire.ShapeBuf,
		Args:  []wire.Arg{{Name: "request", Enc: wire.EncJSON}},
	}, func(r *Request) []byte { return cloudDictionary(r, d, snapshots) })
}

func cloudDictionary(r *Request, d *Deps, snapshots *cloudSnapshotApplications) []byte {
	if len(r.Params) == 0 || len(r.Params) > cloudDictionaryGoRequestLimit {
		return Err("invalid_cloud_dictionary", nil)
	}
	var call cloudDictionaryCall
	if sjson.Unmarshal(r.Params, &call) != nil || len(call.Action) == 0 || string(call.Action) == "null" {
		return Err("invalid_cloud_dictionary", nil)
	}
	var operation struct {
		Operation string `json:"operation"`
	}
	if sjson.Unmarshal(call.Action, &operation) != nil {
		return Err("invalid_cloud_dictionary", nil)
	}
	fileExport := operation.Operation == "export_file" || operation.Operation == "snapshot_export_file"
	fileRestore := operation.Operation == "snapshot_restore_preview_file" || operation.Operation == "snapshot_restore_file"
	optionsAbsent := len(call.Options) == 0 || (fileExport || fileRestore) && string(bytes.TrimSpace(call.Options)) == "null"
	if !optionsAbsent && !cloudDictionaryOptionsObject(call.Options) {
		return Err("invalid_cloud_dictionary", nil)
	}
	if call.SessionStore != nil {
		if operation.Operation == "snapshot_export" {
			return cloudDictionarySnapshotExport(r, d, call)
		}
		if operation.Operation == "snapshot_restore_preview" {
			return cloudDictionarySnapshotRestorePreview(r, d, call)
		}
		if operation.Operation == "snapshot_restore" {
			return cloudDictionarySnapshotRestore(r, d, call)
		}
		if operation.Operation == "snapshot_restore_cancel" {
			return Err("snapshot_unavailable", nil)
		}
		if operation.Operation == "snapshot_restore_native" {
			return Err("snapshot_unavailable", nil)
		}
		if operation.Operation == "snapshot_choose_restore" {
			return Err("snapshot_unavailable", nil)
		}
		if cloudDictionarySessionStoreFileOperation(operation.Operation) {
			if operation.Operation == "snapshot_export_file" {
				return cloudDictionaryExportFile(r, d, call, operation.Operation)
			}
			return cloudDictionaryRestoreFile(r, d, call, operation.Operation)
		}
		if d.CloudDictionaryEngine != nil && cloudDictionarySnapshotOperation(operation.Operation) {
			return cloudDictionaryNative(r, d)
		}
		if cloudDictionarySnapshotQueueOperation(operation.Operation) && (d.SnapshotProcessor != nil && d.AcquireMaintenanceLease != nil || cloudDictionarySnapshotStateOperation(operation.Operation)) {
			return snapshots.call(r, d, call, operation.Operation)
		}
		if cloudDictionarySnapshotQueueOperation(operation.Operation) {
			return Err("snapshot_unavailable", nil)
		}
		if cloudDictionarySnapshotOperation(operation.Operation) {
			return cloudDictionaryNative(r, d)
		}
		if !cloudDictionaryActionValid(call.Action) {
			return Err("invalid_cloud_dictionary", nil)
		}
		if d.Network == nil {
			return Err(account.Unavailable.Code(), nil)
		}
		api, err := account.NewClient(d.Network)
		if err != nil {
			return Err(account.Unavailable.Code(), nil)
		}
		defer api.Close()
		signedIn, anonymous, _, err := newHostSessionPairWithAPI(r.Ctx, d, *call.SessionStore, api)
		if err != nil {
			return Err(accountCloudDictionaryCode(err), nil)
		}
		access, err := account.SharedAccessTokenIn(r.Ctx, signedIn, anonymous, nil, nil)
		if err != nil {
			return Err(accountCloudDictionaryCode(err), nil)
		}
		value, err := api.CloudDictionary(r.Ctx, call.Action, access.AccessToken)
		if err != nil {
			return Err(accountCloudDictionaryCode(err), nil)
		}
		return OK(json.RawMessage(value))
	}
	if call.Directory == nil {
		return Err("invalid_cloud_dictionary", nil)
	}
	if len(*call.Directory) > 16*1024 || !pathtrust.IsAbs(*call.Directory) {
		return Err("invalid_cloud_dictionary", nil)
	}
	if call.LegacyDirectory != nil && (len(*call.LegacyDirectory) > 16*1024 || !pathtrust.IsAbs(*call.LegacyDirectory)) {
		return Err("invalid_cloud_dictionary", nil)
	}
	if call.SnapshotDir != nil && (len(*call.SnapshotDir) > 16*1024 || !pathtrust.IsAbs(*call.SnapshotDir)) {
		return Err("invalid_cloud_dictionary", nil)
	}
	if fileExport {
		return cloudDictionaryExportFile(r, d, call, operation.Operation)
	}
	if fileRestore {
		return cloudDictionaryRestoreFile(r, d, call, operation.Operation)
	}
	if operation.Operation == "snapshot_export" && call.SnapshotDir != nil {
		return cloudDictionarySnapshotExport(r, d, call)
	}
	if operation.Operation == "snapshot_restore_preview" && call.SnapshotDir != nil {
		return cloudDictionarySnapshotRestorePreview(r, d, call)
	}
	if operation.Operation == "snapshot_restore" && call.SnapshotDir != nil {
		return cloudDictionarySnapshotRestore(r, d, call)
	}
	if cloudDictionaryNativeRestoreOperation(operation.Operation) {
		return Err("snapshot_unavailable", nil)
	}
	if cloudDictionarySnapshotStateOperation(operation.Operation) {
		return snapshots.call(r, d, call, operation.Operation)
	}
	if d.CloudDictionaryEngine != nil && cloudDictionarySnapshotOperation(operation.Operation) {
		return cloudDictionaryNative(r, d)
	}
	switch operation.Operation {
	case "snapshot_preview", "snapshot_enqueue", "snapshot_status", "snapshot_cancel":
		if d.SnapshotProcessor != nil && d.AcquireMaintenanceLease != nil || cloudDictionarySnapshotStateOperation(operation.Operation) {
			return snapshots.call(r, d, call, operation.Operation)
		}
		return Err("snapshot_unavailable", nil)
	}
	if !cloudDictionaryActionValid(call.Action) {
		if cloudDictionarySnapshotOperation(operation.Operation) {
			return cloudDictionaryNative(r, d)
		}
		return Err("invalid_cloud_dictionary", nil)
	}
	session, closeSession, err := call.openSession(r.Ctx, d)
	if err != nil {
		return Err(accountCloudDictionaryCode(err), nil)
	}
	defer closeSession()
	value, err := session.CloudDictionary(r.Ctx, call.Action)
	if err != nil {
		return Err(accountCloudDictionaryCode(err), nil)
	}
	if operation.Operation == "export" {
		if len(value) == 0 || bytes.Contains(value, []byte{0}) || !utf8.Valid(value) {
			return Err(account.Unavailable.Code(), nil)
		}
		var export struct {
			Kind string `json:"kind"`
		}
		if sjson.Unmarshal(call.Action, &export) != nil {
			return Err("invalid_cloud_dictionary", nil)
		}
		return OK(map[string]string{
			"text":     string(value),
			"filename": "dictionary-" + export.Kind + ".tsv",
		})
	}
	return OK(json.RawMessage(value))
}

func cloudDictionaryNativeRestoreOperation(operation string) bool {
	switch operation {
	case "snapshot_restore_native", "snapshot_restore_cancel", "snapshot_choose_restore":
		return true
	default:
		return false
	}
}

func cloudDictionarySnapshotStateOperation(operation string) bool {
	return operation == "snapshot_status" || operation == "snapshot_cancel"
}

func (call cloudDictionaryCall) openSession(ctx context.Context, d *Deps) (*account.Session, func() error, error) {
	if call.SessionStore != nil {
		if d.Network == nil {
			return nil, nil, account.Unavailable
		}
		api, err := account.NewClient(d.Network)
		if err != nil {
			return nil, nil, err
		}
		signedIn, _, _, err := newHostSessionPairWithAPI(ctx, d, *call.SessionStore, api)
		if err != nil {
			api.Close()
			return nil, nil, err
		}
		return signedIn, api.Close, nil
	}
	if call.LegacyDirectory != nil {
		account.AdoptLegacyAccountSession(*call.LegacyDirectory, *call.Directory)
	}
	if d.Network == nil {
		return nil, nil, account.Unavailable
	}
	api, err := account.NewClient(d.Network)
	if err != nil {
		return nil, nil, err
	}
	session := account.NewSession(api, account.NewFileSessionStorage(*call.Directory, account.NativeLayout))
	return session, api.Close, nil
}

func cloudDictionaryOptionsObject(raw json.RawMessage) bool {
	var value map[string]any
	return sjson.Unmarshal(raw, &value) == nil && value != nil
}

func cloudDictionarySnapshotOperation(operation string) bool {
	switch operation {
	case "snapshot_preview", "snapshot_export", "snapshot_restore_preview", "snapshot_restore", "snapshot_restore_native", "snapshot_restore_cancel", "snapshot_choose_restore", "snapshot_enqueue", "snapshot_status", "snapshot_cancel":
		return true
	default:
		return false
	}
}

func cloudDictionarySessionStoreFileOperation(operation string) bool {
	switch operation {
	case "snapshot_export_file", "snapshot_restore_preview_file", "snapshot_restore_file":
		return true
	default:
		return false
	}
}

func cloudDictionarySnapshotQueueOperation(operation string) bool {
	switch operation {
	case "snapshot_preview", "snapshot_enqueue", "snapshot_status", "snapshot_cancel":
		return true
	default:
		return false
	}
}

func cloudDictionaryNative(r *Request, d *Deps) []byte {
	if d.CloudDictionaryEngine != nil {
		answer, err := d.CloudDictionaryEngine.CloudDictionary(r.Params)
		if err != nil {
			return Err("account_unavailable", nil)
		}
		return answer
	}
	return Err("snapshot_unavailable", nil)
}

func cloudDictionaryActionValid(raw []byte) bool {
	var fields map[string]json.RawMessage
	if sjson.Unmarshal(raw, &fields) != nil || fields == nil {
		return false
	}
	var operation string
	if sjson.Unmarshal(fields["operation"], &operation) != nil {
		return false
	}
	allowed := map[string]bool{"operation": true}
	for _, name := range cloudDictionaryActionFields(operation) {
		allowed[name] = true
	}
	for name := range fields {
		if !allowed[name] {
			return false
		}
	}
	stringValue := func(name string, maximum int) (string, bool) {
		var value string
		if sjson.Unmarshal(fields[name], &value) != nil || !text.IsBoundedText(value, maximum) {
			return "", false
		}
		return value, true
	}
	numberValue := func(name string) (int64, bool) {
		var value int64
		if sjson.Unmarshal(fields[name], &value) != nil || value < 0 {
			return 0, false
		}
		return value, true
	}
	boolValue := func(name string) (bool, bool) {
		var value bool
		if sjson.Unmarshal(fields[name], &value) != nil {
			return false, false
		}
		return value, true
	}
	kind, kindOK := stringValue("kind", 16)
	validKind := kindOK && (kind == "pinyin" || kind == "wubi" || kind == "wubi98" || kind == "quick" || kind == "english")
	switch operation {
	case "list":
		_, searchOK := stringValue("search", 1024)
		offset, offsetOK := numberValue("offset")
		return validKind && searchOK && offsetOK && offset <= 1_000_000
	case "catalog":
		code, codeOK := stringValue("code", 256)
		scheme, schemeOK := stringValue("scheme", 64)
		profile, profileOK := stringValue("profile", 64)
		offset, offsetOK := numberValue("offset")
		return validKind && codeOK && schemeOK && profileOK && code != "" && scheme != "" && profile != "" && offsetOK && offset <= 1_000_000
	case "changes":
		_, afterOK := numberValue("after")
		limit, limitOK := numberValue("limit")
		return afterOK && limitOK && limit >= 1 && limit <= 100
	case "add":
		return validKind && cloudDictionaryValueValid(fields, kind)
	case "update":
		id, idOK := stringValue("id", 64)
		revision, revisionOK := numberValue("revision")
		return validKind && idOK && text.IsLowerHex(id, 64) && revisionOK && revision > 0 && cloudDictionaryValueValid(fields, kind)
	case "delete":
		id, idOK := stringValue("id", 64)
		revision, revisionOK := numberValue("revision")
		return validKind && idOK && text.IsLowerHex(id, 64) && revisionOK && revision > 0
	case "edit_catalog":
		code, codeOK := stringValue("code", 256)
		word, wordOK := stringValue("word", 1024)
		_, revisionOK := numberValue("revision")
		replacementOK := true
		if raw, ok := fields["replacement"]; ok {
			if string(raw) != "null" {
				var replacement map[string]json.RawMessage
				replacementOK = sjson.Unmarshal(raw, &replacement) == nil && replacement != nil && cloudDictionaryValueValid(replacement, kind)
			}
		}
		return validKind && codeOK && wordOK && code != "" && word != "" && revisionOK && replacementOK
	case "candidates", "remove_candidate", "rank":
		query, queryOK := stringValue("text", 256)
		queryKind, queryKindOK := stringValue("kind", 16)
		scheme, schemeOK := stringValue("scheme", 16)
		profile, profileOK := stringValue("profile", 32)
		limit, limitOK := numberValue("limit")
		valid := queryOK && query != "" && queryKindOK && schemeOK && profileOK && limitOK && limit >= 1 && limit <= 100 && (queryKind == "pinyin" || queryKind == "jianpin" || queryKind == "wubi" || queryKind == "wubi98" || queryKind == "quick" || queryKind == "english") && (scheme == "pinyin" || scheme == "shuangpin") && (profile == "xiaohe" || profile == "ziranma" || profile == "microsoft" || profile == "shoudao" || profile == "smart_abc")
		if operation == "rank" || operation == "remove_candidate" {
			valid = valid && candidateValueValid(fields, queryKind)
		}
		if operation == "remove_candidate" || operation == "rank" {
			valid = valid && queryKind != "quick"
		}
		if operation == "remove_candidate" {
			revision, revisionOK := numberValue("revision")
			valid = valid && revisionOK && revision >= 0
		}
		if operation == "rank" {
			revision, revisionOK := numberValue("revision")
			mode, modeOK := stringValue("mode", 16)
			linearStep, linearOK := numberValue("linear_step")
			triggerCount, triggerOK := numberValue("trigger_count")
			_, forceTopOK := boolValue("force_top")
			valid = valid && revisionOK && revision >= 0 && modeOK && (mode == "disabled" || mode == "pin" || mode == "halve" || mode == "linear" || mode == "promote") && linearOK && linearStep >= 1 && linearStep <= 100 && triggerOK && triggerCount >= 1 && triggerCount <= 10 && forceTopOK
		}
		return valid
	case "fixed_positions":
		_, valueOK := stringValue("context", 1024)
		offset, offsetOK := numberValue("offset")
		return valueOK && offsetOK && offset <= 1_000_000
	case "set_fixed_position":
		_, contextOK := stringValue("context", 1024)
		code, codeOK := stringValue("code", 256)
		word, wordOK := stringValue("word", 1024)
		_, revisionOK := numberValue("revision")
		positionOK := true
		if raw, ok := fields["position"]; ok && string(raw) != "null" {
			position, ok := numberValue("position")
			positionOK = ok && position >= 1 && position <= 5
		}
		return contextOK && codeOK && wordOK && code != "" && word != "" && revisionOK && positionOK
	case "import":
		format, formatOK := stringValue("format", 16)
		value, valueOK := cloudDictionaryImportText(fields["text"])
		return validKind && formatOK && valueOK && value != "" && (format == "standard" || format == "windows" || kind == "pinyin" && format == "hans")
	case "export":
		format, formatOK := stringValue("format", 16)
		return kindOK && formatOK && account.ValidCloudDictionaryExport(kind, format)
	default:
		return false
	}
}

func cloudDictionaryActionFields(operation string) []string {
	switch operation {
	case "list":
		return []string{"kind", "offset", "search"}
	case "catalog":
		return []string{"kind", "code", "offset", "scheme", "profile"}
	case "changes":
		return []string{"after", "limit"}
	case "add":
		return []string{"kind", "code", "word", "weight"}
	case "update":
		return []string{"kind", "id", "code", "word", "weight", "revision"}
	case "delete":
		return []string{"kind", "id", "revision"}
	case "edit_catalog":
		return []string{"kind", "code", "word", "revision", "replacement"}
	case "candidates":
		return []string{"text", "kind", "scheme", "profile", "limit"}
	case "rank":
		return []string{"text", "kind", "scheme", "profile", "limit", "code", "word", "revision", "mode", "linear_step", "trigger_count", "force_top"}
	case "remove_candidate":
		return []string{"text", "kind", "scheme", "profile", "limit", "code", "word", "revision"}
	case "fixed_positions":
		return []string{"context", "offset"}
	case "set_fixed_position":
		return []string{"context", "code", "word", "position", "revision"}
	case "import":
		return []string{"kind", "format", "text"}
	case "export":
		return []string{"kind", "format"}
	default:
		return nil
	}
}

func cloudDictionaryValueValid(fields map[string]json.RawMessage, kind string) bool {
	code, codeOK := cloudDictionaryString(fields, "code", 256)
	word, wordOK := cloudDictionaryString(fields, "word", 1024)
	var weight int64
	weightOK := sjson.Unmarshal(fields["weight"], &weight) == nil && weight >= 0
	if !codeOK || !wordOK || code == "" || word == "" || !weightOK || kind == "" {
		return false
	}
	maxCode := 256
	codeOK = true
	switch kind {
	case "pinyin":
		codeOK = pinyinCodeValid(code)
	case "wubi", "wubi98":
		maxCode = 4
		codeOK = text.IsASCIILowercase(code)
	case "quick":
		maxCode = 32
		codeOK = quickCodeValid(code) && text.IsBoundedUTF16(word, 199)
	case "english":
		maxCode = 64
		codeOK = englishCodeValid(code)
	default:
		return false
	}
	return codeOK && len(code) <= maxCode
}

func candidateValueValid(fields map[string]json.RawMessage, kind string) bool {
	code, codeOK := cloudDictionaryRawString(fields["code"])
	word, wordOK := cloudDictionaryRawString(fields["word"])
	if !codeOK || !wordOK || code == "" || word == "" || !text.IsBoundedText(code, 256) || !text.IsBoundedText(word, 1024) {
		return false
	}
	return kind != "quick" || text.IsBoundedUTF16(word, 199)
}

func cloudDictionaryImportText(raw json.RawMessage) (string, bool) {
	value, ok := cloudDictionaryRawString(raw)
	return value, ok && text.IsBoundedTextWithOptions(value, 64*1024, true) && !text.HasDisallowedControlWithOptions(value, true)
}

func cloudDictionaryRawString(raw json.RawMessage) (string, bool) {
	var value string
	return value, sjson.Unmarshal(raw, &value) == nil
}

func pinyinCodeValid(value string) bool {
	if value == "" {
		return false
	}
	for i := 0; i < len(value); i++ {
		if !(value[i] >= 'a' && value[i] <= 'z' || value[i] == '\'' || value[i] == ' ') {
			return false
		}
	}
	return true
}

func quickCodeValid(value string) bool {
	if value == "" {
		return false
	}
	for i := 0; i < len(value); i++ {
		if !((value[i] >= 'a' && value[i] <= 'z') || value[i] >= '0' && value[i] <= '9') {
			return false
		}
	}
	return true
}

func englishCodeValid(value string) bool {
	if value == "" {
		return false
	}
	for i := 0; i < len(value); i++ {
		if !((value[i] >= 'a' && value[i] <= 'z') || (value[i] >= 'A' && value[i] <= 'Z') || value[i] == '-' || value[i] == '\'') {
			return false
		}
	}
	return true
}

func cloudDictionaryString(fields map[string]json.RawMessage, name string, maximum int) (string, bool) {
	var value string
	if sjson.Unmarshal(fields[name], &value) != nil {
		return "", false
	}
	return value, text.IsBoundedText(value, maximum)
}

func accountCloudDictionaryCode(err error) string {
	var failure account.Failure
	if errors.As(err, &failure) {
		return failure.Code()
	}
	var classified account.Error
	if errors.As(err, &classified) {
		return classified.Code()
	}
	return account.Unavailable.Code()
}
