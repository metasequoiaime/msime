import * as style from "./community-style";
import { useSettingsText } from "../settings/settings-language";

export interface CommunityCardAuthorProps {
  prefix?: string;
  author: string;
  owned: boolean;
  private?: boolean;
  removed?: boolean;
  /** 先审后发的作品（脚本插件）还在审核，只有作者看得到。 */
  reviewing?: boolean;
}

/** Shared author line for community gallery cards. */
export function CommunityCardAuthor({
  prefix,
  author,
  owned,
  private: isPrivate = false,
  removed = false,
  reviewing = false,
}: CommunityCardAuthorProps) {
  const text = useSettingsText();
  return (
    <span className={style.cardAuthor}>
      {prefix && `${prefix} · `}
      {owned ? text("我的作品", "My post") : author}
      {isPrivate && text(" · 私有", " · Private")}
      {owned && removed && text(" · 已下架", " · Removed")}
      {owned && !removed && reviewing && text(" · 审核中", " · Under review")}
    </span>
  );
}
