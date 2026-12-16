export type QuanpinAutocorrectKey =
  "autocorrect_neighbor" | "autocorrect_transposition" | "autocorrect_missing" | "autocorrect_extra";

export interface QuanpinAutocorrectValues {
  autocorrect_neighbor: boolean;
  autocorrect_transposition: boolean;
  autocorrect_missing: boolean;
  autocorrect_extra: boolean;
}

interface QuanpinAutocorrectPatch {
  autocorrect_neighbor?: boolean;
  autocorrect_transposition?: boolean;
  autocorrect_missing?: boolean;
  autocorrect_extra?: boolean;
}

interface PreferenceValues {
  quanpin?: QuanpinAutocorrectPatch;
}

interface PreferencesSnapshot {
  format_version: number;
  revision: number;
  preferences: PreferenceValues;
}

interface PreferencesReply {
  ok: boolean;
  value?: PreferencesSnapshot;
  error?: string;
}

interface AutocorrectEdit {
  key: QuanpinAutocorrectKey;
  enabled: boolean;
}

interface AutocorrectRequest {
  quanpin: QuanpinAutocorrectPatch;
  edit?: AutocorrectEdit;
}

interface AutocorrectProjection {
  effective: QuanpinAutocorrectValues;
  patch: QuanpinAutocorrectPatch;
}

interface AutocorrectReply {
  ok: boolean;
  value?: AutocorrectProjection;
}

export interface QuanpinAutocorrectBridge {
  loadPreferences(): string;
  savePreferences(revision: number, document: string): string;
  plan(request: string): string;
}

export type QuanpinAutocorrectMessage = "" | "read" | "conflict" | "save";

export class QuanpinAutocorrectSettings {
  values: QuanpinAutocorrectValues | undefined;
  message: QuanpinAutocorrectMessage = "";

  constructor(private bridge: QuanpinAutocorrectBridge) {}

  private snapshot(): PreferencesSnapshot {
    const reply = JSON.parse(this.bridge.loadPreferences()) as PreferencesReply;
    if (!reply.ok || reply.value === undefined || reply.value.format_version !== 1 ||
        !Number.isSafeInteger(reply.value.revision) || reply.value.revision < 0) {
      throw new Error("invalid preferences snapshot");
    }
    return reply.value;
  }

  private plan(snapshot: PreferencesSnapshot, edit?: AutocorrectEdit): AutocorrectProjection {
    const request: AutocorrectRequest = { quanpin: snapshot.preferences.quanpin ?? {} };
    if (edit !== undefined) request.edit = edit;
    const reply = JSON.parse(this.bridge.plan(JSON.stringify(request))) as AutocorrectReply;
    if (!reply.ok || reply.value === undefined) throw new Error("invalid autocorrect response");
    const values = reply.value.effective;
    if (typeof values.autocorrect_neighbor !== "boolean" ||
        typeof values.autocorrect_transposition !== "boolean" ||
        typeof values.autocorrect_missing !== "boolean" ||
        typeof values.autocorrect_extra !== "boolean") {
      throw new Error("invalid autocorrect values");
    }
    return reply.value;
  }

  load(): void {
    this.values = undefined;
    this.message = "";
    try {
      this.values = this.plan(this.snapshot()).effective;
    } catch {
      this.message = "read";
    }
  }

  set(key: QuanpinAutocorrectKey, enabled: boolean): void {
    if (this.values === undefined) return;
    let status: QuanpinAutocorrectMessage = "";
    try {
      const snapshot = this.snapshot();
      const patch = this.plan(snapshot, { key, enabled }).patch;
      const current = snapshot.preferences.quanpin ?? {};
      if (patch.autocorrect_neighbor !== undefined) current.autocorrect_neighbor = patch.autocorrect_neighbor;
      if (patch.autocorrect_transposition !== undefined) current.autocorrect_transposition = patch.autocorrect_transposition;
      if (patch.autocorrect_missing !== undefined) current.autocorrect_missing = patch.autocorrect_missing;
      if (patch.autocorrect_extra !== undefined) current.autocorrect_extra = patch.autocorrect_extra;
      snapshot.preferences.quanpin = current;
      const reply = JSON.parse(
        this.bridge.savePreferences(snapshot.revision, JSON.stringify(snapshot)),
      ) as PreferencesReply;
      if (!reply.ok || reply.value === undefined) status = reply.error === "conflict" ? "conflict" : "save";
    } catch {
      status = "save";
    }
    // 冲突时沿用现有鸿蒙原生设置页约定，回读最新配置和提示。
    this.load();
    if (status !== "" && this.values !== undefined) this.message = status;
  }
}
