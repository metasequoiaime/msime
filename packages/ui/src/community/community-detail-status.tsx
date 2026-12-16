import { CommunityMetrics } from "./community-metrics";
import { CommunityActionNotice } from "./community-action-notice";
import { StatusMessage } from "../core/status-message";
import { useSettingsText } from "../settings/settings-language";
import { CommunityRatingMetrics } from "./community-rating-metrics";

export interface CommunityDetailStatusProps {
  downloads: number;
  ratingCount: number;
  ratingAverage: number;
  myRating: number;
  detailBusy: boolean;
  actionNotice: string;
  loadingText?: string;
}

export function CommunityDetailStatus({
  downloads,
  ratingCount,
  ratingAverage,
  myRating,
  detailBusy,
  actionNotice,
  loadingText,
}: CommunityDetailStatusProps) {
  const text = useSettingsText();
  return (
    <>
      <CommunityRatingMetrics
        count={downloads}
        countLabel="下载"
        ratingCount={ratingCount}
        ratingAverage={ratingAverage}
      />
      {myRating > 0 && (
        <CommunityMetrics>
          {text(
            `我的评分：${myRating} 星`,
            myRating === 1 ? "Your rating: 1 star" : `Your rating: ${myRating} stars`,
          )}
        </CommunityMetrics>
      )}
      {detailBusy && (
        <StatusMessage role="status">
          {loadingText ?? text("正在读取详情…", "Loading details…")}
        </StatusMessage>
      )}
      {actionNotice && <CommunityActionNotice>{actionNotice}</CommunityActionNotice>}
    </>
  );
}
