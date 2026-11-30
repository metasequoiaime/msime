package account

import (
	"context"
	"crypto/subtle"
	"net/http"
	"strings"
	"time"

	"msime"
	"msime/core/base/text"
	"msime/core/base/weburl"
	"msime/core/prefs"
)

const (
	GoogleSignInTimeout     = 300 * time.Second
	googleCallbackIOTimeout = 2 * time.Second
	googleCallbackMaxBytes  = 8 * 1024
)

func googleAuthorizationState(value, target string) (string, error) {
	if !text.IsBoundedText(value, 4096) || !strings.HasPrefix(value, "https://accounts.google.com/") {
		return "", Unavailable
	}
	for i := range len(value) {
		if b := value[i]; b <= ' ' || b >= 0x7f || strings.ContainsRune("\"'`|<>\\", rune(b)) {
			return "", Unavailable
		}
	}
	parsed, err := weburl.Parse(value)
	if err != nil {
		return "", Unavailable
	}
	host, _ := parsed.Host()
	_, port := parsed.Port()
	if !prefs.ValidEndpointShape(value, parsed, "https") || host != "accounts.google.com" || port {
		return "", Unavailable
	}
	redirects, states := parsed.QueryValues("redirect_uri"), parsed.QueryValues("state")
	if len(redirects) != 1 || redirects[0] != target || len(states) != 1 || states[0] == "" || len(states[0]) > 512 || !text.IsASCIIGraphic(states[0]) {
		return "", Unavailable
	}
	return states[0], nil
}

func googleCallbackWindow(expiresIn uint64, cap time.Duration) (time.Duration, error) {
	if expiresIn <= 30 || cap <= 0 {
		return 0, Unavailable
	}
	// 先与有界 cap 比较再乘纳秒，不能让服务端给的 u64 先转 Duration 溢出。
	seconds := expiresIn - 30
	if seconds > uint64(cap/time.Second) {
		return cap, nil
	}
	return min(time.Duration(seconds)*time.Second, cap), nil
}

type googleCallback struct {
	code string
	err  error
}

// 这里只判断成熟 HTTP 栈交回的请求目标；原始头的鸿蒙 C ABI 仍由原实现承接。
func googleCallbackRequest(request *http.Request, expectedState string) googleCallback {
	if request.Method != http.MethodGet || !strings.HasPrefix(request.RequestURI, "/") {
		return googleCallback{}
	}
	parsed, err := weburl.Parse("http://127.0.0.1" + request.RequestURI)
	if err != nil || parsed.Path() != "/callback" {
		return googleCallback{}
	}
	states := parsed.QueryValues("state")
	if len(states) != 1 || subtle.ConstantTimeCompare([]byte(states[0]), []byte(expectedState)) != 1 {
		return googleCallback{}
	}
	if len(parsed.QueryValues("error")) != 0 {
		return googleCallback{err: Cancelled}
	}
	codes := parsed.QueryValues("code")
	if len(codes) != 1 || validateGoogleLogin("challenge", codes[0]) != nil {
		return googleCallback{err: Unavailable}
	}
	return googleCallback{code: codes[0]}
}

func googleCallbackPage(outcome googleCallback) (int, string) {
	status, tone, icon, title, message := http.StatusNotFound, "neutral", "M4 8h8", "页面不存在", "这个地址只用于接收 Google 登录的回调。"
	switch {
	case outcome.code != "":
		status, tone, icon, title, message = http.StatusOK, "success", "M3.5 8.5l3 3 6-7", "已收到 Google 授权", "请回到水杉输入法，登录会在那里完成。"
	case outcome.err == Cancelled:
		status, title, message = http.StatusOK, "已取消 Google 登录", "请回到水杉输入法，需要时可以重新登录。"
	case outcome.err != nil:
		status, tone, icon, title, message = http.StatusOK, "warning", "M8 3.5v5.5M8 12.25v.25", "Google 登录未完成", "请回到水杉输入法重试。"
	}
	body := strings.NewReplacer("{{tone}}", tone, "{{icon}}", icon, "{{title}}", title, "{{message}}", message, "{{return}}", "").Replace(msime.GoogleCallbackTemplate)
	return status, body
}

func (s *Session) GoogleLoopbackChallenge(ctx context.Context, target string) (Challenge, error) {
	challenge, err := s.RequestCode(ctx, "google", target)
	if err != nil {
		return Challenge{}, err
	}
	if challenge.AuthorizationURL == nil {
		return Challenge{}, Unavailable
	}
	if _, err := googleAuthorizationState(*challenge.AuthorizationURL, target); err != nil {
		return Challenge{}, err
	}
	return challenge, nil
}
