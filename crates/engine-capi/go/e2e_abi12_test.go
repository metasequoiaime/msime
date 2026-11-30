// SPDX-License-Identifier: MPL-2.0

//go:build msime_engine_lib && msime_engine_abi12 && !msime_engine_static && !ios

package msimeengine

import (
	"encoding/json"
	"errors"
	"testing"
)

func TestE2EOpensFrozenABI12WithoutNewSymbols(t *testing.T) {
	library := testLibrary(t)
	if library.ABIVersion() != 1<<16|2 {
		t.Fatal("compatibility test requires the frozen ABI 1.2 library")
	}
	data, err := library.BuiltinShuangpinTable("xiaohe")
	if err != nil {
		t.Fatal("existing ABI 1.2 group no longer works", err)
	}
	var table ShuangpinCustom
	if err := json.Unmarshal(data, &table); err != nil || len(table.Finals) != 33 {
		t.Fatal("existing ABI 1.2 table changed", err)
	}
	if _, err := library.E2EDrive([]byte(`{}`)); !errors.Is(err, StatusUnsupported) {
		t.Fatal("ABI 1.2 did not reject the new E2E group", err)
	}
}
