// SPDX-License-Identifier: GPL-3.0-only

package quickphrase

import "testing"

func TestExpandQuickPhrase(t *testing.T) {
	cases := []struct {
		input, text, suffix string
		cursor              *int
	}{
		{input: "title:\"\"", text: "title:\"\""},
		{input: "title:\"${cursor}\"", text: "title:\"\"", suffix: "\""},
		{input: "${cursor}开头", text: "开头", suffix: "开头"},
		{input: "末尾${cursor}", text: "末尾", suffix: ""},
		{input: "${cursor}", text: "", suffix: ""},
		{input: "$${cursor}", text: "${cursor}"},
		{input: "$${cursor}${cursor}尾", text: "${cursor}尾", suffix: "尾"},
		{input: "${cursor}a${cursor}", text: "a${cursor}", suffix: "a${cursor}"},
		{input: "${cursor}$${cursor}", text: "${cursor}", suffix: "${cursor}"},
		{input: "${date} ${unknown}", text: "${date} ${unknown}"},
		{input: "中文${cursor}𠀀👩‍💻e\u0301", text: "中文𠀀👩‍💻e\u0301", suffix: "𠀀👩‍💻e\u0301"},
	}
	for _, test := range cases {
		got := Expand(test.input)
		if got.Text != test.text {
			t.Errorf("Expand(%q).Text = %q, want %q", test.input, got.Text, test.text)
		}
		if test.suffix == "" && test.input != "末尾${cursor}" && test.input != "${cursor}" {
			if got.CursorByte != nil {
				t.Errorf("Expand(%q).CursorByte = %v, want nil", test.input, *got.CursorByte)
			}
			continue
		}
		if got.CursorByte == nil || got.Text[*got.CursorByte:] != test.suffix {
			t.Errorf("Expand(%q).CursorByte = %v, suffix %q", test.input, got.CursorByte, test.suffix)
		}
	}
}
