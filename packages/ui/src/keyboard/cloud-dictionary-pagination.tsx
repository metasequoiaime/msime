import * as cloud from "./cloud-panel-style";
import { ActionButton } from "../core/action-button";
import { useSettingsText } from "../settings/settings-language";

export interface CloudDictionaryPaginationProps {
  offset: number;
  hasMore: boolean;
  busy?: boolean;
  onPrevious: () => void;
  onNext: () => void;
}

/** Shared page navigation for cloud dictionary lists. */
export function CloudDictionaryPagination({
  offset,
  hasMore,
  busy = false,
  onPrevious,
  onNext,
}: CloudDictionaryPaginationProps) {
  const text = useSettingsText();
  const page = Math.floor(offset / 100) + 1;
  return (
    <div className={cloud.dictionaryPagination}>
      <ActionButton
        action={onPrevious}
        className={cloud.dictionaryButton}
        disabled={busy || offset === 0}
        label={text("上一页", "Previous page")}
      />
      <span>{text(`第 ${page} 页`, `Page ${page}`)}</span>
      <ActionButton
        action={onNext}
        className={cloud.dictionaryButton}
        disabled={busy || !hasMore}
        label={text("下一页", "Next page")}
      />
    </div>
  );
}
