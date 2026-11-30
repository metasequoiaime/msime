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

// E2EHasIdentity 由 Rust 验证不透明密钥串，不在 Go 中解析设备私钥或协议格式。
func (l *Library) E2EHasIdentity(domain, value string) (bool, error) {
	request, err := json.Marshal(struct {
		Op     string `json:"op"`
		Domain string `json:"domain"`
		Value  string `json:"value"`
	}{"valid", domain, value})
	if err != nil {
		return false, err
	}
	result, err := l.e2eJSON(request, true)
	if err != nil {
		return false, err
	}
	var valid bool
	err = json.Unmarshal(result, &valid)
	return valid, err
}

// E2EOtherIdentity 返回不能被 value 覆盖的存储身份；nil 表示允许保存。
func (l *Library) E2EOtherIdentity(domain string, stored *string, value string) (*string, error) {
	request, err := json.Marshal(struct {
		Op     string  `json:"op"`
		Domain string  `json:"domain"`
		Value  string  `json:"value"`
		Stored *string `json:"stored"`
	}{"other_identity", domain, value, stored})
	if err != nil {
		return nil, err
	}
	result, err := l.e2eJSON(request, true)
	if err != nil {
		return nil, err
	}
	var conflict *string
	err = json.Unmarshal(result, &conflict)
	return conflict, err
}
