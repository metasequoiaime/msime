package engine

import (
	"time"

	"github.com/go-json-experiment/json/jsontext"
	msimeengine "msime/engine-go"
)

// UserDictionaryEntry 是引擎返回的一条用户词库记录，供语音热词等共享业务读取。
type UserDictionaryEntry struct {
	Kind   string
	Key    string
	Value  string
	Weight int64
}

// UserDictionaryValidate 调用引擎规范化一条新增个人词条。
func (engine *Engine) UserDictionaryValidate(entry UserDictionaryEntry) (UserDictionaryEntry, error) {
	normalized, err := engine.library.UserDictValidate(msimeengine.Entry{
		Kind: entry.Kind, Key: entry.Key, Value: entry.Value, Weight: entry.Weight,
	})
	if err != nil {
		return UserDictionaryEntry{}, err
	}
	return UserDictionaryEntry{Kind: normalized.Kind, Key: normalized.Key, Value: normalized.Value, Weight: normalized.Weight}, nil
}

// DictionaryStateRevision 返回引擎计算的本机词库日志修订号。
func (engine *Engine) DictionaryStateRevision(resources, userData, cache, dictionaries string) (string, error) {
	return engine.library.DictionaryStateRevision(msimeengine.Paths{
		Resources: resources, UserData: userData, Cache: cache, Dictionaries: dictionaries,
	})
}

// DictionaryLearningCount 返回本机学习记录和输入习惯条数。
func (engine *Engine) DictionaryLearningCount(resources, userData, cache, dictionaries string) (uint64, *uint64, error) {
	return engine.library.DictionaryLearningCount(msimeengine.Paths{
		Resources: resources, UserData: userData, Cache: cache, Dictionaries: dictionaries,
	})
}

// DictionaryLearningHabits 读取 Engine 的输入习惯 JSON 行。
func (engine *Engine) DictionaryLearningHabits(resources, userData, cache, dictionaries string, stream func([]byte) bool) (uint64, error) {
	return engine.library.DictionaryLearningHabits(msimeengine.Paths{
		Resources: resources, UserData: userData, Cache: cache, Dictionaries: dictionaries,
	}, stream)
}

// DictionaryStateStream 读取 Engine 的词库学习状态 JSON 行。
func (engine *Engine) DictionaryStateStream(resources, userData, cache, dictionaries string, stream func([]byte) bool) error {
	return engine.library.DictionaryStateStream(msimeengine.Paths{
		Resources: resources, UserData: userData, Cache: cache, Dictionaries: dictionaries,
	}, stream)
}

// DictionaryStateMerge 合并 Engine 的词库学习状态。
func (engine *Engine) DictionaryStateMerge(resources, userData, cache, dictionaries string, mainDictionary bool, maximumRecords uint32, stream func([]byte) int64) (string, error) {
	return engine.library.DictionaryStateMerge(msimeengine.Paths{Resources: resources, UserData: userData, Cache: cache, Dictionaries: dictionaries}, mainDictionary, maximumRecords, msimeengine.SnapshotRecordStream(stream))
}

func (engine *Engine) DictionaryHabitsMerge(resources, userData, cache, dictionaries string, maximumRecords uint32, stream func([]byte) int64) (string, error) {
	return engine.library.DictionaryHabitsMerge(msimeengine.Paths{Resources: resources, UserData: userData, Cache: cache, Dictionaries: dictionaries}, maximumRecords, msimeengine.SnapshotRecordStream(stream))
}

// UserDictionaryList 分页读取用户词库。词库排序、租约和文件格式仍由 Rust 引擎持有。
func (engine *Engine) UserDictionaryList(resources, userData, cache, dictionaries string, offset, limit uint32) ([]UserDictionaryEntry, bool, error) {
	page, err := engine.library.UserDictList(msimeengine.Paths{
		Resources: resources, UserData: userData, Cache: cache, Dictionaries: dictionaries,
	}, offset, limit, 0)
	if err != nil {
		return nil, false, err
	}
	entries := make([]UserDictionaryEntry, len(page.Entries))
	for i, entry := range page.Entries {
		entries[i] = UserDictionaryEntry{Kind: entry.Kind, Key: entry.Key, Value: entry.Value, Weight: entry.Weight}
	}
	return entries, page.HasMore, nil
}

// UserDictionaryEdit 修改 Engine 持有的个人词库。
func (engine *Engine) UserDictionaryEdit(resources, userData, cache, dictionaries string, previous, replacement *UserDictionaryEntry, requestID string) error {
	toEntry := func(entry *UserDictionaryEntry) *msimeengine.Entry {
		if entry == nil {
			return nil
		}
		return &msimeengine.Entry{Kind: entry.Kind, Key: entry.Key, Value: entry.Value, Weight: entry.Weight}
	}
	return engine.library.UserDictEdit(msimeengine.Paths{Resources: resources, UserData: userData, Cache: cache, Dictionaries: dictionaries}, msimeengine.UserDictEdit{Previous: toEntry(previous), Replacement: toEntry(replacement), RequestID: requestID})
}

// UserDictionaryReset 清空 Engine 的学习与个人词库状态。
func (engine *Engine) UserDictionaryReset(resources, userData, cache, dictionaries string) error {
	return engine.library.ResetLearning(msimeengine.Paths{Resources: resources, UserData: userData, Cache: cache, Dictionaries: dictionaries})
}

// EngineShuangpinCustom 复用绑定的双拼表类型，不另行定义或转换方案格式。
type EngineShuangpinCustom = msimeengine.ShuangpinCustom

// BuiltinShuangpinTable 返回内置方案的原始 JSON；custom 返回 null，错误保留绑定的状态和消息。
func (engine *Engine) BuiltinShuangpinTable(name string) (jsontext.Value, error) {
	value, err := engine.library.BuiltinShuangpinTable(name)
	return jsontext.Value(value), err
}

// CheckShuangpinCustomProfile 返回 Rust 判定的第一个结构化问题，可用的方案返回 null。
func (engine *Engine) CheckShuangpinCustomProfile(profile EngineShuangpinCustom) (jsontext.Value, error) {
	value, err := engine.library.CheckShuangpinCustomProfile(profile)
	return jsontext.Value(value), err
}

// EngineLease 独占持有词库维护租约。调用方必须 Close；没有自动释放的 finalizer。
type EngineLease struct {
	lease *msimeengine.Lease
}

// AcquireMaintenanceLease 通过 Rust 取得两个绝对目录的独占词库租约。timeout 为零时只试一次，正值等待至多该时长；等待占用调用 goroutine，界面调用方须在后台执行。目录和锁文件的操作全部由引擎完成。
func (engine *Engine) AcquireMaintenanceLease(userData, dictionaries string, timeout time.Duration) (*EngineLease, error) {
	lease, err := engine.library.AcquireLease(msimeengine.Paths{UserData: userData, Dictionaries: dictionaries}, msimeengine.LeaseMaintenance, timeout)
	if err != nil {
		return nil, err
	}
	return &EngineLease{lease: lease}, nil
}

// Close 归还租约并保留锁文件；底层绑定保证重复或并发 Close 只释放一次原生句柄。
func (lease *EngineLease) Close() error { return lease.lease.Release() }
