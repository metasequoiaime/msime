/**
 * Engine 的诊断是英文原文（crates/engine/src/diagnostics.rs），两张表与 Android 的 InputDiagnosticPolicy.java 逐条相同。
 *
 * 这一组说的是「未能保存学习、调频或排位」：按键本身已经完成，用户做不了什么，不占候选条。
 */
const SILENT: Set<string> = new Set<string>([
  "English word could not be learned.",
  "Unable to persist candidate frequency adjustment.",
  "English candidate frequency could not be persisted.",
  "Unable to persist the pinned candidate.",
  "Unable to persist candidate removal.",
  "Unable to persist candidate position.",
  "Unable to persist the composed phrase.",
  "Unable to persist the selected sentence.",
  "Typo correction could not be persisted.",
  "Autocorrect preference could not be persisted.",
  "Unable to persist the pick transition.",
  "Unable to persist personal context.",
  "Unable to persist nine-key candidate frequency adjustment.",
  "Unable to persist nine-key candidate removal.",
  "Unable to persist nine-key candidate position.",
]);

/** 本地模式的数据不可用：换成中文说明。 */
const CHINESE: Map<string, string> = new Map<string, string>([
  ["Quick phrase database is unavailable.", "快捷短语数据不可用"],
  ["Quick phrase database could not be queried.", "快捷短语查询失败"],
  ["Emoji database is unavailable.", "表情数据不可用"],
  ["Emoji database could not be queried.", "表情查询失败"],
  ["Kaomoji database is unavailable.", "颜文字数据不可用"],
  ["Kaomoji database could not be queried.", "颜文字查询失败"],
  ["Super-jianpin database is unavailable.", "超级简拼数据不可用"],
  ["Super-jianpin database could not be queried.", "超级简拼查询失败"],
]);

/**
 * Bounds transient Engine diagnostics before they reach the keyboard surface, ported from
 * platforms/android/java/app/msime/android/policy/InputDiagnosticPolicy.java.
 */
export class InputDiagnosticPolicy {
  static readonly DISMISS_DELAY_MILLIS: number = 4000;
  static readonly MAX_LENGTH: number = 1024;

  static normalize(value: string | null): string {
    if (value === null) {
      return "";
    }
    const normalized: string = value.trim();
    if (normalized.length === 0 || SILENT.has(normalized)) {
      return "";
    }
    const chinese: string | undefined = CHINESE.get(normalized);
    if (chinese !== undefined) {
      return chinese;
    }
    if (normalized.length <= InputDiagnosticPolicy.MAX_LENGTH) {
      return normalized;
    }
    let end: number = InputDiagnosticPolicy.MAX_LENGTH - 1;
    // 避免截断 emoji 时把孤立的高代理项带入诊断提示。
    if (
      end > 0 &&
      normalized.charCodeAt(end - 1) >= 0xd800 &&
      normalized.charCodeAt(end - 1) <= 0xdbff
    ) {
      end -= 1;
    }
    return normalized.substring(0, end) + "…";
  }

  static visible(value: string | null): boolean {
    return InputDiagnosticPolicy.normalize(value).length > 0;
  }
}
