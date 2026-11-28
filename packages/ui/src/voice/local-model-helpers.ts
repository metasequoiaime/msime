import { errorCode } from "../core/error-code";
import {
  PRIVACY_CONSENT_REQUIRED,
  PRIVACY_CONSENT_REQUIRED_MESSAGE,
} from "../settings/privacy-consent-row";
import { clamp } from "../core/number";
import { utf8ByteLength } from "../core/text";
import type { LocalVoiceModel, LocalVoiceModelProgress } from "./local-models";

const LANGUAGE_NAMES: Record<string, string> = {
  zh: "中文",
  en: "英语",
  ja: "日语",
  ko: "韩语",
  yue: "粤语",
};

export function formatModelBytes(bytes: number): string {
  if (!Number.isFinite(bytes) || bytes <= 0) return "未知";
  if (bytes >= 1e9) return `${(bytes / 1e9).toFixed(1)} GB`;
  if (bytes >= 1e6) return `${Math.round(bytes / 1e6)} MB`;
  return `${Math.max(1, Math.round(bytes / 1e3))} KB`;
}

export function localModelLanguages(languages: readonly string[]): string {
  return languages.map((language) => LANGUAGE_NAMES[language] ?? language).join("、");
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

export function localModelStageLabel(stage: string): string {
  switch (stage) {
    case "download":
      return "下载中";
    case "import":
      return "导入中";
    case "verify":
      return "校验中";
    case "extract":
      return "解压中";
    case "done":
      return "完成";
    default:
      return "准备中";
  }
}

export function localModelErrorMessage(error: unknown): string | null {
  switch (errorCode(error)) {
    case "local_model_cancelled":
      return null;
    case PRIVACY_CONSENT_REQUIRED:
      return PRIVACY_CONSENT_REQUIRED_MESSAGE;
    case "local_model_network":
      return "下载失败：无法连接下载服务器。请检查网络，或设置下载镜像后再试。";
    case "local_model_http_status":
      return "下载失败：服务器拒绝了请求。请稍后重试，或更换下载镜像。";
    case "local_model_checksum_mismatch":
      return "下载的文件校验不通过，已丢弃。请重试；若使用了镜像，请确认镜像内容完整。";
    case "local_model_size_mismatch":
      return "下载失败：传输中途断开，文件没有下载完整。请检查网络后重试；若反复中断，请设置下载镜像。";
    case "local_model_embedded_mismatch":
      // 下载整份校验通过之后才发现对不上，说明是应用包里编进去的资源坏了，跟网络无关。
      return "应用内置的模型数据不完整，请更新输入法后重试。";
    case "local_model_invalid_archive":
      return "模型文件内容不完整或不安全，已丢弃。请重试。";
    case "local_model_invalid_mirror":
      return "下载镜像地址无效，必须以 https:// 开头。";
    case "local_model_io":
      return "无法写入模型文件，请确认磁盘空间充足。";
    case "busy":
      return "该模型正在下载，请等待完成或先取消。";
    case "local_model_unknown":
      return "未知的模型。";
    case "local_model_invalid_root":
    case "unavailable":
      return "无法访问模型存放目录。";
    default:
      return "操作失败，请重试。";
  }
}

/** 「从文件导入」失败时的提示：文件对不上的几种说法换成针对导入的，其余和下载相同。 */
export function localModelImportErrorMessage(error: unknown): string | null {
  switch (errorCode(error)) {
    case "local_model_import_missing":
      return "所选文件里缺少这个模型需要的文件，请对照上面列出的文件全部下载后一起选中。";
    case "local_model_import_unreadable":
      return "读取所选文件失败，请确认文件仍在原处、已完整下载到本机后重新选择。";
    case "local_model_checksum_mismatch":
      return "所选文件和模型目录里的校验值不符，可能没下载完整或版本不对，请重新下载后再导入。";
    case "local_model_size_mismatch":
      // 导入路径上还剩这个码的来源只有一处：文件按长度选中之后、复制之前又被改动（网盘同步之类）。
      // 内嵌资源对不上已经是单独的 local_model_embedded_mismatch，不再落进这里。
      return "所选文件和选中时大小不符，可能正在被同步或修改，请重新选择后再导入。";
    case "local_model_embedded_mismatch":
      // 导入的文件按长度认出、整份校验过、解压也完成了才走到内嵌资源核对，此时对不上的是
      // 应用包里编进去的模型数据（构建机换行转换之类），不是用户能修的网络或文件问题。
      return "应用内置的模型数据不完整，请更新输入法后重试。";
    case "local_model_invalid_archive":
      return "所选的模型压缩包内容不完整或不安全，已丢弃。请重新下载后再导入。";
    case "busy":
      return "该模型正在安装，请等待完成或先取消。";
    default:
      return localModelErrorMessage(error);
  }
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
