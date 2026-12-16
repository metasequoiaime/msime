import { useEffect, useRef, useState } from "react";
import type { DictionaryClient, DictionaryUpdateStatus } from "../dictionary/dictionary-contracts";
import { subscribeToInterval } from "../core/use-interval";
import { useAsyncGeneration } from "./use-async-generation";
import { useSettingsText } from "./settings-language";

/** 「自动更新词库」做什么：解释开关，收进它的「?」，不当作状态常驻。 */
export const DICTIONARY_AUTO_UPDATE_DESCRIPTION =
  "每天自动检查兼容的词库版本，个人词条和学习记录保留";

/** 管理词库更新状态、两秒轮询与最新请求结果；实际检查、配置和回退由共享宿主执行。 */
export function useDictionaryUpdates(request: NonNullable<DictionaryClient["updates"]>) {
  const text = useSettingsText();
  const [status, setStatus] = useState<DictionaryUpdateStatus | null>(null);
  const [requestFailed, setRequestFailed] = useState(false);
  const generation = useAsyncGeneration(request);
  const pending = useRef<number | null>(null);
  const action = async (command: Parameters<typeof request>[0], enabled?: boolean) => {
    // 轮询等待当前请求，避免慢于两秒的读取或写入一直被新 tick 作废。
    if (command === "status" && pending.current === generation.current) return;
    const current = ++generation.current;
    pending.current = current;
    try {
      const next = await request(command, enabled);
      if (current === generation.current) {
        setStatus(next);
        setRequestFailed(false);
      }
    } catch {
      if (current === generation.current) setRequestFailed(true);
    } finally {
      // 旧客户端或被手动动作替换的请求，只能释放自己的占位。
      if (pending.current === current) pending.current = null;
    }
  };
  useEffect(() => {
    void action("status");
    const stopInterval = subscribeToInterval(() => {
      void action("status");
    }, 2000);
    return stopInterval;
  }, [request]);
  const running = status?.phase === "checking" || status?.phase === "downloading";
  let message = "";
  if (requestFailed) {
    message = text(
      "词库更新暂不可用，请稍后重试",
      "Dictionary updates are unavailable. Try again later.",
    );
  } else if (status?.error) {
    message = text(
      "更新失败，继续使用原词库",
      "The update failed. The previous dictionary is still in use.",
    );
  } else if (status?.phase === "checking") {
    message = text("正在检查词库更新…", "Checking for dictionary updates…");
  } else if (status?.phase === "downloading") {
    const downloaded = Math.floor(status.downloaded_bytes / 1048576);
    const total = Math.ceil(status.total_bytes / 1048576);
    message = text(
      `正在下载 ${downloaded} / ${total} MiB`,
      `Downloading ${downloaded} / ${total} MiB`,
    );
  } else if (status?.pending_restart) {
    message = text(
      "词库已准备好，下次启动输入法或重新打开键盘时生效",
      "The dictionary is ready. Restart the input method or reopen the keyboard to use it.",
    );
  } else if (status?.phase === "current") {
    message = text("词库已是最新版本", "The dictionary is up to date.");
  }
  return { status, running, message, action };
}
