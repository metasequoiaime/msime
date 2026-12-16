import { formatZhNumber } from "../core/format-number";
import { useSettingsText } from "../settings/settings-language";
import { CommunityCard } from "./community-card";
import { CommunityCardAuthor } from "./community-card-author";
import { communityRating, resourceKindTitle } from "./community-helpers";
import type { CommunityResource } from "./community-resource-model";
import * as style from "./community-style";

export interface CommunityResourceCardProps {
  item: CommunityResource;
  open: () => void;
}

/** 社区词库与回复模板的桌面卡片，打开动作由调用方提供。 */
export function CommunityResourceCard({ item, open }: CommunityResourceCardProps) {
  const text = useSettingsText();
  const saved = formatZhNumber(item.saves);
  return (
    <CommunityCard
      onClick={open}
      aria-label={text(`查看${resourceKindTitle(item.kind)} ${item.name}`, `Open ${item.name}`)}
    >
      <span className={style.resourceIcon} aria-hidden="true">
        {item.kind === "dictionary" ? "字" : "话"}
      </span>
      <strong className={style.cardTitle}>{item.name}</strong>
      <CommunityCardAuthor
        author={item.author}
        owned={item.owned}
        removed={item.moderation === "removed"}
      />
      <span className={style.resourceDescription}>
        {item.description ||
          (item.kind === "dictionary"
            ? text("共享词条", "Shared entries")
            : text("回复模板", "Reply template"))}
      </span>
      <span className={style.cardMetrics}>
        ☆ {communityRating(item.rating_count, item.rating_average, text)} ·{" "}
        {text(`${saved} 人收藏`, item.saves === 1 ? "1 save" : `${saved} saves`)}
      </span>
    </CommunityCard>
  );
}
