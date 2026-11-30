//go:build darwin && !ios

package netx

import (
	"strconv"
	"testing"

	"github.com/ebitengine/purego"
)

func TestMacSystemProxyReadsActualSyntheticCFDictionaries(t *testing.T) {
	api := proxyLoadCF()
	if api == nil {
		t.Fatal("CoreFoundation/SystemConfiguration unavailable")
	}
	var create func(uintptr, int64, uintptr, uintptr) uintptr
	var set func(uintptr, uintptr, uintptr)
	var number func(uintptr, int64, *int64) uintptr
	purego.RegisterLibFunc(&create, api.cf, "CFDictionaryCreateMutable")
	purego.RegisterLibFunc(&set, api.cf, "CFDictionarySetValue")
	purego.RegisterLibFunc(&number, api.cf, "CFNumberCreate")
	keyCallbacks, err := purego.Dlsym(api.cf, "kCFTypeDictionaryKeyCallBacks")
	if err != nil {
		t.Fatal(err)
	}
	valueCallbacks, err := purego.Dlsym(api.cf, "kCFTypeDictionaryValueCallBacks")
	if err != nil {
		t.Fatal(err)
	}
	for _, test := range []struct {
		name   string
		values map[string]any
		want   systemProxySettings
	}{
		{"empty", nil, systemProxySettings{}},
		{"protocols", map[string]any{"HTTPEnable": int64(1), "HTTPProxy": "http.synthetic", "HTTPPort": int64(8000), "HTTPSEnable": int64(1), "HTTPSProxy": "https.synthetic", "HTTPSPort": int64(8001)}, systemProxySettings{http: "http.synthetic:8000", https: "https.synthetic:8001"}},
		{"disabled", map[string]any{"HTTPEnable": int64(0), "HTTPProxy": "disabled.synthetic", "HTTPSEnable": int64(2), "HTTPSProxy": "disabled.synthetic"}, systemProxySettings{}},
		{"missing-host", map[string]any{"HTTPEnable": int64(1), "HTTPPort": int64(8000)}, systemProxySettings{}},
		{"wrong-enable-type", map[string]any{"HTTPEnable": "1", "HTTPProxy": "disabled.synthetic"}, systemProxySettings{}},
		{"wrong-host-type", map[string]any{"HTTPEnable": int64(1), "HTTPProxy": int64(1)}, systemProxySettings{}},
		{"host-only", map[string]any{"HTTPEnable": int64(1), "HTTPProxy": "host.synthetic"}, systemProxySettings{http: "host.synthetic"}},
		{"wrong-port-type", map[string]any{"HTTPEnable": int64(1), "HTTPProxy": "host.synthetic", "HTTPPort": "8000"}, systemProxySettings{http: "host.synthetic"}},
		{"sdk-overflow-port", map[string]any{"HTTPEnable": int64(1), "HTTPProxy": "host.synthetic", "HTTPPort": int64(1) << 40}, systemProxySettings{http: "host.synthetic"}},
		{"signed-port", map[string]any{"HTTPEnable": int64(1), "HTTPProxy": "host.synthetic", "HTTPPort": int64(-1)}, systemProxySettings{http: "host.synthetic:-1"}},
		{"utf8-host", map[string]any{"HTTPSEnable": int64(1), "HTTPSProxy": "代理-😀.synthetic", "HTTPSPort": int64(8001)}, systemProxySettings{https: "代理-😀.synthetic:8001"}},
		{"pac-and-exclusions-not-read", map[string]any{"ProxyAutoConfigEnable": int64(1), "ProxyAutoConfigURLString": "https://synthetic.invalid/proxy.pac", "ExceptionsList": "ignored.synthetic"}, systemProxySettings{}},
	} {
		t.Run(test.name, func(t *testing.T) {
			want := test.want
			if test.name == "sdk-overflow-port" {
				// 独立 C 探针证实当前 SDK 对 1<<40 转 int32 返回成功和值 0，不能根据文档假定失败；原 Rust 也直接采用 SDK 的结果。
				input := int64(1) << 40
				ref := number(0, 4, &input)
				var converted int32
				if api.numberValue(ref, 3, &converted) != 0 {
					want.http += ":" + strconv.FormatInt(int64(converted), 10)
				}
				api.release(ref)
			}
			dictionary := create(0, 0, keyCallbacks, valueCallbacks)
			if dictionary == 0 {
				t.Fatal("CFDictionaryCreateMutable failed")
			}
			defer api.release(dictionary)
			for key, value := range test.values {
				keyRef := api.stringCreate(0, key, proxyCFUTF8)
				var valueRef uintptr
				switch value := value.(type) {
				case string:
					valueRef = api.stringCreate(0, value, proxyCFUTF8)
				case int64:
					valueRef = number(0, 4, &value)
				}
				if keyRef == 0 || valueRef == 0 {
					t.Fatal("synthetic CF value creation failed")
				}
				set(dictionary, keyRef, valueRef)
				api.release(keyRef)
				api.release(valueRef)
			}
			if got := api.settings(dictionary); got != want {
				t.Fatalf("synthetic CF settings = %+v, want %+v", got, want)
			}
		})
	}
}
