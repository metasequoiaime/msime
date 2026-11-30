package prefs

import (
	"testing"

	"msime/core/base/weburl"
)

// The 14 tests of crates/client-core/src/network.rs, each naming the Rust test it ports.

func sectionsServiceTestURL(t *testing.T, value string) *weburl.URL {
	t.Helper()
	url, err := weburl.Parse(value)
	if err != nil {
		t.Fatalf("weburl.Parse(%q): %v", value, err)
	}
	return url
}

// Port of network.rs::system_proxies_public_https.
func TestSectionsServiceNetworkSystemProxiesPublicHTTPS(t *testing.T) {
	if !ShouldUseProxy(sectionsServiceTestURL(t, "https://api.example.test/v1"), ProxyModeSystem, false) {
		t.Fatal("not proxied")
	}
}

// Port of network.rs::system_direct_connects_cleartext_loopback.
func TestSectionsServiceNetworkSystemDirectConnectsCleartextLoopback(t *testing.T) {
	if ShouldUseProxy(sectionsServiceTestURL(t, "http://127.0.0.1:11434/v1"), ProxyModeSystem, true) {
		t.Fatal("proxied")
	}
}

// Port of network.rs::system_direct_connects_local_https.
func TestSectionsServiceNetworkSystemDirectConnectsLocalHTTPS(t *testing.T) {
	if ShouldUseProxy(sectionsServiceTestURL(t, "https://127.0.0.1:8443/v1"), ProxyModeSystem, true) {
		t.Fatal("proxied")
	}
}

// Port of network.rs::custom_proxies_public_https.
func TestSectionsServiceNetworkCustomProxiesPublicHTTPS(t *testing.T) {
	if !ShouldUseProxy(sectionsServiceTestURL(t, "https://api.example.test/v1"), ProxyModeCustom, false) {
		t.Fatal("not proxied")
	}
}

// Port of network.rs::custom_direct_connects_cleartext_loopback.
func TestSectionsServiceNetworkCustomDirectConnectsCleartextLoopback(t *testing.T) {
	if ShouldUseProxy(sectionsServiceTestURL(t, "http://127.0.0.1:11434/v1"), ProxyModeCustom, true) {
		t.Fatal("proxied")
	}
}

// Port of network.rs::custom_direct_connects_local_https.
func TestSectionsServiceNetworkCustomDirectConnectsLocalHTTPS(t *testing.T) {
	if ShouldUseProxy(sectionsServiceTestURL(t, "https://192.168.1.20:8443/v1"), ProxyModeCustom, true) {
		t.Fatal("proxied")
	}
}

// Port of network.rs::none_direct_connects_public_https.
func TestSectionsServiceNetworkNoneDirectConnectsPublicHTTPS(t *testing.T) {
	if ShouldUseProxy(sectionsServiceTestURL(t, "https://api.example.test/v1"), ProxyModeNone, false) {
		t.Fatal("proxied")
	}
}

// Port of network.rs::none_direct_connects_cleartext_loopback.
func TestSectionsServiceNetworkNoneDirectConnectsCleartextLoopback(t *testing.T) {
	if ShouldUseProxy(sectionsServiceTestURL(t, "http://127.0.0.1:11434/v1"), ProxyModeNone, true) {
		t.Fatal("proxied")
	}
}

// Port of network.rs::none_direct_connects_local_https.
func TestSectionsServiceNetworkNoneDirectConnectsLocalHTTPS(t *testing.T) {
	if ShouldUseProxy(sectionsServiceTestURL(t, "https://studio.local/v1"), ProxyModeNone, true) {
		t.Fatal("proxied")
	}
}

// Port of network.rs::cleartext_targets_are_never_proxied: public http is outside the endpoint rules, but the decision itself must not hand it to a proxy.
func TestSectionsServiceNetworkCleartextTargetsAreNeverProxied(t *testing.T) {
	if ShouldUseProxy(sectionsServiceTestURL(t, "http://api.example.test/v1"), ProxyModeCustom, false) {
		t.Fatal("proxied")
	}
}

// Port of network.rs::custom_without_a_server_falls_back_to_the_system_proxy.
func TestSectionsServiceNetworkCustomWithoutAServerFallsBackToTheSystemProxy(t *testing.T) {
	for _, server := range []string{"", "   ", "not a proxy"} {
		if mode := (NetworkPreferences{ProxyMode: ProxyModeCustom, ProxyServer: server}).EffectiveMode(); mode != ProxyModeSystem {
			t.Errorf("%q: %s", server, mode)
		}
	}
	usable := NetworkPreferences{ProxyMode: ProxyModeCustom, ProxyServer: "127.0.0.1:7890"}
	if usable.EffectiveMode() != ProxyModeCustom {
		t.Fatalf("usable: %s", usable.EffectiveMode())
	}
	if !ShouldUseProxy(sectionsServiceTestURL(t, "https://api.example.test/v1"), usable.EffectiveMode(), false) {
		t.Fatal("not proxied")
	}
}

// Port of network.rs::local_hosts_are_shared_with_the_http_endpoint_rule.
func TestSectionsServiceNetworkLocalHostsAreSharedWithTheHTTPEndpointRule(t *testing.T) {
	for _, local := range []string{"localhost", "127.0.0.1", "10.1.2.3", "172.16.0.9", "192.168.1.20", "100.64.0.7", "169.254.1.1", "[::1]", "[fe80::1]", "[fd00::1]", "studio.local"} {
		if !IsLocalHost(local) {
			t.Errorf("%s not local", local)
		}
	}
	for _, public := range []string{"api.example.test", "8.8.8.8", "studio.local.", "[2001:db8::1]"} {
		if IsLocalHost(public) {
			t.Errorf("%s local", public)
		}
	}
}

// Port of network.rs::proxy_server_shapes.
func TestSectionsServiceNetworkProxyServerShapes(t *testing.T) {
	for _, row := range []struct{ value, expected string }{
		{"127.0.0.1:7890", "http://127.0.0.1:7890"},
		{"http://127.0.0.1:7890", "http://127.0.0.1:7890"},
		{"https://proxy.example.test:8443", "https://proxy.example.test:8443"},
		{"proxy.example.test:8080", "http://proxy.example.test:8080"},
		{" [::1]:7890 ", "http://[::1]:7890"},
		{"http://proxy.example.test:80", "http://proxy.example.test:80"},
		{"https://proxy.example.test:443", "https://proxy.example.test:443"},
		{"proxy.example.test:00080", "http://proxy.example.test:80"},
		{"http://[::1]:80", "http://[::1]:80"},
		{"http://proxy.example.test", ""},
		{"https://proxy.example.test", ""},
		{"http://[::1]", ""},
		{"http://proxy.example.test:", ""},
		{"", ""},
		{"127.0.0.1", ""},
		{"127.0.0.1:0", ""},
		{"socks5://127.0.0.1:1080", ""},
		{"http://user:pass@127.0.0.1:7890", ""},
		{"http://127.0.0.1:7890/path", ""},
		{"http://127.0.0.1:7890?x=1", ""},
		{"127.0.0.1:7890#fragment", ""},
		{"http://127.0.0.1:99999", ""},
	} {
		got, ok := NormalizedProxyURL(row.value)
		if got != row.expected || ok != (row.expected != "") {
			t.Errorf("%q: %q %t", row.value, got, ok)
		}
		if ValidProxyServer(row.value) != (row.expected != "") {
			t.Errorf("%q: ValidProxyServer", row.value)
		}
	}
}
