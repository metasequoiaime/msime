import { MirrorManifest } from "../SharedStateMirrorPolicy";

/** 键盘获得焦点时共享状态操作的顺序。 */
export type SharedStateSyncAction = "import" | "drain" | "publish";

export class SharedStateSyncPolicy {
  static readonly PREFERENCES_POLL_MS: number = 500;

  static keyboardActions(fullMode: boolean): SharedStateSyncAction[] {
    return fullMode ? ["import", "drain", "publish"] : ["import"];
  }

  static liveEntry(name: string, desktop: boolean): boolean {
    return name === "preferences" || (desktop && name === "skins");
  }

  /** 当前偏好和皮肤包内容的指纹，皮肤包在选项没有变化时也可能被替换。 */
  static liveSettingsToken(manifest: MirrorManifest | null, desktop: boolean): string {
    if (manifest === null) return "";
    const preferences =
      manifest.entries.find((entry) => entry.name === "preferences")?.fingerprint ?? "";
    const skins = desktop
      ? (manifest.entries.find((entry) => entry.name === "skins")?.fingerprint ?? "")
      : "";
    return `${preferences}:${skins}`;
  }
}
