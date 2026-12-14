import { FlickThresholdSettings, FlickThresholdSettingsError, FlickThresholdSettingsState } from '../keyboard/settings/FlickThresholdSettings';
import { NineKeyFlickPolicy } from '../keyboard/input/NineKeyFlickPolicy';


@Component
export struct NineKeyFlickPanel {
  loadPreferences: () => string = (): string => '';
  savePreferences: (revision: number, document: string) => string = (_revision: number, _document: string): string => '';
  back: () => void = (): void => {};
  @Prop @Watch('reload') refresh: number = 0;
  @State private threshold: number = NineKeyFlickPolicy.DEFAULT_THRESHOLD_VP;
  @State private ready: boolean = false;
  @State private error: FlickThresholdSettingsError = '';

  aboutToAppear(): void { this.reload(); }

  private update(state: FlickThresholdSettingsState): void {
    this.threshold = state.threshold;
    this.ready = state.ready;
    this.error = state.error;
  }

  private reload(): void {
    this.update(new FlickThresholdSettings(this.loadPreferences, this.savePreferences).read());
  }

  private change(value: number, mode: SliderChangeMode): void {
    if (!this.ready) return;
    this.threshold = value;
    if (mode === SliderChangeMode.End || mode === SliderChangeMode.Click) {
      this.update(new FlickThresholdSettings(this.loadPreferences, this.savePreferences).write(value));
    }
  }

  private errorMessage(): Resource {
    switch (this.error) {
      case 'distance': return $r('app.string.settings_flick_distance_invalid');
      case 'read': return $r('app.string.settings_read_failed');
      default: return $r('app.string.settings_save_or_conflict');
    }
  }

  build() {
    Column({ space: 24 }) {
      Row({ space: 16 }) {
        Button($r('app.string.settings_back')).onClick((): void => this.back())
        Text($r('app.string.settings_nine_key_swipes')).fontSize(22).fontWeight(FontWeight.Bold).layoutWeight(1)
      }.width('100%')
      Column({ space: 12 }) {
        Row({ space: 8 }) {
          Text($r('app.string.settings_flick_distance')).fontSize(16)
          Button('?').type(ButtonType.Circle).width(28).height(28)
            .accessibilityText($r('app.string.settings_flick_help'))
            .onClick((): void => {
              this.getUIContext().showAlertDialog({ title: $r('app.string.settings_flick_distance'), message: $r('app.string.settings_flick_help'),
                confirm: { value: $r('app.string.settings_ok'), action: (): void => {} } });
            })
          Blank()
          Text(`${this.threshold}`).fontSize(16)
        }.width('100%')
        Slider({ value: this.threshold, min: NineKeyFlickPolicy.MIN_THRESHOLD_VP,
          max: NineKeyFlickPolicy.MAX_THRESHOLD_VP, step: NineKeyFlickPolicy.THRESHOLD_STEP_VP })
          .enabled(this.ready)
          .accessibilityText($r('app.string.settings_flick_accessibility'))
          .onChange((value: number, mode: SliderChangeMode): void => this.change(value, mode))
      }.width('100%')
      if (this.error.length > 0) {
        Row({ space: 12 }) {
          Text(this.errorMessage()).fontColor($r('sys.color.font_secondary')).layoutWeight(1)
          Button($r('app.string.settings_retry')).onClick((): void => this.reload())
        }.width('100%')
      }
      Blank()
    }.padding(20).width('100%').height('100%')
      .backgroundColor($r('app.color.start_window_background'))
  }
}
