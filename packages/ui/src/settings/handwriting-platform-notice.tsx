import type { SettingsText } from "./settings-language";

export type HandwritingPlatform = "ios" | "harmony" | "android";

/** Google ML Kit 的条款和数据披露；iOS 和 Android 用它识别手写。 */
export { handwritingSdkPrivacyUrl } from "./app-resources";

/** 各平台手写隐私文案的唯一一份：设置窗口的「手写输入」页在 `HandwritingSettingsSection` 里把它放进该平台的组。 */
export function handwritingPrivacyText(
  platform: HandwritingPlatform,
  text: SettingsText = (chinese) => chinese,
): string {
  switch (platform) {
    case "android":
      return "首次在 Android 键盘中切换到手写时，可能需要下载 Google ML Kit 中文手写模型。模型下载完成后可离线识别；笔迹和识别结果只用于当前输入，不会上传。Google ML Kit 可能发送性能及使用统计。";
    case "harmony":
      return text(
        "手写使用系统的文字识别能力，笔迹留在本机、不上传。设备未提供该能力时手写方案会明确提示，不会改用其他识别方式。",
        "Handwriting uses the system’s text recognition. Your strokes stay on this device. If system recognition is unavailable, the handwriting keyboard shows a notice.",
      );
    case "ios":
      return "首次在键盘中使用手写时下载中文模型，需要完全访问权限。下载后可离线识别，笔迹和识别结果不会上传。Google ML Kit 会发送性能及使用统计。";
  }
}
