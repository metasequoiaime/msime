import { errorCode } from "../core/error-code";
import { accountMessage } from "../account/account-errors";
import type { SettingsText } from "../settings/settings-language";

/** 只按稳定错误码显示原因，避免把原始负载中的账号或词条写进提示。 */
export function cloudDictionaryErrorMessage(
  error: unknown,
  fallback: string,
  text: SettingsText = (chinese) => chinese,
): string {
  const code = errorCode(error);
  if (code === "unavailable") return fallback;
  if (code === "account_conflict" || code === "conflict")
    return text(
      "云词库已被其他设备更新，请刷新后重试。",
      "Another device updated the cloud dictionary. Refresh and try again.",
    );
  if (code === "unauthorized" || code === "account_unauthorized")
    return text("登录已失效，请重新登录。", "Your session expired. Sign in again.");
  if (code === "timeout" || code === "account_timeout")
    return text(
      "云词库请求超时，请稍后重试。",
      "The cloud dictionary request timed out. Try again later.",
    );
  if (code === "account_rate_limited")
    return text(accountMessage(error), "Too many requests. Try again later.");
  if (code === "account_network")
    return text(accountMessage(error), "Check your network connection and try again.");
  if (code === "account_invalid")
    return text(accountMessage(error), "Check the values you entered and try again.");
  if (code?.startsWith("account_")) return text(accountMessage(error), fallback);
  return fallback === "无法访问云词库服务，请确认 provider 已连接"
    ? text("云词库请求失败，请稍后重试。", "The cloud dictionary request failed. Try again later.")
    : fallback;
}
