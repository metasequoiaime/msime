package account

import (
	"context"
	"net/http"
	"strings"
	"testing"

	"msime/core/base/serde"
)

func TestClipboardDeviceNameKeepsOriginalFallbackOrder(t *testing.T) {
	for _, row := range []struct {
		platform, first, second, expected string
		firstReadable                     bool
		reads                             int
	}{
		{"linux", " kernel-name\n", "file-name", "kernel-name", true, 1},
		{"linux", "", "file-name", "file-name", false, 2},
		{"linux", "localhost", "file-name", "Linux", true, 1},
		{"linux", "localhost.example", "file-name", "Linux", true, 1},
		{"linux", "", "file-name", "Linux", true, 1},
		{"linux", "inner\ncontrol", "file-name", "Linux", true, 1},
		{"linux", strings.Repeat("合", 64), "file-name", strings.Repeat("合", 64), true, 1},
		{"linux", strings.Repeat("合", 65), "file-name", "Linux", true, 1},
		{"linux", "LOCALHOST", "file-name", "LOCALHOST", true, 1},
		{"darwin", "ignored", "ignored", "Mac", true, 0},
		{"ios", "ignored", "ignored", "iOS", true, 0},
		{"android", "ignored", "ignored", "Android", true, 0},
		{"unknown", "ignored", "ignored", "水杉输入法", true, 0},
	} {
		reads := 0
		actual := clipboardDeviceName(row.platform, func(string) (string, bool) { t.Fatal("unexpected environment read"); return "", false }, func(path string) (string, bool) {
			reads++
			if reads == 1 {
				if path != "/proc/sys/kernel/hostname" {
					t.Fatal("wrong hostname source")
				}
				return row.first, row.firstReadable
			}
			if path != "/etc/hostname" {
				t.Fatal("wrong fallback hostname source")
			}
			return row.second, true
		})
		if actual != row.expected || reads != row.reads {
			t.Fatal("device-name fallback changed", row.platform, reads)
		}
	}
	for _, row := range []struct{ input, expected string }{{"  合成 PC  ", "合成 PC"}, {"localhost", "Windows"}, {"bad\x00name", "Windows"}, {"\xff", "Windows"}, {"", "Windows"}} {
		actual := clipboardDeviceName("windows", func(key string) (string, bool) {
			if key != "COMPUTERNAME" {
				t.Fatal("wrong environment key")
			}
			return row.input, true
		}, func(string) (string, bool) { t.Fatal("unexpected file read"); return "", false })
		if actual != row.expected {
			t.Fatal("Windows device-name validation changed")
		}
	}
}

func TestClipboardModelDefaultsAndValidationBoundaries(t *testing.T) {
	var item ClipboardItem
	valid := `{"id":"` + strings.Repeat("b", 64) + `","text":"合成文本","updated_at":"synthetic-date"}`
	if err := serde.Parse([]byte(valid), &item); err != nil || item.Pinned || item.Device != "" || validateClipboardItem(item) != nil {
		t.Fatal("clipboard item defaults changed", err)
	}
	for _, body := range []string{strings.Replace(valid, `"text":"合成文本"`, `"text":"\u0000"`, 1), strings.Replace(valid, strings.Repeat("b", 64), "bad", 1)} {
		if err := serde.Parse([]byte(body), &item); err != nil || validateClipboardItem(item) != Invalid {
			t.Fatal("invalid item lost original account error", err)
		}
	}
	item = ClipboardItem{ID: strings.Repeat("b", 64), Text: "合成文本"}
	if validateClipboardItem(item) != Unavailable {
		t.Fatal("missing timestamp changed error class")
	}
	for _, value := range []string{"", " \n", "\x00", "bad\u0085value", strings.Repeat("😀", 2001)} {
		if validateClipboardText(value) != Invalid {
			t.Fatal("invalid clipboard text accepted")
		}
	}
	if validateClipboardText(strings.Repeat("😀", 2000)) != nil || validateClipboardText("合成\t多行\n文本") != nil {
		t.Fatal("UTF-16 or permitted whitespace boundary changed")
	}
	if validateClipboardPage(ClipboardPage{Items: make([]ClipboardItem, 51)}) != Unavailable {
		t.Fatal("oversized clipboard page accepted")
	}
}

func TestClipboardEncryptedOperationsValidateBeforeAuthentication(t *testing.T) {
	session, _ := sessionFixture(t, func(w http.ResponseWriter, r *http.Request) {
		t.Error("invalid operation performed HTTP")
		w.WriteHeader(500)
	})
	ctx := context.Background()
	if _, err := session.Clipboard(ctx, strings.Repeat("x", 1025), nil); err != Invalid {
		t.Fatal(err)
	}
	if _, err := session.AddClipboard(ctx, " ", nil); err != Invalid {
		t.Fatal(err)
	}
	for _, operation := range []func(context.Context, string, *string) (ClipboardDevices, error){session.ApproveClipboardDevice, session.RejectClipboardDevice, session.RemoveClipboardDevice} {
		if _, err := operation(ctx, "bad", nil); err != Invalid {
			t.Fatal(err)
		}
	}
	if _, err := session.Clipboard(ctx, "", nil); err != Unauthorized {
		t.Fatal("valid unsigned E2E operation changed error", err)
	}
}
