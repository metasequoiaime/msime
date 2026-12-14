import type { InputScheme } from "../core/input-scheme";

export function platformOsName(platform: string): string {
  switch (platform) {
    case "macos":
      return "macOS";
    case "windows":
      return "Windows";
    case "harmony":
      return "HarmonyOS";
    case "ios":
      return "iOS";
    case "android":
      return "Android";
    default:
      return "Linux";
  }
}

/**
 * 鸿蒙系设备自报的系统显示名：宿主只在没有 HMS 的非华为设备（KaihongOS 等）上把 `os_name` 报成 OpenHarmony，
 * 华为渠道报 HarmonyOS（可以不填，缺省按平台名）。
 */
export function harmonyOsName(host?: { os_name?: string }): string {
  return host?.os_name ?? platformOsName("harmony");
}

/**
 * 设备是不是带 HMS 的华为鸿蒙设备。非华为的 OpenHarmony 设备没有华为账号服务和系统语音识别（CoreSpeechKit），
 * 设置页据此把写死的「HarmonyOS」换成系统名，并收起只属于华为设备的入口。
 */
export function harmonyIsHuawei(host?: { os_name?: string }): boolean {
  return harmonyOsName(host) === platformOsName("harmony");
}

export function schemeTitle(scheme: InputScheme): string {
  switch (scheme) {
    case "quanpin":
      return "全拼";
    case "shuangpin":
      return "双拼";
    case "wubi":
      return "五笔";
    case "japanese":
      return "日语";
    case "korean":
      return "韩语";
    case "cantonese":
      return "粤拼";
    case "zhuyin":
      return "注音";
    case "vietnamese":
      return "越南语";
    case "tibetan":
      return "藏文";
    case "stroke":
      return "笔画";
    default: {
      const unhandled: never = scheme;
      return unhandled;
    }
  }
}
