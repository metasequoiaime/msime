import { errorCode } from "../core/error-code";
import type { SettingsText } from "./settings-language";
import type { CloudClipboardAction, CloudClipboardResponse } from "../keyboard/panel-client";

/** One cloud clipboard request, the same actions the 云剪贴板 panel sends, issued by a host for the settings window itself. */
export type CloudClipboardRequest = (
  action: CloudClipboardAction,
) => Promise<CloudClipboardResponse>;

/** The longest text the cloud clipboard stores, counted in UTF-16 code units the way the server counts it. */
export const CLOUD_CLIPBOARD_MAX_UTF16 = 4000;
export const CLOUD_CLIPBOARD_SIGNED_OUT = "登录水杉账号后可在设备间同步剪贴板";
export const CLOUD_CLIPBOARD_DISABLED = "云剪贴板未开启";
export const CLOUD_CLIPBOARD_UNAVAILABLE = "云剪贴板服务暂不可用，请稍后重试";
/** 自建中继以 401 拒绝了令牌。中继没有登录这回事，要用户在设置里换一个令牌。 */
export const CLOUD_CLIPBOARD_RELAY_UNAUTHORIZED =
  "自建中继拒绝了令牌（或 WebDAV 网盘拒绝了账号、应用密码），请在设置的「剪贴板」页检查";
/** 用户在原生设置里改用了自建中继，而这个页面只能经水杉账号收发（iOS、Android 的 Tauri 工程）。宿主因此拒绝，内容不会发往水杉账号。 */
export const CLOUD_CLIPBOARD_RELAY_UNSUPPORTED =
  "云剪贴板已改用自建中继或 WebDAV 网盘，这个页面还不能经它们收发，内容不会发到水杉账号";
export const CLOUD_CLIPBOARD_PENDING =
  "本设备还没有获准使用云剪贴板：请打开云剪贴板查看本设备的核对码，再到一台已在使用云剪贴板的设备上点「允许」";

/** 这个窗口现在能不能发到云剪贴板：只有账号已登录（或配置了中继）、服务端报告云剪贴板已开启、本设备持有剪贴板密钥时才是 `ready`。`pending` 表示本设备在等另一台设备批准；`relay_unauthorized` 表示自建中继拒绝了令牌；`relay_unsupported` 表示配置了中继，而这个宿主只能经水杉账号收发。 */
export type CloudClipboardAvailability =
  | "checking"
  | "ready"
  | "signed_out"
  | "relay_unauthorized"
  | "relay_unsupported"
  | "disabled"
  | "pending"
  | "unavailable";

/** 解读一次失败的请求：账号未授权算未登录（或会话已过期）；中继令牌被拒单独算一种，因为登录也没用；端到端加密的错误码分别对应本设备待批准和云剪贴板已关闭；其余都算服务访问不了。 */
export function cloudClipboardFailure(
  error: unknown,
):
  | "signed_out"
  | "relay_unauthorized"
  | "relay_unsupported"
  | "pending"
  | "disabled"
  | "unavailable" {
  const code = errorCode(error);
  // 必须在下面按 `_unauthorized` 归为未登录之前认出来：中继的令牌被拒和水杉账号无关。
  if (code === "relay_unauthorized") return "relay_unauthorized";
  if (code === "relay_unsupported") return "relay_unsupported";
  if (code === "unauthorized" || code?.endsWith("_unauthorized")) return "signed_out";
  if (code === "clipboard_device_pending") return "pending";
  if (code === "clipboard_sync_disabled") return "disabled";
  return "unavailable";
}

/** 云剪贴板请求失败时给用户看的一句话：驱动给出的错误码各有说明，其余用调用方的 `fallback`。 */
export function cloudClipboardErrorMessage(
  error: unknown,
  fallback: string,
  text: SettingsText = (chinese) => chinese,
): string {
  switch (errorCode(error)) {
    case "clipboard_device_pending":
      return text(
        CLOUD_CLIPBOARD_PENDING,
        "This device is waiting for approval. Open Cloud Clipboard to see its verification code, then approve it on an existing device.",
      );
    case "clipboard_sync_disabled":
      return text(CLOUD_CLIPBOARD_DISABLED, "Cloud Clipboard is off.");
    case "clipboard_key_conflict":
      return text(
        "另一台设备刚刚更换了云剪贴板密钥，请刷新后重试",
        "Another device changed the Cloud Clipboard key. Refresh and try again.",
      );
    case "clipboard_device_limit":
      return text(
        "这个账号登记的设备已达上限，请先移除不再使用的设备",
        "This account has reached its device limit. Remove a device you no longer use.",
      );
    case "not_found":
      return text(
        "这台设备已不在列表里，请刷新后再试",
        "This device is no longer in the list. Refresh and try again.",
      );
    case "account_unauthorized":
    case "unauthorized":
      return text(
        CLOUD_CLIPBOARD_SIGNED_OUT,
        "Sign in to your Metasequoia account to sync your clipboard across devices.",
      );
    case "relay_unauthorized":
      return text(
        CLOUD_CLIPBOARD_RELAY_UNAUTHORIZED,
        "The relay or WebDAV server rejected the credentials. Check them in Clipboard settings.",
      );
    case "relay_unsupported":
      return text(
        CLOUD_CLIPBOARD_RELAY_UNSUPPORTED,
        "This app cannot send or receive items through your configured relay or WebDAV server. No items were sent to your Metasequoia account.",
      );
    case "relay_not_configured":
      return text(
        "自建中继或 WebDAV 网盘的设置无效，请在设置的「剪贴板」页重新填写",
        "The relay or WebDAV configuration is invalid. Update it in Clipboard settings.",
      );
    case "relay_unavailable":
      return text(
        "连不上自建中继或 WebDAV 网盘，请确认地址正确、网络可用，稍后重试",
        "Cannot reach the relay or WebDAV server. Check the address and network connection, then try again.",
      );
    case "webdav_rate_limited":
      return text(
        "WebDAV 网盘暂时限制了请求次数（坚果云免费账号每 30 分钟 600 次，与其他应用共用），请稍后再试",
        "The server rate limit was reached. Jianguoyun free accounts share 600 requests per 30 minutes across apps. Try again later.",
      );
    case "webdav_rollback":
      return text(
        "网盘上的云剪贴板记录比这台设备读到过的旧，或者被改动过，已停止同步。若是你自己清理过网盘文件夹，请在设置的「剪贴板」页重新测试连接并保存",
        "Sync stopped because the server returned an older or modified clipboard history. If you cleared the folder yourself, test the connection and save again in Clipboard settings.",
      );
    case "webdav_unsupported":
      return text(
        "这个网盘不支持云剪贴板需要的文件操作，请在设置的「剪贴板」页换一个 WebDAV 服务",
        "The server does not support the required file operations. Choose another WebDAV service in Clipboard settings.",
      );
    case "clipboard_full":
      return text(
        "云剪贴板的 50 条都已置顶，取消置顶或删除几条后再发送",
        "All 50 entries are pinned. Unpin or delete an entry before sending another.",
      );
    case "relay_storage":
      return text(
        "无法读写本机保存的中继密钥或网盘缓存，请检查数据目录的权限",
        "Cannot access the local relay key or WebDAV cache. Check the permissions on the data directory.",
      );
  }
  return fallback;
}

/** The note shown for an availability that blocks sending; `undefined` when there is nothing to explain. */
export function cloudClipboardAvailabilityNote(
  availability: CloudClipboardAvailability,
): string | undefined {
  switch (availability) {
    case "signed_out":
      return CLOUD_CLIPBOARD_SIGNED_OUT;
    case "relay_unauthorized":
      return CLOUD_CLIPBOARD_RELAY_UNAUTHORIZED;
    case "relay_unsupported":
      return CLOUD_CLIPBOARD_RELAY_UNSUPPORTED;
    case "disabled":
      return CLOUD_CLIPBOARD_DISABLED;
    case "pending":
      return CLOUD_CLIPBOARD_PENDING;
    case "unavailable":
      return CLOUD_CLIPBOARD_UNAVAILABLE;
  }
  return undefined;
}
