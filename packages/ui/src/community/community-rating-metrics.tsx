import { formatZhNumber } from "../core/format-number";
import { useSettingsText } from "../settings/settings-language";
import { communityRating } from "./community-helpers";
import { CommunityMetrics } from "./community-metrics";

export interface CommunityRatingMetricsProps {
  count: number;
  /** 评分前显示下载数或收藏数。 */
  countLabel: "下载" | "收藏";
  ratingCount: number;
  ratingAverage: number;
}

/** Shared count and rating line used by community detail pages. */
export function CommunityRatingMetrics({
  count,
  countLabel,
  ratingCount,
  ratingAverage,
}: CommunityRatingMetricsProps) {
  const text = useSettingsText();
  const formattedCount = formatZhNumber(count);
  const formattedRatings = formatZhNumber(ratingCount);
  const noun = countLabel === "收藏" ? "save" : "download";
  return (
    <CommunityMetrics>
      {text(
        `${formattedCount} 人${countLabel}`,
        `${formattedCount} ${noun}${count === 1 ? "" : "s"}`,
      )}{" "}
      · {communityRating(ratingCount, ratingAverage, text)} ·{" "}
      {text(
        `${formattedRatings} 人评分`,
        ratingCount === 1 ? "1 rating" : `${formattedRatings} ratings`,
      )}
    </CommunityMetrics>
  );
}
