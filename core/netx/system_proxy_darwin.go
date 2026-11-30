//go:build darwin && !ios

package netx

import (
	"strconv"
	"sync"

	"github.com/ebitengine/purego"
	"golang.org/x/sys/unix"
)

const proxyCFUTF8 uint32 = 0x08000100

type proxyCFRange struct{ location, length int64 }

type proxyCFAPI struct {
	cf               uintptr
	copyProxies      func(uintptr) uintptr
	release          func(uintptr)
	getTypeID        func(uintptr) uintptr
	numberTypeID     func() uintptr
	stringTypeID     func() uintptr
	dictionaryValue  func(uintptr, uintptr) uintptr
	stringCreate     func(uintptr, string, uint32) uintptr
	numberValue      func(uintptr, int64, *int32) uint8
	stringCStringPtr func(uintptr, uint32) *byte
	stringLength     func(uintptr) int64
	stringBytes      func(uintptr, proxyCFRange, uint32, uint8, uint8, *byte, int64, *int64) int64
}

var proxyLoadCF = sync.OnceValue(func() *proxyCFAPI {
	cf, err := purego.Dlopen("/System/Library/Frameworks/CoreFoundation.framework/CoreFoundation", purego.RTLD_NOW|purego.RTLD_LOCAL)
	if err != nil {
		return nil
	}
	sc, err := purego.Dlopen("/System/Library/Frameworks/SystemConfiguration.framework/SystemConfiguration", purego.RTLD_NOW|purego.RTLD_LOCAL)
	if err != nil {
		_ = purego.Dlclose(cf)
		return nil
	}
	api := &proxyCFAPI{cf: cf}
	purego.RegisterLibFunc(&api.copyProxies, sc, "SCDynamicStoreCopyProxies")
	purego.RegisterLibFunc(&api.release, cf, "CFRelease")
	purego.RegisterLibFunc(&api.getTypeID, cf, "CFGetTypeID")
	purego.RegisterLibFunc(&api.numberTypeID, cf, "CFNumberGetTypeID")
	purego.RegisterLibFunc(&api.stringTypeID, cf, "CFStringGetTypeID")
	purego.RegisterLibFunc(&api.dictionaryValue, cf, "CFDictionaryGetValue")
	purego.RegisterLibFunc(&api.stringCreate, cf, "CFStringCreateWithCString")
	purego.RegisterLibFunc(&api.numberValue, cf, "CFNumberGetValue")
	purego.RegisterLibFunc(&api.stringCStringPtr, cf, "CFStringGetCStringPtr")
	purego.RegisterLibFunc(&api.stringLength, cf, "CFStringGetLength")
	purego.RegisterLibFunc(&api.stringBytes, cf, "CFStringGetBytes")
	return api
})

func readOSProxySettings() systemProxySettings {
	api := proxyLoadCF()
	if api == nil {
		return systemProxySettings{}
	}
	// SDK 明确允许 NULL，用临时会话只读获取快照；不创建通知、run loop 或配置写入。
	dictionary := api.copyProxies(0)
	if dictionary == 0 {
		return systemProxySettings{}
	}
	defer api.release(dictionary)
	return api.settings(dictionary)
}

func (api *proxyCFAPI) settings(dictionary uintptr) systemProxySettings {
	return systemProxySettings{http: api.protocol(dictionary, "HTTP"), https: api.protocol(dictionary, "HTTPS")}
}

func (api *proxyCFAPI) protocol(dictionary uintptr, protocol string) string {
	value := func(suffix string) uintptr {
		key := api.stringCreate(0, protocol+suffix, proxyCFUTF8)
		defer api.release(key)
		return api.dictionaryValue(dictionary, key)
	}
	number := func(ref uintptr) (int32, bool) {
		if ref == 0 || api.getTypeID(ref) != api.numberTypeID() {
			return 0, false
		}
		var result int32
		ok := api.numberValue(ref, 3, &result)
		return result, ok != 0
	}
	if enabled, ok := number(value("Enable")); !ok || enabled != 1 {
		return ""
	}
	hostRef := value("Proxy")
	if hostRef == 0 || api.getTypeID(hostRef) != api.stringTypeID() {
		return ""
	}
	host, ok := api.string(hostRef)
	if !ok {
		return ""
	}
	if port, ok := number(value("Port")); ok {
		return host + ":" + strconv.FormatInt(int64(port), 10)
	}
	return host
}

// 与 core-foundation 的转换相同：优先借用 UTF-8 C 字串，否则由 SDK 按完整 CFRange 转换并复制；不保留借用指针。
func (api *proxyCFAPI) string(ref uintptr) (string, bool) {
	if pointer := api.stringCStringPtr(ref, proxyCFUTF8); pointer != nil {
		return unix.BytePtrToString(pointer), true
	}
	characters := proxyCFRange{length: api.stringLength(ref)}
	var required int64
	if api.stringBytes(ref, characters, proxyCFUTF8, 0, 0, nil, 0, &required) != characters.length || required < 0 {
		return "", false
	}
	if required == 0 {
		return "", true
	}
	buffer := make([]byte, required)
	var used int64
	if api.stringBytes(ref, characters, proxyCFUTF8, 0, 0, &buffer[0], required, &used) != characters.length || used != required {
		return "", false
	}
	return string(buffer), true
}
