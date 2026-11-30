package kit

import (
	"github.com/nsgo-dev/nsgo/core"

	"msime/settings-nsgo/internal/pages/community/skins/kit/locales"
)

// The community pages never show the server's text: every refusal comes back as a code and is worded here, the same on every page and host (community-helpers.ts).

// ModerationMessage words the refusals the user must act on: screened content, screening down, a banned account; "" for anything else.
func ModerationMessage(cx *core.Scope, err error) string {
	switch Code(err) {
	case "community_blocked_content", "account_blocked_content":
		return locales.BlockedContent(cx)
	case "community_screening_unavailable", "account_screening_unavailable":
		return locales.ScreeningUnavailable(cx)
	case "community_account_banned", "account_banned":
		return locales.AccountBanned(cx)
	}
	return ""
}

// status words the HTTP-status codes, with a page's own sentence for some; "" when the code is not one of them.
func status(cx *core.Scope, err error, overrides map[string]string) string {
	code := Code(err)
	if s, ok := overrides[code]; ok {
		return s
	}
	switch code {
	case "community_forbidden":
		return locales.StatusForbidden(cx)
	case "community_unauthorized":
		return locales.StatusUnauthorized(cx)
	case "community_not_found":
		return locales.StatusNotFound(cx)
	case "community_cancelled":
		return locales.StatusCancelled(cx)
	case "community_storage":
		return locales.StatusStorage(cx)
	case "community_conflict":
		return locales.StatusConflict(cx)
	case "community_rate_limited":
		return locales.StatusRateLimited(cx)
	case "community_invalid":
		return locales.StatusInvalid(cx)
	}
	return ""
}

// KeyboardSkinMessage words a keyboard skin gallery failure (communitySkinMessage).
func KeyboardSkinMessage(cx *core.Scope, err error) string {
	if m := ModerationMessage(cx, err); m != "" {
		return m
	}
	if m := status(cx, err, map[string]string{
		"community_unauthorized": locales.SkinUnauthorized(cx),
		"community_forbidden":    locales.SkinForbidden(cx),
		"community_invalid":      locales.SkinInvalidSearch(cx),
	}); m != "" {
		return m
	}
	switch Code(err) {
	case "community_skin_library_full":
		return locales.SkinLibraryFull(cx)
	case "community_skin_invalid_name":
		return locales.SkinInvalidName(cx)
	case "community_skin_duplicate_name":
		return locales.SkinDuplicateName(cx)
	case "community_trial_format":
		return locales.SkinTrialFormat(cx)
	}
	return locales.Unavailable(cx)
}

// KeyboardPublishMessage words a failed keyboard skin publication (communitySkinPublishMessage).
func KeyboardPublishMessage(cx *core.Scope, err error) string {
	if m := ModerationMessage(cx, err); m != "" {
		return m
	}
	switch Code(err) {
	case "community_unauthorized":
		return locales.PublishUnauthorized(cx)
	case "community_forbidden":
		return locales.PublishForbidden(cx)
	case "community_conflict":
		return locales.StatusConflict(cx)
	case "community_invalid":
		return locales.PublishInvalid(cx)
	case "community_rate_limited":
		return locales.PublishRateLimited(cx)
	case "community_not_found":
		return locales.PublishNotFound(cx)
	case "community_cancelled":
		return locales.PublishCancelled(cx)
	}
	return locales.PublishFailed(cx)
}

// CandidateSkinMessage words a candidate skin gallery or publish dialog failure (candidateSkinMessage). The specific wording comes from the local package codes the host checks before uploading; publishing picks the sentence for a community_invalid publish, which only the server could check.
func CandidateSkinMessage(cx *core.Scope, err error, publishing bool) string {
	if m := ModerationMessage(cx, err); m != "" {
		return m
	}
	overrides := map[string]string{
		"community_forbidden":    locales.CandidateForbidden(cx),
		"community_conflict":     locales.CandidateConflict(cx),
		"community_rate_limited": locales.CandidateRateLimited(cx),
	}
	if publishing {
		overrides["community_invalid"] = locales.CandidateInvalidPublish(cx)
	}
	if m := status(cx, err, overrides); m != "" {
		return m
	}
	switch Code(err) {
	case "candidate_skin_package":
		return locales.CandidatePackage(cx)
	case "candidate_skin_file_type":
		return locales.CandidateFileType(cx)
	case "candidate_skin_file_path":
		return locales.CandidateFilePath(cx)
	case "candidate_skin_too_large":
		return locales.CandidateTooLarge(cx)
	case "candidate_skin_image_invalid":
		return locales.CandidateImageInvalid(cx)
	case "candidate_skin_license_required":
		return locales.CandidateLicenseRequired(cx)
	case "candidate_skin_preview_required":
		return locales.CandidatePreviewRequired(cx)
	case "candidate_skin_exists":
		return locales.CandidateExists(cx)
	case "storage":
		return locales.CandidateStorage(cx)
	}
	return locales.Unavailable(cx)
}

// BlockMessage words a failed block (communityBlockMessage); "" for community_cancelled, which says nothing. blocking is the 屏蔽 step, where community_invalid can only be one's own work and community_conflict the limit.
func BlockMessage(cx *core.Scope, err error, blocking bool) string {
	switch code := Code(err); {
	case code == "community_cancelled":
		return ""
	case code == "community_unauthorized":
		return locales.BlockSignIn(cx)
	case blocking && code == "community_invalid":
		return locales.BlockSelf(cx)
	case blocking && code == "community_conflict":
		return locales.BlockLimit(cx)
	}
	if m := ModerationMessage(cx, err); m != "" {
		return m
	}
	if m := status(cx, err, nil); m != "" {
		return m
	}
	return locales.Unavailable(cx)
}
