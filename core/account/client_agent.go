package account

import "strings"

// DefaultUserAgent 保留没有宿主自报值时的既有回退值。
const DefaultUserAgent = "MSIME/Android"

func validPlatform(platform string) bool {
	switch platform {
	case "android", "ios", "macos", "windows", "linux", "harmony":
		return true
	}
	return false
}

func versionByte(b byte) bool {
	return b >= 'a' && b <= 'z' || b >= 'A' && b <= 'Z' || b >= '0' && b <= '9' || strings.ContainsRune(".+_-", rune(b))
}

func ValidClientAgent(agent string) bool {
	if len(agent) > 256 {
		return false
	}
	for i := range len(agent) {
		if agent[i] < ' ' || agent[i] > '~' {
			return false
		}
	}
	rest, ok := strings.CutPrefix(agent, "msime-")
	if !ok {
		return false
	}
	platform, rest, ok := strings.Cut(rest, "/")
	if !ok || !validPlatform(platform) {
		return false
	}
	version, detail, hasDetail := strings.Cut(rest, " ")
	if version == "" || len(version) > 32 {
		return false
	}
	for i := range len(version) {
		if !versionByte(version[i]) {
			return false
		}
	}
	if !hasDetail {
		return true
	}
	return len(detail) >= 2 && detail[0] == '(' && detail[len(detail)-1] == ')' && !strings.ContainsAny(detail[1:len(detail)-1], "()")
}

// ClientAgent 按共享 client-agent 合同清洗宿主信息，不改变默认 User-Agent。
func ClientAgent(platform, version, device, system, edition string) (string, error) {
	if !validPlatform(platform) {
		return "", Invalid
	}
	var cleaned strings.Builder
	for i := range len(version) {
		if versionByte(version[i]) {
			cleaned.WriteByte(version[i])
			if cleaned.Len() == 32 {
				break
			}
		}
	}
	if cleaned.Len() == 0 {
		cleaned.WriteByte('0')
	}
	return "msime-" + platform + "/" + cleaned.String() + " (" + clientAgentPart(device, "unknown") + "; " + clientAgentPart(system, "unknown") + "; edition=" + clientAgentPart(edition, "full") + ")", nil
}

func clientAgentPart(value, fallback string) string {
	javaTrim := func(value string) string {
		return strings.TrimFunc(value, func(r rune) bool { return r <= ' ' })
	}
	var cleaned strings.Builder
	for _, r := range javaTrim(value) {
		if r >= ' ' && r <= '~' && !strings.ContainsRune("();", r) {
			cleaned.WriteByte(byte(r))
			if cleaned.Len() == 64 {
				break
			}
		}
	}
	if value := javaTrim(cleaned.String()); value != "" {
		return value
	}
	return fallback
}
