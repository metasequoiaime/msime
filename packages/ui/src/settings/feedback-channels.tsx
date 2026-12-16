import type { CSSProperties } from "react";
import { ActionButton } from "./action-button";
import { feedbackIcons } from "./app-resources";
import { useSettingsText } from "./settings-language";

// 品牌图标来自 yldm-tech/ai-logo（packages/static-svg，MIT）；QQ 使用 bytedance/IconPark 的 tencent-qq（Apache-2.0）路径，并为企鹅、围巾和嘴脚分别着色。
/** 彩色图标直接显示；GitHub 的单色图标随主题文字颜色变化。 */
const brandGlyph = "block size-6";
const monoGlyph =
  "block size-6 [background:var(--p-text)] [mask-image:var(--channel-icon)] [mask-position:center] [mask-repeat:no-repeat] [mask-size:contain] [-webkit-mask-image:var(--channel-icon)] [-webkit-mask-position:center] [-webkit-mask-repeat:no-repeat] [-webkit-mask-size:contain]";

export interface FeedbackChannelsProps {
  issuesUrl: string;
  feedbackCopied: boolean;
  onOpenIssues: () => void;
  onCopyGroup: () => void;
  onOpenTelegram: () => void;
  listClassName?: string;
  cardClassName: string;
  iconClassName: string;
  bodyClassName: string;
  titleClassName: string;
}

/** 应用内表单与 GitHub 报告页共用的反馈渠道。 */
export function FeedbackChannels({
  issuesUrl,
  feedbackCopied,
  onOpenIssues,
  onCopyGroup,
  onOpenTelegram,
  listClassName,
  cardClassName,
  iconClassName,
  bodyClassName,
  titleClassName,
}: FeedbackChannelsProps) {
  const text = useSettingsText();
  const channels: {
    id: string;
    icon: string;
    mono?: boolean;
    title: string;
    description: string;
    code: string;
    action: string;
    onClick: () => void;
  }[] = [
    {
      id: "github",
      icon: feedbackIcons.github,
      mono: true,
      title: "GitHub Issues",
      description: text(
        "适合提交可复现的问题、功能建议和开发讨论。",
        "Report reproducible issues, request features, and discuss development.",
      ),
      code: issuesUrl.replace("https://", ""),
      action: text("查看 Issues", "View issues"),
      onClick: onOpenIssues,
    },
    {
      id: "qq",
      icon: feedbackIcons.qq,
      title: text("QQ 交流群", "QQ group"),
      description: text(
        "适合中文用户进行日常交流、测试反馈和使用讨论。",
        "A Chinese-language group for questions and testing feedback.",
      ),
      code: text("群号：829919142", "Group ID: 829919142"),
      action: feedbackCopied ? text("已复制", "Copied") : text("复制群号", "Copy group ID"),
      onClick: onCopyGroup,
    },
    {
      id: "telegram",
      icon: feedbackIcons.telegram,
      title: text("Telegram 群组", "Telegram group"),
      description: text(
        "面向国际用户和开发者的即时讨论频道。",
        "Chat with international users and developers.",
      ),
      code: "t.me/msimegroup",
      action: text("打开群组", "Open group"),
      onClick: onOpenTelegram,
    },
  ];
  const cards = channels.map((channel) => (
    <div className={cardClassName} key={channel.id}>
      <div className={iconClassName} aria-hidden="true">
        {channel.mono ? (
          <span
            className={monoGlyph}
            style={{ "--channel-icon": `url("${channel.icon}")` } as CSSProperties}
          />
        ) : (
          <img className={brandGlyph} src={channel.icon} alt="" />
        )}
      </div>
      <div className={bodyClassName}>
        <div className={titleClassName}>{channel.title}</div>
        <p>{channel.description}</p>
        <code>{channel.code}</code>
      </div>
      <ActionButton action={channel.onClick} label={channel.action} />
    </div>
  ));
  return listClassName ? <div className={listClassName}>{cards}</div> : <>{cards}</>;
}
