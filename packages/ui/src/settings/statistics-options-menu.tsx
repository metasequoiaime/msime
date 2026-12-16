import { ControlledCheckbox } from "../core/controlled-checkbox";
import { ActionButton } from "./action-button";
import { useSettingsText } from "./settings-language";
import { retentionChoices, type StatisticsRetention } from "./typing-statistics-model";

const englishRetention: Record<StatisticsRetention, string> = {
  forever: "Keep forever",
  "30d": "Last 30 days",
  "90d": "Last 90 days",
  "180d": "Last 180 days",
  "365d": "Last 365 days",
};

// 手机菜单沿用原生 details/summary 展开状态，不另建 React 状态。
const menuSummary =
  "grid h-10 w-10 cursor-pointer list-none place-items-center rounded-xl border border-edge bg-card-solid text-2xl leading-none text-secondary hover:bg-[var(--button-secondary-hover)] hover:text-body [&::-webkit-details-marker]:hidden";
const menuPopover =
  "absolute top-12 right-0 flex w-[320px] max-w-[calc(100vw-32px)] flex-col overflow-hidden rounded-[20px] border border-edge bg-card-solid p-2 text-sm text-body shadow-[0_12px_40px_rgba(0,0,0,0.18)]";
const menuItem =
  "flex min-h-12 w-full items-center gap-3 rounded-xl border-0 bg-transparent px-3 py-3 text-left text-sm font-medium leading-5 text-body not-disabled:hover:bg-[var(--button-secondary-hover)]";

export function StatisticsOptionsMenu({
  className,
  enabled,
  busy,
  retention,
  onEnabledChange,
  onRetentionChange,
  onRefresh,
  onReset,
}: {
  className: string;
  enabled: boolean;
  busy: boolean;
  retention?: StatisticsRetention;
  onEnabledChange: (enabled: boolean) => void;
  onRetentionChange?: (retention: StatisticsRetention) => void;
  onRefresh: () => void;
  onReset: () => void;
}) {
  const text = useSettingsText();
  const options = text("统计选项", "Statistics options");
  const record = text("记录打字统计", "Record typing statistics");
  const cleanup = text("自动清理", "Keep history for");
  return (
    <div className={`${className} flex min-h-0 justify-end`}>
      <details className="relative z-[3]">
        <summary className={menuSummary} aria-label={options}>
          ⋯
        </summary>
        <div className={menuPopover} role="menu" aria-label={options}>
          <div className="px-3 pt-2 pb-3">
            <p className="m-0 text-base font-semibold leading-6">{options}</p>
            <p className="mt-1 mb-0 text-xs leading-5 text-secondary">
              {text(
                "统计只包含计数，不记录输入内容",
                "Statistics record counts without typed text.",
              )}
            </p>
          </div>
          <label className={`${menuItem} justify-between`}>
            <span className="min-w-0">{record}</span>
            <ControlledCheckbox
              aria-label={record}
              className="toggle shrink-0"
              checked={enabled}
              disabled={busy}
              onChange={onEnabledChange}
            />
          </label>
          {onRetentionChange && (
            <label className="flex flex-col gap-2 px-3 pt-2 pb-4">
              <span className="text-sm font-medium leading-5">{cleanup}</span>
              <select
                aria-label={cleanup}
                className="min-h-11 w-full rounded-xl border border-edge bg-subtle px-3 py-2 text-sm leading-5 text-body"
                value={retention ?? "forever"}
                disabled={busy}
                onChange={(event) => {
                  onRetentionChange(event.target.value as StatisticsRetention);
                }}
              >
                {retentionChoices.map(([value, label]) => (
                  <option key={value} value={value}>
                    {text(label, englishRetention[value])}
                  </option>
                ))}
              </select>
            </label>
          )}
          <div className="mx-3 my-1 border-t border-edge" />
          <ActionButton
            action={onRefresh}
            ariaBusy={busy}
            className={menuItem}
            disabled={busy}
            label={busy ? text("处理中…", "Working…") : text("刷新统计", "Refresh statistics")}
            role="menuitem"
          />
          <ActionButton
            action={onReset}
            className={`${menuItem} text-danger not-disabled:hover:bg-[color-mix(in_srgb,var(--danger-text)_8%,transparent)]`}
            disabled={busy}
            label={text("清空统计", "Clear statistics")}
            role="menuitem"
          />
        </div>
      </details>
    </div>
  );
}
