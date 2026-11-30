// SPDX-License-Identifier: MPL-2.0

package msimeengine

import "encoding/json"

type buildInfoFunctions struct {
	info func(**byte) int32
}

var buildInfoGroup = registerGroup(&group{name: "build_info", minor: 16, table: func() (any, []groupSymbol) {
	table := new(buildInfoFunctions)
	return table, []groupSymbol{{"msime_engine_build_info", &table.info}}
}})

// BuildInfo 是 Engine 编译期特征，不反映进程脚本启停开关。
type BuildInfo struct {
	DebugAssertions bool `json:"debug_assertions"`
	Scripts         bool `json:"scripts"`
}

func (library *Library) BuildInfo() (BuildInfo, error) {
	table, err := groupTable[*buildInfoFunctions](library, buildInfoGroup, "msime_engine_build_info")
	if err != nil {
		return BuildInfo{}, err
	}
	var out *byte
	if err := library.call("msime_engine_build_info", func() int32 { return table.info(&out) }); err != nil {
		return BuildInfo{}, err
	}
	var info BuildInfo
	err = json.Unmarshal([]byte(library.takeString(out)), &info)
	return info, err
}
