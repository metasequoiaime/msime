import { useId } from "react";
import type { CloudClipboardItem } from "./panel-client";
import { useSettingsText, type SettingsText } from "../settings/settings-language";
import * as cloud from "./cloud-panel-style";

export interface CloudClipboardHistoryProps {
  items: readonly CloudClipboardItem[];
  busy: boolean;
  copyAvailable: boolean;
  onChoose: (item: CloudClipboardItem, copyOnly?: boolean) => void;
  onRemove: (id: string) => void;
}

/** 条目下方的元信息，拼法与 macOS 原生云剪贴板窗口一致：置顶的写「已置顶」，再接来源设备名，用「 · 」连接。 */
export function cloudClipboardItemMeta(
  item: Pick<CloudClipboardItem, "pinned" | "device">,
  text: SettingsText = (chinese) => chinese,
): string {
  return [item.pinned === true ? text("已置顶", "Pinned") : "", item.device ?? ""]
    .filter(Boolean)
    .join(" · ");
}

/** 受控的云端历史列表，宿主操作与刷新由调用方负责。 */
export function CloudClipboardHistory({
  items,
  busy,
  copyAvailable,
  onChoose,
  onRemove,
}: CloudClipboardHistoryProps) {
  const listId = useId();
  const text = useSettingsText();
  return (
    <div className={cloud.clipboardList} aria-label={text("云端历史", "Cloud history")}>
      {items.length ? (
        items.map((item, index) => {
          const meta = cloudClipboardItemMeta(item, text);
          return (
            <article className={cloud.clipboardItem} key={item.id}>
              <button
                type="button"
                disabled={busy}
                // 元信息画在按钮里、跟着文字换行，但按钮的名称仍只是条目文字，元信息作为描述读出。
                aria-label={meta ? item.text : undefined}
                aria-describedby={meta ? `${listId}-${index}` : undefined}
                onClick={() => void onChoose(item)}
              >
                {item.text}
                {meta && (
                  <small className={cloud.clipboardItemMeta} id={`${listId}-${index}`}>
                    {meta}
                  </small>
                )}
              </button>
              {copyAvailable && (
                <button
                  type="button"
                  className={cloud.clipboardButton}
                  disabled={busy}
                  aria-label={text("复制此条云端记录", "Copy this entry")}
                  onClick={() => void onChoose(item, true)}
                >
                  {text("复制", "Copy")}
                </button>
              )}
              <button
                type="button"
                className={cloud.clipboardDelete}
                aria-label={text(`删除 ${item.text}`, `Delete ${item.text}`)}
                onClick={() => void onRemove(item.id)}
                disabled={busy}
              >
                {text("删除", "Delete")}
              </button>
            </article>
          );
        })
      ) : (
        <p className={cloud.clipboardNote}>{text("暂无云端历史", "No cloud history")}</p>
      )}
    </div>
  );
}
