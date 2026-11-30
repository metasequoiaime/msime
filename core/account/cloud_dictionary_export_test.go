package account

import (
	"bytes"
	"io"
	"strings"
	"testing"
)

func TestCopyCloudDictionaryExport(t *testing.T) {
	for _, test := range []struct {
		name string
		body string
		max  int64
		ok   bool
	}{
		{"文字跨块", strings.Repeat("a", 65535) + "测试\n", 65542, true},
		{"恰好达到上限", "词\n", 4, true},
		{"空正文", "", 16, false},
		{"超过上限", "测试\n", 6, false},
		{"正文含 NUL", "测试\x00\n", 16, false},
		{"尾部字符不完整", "测试\xe4\xbd", 16, false},
		{"非法 UTF-8", "测试\xff\n", 16, false},
	} {
		t.Run(test.name, func(t *testing.T) {
			var output bytes.Buffer
			n, err := copyCloudDictionaryExport(&output, strings.NewReader(test.body), test.max)
			if (err == nil) != test.ok {
				t.Fatalf("expected ok=%t, got %v", test.ok, err)
			}
			if test.ok && (n != int64(len(test.body)) || output.String() != test.body) {
				t.Fatalf("export changed the body: %d bytes, expected %d", n, len(test.body))
			}
		})
	}
	t.Run("传输提前断开", func(t *testing.T) {
		reader, writer := io.Pipe()
		go func() {
			_, _ = io.WriteString(writer, "synthetic")
			_ = writer.CloseWithError(io.ErrUnexpectedEOF)
		}()
		defer reader.Close()
		if _, err := copyCloudDictionaryExport(io.Discard, reader, 100); err == nil {
			t.Fatal("accepted a truncated response")
		}
	})
}
