import { useSettingsText } from "../settings-language";
import { GroupList, LinkRow, Row } from "../../core/platform-controls";
import { createSettingsDraftActions } from "../settings-draft-actions";
import { privacyUrl } from "../app-resources";
import { SettingsPageFieldset } from "../settings-page-fieldset";
import { useSettingsForm } from "../settings-form-context";
import { TelemetryRow } from "../telemetry-section";
import { PrivacyConsentRow } from "../privacy-consent-row";
import { ScreenCaptureProtectionGroup } from "../screen-capture-protection-row";
import { CommunityBlockedAuthorsRow } from "../community-blocked-authors-row";
import { useCommunityBlocks } from "../../community/community-block";

/**
 * 「我的 › 隐私」打开的页面：用几句话说清楚哪些数据留在手机上、什么时候才会发出去，下面是匿名使用统计的开关，最后才是去网页看完整隐私政策的链接。原来这一行直接打开隐私政策网页，点进去是一整篇法律文本，还离开了应用。
 *
 * 宿主提供「防止截屏」时（HarmonyOS），匿名使用统计下面多一组「截屏与录屏」；Android 的同一个开关在它自己的原生隐私页里。宿主提供屏蔽社区作者时，再多一组「社区」，里面是「已屏蔽的作者」。
 *
 * 这几句与仓库根目录的 PRIVACY.md（逐项的网络请求说明）一致：云联想默认关闭；语音、AI 对话只在使用时发出那一次的内容；皮肤、词库、统计不会自动上传；匿名使用统计默认开启、不含输入内容。
 */
export function PrivacySettingsPage() {
  const text = useSettingsText();
  const { busy, page, draft, setDraft, selectPage, openExternalUrl, showAiGeneration, client } =
    useSettingsForm();
  const blocks = useCommunityBlocks();
  const { onPreferencesChange } = createSettingsDraftActions({ setDraft });
  return (
    <SettingsPageFieldset
      disabled={busy}
      hidden={page !== "privacy"}
      ariaLabel={text("隐私", "Privacy")}
    >
      <GroupList title={text("你的数据", "Your Data")}>
        <Row
          title={text("打的字留在手机上", "Your typing stays on this device")}
          description={text(
            "输入在本机处理。「云联想」默认关闭，打开后才会把正在打的拼音发给 Google 输入工具。",
            "Typing is processed on your device. Cloud suggestions are off by default. Turning them on sends the Pinyin you type to Google Input Tools.",
          )}
        />
        {/* 不提供 AI 生成类功能的宿主（HarmonyOS）没有 AI 对话，这一句只说语音。 */}
        <Row
          title={
            showAiGeneration
              ? text(
                  "语音和 AI 对话只在用的时候发出",
                  "Voice and AI chats are sent when you use them",
                )
              : text("语音只在用的时候发出", "Audio is sent when you use voice input")
          }
          description={
            showAiGeneration
              ? text(
                  "只有你使用时，才把这一次的录音或文字发给你选的服务。",
                  "When you use the feature, the current recording or text goes to your chosen service.",
                )
              : text(
                  "只有你使用时，才把这一次的录音发给你选的服务。",
                  "When you use voice input, the current recording goes to your chosen service.",
                )
          }
        />
        <Row
          title={text(
            "皮肤、词库和统计不会自动上传",
            "Skins, dictionaries and statistics are never uploaded automatically",
          )}
          description={text(
            "只有你点「上传本机设置」或主动发布作品时才会上传。",
            "They are uploaded when you choose to upload local settings or publish your work.",
          )}
        />
      </GroupList>
      <GroupList title={text("匿名使用统计", "Anonymous Usage Statistics")}>
        <TelemetryRow
          value={draft?.usage_reporting}
          onChange={(usage_reporting) => onPreferencesChange({ usage_reporting })}
          onOpenDetails={() => selectPage("usage-reporting")}
        />
      </GroupList>
      <ScreenCaptureProtectionGroup client={client.screenCaptureProtection} />
      {blocks && (
        <GroupList title={text("社区", "Community")}>
          <CommunityBlockedAuthorsRow />
        </GroupList>
      )}
      <GroupList>
        {/* HarmonyOS 首次启动时由原生弹窗征得授权，这里显示授权状态并可重新打开弹窗。 */}
        <PrivacyConsentRow consent={client.privacyConsent} />
        <LinkRow
          title={text("完整隐私政策", "Full Privacy Policy")}
          external
          onClick={() => void openExternalUrl(privacyUrl)}
        />
      </GroupList>
    </SettingsPageFieldset>
  );
}
