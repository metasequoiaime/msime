package account

import (
	"msime/core/base/serde"
	"uuid"
)

type Identity struct {
	_      serde.Serde `serde:"AccountIdentity"`
	UserID string      `serde:"user_id" json:"user_id"`
}

type User struct {
	_           serde.Serde `serde:"AccountUser"`
	ID          string      `serde:"id" json:"id"`
	DisplayName string      `serde:"display_name" json:"display_name"`
	CreatedAt   string      `serde:"created_at" json:"created_at"`
	Email       *string     `serde:"email,default" json:"email,omitzero"`
	AvatarURL   *string     `serde:"avatar_url,default" json:"avatar_url,omitzero"`
}

type Challenge struct {
	_                serde.Serde `serde:"AccountChallenge"`
	ChallengeID      string      `serde:"challenge_id" json:"challenge_id"`
	ExpiresIn        uint64      `serde:"expires_in" json:"expires_in"`
	Nonce            *string     `serde:"nonce" json:"nonce"`
	AuthorizationURL *string     `serde:"authorization_url" json:"authorization_url"`
}

type ProfileIdentity struct {
	_        serde.Serde `serde:"AccountProfileIdentity"`
	Provider string      `serde:"provider" json:"provider"`
	Subject  string      `serde:"subject" json:"subject"`
}

type Profile struct {
	_          serde.Serde       `serde:"AccountProfile"`
	User       User              `serde:"user" json:"user"`
	Identities []ProfileIdentity `serde:"identities" json:"identities"`
}

type Tokens struct {
	_            serde.Serde `serde:"AccountTokens"`
	AccessToken  string      `serde:"access_token" json:"access_token"`
	RefreshToken string      `serde:"refresh_token" json:"refresh_token"`
	TokenType    string      `serde:"token_type" json:"token_type"`
	ExpiresIn    uint64      `serde:"expires_in" json:"expires_in"`
	User         User        `serde:"user" json:"user"`
}

// SavedSession 的 ID 在刷新时保持不变，每次重新登录都由标准库生成新值。
type SavedSession struct {
	Tokens          Tokens     `json:"tokens"`
	ExpiresAtUnixMS uint64     `json:"expires_at_unix_ms"`
	SessionID       *uuid.UUID `json:"session_id,omitempty"`
}
