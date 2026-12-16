import { WebDavCall, WebDavConfiguration, WebDavScheduledSync, WebDavSettingsSync } from './WebDavSettingsSync';

const REVISION_POLL_MS: number = 5000;
const STORAGE_RETRY_MS: number = 60000;
const INACTIVE_REPLY: string = JSON.stringify({ ok: false, error: 'settings_sync_inactive' });

/** 设置应用只在前台检查偏好修订，后台保留已提交给 NAPI 的操作。 */
export class WebDavSettingsSyncForeground {
  private readonly send: (call: WebDavCall) => Promise<string>;
  private readonly networkAllowed: () => boolean;
  private readonly uptime: () => number;
  private foreground: boolean = false;
  private generation: number = 0;
  private timer: number = -1;
  private revision: number | null = null;
  private due: number = 0;
  private queue: Promise<void> = Promise.resolve();

  constructor(
    send: (call: WebDavCall) => Promise<string>,
    networkAllowed: () => boolean,
    uptime: () => number
  ) {
    this.send = send;
    this.networkAllowed = networkAllowed;
    this.uptime = uptime;
  }

  setForeground(active: boolean): void {
    if (active === this.foreground) return;
    this.foreground = active;
    this.restart();
  }

  restart(): void {
    const generation = ++this.generation;
    this.revision = null;
    this.due = 0;
    if (this.timer !== -1) {
      clearTimeout(this.timer);
      this.timer = -1;
    }
    if (this.canRun(generation)) void this.poll(generation);
  }

  request(call: WebDavCall): Promise<string> {
    return this.enqueue(async (): Promise<string> => {
      const reply = await this.send(call);
      if (call.action.operation === 'configure' ||
        (call.action.operation === 'devices' && call.createIdentity === true)) {
        if (WebDavSettingsSync.read<Object>(reply).ok) this.restart();
      }
      return reply;
    });
  }

  private enqueue(task: () => Promise<string>): Promise<string> {
    const pending = this.queue.then(task);
    this.queue = pending.then((): void => {}, (): void => {});
    return pending;
  }

  private canRun(generation: number): boolean {
    return this.foreground && generation === this.generation && this.networkAllowed();
  }

  private automatic(call: WebDavCall, generation: number): Promise<string> {
    return this.enqueue((): Promise<string> =>
      this.canRun(generation) ? this.send(call) : Promise.resolve(INACTIVE_REPLY));
  }

  private schedule(generation: number, delay: number): void {
    if (!this.canRun(generation)) return;
    this.timer = setTimeout((): void => {
      this.timer = -1;
      void this.poll(generation);
    }, delay);
  }

  private async poll(generation: number): Promise<void> {
    try {
      const raw = await this.automatic({ action: { operation: 'configuration' } }, generation);
      if (!this.canRun(generation)) return;
      const current = WebDavSettingsSync.read<WebDavConfiguration>(raw).value;
      if (current === undefined) {
        this.schedule(generation, STORAGE_RETRY_MS);
        return;
      }
      if (!current.configured) return;

      let trigger = '';
      if (this.revision === null) {
        trigger = 'opened';
      } else if (this.revision !== current.revision) {
        trigger = 'local_change';
      } else if (this.uptime() >= this.due) {
        trigger = 'periodic';
      }
      if (trigger.length > 0) {
        const response = await this.automatic({ action: { operation: 'scheduled', trigger } }, generation);
        if (!this.canRun(generation)) return;
        const result = WebDavSettingsSync.read<WebDavScheduledSync>(response);
        if (result.error === 'settings_sync_not_configured' || result.error === 'clipboard_identity_missing') return;
        const delay = result.value?.next_check_ms;
        if (delay === undefined || !Number.isFinite(delay) || delay <= 0) {
          this.schedule(generation, STORAGE_RETRY_MS);
          return;
        }
        this.revision = current.revision;
        this.due = this.uptime() + delay;
      }
      this.schedule(generation, Math.min(REVISION_POLL_MS, Math.max(1, this.due - this.uptime())));
    } catch {
      this.schedule(generation, STORAGE_RETRY_MS);
    }
  }
}
