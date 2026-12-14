import { errorCode } from "../core/error-code";
import {
  PRIVACY_CONSENT_REQUIRED,
  PRIVACY_CONSENT_REQUIRED_MESSAGE,
} from "../settings/privacy-consent-row";
import { clamp } from "../core/number";
import { utf8ByteLength } from "../core/text";
import type { useSettingsText } from "../settings/settings-language";
import type { LocalVoiceModel, LocalVoiceModelProgress } from "./local-models";

type Text = ReturnType<typeof useSettingsText>;
export type LocalModelText = readonly [chinese: string, english: string];
const chineseText: Text = (chinese) => chinese;

const LANGUAGE_NAMES = new Map<string, LocalModelText>([
  ["zh", ["中文", "Chinese"]],
  ["en", ["英语", "English"]],
  ["ja", ["日语", "Japanese"]],
  ["ko", ["韩语", "Korean"]],
  ["yue", ["粤语", "Cantonese"]],
]);

const ENGLISH_MODELS = new Map<string, Pick<LocalVoiceModel, "title" | "description">>([
  [
    "x-asr-zh-en-streaming",
    {
      title: "Chinese–English streaming",
      description:
        "Shows text as you speak, adds punctuation, and handles mixed Chinese and English. Supports hotwords from your dictionary.",
    },
  ],
  [
    "x-asr-zh-en-offline",
    {
      title: "Chinese–English full utterance",
      description:
        "Transcribes after each pause with higher accuracy than the streaming model. Adds punctuation, handles mixed Chinese and English, and supports dictionary hotwords.",
    },
  ],
  [
    "sense-voice-small",
    {
      title: "Fast full utterance",
      description:
        "Fastest at transcribing after you finish speaking. Supports Chinese, English, Japanese, Korean, and Cantonese. Matches hotwords by similar pronunciation.",
    },
  ],
  [
    "fun-asr-nano",
    {
      title: "High accuracy",
      description:
        "Highest accuracy for proper names and mixed Chinese and English. Uses about 1 GB of memory and is recommended for computers with at least 16 GB of RAM. Supports dictionary hotwords.",
    },
  ],
]);

/** 目录模型按固定标识翻译界面文案，其他宿主提供的名称和介绍照原样显示。 */
export function englishLocalModel(
  model: LocalVoiceModel,
): Pick<LocalVoiceModel, "title" | "description"> {
  return ENGLISH_MODELS.get(model.id) ?? model;
}

export function formatModelBytes(bytes: number, text: Text = chineseText): string {
  if (!Number.isFinite(bytes) || bytes <= 0) return text("未知", "Unknown");
  if (bytes >= 1e9) return `${(bytes / 1e9).toFixed(1)} GB`;
  if (bytes >= 1e6) return `${Math.round(bytes / 1e6)} MB`;
  return `${Math.max(1, Math.round(bytes / 1e3))} KB`;
}

export function localModelLanguages(
  languages: readonly string[],
  text: Text = chineseText,
): string {
  return languages
    .map((language) => {
      const names = LANGUAGE_NAMES.get(language);
      return names ? text(...names) : language;
    })
    .join(text("、", ", "));
}

export function localModelInUse(model: LocalVoiceModel, modelPath: string): boolean {
  const normalize = (path: string) => path.trim().replace(/[\\/]+$/, "");
  const path = normalize(modelPath);
  return path !== "" && path === normalize(model.path);
}

export function visibleLocalModels(
  models: readonly LocalVoiceModel[],
  mobile: boolean,
  modelPath: string,
): LocalVoiceModel[] {
  return models.filter(
    (model) => !mobile || !model.desktop_only || localModelInUse(model, modelPath),
  );
}

export function localModelProgressPercent(progress: LocalVoiceModelProgress | undefined): number {
  if (!progress || progress.total <= 0) return 0;
  if (progress.stage === "done") return 100;
  return clamp(Math.floor((progress.downloaded / progress.total) * 100), 0, 100);
}

export function localModelStageLabel(stage: string, text: Text = chineseText): string {
  switch (stage) {
    case "download":
      return text("下载中", "Downloading");
    case "import":
      return text("导入中", "Importing");
    case "verify":
      return text("校验中", "Verifying");
    case "extract":
      return text("解压中", "Extracting");
    case "done":
      return text("完成", "Done");
    default:
      return text("准备中", "Preparing");
  }
}

export function localModelErrorText(error: unknown): LocalModelText | null {
  switch (errorCode(error)) {
    case "local_model_cancelled":
      return null;
    case PRIVACY_CONSENT_REQUIRED:
      return [
        PRIVACY_CONSENT_REQUIRED_MESSAGE,
        "Go to Me › Privacy and agree to the Privacy Policy before downloading.",
      ];
    case "local_model_network":
      return [
        "下载失败：无法连接下载服务器。请检查网络，或设置下载镜像后再试。",
        "Could not reach the download server. Check your connection or set a download mirror and try again.",
      ];
    case "local_model_http_status":
      return [
        "下载失败：服务器拒绝了请求。请稍后重试，或更换下载镜像。",
        "The download server refused the request. Try again later or use a different mirror.",
      ];
    case "local_model_checksum_mismatch":
      return [
        "下载的文件校验不通过，已丢弃。请重试；若使用了镜像，请确认镜像内容完整。",
        "The downloaded file failed verification and was discarded. Try again and check that your mirror has the complete file.",
      ];
    case "local_model_size_mismatch":
      return [
        "下载失败：传输中途断开，文件没有下载完整。请检查网络后重试；若反复中断，请设置下载镜像。",
        "The download was interrupted. Check your connection and try again. Set a download mirror if it keeps failing.",
      ];
    case "local_model_embedded_mismatch":
      // 下载整份校验通过之后才发现对不上，说明是应用包里编进去的资源坏了，跟网络无关。
      return [
        "应用内置的模型数据不完整，请更新输入法后重试。",
        "The app’s bundled model data is incomplete. Update the input method and try again.",
      ];
    case "local_model_invalid_archive":
      return [
        "模型文件内容不完整或不安全，已丢弃。请重试。",
        "The model archive was incomplete or unsafe and was discarded. Try again.",
      ];
    case "local_model_invalid_mirror":
      return [
        "下载镜像地址无效，必须以 https:// 开头。",
        "The download mirror URL must start with https://.",
      ];
    case "local_model_io":
      return [
        "无法写入模型文件，请确认磁盘空间充足。",
        "Could not write the model files. Check available storage.",
      ];
    case "busy":
      return [
        "该模型正在下载，请等待完成或先取消。",
        "This model is downloading. Wait for it to finish or cancel the download.",
      ];
    case "local_model_unknown":
      return ["未知的模型。", "Unknown model."];
    case "local_model_invalid_root":
    case "unavailable":
      return ["无法访问模型存放目录。", "Could not access the model directory."];
    default:
      return ["操作失败，请重试。", "The operation failed. Try again."];
  }
}

/** 「从文件导入」失败时的提示：文件对不上的几种说法换成针对导入的，其余和下载相同。 */
export function localModelImportErrorText(error: unknown): LocalModelText | null {
  switch (errorCode(error)) {
    case "local_model_import_missing":
      return [
        "所选文件里缺少这个模型需要的文件，请对照上面列出的文件全部下载后一起选中。",
        "Some required files are missing. Download every file listed above and select them together.",
      ];
    case "local_model_import_unreadable":
      return [
        "读取所选文件失败，请确认文件仍在原处、已完整下载到本机后重新选择。",
        "Could not read the selected files. Make sure they are still available on this device, then select them again.",
      ];
    case "local_model_checksum_mismatch":
      return [
        "所选文件和模型目录里的校验值不符，可能没下载完整或版本不对，请重新下载后再导入。",
        "A selected file did not match the catalog checksum. Download the correct files again before importing.",
      ];
    case "local_model_size_mismatch":
      // 导入路径上还剩这个码的来源只有一处：文件按长度选中之后、复制之前又被改动（网盘同步之类）。
      // 内嵌资源对不上已经是单独的 local_model_embedded_mismatch，不再落进这里。
      return [
        "所选文件和选中时大小不符，可能正在被同步或修改，请重新选择后再导入。",
        "A file changed size after selection, possibly while being synced or edited. Select the files again to import them.",
      ];
    case "local_model_invalid_archive":
      return [
        "所选的模型压缩包内容不完整或不安全，已丢弃。请重新下载后再导入。",
        "The selected archive was incomplete or unsafe and was discarded. Download it again before importing.",
      ];
    case "busy":
      return [
        "该模型正在安装，请等待完成或先取消。",
        "This model is being installed. Wait for it to finish or cancel the installation.",
      ];
    default:
      return localModelErrorText(error);
  }
}

export function localModelErrorMessage(error: unknown): string | null {
  return localModelErrorText(error)?.[0] ?? null;
}

export function localModelImportErrorMessage(error: unknown): string | null {
  return localModelImportErrorText(error)?.[0] ?? null;
}

export function validModelMirror(mirror: string): boolean {
  if (mirror === "") return true;
  if (
    utf8ByteLength(mirror) > 2048 ||
    !mirror.startsWith("https://") ||
    mirror.slice("https://".length).startsWith("/") ||
    /[\s\u0000-\u001f\u007f]/.test(mirror) ||
    mirror.includes("?") ||
    mirror.includes("#")
  ) {
    return false;
  }
  let url: URL;
  try {
    url = new URL(mirror);
  } catch {
    return false;
  }
  return (
    url.protocol === "https:" && url.hostname !== "" && url.username === "" && url.password === ""
  );
}
