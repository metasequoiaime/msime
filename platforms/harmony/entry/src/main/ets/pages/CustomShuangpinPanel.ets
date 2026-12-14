import common from '@ohos.app.ability.common';
import { CustomShuangpinSettings, CustomShuangpinBridge, ShuangpinField, ShuangpinKey }
  from '../keyboard/settings/CustomShuangpinSettings';
import { ShuangpinFiles } from '../keyboard/settings/ShuangpinFiles';
import { AppEdition } from '../keyboard/AppEdition';

@Component
export struct CustomShuangpinPanel {
  bridge: CustomShuangpinBridge = {
    load: (): string => '', save: (_revision: number, _document: string): string => '',
    plan: (_request: string): string => ''
  };
  back: () => void = (): void => {};
  @Prop @Watch('reload') refresh: number = 0;
  @Prop @Watch('askBack') backRequest: number = 0;
  private model: CustomShuangpinSettings | undefined = undefined;
  @State private fields: ShuangpinField[] = [];
  @State private keys: ShuangpinKey[] = [];
  @State private ready: boolean = false;
  @State private busy: boolean = false;
  @State private saved: boolean = false;
  @State private dirty: boolean = false;
  @State private active: boolean = false;
  @State private hints: boolean = false;
  @State private problem: string = '';
  @State private message: ResourceStr = '';
  @State private templateIndex: number = 0;
  private profiles: string[] = ['xiaohe', 'ziranma', 'microsoft', 'shoudao', 'sogou', 'jiajia', 'ziguang', 'smart_abc', 'guobiao'];

  aboutToAppear(): void {
    this.model = new CustomShuangpinSettings(this.bridge, AppEdition.current().id);
    this.reload();
  }

  private update(): void {
    if (this.model === undefined) return;
    this.fields = this.model.fields('initials').concat(this.model.fields('finals'), this.model.fields('zero_initials'));
    this.keys = this.model.keys;
    this.ready = this.model.ready;
    this.saved = this.model.saved;
    this.dirty = this.model.dirty;
    this.active = this.model.active;
    this.hints = this.model.hints;
    this.problem = this.model.problem;
    this.message = this.model.message;
  }

  private reload(): void {
    if (this.busy || this.model === undefined) return;
    this.model.load(); this.update();
  }

  private askBack(): void {
    if (this.busy) return;
    if (this.model === undefined || !this.model.dirty) { this.back(); return; }
    this.getUIContext().showAlertDialog({ title: $r('app.string.settings_discard_edits'), message: '',
      primaryButton: { value: $r('app.string.settings_keep_editing'), action: (): void => {} },
      secondaryButton: { value: $r('app.string.settings_discard'), action: (): void => this.back() }
    });
  }

  private chooseTemplate(index: number): void {
    const apply = (): void => {
      this.templateIndex = index;
      this.model?.template(this.profiles[index]); this.update();
    };
    if (this.model?.dirty !== true) { apply(); return; }
    this.getUIContext().showAlertDialog({ title: $r('app.string.settings_replace_draft_with_template'), message: '',
      primaryButton: { value: $r('app.string.settings_cancel'), action: (): void => {} },
      secondaryButton: { value: $r('app.string.settings_replace'), action: apply }
    });
  }

  private requestImport(): void {
    if (this.busy) return;
    if (this.model?.dirty !== true) { this.importFile(); return; }
    this.getUIContext().showAlertDialog({ title: $r('app.string.settings_replace_draft_with_import'), message: '',
      primaryButton: { value: $r('app.string.settings_cancel'), action: (): void => {} },
      secondaryButton: { value: $r('app.string.settings_continue'), action: (): void => { this.importFile(); } }
    });
  }

  private async importFile(): Promise<void> {
    if (this.busy || this.model === undefined) return;
    this.busy = true;
    try {
      const context = this.getUIContext().getHostContext() as common.UIAbilityContext;
      const text: string | undefined = await ShuangpinFiles.read(context);
      if (text !== undefined) this.model.importText(text);
      this.update();
    } catch (error) { this.message = (error as Error).message || $r('app.string.settings_file_read_failed'); }
    finally { this.busy = false; }
  }

  private async exportFile(): Promise<void> {
    if (this.busy || this.model === undefined) return;
    const text: string | undefined = this.model.exportText();
    this.update();
    if (text === undefined) return;
    this.busy = true;
    try {
      const context = this.getUIContext().getHostContext() as common.UIAbilityContext;
      if (await ShuangpinFiles.write(context, text)) this.message = $r('app.string.settings_file_exported');
    } catch (error) { this.message = (error as Error).message || $r('app.string.settings_file_write_failed'); }
    finally { this.busy = false; }
  }

  private remove(): void {
    this.getUIContext().showAlertDialog({ title: $r('app.string.settings_remove_custom_shuangpin'),
      message: $r('app.string.settings_remove_custom_shuangpin_body'),
      primaryButton: { value: $r('app.string.settings_cancel'), action: (): void => {} },
      secondaryButton: { value: $r('app.string.settings_delete'), action: (): void => { this.model?.remove(); this.update(); } }
    });
  }

  @Builder
  help(title: Resource, message: Resource) {
    Button('?').type(ButtonType.Circle).width(28).height(28).accessibilityText(message)
      .onClick((): void => {
        this.getUIContext().showAlertDialog({ title: title, message: message,
          confirm: { value: $r('app.string.settings_ok'), action: (): void => {} } });
      })
  }

  @Builder
  part(part: string, title: Resource) {
    Column({ space: 8 }) {
      Text(title).fontSize(18).fontWeight(FontWeight.Medium).width('100%')
      ForEach(this.fields.filter((field: ShuangpinField): boolean => field.part === part), (field: ShuangpinField) => {
        Row({ space: 12 }) {
          Text(field.unit).fontSize(16).width(60)
          TextInput({ text: field.key }).maxLength(8).enabled(this.ready && !this.busy)
            .accessibilityText($r('app.string.settings_shuangpin_key_for', field.unit))
            .onChange((value: string): void => { this.model?.edit(field, value); this.update(); })
        }.width('100%')
      }, (field: ShuangpinField): string => `${field.part}/${field.unit}`)
    }.width('100%')
  }

  build() {
    Column({ space: 16 }) {
      Row({ space: 12 }) {
        Button($r('app.string.settings_back')).enabled(!this.busy).onClick((): void => this.askBack())
        Text($r('app.string.settings_custom_shuangpin')).fontSize(22).fontWeight(FontWeight.Bold).layoutWeight(1)
        this.help($r('app.string.settings_custom_shuangpin'), $r('app.string.settings_edit_shuangpin_help'))
      }.width('100%')
      Scroll() {
        Column({ space: 20 }) {
          if (this.dirty) { Text($r('app.string.settings_unsaved')).fontColor($r('sys.color.font_secondary')).width('100%') }
          else if (this.active) { Text($r('app.string.settings_using_custom_shuangpin')).fontColor($r('sys.color.font_secondary')).width('100%') }
          Row({ space: 8 }) {
            Text($r('app.string.settings_key_hints')).fontSize(16).layoutWeight(1)
            this.help($r('app.string.settings_key_hints'), $r('app.string.settings_shuangpin_key_hints_help'))
            Toggle({ type: ToggleType.Switch, isOn: this.hints }).enabled(this.ready && !this.busy)
              .onChange((value: boolean): void => { this.model?.setHints(value); this.update(); })
          }.width('100%')
          Select([{ value: $r('app.string.settings_shuangpin_template_xiaohe') }, { value: $r('app.string.settings_shuangpin_template_ziranma') }, { value: $r('app.string.settings_shuangpin_template_microsoft') }, { value: $r('app.string.settings_shuangpin_template_shoudao') },
            { value: $r('app.string.settings_shuangpin_template_sogou') }, { value: $r('app.string.settings_shuangpin_template_jiajia') }, { value: $r('app.string.settings_shuangpin_template_ziguang') }, { value: $r('app.string.settings_shuangpin_template_smart_abc') }, { value: $r('app.string.settings_shuangpin_template_guobiao') }])
            .selected(this.templateIndex).enabled(this.ready && !this.busy)
            .onSelect((index: number): void => this.chooseTemplate(index))
          Row({ space: 12 }) {
            Button($r('app.string.settings_import')).onClick((): void => this.requestImport())
            Button($r('app.string.settings_export')).enabled(this.problem.length === 0).onClick((): void => { this.exportFile(); })
            Button($r('app.string.settings_delete')).enabled(this.saved).onClick((): void => this.remove())
          }.enabled(this.ready && !this.busy).width('100%')
          if (this.problem.length > 0) { Text(this.problem).fontColor($r('sys.color.font_secondary')).width('100%') }
          if (this.message !== '') { Text(this.message).fontColor($r('sys.color.font_secondary')).width('100%') }
          if (!this.ready) { Button($r('app.string.settings_retry')).onClick((): void => this.reload()) }
          this.part('initials', $r('app.string.settings_shuangpin_initials'))
          this.part('finals', $r('app.string.settings_shuangpin_finals'))
          this.part('zero_initials', $r('app.string.settings_shuangpin_zero_initials'))
          if (this.keys.length > 0) {
            Text($r('app.string.settings_shuangpin_key_preview')).fontSize(18).fontWeight(FontWeight.Medium).width('100%')
            ForEach(this.keys.filter((key: ShuangpinKey): boolean => key.hint.length > 0), (key: ShuangpinKey) => {
              Text(`${key.key.toUpperCase()}  ${key.hint}`).fontSize(14).width('100%')
            }, (key: ShuangpinKey): string => key.key)
          }
        }.width('100%')
      }.layoutWeight(1)
      Button($r('app.string.settings_shuangpin_save_and_use')).enabled(this.ready && !this.busy && this.problem.length === 0)
        .onClick((): void => { this.model?.use(); this.update(); })
    }.padding(20).width('100%').height('100%').backgroundColor($r('app.color.start_window_background'))
  }
}
