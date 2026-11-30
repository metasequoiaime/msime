package account

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"errors"
	"strings"

	"msime/settings-nsgo/internal/caps"
	"msime/settings-nsgo/internal/rust"
)

// Method names this page calls, checked against dispatch.describe by its bridge test.
const (
	MethodAccount     = "account"
	MethodAccountName = "account_name"
	MethodClientAgent = caps.MethodClientAgent
)

// User is the signed-in account as the page sees it (AccountUser): no tokens, and the avatar only as a URL that changes with it.
type User struct {
	ID             string `json:"id"`
	DisplayName    string `json:"displayName"`
	PreferredName  string `json:"preferredName"`
	CreatedAt      string `json:"createdAt"`
	Email          string `json:"email,omitempty"`
	AvatarURL      string `json:"avatarUrl,omitempty"`
	AvatarUploaded bool   `json:"avatarUploaded,omitempty"`
}

// Providers are the sign-in methods the service offers (AccountProviders).
type Providers struct {
	Email  bool `json:"email"`
	Phone  bool `json:"phone"`
	Apple  bool `json:"apple"`
	Google bool `json:"google"`
	Huawei bool `json:"huawei"`
}

// Challenge is a verification code request's answer (AccountChallenge).
type Challenge struct {
	ChallengeID string `json:"challengeId"`
	ExpiresIn   int64  `json:"expiresIn"`
}

// Profile is the account with its sign-in methods (AccountProfile).
type Profile struct {
	User          User              `json:"user"`
	Providers     []string          `json:"providers"`
	ProviderNames map[string]string `json:"providerNames"`
}

// ProviderList names the profile's sign-in methods in its order, joined with 、, "" while there are none.
func (p *Profile) ProviderList() string {
	if p == nil {
		return ""
	}
	names := make([]string, 0, len(p.Providers))
	for _, id := range p.Providers {
		if n, ok := p.ProviderNames[id]; ok {
			names = append(names, n)
		} else {
			names = append(names, id)
		}
	}
	return strings.Join(names, "、")
}

// NamePresentation is the shared nickname rule's answer for a draft (msime_client_account_name).
type NamePresentation struct {
	Normalized        string `json:"normalized"`
	Preferred         string `json:"preferred"`
	Valid             bool   `json:"valid"`
	MaximumChars      int    `json:"maximum_chars"`
	MaximumUTF16Units int    `json:"maximum_utf16_units"`
}

// errUnavailable stands for account_unavailable where the page itself finds an answer unusable.
var errUnavailable = &rust.Error{Code: "account_unavailable"}

// errInvalid stands for account_invalid where the page refuses input before asking.
var errInvalid = &rust.Error{Code: "account_invalid"}

// check accepts only a complete answer of the shared rule (parseAccountNamePresentation).
func (n NamePresentation) check() error {
	if n.MaximumChars <= 0 || n.MaximumChars > 16384 || n.MaximumUTF16Units < n.MaximumChars || n.MaximumUTF16Units > 16384 {
		return errUnavailable
	}
	return nil
}

// CloudPreferences is the cloud settings document (AccountPreferences); Raw is kept to apply it as it came.
type CloudPreferences struct {
	Revision int64
	Count    int
	Raw      json.RawMessage
}

// UnmarshalJSON implements json.Unmarshaler.
func (c *CloudPreferences) UnmarshalJSON(b []byte) error {
	var doc struct {
		Revision int64                      `json:"revision"`
		Settings map[string]json.RawMessage `json:"settings"`
	}
	if err := json.Unmarshal(b, &doc); err != nil {
		return err
	}
	c.Revision, c.Count, c.Raw = doc.Revision, len(doc.Settings), append(json.RawMessage(nil), b...)
	return nil
}

// QQLink is one 绑定 QQ 群助手 binding (AccountQqLink).
type QQLink struct {
	ID        string `json:"id"`
	CreatedAt string `json:"created_at"`
}

// api is the account of one session: the account directory with this device's User-Agent on desktop, the session store the core injects on phones. Its methods block, most on the network: call them off the graph goroutine.
type api struct {
	client    *rust.Client
	directory string
	agent     string
	// preferences is the shared preferences directory settings sync uploads from and applies to.
	preferences string
}

// request is msime_client_account's request for action.
func (a api) request(action map[string]any) map[string]any {
	return caps.AccountRequest(action, a.directory, a.agent)
}

func (a api) call(ctx context.Context, action map[string]any, out any) error {
	return a.client.Call(ctx, MethodAccount, a.request(action), out)
}

func (a api) status(ctx context.Context) (*User, error) {
	var s struct {
		User *User `json:"user"`
	}
	err := a.call(ctx, map[string]any{"operation": "status"}, &s)
	return s.User, err
}

func (a api) providers(ctx context.Context) (Providers, error) {
	var p Providers
	err := a.call(ctx, map[string]any{"operation": "providers"}, &p)
	return p, err
}

func (a api) profile(ctx context.Context) (Profile, error) {
	var p Profile
	err := a.call(ctx, map[string]any{"operation": "profile"}, &p)
	return p, err
}

// requestCode asks for a verification code for provider (email or phone) sent to target.
func (a api) requestCode(ctx context.Context, provider, target string) (Challenge, error) {
	var c Challenge
	err := a.call(ctx, map[string]any{"operation": "request_code", "provider": provider, "target": target}, &c)
	return c, err
}

// signedIn reads a sign-in's {user}, which must name one.
func signedIn(user *User, err error) (User, error) {
	if err != nil {
		return User{}, err
	}
	if user == nil {
		return User{}, errUnavailable
	}
	return *user, nil
}

func (a api) login(ctx context.Context, challengeID, code string) (User, error) {
	var s struct {
		User *User `json:"user"`
	}
	err := a.call(ctx, map[string]any{"operation": "login", "challenge_id": challengeID, "code": code}, &s)
	return signedIn(s.User, err)
}

// startGoogle starts the browser sign-in as a job: the core listens on a loopback port, asks this app to open Google's page (host.call open_url, or the system browser on Windows) and returns once the browser comes back or the job is cancelled, which the dispatcher turns into google_cancel on the same session.
func (a api) startGoogle(ctx context.Context) (*rust.Job, error) {
	return a.client.Start(ctx, MethodAccount, a.request(map[string]any{"operation": "google_login"}))
}

func (a api) rename(ctx context.Context, name string) (Profile, error) {
	var p Profile
	err := a.call(ctx, map[string]any{"operation": "rename", "display_name": name}, &p)
	return p, err
}

// avatar returns the signed-in user's avatar image, nil without one.
func (a api) avatar(ctx context.Context) ([]byte, error) {
	var url *string
	if err := a.call(ctx, map[string]any{"operation": "avatar"}, &url); err != nil {
		return nil, err
	}
	if url == nil {
		return nil, nil
	}
	return decodeDataURL(*url)
}

// decodeDataURL is the bytes of a base64 data: URL.
func decodeDataURL(url string) ([]byte, error) {
	rest, ok := strings.CutPrefix(url, "data:")
	if !ok {
		return nil, errors.New("account: avatar is not a data: URL")
	}
	meta, data, ok := strings.Cut(rest, ",")
	if !ok || !strings.HasSuffix(meta, ";base64") {
		return nil, errors.New("account: avatar is not base64")
	}
	return base64.StdEncoding.DecodeString(data)
}

func (a api) uploadAvatar(ctx context.Context, path string) (Profile, error) {
	var p Profile
	err := a.call(ctx, map[string]any{"operation": "upload_avatar", "path": path}, &p)
	return p, err
}

func (a api) removeAvatar(ctx context.Context) (Profile, error) {
	var p Profile
	err := a.call(ctx, map[string]any{"operation": "remove_avatar"}, &p)
	return p, err
}

func (a api) logout(ctx context.Context, all bool) error {
	return a.call(ctx, map[string]any{"operation": "logout", "all": all}, nil)
}

// deleteAccount closes the account and reports whether this device's anonymous voice samples were kept because their deletion failed (accountDeletionKeptVoiceSamples).
func (a api) deleteAccount(ctx context.Context) (bool, error) {
	var r struct {
		VoiceSamples *struct {
			OK bool `json:"ok"`
		} `json:"voice_samples"`
	}
	if err := a.call(ctx, map[string]any{"operation": "delete"}, &r); err != nil {
		return false, err
	}
	return r.VoiceSamples != nil && !r.VoiceSamples.OK, nil
}

// forget clears an unreadable saved sign-in.
func (a api) forget(ctx context.Context) error {
	return a.call(ctx, map[string]any{"operation": "forget"}, nil)
}

// presentName runs the shared nickname rule on a draft, without a session or the network.
func (a api) presentName(ctx context.Context, name, id string) (NamePresentation, error) {
	var n NamePresentation
	if err := a.client.Call(ctx, MethodAccountName, map[string]string{"name": name, "id": id}, &n); err != nil {
		return n, err
	}
	return n, n.check()
}

func (a api) syncSchema(ctx context.Context) error {
	var schema json.RawMessage
	return a.call(ctx, map[string]any{"operation": "preferences_schema"}, &schema)
}

func (a api) syncLoad(ctx context.Context) (CloudPreferences, error) {
	var p CloudPreferences
	err := a.call(ctx, map[string]any{"operation": "preferences_load"}, &p)
	return p, err
}

func (a api) syncUpload(ctx context.Context) (CloudPreferences, error) {
	var p CloudPreferences
	err := a.call(ctx, map[string]any{"operation": "preferences_upload", "preferences_directory": a.preferences}, &p)
	return p, err
}

func (a api) syncApply(ctx context.Context, userID string, cloud CloudPreferences) error {
	return a.call(ctx, map[string]any{"operation": "preferences_apply", "preferences_directory": a.preferences, "user_id": userID,
		"preferences": cloud.Raw}, nil)
}

func (a api) qqLinks(ctx context.Context) ([]QQLink, error) {
	var r struct {
		Links []QQLink `json:"links"`
	}
	err := a.call(ctx, map[string]any{"operation": "qq_links"}, &r)
	return r.Links, err
}

func (a api) qqRedeem(ctx context.Context, code string) error {
	var link QQLink
	return a.call(ctx, map[string]any{"operation": "qq_link_redeem", "code": code}, &link)
}

func (a api) qqDelete(ctx context.Context, id string) error {
	return a.call(ctx, map[string]any{"operation": "qq_link_delete", "id": id}, nil)
}
