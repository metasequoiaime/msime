package markdown

import "testing"

func TestRenderMatchesNoticeFixtures(t *testing.T) {
	got := Render("# 标题\n\n**粗体** 和 *斜体*\n\n- 一\n- 二")
	want := "<h1>标题</h1>\n<p><strong>粗体</strong> 和 <em>斜体</em></p>\n<ul>\n<li>一</li>\n<li>二</li>\n</ul>\n"
	if got != want {
		t.Fatalf("rendered markdown = %q, want %q", got, want)
	}
}

func TestRenderSanitizesLinksImagesAndHTML(t *testing.T) {
	tests := []struct {
		input, want string
	}{
		{"<script>alert(1)</script>", "<p>&lt;script&gt;alert(1)&lt;/script&gt;</p>\n"},
		{"[下载](https://msime.app/download)", "<p><a href=\"https://msime.app/download\">下载</a></p>\n"},
		{"[写信](mailto:support@msime.app)", "<p><a href=\"mailto:support@msime.app\">写信</a></p>\n"},
		{"[点我](javascript:alert(1))", "<p>点我</p>\n"},
		{"![截图](https://msime.app/a.png)", "<p><a href=\"https://msime.app/a.png\">截图</a></p>\n"},
		{"![截图](javascript:x)", "<p>截图</p>\n"},
	}
	for _, test := range tests {
		if got := Render(test.input); got != test.want {
			t.Errorf("Render(%q) = %q, want %q", test.input, got, test.want)
		}
	}
}
