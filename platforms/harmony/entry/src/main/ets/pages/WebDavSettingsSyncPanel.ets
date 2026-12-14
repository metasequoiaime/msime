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
  @State private message: string = '';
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
      throw new Error(WebDavSettingsSync.error(reply.error));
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
      if (this.active) this.message = error instanceof Error ? error.message : WebDavSettingsSync.error(undefined);
    } finally {
      if (this.active) this.busy = false;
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
    if (this.active) this.message = saved.configured ? '已保存连接' : '已停止同步';
  }

  private stop(): void {
    this.getUIContext().showAlertDialog({
      title: '停止设置同步？',
      message: '本机连接将被清除。网盘中已经同步的设置会保留。',
      primaryButton: { value: '取消', action: (): void => {} },
      secondaryButton: { value: '停止同步', action: (): void => {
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
      title: '批准此设备？',
      message: `请核对另一台设备显示的核对码 ${item.code}。`,
      primaryButton: { value: '取消', action: (): void => {} },
      secondaryButton: { value: '批准', action: (): void => {
        this.perform((): Promise<void> => this.listDevices({ operation: 'approve', device_id: item.device_id }));
      } }
    });
  }

  private async sync(): Promise<void> {
    const result = await this.execute<WebDavScheduledSync>({ action: { operation: 'scheduled', trigger: 'manual' } });
    if (!this.active) return;
    const report = result.report?.Ok;
    if (result.report?.Err !== undefined) {
      this.message = WebDavSettingsSync.error(result.report.Err);
    } else if (report !== undefined && report.conflicts.length > 0) {
      this.message = '本机和网盘修改了同一设置，已保留两份设置';
    } else {
      this.message = result.network ? '设置已同步' : '本轮未联网，请稍后重试';
    }
  }

  @Builder
  connectionForm() {
    Column({ space: 10 }) {
      Text('WebDAV 连接').fontSize(18).fontWeight(FontWeight.Medium).width('100%')
      TextInput({ text: this.url, placeholder: '服务器地址' }).accessibilityText('服务器地址')
        .enabled(!this.busy).onChange((text: string): void => { this.url = text; })
      TextInput({ text: this.username, placeholder: '账号' }).accessibilityText('账号')
        .enabled(!this.busy).onChange((text: string): void => { this.username = text; })
      TextInput({ text: this.password, placeholder: this.saved?.password_saved === true ? '已保存应用密码' : '应用密码' })
        .accessibilityText('应用密码').type(InputType.Password).enabled(!this.busy)
        .onChange((text: string): void => { this.password = text; })
      Flex({ wrap: FlexWrap.Wrap, direction: FlexDirection.Row }) {
        Button('保存连接').enabled(this.saved !== null && !this.busy &&
          this.url.trim().length > 0 && this.username.trim().length > 0)
          .margin({ right: 8, bottom: 6 })
          .onClick((): void => {
            this.perform((): Promise<void> => this.save({
              url: this.url.trim(), username: this.username.trim(), password: this.password
            }));
          })
        Button('重新载入').enabled(!this.busy).margin({ right: 8, bottom: 6 })
          .onClick((): void => { this.perform((): Promise<void> => this.reload()); })
        if (this.saved?.configured === true) {
          Button('停止同步').enabled(!this.busy).margin({ bottom: 6 })
            .onClick((): void => this.stop())
        }
      }.width('100%')
    }.width('100%')
  }

  @Builder
  deviceControls() {
    Column({ space: 10 }) {
      Text('同步设备').fontSize(18).fontWeight(FontWeight.Medium).width('100%')
      if (this.device?.code) {
        Text(`本机核对码 ${this.device?.code}`).width('100%')
      }
      if (!this.networkAllowed) {
        Text('同意隐私政策后可联网同步').width('100%')
      } else {
        Flex({ wrap: FlexWrap.Wrap, direction: FlexDirection.Row }) {
          if (this.device !== null && this.device.device_id === null) {
            Button('登记此设备').enabled(!this.busy).margin({ right: 8, bottom: 6 })
              .onClick((): void => { this.perform((): Promise<void> => this.listDevices({ operation: 'devices' }, true)); })
          } else {
            Button('刷新设备').enabled(!this.busy).margin({ right: 8, bottom: 6 })
              .onClick((): void => { this.perform((): Promise<void> => this.listDevices({ operation: 'devices' })); })
          }
          if (this.device?.approved === true) {
            Button('立即同步').enabled(!this.busy).margin({ bottom: 6 })
              .onClick((): void => { this.perform((): Promise<void> => this.sync()); })
          } else if (this.device?.device_id) {
            Text('等待设备批准').margin({ top: 8 })
          }
        }.width('100%')
        ForEach(this.devices, (item: WebDavDevice) => {
          Row({ space: 8 }) {
            Column({ space: 3 }) {
              Text(item.name || '设备').width('100%').maxLines(1).textOverflow({ overflow: TextOverflow.Ellipsis })
              Text(`${item.current ? '本机' : item.approved ? '已批准' : '待批准'} · ${item.code}`)
                .width('100%').fontColor($r('sys.color.font_secondary'))
            }.layoutWeight(1)
            if (this.device?.approved === true && !item.approved && !item.current) {
              Button('批准').enabled(!this.busy).onClick((): void => this.approve(item))
              Button('拒绝').enabled(!this.busy).onClick((): void => {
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
        Button('返回').onClick((): void => this.back())
        Text('设置同步').fontSize(20).fontWeight(FontWeight.Medium).layoutWeight(1)
      }.width('100%').padding({ left: 16, right: 16, top: 12 })
      Scroll() {
        Column({ space: 18 }) {
          this.connectionForm()
          if (this.busy || this.message.length > 0) {
            Text(this.busy ? '正在处理…' : this.message).width('100%')
          }
          if (this.saved?.configured === true) this.deviceControls()
        }.width('100%').constraintSize({ maxWidth: 720 }).padding(16)
      }.width('100%').layoutWeight(1)
    }.width('100%').height('100%').backgroundColor($r('app.color.settings_page_background'))
  }
}
