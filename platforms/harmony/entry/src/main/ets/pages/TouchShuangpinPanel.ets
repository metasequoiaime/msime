import { AppEdition } from '../keyboard/AppEdition';
import { ShuangpinOption, ShuangpinSettingsBridge, TouchShuangpinSettings, TouchShuangpinSettingsMessage } from '../keyboard/settings/TouchShuangpinSettings';

@Component
export struct TouchShuangpinPanel {
  bridge: ShuangpinSettingsBridge = {
    loadPreferences: (): string => '',
    savePreferences: (_revision: number, _document: string): string => '',
    plan: (_request: string): string => ''
  };
  back: () => void = (): void => {};
  @Prop @Watch('refresh') foregroundRevision: number = 0;
  @State private options: ShuangpinOption[] = [];
  @State private profile: string = '';
  @State private message: TouchShuangpinSettingsMessage = '';
  @State private ready: boolean = false;
  private model: TouchShuangpinSettings | undefined = undefined;

  aboutToAppear(): void {
    this.model = new TouchShuangpinSettings(this.bridge, AppEdition.current().id);
    this.refresh();
  }

  private update(): void {
    if (this.model === undefined) return;
    this.options = this.model.options.slice();
    this.profile = this.model.profile;
    this.message = this.model.message;
    this.ready = this.model.ready;
  }

  private refresh(): void {
    this.model?.load();
    this.update();
  }

  private select(profile: string): void {
    this.model?.select(profile);
    this.update();
  }

  private help(): void {
    this.getUIContext().showAlertDialog({ title: $r('app.string.settings_shuangpin_layout'),
      message: $r('app.string.settings_shuangpin_help'),
      confirm: { value: $r('app.string.settings_ok'), action: (): void => {} } });
  }

  private profileTitle(option: ShuangpinOption): ResourceStr {
    switch (option.profile) {
      case 'xiaohe': return $r('app.string.settings_shuangpin_xiaohe');
      case 'ziranma': return $r('app.string.settings_shuangpin_ziranma');
      case 'microsoft': return $r('app.string.settings_shuangpin_microsoft');
      case 'shoudao': return $r('app.string.settings_shuangpin_shoudao');
      case 'sogou': return $r('app.string.settings_shuangpin_sogou');
      case 'jiajia': return $r('app.string.settings_shuangpin_jiajia');
      case 'ziguang': return $r('app.string.settings_shuangpin_ziguang');
      case 'smart_abc': return $r('app.string.settings_shuangpin_smart_abc');
      case 'guobiao': return $r('app.string.settings_shuangpin_guobiao');
      default: return option.title;
    }
  }

  private settingMessage(): Resource {
    switch (this.message) {
      case 'unavailable': return $r('app.string.settings_shuangpin_unavailable');
      case 'read': return $r('app.string.settings_shuangpin_read_failed');
      case 'conflict': return $r('app.string.settings_shuangpin_conflict');
      default: return $r('app.string.settings_shuangpin_save_failed');
    }
  }

  build() {
    Column({ space: 16 }) {
      Row({ space: 8 }) {
        Button($r('app.string.settings_back')).onClick((): void => this.back())
        Text($r('app.string.settings_shuangpin_layout')).fontSize(22).fontWeight(FontWeight.Bold).layoutWeight(1).textAlign(TextAlign.Center)
        Button('?').accessibilityText($r('app.string.settings_shuangpin_help'))
          .onClick((): void => this.help())
      }.width('100%')
      Scroll() {
        Column({ space: 8 }) {
          ForEach(this.options, (option: ShuangpinOption) => {
            Button() {
              Row() {
                Text(this.profileTitle(option)).fontSize(17).fontColor($r('sys.color.font_primary')).layoutWeight(1)
                Radio({ value: option.profile, group: 'touch-shuangpin' }).checked(this.profile === option.profile)
                  .enabled(this.ready).hitTestBehavior(HitTestMode.None).accessibilityLevel('no')
              }.width('100%').padding(16)
            }.width('100%').type(ButtonType.Normal).borderRadius(12)
              .backgroundColor($r('sys.color.comp_background_primary'))
              .enabled(this.ready).accessibilityGroup(true).accessibilitySelected(this.profile === option.profile)
              .onClick((): void => this.select(option.profile))
          }, (option: ShuangpinOption): string => option.profile)
          if (this.profile === 'custom') {
            Text($r('app.string.settings_shuangpin_current_custom')).fontSize(14).width('100%')
          }
          if (this.message.length > 0) {
            Text(this.settingMessage()).fontSize(14).width('100%')
          }
          Button($r('app.string.settings_refresh')).onClick((): void => this.refresh())
        }.width('100%')
      }.layoutWeight(1)
    }.padding(16).width('100%').height('100%').backgroundColor($r('sys.color.background_primary'))
  }
}
