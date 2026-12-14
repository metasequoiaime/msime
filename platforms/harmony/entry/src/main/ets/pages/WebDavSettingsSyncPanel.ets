import {
  WebDavAction, WebDavCall, WebDavConfiguration, WebDavConnection, WebDavDevice,
  WebDavDevices, WebDavDeviceStatus, WebDavScheduledSync, WebDavSettingsSync
} from './WebDavSettingsSync';

@Component
export struct WebDavSettingsSyncPanel {
  request: (call: WebDavCall) => Promise<string> = async (_call: WebDavCall): Promise<string> => '';
  back: () => void = (): void => {};
  @Prop networkAllowed: boolean = false;
  @State private saved: WebDavConfiguration | null = null;
  @State private device: WebDavDeviceStatus | null = null;
  @State private devices: WebDavDevice[] = [];
  @State private url: string = '';
  @State private username: string = '';
  @State private password: string = '';
  @State private message: ResourceStr = '';
  @State private busy: boolean = false;
  private active: boolean = false;

  aboutToAppear(): void {
    this.active = true;
    this.perform((): Promise<void> => this.reload());
  }

  aboutToDisappear(): void {
    this.active = false;
    this.password = '';
  }

  private async execute<T>(call: WebDavCall): Promise<T> {
    const reply = WebDavSettingsSync.read<T>(await this.request(call));
    if (!reply.ok || reply.value === undefined) {
      throw new Error(reply.error ?? 'settings_sync_protocol');
    }
    return reply.value;
  }

  private async perform(action: () => Promise<void>): Promise<void> {
    if (this.busy) return;
    this.busy = true;
    this.message = '';
    try {
      await action();
    } catch (error) {
      if (this.active) this.message = this.operationError(error instanceof Error ? error.message : undefined);
    } finally {
      if (this.active) this.busy = false;
    }
  }

  private operationError(code: string | undefined): Resource {
    switch (code) {
      case 'conflict': return $r('app.string.settings_webdav_error_revision');
      case 'invalid_settings_sync': return $r('app.string.settings_webdav_error_connection');
      case 'settings_sync_not_configured': return $r('app.string.settings_webdav_error_not_configured');
      case 'clipboard_identity_missing': return $r('app.string.settings_webdav_error_not_enrolled');
      case 'clipboard_device_pending': return $r('app.string.settings_webdav_error_not_approved');
      case 'settings_sync_recovery_conflict': return $r('app.string.settings_webdav_error_recovery_conflict');
      case 'settings_sync_log_full': return $r('app.string.settings_webdav_error_log_full');
      case 'privacy_consent_required': return $r('app.string.settings_webdav_consent_required');
      default: return $r('app.string.settings_webdav_error_generic');
    }
  }

  private async reload(): Promise<void> {
    const configuration = await this.execute<WebDavConfiguration>({ action: { operation: 'configuration' } });
    if (!this.active) return;
    this.applyConfiguration(configuration);
    await this.readDevice();
  }

  private applyConfiguration(configuration: WebDavConfiguration): void {
    this.saved = configuration;
    this.url = configuration.url;
    this.username = configuration.username;
    this.password = '';
    this.device = null;
    this.devices = [];
  }

  private async readDevice(): Promise<void> {
    if (this.saved?.configured !== true) return;
    const device = await this.execute<WebDavDeviceStatus>({ action: { operation: 'status' } });
    if (this.active) this.device = device;
  }

  private async save(draft: WebDavConnection): Promise<void> {
    const current: WebDavConfiguration | null = this.saved;
    if (current === null) return;
    const saved = await this.execute<WebDavConfiguration>(WebDavSettingsSync.configurationCall(current, draft));
    if (!this.active) return;
    this.applyConfiguration(saved);
    await this.readDevice();
    if (this.active) {
      this.message = saved.configured ? $r('app.string.settings_webdav_connection_saved')
        : $r('app.string.settings_webdav_stopped');
    }
  }

  private stop(): void {
    this.getUIContext().showAlertDialog({
      title: $r('app.string.settings_webdav_stop_title'),
      message: $r('app.string.settings_webdav_stop_message'),
      primaryButton: { value: $r('app.string.settings_cancel'), action: (): void => {} },
      secondaryButton: { value: $r('app.string.settings_webdav_stop'), action: (): void => {
        this.perform((): Promise<void> => this.save({ url: '', username: '', password: '' }));
      } }
    });
  }

  private async listDevices(action: WebDavAction, enroll: boolean = false): Promise<void> {
    const response = await this.execute<WebDavDevices>({ action: action, createIdentity: enroll });
    if (!this.active) return;
    this.devices = response.devices;
    await this.readDevice();
  }

  private approve(item: WebDavDevice): void {
    this.getUIContext().showAlertDialog({
      title: $r('app.string.settings_webdav_approve_title'),
      message: $r('app.string.settings_webdav_approve_message', item.code),
      primaryButton: { value: $r('app.string.settings_cancel'), action: (): void => {} },
      secondaryButton: { value: $r('app.string.settings_webdav_approve'), action: (): void => {
        this.perform((): Promise<void> => this.listDevices({ operation: 'approve', device_id: item.device_id }));
      } }
    });
  }

  private async sync(): Promise<void> {
    const result = await this.execute<WebDavScheduledSync>({ action: { operation: 'scheduled', trigger: 'manual' } });
    if (!this.active) return;
    const report = result.report?.Ok;
    if (result.report?.Err !== undefined) {
      this.message = this.operationError(result.report.Err);
    } else if (report !== undefined && report.conflicts.length > 0) {
      this.message = $r('app.string.settings_webdav_conflict');
    } else {
      this.message = result.network ? $r('app.string.settings_webdav_synced') : $r('app.string.settings_webdav_offline');
    }
  }

  private deviceLabel(item: WebDavDevice): Resource {
    if (item.current) return $r('app.string.settings_webdav_device_current', item.code);
    if (item.approved) return $r('app.string.settings_webdav_device_approved', item.code);
    return $r('app.string.settings_webdav_device_pending', item.code);
  }

  @Builder
  connectionForm() {
    Column({ space: 10 }) {
      Text($r('app.string.settings_webdav_connection')).fontSize(18).fontWeight(FontWeight.Medium).width('100%')
      TextInput({ text: this.url, placeholder: $r('app.string.settings_webdav_server') })
        .accessibilityText($r('app.string.settings_webdav_server'))
        .enabled(!this.busy).onChange((text: string): void => { this.url = text; })
      TextInput({ text: this.username, placeholder: $r('app.string.settings_webdav_username') })
        .accessibilityText($r('app.string.settings_webdav_username'))
        .enabled(!this.busy).onChange((text: string): void => { this.username = text; })
      TextInput({ text: this.password, placeholder: this.saved?.password_saved === true
        ? $r('app.string.settings_webdav_password_saved') : $r('app.string.settings_webdav_password') })
        .accessibilityText($r('app.string.settings_webdav_password')).type(InputType.Password).enabled(!this.busy)
        .onChange((text: string): void => { this.password = text; })
      Flex({ wrap: FlexWrap.Wrap, direction: FlexDirection.Row }) {
        Button($r('app.string.settings_webdav_save')).enabled(this.saved !== null && !this.busy &&
          this.url.trim().length > 0 && this.username.trim().length > 0)
          .margin({ right: 8, bottom: 6 })
          .onClick((): void => {
            this.perform((): Promise<void> => this.save({
              url: this.url.trim(), username: this.username.trim(), password: this.password
            }));
          })
        Button($r('app.string.settings_webdav_reload')).enabled(!this.busy).margin({ right: 8, bottom: 6 })
          .onClick((): void => { this.perform((): Promise<void> => this.reload()); })
        if (this.saved?.configured === true) {
          Button($r('app.string.settings_webdav_stop')).enabled(!this.busy).margin({ bottom: 6 })
            .onClick((): void => this.stop())
        }
      }.width('100%')
    }.width('100%')
  }

  @Builder
  deviceControls() {
    Column({ space: 10 }) {
      Text($r('app.string.settings_webdav_devices')).fontSize(18).fontWeight(FontWeight.Medium).width('100%')
      if (this.device?.code) {
        Text($r('app.string.settings_webdav_verification_code', this.device?.code ?? '')).width('100%')
      }
      if (!this.networkAllowed) {
        Text($r('app.string.settings_webdav_consent_required')).width('100%')
      } else {
        Flex({ wrap: FlexWrap.Wrap, direction: FlexDirection.Row }) {
          if (this.device !== null && this.device.device_id === null) {
            Button($r('app.string.settings_webdav_enroll')).enabled(!this.busy).margin({ right: 8, bottom: 6 })
              .onClick((): void => { this.perform((): Promise<void> => this.listDevices({ operation: 'devices' }, true)); })
          } else {
            Button($r('app.string.settings_webdav_refresh_devices')).enabled(!this.busy).margin({ right: 8, bottom: 6 })
              .onClick((): void => { this.perform((): Promise<void> => this.listDevices({ operation: 'devices' })); })
          }
          if (this.device?.approved === true) {
            Button($r('app.string.settings_webdav_sync_now')).enabled(!this.busy).margin({ bottom: 6 })
              .onClick((): void => { this.perform((): Promise<void> => this.sync()); })
          } else if (this.device?.device_id) {
            Text($r('app.string.settings_webdav_waiting_approval')).margin({ top: 8 })
          }
        }.width('100%')
        ForEach(this.devices, (item: WebDavDevice) => {
          Row({ space: 8 }) {
            Column({ space: 3 }) {
              Text(item.name ? item.name : $r('app.string.settings_webdav_device'))
                .width('100%').maxLines(1).textOverflow({ overflow: TextOverflow.Ellipsis })
              Text(this.deviceLabel(item))
                .width('100%').fontColor($r('sys.color.font_secondary'))
            }.layoutWeight(1)
            if (this.device?.approved === true && !item.approved && !item.current) {
              Button($r('app.string.settings_webdav_approve')).enabled(!this.busy).onClick((): void => this.approve(item))
              Button($r('app.string.settings_webdav_reject')).enabled(!this.busy).onClick((): void => {
                this.perform((): Promise<void> => this.listDevices({ operation: 'reject', device_id: item.device_id }));
              })
            }
          }.width('100%').padding(8)
        }, (item: WebDavDevice): string => item.device_id)
      }
    }.width('100%')
  }

  build() {
    Column({ space: 12 }) {
      Row({ space: 12 }) {
        Button($r('app.string.settings_back')).onClick((): void => this.back())
        Text($r('app.string.settings_webdav_sync')).fontSize(20).fontWeight(FontWeight.Medium).layoutWeight(1)
      }.width('100%').padding({ left: 16, right: 16, top: 12 })
      Scroll() {
        Column({ space: 18 }) {
          this.connectionForm()
          if (this.busy || this.message !== '') {
            Text(this.busy ? $r('app.string.settings_webdav_busy') : this.message).width('100%')
          }
          if (this.saved?.configured === true) this.deviceControls()
        }.width('100%').constraintSize({ maxWidth: 720 }).padding(16)
      }.width('100%').layoutWeight(1)
    }.width('100%').height('100%').backgroundColor($r('app.color.settings_page_background'))
  }
}
