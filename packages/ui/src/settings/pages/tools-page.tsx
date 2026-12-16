import { useSettingsForm } from "../settings-form-context";
import { useSettingsText } from "../settings-language";
import { ClipboardHistorySection } from "../clipboard-history-section";
import { CLOUD_PANEL_SESSION_NOTE } from "../cloud-panel-session-notice";
import { GroupList } from "../../core/platform-controls";
import { OpenPanelRow } from "../open-panel-row";
import { SettingsPageFieldset } from "../settings-page-fieldset";
import { CloudClipboardRelaySection } from "../cloud-clipboard-relay-section";
import { withCloudClipboardRelay, withCloudClipboardWebDav } from "../cloud-clipboard-relay";
import { clipboardHistoryLimit } from "../clipboard-history-preferences";

/** 设置表单的「剪贴板」页（路由 id 为 `tools`）：本设备上保存的剪贴板历史和云剪贴板，宿主支持时还有云剪贴板的同步方式（水杉账号、自建中继或 WebDAV 网盘）。云词库在「词库」页。 */
export function ToolsSettingsPage() {
  const text = useSettingsText();
  const cloudClipboardTitle = text("云剪贴板", "Cloud Clipboard");
  const {
    client,
    iosPlatform,
    mobilePlatform,
    macosPlatform,
    snapshot,
    draft,
    setDraft,
    busy,
    setError,
    page,
    openPanel,
    clipboardHistory,
    toggleClipboardHistory,
    introTabs,
    selectIntroTab,
  } = useSettingsForm();
  // 已保存的中继或 WebDAV 配置决定云剪贴板走哪条路；在本页保存或改回账号后，历史记录一组要按新的路重新查可用状态。
  const savedRelay = snapshot?.preferences.cloud_clipboard_relay;
  const savedWebDav = snapshot?.preferences.cloud_clipboard_webdav;
  const cloudRoute = savedWebDav?.url
    ? `webdav\n${savedWebDav.url}\n${savedWebDav.username}\n${savedWebDav.password}`
    : savedRelay?.url
      ? `relay\n${savedRelay.url}\n${savedRelay.token}`
      : "account";
  return (
    <SettingsPageFieldset
      disabled={busy}
      hidden={page !== "tools"}
      ariaLabel={text("剪贴板", "Clipboard")}
    >
      <ClipboardHistorySection
        activeTab={introTabs.tools}
        onTabChange={(tab) => selectIntroTab("tools", tab)}
        client={client.clipboard}
        historyEnabled={clipboardHistory}
        historyLimit={clipboardHistoryLimit(draft)}
        persistedHistoryEnabled={snapshot?.preferences.clipboard_history ?? false}
        revision={snapshot?.revision}
        page={page}
        ios={iosPlatform}
        tabbed={!mobilePlatform}
        onToggle={toggleClipboardHistory}
        onLimitChange={(limit) =>
          setDraft((current) =>
            current ? { ...current, clipboard_history_limit: limit } : current,
          )
        }
        onError={setError}
        cloudRequest={page === "tools" ? client.cloudClipboardRequest : undefined}
        cloudRoute={cloudRoute}
        // macOS 的云剪贴板入口说明放在「剪贴板」设置内；关闭历史记录后仍能查看。
        note={macosPlatform ? CLOUD_PANEL_SESSION_NOTE : undefined}
      >
        {!macosPlatform && client.openCloudClipboard && (
          <GroupList title={cloudClipboardTitle}>
            <OpenPanelRow
              title={cloudClipboardTitle}
              action={() => openPanel(client.openCloudClipboard)}
              label={text("打开云剪贴板", "Open Cloud Clipboard")}
            />
          </GroupList>
        )}
        {client.cloudClipboardRelay && (
          <CloudClipboardRelaySection
            relay={draft.cloud_clipboard_relay}
            webdav={draft.cloud_clipboard_webdav}
            probeWebDav={client.probeCloudClipboardWebDav}
            disabled={busy}
            onChange={(relay) =>
              setDraft((current) => (current ? withCloudClipboardRelay(current, relay) : current))
            }
            onWebDavChange={(webdav) =>
              setDraft((current) => (current ? withCloudClipboardWebDav(current, webdav) : current))
            }
          />
        )}
      </ClipboardHistorySection>
    </SettingsPageFieldset>
  );
}
