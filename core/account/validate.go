package account

import (
	"strconv"
	"strings"

	"msime/core/base/text"
)

const (
	maxSessionSeconds   = 86400 * 30
	maxDisplayNameChars = 64
)

func validateUser(user User) error {
	if user.ID == "" || !text.IsBoundedText(user.ID, 256) || !text.IsBoundedChars(user.DisplayName, maxDisplayNameChars) || !text.IsBoundedText(user.CreatedAt, 128) || user.Email != nil && !text.IsBoundedText(*user.Email, 320) || user.AvatarURL != nil && !text.IsBoundedText(*user.AvatarURL, 2048) {
		return Invalid
	}
	return nil
}

func validateTokens(tokens Tokens) error {
	if tokens.TokenType != "Bearer" || tokens.ExpiresIn == 0 || tokens.ExpiresIn > maxSessionSeconds || !text.IsLowerHex(tokens.AccessToken, 64) || !text.IsLowerHex(tokens.RefreshToken, 64) || validateUser(tokens.User) != nil {
		return Unavailable
	}
	return nil
}

func providerKey(value string) bool {
	if value == "" || len(value) > 32 {
		return false
	}
	for i := range len(value) {
		if b := value[i]; !(b >= 'a' && b <= 'z' || b == '_' || b == '-') {
			return false
		}
	}
	return true
}

func validateProviders(providers map[string]bool) error {
	if len(providers) > 16 {
		return Unavailable
	}
	for key := range providers {
		if !providerKey(key) {
			return Unavailable
		}
	}
	return nil
}

func validateProfile(profile Profile) error {
	if err := validateUser(profile.User); err != nil {
		return err
	}
	if len(profile.Identities) > 16 {
		return Unavailable
	}
	for _, identity := range profile.Identities {
		if !providerKey(identity.Provider) || !text.IsBoundedText(identity.Subject, 512) {
			return Unavailable
		}
	}
	return nil
}

func validateChallenge(challenge Challenge) error {
	if challenge.ChallengeID == "" || !text.IsBoundedText(challenge.ChallengeID, 256) || challenge.ExpiresIn == 0 || challenge.Nonce != nil && !text.IsBoundedText(*challenge.Nonce, 4096) || challenge.AuthorizationURL != nil && !text.IsBoundedText(*challenge.AuthorizationURL, 4096) {
		return Unavailable
	}
	return nil
}

func validateDisplayName(value string) error {
	if value == "" || strings.TrimSpace(value) != value || !text.IsBoundedChars(value, maxDisplayNameChars) {
		return Invalid
	}
	return nil
}

func validateProviderTarget(provider, target string) error {
	switch provider {
	case "apple":
		if target == "" {
			return nil
		}
	case "google":
		if validGoogleLoopbackTarget(target) {
			return nil
		}
	case "anonymous":
		if suffix, ok := strings.CutPrefix(target, "msime-"); ok && len(suffix) == 16 && lowerAlphaNumeric(suffix) {
			return nil
		}
	case "email", "phone":
		if target != "" && text.IsBoundedText(target, 320) && strings.TrimSpace(target) == target {
			return nil
		}
	}
	return Invalid
}

// ValidRequestCode 校验账号验证码申请的 provider 和 target 字段边界。
func ValidRequestCode(provider, target string) bool {
	return validateProviderTarget(provider, target) == nil
}

func lowerAlphaNumeric(value string) bool {
	for i := range len(value) {
		if b := value[i]; !(b >= 'a' && b <= 'z' || b >= '0' && b <= '9') {
			return false
		}
	}
	return true
}

func validGoogleLoopbackTarget(target string) bool {
	rest, ok := strings.CutPrefix(target, "http://127.0.0.1:")
	if !ok {
		rest, ok = strings.CutPrefix(target, "http://[::1]:")
	}
	if !ok {
		return false
	}
	port, ok := strings.CutSuffix(rest, "/callback")
	if !ok || len(port) == 0 || len(port) > 5 || port[0] == '0' || !text.IsASCIIDigits(port) {
		return false
	}
	number, err := strconv.ParseUint(port, 10, 16)
	return err == nil && number >= 1024
}

// ValidGoogleLoopbackTarget 校验 Google 回环登录 challenge 的本地回调地址。
func ValidGoogleLoopbackTarget(target string) bool {
	return validGoogleLoopbackTarget(target)
}

func validateChallengeRequest(provider, target string) error {
	if (provider == "google" || provider == "huawei") && target == "" {
		return nil
	}
	return validateProviderTarget(provider, target)
}

func validateLoginRequest(challenge, credential string) error {
	// 传输层接受四种凭据的并集；Apple 的 16 KiB 有界文本规则包含其他三种，具体登录方式仍由会话层分别校验。
	if challenge == "" || !text.IsBoundedText(challenge, 256) || credential == "" || !text.IsBoundedText(credential, 16*1024) {
		return Invalid
	}
	return nil
}

// ValidLoginCode 校验邮箱验证码登录的 challenge 和六位数字验证码。
func ValidLoginCode(challenge, code string) bool {
	return challenge != "" && text.IsBoundedText(challenge, 256) && len(code) == 6 && text.IsASCIIDigits(code)
}

// ValidLoginRequest 校验账号登录请求的 challenge 和凭据字段边界。
func ValidLoginRequest(challenge, credential string) bool {
	return validateLoginRequest(challenge, credential) == nil
}
