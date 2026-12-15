import { formatZhNumber } from "../core/format-number";
import { quietBar, subText } from "./mobile-statistics-style";
import { Tiles } from "./mobile-statistics-parts";
import { useSettingsText } from "./settings-language";
import {
  percent,
  speedDelta,
  weekDelta,
  weekdayLabel,
  whole,
  type DayCount,
  type OverviewSummary,
} from "./typing-summary";

/** 头图的七根柱子，今天排在最后并用强调色，每根都标出星期几。 */
function WeekBars({ days }: { days: DayCount[] }) {
  const text = useSettingsText();
  const peak = Math.max(0, ...days.map((day) => day.count));
  const spoken = days
    .map((day) => {
      const weekday = weekdayLabel(day.day, text, true);
      const count = formatZhNumber(day.count);
      return text(
        `${weekday} ${count} 字`,
        `${weekday}: ${count} ${day.count === 1 ? "character" : "characters"}`,
      );
    })
    .join(text("，", "; "));
  return (
    <div
      className="flex h-[140px] items-end gap-2.5"
      role="img"
      aria-label={text(
        `近 7 天每天的字数：${spoken}`,
        `Daily characters over the last 7 days: ${spoken}`,
      )}
    >
      {days.map((day, index) => {
        const today = index === days.length - 1;
        const height = peak <= 0 ? 4 : Math.max(4, Math.round((day.count / peak) * 118));
        return (
          <div
            className="flex h-full min-w-0 flex-1 flex-col items-center justify-end gap-1.5"
            key={day.day}
          >
            <span
              className={`block w-full max-w-[30px] origin-bottom animate-ms-badge-in rounded-[6px] motion-reduce:animate-none ${today ? "bg-[var(--accent-color)]" : quietBar}`}
              style={{ height: `${height}px`, animationDelay: `${index * 40}ms` }}
            />
            <span
              className={`text-[11px] whitespace-nowrap ${today ? "text-[color:var(--p-text)]" : subText}`}
            >
              {weekdayLabel(day.day, text)}
            </span>
          </div>
        );
      })}
    </div>
  );
}

export function MobileStatisticsOverview({
  overview,
  card,
}: {
  overview: OverviewSummary;
  card: string;
}) {
  const text = useSettingsText();
  const delta = weekDelta(overview.week_total, overview.previous_week_total, text);
  const speedNote = speedDelta(overview.average_speed, overview.previous_average_speed, text);
  return (
    <>
      <section
        className={`${card} flex flex-col gap-[18px] px-4 pt-[18px] pb-3.5`}
        aria-label={text("近 7 天概览", "7-day overview")}
      >
        <div className="flex flex-col gap-1">
          <span className={`text-[13px] ${subText}`}>
            {text("近 7 天共输入", "Typed in the last 7 days")}
          </span>
          <span className="flex items-baseline gap-1.5">
            <span className="text-[40px] leading-[1.1] font-bold tracking-[-0.02em] tabular-nums">
              {formatZhNumber(overview.week_total)}
            </span>
            <span className={`text-[15px] ${subText}`}>
              {text("字", overview.week_total === 1 ? "character" : "characters")}
            </span>
          </span>
          <span
            className={`text-[13px] font-semibold ${delta ? "text-[color:var(--p-accent-text)]" : subText}`}
          >
            {delta ?? "—"}
          </span>
        </div>
        <WeekBars days={overview.last7} />
      </section>
      <Tiles
        card={card}
        tiles={[
          {
            label: text("平均速度", "Average speed"),
            value: whole(overview.average_speed),
            unit: text("字/分", "chars/min"),
            note: speedNote ?? text("近 7 天的活跃时间里", "While typing over the last 7 days"),
          },
          {
            label: text("首选命中", "First candidate"),
            value: percent(overview.first_candidate_rate),
            unit: "%",
            note:
              overview.first_candidate_rate === null
                ? text("选词满 50 次后显示", "Shown after 50 selections")
                : text("第一个候选就是你要的", "How often you picked the first suggestion"),
          },
          {
            label: text("少按键", "Keystrokes saved"),
            value: percent(overview.keystrokes_saved_rate),
            unit: "%",
            note: text("联想和整句帮你省下", "From predictions and full sentences"),
          },
          {
            label: text("连续使用", "Current streak"),
            value: String(overview.current_streak),
            unit: text("天", overview.current_streak === 1 ? "day" : "days"),
            note: text(
              `最长 ${overview.longest_streak} 天`,
              `Best: ${overview.longest_streak} ${overview.longest_streak === 1 ? "day" : "days"}`,
            ),
          },
        ]}
      />
    </>
  );
}
