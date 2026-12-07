// SPDX-License-Identifier: MPL-2.0

package msimeengine

import (
	"encoding/json"
	"runtime"
)

type e2eFunctions struct {
	drive    func(*byte, uintptr, **byte) int32
	keystore func(*byte, uintptr, **byte) int32
}

var e2eGroup = registerGroup(&group{name: "e2e", minor: 3, table: func() (any, []groupSymbol) {
	table := new(e2eFunctions)
	return table, []groupSymbol{
		{"msime_engine_e2e_drive", &table.drive},
		{"msime_engine_e2e_keystore", &table.keystore},
	}
}})

func (l *Library) e2eJSON(request []byte, inspect bool) (json.RawMessage, error) {
	name := "msime_engine_e2e_drive"
	if inspect {
		name = "msime_engine_e2e_keystore"
	}
	table, err := groupTable[*e2eFunctions](l, e2eGroup, name)
	if err != nil {
		return nil, err
	}
	function := table.drive
	if inspect {
		function = table.keystore
	}
	payload := string(request)
	var out *byte
	err = l.call(name, func() int32 { return function(stringData(payload), uintptr(len(payload)), &out) })
	runtime.KeepAlive(payload)
	if err != nil {
		return nil, err
	}
	return json.RawMessage(l.takeString(out)), nil
}

// E2EDrive 执行共享驱动的一步；输出含私钥状态，只能留在受信内存中，不可记录或发往远端。
func (l *Library) E2EDrive(request []byte) (json.RawMessage, error) {
	return l.e2eJSON(request, false)
}

// E2EHasIdentity 由共享 Go 实现校验不透明密钥串，不需要加载 Engine 动态库。
func (l *Library) E2EHasIdentity(domain, value string) (bool, error) {
	return E2EHasIdentity(domain, value)
}

// E2EOtherIdentity 由共享 Go 实现返回不能被 value 覆盖的存储身份。
func (l *Library) E2EOtherIdentity(domain string, stored *string, value string) (*string, error) {
	return E2EOtherIdentity(domain, stored, value)
}
