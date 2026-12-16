import { candidateSkinMegabytes } from "./community-helpers";
import { CommunityActionNotice } from "./community-action-notice";
import { CommunityDetailFrame } from "./community-detail-frame";
import { CommunityDetailSummary } from "./community-detail-summary";
import { CommunityInstallActions } from "./community-install-actions";
import { CommunityMetrics } from "./community-metrics";
import { CommunityModerationSection } from "./community-moderation-section";
import { CommunityReportSection } from "./community-report";
import { CommunityBlockAuthorSection } from "./community-block";
import type { CommunityReportReason } from "./community-report-model";
import { kindLabels, pluginKindTitle } from "../settings/plugin-catalog-helpers";
import { useSettingsText } from "../settings/settings-language";
import { communityPluginUnderReview, type CommunityPlugin } from "./community-plugin-model";
import { CommunityPluginCapabilities } from "./community-plugin-capabilities";

export interface CommunityPluginDetailProps {
  plugin: CommunityPlugin;
  actionBusy: boolean;
  detailBusy: boolean;
  actionNotice: string;
  error: string;
  signInRequired: boolean;
  installed: boolean;
  confirmReplace: boolean;
  confirmUnpublish: boolean;
  onLogin?: () => void;
  onBack: () => void;
  onInstall: (replace: boolean) => void;
  onCancelReplace: () => void;
  /** 给他人作品评分；不给时不画评分按钮（宿主不提供社区投稿类功能时）。 */
  onRate?: (stars: number) => void;
  onRequestUnpublish: () => void;
  onUnpublish: () => void;
  onCancelUnpublish: () => void;
  onReport?: (reason: CommunityReportReason, detail: string) => Promise<boolean>;
  /** 屏蔽这件作品的作者之后以提示语调用，由图库关掉详情并重读列表；不给时，或宿主不提供屏蔽（见 `CommunityBlocksContext`）时，不画「屏蔽作者」。 */
  onBlocked?: (notice: string) => void;
}

/** 插件详情的摘要、安装、评分、下架和举报展示；请求与确认状态由图库页面持有。 */
export function CommunityPluginDetail({
  plugin,
  actionBusy,
  detailBusy,
  actionNotice,
  error,
  signInRequired,
  installed,
  confirmReplace,
  confirmUnpublish,
  onLogin,
  onBack,
  onInstall,
  onCancelReplace,
  onRate,
  onRequestUnpublish,
  onUnpublish,
  onCancelUnpublish,
  onReport,
  onBlocked,
}: CommunityPluginDetailProps) {
  const text = useSettingsText();
  return (
    <CommunityDetailFrame
      backDisabled={actionBusy}
      onBack={onBack}
      error={error}
      signInRequired={signInRequired}
      onLogin={onLogin}
    >
      <CommunityDetailSummary
        title={plugin.name}
        noteParts={[
          pluginKindTitle(plugin.kind, text),
          plugin.author,
          plugin.version && `v${plugin.version}`,
        ]}
        owned={plugin.owned}
        ownedLabel={
          communityPluginUnderReview(plugin)
            ? text("我的作品 · 审核中", "My post · Under review")
            : undefined
        }
        moderation={plugin.moderation}
        description={plugin.description}
        metrics={
          <CommunityMetrics>
            {[
              plugin.plugin_id,
              plugin.license && text(`授权 ${plugin.license}`, `License ${plugin.license}`),
              candidateSkinMegabytes(plugin.size),
            ]
              .filter(Boolean)
              .join(" · ")}
          </CommunityMetrics>
        }
        downloads={plugin.downloads}
        ratingCount={plugin.rating_count}
        ratingAverage={plugin.rating_average}
        myRating={plugin.my_rating}
        detailBusy={detailBusy}
        actionNotice={actionNotice}
        loadingText={text("正在读取插件详情…", "Loading plugin details…")}
      />
      {communityPluginUnderReview(plugin) && (
        <CommunityActionNotice>
          {text(
            "脚本插件要经过管理员审核，通过后才会出现在社区里；审核前只有你自己看得到。",
            "Only you can see this script plugin until a moderator approves it.",
          )}
        </CommunityActionNotice>
      )}
      {plugin.kind === "script" && (
        <CommunityPluginCapabilities permissions={plugin.permissions ?? []} />
      )}
      <CommunityInstallActions
        installed={installed}
        installedContent={
          <CommunityActionNotice>
            {plugin.kind === "script"
              ? text(
                  "已安装，但还不会运行：要在「我的插件 → 脚本插件（实验）」里启用并授权。",
                  "Installed. Enable and grant permissions under My plugins → Script plugins (experimental) to run it.",
                )
              : text(
                  "已安装到插件目录，可在「我的插件」中选用。",
                  "Installed. You can select it in My plugins.",
                )}
          </CommunityActionNotice>
        }
        actionBusy={actionBusy}
        detailBusy={detailBusy}
        confirmReplace={confirmReplace}
        replaceAriaLabel={text("确认替换插件", "Confirm plugin replacement")}
        replaceMessage={text(
          `已安装同 id 的${kindLabels[plugin.kind]}“${plugin.plugin_id}”，安装会整体替换它。`,
          `A plugin with the ID “${plugin.plugin_id}” is already installed. Installing this plugin replaces it.`,
        )}
        onInstall={onInstall}
        onCancelReplace={onCancelReplace}
      />
      <CommunityModerationSection
        owned={plugin.owned}
        actionBusy={actionBusy}
        ratingDescription={text(
          "我的评分（安装后可评，可重新选择）",
          "Rate this plugin after installing it. You can change your rating later.",
        )}
        unpublishMessage={text(
          `下架后其他用户无法再下载，下载数和评分会清空；已安装的插件会保留。确定下架“${plugin.name}”吗？`,
          `Remove “${plugin.name}” from the community? This clears its download count and ratings. Installed copies stay available.`,
        )}
        confirmUnpublish={confirmUnpublish}
        onRate={onRate}
        onRequestUnpublish={onRequestUnpublish}
        onUnpublish={onUnpublish}
        onCancelUnpublish={onCancelUnpublish}
        unpublishLabel={text("下架这个插件", "Remove plugin from the community")}
        unpublishConfirmLabel={text("确认下架插件", "Confirm plugin removal")}
      />
      {!plugin.owned && onReport && (
        <CommunityReportSection actionBusy={actionBusy} onReport={onReport} />
      )}
      {!plugin.owned && onBlocked && (
        <CommunityBlockAuthorSection
          kind="plugins"
          id={plugin.id}
          author={plugin.author}
          actionBusy={actionBusy || detailBusy}
          onBlocked={onBlocked}
        />
      )}
    </CommunityDetailFrame>
  );
}
