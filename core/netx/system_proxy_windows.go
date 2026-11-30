package netx

import (
	"math"

	"golang.org/x/sys/windows/registry"
)

func readOSProxySettings() systemProxySettings {
	key, err := registry.OpenKey(registry.CURRENT_USER, `Software\Microsoft\Windows\CurrentVersion\Internet Settings`, registry.QUERY_VALUE)
	if err != nil {
		return systemProxySettings{}
	}
	defer key.Close()
	enabled, _, err := key.GetIntegerValue("ProxyEnable")
	if err != nil || enabled == 0 || enabled > math.MaxUint32 {
		return systemProxySettings{}
	}
	server, _ := proxyReadRegistryString(key, "ProxyServer")
	exclusions, _ := proxyReadRegistryString(key, "ProxyOverride")
	return systemProxySettings{http: server, https: server, noProxy: proxyWindowsExclusions(exclusions)}
}

func proxyReadRegistryString(key registry.Key, name string) (string, bool) {
	buffer := make([]byte, 64)
	for {
		n, kind, err := key.GetValue(name, buffer)
		if err == registry.ErrShortBuffer && n > len(buffer) {
			buffer = make([]byte, n)
			continue
		}
		if err != nil || kind != registry.SZ && kind != registry.EXPAND_SZ {
			return "", false
		}
		return proxyRegistryString(buffer[:n])
	}
}
