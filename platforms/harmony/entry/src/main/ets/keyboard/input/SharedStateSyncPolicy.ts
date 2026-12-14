import { MirrorManifest } from "../SharedStateMirrorPolicy";

/** 键盘获得焦点时共享状态操作的顺序。 */
export type SharedStateSyncAction = "import" | "drain" | "publish";

const liveEntries: readonly string[] = ["preferences", "key-feedback"];

export class SharedStateSyncPolicy {
  static readonly PREFERENCES_POLL_MS: number = 500;

  static keyboardActions(fullMode: boolean): SharedStateSyncAction[] {
    return fullMode ? ["import", "drain", "publish"] : ["import"];
  }

  static liveEntry(name: string): boolean {
    return liveEntries.includes(name);
  }

  /** 偏好指纹不包含修订号。按键反馈单独存放，也需要让已显示的键盘看到变化。 */
  static liveSettingsToken(manifest: MirrorManifest | null): string {
    return liveEntries
      .map((name) => manifest?.entries.find((entry) => entry.name === name)?.fingerprint ?? "")
      .join(":");
  }
}
