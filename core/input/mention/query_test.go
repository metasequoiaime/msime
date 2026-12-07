// SPDX-License-Identifier: GPL-3.0-only

package mention

import "testing"

func TestUsableTableAndQuery(t *testing.T) {
	entries := UsableTable([]Entry{
		{Text: "张三", Key: "zhang'san"},
		{Text: "张三", Key: "zs"},
		{Text: "深圳市", Key: "shen'zhen'shi"},
		{Text: "无效", Key: "bad;key"},
	})
	rows := Query("zs", entries)
	if len(rows) != 1 || rows[0].Text != "张三" || rows[0].Code != "zhang'san" || rows[0].Source != SourceGenerated {
		t.Fatalf("rows = %#v", rows)
	}
	rows = Query("shenzhen", entries)
	if len(rows) != 1 || rows[0].Text != "深圳市" {
		t.Fatalf("full rows = %#v", rows)
	}
}

func TestQueryKeepsExactRowsBeforePrefixRows(t *testing.T) {
	entries := UsableTable([]Entry{{Text: "张三", Key: "zs"}, {Text: "赵四", Key: "z"}, {Text: "周五", Key: "zw"}})
	rows := Query("zs", entries)
	if len(rows) != 1 || rows[0].Text != "张三" {
		t.Fatalf("rows = %#v", rows)
	}
	if len(Query("", entries)) != len(entries) {
		t.Fatalf("empty code rows = %#v", Query("", entries))
	}
}
