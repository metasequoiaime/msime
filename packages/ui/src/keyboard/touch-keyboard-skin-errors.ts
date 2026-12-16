import { errorCode } from "../core/error-code";
import type { SettingsText } from "../settings/settings-language";

export function aiSkinMessage(error: unknown): string {
  switch (errorCode(error)) {
    case "ai_skin_invalid":
      return "AI 返回的皮肤设计或插画格式无效，请重新抽取。";
    case "ai_skin_cancelled":
      return "已取消这次抽卡。";
    case "ai_skin_busy":
      return "已有一次抽卡正在进行，请稍候。";
    case "account_unauthorized":
      return "请先登录，再来抽取皮肤。";
    case "account_rate_limited":
      return "请求过于频繁，请稍后再试。";
    default:
      return "AI 皮肤暂时不可用，请稍后重试。";
  }
}

const libraryNotices = new Map<string, [string, string]>([
  [
    "custom_skin_full",
    [
      "最多保存 12 套皮肤，请先删除不需要的设计。",
      "You can save up to 12 skins. Delete a design to make room.",
    ],
  ],
  ["custom_skin_invalid_name", ["请输入皮肤名称。", "Enter a skin name."]],
  [
    "custom_skin_duplicate_name",
    ["已经有同名皮肤，请换一个名称。", "A skin already has this name. Choose another name."],
  ],
  [
    "custom_skin_not_found",
    [
      "这套皮肤已在其他窗口中变更，请重新打开图库。",
      "This skin changed in another window. Reopen the library.",
    ],
  ],
  [
    "custom_skin_format",
    [
      "皮肤图库无法读取，原文件已保留。",
      "Could not read the skin library. The original file was kept.",
    ],
  ],
  [
    "library-save-failed",
    [
      "皮肤图库保存失败，请检查设备可用空间后重试。",
      "Could not save the skin library. Check the available storage and try again.",
    ],
  ],
  [
    "created",
    [
      "设计已保存到我的皮肤；保存页面设置后会应用到键盘。",
      "Design saved to My Skins. It applies when the settings are saved.",
    ],
  ],
  ["renamed", ["皮肤名称已更新。", "Skin renamed."]],
  ["updated", ["已用当前设计更新这套皮肤。", "Skin updated with the current design."]],
  ["deleted", ["已删除这套皮肤。", "Skin deleted."]],
  [
    "design-loaded",
    [
      "已载入设计；点击“使用皮肤”并保存页面设置后会应用到键盘。",
      "Design loaded. Choose Use skin and save the settings to apply it.",
    ],
  ],
  [
    "ai-design-loaded",
    [
      "AI 设计已载入；可以继续调整。保存页面设置后会应用到键盘。",
      "AI design loaded. You can keep editing it. It applies when the settings are saved.",
    ],
  ],
]);

/** 异步操作记录稳定状态，切换应用语言后使用当前文案。 */
export function libraryError(error: unknown): string {
  const code = errorCode(error);
  switch (code) {
    case "custom_skin_full":
    case "custom_skin_invalid_name":
    case "custom_skin_duplicate_name":
    case "custom_skin_not_found":
    case "custom_skin_format":
      return code;
    default:
      return "library-save-failed";
  }
}

export function skinLibraryNotice(notice: string, text: SettingsText): string {
  const labels = libraryNotices.get(notice);
  return labels ? text(...labels) : notice;
}
