export interface WebDavConnection {
  url: string;
  username: string;
  password: string;
}

export interface WebDavConfiguration {
  revision: number;
  configured: boolean;
  url: string;
  username: string;
  password_saved: boolean;
}

export interface WebDavDeviceStatus {
  device_id: string | null;
  approved: boolean;
  code: string | null;
}

export interface WebDavDevice {
  device_id: string;
  name: string;
  code: string;
  approved: boolean;
  current: boolean;
}

export interface WebDavDevices {
  code: string;
  status: string;
  devices: WebDavDevice[];
}

export interface WebDavSyncReport {
  downloaded: boolean;
  uploaded: boolean;
  conflicts: string[];
}

export interface WebDavScheduledSync {
  network: boolean;
  report: { Ok?: WebDavSyncReport; Err?: string } | null;
}

export interface WebDavAction {
  operation: string;
  expected_revision?: number;
  keep_password?: boolean;
  device_id?: string;
  trigger?: string;
}

export interface WebDavCall {
  action: WebDavAction;
  config?: WebDavConnection;
  createIdentity?: boolean;
}

export interface WebDavReply<T> {
  ok: boolean;
  value?: T;
  error?: string;
}

interface Snapshot {
  preferences?: Record<string, Object>;
}

interface PreferencesReply {
  ok: boolean;
  value?: PreferencesValue;
}

interface PreferencesValue extends Snapshot {
  snapshot?: Snapshot;
}

export class WebDavSettingsSync {
  static readonly CONNECTION_KEY: string = "settings_sync_webdav";

  static request(directory: string, call: WebDavCall): string {
    return JSON.stringify({
      preferences_directory: directory,
      config: call.config,
      device_name: "鸿蒙设备",
      create_identity: call.createIdentity === true && call.action.operation === "devices",
      action: call.action,
    });
  }

  static needsNetwork(operation: string): boolean {
    return operation !== "configuration" && operation !== "configure" && operation !== "status";
  }

  static configurationCall(saved: WebDavConfiguration, draft: WebDavConnection): WebDavCall {
    return {
      action: {
        operation: "configure",
        expected_revision: saved.revision,
        keep_password:
          saved.password_saved &&
          draft.password.length === 0 &&
          draft.url === saved.url &&
          draft.username === saved.username,
      },
      config: draft,
    };
  }

  static read<T>(text: string): WebDavReply<T> {
    try {
      return JSON.parse(text) as WebDavReply<T>;
    } catch {
      return { ok: false, error: "settings_sync_protocol" };
    }
  }

  /** 网页设置页和系统原生编辑器不需要读出这组独立凭据。 */
  static pagePreferences(text: string): string {
    try {
      const reply = JSON.parse(text) as PreferencesReply;
      const preferences = reply.value?.snapshot?.preferences ?? reply.value?.preferences;
      if (preferences?.[WebDavSettingsSync.CONNECTION_KEY] !== undefined) {
        delete preferences[WebDavSettingsSync.CONNECTION_KEY];
        return JSON.stringify(reply);
      }
      return text;
    } catch {
      return JSON.stringify({ ok: false, error: "invalid preferences snapshot" });
    }
  }

  /** 通用设置保存沿用本机连接，只有专用的配置操作能修改它。修订号仍由存储在锁内核对。 */
  static withLocalConnection(submitted: string, current: string): string {
    const document = JSON.parse(submitted) as Snapshot;
    const preferences = document.preferences;
    const loaded = JSON.parse(current) as PreferencesReply;
    if (loaded.ok !== true || loaded.value?.preferences === undefined) {
      throw new Error("settings_sync_storage");
    }
    if (preferences === undefined) return submitted;
    const connection = loaded.value.preferences[WebDavSettingsSync.CONNECTION_KEY];
    if (connection === undefined) {
      delete preferences[WebDavSettingsSync.CONNECTION_KEY];
    } else {
      preferences[WebDavSettingsSync.CONNECTION_KEY] = connection;
    }
    return JSON.stringify(document);
  }

  static error(code: string | undefined): string {
    switch (code) {
      case "conflict":
        return "设置已变化，请重新载入后再保存";
      case "invalid_settings_sync":
        return "请检查 WebDAV 地址、账号和应用密码";
      case "settings_sync_not_configured":
        return "请先保存 WebDAV 连接";
      case "clipboard_identity_missing":
        return "请先登记此设备";
      case "clipboard_device_pending":
        return "请在已批准的设备上核对并批准此设备";
      case "settings_sync_recovery_conflict":
        return "本机和网盘均有未完成的设置变更，请保留两份设置";
      case "settings_sync_log_full":
        return "网盘的设置同步日志已满";
      case "privacy_consent_required":
        return "同意隐私政策后才能联网同步";
      default:
        return "设置同步操作失败，请检查连接后重试";
    }
  }
}
