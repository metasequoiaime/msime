import {
  FourteenKeyLetterWidthMode,
  fourteenKeyLetterWidthMode,
} from "../input/FourteenKeyLetterWidths";

interface PreferenceSnapshot {
  revision: number;
  preferences: Record<string, Object>;
}

interface PreferenceReply {
  ok: boolean;
  value?: PreferenceSnapshot;
}

export type LetterWidthSettingsError = "" | "read" | "save";

export interface LetterWidthSettingsState {
  mode: FourteenKeyLetterWidthMode;
  doubleSpacePeriod: boolean;
  ready: boolean;
  error: LetterWidthSettingsError;
}

/** 原生控件每次保存都从共享快照改一个字段，用修订号保护并发修改。 */
export class LetterWidthSettings {
  constructor(
    private load: () => string,
    private save: (revision: number, document: string) => string,
  ) {}

  private snapshot(reply: string): PreferenceSnapshot {
    const parsed: PreferenceReply = JSON.parse(reply) as PreferenceReply;
    const value: PreferenceSnapshot | undefined = parsed.value;
    if (
      parsed.ok !== true ||
      value === undefined ||
      value === null ||
      !Number.isSafeInteger(value.revision) ||
      value.revision < 0 ||
      typeof value.preferences !== "object" ||
      value.preferences === null ||
      Array.isArray(value.preferences)
    ) {
      throw new Error("preferences_unavailable");
    }
    return value;
  }

  private state(snapshot: PreferenceSnapshot): LetterWidthSettingsState {
    return {
      mode: fourteenKeyLetterWidthMode(snapshot.preferences["touch_fourteen_key_letter_widths"]),
      doubleSpacePeriod: snapshot.preferences["touch_space_double_tap_period"] === true,
      ready: true,
      error: "",
    };
  }

  read(): LetterWidthSettingsState {
    try {
      return this.state(this.snapshot(this.load()));
    } catch {
      return { mode: "equal", doubleSpacePeriod: false, ready: false, error: "read" };
    }
  }

  write(mode: FourteenKeyLetterWidthMode): LetterWidthSettingsState {
    return this.update("touch_fourteen_key_letter_widths", mode);
  }

  writeDoubleSpacePeriod(enabled: boolean): LetterWidthSettingsState {
    return this.update("touch_space_double_tap_period", enabled);
  }

  private update(field: string, value: Object): LetterWidthSettingsState {
    try {
      const snapshot: PreferenceSnapshot = this.snapshot(this.load());
      snapshot.preferences[field] = value;
      return this.state(this.snapshot(this.save(snapshot.revision, JSON.stringify(snapshot))));
    } catch {
      const current: LetterWidthSettingsState = this.read();
      current.error = "save";
      return current;
    }
  }
}
