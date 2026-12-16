import { communityModerationMessage } from "../community/community-helpers";
import { errorCode } from "../core/error-code";
import type { SettingsText } from "../settings/settings-language";

export function isAccountCancellation(error: unknown): boolean {
  if (errorCode(error) === "account_cancelled") return true;
  if (
    typeof DOMException !== "undefined" &&
    error instanceof DOMException &&
    error.name === "AbortError"
  )
    return true;
  if (!(error instanceof Error)) return false;
  const message = error.message.trim().toLowerCase();
  return (
    error.name === "AbortError" ||
    message === "cancelled" ||
    message === "the operation was aborted."
  );
}

export function accountMessage(error: unknown, text: SettingsText = (chinese) => chinese): string {
  const moderation = communityModerationMessage(error, text);
  if (moderation) return moderation;
  switch (errorCode(error)) {
    case "account_invalid":
      return text("填写的内容无效，请检查后重试。", "Check your information and try again.");
    case "account_unsupported_email_domain":
      return text(
        "该邮箱域名暂不支持邮箱验证码，请改用常用邮箱或手机号。",
        "Verification codes are unavailable for this email domain. Try a different email address or a phone number.",
      );
    case "account_avatar_invalid":
      return text(
        "请选择 1 MiB 以内的 PNG 或 JPEG 图片。",
        "Choose a PNG or JPEG image up to 1 MiB.",
      );
    case "account_unauthorized":
      return text("登录已失效，请重新登录。", "Your session expired. Sign in again.");
    case "account_conflict":
      return text(
        "云端设置已被其他设备更新，请刷新后重新确认。",
        "Another device updated your cloud settings. Refresh and confirm again.",
      );
    case "account_rate_limited":
      return text("操作过于频繁，请稍后再试。", "Too many requests. Try again later.");
    case "account_storage":
      return text(
        "无法安全读取登录状态，请检查设备安全设置。",
        "Could not read your sign-in status. Check your device security settings.",
      );
    case "account_cancelled":
      return text("操作已取消，请重试。", "The operation was cancelled. Try again.");
    case "account_network":
      return text(
        "网络连接失败，请检查网络后重试。",
        "Check your network connection and try again.",
      );
    case "account_recent_login_required":
      return text(
        "需要重新登录后再注销：请先退出登录，重新登录后再试。",
        "Account deletion requires a recent sign-in. Sign out, sign back in, and try again.",
      );
  }
  return text(
    "账号服务暂不可用，请稍后再试。",
    "The account service is temporarily unavailable. Try again later.",
  );
}
