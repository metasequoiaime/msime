import { useContext, useEffect, useMemo, useRef, useState, type ReactNode } from "react";
import { GroupList, Row, Segmented, Select, Switch } from "../core/platform-controls";
import { ActionButton } from "../core/action-button";
import { ErrorAlert } from "../core/error-alert";
import { StatusMessage } from "../core/status-message";
import { useConfirm } from "../core/confirm";
import { errorCode } from "../core/error-code";
import { bytesToBase64 } from "../core/base64";
import { SettingsLanguageContext, useSettingsText } from "../settings/settings-language";
import { SelectRow } from "../settings/select-row";
import { SliderRow } from "../settings/slider-row";
import { TextInputRow } from "../settings/text-input-row";
import { HexColorRow } from "../settings/hex-color-row";
import { SettingsTextareaField } from "../settings/settings-textarea-field";
import { SettingsGroupBlock } from "../settings/settings-group-block";
import * as settings from "../settings/settings-style";
import type { BaseGlobalTheme } from "../theme/global-theme";
import { notifySkinCatalogChanged } from "./skin-catalog-changes";
import { skinSlotLabel, type ExternalSkin, type SkinCatalog } from "./external-skins";
import type { SkinImageReader } from "./skin-image";
import {
  animationPresets,
  blankDraft,
  builtinBases,
  candidateSkinBaseTitle,
  checkSkinId,
  decorationMotions,
  deriveSkinId,
  draftColorKeys,
  draftColorTitle,
  draftFromSkin,
  draftFromTheme,
  draftProblems,
  drawnBase,
  fixedMode,
  installedSkins,
  isWindowsLook,
  livelyAnimation,
  lookTemplateManifest,
  normalizeCandidateSkinDraft,
  paletteContrast,
  windowsLooks,
  type BackgroundFit,
  type CandidateSkinBase,
  type CandidateSkinDraft,
  type CandidateSkinEditorClient,
  type DecorationAlign,
  type DraftColorKey,
  type DraftImage,
  type DraftLayout,
  type DraftMode,
  type DraftPalette,
} from "./candidate-skin-draft";
import {
  DraftImageError,
  isAnimatedImage,
  readDraftImage,
  sniffImageType,
} from "./candidate-skin-images";
import { buildCandidateSkinPackage, type PreviewRenderer } from "./candidate-skin-package";
import { candidateSkinSaveMessage } from "./candidate-skin-editor-messages";
import {
  CandidateSkinModePreview,
  useMotionReplay,
  usePrefersReducedMotion,
} from "./candidate-skin-editor-preview";

/** 选一张图片：按钮打开系统的文件选择器（隐藏的文件输入框只接收结果，键盘焦点停在按钮上）。 */
function ImageRow({
  title,
  label,
  description,
  image,
  disabled,
  onPick,
  onRemove,
}: {
  title: string;
  /** 按钮的名字里用的图片名，例如「背景图」。 */
  label: string;
  description: ReactNode;
  image: DraftImage | null;
  disabled: boolean;
  onPick: (file: File) => void;
  onRemove: () => void;
}) {
  const text = useSettingsText();
  const input = useRef<HTMLInputElement>(null);
  return (
    <Row
      title={title}
      description={description}
      detail={
        <>
          {image && (
            <span className={`block ${settings.skinEditorImageName}`}>
              {image.fileName} · {image.width}×{image.height} · {Math.ceil(image.byteLength / 1024)}{" "}
              KB
              {image.animated ? text(" · 动图", " · Animated") : ""}
            </span>
          )}
        </>
      }
    >
      <span className={settings.skinEditorActions}>
        {image && (
          <ActionButton
            action={onRemove}
            disabled={disabled}
            label={text("移除", "Remove")}
            ariaLabel={text(`移除${label}`, `Remove ${label}`)}
          />
        )}
        <ActionButton
          action={() => input.current?.click()}
          disabled={disabled}
          label={image ? text("更换图片", "Replace image") : text("选择图片", "Choose image")}
          ariaLabel={text(
            `${image ? "更换" : "选择"}${label}`,
            `${image ? "Replace" : "Choose"} ${label}`,
          )}
        />
        <input
          ref={input}
          type="file"
          hidden
          tabIndex={-1}
          aria-hidden="true"
          accept="image/png,image/jpeg,image/gif,image/webp,.png,.jpg,.jpeg,.gif,.webp,.apng"
          onChange={(event) => {
            const file = event.target.files?.[0];
            event.target.value = "";
            if (file) onPick(file);
          }}
        />
      </span>
    </Row>
  );
}

/** 已安装皮肤的图片读进草稿，复制皮肤时用。 */
async function installedImage(
  read: SkinImageReader,
  skin: ExternalSkin,
  path: string | null | undefined,
): Promise<DraftImage | null> {
  if (!path) return null;
  const resource = await read(skin.id, path);
  const bytes = Uint8Array.from(resource.bytes);
  const type = sniffImageType(bytes);
  if (!type) return null;
  const data = bytesToBase64(bytes);
  const image = new Image();
  image.src = `data:${type};base64,${data}`;
  await image.decode();
  return {
    fileName: path,
    contentType: type,
    data,
    byteLength: bytes.length,
    width: image.naturalWidth,
    height: image.naturalHeight,
    animated: isAnimatedImage(bytes, type),
  };
}

type StartNotice = { canvas: boolean; omittedImages: boolean };

type Saved = { id: string; name: string; base: BaseGlobalTheme; replaced: boolean };

export interface CandidateSkinEditorProps {
  client: CandidateSkinEditorClient;
  /** 本机皮肤目录的最新扫描：检查 ID 是否已被占用，也是「复制已安装的皮肤」的来源。 */
  catalog: SkinCatalog | null;
  readImage?: SkinImageReader;
  /** 把刚保存的皮肤放进它所属的明暗槽位并启用，与「本地皮肤」卡片的开关相同。 */
  onUse: (id: string, base: BaseGlobalTheme) => void;
  /** 这个 ID 是否已在浅色或深色槽位里使用。 */
  inUse: (id: string) => boolean;
  /** 切到「本地皮肤」标签。 */
  onShowLocal: () => void;
  /** 一份要载入的草稿（例如以后的 AI 方案）；每次换成新的对象就重新载入一次。 */
  initialDraft?: CandidateSkinDraft;
  renderPreview?: PreviewRenderer;
}

/**
 * 桌面主题页「制作皮肤」标签：从空白、内置主题、Windows 外观或已安装的皮肤开始，编辑候选窗皮肤并保存到本机皮肤目录。
 *
 * 编辑的是一份草稿（`CandidateSkinDraft`），预览随草稿实时更新；保存时画出预览图、写出 `skin.toml`，交给宿主经共享安装器装入，之后它出现在「本地皮肤」里。替换已有的同 ID 皮肤之前一定先问。
 */
export function CandidateSkinEditor({
  client,
  catalog,
  readImage,
  onUse,
  inUse,
  onShowLocal,
  initialDraft,
  renderPreview,
}: CandidateSkinEditorProps) {
  const text = useSettingsText();
  const language = useContext(SettingsLanguageContext);
  const [draft, setDraft] = useState<CandidateSkinDraft>(() =>
    initialDraft ? normalizeCandidateSkinDraft(initialDraft) : blankDraft(),
  );
  const [pristine, setPristine] = useState(true);
  useEffect(() => {
    if (!initialDraft) return;
    setDraft(normalizeCandidateSkinDraft(initialDraft));
    setPristine(true);
  }, [initialDraft]);
  const [source, setSource] = useState("blank");
  const [starting, setStarting] = useState(false);
  const [startError, setStartError] = useState<"look" | "skin" | null>(null);
  const [startNotice, setStartNotice] = useState<StartNotice | null>(null);
  const [editingMode, setEditingMode] = useState<DraftMode>("light");
  const [orientation, setOrientation] = useState<DraftLayout>("horizontal");
  const [imageErrors, setImageErrors] = useState<
    Partial<Record<"background" | "decoration", { error: unknown }>>
  >({});
  const [ownId, setOwnId] = useState<string | null>(null);
  const [saving, setSaving] = useState(false);
  const [saveError, setSaveError] = useState<{ error: unknown } | null>(null);
  const [saved, setSaved] = useState<Saved | null>(null);
  const [showProblems, setShowProblems] = useState(false);
  const { confirm, confirmation } = useConfirm();
  const reducedMotion = usePrefersReducedMotion();
  const { phase, play } = useMotionReplay(draft, reducedMotion);
  const installed = useMemo(() => installedSkins(catalog), [catalog]);
  const taken = useMemo(
    () => new Set([...installed.keys()].filter((id) => id !== ownId)),
    [installed, ownId],
  );
  const idCheck = checkSkinId(draft.id, installed, ownId, text);
  const problems = draftProblems(draft, installed, ownId, text);
  const fixed = fixedMode(draft.base);
  const modes: DraftMode[] = fixed ? [fixed] : draft.modes;
  const shownMode: DraftMode = modes.includes(editingMode) ? editingMode : (modes[0] ?? "light");

  /** 改草稿。`derive` 时按新名称重新推导没被手改过的 ID。 */
  const update = (change: (current: CandidateSkinDraft) => CandidateSkinDraft) => {
    setPristine(false);
    setSaved(null);
    setSaveError(null);
    setDraft((current) => change(current));
  };
  const patch = (value: Partial<CandidateSkinDraft>) =>
    update((current) => ({ ...current, ...value }));
  const patchPalette = (mode: DraftMode, value: Partial<DraftPalette>) =>
    update((current) => ({
      ...current,
      palettes: { ...current.palettes, [mode]: { ...current.palettes[mode], ...value } },
    }));

  const load = (next: CandidateSkinDraft, notice: StartNotice | null = null) => {
    const named = next.name.trim();
    setDraft({
      ...next,
      id: next.idEdited ? next.id : named ? deriveSkinId(named, taken) : "",
    });
    setPristine(true);
    setSaved(null);
    setSaveError(null);
    setShowProblems(false);
    setOwnId(null);
    setStartNotice(notice);
    setImageErrors({});
  };

  const start = async () => {
    if (starting) return;
    if (!pristine) {
      const ok = await confirm({
        title: text("换一个起点？", "Change starting point?"),
        message: text(
          "当前的修改还没有保存，换一个起点会丢掉它们。",
          "Changing the starting point discards your unsaved changes.",
        ),
        confirmLabel: text("换起点", "Change starting point"),
        cancelLabel: text("取消", "Cancel"),
        danger: true,
      });
      if (!ok) return;
    }
    setStartError(null);
    const [kind, id = ""] = source.split(":");
    if (kind === "blank") return load(blankDraft());
    if (kind === "theme") return load(draftFromTheme(id as BaseGlobalTheme));
    setStarting(true);
    try {
      if (kind === "look" && isWindowsLook(id)) {
        // Windows 外观的配色只在 client-services 里有一份，按装皮肤的规则让宿主补齐。
        const template = await client.check({
          packageId: "template",
          manifest: lookTemplateManifest(id),
          files: {},
        });
        const next = draftFromSkin(template, {}, id);
        load({
          ...next,
          name: "",
          description: "",
          carried: { ...next.carried, version: "1.0", author: null, license: null },
        });
      } else if (kind === "skin") {
        const skin = catalog?.packages.find((entry) => entry.id === id);
        if (!skin) throw new Error("missing skin");
        const decorationPath =
          skin.decorationTopDip > 0 && skin.decorationWidthDip > 0
            ? skin.decorationImage === undefined
              ? skin.preview
              : skin.decorationImage
            : null;
        const [decoration, background] = readImage
          ? await Promise.all([
              installedImage(readImage, skin, decorationPath),
              installedImage(readImage, skin, skin.background?.image),
            ])
          : [null, null];
        const next = draftFromSkin(skin, { decoration, background });
        load(
          {
            ...next,
            name: `${skin.name} 副本`.slice(0, 40),
            id: deriveSkinId(`${skin.id}-copy`, taken),
            idEdited: true,
          },
          {
            canvas: skin.canvas === true,
            omittedImages: Boolean(decorationPath || skin.background) && !readImage,
          },
        );
      }
    } catch {
      setStartError(kind === "look" ? "look" : "skin");
    } finally {
      setStarting(false);
    }
  };

  const pickImage = (slot: "background" | "decoration", file: File) => {
    setImageErrors((current) => ({ ...current, [slot]: undefined }));
    void readDraftImage(file).then(
      (image) =>
        update((current) =>
          slot === "background"
            ? {
                ...current,
                background: {
                  image,
                  fit: current.background?.fit ?? "cover",
                  opacity: current.background?.opacity ?? 1,
                },
              }
            : {
                ...current,
                decoration: current.decoration
                  ? { ...current.decoration, image }
                  : {
                      image,
                      topInset: 24,
                      width: Math.max(
                        1,
                        Math.min(160, Math.round((image.width / image.height) * 40) || 96),
                      ),
                      align: "right",
                      motion: "none",
                      motionPeriodMs: 3000,
                    },
              },
        ),
      (error: unknown) => setImageErrors((current) => ({ ...current, [slot]: { error } })),
    );
  };

  const save = async (replace = false): Promise<void> => {
    if (saving) return;
    if (problems.length) {
      setShowProblems(true);
      return;
    }
    setSaving(true);
    setSaveError(null);
    try {
      const request = await buildCandidateSkinPackage(draft, renderPreview);
      const created = await client.create(request, replace || draft.id === ownId);
      setOwnId(created.id);
      setSaved({
        id: created.id,
        name: draft.name.trim(),
        base: drawnBase(draft.base),
        replaced: created.replaced,
      });
      setPristine(true);
      notifySkinCatalogChanged();
    } catch (error) {
      if (errorCode(error) === "candidate_skin_exists" && !replace) {
        setSaving(false);
        const existing = installed.get(draft.id);
        const ok = await confirm({
          title: text("替换已有的皮肤？", "Replace the existing skin?"),
          message: text(
            `本地已有 ID 为“${draft.id}”的皮肤${existing ? `「${existing}」` : ""}。保存会整体替换它，原来的配色和图片都不再保留。`,
            `The local skin${existing ? ` “${existing}”` : ""} already uses the ID “${draft.id}”. Saving replaces the whole skin, including its colors and images.`,
          ),
          confirmLabel: text("替换", "Replace"),
          cancelLabel: text("取消", "Cancel"),
          danger: true,
        });
        if (ok) return save(true);
        return;
      }
      setSaveError({ error });
    } finally {
      setSaving(false);
    }
  };

  const palette = draft.palettes[shownMode];
  const contrast = paletteContrast(palette, shownMode, text);
  const lowContrast = contrast.filter((reading) => !reading.ok);
  const problemFor = (field: string) =>
    showProblems ? problems.find((problem) => problem.field === field)?.message : undefined;
  const decoration = draft.decoration;
  const background = draft.background;
  const schema2Note = text(
    "打开后皮肤写成第 2 版清单，较早版本的输入法读不了它。",
    " This uses version 2 of the skin manifest, which older versions of the IME cannot read.",
  );
  const paletteModeTitle = shownMode === "dark" ? text("深色", "Dark") : text("浅色", "Light");
  const imageErrorMessage = (slot: "background" | "decoration") => {
    const failure = imageErrors[slot];
    if (!failure) return null;
    return failure.error instanceof DraftImageError
      ? failure.error.localizedMessage(text)
      : text("无法读取这张图片，请换一张再试。", "Could not read this image. Try a different one.");
  };

  return (
    <div className="flex flex-col gap-6">
      <section
        className={settings.skinEditorPreview(orientation === "horizontal")}
        aria-label={text("实时预览", "Live preview")}
      >
        <div className={settings.skinEditorPreviewBar}>
          <Segmented
            aria-label={text("预览的候选排列", "Preview layout")}
            options={[
              { value: "horizontal", label: text("横排", "Horizontal") },
              { value: "vertical", label: text("竖排", "Vertical") },
            ]}
            value={orientation}
            onChange={setOrientation}
          />
          <ActionButton
            action={play}
            disabled={!draft.animation.enabled || reducedMotion}
            label={text("播放动效", "Play animation")}
          />
        </div>
        <div className={settings.skinEditorPreviewModes}>
          {(["light", "dark"] as const).map((mode) => (
            <CandidateSkinModePreview
              key={mode}
              draft={draft}
              mode={mode}
              orientation={orientation}
              phase={phase}
              reducedMotion={reducedMotion}
            />
          ))}
        </div>
        {reducedMotion &&
          (draft.animation.enabled || (decoration && decoration.motion !== "none")) && (
            <StatusMessage className={settings.skinCardDescription}>
              {text(
                "系统开启了「减少动态效果」，预览不播放动效；各平台的候选窗同样不会播放。",
                "The system's reduced motion setting disables animations in the preview and candidate window.",
              )}
            </StatusMessage>
          )}
      </section>

      <GroupList title={text("起点", "Starting point")}>
        <Row
          title={text("从这里开始", "Start from")}
          description={text(
            "载入会用它的配色和设置重新填写下面的内容。",
            "Loading a starting point fills in its colors and settings.",
          )}
        >
          <span className={settings.skinEditorActions}>
            <Select
              aria-label={text("从这里开始", "Start from")}
              value={source}
              onChange={(event) => setSource(event.target.value)}
            >
              <option value="blank">{text("空白皮肤", "Blank skin")}</option>
              <optgroup label={text("内置主题", "Built-in themes")}>
                {builtinBases.map((id) => (
                  <option key={id} value={`theme:${id}`}>
                    {candidateSkinBaseTitle(id, language)}
                  </option>
                ))}
              </optgroup>
              <optgroup label={text("Windows 外观", "Windows appearances")}>
                {windowsLooks.map((look) => (
                  <option key={look.id} value={`look:${look.id}`}>
                    {candidateSkinBaseTitle(look.id, language)}
                  </option>
                ))}
              </optgroup>
              {!!catalog?.packages.length && (
                <optgroup label={text("复制已安装的皮肤", "Copy an installed skin")}>
                  {catalog.packages.map((skin) => (
                    <option key={skin.id} value={`skin:${skin.id}`}>
                      {skin.name}
                    </option>
                  ))}
                </optgroup>
              )}
            </Select>
            <ActionButton
              action={start}
              disabled={starting || saving}
              label={starting ? text("正在读取…", "Loading…") : text("载入", "Load")}
            />
          </span>
        </Row>
        {(startError || startNotice) && (
          <SettingsGroupBlock>
            {startError && (
              <ErrorAlert>
                {startError === "look"
                  ? text(
                      "无法读取这个外观的配色，请重试。",
                      "Could not read the appearance colors. Try again.",
                    )
                  : text(
                      "无法读取这款皮肤，请刷新本地皮肤后重试。",
                      "Could not read the skin. Refresh local skins and try again.",
                    )}
              </ErrorAlert>
            )}
            {startNotice && (
              <StatusMessage className={settings.skinCardDescription}>
                {text(
                  "已复制这款皮肤的配色、图片和动效；编辑器不支持的布局细节（内边距、字体、阴影等）不会带过来。",
                  "Copied the skin's colors, images, and animation. Layout details such as padding, fonts, and shadows are unavailable in the editor.",
                )}
                {startNotice.canvas &&
                  text(
                    "原皮肤用的是全贴图（canvas）底，编辑器不支持贴图面板，只保留了配色。",
                    " The original skin uses an image panel, so only its panel colors carried over.",
                  )}
                {startNotice.omittedImages &&
                  text(
                    "当前宿主读不出皮肤图片，图片没有复制。",
                    " This platform could not read the skin images, so they were omitted.",
                  )}
              </StatusMessage>
            )}
          </SettingsGroupBlock>
        )}
      </GroupList>

      <GroupList title={text("基本信息", "Basic information")}>
        <TextInputRow
          title={text("名称", "Name")}
          description={text("显示在本地皮肤的卡片上。", "Appears on the card in Local Skins.")}
          detail={problemFor("name")}
          label={text("皮肤名称", "Skin name")}
          placeholder={text("例如：秋日暖阳", "e.g. Autumn Sunshine")}
          value={draft.name}
          onChange={(name) =>
            update((current) => ({
              ...current,
              name,
              id: current.idEdited
                ? current.id
                : name.trim()
                  ? deriveSkinId(name.trim(), taken)
                  : "",
            }))
          }
        />
        <TextInputRow
          title={text("皮肤 ID", "Skin ID")}
          description={
            draft.idEdited
              ? text(
                  "皮肤文件夹的名字，只能用小写英文字母、数字和 . _ -。",
                  "The skin folder name can use lowercase letters, digits, periods, underscores, and hyphens.",
                )
              : text("按名称自动生成；也可以自己改。", "Generated from the name. You can edit it.")
          }
          detail={
            idCheck.kind === "ok" || (!draft.id && !showProblems) ? undefined : idCheck.message
          }
          label={text("皮肤 ID", "Skin ID")}
          aria-invalid={idCheck.kind === "error" && (draft.id !== "" || showProblems)}
          spellCheck={false}
          autoCapitalize="off"
          value={draft.id}
          onChange={(id) => patch({ id: id.trim(), idEdited: id.trim() !== "" })}
        />
        <SettingsGroupBlock>
          <SettingsTextareaField
            label={text("说明", "Description")}
            detail={problemFor("description")}
            ariaLabel={text("皮肤说明", "Skin description")}
            rows={2}
            value={draft.description}
            onChange={(description) => patch({ description })}
          />
        </SettingsGroupBlock>
        <SelectRow
          title={text("底色", "Base theme")}
          aria-label={text("底色", "Base theme")}
          description={text(
            `没设的颜色和圆角跟随它。${skinSlotLabel(drawnBase(draft.base))}。`,
            `Unset colors and corner radii follow the base theme. ${skinSlotLabel(drawnBase(draft.base), language)}.`,
          )}
          value={draft.base}
          onChange={(event) => {
            const base = event.target.value as CandidateSkinBase;
            const mode = fixedMode(base);
            patch({
              base,
              modes: mode ? [mode] : draft.modes.length ? draft.modes : ["light", "dark"],
            });
          }}
        >
          <optgroup label={text("内置主题", "Built-in themes")}>
            {builtinBases.map((id) => (
              <option key={id} value={id}>
                {candidateSkinBaseTitle(id, language)}
              </option>
            ))}
          </optgroup>
          <optgroup label={text("Windows 外观", "Windows appearances")}>
            {windowsLooks.map((look) => (
              <option key={look.id} value={look.id}>
                {candidateSkinBaseTitle(look.id, language)}
              </option>
            ))}
          </optgroup>
        </SelectRow>
        <Row
          title={text("候选排列", "Candidate layout")}
          description={text(
            "皮肤用在哪些候选排列下。",
            "Choose the layouts that can use the skin.",
          )}
          detail={problemFor("layouts")}
        >
          <span className={settings.skinEditorActions}>
            {(
              [
                ["horizontal", text("横排", "Horizontal")],
                ["vertical", text("竖排", "Vertical")],
              ] as const
            ).map(([layout, label]) => (
              <label key={layout} className="check-option">
                <input
                  type="checkbox"
                  className="platform-check"
                  checked={draft.layouts.includes(layout)}
                  onChange={(event) =>
                    patch({
                      layouts: (["horizontal", "vertical"] as const).filter((value) =>
                        value === layout ? event.target.checked : draft.layouts.includes(value),
                      ),
                    })
                  }
                />
                {label}
              </label>
            ))}
          </span>
        </Row>
        <Row
          title={text("明暗模式", "Color modes")}
          description={
            fixed
              ? text(
                  `底色「${candidateSkinBaseTitle(draft.base)}」是${fixed === "dark" ? "深色" : "浅色"}主题，皮肤只用在${fixed === "dark" ? "深色" : "浅色"}模式。`,
                  `“${candidateSkinBaseTitle(draft.base, "en")}” is a ${fixed} theme. This skin is used in ${fixed} mode.`,
                )
              : text(
                  "皮肤用在哪些明暗模式下，每种都有自己的配色。",
                  "Choose the modes that can use the skin. Each mode has its own colors.",
                )
          }
          detail={problemFor("modes")}
        >
          <span className={settings.skinEditorActions}>
            {(
              [
                ["light", text("浅色", "Light")],
                ["dark", text("深色", "Dark")],
              ] as const
            ).map(([mode, label]) => (
              <label key={mode} className="check-option">
                <input
                  type="checkbox"
                  className="platform-check"
                  disabled={fixed !== null}
                  checked={modes.includes(mode)}
                  onChange={(event) =>
                    patch({
                      modes: (["light", "dark"] as const).filter((value) =>
                        value === mode ? event.target.checked : draft.modes.includes(value),
                      ),
                    })
                  }
                />
                {label}
              </label>
            ))}
          </span>
        </Row>
      </GroupList>

      {modes.length > 0 && (
        <GroupList title={text("配色", "Colors")}>
          {modes.length > 1 && (
            <Row
              title={text("正在编辑", "Editing mode")}
              description={text(
                "浅色和深色模式各有一套配色。",
                "Light and dark modes have independent colors.",
              )}
            >
              <Segmented
                aria-label={text("正在编辑", "Editing mode")}
                options={[
                  { value: "light", label: text("浅色", "Light") },
                  { value: "dark", label: text("深色", "Dark") },
                ]}
                value={shownMode}
                onChange={setEditingMode}
              />
            </Row>
          )}
          {draftColorKeys.map((key: DraftColorKey) => (
            <HexColorRow
              key={`${shownMode}-${key}`}
              title={`${draftColorTitle(key, text)}${text(`（${paletteModeTitle}）`, ` (${paletteModeTitle})`)}`}
              value={palette[key]}
              onChange={(value) => patchPalette(shownMode, { [key]: value })}
            />
          ))}
          <Row
            title={text("选中竖条", "Selection bar")}
            description={text(
              "选中的候选前画一条强调色竖条。",
              "Show an accent bar next to the selected candidate.",
            )}
          >
            <Switch
              aria-label={text("选中竖条", "Selection bar")}
              checked={palette.showSelectedBar}
              onChange={(showSelectedBar) => patchPalette(shownMode, { showSelectedBar })}
            />
          </Row>
          <SettingsGroupBlock>
            <p
              className={`m-0 mb-2 text-[13px] ${lowContrast.length ? "text-danger" : "[color:var(--p-sub)]"}`}
            >
              {lowContrast.length
                ? text(
                    `有 ${lowContrast.length} 组文字对比度低于 4.5:1，可能看不清。`,
                    `${lowContrast.length} text color ${lowContrast.length === 1 ? "pair is" : "pairs are"} below 4.5:1 and may be hard to read.`,
                  )
                : text(
                    "文字对比度都不低于 4.5:1。",
                    "All text contrast ratios are at least 4.5:1.",
                  )}
            </p>
            <dl
              className={settings.skinEditorContrast}
              aria-label={text(
                `${paletteModeTitle}配色的文字对比度`,
                `${paletteModeTitle} palette text contrast`,
              )}
            >
              {contrast.map((reading) => (
                <div key={reading.label} className="contents">
                  <dt>{reading.label}</dt>
                  <dd className={settings.skinEditorContrastValue(reading.ok)}>
                    {reading.ratio.toFixed(1)}:1{reading.ok ? "" : text(" 偏低", " Low")}
                  </dd>
                </div>
              ))}
            </dl>
          </SettingsGroupBlock>
        </GroupList>
      )}

      <GroupList title={text("窗口", "Window")}>
        <Row
          title={text("自定义圆角", "Custom corner radius")}
          description={text(
            "关闭时用输入法自己的圆角。「候选窗口」页设了圆角时以那里为准。",
            "Uses the IME corner radius when off. A radius set in Candidate Window takes precedence.",
          )}
        >
          <Switch
            aria-label={text("自定义圆角", "Custom corner radius")}
            checked={draft.cornerRadius !== null}
            onChange={(on) => patch({ cornerRadius: on ? 8 : null })}
          />
        </Row>
        <SliderRow
          title={text("圆角", "Corner radius")}
          aria-label={text("圆角", "Corner radius")}
          hidden={draft.cornerRadius === null}
          min={0}
          max={32}
          value={draft.cornerRadius ?? 8}
          displayValue={`${draft.cornerRadius ?? 8} px`}
          valueText={text(`${draft.cornerRadius ?? 8} 像素`, `${draft.cornerRadius ?? 8} pixels`)}
          onChange={(cornerRadius) => patch({ cornerRadius })}
        />
        <SliderRow
          title={text("最小宽度", "Minimum width")}
          aria-label={text("最小宽度", "Minimum width")}
          description={text(
            "候选少时窗口也不会比它窄；0 表示随内容。",
            "Set a minimum width even when there are few candidates. Zero fits the content.",
          )}
          min={0}
          max={600}
          step={10}
          value={Math.min(draft.minWidth, 600)}
          displayValue={`${draft.minWidth} px`}
          valueText={text(`${draft.minWidth} 像素`, `${draft.minWidth} pixels`)}
          onChange={(minWidth) => patch({ minWidth })}
        />
      </GroupList>

      <GroupList title={text("背景图", "Background image")}>
        <ImageRow
          title={text("图片", "Image")}
          label={text("背景图", "background image")}
          description={text(
            "画在窗口底色之上、候选之下，按窗口圆角裁剪，浅色和深色模式共用。PNG、JPEG、GIF 或 WebP，不超过 1 MB。上面的文字对比度不计背景图，换图后请看预览确认文字清楚。",
            "The image goes behind candidates, follows the window corners, and is shared by both modes. Use PNG, JPEG, GIF, or WebP up to 1 MB. Check text legibility in the preview after changing the image.",
          )}
          image={background?.image ?? null}
          disabled={saving}
          onPick={(file) => pickImage("background", file)}
          onRemove={() => patch({ background: null })}
        />
        {imageErrors.background && <ErrorAlert>{imageErrorMessage("background")}</ErrorAlert>}
        <SelectRow
          title={text("填充方式", "Image fit")}
          aria-label={text("填充方式", "Image fit")}
          hidden={!background}
          value={background?.fit ?? "cover"}
          onChange={(event) =>
            background &&
            patch({ background: { ...background, fit: event.target.value as BackgroundFit } })
          }
        >
          <option value="cover">{text("铺满（裁掉多余部分）", "Cover (crop to fit)")}</option>
          <option value="contain">{text("完整显示", "Contain")}</option>
          <option value="stretch">{text("拉伸", "Stretch")}</option>
        </SelectRow>
        <SliderRow
          title={text("不透明度", "Opacity")}
          aria-label={text("不透明度", "Opacity")}
          hidden={!background}
          min={0}
          max={100}
          value={Math.round((background?.opacity ?? 1) * 100)}
          displayValue={`${Math.round((background?.opacity ?? 1) * 100)}%`}
          onChange={(value) =>
            background && patch({ background: { ...background, opacity: value / 100 } })
          }
        />
      </GroupList>

      <GroupList title={text("装饰图", "Decoration image")}>
        <ImageRow
          title={text("图片", "Image")}
          label={text("装饰图", "decoration image")}
          description={text(
            "候选窗上方的一张小图，例如吉祥物，底部压在窗口上沿。可以是 APNG 动图。",
            "A small image above the candidate window, with its base overlapping the top edge. Animated PNGs are supported.",
          )}
          image={decoration?.image ?? null}
          disabled={saving}
          onPick={(file) => pickImage("decoration", file)}
          onRemove={() => patch({ decoration: null })}
        />
        {imageErrors.decoration && <ErrorAlert>{imageErrorMessage("decoration")}</ErrorAlert>}
        <SliderRow
          title={text("顶部留白", "Top inset")}
          aria-label={text("顶部留白", "Top inset")}
          description={text(
            "窗口上方给装饰图留的高度。",
            "The height reserved above the window for the decoration.",
          )}
          hidden={!decoration}
          min={1}
          max={200}
          value={Math.min(decoration?.topInset ?? 24, 200)}
          displayValue={`${decoration?.topInset ?? 24} px`}
          onChange={(topInset) => decoration && patch({ decoration: { ...decoration, topInset } })}
        />
        <SliderRow
          title={text("装饰图宽度", "Decoration width")}
          aria-label={text("装饰图宽度", "Decoration width")}
          hidden={!decoration}
          min={1}
          max={400}
          value={Math.min(decoration?.width ?? 96, 400)}
          displayValue={`${decoration?.width ?? 96} px`}
          onChange={(width) => decoration && patch({ decoration: { ...decoration, width } })}
        />
        <SelectRow
          title={text("对齐", "Alignment")}
          aria-label={text("对齐", "Alignment")}
          hidden={!decoration}
          value={decoration?.align ?? "right"}
          onChange={(event) =>
            decoration &&
            patch({ decoration: { ...decoration, align: event.target.value as DecorationAlign } })
          }
        >
          <option value="left">{text("靠左", "Left")}</option>
          <option value="center">{text("居中", "Center")}</option>
          <option value="right">{text("靠右", "Right")}</option>
        </SelectRow>
        <SelectRow
          title={text("待机动效", "Idle motion")}
          aria-label={text("待机动效", "Idle motion")}
          description={
            text(
              "候选窗在屏幕上时装饰图的轻微动作。",
              "Animate the decoration while the candidate window is visible.",
            ) + schema2Note
          }
          hidden={!decoration}
          value={decoration?.motion ?? "none"}
          onChange={(event) =>
            decoration &&
            patch({
              decoration: { ...decoration, motion: event.target.value as typeof decoration.motion },
            })
          }
        >
          {decorationMotions.map((option) => (
            <option key={option.value} value={option.value}>
              {text(option.label, option.englishLabel)}
            </option>
          ))}
        </SelectRow>
        <SliderRow
          title={text("动效周期", "Motion period")}
          aria-label={text("动效周期", "Motion period")}
          hidden={!decoration || decoration.motion === "none"}
          min={1200}
          max={8000}
          step={100}
          value={decoration?.motionPeriodMs ?? 3000}
          displayValue={`${((decoration?.motionPeriodMs ?? 3000) / 1000).toFixed(1)} ${text("秒", "s")}`}
          onChange={(motionPeriodMs) =>
            decoration && patch({ decoration: { ...decoration, motionPeriodMs } })
          }
        />
      </GroupList>

      <GroupList title={text("候选窗动效", "Candidate window animation")}>
        <Row
          title={text("启用动效", "Enable animation")}
          description={
            text(
              "候选窗出现、消失和选中时的动画。",
              "Animate the candidate window when it opens, closes, or changes selection.",
            ) + schema2Note
          }
        >
          <Switch
            aria-label={text("启用动效", "Enable animation")}
            checked={draft.animation.enabled}
            onChange={(enabled) =>
              patch({
                animation: enabled
                  ? { ...livelyAnimation, ...draft.animation, enabled }
                  : { ...draft.animation, enabled },
              })
            }
          />
        </Row>
        {(
          [
            ["enter", text("出现", "Enter")],
            ["exit", text("消失", "Exit")],
            ["selection", text("选中", "Selection")],
          ] as const
        ).map(([key, title]) => (
          <SelectRow
            key={key}
            title={title}
            aria-label={title}
            hidden={!draft.animation.enabled}
            value={draft.animation[key]}
            onChange={(event) =>
              patch({
                animation: {
                  ...draft.animation,
                  [key]: event.target.value as typeof draft.animation.enter,
                },
              })
            }
          >
            {animationPresets.map((option) => (
              <option key={option.value} value={option.value}>
                {text(option.label, option.englishLabel)}
              </option>
            ))}
          </SelectRow>
        ))}
        <SliderRow
          title={text("时长", "Duration")}
          aria-label={text("时长", "Duration")}
          hidden={!draft.animation.enabled}
          min={40}
          max={600}
          step={10}
          value={draft.animation.durationMs}
          displayValue={`${draft.animation.durationMs} ${text("毫秒", "ms")}`}
          onChange={(durationMs) => patch({ animation: { ...draft.animation, durationMs } })}
        />
        <SliderRow
          title={text("逐行间隔", "Row delay")}
          aria-label={text("逐行间隔", "Row delay")}
          description={text(
            "出现时每行候选比上一行晚多久。",
            "The delay between candidate rows as the window appears.",
          )}
          hidden={!draft.animation.enabled}
          min={0}
          max={80}
          value={draft.animation.staggerMs}
          displayValue={`${draft.animation.staggerMs} ${text("毫秒", "ms")}`}
          onChange={(staggerMs) => patch({ animation: { ...draft.animation, staggerMs } })}
        />
      </GroupList>

      <GroupList title={text("保存", "Save")}>
        <SettingsGroupBlock>
          {showProblems && problems.length > 0 && (
            <div role="alert">
              <p className="m-0 mb-1 text-[13px] text-danger">
                {text("保存之前还要改这些：", "Fix these issues before saving.")}
              </p>
              <ul className={settings.skinEditorProblems}>
                {problems.map((problem) => (
                  <li key={`${problem.field}-${problem.message}`}>{problem.message}</li>
                ))}
              </ul>
            </div>
          )}
          {saveError && <ErrorAlert>{candidateSkinSaveMessage(saveError.error, text)}</ErrorAlert>}
          {saved && (
            <StatusMessage role="status" className={settings.skinCardDescription}>
              {text(
                `${saved.replaced ? "已替换" : "已保存"}「${saved.name}」，它已出现在「本地皮肤」中。`,
                `${saved.replaced ? "Replaced" : "Saved"} “${saved.name}” in Local Skins.`,
              )}
              {inUse(saved.id) &&
                text(
                  `正在使用：${skinSlotLabel(saved.base)}。`,
                  ` Active. ${skinSlotLabel(saved.base, language)}.`,
                )}
            </StatusMessage>
          )}
          <span className={`${settings.skinEditorActions} mt-2`}>
            <ActionButton
              action={() => save()}
              className="primary"
              disabled={saving}
              ariaBusy={saving}
              label={
                saving
                  ? text("正在保存…", "Saving…")
                  : ownId && draft.id === ownId
                    ? text("保存修改", "Save changes")
                    : text("保存皮肤", "Save skin")
              }
            />
            {saved && !inUse(saved.id) && (
              <ActionButton
                action={() => onUse(saved.id, saved.base)}
                label={text("立即使用", "Use skin")}
              />
            )}
            {saved && (
              <ActionButton
                action={onShowLocal}
                label={text("在本地皮肤中查看", "Show in Local Skins")}
              />
            )}
          </span>
        </SettingsGroupBlock>
      </GroupList>
      {confirmation}
    </div>
  );
}
