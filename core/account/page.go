package account

import (
	"strings"

	"msime/core/base/text"
)

type NamePresentation struct {
	Normalized        string `json:"normalized"`
	Preferred         string `json:"preferred"`
	Valid             bool   `json:"valid"`
	MaximumChars      int    `json:"maximum_chars"`
	MaximumUTF16Units int    `json:"maximum_utf16_units"`
}

func PresentName(value, id string) NamePresentation {
	normalized := text.TrimUIWhitespace(value)
	preferred := normalized
	if preferred == "" {
		prefix := []rune(id)
		prefix = prefix[:min(len(prefix), 6)]
		preferred = "水杉小鹿·" + strings.Map(func(r rune) rune {
			if r >= 'a' && r <= 'z' {
				return r - 'a' + 'A'
			}
			return r
		}, string(prefix))
	}
	return NamePresentation{Normalized: normalized, Preferred: preferred, Valid: validateDisplayName(normalized) == nil, MaximumChars: maxDisplayNameChars, MaximumUTF16Units: maxDisplayNameChars * 2}
}

type PageUser struct {
	ID             string  `json:"id"`
	DisplayName    string  `json:"displayName"`
	PreferredName  string  `json:"preferredName"`
	CreatedAt      string  `json:"createdAt"`
	Email          *string `json:"email,omitzero"`
	AvatarURL      *string `json:"avatarUrl,omitzero"`
	AvatarUploaded bool    `json:"avatarUploaded,omitzero"`
}

func UserForPage(user User) PageUser {
	user = cloneUser(user)
	if user.AvatarURL != nil && !AvatarURLAllowed(*user.AvatarURL) {
		user.AvatarURL = nil
	}
	return PageUser{ID: user.ID, DisplayName: user.DisplayName, PreferredName: PresentName(user.DisplayName, user.ID).Preferred, CreatedAt: user.CreatedAt, Email: user.Email, AvatarURL: user.AvatarURL, AvatarUploaded: user.AvatarURL != nil && AvatarIsUploaded(*user.AvatarURL)}
}

type PageStatus struct {
	User *PageUser `json:"user"`
}

func StatusForPage(user *User) PageStatus {
	if user == nil {
		return PageStatus{}
	}
	value := UserForPage(*user)
	return PageStatus{User: &value}
}

type PageProviders struct {
	Email    bool  `json:"email"`
	Phone    bool  `json:"phone"`
	Apple    *bool `json:"apple,omitempty"`
	Google   *bool `json:"google,omitempty"`
	Huawei   *bool `json:"huawei,omitempty"`
	AppleWeb *bool `json:"apple_web,omitempty"`
}

func ProvidersForPage(providers map[string]bool) PageProviders {
	value := ProvidersWithoutAppleForPage(providers)
	apple, google, huawei, appleWeb := providers["apple"], providers["google"], providers["huawei"], providers["apple_web"]
	value.Apple, value.Google, value.Huawei, value.AppleWeb = &apple, &google, &huawei, &appleWeb
	return value
}

func ProvidersWithoutAppleForPage(providers map[string]bool) PageProviders {
	return PageProviders{Email: providers["email"], Phone: providers["phone"] || providers["sms"]}
}

type PageChallenge struct {
	ChallengeID string `json:"challengeId"`
	ExpiresIn   uint64 `json:"expiresIn"`
}

func ChallengeForPage(challenge Challenge) PageChallenge {
	return PageChallenge{ChallengeID: challenge.ChallengeID, ExpiresIn: challenge.ExpiresIn}
}

type PageProfile struct {
	User          PageUser          `json:"user"`
	Providers     []string          `json:"providers"`
	ProviderNames map[string]string `json:"providerNames"`
}

func ProfileForPage(profile Profile) PageProfile {
	value := PageProfile{User: UserForPage(profile.User), Providers: []string{}, ProviderNames: map[string]string{"apple": "Apple", "google": "Google", "huawei": "华为账号", "email": "邮箱", "phone": "手机号", "sms": "手机号"}}
	seen := make(map[string]bool)
	for _, identity := range profile.Identities {
		if _, exists := value.ProviderNames[identity.Provider]; !exists {
			value.ProviderNames[identity.Provider] = identity.Provider
		}
		if !seen[identity.Provider] {
			seen[identity.Provider] = true
			value.Providers = append(value.Providers, identity.Provider)
		}
	}
	return value
}
