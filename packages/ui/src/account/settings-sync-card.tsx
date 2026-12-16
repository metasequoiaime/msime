import { ActionButton } from "../core/action-button";
import { InfoTip } from "../core/info-tip";
import { StatusMessage } from "../core/status-message";
import { useSettingsText } from "../settings/settings-language";
import type { SettingsSyncClient } from "./account-model";
import * as account from "./account-style";
import { useSettingsSync } from "./use-settings-sync";

/** 上传本机设置、应用云端设置的卡片；鸿蒙手机因键盘扩展有独立沙箱，不展示它。 */
export function SettingsSyncCard({
  client,
  userId,
}: {
  client: SettingsSyncClient;
  userId: string;
}) {
  const text = useSettingsText();
  const title = text("设置同步", "Settings sync");
  const {
    schema,
    cloud,
    message,
    confirmation,
    setConfirmation,
    busy,
    load,
    runConfirmed,
    hasCloudSettings,
  } = useSettingsSync(client, userId);

  return (
    <section className={`${account.section} ${account.stack}`}>
      {/* 同步哪些设置：收进标题旁的「?」，不常驻卡片。 */}
      <div className="flex items-center gap-1.5">
        <h2 className={account.heading}>{title}</h2>
        <InfoTip subject={title}>
          {client.description ??
            text(
              "同步输入方案、繁体输出、键盘声音与触感、词库学习开关和皮肤。凭据、联网授权及输入内容不会随设置上传。",
              "Sync your input scheme, Traditional Chinese output, keyboard sound and haptics, dictionary learning, and skins. Uploading settings does not include credentials, network permissions, or typed text.",
            )}
        </InfoTip>
      </div>
      {cloud && (
        <p className={account.muted}>
          {text(`云端版本：${cloud.revision}`, `Cloud revision: ${cloud.revision}`)}
        </p>
      )}
      <div className={account.actionRow}>
        <ActionButton
          action={() => void load()}
          ariaBusy={busy}
          className="secondary"
          disabled={busy}
          label={text("刷新云端设置", "Refresh cloud settings")}
        />
        <ActionButton
          action={() => setConfirmation("upload")}
          ariaBusy={busy}
          className={account.primary}
          disabled={busy || !cloud || !schema}
          label={text("上传本机设置", "Upload this device’s settings")}
        />
        <ActionButton
          action={() => setConfirmation("apply")}
          ariaBusy={busy}
          className="secondary"
          disabled={busy || !cloud || !schema || !hasCloudSettings}
          label={text("下载并应用云端设置", "Download and apply cloud settings")}
        />
      </div>
      {busy && <StatusMessage role="status">{text("正在处理…", "Working…")}</StatusMessage>}
      {message && <StatusMessage role="status">{message}</StatusMessage>}
      {confirmation && (
        <div
          className={account.confirmation}
          role="alertdialog"
          aria-label={
            confirmation === "upload"
              ? text("确认上传本机设置", "Confirm settings upload")
              : text("确认应用云端设置", "Confirm applying cloud settings")
          }
        >
          <p className={account.note}>
            {confirmation === "upload"
              ? text(
                  "将更新云端对应设置，并保留其他平台专属设置。版本冲突时不会自动覆盖。",
                  "Updates the matching cloud settings while keeping settings specific to other platforms. If the cloud revision has changed, no settings are overwritten.",
                )
              : text(
                  "将替换本机对应设置，不会下载词库或开启数据上传。",
                  "Replaces matching settings on this device without downloading dictionaries or enabling data uploads.",
                )}
          </p>
          <div className={account.actionRow}>
            <ActionButton
              action={() => void runConfirmed()}
              ariaBusy={busy}
              className={account.primary}
              disabled={busy}
              label={
                confirmation === "upload"
                  ? text("确认上传", "Confirm upload")
                  : text("确认应用", "Confirm and apply")
              }
            />
            <ActionButton
              action={() => setConfirmation(null)}
              ariaBusy={busy}
              className="secondary"
              disabled={busy}
              label={text("取消", "Cancel")}
            />
          </div>
        </div>
      )}
    </section>
  );
}
