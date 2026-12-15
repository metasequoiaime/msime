import { errorCode } from "../core/error-code";
import type { SettingsText } from "../settings/settings-language";
import { DraftImageError } from "./candidate-skin-images";

/** 皮肤目录加载器（`catalog::load`）给出的原因，换成用户能照着改的话。没列出的原因原样附在后面，免得把具体问题吞掉。 */
const reasons: [RegExp, string, string][] = [
  [
    /^name has invalid length$/,
    "名称不能为空，最多 80 个字节。",
    "Enter a name no longer than 80 bytes.",
  ],
  [
    /^description has invalid length$/,
    "说明最多 500 个字节。",
    "Use a description no longer than 500 bytes.",
  ],
  [
    /^invalid supports$|^missing supports$/,
    "至少要选一种候选排列和一种明暗模式。",
    "Choose at least one candidate layout and one color mode.",
  ],
  [
    /^invalid min_width_dip$/,
    "最小宽度要在 0 到 1000 之间。",
    "Set the minimum width between 0 and 1000.",
  ],
  [
    /^invalid corner_radius_dip$/,
    "圆角要在 0 到 32 之间。",
    "Set the corner radius between 0 and 32.",
  ],
  [
    /^invalid decoration$/,
    "装饰图的设置无效：顶部留白和宽度都要大于 0，并且要选一张图片。",
    "Choose a decoration image and set its top inset and width above 0.",
  ],
  [
    /decoration motion/,
    "装饰图的待机动效无效：周期要在 1200 到 8000 毫秒之间。",
    "Set the decoration motion period between 1200 and 8000 ms.",
  ],
  [
    /^invalid background$/,
    "背景图的设置无效：不透明度要在 0 到 1 之间。",
    "Set the background image opacity between 0 and 1.",
  ],
  [
    /candidate colors|candidate color exceeds/,
    "有颜色的写法无效，请用 #RRGGBB 或 #RRGGBBAA。",
    "Use #RRGGBB or #RRGGBBAA for candidate colors.",
  ],
  [
    /^invalid animation/,
    "动效设置无效：时长 40–600 毫秒，逐行间隔 0–80 毫秒。",
    "Set the animation duration to 40–600 ms and the row delay to 0–80 ms.",
  ],
  [
    /^image dimensions exceed limits$/,
    "图片太大：每边最多 2048 像素，全部图片合计最多 800 万像素。",
    "Images can be up to 2048 pixels per side and 8 million pixels total.",
  ],
  [
    /^animated image has too many frames$/,
    "动图最多 120 帧。",
    "Animated images can have up to 120 frames.",
  ],
  [
    /^image is too large$|^image is unavailable$/,
    "有图片读不出来或超过大小上限。",
    "An image is too large or could not be read.",
  ],
  [
    /^invalid skin id$|^manifest id does not match folder$/,
    "皮肤 ID 不可用。",
    "The skin ID is unavailable.",
  ],
];

export function manifestReasonMessage(
  reason: string,
  text: SettingsText = (chinese) => chinese,
): string {
  const known = reasons.find(([pattern]) => pattern.test(reason));
  return known
    ? text(known[1], known[2])
    : text(`清单里有无效的设置（${reason}）。`, `The manifest has an invalid setting (${reason}).`);
}

/** 保存失败时显示的话。宿主以 `{code, detail?}` 拒绝，`detail` 是清单没通过校验的具体原因。 */
export function candidateSkinSaveMessage(
  error: unknown,
  text: SettingsText = (chinese) => chinese,
): string {
  if (error instanceof DraftImageError) return error.localizedMessage(text);
  const detail =
    typeof error === "object" && error !== null && "detail" in error
      ? (error as { detail: unknown }).detail
      : null;
  switch (errorCode(error)) {
    case "candidate_skin_id":
      return text(
        "皮肤 ID 不可用：只能用小写英文字母、数字和 . _ -，以字母或数字开头，也不能与内置主题重名。",
        "Use lowercase letters, digits, periods, underscores, or hyphens in the skin ID. Start with a letter or digit, and choose an ID that differs from the built-in themes.",
      );
    case "candidate_skin_package":
      return typeof detail === "string" && detail
        ? text("皮肤没有通过校验：", "Skin validation failed. ") +
            manifestReasonMessage(detail, text)
        : text(
            "皮肤没有通过校验：包里的图片要和清单引用的完全一致，并带一张 PNG 或 JPEG 预览图。",
            "Skin validation failed. Include exactly the images referenced in the manifest and a PNG or JPEG preview.",
          );
    case "candidate_skin_file_type":
      return text(
        "图片格式不受支持：只能用 PNG、JPEG、GIF 和 WebP，预览图须为 PNG 或 JPEG。",
        "Use PNG, JPEG, GIF, or WebP images. Use PNG or JPEG for the preview.",
      );
    case "candidate_skin_file_path":
      return text(
        "图片的文件名或数量不符合要求。",
        "Check the image file names and the number of images.",
      );
    case "candidate_skin_too_large":
      return text(
        "图片太大：每张最多 1 MB、每边最多 2048 像素，合计最多 2 MB，预览图最多 256 KB。",
        "Images can be up to 1 MB each, 2048 pixels per side, and 2 MB total. The preview can be up to 256 KB.",
      );
    case "candidate_skin_image_invalid":
      return text(
        "有图片已损坏或无法解码，请换一张再试。",
        "An image is unreadable or damaged. Choose a different image and try again.",
      );
    case "candidate_skin_exists":
      return text("本地已有同 ID 的皮肤。", "A local skin already uses this ID.");
    case "storage":
      return text(
        "无法写入皮肤目录，请检查数据目录的权限后重试。",
        "Could not write to the skin directory. Check its permissions and try again.",
      );
    case "preview_failed":
      return text("无法生成预览图，请重试。", "Could not generate the preview. Try again.");
  }
  return text("保存失败，请重试。", "Could not save the skin. Try again.");
}
