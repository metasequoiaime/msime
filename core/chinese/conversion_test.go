package chinese

import "testing"

func TestSimplifiedToTraditionalMatchesOpenCCCases(t *testing.T) {
	for _, test := range []struct{ input, want string }{
		{"头发", "頭髮"}, {"发展", "發展"}, {"干面", "乾麪"}, {"皇后", "皇后"}, {"后天", "後天"}, {"里面", "裏面"}, {"蓬松", "蓬鬆"}, {"余下", "餘下"}, {"答复", "答覆"}, {"凭借", "憑藉"}, {"汉语输入法", "漢語輸入法"}, {"abc", "abc"},
	} {
		if got := SimplifiedToTraditional(test.input); got != test.want {
			t.Errorf("%q = %q, want %q", test.input, got, test.want)
		}
	}
}

func TestTraditionalVariants(t *testing.T) {
	if got := ConvertToTraditional("软件鼠标", 1); got != "軟件鼠標" {
		t.Fatalf("s2tw = %q", got)
	}
	if got := ConvertToTraditional("软件鼠标", 2); got != "軟體滑鼠" {
		t.Fatalf("s2twp = %q", got)
	}
	if got := ConvertToTraditional("汉字", 99); got != "" {
		t.Fatalf("invalid variant = %q", got)
	}
}

func TestIdeographicDescriptionSequenceIsKeptTogether(t *testing.T) {
	input := "⿰女尔"
	if got := SimplifiedToTraditional(input); got != input {
		t.Fatalf("got %q", got)
	}
}
