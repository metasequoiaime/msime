// SPDX-License-Identifier: MPL-2.0

package msimeengine

import (
	"encoding/json"
	"runtime"
	"sync"
	"time"
)

type hostSupportFunctions struct {
	shuangpinTables func(*byte, uintptr, **byte) int32
	leaseAcquire    func(*byte, uintptr, uint32, uint32, *uintptr) int32
	leaseRelease    func(uintptr) int32
}

var hostSupportGroup = registerGroup(&group{
	name:  "host_support",
	minor: 2,
	table: func() (any, []groupSymbol) {
		table := new(hostSupportFunctions)
		return table, []groupSymbol{
			{"msime_engine_shuangpin_tables", &table.shuangpinTables},
			{"msime_engine_lease_acquire", &table.leaseAcquire},
			{"msime_engine_lease_release", &table.leaseRelease},
		}
	},
})

func (l *Library) hostSupportJSON(request any) (json.RawMessage, error) {
	table, err := groupTable[*hostSupportFunctions](l, hostSupportGroup, "msime_engine_shuangpin_tables")
	if err != nil {
		return nil, err
	}
	encoded, err := json.Marshal(request)
	if err != nil {
		return nil, err
	}
	payload := string(encoded)
	var out *byte
	err = l.call("msime_engine_shuangpin_tables", func() int32 {
		return table.shuangpinTables(stringData(payload), uintptr(len(payload)), &out)
	})
	runtime.KeepAlive(payload)
	if err != nil {
		return nil, err
	}
	return json.RawMessage(l.takeString(out)), nil
}

// BuiltinShuangpinTable 返回引擎内置表的原始 JSON；name 为 custom 时返回 JSON null。
func (l *Library) BuiltinShuangpinTable(name string) (json.RawMessage, error) {
	return l.hostSupportJSON(struct {
		Op   string `json:"op"`
		Name string `json:"name"`
	}{Op: "builtin_table", Name: name})
}

// CheckShuangpinCustomProfile 返回第一个结构化问题的原始 JSON，可用时为 JSON null。nil map 与 Rust 的空 BTreeMap 对应，不改调用方的表。
func (l *Library) CheckShuangpinCustomProfile(profile ShuangpinCustom) (json.RawMessage, error) {
	if profile.Initials == nil {
		profile.Initials = map[string]string{}
	}
	if profile.Finals == nil {
		profile.Finals = map[string]string{}
	}
	if profile.ZeroInitials == nil {
		profile.ZeroInitials = map[string]string{}
	}
	return l.hostSupportJSON(struct {
		Op      string          `json:"op"`
		Profile ShuangpinCustom `json:"profile"`
	}{Op: "custom_check", Profile: profile})
}

// LeaseMode 是引擎词库访问锁的模式；会话共享，维护独占。
type LeaseMode uint32

const (
	LeaseSession LeaseMode = iota
	LeaseSessionReadOnly
	LeaseMaintenance
)

// Lease 独占持有一份进程级租约，不绑定创建线程、不创建 worker，可从任意 goroutine 释放。Release 与其它 Release 串行，避免重复释放 C 句柄。
type Lease struct {
	lib    *Library
	mu     sync.Mutex
	handle uintptr
}

// AcquireLease 在 paths.UserData 和 paths.Dictionaries 上通过引擎取租约，忽略 Paths 的另外两项。timeout 为 0 只试一次；正的小数毫秒向上取整，负数或超过 uint32 毫秒范围返回 InvalidArgument。等待占用当前 goroutine，界面调用方须放在后台任务。
func (l *Library) AcquireLease(paths Paths, mode LeaseMode, timeout time.Duration) (*Lease, error) {
	table, err := groupTable[*hostSupportFunctions](l, hostSupportGroup, "msime_engine_lease_acquire")
	if err != nil {
		return nil, err
	}
	milliseconds := timeout / time.Millisecond
	if timeout%time.Millisecond != 0 {
		milliseconds++
	}
	if timeout < 0 || milliseconds > time.Duration(^uint32(0)) {
		return nil, &Error{Function: "msime_engine_lease_acquire", Status: StatusInvalidArgument, Message: "lease timeout is outside the uint32 millisecond range"}
	}
	encoded, err := json.Marshal(struct {
		UserData     string `json:"user_data"`
		Dictionaries string `json:"dictionaries"`
	}{UserData: paths.UserData, Dictionaries: paths.Dictionaries})
	if err != nil {
		return nil, err
	}
	payload := string(encoded)
	var handle uintptr
	err = l.call("msime_engine_lease_acquire", func() int32 {
		return table.leaseAcquire(stringData(payload), uintptr(len(payload)), uint32(mode), uint32(milliseconds), &handle)
	})
	runtime.KeepAlive(payload)
	if err != nil {
		return nil, err
	}
	return &Lease{lib: l, handle: handle}, nil
}

// Release 归还词库访问租约，锁文件保留；重复释放是空操作。
func (lease *Lease) Release() error {
	lease.mu.Lock()
	defer lease.mu.Unlock()
	if lease.handle == 0 {
		return nil
	}
	table, err := groupTable[*hostSupportFunctions](lease.lib, hostSupportGroup, "msime_engine_lease_release")
	if err != nil {
		return err
	}
	err = lease.lib.call("msime_engine_lease_release", func() int32 { return table.leaseRelease(lease.handle) })
	if err != nil {
		return err
	}
	lease.handle = 0
	return nil
}
