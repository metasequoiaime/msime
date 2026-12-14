import { MirrorManifest } from "../SharedStateMirrorPolicy";

/** 键盘获得焦点时共享状态操作的顺序。 */
export type SharedStateSyncAction = "import" | "drain" | "publish";

export class SharedStateSyncPolicy {
  static readonly PREFERENCES_POLL_MS: number = 500;

  static keyboardActions(fullMode: boolean): SharedStateSyncAction[] {
    return fullMode ? ["import", "drain", "publish"] : ["import"];
  }

  static liveEntry(name: string, desktop: boolean): boolean {
    return name === "preferences" || name === "key-feedback" || (desktop && name === "skins");
  }

  /** 当前偏好、按键反馈和电脑端皮肤包内容的指纹；偏好指纹不包含修订号，皮肤包在选项未变时也可能被替换。 */
  static liveSettingsToken(manifest: MirrorManifest | null, desktop: boolean): string {
    if (manifest === null) return "";
    const preferences =
      manifest.entries.find((entry) => entry.name === "preferences")?.fingerprint ?? "";
    const feedback =
      manifest.entries.find((entry) => entry.name === "key-feedback")?.fingerprint ?? "";
    const skins = desktop
      ? (manifest.entries.find((entry) => entry.name === "skins")?.fingerprint ?? "")
      : "";
    return `${preferences}:${feedback}:${skins}`;
  }
}
