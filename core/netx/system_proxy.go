package netx

import "unicode/utf8"

// 这里只捕获原始配置。与 hyper-util 0.1.20 相同：环境变量优先，空协议值再从系统补齐；解析和目标排除在领取连接池时完成，不在 Install 内执行。
type systemProxySettings struct {
	http, https, noProxy string
}

type systemProxySnapshot struct {
	all, http, https, noProxy string
	cgi                       bool
}

func captureSystemProxy(lookup func(string) (string, bool), readSystem func() systemProxySettings) systemProxySnapshot {
	first := func(upper, lower string) string {
		if value, ok := lookup(upper); ok && utf8.ValidString(value) {
			return value
		}
		value, _ := lookup(lower)
		if !utf8.ValidString(value) {
			return ""
		}
		return value
	}
	_, cgi := lookup("REQUEST_METHOD")
	snapshot := systemProxySnapshot{all: first("ALL_PROXY", "all_proxy"), http: first("HTTP_PROXY", "http_proxy"), https: first("HTTPS_PROXY", "https_proxy"), noProxy: first("NO_PROXY", "no_proxy"), cgi: cgi}
	system := readSystem()
	if snapshot.http == "" {
		snapshot.http = system.http
	}
	if snapshot.https == "" {
		snapshot.https = system.https
	}
	if snapshot.noProxy == "" {
		snapshot.noProxy = system.noProxy
	}
	return snapshot
}
