package engine

import (
	"errors"
	"sync"

	"msime/core/base/serde"
	"msime/core/base/sjson"
	"msime/core/dictionary/query"
	msimeengine "msime/engine-go"
)

type dictionaryReader struct {
	mu      sync.Mutex
	library *msimeengine.Library
	lease   *msimeengine.Lease
	paths   msimeengine.DictionaryReadPaths
	closed  bool
}

// OpenDictionaryReader 把共享租约交给一个 Go 请求，跨页扫描结束后由调用方关闭。
func (engine *Engine) OpenDictionaryReader(paths query.Paths) (query.Reader, error) {
	lease, err := engine.library.AcquireLease(msimeengine.Paths{UserData: paths.UserData, Dictionaries: paths.Dictionaries}, msimeengine.LeaseSession, 0)
	if err != nil {
		if errors.Is(err, msimeengine.StatusBusy) {
			return nil, query.ErrBusy
		}
		return nil, query.ErrAccess
	}
	return &dictionaryReader{library: engine.library, lease: lease, paths: msimeengine.DictionaryReadPaths{
		DictionaryRequestPaths: msimeengine.DictionaryRequestPaths{Resources: paths.Resources, UserData: paths.UserData, Cache: paths.Cache, Dictionaries: paths.Dictionaries, EnabledSchemes: paths.EnabledSchemes},
		JapaneseDictionary:     paths.Japanese, CantoneseDictionary: paths.Cantonese, ZhuyinDictionary: paths.Zhuyin, StrokeDictionary: paths.Stroke, WubiDictionary: paths.Wubi,
	}}, nil
}

func (reader *dictionaryReader) Close() error {
	reader.mu.Lock()
	defer reader.mu.Unlock()
	if reader.closed {
		return nil
	}
	if err := reader.lease.Release(); err != nil {
		return query.ErrAccess
	}
	reader.closed = true
	return nil
}

func (reader *dictionaryReader) Read(request query.ReadRequest) (query.RawPage, error) {
	reader.mu.Lock()
	defer reader.mu.Unlock()
	if reader.closed {
		return query.RawPage{}, query.ErrRead
	}
	if request.Operation == "export_all" {
		raw, err := reader.library.DictionaryExportRead(reader.paths, request.IncludeLearned, request.Offset, request.Limit)
		if err != nil {
			return query.RawPage{}, query.ErrRead
		}
		return decodeDictionaryReadPage(raw, request.Limit, request.Operation)
	}
	value := map[string]any{"operation": request.Operation, "offset": request.Offset, "limit": request.Limit}
	if request.Kind != "" {
		value["kind"] = request.Kind
	}
	if request.Operation == "table" || request.Operation == "resource" {
		value["query"] = request.Query
	}
	encoded, err := sjson.Marshal(value)
	if err != nil {
		return query.RawPage{}, query.ErrRead
	}
	raw, err := reader.library.DictionaryRead(reader.paths, encoded)
	if err != nil {
		return query.RawPage{}, query.ErrRead
	}
	return decodeDictionaryReadPage(raw, request.Limit, request.Operation)
}

func decodeDictionaryReadPage(raw []byte, limit uint64, operation string) (query.RawPage, error) {
	var page struct {
		_       serde.Serde `serde:"Page,deny_unknown_fields"`
		Entries []struct {
			_            serde.Serde `serde:"Row,deny_unknown_fields"`
			Kind         string      `serde:"kind"`
			Key          string      `serde:"key"`
			Value        string      `serde:"value"`
			Weight       int64       `serde:"weight"`
			UserInserted *bool       `serde:"user_inserted"`
		} `serde:"entries"`
		HasMore   bool `serde:"has_more"`
		Available bool `serde:"available"`
	}
	if serde.Parse(raw, &page) != nil || uint64(len(page.Entries)) > limit {
		return query.RawPage{}, query.ErrRead
	}
	result := query.RawPage{Entries: make([]query.RawEntry, 0, len(page.Entries)), HasMore: page.HasMore, Available: page.Available}
	for _, entry := range page.Entries {
		if entry.UserInserted == nil && operation != "export" && operation != "export_all" {
			return query.RawPage{}, query.ErrRead
		}
		inserted := entry.UserInserted != nil && *entry.UserInserted
		result.Entries = append(result.Entries, query.RawEntry{Kind: entry.Kind, Key: entry.Key, Value: entry.Value, Weight: entry.Weight, UserInserted: inserted})
	}
	return result, nil
}
