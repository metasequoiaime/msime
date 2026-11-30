package netx

import (
	"net/netip"
	"strings"
)

type proxyExclusions struct {
	addresses []netip.Addr
	networks  []netip.Prefix
	domains   []string
}

// IP/CIDR 语法交给标准库，域名匹配保留 hyper-util 的产品规则；不能采用 httpproxy 对 *.domain、.domain、端口和通配符 IP 的另一套语义。
func parseProxyExclusions(raw string) proxyExclusions {
	var result proxyExclusions
	for _, part := range strings.Split(raw, ",") {
		part = strings.TrimSpace(part)
		if prefix, err := netip.ParsePrefix(part); err == nil && prefix.Addr().Zone() == "" {
			result.networks = append(result.networks, prefix)
		} else if address, err := netip.ParseAddr(part); err == nil && address.Zone() == "" {
			result.addresses = append(result.addresses, address)
		} else if part != "" {
			result.domains = append(result.domains, proxyASCIILower(part))
		}
	}
	return result
}

func (p proxyExclusions) contains(host string) bool {
	if strings.HasPrefix(host, "[") {
		host = strings.Trim(host, "[]")
	}
	if address, err := netip.ParseAddr(host); err == nil && address.Zone() == "" {
		for _, excluded := range p.addresses {
			if address == excluded {
				return true
			}
		}
		for _, prefix := range p.networks {
			if prefix.Contains(address) {
				return true
			}
		}
		return false
	}
	host = proxyASCIILower(host)
	for _, domain := range p.domains {
		if domain == host || strings.TrimPrefix(domain, ".") == host || domain == "*" {
			return true
		}
		if strings.HasSuffix(host, domain) {
			if strings.HasPrefix(domain, ".") || strings.HasSuffix(strings.TrimSuffix(host, domain), ".") {
				return true
			}
		}
	}
	return false
}

func proxyASCIILower(value string) string {
	return strings.Map(func(r rune) rune {
		if r >= 'A' && r <= 'Z' {
			return r + ('a' - 'A')
		}
		return r
	}, value)
}
