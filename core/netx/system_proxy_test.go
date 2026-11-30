package netx

import (
	"encoding/binary"
	"testing"
	"unicode/utf16"
)

func TestSystemProxySnapshotUsesFirstPresentEnvironmentAndSystemFill(t *testing.T) {
	values := map[string]string{"ALL_PROXY": "http://all.synthetic:8000", "all_proxy": "http://lower-all.synthetic:8001", "HTTP_PROXY": "", "http_proxy": "http://lower-http.synthetic:8002", "https_proxy": "http://lower-https.synthetic:8003", "NO_PROXY": "", "no_proxy": "lower.synthetic", "REQUEST_METHOD": ""}
	lookup := func(key string) (string, bool) { value, ok := values[key]; return value, ok }
	calls := 0
	system := func() systemProxySettings {
		calls++
		return systemProxySettings{http: "system-http.synthetic:8100", https: "system-https.synthetic:8101", noProxy: "system.synthetic"}
	}
	got := captureSystemProxy(lookup, system)
	want := systemProxySnapshot{all: "http://all.synthetic:8000", http: "system-http.synthetic:8100", https: "http://lower-https.synthetic:8003", noProxy: "system.synthetic", cgi: true}
	if got != want || calls != 1 {
		t.Fatalf("snapshot = %+v, calls = %d", got, calls)
	}
	values["ALL_PROXY"] = "http://changed.synthetic:8200"
	values["HTTP_PROXY"] = "http://explicit.synthetic:8201"
	delete(values, "REQUEST_METHOD")
	next := captureSystemProxy(lookup, system)
	if got != want || next.all == got.all || next.http != values["HTTP_PROXY"] || next.cgi {
		t.Fatal("construction snapshot changed or the new client missed the new environment")
	}
}

func TestSystemProxySnapshotDoesNotInventPlatformSettings(t *testing.T) {
	got := captureSystemProxy(func(string) (string, bool) { return "", false }, func() systemProxySettings { return systemProxySettings{} })
	if got != (systemProxySnapshot{}) {
		t.Fatal(got)
	}
}

func TestSystemProxyEnvironmentSkipsInvalidUnicodeLikeRustVar(t *testing.T) {
	values := map[string]string{"HTTPS_PROXY": "\xff", "https_proxy": "http://lower.synthetic:7890", "ALL_PROXY": "\xff", "all_proxy": "\xfe", "NO_PROXY": "\xff", "no_proxy": "public.synthetic", "REQUEST_METHOD": "\xff"}
	got := captureSystemProxy(func(key string) (string, bool) { value, ok := values[key]; return value, ok }, func() systemProxySettings { return systemProxySettings{} })
	if got.https != values["https_proxy"] || got.all != "" || got.noProxy != values["no_proxy"] || !got.cgi {
		t.Fatal("invalid Unicode changed Rust env::var or CGI var_os semantics")
	}
}

func TestRegistryProxyStringsKeepEmbeddedNULAndRejectInvalidUTF16(t *testing.T) {
	for _, value := range []string{"", "proxy.synthetic:7890", "http://代理.synthetic:7890", "proxy\x00.synthetic", "%SYNTHETIC_PROXY%:7890", "proxy-😀.synthetic"} {
		units := append(utf16.Encode([]rune(value)), 0, 0)
		data, err := binary.Append(nil, binary.LittleEndian, units)
		if err != nil {
			t.Fatal(err)
		}
		if got, ok := proxyRegistryString(data); !ok || got != value {
			t.Fatalf("UTF16 round trip %q = %q, %v", value, got, ok)
		}
	}
	for _, data := range [][]byte{{0, 0xd8}, {0, 0xdc}, {0, 0xd8, 0x61, 0}, {0, 0xd8, 1}} {
		if _, ok := proxyRegistryString(data); ok {
			t.Fatal("accepted malformed registry UTF16")
		}
	}
	if value, ok := proxyRegistryString([]byte{1}); !ok || value != "" {
		t.Fatal("odd trailing byte changed the original empty u16 view")
	}
	if value, ok := proxyRegistryString([]byte{'a', 0, 0xff}); !ok || value != "a" {
		t.Fatal("odd trailing byte changed the original complete u16 view")
	}
}

func TestWindowsProxyExclusionsKeepTheExistingTransformation(t *testing.T) {
	if got := proxyWindowsExclusions(" *.synthetic ; <local> ; 192.0.2.0/24; "); got != "synthetic,<local>,192.0.2.0/24," {
		t.Fatal(got)
	}
}
