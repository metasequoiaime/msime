import { LetterWidthSettings, LetterWidthSettingsError, LetterWidthSettingsState } from '../keyboard/settings/LetterWidthSettings';
import { FourteenKeyLetterWidthMode } from '../keyboard/input/FourteenKeyLetterWidths';

@Component
export struct KeyboardLetterWidthsPanel {
  loadPreferences: () => string = (): string => '';
  savePreferences: (revision: number, document: string) => string = (_revision: number, _document: string): string => '';
  back: () => void = (): void => {};
  @Prop @Watch('reload') refresh: number = 0;
  @State private mode: FourteenKeyLetterWidthMode = 'equal';
  @State private doubleSpacePeriod: boolean = false;
  @State private ready: boolean = false;
  @State private error: LetterWidthSettingsError = '';

  aboutToAppear(): void { this.reload(); }

  private update(state: LetterWidthSettingsState): void {
    this.mode = state.mode;
    this.doubleSpacePeriod = state.doubleSpacePeriod;
    this.ready = state.ready;
    this.error = state.error;
  }

  private reload(): void {
    this.update(new LetterWidthSettings(this.loadPreferences, this.savePreferences).read());
  }

  private select(index: number): void {
    if (!this.ready || (index !== 0 && index !== 1)) return;
    this.update(new LetterWidthSettings(this.loadPreferences, this.savePreferences)
      .write(index === 1 ? 'varied' : 'equal'));
  }

  build() {
    Column({ space: 24 }) {
      Row({ space: 16 }) {
        Button($r('app.string.settings_back')).onClick((): void => this.back())
        Text($r('app.string.settings_keyboard_layout')).fontSize(22).fontWeight(FontWeight.Bold).layoutWeight(1)
      }.width('100%')
      Row({ space: 8 }) {
        Text($r('app.string.settings_letter_widths')).fontSize(16)
        Button('?').type(ButtonType.Circle).width(28).height(28)
          .accessibilityText($r('app.string.settings_letter_widths_accessibility_help'))
          .onClick((): void => {
            this.getUIContext().showAlertDialog({ title: $r('app.string.settings_letter_widths_title'),
              message: $r('app.string.settings_letter_widths_help'),
              confirm: { value: $r('app.string.settings_ok'), action: (): void => {} } });
          })
        Blank()
        Select([{ value: $r('app.string.settings_letter_widths_equal') }, { value: $r('app.string.settings_letter_widths_mixed') }])
          .selected(this.mode === 'varied' ? 1 : 0)
          .value(this.mode === 'varied' ? $r('app.string.settings_letter_widths_mixed') : $r('app.string.settings_letter_widths_equal'))
          .enabled(this.ready)
          .accessibilityText($r('app.string.settings_letter_widths'))
          .onSelect((index: number): void => this.select(index))
      }.width('100%')
      Row({ space: 8 }) {
        Text($r('app.string.settings_double_space_period')).fontSize(16)
        Button('?').type(ButtonType.Circle).width(28).height(28)
          .accessibilityText($r('app.string.settings_double_space_period_accessibility_help'))
          .onClick((): void => {
            this.getUIContext().showAlertDialog({
              title: $r('app.string.settings_double_space_period'),
              message: $r('app.string.settings_double_space_period_help'),
              confirm: { value: $r('app.string.settings_ok'), action: (): void => {} }
            })
          })
        Blank()
        Toggle({ type: ToggleType.Switch, isOn: this.doubleSpacePeriod })
          .enabled(this.ready)
          .accessibilityText($r('app.string.settings_double_space_period'))
          .onChange((enabled: boolean): void => {
            if (!this.ready || enabled === this.doubleSpacePeriod) return;
            this.update(new LetterWidthSettings(this.loadPreferences, this.savePreferences).writeDoubleSpacePeriod(enabled));
          })
      }.width('100%')
      if (this.error.length > 0) {
        Row({ space: 12 }) {
          Text(this.error === 'read' ? $r('app.string.settings_read_failed') : $r('app.string.settings_save_or_conflict')).fontColor($r('sys.color.ohos_id_color_text_secondary')).layoutWeight(1)
          Button($r('app.string.settings_retry')).onClick((): void => this.reload())
        }.width('100%')
      }
      Blank()
    }.padding(20).width('100%').height('100%')
      .backgroundColor($r('app.color.start_window_background'))
  }
}
