import { utf8ByteLength } from "../core/text";
import type { SettingsText } from "./settings-language";

export function tencentCredentialIssue(
  secretId: string,
  secretKey: string,
  region: string,
  text: SettingsText = (chinese) => chinese,
): string {
  if (secretId.length > 4096 || secretKey.length > 4096)
    return text("凭据过长。", "The credentials are too long.");
  if (secretId && !/^[A-Za-z0-9_-]+$/.test(secretId)) {
    return text(
      "SecretId 只能包含字母、数字、下划线和连字符。",
      "SecretId may contain only letters, digits, underscores, and hyphens.",
    );
  }
  // eslint-disable-next-line no-control-regex
  if (/[\u0000-\u001f\u007f]/.test(secretKey))
    return text("SecretKey 不能包含控制字符。", "SecretKey cannot contain control characters.");
  if (region.length > 64) return text("地域过长。", "The region is too long.");
  if (region && !/^[A-Za-z0-9-]+$/.test(region)) {
    return text(
      "地域只能包含字母、数字和连字符。",
      "A region may contain only letters, digits, and hyphens.",
    );
  }
  return "";
}

export function translationEndpointIssue(
  endpoint: string,
  text: SettingsText = (chinese) => chinese,
): string {
  if (!endpoint) return text("请填写完整的接口地址。", "Enter the full endpoint URL.");
  if (utf8ByteLength(endpoint) > 2048)
    return text("接口地址过长。", "The endpoint URL is too long.");
  // eslint-disable-next-line no-control-regex
  if (/[\u0000-\u001f\u007f]/.test(endpoint))
    return text(
      "接口地址不能包含控制字符。",
      "The endpoint URL cannot contain control characters.",
    );
  let parsed: URL;
  try {
    parsed = new URL(endpoint);
  } catch {
    return text(
      "请填写以 http:// 或 https:// 开头的完整接口地址。",
      "Enter a full endpoint URL beginning with http:// or https://.",
    );
  }
  if (parsed.username || parsed.password || parsed.hash || !parsed.hostname) {
    return text(
      "接口地址不能包含凭据或片段。",
      "The endpoint URL cannot contain credentials or a fragment.",
    );
  }
  if (parsed.protocol === "https:") return "";
  if (
    parsed.protocol === "http:" &&
    ["localhost", "127.0.0.1", "[::1]"].includes(parsed.hostname)
  ) {
    return "";
  }
  if (parsed.protocol !== "http:") {
    return text(
      "请填写以 http:// 或 https:// 开头的完整接口地址。",
      "Enter a full endpoint URL beginning with http:// or https://.",
    );
  }
  return text(
    "远程翻译服务必须使用 HTTPS；HTTP 仅支持本机回环地址。",
    "Use HTTPS for remote translation services. HTTP is available for loopback addresses only.",
  );
}

/** DeepL 官方 API 的两个主机，与 crates/client-core/src/translation.rs 的 `is_deepl_api_endpoint` 一致，两边都按 shared/contracts/custom-translation/cases.json 的用例核对。 */
const DEEPL_API_HOSTS = ["api.deepl.com", "api-free.deepl.com"];

/** 地址是否指向 DeepL 官方 API：https、默认端口、主机名恰好是 `api.deepl.com` 或 `api-free.deepl.com`。共享层对这种地址改用 DeepL 的请求格式。 */
export function isDeepLApiEndpoint(endpoint: string): boolean {
  let parsed: URL;
  try {
    parsed = new URL(endpoint.trim());
  } catch {
    return false;
  }
  return (
    parsed.protocol === "https:" && parsed.port === "" && DEEPL_API_HOSTS.includes(parsed.hostname)
  );
}

/** 自定义翻译的 API Key 问题：DeepL 官方地址没有密钥时共享层不构造请求，键盘不会发出翻译，所以要在设置页说出来，而不是保存后静默没有释义。 */
export function customTranslationKeyIssue(
  endpoint: string,
  apiKey: string,
  text: SettingsText = (chinese) => chinese,
): string {
  if (isDeepLApiEndpoint(endpoint) && !apiKey.trim()) {
    return text(
      "DeepL 官方 API 需要填写 Auth Key；留空时不会发出翻译请求。",
      "Enter a DeepL Auth Key to send translation requests to the official API.",
    );
  }
  return "";
}
