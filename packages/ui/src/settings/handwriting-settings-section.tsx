import { useSettledSlider } from "../core/use-settled-slider";
import { useSettingsText } from "./settings-language";
import { SettingsGroupNote } from "./settings-group-note";
import * as surface from "../keyboard/panel-surface-style";
import { GroupList } from "../core/platform-controls";
import * as platform from "../core/platform-controls-style";
import { handwritingPrivacyText } from "./handwriting-platform-notice";
import { harmonyOsName } from "./label-helpers";
import * as settings from "./settings-style";
import { OpenPanelRow } from "./open-panel-row";
import { ActionRow } from "./action-row";
import { SettingsPreviewBlock } from "./settings-preview-block";
import { SelectRow } from "./select-row";
import { SliderRow } from "./slider-row";
import { useOptionalSettingsForm } from "./settings-form-context";
import type { HandwritingStrokeColor, MobileKeyboardFeedback } from "./mobile-keyboard-feedback";
import { HandwritingPadPreview } from "./handwriting-pad-preview";
import { keyboardThemeId } from "../theme/global-theme";

/** 文件里没有值时 HarmonyOS 键盘绘制所用的默认值（`KeyboardFeedback.DEFAULTS`），用于已加载设置中缺少的字段。 */
const DEFAULT_DELAY_MS = 600;
const DEFAULT_STROKE_COLOR: HandwritingStrokeColor = "follow_skin";
const DEFAULT_STROKE_WIDTH = 3;

const strokeColorOptions: readonly [HandwritingStrokeColor, string, string][] = [
  ["follow_skin", "跟随皮肤", "Follow skin"],
  ["black", "黑色", "Black"],
  ["white", "白色", "White"],
  ["blue", "蓝色", "Blue"],
];

/** HarmonyOS 手机的手写板设置：「书写」（识别延迟）和「笔迹」（墨迹颜色和粗细），隐私说明位于其下方，与 Android 的 `HandwritingPage` 的绘制一致。它们保存在键盘自己的设置文件里，所以改动会在键盘下次显示时生效。 */
function HarmonyHandwritingPadGroups({
  value,
  busy,
  onChange,
  preview,
}: {
  value: MobileKeyboardFeedback;
  busy: boolean;
  onChange: (value: MobileKeyboardFeedback) => void;
  /** 预览手写板用的皮肤；拿不到表单时不画预览。 */
  preview?: Pick<Parameters<typeof HandwritingPadPreview>[0], "theme" | "skin" | "customDesign">;
}) {
  const text = useSettingsText();
  const delayLabel = text("识别等待时间", "Recognition delay");
  const widthLabel = text("笔迹粗细", "Stroke width");
  const colorLabel = text("笔迹颜色", "Stroke color");
  const [delay, setDelay] = useSettledSlider(
    value.handwritingDelayMs ?? DEFAULT_DELAY_MS,
    (handwritingDelayMs) => onChange({ ...value, handwritingDelayMs }),
  );
  const [width, setWidth] = useSettledSlider(
    value.handwritingStrokeWidth ?? DEFAULT_STROKE_WIDTH,
    (handwritingStrokeWidth) => onChange({ ...value, handwritingStrokeWidth }),
  );
  return (
    <>
      {/* 预览跟着下面的设置走：拖动滑块时用正在拖的值，不等保存。 */}
      {preview && (
        <GroupList title={text("预览", "Preview")}>
          <div className={settings.phoneKeyboardPreview}>
            <HandwritingPadPreview
              {...preview}
              delayMs={delay}
              strokeColor={value.handwritingStrokeColor ?? DEFAULT_STROKE_COLOR}
              strokeWidth={width}
            />
          </div>
        </GroupList>
      )}
      <GroupList title={text("书写", "Writing")}>
        <SliderRow
          title={delayLabel}
          aria-label={delayLabel}
          min={200}
          max={1500}
          step={100}
          value={delay}
          valueText={`${delay}ms`}
          displayValue={`${delay}ms`}
          onChange={setDelay}
        />
      </GroupList>
      <div className={platform.group}>
        <GroupList title={text("笔迹", "Strokes")}>
          <SelectRow
            title={colorLabel}
            aria-label={colorLabel}
            disabled={busy}
            value={value.handwritingStrokeColor ?? DEFAULT_STROKE_COLOR}
            onChange={(event) =>
              onChange({
                ...value,
                handwritingStrokeColor: event.target.value as HandwritingStrokeColor,
              })
            }
          >
            {strokeColorOptions.map(([color, chinese, english]) => (
              <option key={color} value={color}>
                {text(chinese, english)}
              </option>
            ))}
          </SelectRow>
          <SliderRow
            title={widthLabel}
            aria-label={widthLabel}
            min={1}
            max={8}
            step={1}
            value={width}
            valueText={`${width}px`}
            displayValue={`${width}px`}
            onChange={setWidth}
          />
          <SettingsGroupNote>{handwritingPrivacyText("harmony", text)}</SettingsGroupNote>
        </GroupList>
      </div>
    </>
  );
}

/** 「手写输入」页每个平台一组：在键盘类宿主上是开启手写的方法、系统设置按钮、隐私说明和 SDK 的隐私行；在会打开自己面板的桌面宿主上是启动按钮和预览。 */
export function HandwritingSettingsSection({
  ios,
  android,
  harmony,
  macos,
  mobile,
  openSystemKeyboardSettings,
  openHandwriting,
  onOpenHandwriting,
  onOpenSdkPrivacy,
}: {
  ios: boolean;
  android: boolean;
  harmony: boolean;
  macos: boolean;
  mobile: boolean;
  openSystemKeyboardSettings?: () => void | Promise<void>;
  openHandwriting?: () => void | Promise<void>;
  onOpenHandwriting: () => void;
  /** 打开 Google ML Kit 的隐私条款；宿主无法打开外部链接时不传，这一行随之隐藏。鸿蒙用系统能力识别，从不显示它。 */
  onOpenSdkPrivacy?: () => void;
}) {
  const text = useSettingsText();
  const form = useOptionalSettingsForm();
  const padSettings = form?.mobileKeyboardFeedback;
  // HarmonyOS 手机只有手写板的「书写」和「笔迹」两组，隐私说明是「笔迹」的脚注，与 Android 的 `HandwritingPage` 一样不再附启用说明：启用输入法归首页状态卡片和欢迎流程，用户能走到这页调手写板，说明键盘已经在用。只有上报了这些字段的键盘才会读取它们，其他键盘上不显示这两组，页面退回启用说明。
  const harmonyPad =
    harmony && mobile && padSettings?.handwritingDelayMs !== undefined ? padSettings : undefined;
  const systemSettingsRow = (title: string, label: string) =>
    openSystemKeyboardSettings && (
      <ActionRow title={title} action={openSystemKeyboardSettings} label={label} />
    );
  const sdkPrivacyRow = onOpenSdkPrivacy && (
    <ActionRow
      title="隐私"
      description="Google ML Kit 的服务条款与数据说明"
      action={onOpenSdkPrivacy}
      label="手写 SDK 隐私说明"
    />
  );
  return ios ? (
    <GroupList title="iOS 键盘手写">
      <SettingsGroupNote>
        请在 iOS
        系统键盘设置中启用水杉键盘，并在键盘内切换到“手写”输入方案。首次使用会按需下载中文识别模型；需要开启“允许完全访问”才能下载模型，下载后可离线识别。
      </SettingsGroupNote>
      {systemSettingsRow("系统键盘设置", "打开系统键盘设置")}
      <SettingsGroupNote>{handwritingPrivacyText("ios")}</SettingsGroupNote>
      {sdkPrivacyRow}
    </GroupList>
  ) : android ? (
    <GroupList title="Android 键盘手写">
      <SettingsGroupNote>
        请在 Android 系统输入法设置中启用水杉键盘，再从键盘方案切换到“手写”。首次使用时按需下载
        Google ML Kit 中文手写模型；模型就绪后可离线识别。
      </SettingsGroupNote>
      {systemSettingsRow("系统输入法设置", "打开系统输入法设置")}
      <SettingsGroupNote>{handwritingPrivacyText("android")}</SettingsGroupNote>
      {sdkPrivacyRow}
    </GroupList>
  ) : harmony ? (
    harmonyPad && form ? (
      <HarmonyHandwritingPadGroups
        value={harmonyPad}
        busy={form.mobileKeyboardFeedbackBusy}
        onChange={(value) => void form.saveMobileKeyboardFeedback(value)}
        preview={{
          theme: form.keyboardPreviewTheme,
          skin: keyboardThemeId(form.globalTheme, form.draft.custom_theme),
          customDesign: form.customTouchKeyboardSkin,
        }}
      />
    ) : (
      <GroupList
        title={text(
          `${harmonyOsName(form?.host)} 键盘手写`,
          `${harmonyOsName(form?.host)} keyboard handwriting`,
        )}
      >
        <SettingsGroupNote>
          {mobile
            ? text(
                "请在系统输入法设置中启用水杉输入法，再从键盘的方案选择器切换到“手写”。",
                "Enable Metasequoia IME in system input settings, then choose Handwriting in the keyboard’s input scheme picker.",
              )
            : text(
                "请在系统输入法设置中启用水杉输入法；2-in-1 候选窗口不绘制键面，请先从悬浮工具栏打开屏幕键盘，再从方案选择器切换到“手写”。",
                "Enable Metasequoia IME in system input settings. Open the on-screen keyboard from the floating toolbar, then choose Handwriting in the input scheme picker.",
              )}
        </SettingsGroupNote>
        {systemSettingsRow(
          text("系统输入法设置", "System input settings"),
          text("打开系统输入法设置", "Open system input settings"),
        )}
        <SettingsGroupNote>{handwritingPrivacyText("harmony", text)}</SettingsGroupNote>
      </GroupList>
    )
  ) : macos ? (
    <GroupList title="macOS 手写识别板">
      {openHandwriting && (
        <OpenPanelRow
          title="打开手写识别板"
          description="使用鼠标或触控书写，识别后点击候选字复制"
          action={onOpenHandwriting}
          className={`secondary ${settings.openButton}`}
        />
      )}
      <SettingsPreviewBlock aria-label="手写识别板预览">
        <div className={surface.mock}>
          <div className={surface.mockCanvas}>
            <span className={surface.mockStroke}>水</span>
          </div>
          <div className={surface.mockCandidates}>
            <span>水</span>
            <span>永</span>
            <span>木</span>
            <span>未</span>
          </div>
        </div>
      </SettingsPreviewBlock>
      <SettingsGroupNote>
        从这里打开可识别并复制文字。要直接输入到应用，请在目标应用中从输入法悬浮工具栏或菜单打开手写板。
      </SettingsGroupNote>
    </GroupList>
  ) : (
    <GroupList title="手写识别板">
      <OpenPanelRow
        title="打开手写识别板"
        description="使用鼠标或触控方式手写输入，自动识别候选汉字"
        action={onOpenHandwriting}
        className={`secondary ${settings.openButton}`}
      />
      <SettingsPreviewBlock aria-label="手写识别板预览">
        <div className={surface.mock}>
          <div className={surface.mockCanvas}>
            <span className={surface.mockStroke}>水</span>
          </div>
          <div className={surface.mockCandidates}>
            <span>水</span>
            <span>永</span>
            <span>木</span>
            <span>未</span>
          </div>
        </div>
      </SettingsPreviewBlock>
    </GroupList>
  );
}
