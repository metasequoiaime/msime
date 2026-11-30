package account

import (
	"context"
	"errors"
	"strconv"

	"github.com/nsgo-dev/nsgo/core"

	"msime/settings-nsgo/internal/pages/account/locales"
	"msime/settings-nsgo/internal/pages/community/skins/kit"
	"msime/settings-nsgo/internal/rust"
)

// Cancelled reports whether err is a cancelled operation, which says nothing (isAccountCancellation): account_cancelled, or the page's own context ending.
func Cancelled(err error) bool {
	return kit.Code(err) == "account_cancelled" || errors.Is(err, context.Canceled) || rust.IsCode(err, rust.CodeCancelled)
}

// retryAfter is the Retry-After seconds a refusal carries, 0 without them.
func retryAfter(err error) uint64 {
	var e *rust.Error
	if !errors.As(err, &e) {
		return 0
	}
	n, _ := e.Uint("retry_after_seconds")
	return n
}

// Wait says a Retry-After in seconds, minutes or hours, rounded up, as iOS and Android do (AccountFailureText.duration).
func Wait(cx *core.Scope, seconds uint64) string {
	switch {
	case seconds < 60:
		return locales.WaitSeconds(cx, strconv.FormatUint(max(1, seconds), 10))
	case seconds < 3600:
		return locales.WaitMinutes(cx, strconv.FormatUint((seconds+59)/60, 10))
	}
	return locales.WaitHours(cx, strconv.FormatUint((seconds+3599)/3600, 10))
}

// Message words an account failure (accountMessage): the moderation refusals first, then the account codes; a rate limit says how long to wait when the service said. Anything else, including a settings write that lost a race, is the service being unavailable.
func Message(cx *core.Scope, err error) string {
	if m := kit.ModerationMessage(cx, err); m != "" {
		return m
	}
	switch kit.Code(err) {
	case "account_invalid":
		return locales.ErrInvalid(cx)
	case "account_unsupported_email_domain":
		return locales.ErrEmailDomain(cx)
	case "account_avatar_invalid":
		return locales.ErrAvatarInvalid(cx)
	case "account_unauthorized":
		return locales.ErrUnauthorized(cx)
	case "account_conflict":
		return locales.ErrConflict(cx)
	case "account_rate_limited":
		if s := retryAfter(err); s > 0 {
			return locales.ErrRateLimitedFor(cx, Wait(cx, s))
		}
		return locales.ErrRateLimited(cx)
	case "account_storage":
		return locales.ErrStorage(cx)
	case "account_cancelled":
		return locales.ErrCancelled(cx)
	case "account_network":
		return locales.ErrNetwork(cx)
	case "account_recent_login_required":
		return locales.ErrRecentLogin(cx)
	}
	return locales.ErrUnavailable(cx)
}

// QQMessage words a failed binding (qqLinkMessage); the rest are the account's.
func QQMessage(cx *core.Scope, err error) string {
	switch kit.Code(err) {
	case "account_invalid":
		return locales.QqInvalid(cx)
	case "account_qq_link_code_not_found":
		return locales.QqNotFound(cx)
	case "account_qq_link_limit":
		return locales.QqLimit(cx)
	case "account_rate_limited":
		if s := retryAfter(err); s > 0 {
			return locales.QqRateLimitedFor(cx, Wait(cx, s))
		}
		return locales.QqRateLimited(cx)
	}
	return Message(cx, err)
}
