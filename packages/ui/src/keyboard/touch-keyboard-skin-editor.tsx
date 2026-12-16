import { AiSkinGeneration } from "./ai-skin-generation";
import { fullScreenColumn, fullScreenSurface } from "../core/full-screen-style";
import { useState } from "react";
import { ErrorAlert } from "../core/error-alert";
import { useTouchKeyboardSkinLibrary } from "./use-touch-keyboard-skin-library";
import { useTouchKeyboardSkinEditorState } from "./use-touch-keyboard-skin-editor-state";
import { ScreenKeyboardPreview } from "./screen-keyboard-preview";
import type { PreviewKey } from "./keyboard-layouts";
import { readAndCompressTouchSkinPhoto } from "./touch-skin-images";
import {
  hasReadableSkinText,
  skinColor,
  touchKeyboardBackgroundPresets,
  touchKeyboardSkinTemplates,
  type AiSkinClient,
  type CustomSkinLibraryClient,
  type TouchKeyboardSkinDesign,
  type TouchSkinKeyMaterial,
  type TouchSkinKeyShape,
} from "./touch-keyboard-skin-design";
import type { CommunitySkinClient } from "../community/community-skin-model";
import * as skin from "./touch-skin-style";
import * as doc from "../settings/document-style";
import { useSettingsText } from "../settings/settings-language";
import { SettingsPageHeader } from "../settings/settings-page-header";
import { ActionButton } from "../core/action-button";
import { FluentIcon } from "../core/fluent-icons";
import { GroupList, Row } from "../core/platform-controls";
import { SelectRow } from "../settings/select-row";
import { SliderRow } from "../settings/slider-row";
import { SwitchRow } from "../settings/switch-row";
import { CheckGlyph } from "../core/check-glyph";
import { ChevronGlyph } from "../core/chevron-glyph";
import { RgbColorRow } from "../settings/rgb-color-row";

const categoryTitles = {
  背景: "Background",
  按键: "Keys",
  文本: "Text",
  设计: "Design",
  我的: "My Skins",
} as const;

type Category = keyof typeof categoryTitles;

const presetTitles: Record<string, string> = {
  纯白: "Pure White",
  雾灰: "Mist Gray",
  曜黑: "Onyx",
  樱粉: "Cherry Blossom",
  晴空: "Clear Sky",
  嫩绿: "Spring Green",
  紫夜渐变: "Violet Night",
  极光渐变: "Aurora",
  森林渐变: "Forest",
  薄荷晨光: "Mint Sunrise",
  苔庭晨雾: "Moss Garden",
  竹影青瓷: "Bamboo Celadon",
  月下银砂: "Moonlit Silver",
  黑金刻度: "Black and Gold",
  樱雪糯米: "Cherry Snow",
  落日陶土: "Sunset Clay",
  冰川薄荷: "Glacier Mint",
  奶咖手账: "Latte Journal",
  水杉留白: "Metasequoia Minimal",
  复古纸感: "Vintage Paper",
  紫夜星光: "Violet Starlight",
  奶油桃桃: "Peaches and Cream",
  海盐渐变: "Sea Salt",
  工程蓝图: "Blueprint",
};

const percent = (value: number) => `${Math.round(value * 100)}%`;

export function TouchKeyboardSkinEditor({
  design,
  selected,
  theme,
  disabled,
  library,
  aiSkins,
  communitySkins,
  onChange,
  onUse,
  onClose,
  fullScreen = false,
  touchRows,
  phonePreview = false,
}: {
  design: TouchKeyboardSkinDesign;
  selected: boolean;
  theme: "dark" | "light";
  disabled?: boolean;
  library?: CustomSkinLibraryClient;
  aiSkins?: AiSkinClient;
  communitySkins?: CommunitySkinClient;
  onChange: (design: TouchKeyboardSkinDesign) => void;
  onUse: () => void;
  onClose: () => void;
  /** 作为独立视图呈现：覆盖整个设置界面，标题前带返回按钮，返回即 `onClose`，所以不再画「完成」。HarmonyOS 手机的皮肤页这样打开它，不在页面里就地展开。 */
  fullScreen?: boolean;
  /** HarmonyOS 手机按当前中文键盘绘制全屏预览。 */
  touchRows?: PreviewKey[][];
  /** Android/iOS 的就地编辑器也使用手机比例；HarmonyOS 全屏时由 `fullScreen` 覆盖。 */
  phonePreview?: boolean;
}) {
  const text = useSettingsText();
  const editorTitle = text("设计我的皮肤", "Design My Skin");
  const autosaveNotice = text(
    "修改后自动保存，键盘随即换上",
    "Changes save automatically and appear on the keyboard.",
  );
  const [category, setCategory] = useState<Category>("背景");
  const [photoError, setPhotoError] = useState(false);
  const [aiGenerationOpen, setAiGenerationOpen] = useState(false);
  const {
    saved,
    busy: libraryBusy,
    notice: libraryNotice,
    setNotice: setLibraryNotice,
    nameEditor,
    skinName,
    setSkinName,
    beginCreate,
    beginRename,
    cancelName,
    submitName,
    confirmation,
    requestMutation,
    cancelConfirmation,
    confirmMutation,
  } = useTouchKeyboardSkinLibrary(library);
  const saveNamedDesign = async () => {
    const result = await submitName(design);
    if (!result) return;
    setCategory("我的");
    if (result === "created") onUse();
  };
  const {
    apply,
    patch,
    undo: stepBack,
    redo: stepForward,
    canUndo,
    canRedo,
    reset,
    optimizeContrast,
  } = useTouchKeyboardSkinEditorState({ design, onChange });

  const editor = (
    <div
      className={`${fullScreen ? fullScreenColumn : skin.editor} ${skin.editorFilled}`}
      aria-label={text("自定义皮肤编辑器", "Custom skin editor")}
    >
      {fullScreen ? (
        <>
          <SettingsPageHeader title={editorTitle} onBack={onClose} level={2} />
          <p className={doc.generationNote}>{autosaveNotice}</p>
        </>
      ) : (
        <div className={skin.editorHeading}>
          <div className="section-title">
            {text("自定义皮肤", "Custom skin")}
            <small>{autosaveNotice}</small>
          </div>
          <ActionButton action={onClose} className="secondary" label={text("完成", "Done")} />
        </div>
      )}
      {/* 预览在控件上方：改哪一项都能马上看到键盘的样子。全屏时整块吸顶。 */}
      <div className={skin.previewDock(fullScreen)}>
        <div className={skin.previewCard}>
          <div className={skin.previewFrame(fullScreen)}>
            <ScreenKeyboardPreview
              theme={theme}
              skin="custom"
              customDesign={design}
              phone={fullScreen || phonePreview}
              touchRows={touchRows}
            />
          </div>
          <div className={skin.previewBar}>
            <ActionButton
              action={stepBack}
              className={skin.iconButton}
              disabled={!canUndo || disabled}
              ariaLabel={text("撤销设计", "Undo design")}
              label={<FluentIcon name="arrow_reset" />}
            />
            <ActionButton
              action={stepForward}
              className={skin.iconButton}
              disabled={!canRedo || disabled}
              ariaLabel={text("重做", "Redo")}
              label={<FluentIcon name="arrow_reset" className="-scale-x-100" />}
            />
            <span className={skin.previewBarSpacer} />
            {library && (
              <ActionButton
                action={beginCreate}
                className={skin.tonalButton}
                disabled={disabled || libraryBusy || saved.length >= 12}
                label={text("保存设计", "Save design")}
              />
            )}
            <ActionButton
              action={onUse}
              className="primary"
              disabled={disabled || selected}
              label={selected ? text("正在使用", "In use") : text("使用皮肤", "Use skin")}
            />
          </div>
        </div>
      </div>
      {aiGenerationOpen && aiSkins && library && (
        <AiSkinGeneration
          client={aiSkins}
          library={library}
          communitySkins={communitySkins}
          touchRows={touchRows}
          phonePreview={phonePreview}
          onUse={(design) => {
            apply(design);
            setLibraryNotice("ai-design-loaded");
          }}
          onClose={() => setAiGenerationOpen(false)}
        />
      )}
      {nameEditor && (
        <div
          className={skin.libraryDialog}
          role="dialog"
          aria-label={
            nameEditor.operation === "create"
              ? text("保存我的皮肤", "Save My Skin")
              : text("重命名皮肤", "Rename skin")
          }
        >
          <label>
            {text("皮肤名称", "Skin name")}
            <input
              aria-label={text("皮肤名称", "Skin name")}
              value={skinName}
              onChange={(event) => setSkinName(event.target.value)}
            />
          </label>
          <div>
            <ActionButton
              action={saveNamedDesign}
              className="primary"
              disabled={libraryBusy || !skinName.trim()}
              label={
                nameEditor.operation === "create"
                  ? text("确认保存", "Save")
                  : text("确认重命名", "Rename")
              }
            />
            <ActionButton
              action={cancelName}
              className="secondary"
              disabled={libraryBusy}
              label={text("取消", "Cancel")}
            />
          </div>
        </div>
      )}
      {confirmation && (
        <div
          className={skin.libraryDialog}
          role="alertdialog"
          aria-label={
            confirmation.operation === "update"
              ? text("确认更新已保存皮肤", "Update saved skin")
              : text("确认删除已保存皮肤", "Delete saved skin")
          }
        >
          <p>
            {confirmation.operation === "update"
              ? text(
                  `用当前设计更新“${confirmation.item.name}”？`,
                  `Update “${confirmation.item.name}” with the current design?`,
                )
              : text(`删除“${confirmation.item.name}”？`, `Delete “${confirmation.item.name}”?`)}
          </p>
          <div>
            <ActionButton
              action={() => void confirmMutation(design)}
              className={confirmation.operation === "delete" ? "danger" : "primary"}
              disabled={libraryBusy}
              label={
                confirmation.operation === "update"
                  ? text("确认更新", "Update")
                  : text("确认删除", "Delete")
              }
            />
            <ActionButton
              action={cancelConfirmation}
              className="secondary"
              disabled={libraryBusy}
              label={text("取消", "Cancel")}
            />
          </div>
        </div>
      )}
      {libraryNotice && (
        <p className={skin.libraryNotice} role="status">
          {libraryNotice}
        </p>
      )}
      {aiSkins && library && (
        <ActionButton
          action={() => setAiGenerationOpen(true)}
          className={skin.aiEntry}
          disabled={disabled || libraryBusy}
          ariaLabel="AI 皮肤抽卡"
          label={
            <>
              <FluentIcon name="sparkle" size={24} />
              <span className={skin.aiEntryText}>
                <strong>AI 皮肤抽卡</strong>
                <small>一次抽三款原创皮肤，喜欢就留下</small>
              </span>
              <ChevronGlyph size={16} />
            </>
          }
        />
      )}
      <div
        className={skin.editorTabs}
        role="tablist"
        aria-label={text("皮肤编辑分类", "Skin editor categories")}
      >
        {(
          ["背景", "按键", "文本", "设计", ...(library ? ["我的" as const] : [])] as Category[]
        ).map((item) => (
          <button
            type="button"
            role="tab"
            aria-selected={category === item}
            className={skin.editorTab(category === item)}
            onClick={() => setCategory(item)}
            key={item}
          >
            {text(item, categoryTitles[item])}
          </button>
        ))}
      </div>

      <div className={skin.editorControls}>
        {category === "背景" && (
          <>
            <GroupList title={text("预设", "Presets")}>
              <div className={skin.groupBody}>
                <div className={skin.backgroundGrid}>
                  {touchKeyboardBackgroundPresets.map((preset) => {
                    const chosen =
                      design.photo === undefined &&
                      design.background === preset.start &&
                      design.gradientEnd === preset.end &&
                      design.keyBackground === preset.keyBackground;
                    return (
                      <button
                        type="button"
                        className={skin.backgroundPreset}
                        aria-label={text(
                          `背景预设 ${preset.title}`,
                          `Background preset ${presetTitles[preset.title] ?? preset.title}`,
                        )}
                        aria-pressed={chosen}
                        onClick={() =>
                          patch({
                            photo: undefined,
                            background: preset.start,
                            gradientEnd: preset.end,
                            gradientHorizontal: false,
                            keyBackground: preset.keyBackground,
                            keyForeground: preset.keyForeground,
                            accent: preset.accent,
                            actionBackground: preset.actionBackground,
                          })
                        }
                        key={preset.title}
                      >
                        <span
                          className={skin.backgroundSwatch(chosen)}
                          style={{
                            background: `linear-gradient(135deg, ${skinColor(preset.start)}, ${skinColor(preset.end ?? preset.start)})`,
                          }}
                        >
                          {chosen && (
                            <span className={skin.backgroundCheck}>
                              <CheckGlyph />
                            </span>
                          )}
                        </span>
                        <span>
                          {text(preset.title, presetTitles[preset.title] ?? preset.title)}
                        </span>
                      </button>
                    );
                  })}
                </div>
              </div>
            </GroupList>
            <GroupList title={text("颜色", "Colors")}>
              <RgbColorRow
                title={
                  design.gradientEnd === undefined
                    ? text("背景颜色", "Background color")
                    : text("渐变起始色", "Gradient start color")
                }
                value={design.background}
                onChange={(background) => patch({ background })}
              />
              <SwitchRow
                title={text("渐变背景", "Gradient background")}
                checked={design.gradientEnd !== undefined}
                onChange={(checked) =>
                  patch({ gradientEnd: checked ? design.background : undefined })
                }
              />
              <RgbColorRow
                title={text("渐变结束色", "Gradient end color")}
                hidden={design.gradientEnd === undefined}
                value={design.gradientEnd ?? design.background}
                onChange={(gradientEnd) => patch({ gradientEnd })}
              />
              <SwitchRow
                title={text("横向渐变", "Horizontal gradient")}
                hidden={design.gradientEnd === undefined}
                checked={design.gradientHorizontal ?? false}
                onChange={(checked) => patch({ gradientHorizontal: checked })}
              />
            </GroupList>
            <GroupList title={text("照片壁纸", "Photo background")}>
              <Row
                title={text("照片", "Photo")}
                description={text(
                  "用自己的照片做键盘背景",
                  "Use a photo as the keyboard background.",
                )}
                detail={
                  design.photo ? text("已设为键盘背景", "Set as keyboard background") : undefined
                }
              >
                {design.photo && (
                  <button
                    type="button"
                    className={skin.rowActionDanger}
                    onClick={() => patch({ photo: undefined })}
                  >
                    {text("移除", "Remove")}
                  </button>
                )}
                <label className={skin.rowAction}>
                  {design.photo
                    ? text("更换照片", "Replace photo")
                    : text("选择照片", "Choose photo")}
                  <input
                    aria-label={text("选择皮肤照片", "Choose skin photo")}
                    type="file"
                    accept="image/*"
                    onChange={(event) => {
                      const file = event.target.files?.[0];
                      event.target.value = "";
                      if (!file) return;
                      setPhotoError(false);
                      void readAndCompressTouchSkinPhoto(file)
                        .then((photo) => patch({ photo }))
                        .catch(() => setPhotoError(true));
                    }}
                  />
                </label>
              </Row>
              {photoError && (
                <ErrorAlert className={skin.warning}>
                  {text(
                    "无法读取或压缩这张照片，请换一张再试。",
                    "Could not read or compress this photo. Try another one.",
                  )}
                </ErrorAlert>
              )}
              <SliderRow
                title={text("照片位置", "Photo position")}
                aria-label={text("照片位置", "Photo position")}
                hidden={!design.photo}
                wide
                min={0}
                max={1}
                step={0.01}
                value={design.photoPosition ?? 0.5}
                displayValue={percent(design.photoPosition ?? 0.5)}
                onChange={(photoPosition) => patch({ photoPosition })}
              />
              <SliderRow
                title={text("压暗照片", "Darken photo")}
                aria-label={text("压暗照片", "Darken photo")}
                hidden={!design.photo}
                wide
                min={0}
                max={0.8}
                step={0.01}
                value={design.photoShade ?? 0.25}
                displayValue={percent(design.photoShade ?? 0.25)}
                onChange={(photoShade) => patch({ photoShade })}
              />
            </GroupList>
            <GroupList title={text("纹理", "Texture")}>
              <SelectRow
                title={text("背景纹理", "Background texture")}
                aria-label={text("背景纹理", "Background texture")}
                value={design.pattern}
                onChange={(event) =>
                  patch({
                    pattern: Number(event.target.value) as TouchKeyboardSkinDesign["pattern"],
                  })
                }
              >
                <option value="0">{text("纯色", "Solid")}</option>
                <option value="1">{text("网点", "Dots")}</option>
                <option value="2">{text("网格", "Grid")}</option>
                <option value="3">{text("波纹", "Waves")}</option>
              </SelectRow>
              <SliderRow
                title={text("纹理强度", "Texture strength")}
                aria-label={text("纹理强度", "Texture strength")}
                hidden={design.pattern === 0}
                wide
                min={0}
                max={0.5}
                step={0.01}
                value={design.patternOpacity ?? 0.15}
                displayValue={percent(design.patternOpacity ?? 0.15)}
                onChange={(patternOpacity) => patch({ patternOpacity })}
              />
            </GroupList>
          </>
        )}

        {category === "按键" && (
          <>
            <GroupList title={text("颜色", "Colors")}>
              <RgbColorRow
                title={text("键帽颜色", "Keycap color")}
                value={design.keyBackground}
                onChange={(keyBackground) => patch({ keyBackground })}
              />
              <RgbColorRow
                title={text("功能键颜色", "Action key color")}
                value={design.actionBackground}
                onChange={(actionBackground) => patch({ actionBackground })}
              />
              <RgbColorRow
                title={text("边框颜色", "Border color")}
                value={design.customBorderColor ?? design.accent}
                onChange={(customBorderColor) => patch({ customBorderColor })}
              />
            </GroupList>
            <GroupList title={text("造型", "Shape and material")}>
              <SelectRow
                title={text("键帽造型", "Keycap shape")}
                aria-label={text("键帽造型", "Keycap shape")}
                value={design.keyShape ?? "rounded"}
                onChange={(event) => patch({ keyShape: event.target.value as TouchSkinKeyShape })}
              >
                <option value="rounded">{text("圆角", "Rounded")}</option>
                <option value="capsule">{text("胶囊", "Pill")}</option>
                <option value="ticket">{text("票券", "Ticket")}</option>
                <option value="pebble">{text("卵石", "Pebble")}</option>
              </SelectRow>
              <SelectRow
                title={text("键帽材质", "Keycap material")}
                aria-label={text("键帽材质", "Keycap material")}
                value={design.keyMaterial ?? "flat"}
                onChange={(event) =>
                  patch({ keyMaterial: event.target.value as TouchSkinKeyMaterial })
                }
              >
                <option value="flat">{text("哑光", "Matte")}</option>
                <option value="raised">{text("立体", "Raised")}</option>
                <option value="glass">{text("玻璃", "Glass")}</option>
                <option value="paper">{text("纸张", "Paper")}</option>
              </SelectRow>
              <SliderRow
                title={text("键帽不透明度", "Keycap opacity")}
                aria-label={text("键帽不透明度", "Keycap opacity")}
                wide
                min={0.25}
                max={1}
                step={0.01}
                value={design.keyOpacity ?? 1}
                displayValue={percent(design.keyOpacity ?? 1)}
                onChange={(keyOpacity) => patch({ keyOpacity })}
              />
              <SliderRow
                title={text("圆角", "Corner radius")}
                aria-label={text("自定义键帽圆角", "Custom keycap corner radius")}
                wide
                min={0}
                max={20}
                step={1}
                value={design.cornerRadius}
                displayValue={Math.round(design.cornerRadius)}
                onChange={(cornerRadius) => patch({ cornerRadius })}
              />
              <SliderRow
                title={text("边框", "Border")}
                aria-label={text("自定义键帽边框", "Custom keycap border")}
                wide
                min={0}
                max={2}
                step={0.5}
                value={design.borderWidth}
                displayValue={design.borderWidth.toFixed(1)}
                onChange={(borderWidth) => patch({ borderWidth })}
              />
              <SliderRow
                title={text("阴影", "Shadow")}
                aria-label={text("自定义键帽阴影", "Custom keycap shadow")}
                wide
                min={0}
                max={0.4}
                step={0.05}
                value={design.shadow}
                displayValue={percent(design.shadow)}
                onChange={(shadow) => patch({ shadow })}
              />
            </GroupList>
          </>
        )}

        {category === "文本" && (
          <>
            <GroupList title={text("文字", "Text")}>
              <SwitchRow
                title={text("等宽字形", "Monospaced text")}
                checked={design.monospaced}
                onChange={(monospaced) => patch({ monospaced })}
              />
              <RgbColorRow
                title={text("按键文字", "Key labels")}
                value={design.keyForeground}
                onChange={(keyForeground) => patch({ keyForeground })}
              />
              <RgbColorRow
                title={text("提示与工具栏", "Hints and toolbar")}
                value={design.accent}
                onChange={(accent) => patch({ accent })}
              />
              {!hasReadableSkinText(design) && (
                <p className={skin.warning}>
                  {text(
                    "部分文字与背景对比度偏低，建议调整配色。",
                    "Some text has low contrast against its background. Adjust the colors.",
                  )}
                </p>
              )}
            </GroupList>
            <div className={skin.footerAction}>
              <ActionButton
                action={optimizeContrast}
                className={skin.tonalButton}
                label={text("优化文字对比度", "Improve text contrast")}
              />
            </div>
          </>
        )}

        {category === "设计" && (
          <>
            <GroupList title={text("模板", "Templates")}>
              <div className={skin.groupBody}>
                <div className={skin.templateGrid}>
                  {touchKeyboardSkinTemplates.map((template) => (
                    <button
                      type="button"
                      className={skin.templateCard}
                      aria-label={text(
                        `皮肤模板 ${template.title}`,
                        `Skin template ${presetTitles[template.title] ?? template.title}`,
                      )}
                      onClick={() => apply(template.design)}
                      key={template.title}
                      style={{
                        background: `linear-gradient(135deg, ${skinColor(template.design.background)}, ${skinColor(template.design.gradientEnd ?? template.design.background)})`,
                        color: skinColor(template.design.accent),
                      }}
                    >
                      <ScreenKeyboardPreview
                        theme={theme}
                        skin="custom"
                        customDesign={template.design}
                        compact
                      />
                      <span>
                        {text(template.title, presetTitles[template.title] ?? template.title)}
                      </span>
                    </button>
                  ))}
                </div>
              </div>
            </GroupList>
            <div className={skin.footerAction}>
              <ActionButton
                action={reset}
                className="danger-text"
                label={text("重置我的皮肤", "Reset My Skin")}
              />
            </div>
          </>
        )}
        {category === "我的" && library && (
          <GroupList title={`${text("我的皮肤", "My Skins")} · ${saved.length}/12`}>
            <div className={skin.groupBody} aria-label={text("我的皮肤图库", "My Skins library")}>
              {libraryBusy && saved.length === 0 && (
                <p className={skin.libraryEmpty}>{text("正在读取…", "Loading…")}</p>
              )}
              {!libraryBusy && saved.length === 0 && (
                <p className={skin.libraryEmpty}>
                  {text(
                    "还没有命名保存的皮肤。调整满意后，点击“保存设计”。",
                    "No saved skins yet. Choose Save design to keep a skin.",
                  )}
                </p>
              )}
              <div className={skin.libraryList}>
                {saved.map((item) => (
                  <article key={item.id} className={skin.libraryCard}>
                    <button
                      type="button"
                      className={skin.libraryApply}
                      aria-label={text(
                        `应用已保存皮肤 ${item.name}`,
                        `Load saved skin ${item.name}`,
                      )}
                      onClick={() => {
                        apply(item.design);
                        setLibraryNotice("design-loaded");
                      }}
                    >
                      <ScreenKeyboardPreview
                        theme={theme}
                        skin="custom"
                        customDesign={item.design}
                        compact
                      />
                      <strong>{item.name}</strong>
                    </button>
                    <div className={skin.libraryActions}>
                      <ActionButton
                        action={() => requestMutation("update", item)}
                        className="secondary"
                        disabled={libraryBusy}
                        ariaLabel={text(
                          `用当前设计更新 ${item.name}`,
                          `Update ${item.name} with the current design`,
                        )}
                        label={text("更新", "Update")}
                      />
                      <ActionButton
                        action={() => beginRename(item)}
                        className="secondary"
                        disabled={libraryBusy}
                        ariaLabel={text(`重命名 ${item.name}`, `Rename ${item.name}`)}
                        label={text("重命名", "Rename")}
                      />
                      <ActionButton
                        action={() => requestMutation("delete", item)}
                        className="danger-text"
                        disabled={libraryBusy}
                        ariaLabel={text(`删除 ${item.name}`, `Delete ${item.name}`)}
                        label={text("删除", "Delete")}
                      />
                    </div>
                  </article>
                ))}
              </div>
            </div>
          </GroupList>
        )}
      </div>
    </div>
  );
  return fullScreen ? (
    <div className={fullScreenSurface} role="dialog" aria-modal="true" aria-label={editorTitle}>
      {editor}
    </div>
  ) : (
    editor
  );
}
