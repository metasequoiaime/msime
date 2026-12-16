import { GroupList } from "../core/platform-controls";
import { useSettingsText } from "./settings-language";
import { ActionButton } from "./action-button";
import { EndpointSettingRow } from "./endpoint-setting-row";
import { SecretSettingRow } from "./secret-setting-row";
import { SegmentedRow } from "./segmented-row";
import { SettingsGroupNote } from "./settings-group-note";
import { SettingsManagerActions } from "./settings-manager-actions";
import { SettingsManagerBlock } from "./settings-manager-block";
import {
  useCloudClipboardRelay,
  type UseCloudClipboardRelayOptions,
} from "./use-cloud-clipboard-relay";

export interface CloudClipboardRelaySectionProps extends UseCloudClipboardRelayOptions {}

/** WebDAV 选项下面那段说明：数据怎么存、什么时候同步、坚果云的配额、凭据和回收站。 */
export const CLOUD_CLIPBOARD_WEBDAV_NOTE =
  "内容在本机加密，网盘只保存密文；打开面板或复制时同步，没有实时推送；坚果云免费账号每 30 分钟 600 次请求与其他应用共用；建议使用专用账号或专用应用密码，移除设备后更换应用密码；已删除的密文可能留在网盘回收站。";

/** 「剪贴板」页的「云剪贴板同步方式」：水杉账号、用户自建的中继（`docs/cloud-clipboard-relay.md`），或者宿主支持时的 WebDAV 网盘（`docs/cloud-clipboard-webdav.md`）。地址和凭据先在本组里填好、校验通过后点「保存」才写进设置，不会把填到一半的地址交给自动保存；WebDAV 保存前先「测试连接」，不通过不保存。 */
export function CloudClipboardRelaySection({
  relay,
  webdav,
  probeWebDav,
  disabled = false,
  onChange,
  onWebDavChange,
}: CloudClipboardRelaySectionProps) {
  const text = useSettingsText();
  const syncTitle = text("云剪贴板同步方式", "Cloud Clipboard sync method");
  const relayUrlTitle = text("中继地址", "Relay URL");
  const relayTokenTitle = text("中继令牌", "Relay token");
  const webdavUrlTitle = text("服务器地址", "Server URL");
  const webdavUsernameTitle = text("账号", "Username");
  const webdavPasswordTitle = text("应用密码", "App password");
  const returnToAccount = text("改回水杉账号", "Switch to Metasequoia account");
  const {
    mode,
    url,
    token,
    savedUrl,
    hasSavedToken,
    configured,
    urlIssue,
    tokenIssue,
    canSave,
    canSwitchToAccount,
    setMode,
    editUrl,
    editToken,
    save,
    switchToAccount,
    webdavAvailable,
    webdavConfigured,
    savedWebDavUrl,
    webdavUrl,
    webdavUsername,
    webdavPassword,
    hasSavedWebDavPassword,
    webdavUrlIssue,
    webdavUsernameIssue,
    webdavPasswordIssue,
    webdavProbe,
    canProbeWebDav,
    canSaveWebDav,
    editWebDavUrl,
    editWebDavUsername,
    editWebDavPassword,
    probeWebDav: runWebDavProbe,
    saveWebDav,
  } = useCloudClipboardRelay({ relay, webdav, probeWebDav, disabled, onChange, onWebDavChange });

  return (
    <GroupList title={syncTitle}>
      <SegmentedRow
        title={text("同步方式", "Sync method")}
        description={
          webdavAvailable
            ? text(
                "自建中继和 WebDAV 都不需要登录水杉账号：内容仍在本机加密，中继或网盘只保存密文，新设备照样要在已有设备上核对后点「允许」。",
                "Self-hosted relay and WebDAV work without a Metasequoia account. Clipboard contents are encrypted on your device. Verify and approve each new device from an existing one.",
              )
            : text(
                "自建中继不需要登录水杉账号：内容仍在本机加密，中继只保存密文，新设备照样要在已有设备上核对后点「允许」。",
                "A self-hosted relay works without a Metasequoia account. Clipboard contents are encrypted on your device. Verify and approve each new device from an existing one.",
              )
        }
        aria-label={syncTitle}
        options={[
          { value: "account", label: text("水杉账号", "Metasequoia account") },
          { value: "relay", label: text("自建中继", "Self-hosted relay") },
          ...(webdavAvailable ? [{ value: "webdav" as const, label: "WebDAV" }] : []),
        ]}
        value={mode}
        disabled={disabled}
        onChange={setMode}
      />
      {mode === "relay" && (
        <>
          <EndpointSettingRow
            title={relayUrlTitle}
            inputLabel={relayUrlTitle}
            description={text(
              "例如 https://relay.example.com/msime。必须是 HTTPS，证书要由公网信任的机构签发（自签证书和私有 CA 连不上）；HTTP 只用于本机测试（127.0.0.1）。",
              "Use an HTTPS URL such as https://relay.example.com/msime with a publicly trusted certificate. For local testing, use HTTP on a loopback address such as 127.0.0.1.",
            )}
            placeholder="https://relay.example.com/msime"
            value={url}
            disabled={disabled}
            onChange={editUrl}
          />
          {url !== "" && urlIssue && (
            <SettingsGroupNote role="status">{urlIssue}</SettingsGroupNote>
          )}
          <SecretSettingRow
            title={relayTokenTitle}
            label={relayTokenTitle}
            description={text(
              "由中继管理员生成，每个令牌对应中继上一份独立的云剪贴板。令牌只存在本机的设置里，不会随设置文件导出或账号同步。",
              "The relay administrator generates one token per clipboard. The token stays in this device’s settings and is excluded from exports and account sync.",
            )}
            value={token}
            placeholder={
              hasSavedToken
                ? text("留空以保留已保存的令牌", "Leave blank to keep the saved token")
                : undefined
            }
            disabled={disabled}
            onChange={editToken}
          />
          {token !== "" && tokenIssue && (
            <SettingsGroupNote role="status">{tokenIssue}</SettingsGroupNote>
          )}
          <SettingsManagerBlock>
            <SettingsManagerActions>
              <ActionButton
                label={text("保存中继设置", "Save relay settings")}
                disabled={!canSave}
                action={save}
              />
            </SettingsManagerActions>
          </SettingsManagerBlock>
          {configured && (
            <SettingsGroupNote role="status">
              {text(
                `云剪贴板现在经 ${savedUrl} 同步。换了地址或令牌后，本机要在中继上重新登记，并在其他设备上重新允许。`,
                `Cloud Clipboard syncs through ${savedUrl}. If you change the URL or token, register this device again and approve it from another device.`,
              )}
            </SettingsGroupNote>
          )}
        </>
      )}
      {mode === "webdav" && webdavAvailable && (
        <>
          <EndpointSettingRow
            title={webdavUrlTitle}
            inputLabel={webdavUrlTitle}
            description={text(
              "坚果云填 https://dav.jianguoyun.com/dav/ 即可，水杉会在里面自动建 msime-clipboard 文件夹，不用自己先建；其他网盘填它给的 WebDAV 地址。必须是 HTTPS，证书要由公网信任的机构签发。",
              "For Jianguoyun, enter https://dav.jianguoyun.com/dav/. Metasequoia creates the msime-clipboard folder. For other services, enter the WebDAV URL. Use HTTPS with a publicly trusted certificate.",
            )}
            placeholder="https://dav.jianguoyun.com/dav/"
            value={webdavUrl}
            disabled={disabled}
            onChange={editWebDavUrl}
          />
          {webdavUrl !== "" && webdavUrlIssue && (
            <SettingsGroupNote role="status">{webdavUrlIssue}</SettingsGroupNote>
          )}
          <EndpointSettingRow
            title={webdavUsernameTitle}
            inputLabel={webdavUsernameTitle}
            description={text(
              "网盘的登录账号，坚果云是登录邮箱。",
              "Enter your WebDAV username. For Jianguoyun, use the email address you sign in with.",
            )}
            value={webdavUsername}
            disabled={disabled}
            onChange={editWebDavUsername}
          />
          {webdavUsername !== "" && webdavUsernameIssue && (
            <SettingsGroupNote role="status">{webdavUsernameIssue}</SettingsGroupNote>
          )}
          <SecretSettingRow
            title={webdavPasswordTitle}
            label={webdavPasswordTitle}
            description={text(
              "在网盘的安全设置里为第三方应用生成的密码，不是登录密码。只存在本机的设置里，不会随设置文件导出或账号同步。",
              "Generate an app password in your cloud drive’s security settings. It stays on this device and is excluded from exports and account sync.",
            )}
            value={webdavPassword}
            placeholder={
              hasSavedWebDavPassword
                ? text("留空以保留已保存的应用密码", "Leave blank to keep the saved app password")
                : undefined
            }
            disabled={disabled}
            onChange={editWebDavPassword}
          />
          {webdavPassword !== "" && webdavPasswordIssue && (
            <SettingsGroupNote role="status">{webdavPasswordIssue}</SettingsGroupNote>
          )}
          <SettingsGroupNote>
            {text(
              CLOUD_CLIPBOARD_WEBDAV_NOTE,
              "Clipboard contents are encrypted before they leave this device. Sync runs when you open Cloud Clipboard or copy an entry. Jianguoyun free accounts share 600 requests per 30 minutes across apps. Use a dedicated account or app password and replace the password after removing a device. Deleted encrypted files may remain in your cloud drive’s trash.",
            )}
          </SettingsGroupNote>
          <SettingsManagerBlock>
            <SettingsManagerActions>
              <ActionButton
                label={text("测试连接", "Test connection")}
                disabled={!canProbeWebDav}
                action={runWebDavProbe}
              />
              <ActionButton
                label={text("保存 WebDAV 设置", "Save WebDAV settings")}
                disabled={!canSaveWebDav}
                action={saveWebDav}
              />
            </SettingsManagerActions>
          </SettingsManagerBlock>
          {webdavProbe.kind === "probing" && (
            <SettingsGroupNote role="status">
              {text("正在测试连接……", "Testing connection…")}
            </SettingsGroupNote>
          )}
          {webdavProbe.kind === "passed" && (
            <SettingsGroupNote role="status">
              {text("连接正常，可以保存。", "Connection successful. You can save these settings.")}
            </SettingsGroupNote>
          )}
          {webdavProbe.kind === "failed" && (
            <SettingsGroupNote role="status">{webdavProbe.message}</SettingsGroupNote>
          )}
          {webdavConfigured && (
            <SettingsGroupNote role="status">
              {text(
                `云剪贴板现在经 WebDAV 网盘 ${savedWebDavUrl} 同步。换了地址或账号后，本机要重新登记，并在其他设备上重新允许；换应用密码不用。`,
                `Cloud Clipboard syncs through WebDAV at ${savedWebDavUrl}. If you change the URL or username, register and approve this device again. You can change the app password without registering again.`,
              )}
            </SettingsGroupNote>
          )}
        </>
      )}
      {mode === "account" && webdavConfigured && (
        <SettingsManagerBlock>
          <SettingsGroupNote>
            {text(
              `云剪贴板现在经 WebDAV 网盘 ${savedWebDavUrl} 同步。改回水杉账号会清除本机保存的地址、账号和应用密码，网盘上的内容不受影响。`,
              `Cloud Clipboard syncs through WebDAV at ${savedWebDavUrl}. Switching to a Metasequoia account clears the saved URL, username, and app password from this device. Files on your cloud drive are kept.`,
            )}
          </SettingsGroupNote>
          <SettingsManagerActions>
            <ActionButton
              label={returnToAccount}
              disabled={!canSwitchToAccount}
              action={switchToAccount}
            />
          </SettingsManagerActions>
        </SettingsManagerBlock>
      )}
      {mode === "account" && configured && (
        <SettingsManagerBlock>
          <SettingsGroupNote>
            {text(
              `云剪贴板现在经自建中继 ${savedUrl} 同步。改回水杉账号会清除本机保存的中继地址和令牌，中继上的内容不受影响。`,
              `Cloud Clipboard syncs through the relay at ${savedUrl}. Switching to a Metasequoia account clears the saved relay URL and token from this device. Entries on the relay are kept.`,
            )}
          </SettingsGroupNote>
          <SettingsManagerActions>
            <ActionButton
              label={returnToAccount}
              disabled={!canSwitchToAccount}
              action={switchToAccount}
            />
          </SettingsManagerActions>
        </SettingsManagerBlock>
      )}
    </GroupList>
  );
}
