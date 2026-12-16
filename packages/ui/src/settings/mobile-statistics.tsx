import { useId, useMemo, useState } from "react";
import { FluentIcon } from "../core/fluent-icons";
import { scopedKeyCounts, type DailyKeyCounts } from "./keyboard-heatmap";
import { MobileStatisticsOverview } from "./mobile-statistics-overview";
import { MobileStatisticsHabits } from "./mobile-statistics-habits";
import { MobileStatisticsKeys } from "./mobile-statistics-keys";
import {
  segmentTrack,
  segmentOn,
  statisticsCardClass,
  subText,
  type StatisticsLook,
} from "./mobile-statistics-style";
import { StatisticsBadges } from "./statistics-badges";
import type { TypingSummary } from "./typing-summary";
import type { TouchKeyLayoutStyle } from "../keyboard/touch-key-layout-styles";
import { useSettingsText } from "./settings-language";

export { statisticsCardClass, type StatisticsLook } from "./mobile-statistics-style";

type StatisticsTab = "overview" | "habits" | "keys" | "achievements";

const tabs: [StatisticsTab, string, string][] = [
  ["overview", "概览", "Overview"],
  ["habits", "习惯", "Habits"],
  ["keys", "按键", "Keys"],
  ["achievements", "成就", "Badges"],
];

/** 每个子标签页底部的那一行隐私说明。打开了「上传到云端」时不能再说只保存在本机。 */
function StatisticsFooter({ uploading }: { uploading: boolean }) {
  const text = useSettingsText();
  return (
    <p className={`m-0 flex items-center justify-center gap-1.5 text-[12px] ${subText}`}>
      <FluentIcon name="shield_lock" size={13} />
      {uploading
        ? text(
            "统计不包含输入内容，每日计数会上传到你的水杉账号",
            "Daily counts are uploaded to your Metasequoia account without typed text.",
          )
        : text(
            "新的统计只保存在本机，不包含输入内容",
            "New counts stay on this device and exclude typed text.",
          )}
    </p>
  );
}

/**
 * HarmonyOS 的 统计 标签页：分段控件 概览 / 习惯 / 按键 / 成就，下面是由共享的 `summary` 绘制的卡片（数字都在 Rust 里算好，这里只负责排版），最后是一行隐私说明。对应 Android 的 `StatisticsFragment`；和它一样没有 常用词 和 最常打错 卡片，因为统计从不保存输入过的内容。
 *
 * `dailyKeys` 和 Android 一样取自统计文档而不是摘要：按键热力图覆盖摘要的最近七天。
 */
export function MobileStatistics({
  look,
  summary,
  dailyKeys,
  uploading = false,
  layoutStyle,
}: {
  look: StatisticsLook;
  summary: TypingSummary;
  dailyKeys: DailyKeyCounts | undefined;
  /** 打开了「上传到云端」：底部的隐私说明随之改写。 */
  uploading?: boolean;
  /** 用户当前的按键布局样式与数字行，「按键」热力图照它画（HarmonyOS 手机）。 */
  layoutStyle?: TouchKeyLayoutStyle;
}) {
  const text = useSettingsText();
  const [tab, setTab] = useState<StatisticsTab>("overview");
  const id = useId();
  const card = statisticsCardClass(look);
  // 把时间窗口拼成一个字符串，这样只有窗口移动或计数变化时才重新求和。
  const weekKey = summary.overview.last7.map((day) => day.day).join(",");
  const keyCounts = useMemo(
    () => scopedKeyCounts(dailyKeys, weekKey ? weekKey.split(",") : []),
    [dailyKeys, weekKey],
  );
  return (
    <>
      <div
        className={`flex rounded-[9px] p-0.5 ${segmentTrack}`}
        role="tablist"
        aria-label={text("统计内容", "Typing statistics")}
      >
        {tabs.map(([value, chinese, english]) => {
          const on = tab === value;
          return (
            <button
              type="button"
              role="tab"
              id={`${id}-${value}-tab`}
              aria-controls={`${id}-${value}`}
              aria-selected={on}
              className={`flex h-8 flex-1 items-center justify-center rounded-[7px] border-0 text-[14px] ${on ? `${segmentOn} shadow-[0_1px_3px_rgba(0,0,0,0.12)]` : "bg-transparent text-[color:var(--p-text)]"}`}
              onClick={() => setTab(value)}
              key={value}
            >
              {text(chinese, english)}
            </button>
          );
        })}
      </div>
      <div
        className="flex flex-col gap-[22px]"
        role="tabpanel"
        id={`${id}-${tab}`}
        aria-labelledby={`${id}-${tab}-tab`}
      >
        {tab === "overview" && <MobileStatisticsOverview overview={summary.overview} card={card} />}
        {tab === "habits" && <MobileStatisticsHabits habits={summary.habits} card={card} />}
        {tab === "keys" && (
          <MobileStatisticsKeys
            keys={summary.keys}
            habits={summary.habits}
            counts={keyCounts}
            card={card}
            layoutStyle={layoutStyle}
          />
        )}
        {tab === "achievements" && (
          <StatisticsBadges achievements={summary.achievements} card={card} />
        )}
      </div>
      <StatisticsFooter uploading={uploading} />
    </>
  );
}
