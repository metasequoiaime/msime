// SPDX-License-Identifier: GPL-3.0-only

// Package url 提供输入法网址模式的无状态规则。
package url

import "strings"

const (
	InputLimit = 512
	EmailKey   = '@'
)

const SpellingSymbols = "0123456789-._~:/?#[]@!$&'()*+,;=%^"

var EmailSuffixes = []string{
	"@qq.com", "@163.com", "@126.com", "@foxmail.com", "@139.com", "@189.cn", "@aliyun.com",
	"@gmail.com", "@icloud.com", "@yahoo.com", "@proton.me", "@protonmail.com", "@aol.com", "@mail.com",
	"@gmx.com", "@naver.com", "@yahoo.co.jp",
}

var topLevelDomains = []string{".com", ".cn", ".net", ".org", ".com.cn"}

var triggers = map[string]string{"www": ".", "http": ":", "https": ":", "ftp": ".:"}

var schemeCompletions = [][2]string{{"https", "https://"}, {"http", "http://"}, {"www", "www."}, {"ftp", "ftp://"}}

// EntryKeys 返回原文进入网址模式时可用的触发键。
func EntryKeys(raw string) string {
	keys := triggers[raw]
	if isEmailLocalPart(raw) {
		keys += string(EmailKey)
	}
	return keys
}

// Opens 判断原文和按键是否会打开网址模式。
func Opens(raw string, key byte) bool {
	return strings.ContainsRune(triggers[raw], rune(key)) || (key == EmailKey && isEmailLocalPart(raw))
}

// WubiContinues 判断五笔在 http 后接 s 是否进入网址模式。
func WubiContinues(raw string, letter byte) bool { return raw == "http" && letter == 's' }

// Accepts 判断网址模式是否接受某个 ASCII 按键。
func Accepts(key byte) bool {
	return isASCIIAlphaNumeric(key) || strings.ContainsRune(SpellingSymbols, rune(key))
}

// SchemeCompletions 返回网址开头补全。
func SchemeCompletions(raw string) []string {
	result := make([]string, 0, len(schemeCompletions))
	for _, pair := range schemeCompletions {
		if len(raw) >= 2 && strings.HasPrefix(pair[0], raw) {
			result = append(result, pair[1])
		}
	}
	return result
}

// EmailCompletions 返回当前邮箱预编辑可用的后缀补全。
func EmailCompletions(preedit string) []string {
	parts := strings.SplitN(preedit, "@", 2)
	if len(parts) != 2 {
		return nil
	}
	local, domain := parts[0], parts[1]
	if local == "" || !validEmailLocal(local) || !validEmailDomain(domain) {
		return nil
	}
	for _, suffix := range EmailSuffixes {
		if strings.EqualFold(suffix[1:], domain) {
			return nil
		}
	}
	result := make([]string, 0, len(EmailSuffixes))
	for _, suffix := range EmailSuffixes {
		if len(suffix) > len(domain)+1 && strings.EqualFold(suffix[1:1+len(domain)], domain) {
			result = append(result, local+suffix)
		}
	}
	return result
}

// TLDCompletions 返回当前主机名可用的顶级域名补全。
func TLDCompletions(preedit string) []string {
	host := ""
	if index := strings.Index(preedit, "://"); index >= 0 {
		host = preedit[index+3:]
	} else if strings.HasPrefix(preedit, "www.") {
		host = preedit[len("www."):]
	} else {
		return nil
	}
	if strings.HasPrefix(host, "www.") {
		host = host[len("www."):]
	}
	if host == "" || strings.ContainsRune(host, '.') || !validHostLabel(host) {
		return nil
	}
	result := make([]string, 0, len(topLevelDomains))
	for _, domain := range topLevelDomains {
		result = append(result, preedit+domain)
	}
	return result
}

func isEmailLocalPart(raw string) bool {
	return raw != "" && allBytes(raw, isASCIIAlphaNumeric)
}

func validEmailLocal(raw string) bool {
	return allBytes(raw, func(value byte) bool { return isASCIIAlphaNumeric(value) || strings.ContainsRune("._%+-", rune(value)) })
}

func validEmailDomain(raw string) bool {
	return allBytes(raw, func(value byte) bool { return isASCIIAlphaNumeric(value) || value == '.' || value == '-' })
}

func validHostLabel(raw string) bool { return validEmailDomain(raw) }

func allBytes(raw string, predicate func(byte) bool) bool {
	for index := 0; index < len(raw); index++ {
		if !predicate(raw[index]) {
			return false
		}
	}
	return true
}

func isASCIIAlphaNumeric(value byte) bool {
	return value >= 'a' && value <= 'z' || value >= 'A' && value <= 'Z' || value >= '0' && value <= '9'
}
