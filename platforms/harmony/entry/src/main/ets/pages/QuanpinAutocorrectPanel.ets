import {
  QuanpinAutocorrectBridge, QuanpinAutocorrectKey, QuanpinAutocorrectMessage,
  QuanpinAutocorrectSettings, QuanpinAutocorrectValues
} from '../keyboard/settings/QuanpinAutocorrectSettings';

@Component
export struct QuanpinAutocorrectPanel {
  bridge: QuanpinAutocorrectBridge = {
    loadPreferences: (): string => '',
    savePreferences: (_revision: number, _document: string): string => '',
    plan: (_request: string): string => ''
  };
  back: () => void = (): void => {};
  @Prop @Watch('reload') foregroundRevision: number = 0;
  @State private values: QuanpinAutocorrectValues | undefined = undefined;
  @State private message: QuanpinAutocorrectMessage = '';
  private model: QuanpinAutocorrectSettings | undefined = undefined;

  aboutToAppear(): void {
    this.model = new QuanpinAutocorrectSettings(this.bridge);
    this.reload();
  }

  private update(): void {
    if (this.model === undefined) return;
    this.values = this.model.values;
    this.message = this.model.message;
  }

  private reload(): void {
    this.model?.load();
    this.update();
  }

  private change(key: QuanpinAutocorrectKey, enabled: boolean): void {
    this.model?.set(key, enabled);
    this.update();
  }

  private status(): Resource {
    if (this.message === 'read') return $r('app.string.settings_read_failed');
    if (this.message === 'conflict') return $r('app.string.settings_quanpin_autocorrect_conflict');
    return $r('app.string.settings_save_or_conflict');
  }

  private checked(key: QuanpinAutocorrectKey): boolean {
    switch (key) {
      case 'autocorrect_neighbor': return this.values?.autocorrect_neighbor === true;
      case 'autocorrect_transposition': return this.values?.autocorrect_transposition === true;
      case 'autocorrect_missing': return this.values?.autocorrect_missing === true;
      case 'autocorrect_extra': return this.values?.autocorrect_extra === true;
    }
  }

  @Builder
  private row(title: Resource, help: Resource, key: QuanpinAutocorrectKey) {
    Row({ space: 8 }) {
      Text(title).fontSize(17).fontColor($r('sys.color.font_primary'))
      Button('?').type(ButtonType.Circle).width(28).height(28)
        .accessibilityText(help)
        .onClick((): void => {
          this.getUIContext().showAlertDialog({
            title: title, message: help,
            confirm: { value: $r('app.string.settings_ok'), action: (): void => {} }
          });
        })
      Blank()
      Toggle({ type: ToggleType.Switch, isOn: this.checked(key) })
        .enabled(this.values !== undefined)
        .accessibilityText(title)
        .onChange((value: boolean): void => {
          if (value !== this.checked(key)) this.change(key, value);
        })
    }.width('100%').padding(16)
  }

  build() {
    Column({ space: 16 }) {
      Row({ space: 8 }) {
        Button($r('app.string.settings_back')).onClick((): void => this.back())
        Text($r('app.string.settings_quanpin_autocorrect')).fontSize(22).fontWeight(FontWeight.Bold)
          .layoutWeight(1)
      }.width('100%')
      Scroll() {
        Column({ space: 12 }) {
          Column() {
            this.row($r('app.string.settings_quanpin_autocorrect_neighbor'),
              $r('app.string.settings_quanpin_autocorrect_neighbor_help'),
              'autocorrect_neighbor')
            Divider().margin({ left: 16, right: 16 })
            this.row($r('app.string.settings_quanpin_autocorrect_transposition'),
              $r('app.string.settings_quanpin_autocorrect_transposition_help'),
              'autocorrect_transposition')
            Divider().margin({ left: 16, right: 16 })
            this.row($r('app.string.settings_quanpin_autocorrect_missing'),
              $r('app.string.settings_quanpin_autocorrect_missing_help'),
              'autocorrect_missing')
            Divider().margin({ left: 16, right: 16 })
            this.row($r('app.string.settings_quanpin_autocorrect_extra'),
              $r('app.string.settings_quanpin_autocorrect_extra_help'),
              'autocorrect_extra')
          }.width('100%').borderRadius(12).backgroundColor($r('sys.color.comp_background_primary'))
          if (this.message.length > 0) {
            Row({ space: 12 }) {
              Text(this.status()).fontColor($r('sys.color.font_secondary')).layoutWeight(1)
              Button($r('app.string.settings_retry')).onClick((): void => this.reload())
            }.width('100%')
          }
        }.width('100%')
      }.layoutWeight(1)
    }.padding(16).width('100%').height('100%').backgroundColor($r('sys.color.background_primary'))
  }
}
