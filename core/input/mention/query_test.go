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

func TestQueryWithPlacesAddsBuiltInPlacesAfterUserRows(t *testing.T) {
	for _, test := range []struct {
		code string
		want string
	}{
		{code: "chongqing", want: "重庆市"},
		{code: "cqs", want: "重庆市"},
		{code: "luanshi", want: "六安市"},
	} {
		rows := QueryWithPlaces(test.code, nil, true)
		if len(rows) == 0 || rows[0].Text != test.want {
			t.Fatalf("%s rows = %#v", test.code, rows)
		}
	}
	rows := QueryWithPlaces("bj", []Entry{{Text: "张三", Key: "zhang'san"}}, true)
	if len(rows) == 0 {
		t.Fatal("地名查询没有结果")
	}
	if rows[0].Text != "北京市" || rows[0].Code != "bei'jing'shi" || rows[0].Annotation != "" {
		t.Fatalf("rows = %#v", rows)
	}
	rows = QueryWithPlaces("bei", []Entry{{Text: "北京市", Key: "bei'jing'shi"}}, true)
	occurrences := 0
	for _, row := range rows {
		if row.Text == "北京市" {
			occurrences++
		}
	}
	if occurrences != 1 {
		t.Fatalf("已在用户名单中的地名重复出现: %#v", rows)
	}
}

func TestQueryWithPlacesAnnotatesChildDivision(t *testing.T) {
	rows := QueryWithPlaces("shenzhen", nil, true)
	if len(rows) == 0 || rows[0].Text != "深圳市" || rows[0].Annotation != "广东省" {
		t.Fatalf("rows = %#v", rows)
	}
}

func TestQueryWithPlacesKeepsUserRowsFirstAndCapsResults(t *testing.T) {
	entries := make([]Entry, 0, ResultLimit)
	for index := 0; index < ResultLimit; index++ {
		entries = append(entries, Entry{Text: "张" + string(rune('甲'+index)), Key: "zhang"})
	}
	rows := QueryWithPlaces("zh", UsableTable(entries), true)
	if len(rows) != ResultLimit || rows[0].Text != "张甲" {
		t.Fatalf("rows = %#v", rows)
	}
	for _, row := range rows {
		if len([]rune(row.Text)) != 2 || []rune(row.Text)[0] != '张' {
			t.Fatalf("non-user row = %#v", row)
		}
	}
}
