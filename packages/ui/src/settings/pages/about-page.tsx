import * as doc from "../document-style";
import { logo } from "../settings-options";
import { useSettingsForm } from "../settings-form-context";
import { GroupList, LinkRow, Row } from "../../core/platform-controls";
import { MascotIllustration } from "../../core/mascot";
import { LicenseRows } from "../license-rows";
import { CantoneseShuangpinCreditRow } from "../cantonese-shuangpin-credit-row";
import { TelemetryRow, TelemetrySection } from "../telemetry-section";
import { PrivacyConsentRow } from "../privacy-consent-row";
import { ScreenCaptureProtectionGroup } from "../screen-capture-protection-row";
import { CommunityBlockedAuthorsRow } from "../community-blocked-authors-row";
import { useCommunityBlocks } from "../../community/community-block";
import { AboutHeroSection, HarmonyAboutHero } from "../about-hero-section";
import { createAboutSettingsActions } from "../about-settings-actions";
import { OtherPlatformDownloadRows } from "./download-page";
import { FeedbackSections } from "./feedback-page";
import { ActionButton } from "../action-button";
import { SettingsPageFieldset } from "../settings-page-fieldset";
import { androidPrivacyUrl, downloadMirrorPrefix, privacyUrl } from "../app-resources";
import { describeUpdateVersion, mirrorDownloadUrl, updateChannelOf } from "../update-manifest";
import { SelectRow } from "../select-row";
import { SystemInfoSection } from "../system-info-section";
import { harmonyOsName, schemeTitle } from "../label-helpers";
import { aboutTabs, type AboutTab } from "../about-tabs";
import { useSettingsText } from "../settings-language";
import { useSettingsTabs } from "../use-settings-tabs";
import { formatAppVersion } from "../use-app-release-date";

const englishAboutTabs: Record<AboutTab, string> = {
  version: "Version & Updates",
  feedback: "Help & Feedback",
  system: "System Information",
  privacy: "Licenses & Privacy",
};

/**
 * 「关于」页页首的平台标签：系统名（宿主报的 `os_name`，缺省 HarmonyOS）后接桌面级真实形态
 * （`pc`→PC、`2in1`），不再一律印 2in1。非华为的 OpenHarmony 设备因此显示成「OpenHarmony PC」。
 */
function aboutPlatformLabel(
  host: { os_name?: string; device_type?: string } | undefined,
  settingsPlatform: string,
): string {
  const osName = harmonyOsName(host);
  const type = (host?.device_type ?? "").toLowerCase();
  // 只按真实形态区分桌面级设备：`pc`（KaihongOS 的 PC）与 `2in1`；手机和平板保持原来的系统名，不加后缀。
  if (type === "pc") return `${osName} PC`;
  if (type === "2in1") return `${osName} 2in1`;
  return settingsPlatform === "hm2" ? `${osName} 2in1` : osName;
}

/** 桌面关于页按功能分成顶部标签，手机保留直列；鸿蒙沿用自己的品牌头部与法律信息布局。 */
export function AboutSettingsPage() {
  const text = useSettingsText();
  const {
    client,
    linuxPlatform,
    macosPlatform,
    windowsPlatform,
    mobilePlatform,
    settingsPlatform,
    clientHostedPlatform,
    platformLicenseUrl,
    desktopDownloadUrl,
    platformAboutDescription,
    draft,
    setDraft,
    busy,
    confirmUninstall,
    page,
    updateStatus,
    updateIsCurrentVersion,
    updateBusy,
    updateCheckSupported,
    availableUpdate,
    updateInstallerDetailsStale,
    currentAppVersion,
    appReleaseDate,
    openExternalUrl,
    checkForUpdate,
    installerTrust,
    chooseDataDirectory,
    selectPage,
    host,
    setError,
    aboutTab,
    setAboutTab,
    showUpdateChannel,
  } = useSettingsForm();
  const { onCheckForUpdate, onTelemetryChange, onUpdateChannelChange } = createAboutSettingsActions(
    {
      checkForUpdate,
      chooseDataDirectory,
      confirmUninstall,
      selectPage,
      setDraft,
    },
  );
  // 镜像链接指向记录里的那个安装包名；它可能已从发布里删掉时不给（见 `useUpdateCheck` 的 `installerDetailsStale`）。
  const mirrorUrl =
    availableUpdate &&
    !updateInstallerDetailsStale &&
    mirrorDownloadUrl(availableUpdate, downloadMirrorPrefix);
  // 官网下载页只列正式版；测试版和每日构建的安装包只在它们自己的 GitHub 发布页上。
  const releasePageUrl =
    availableUpdate && availableUpdate.channel !== "stable"
      ? availableUpdate.releaseUrl
      : desktopDownloadUrl;
  const updateResult = availableUpdate && (
    <div className={doc.updateResult}>
      <p>
        {text(
          `水杉 IME ${describeUpdateVersion(availableUpdate)} 已发布。`,
          `Metasequoia IME ${describeUpdateVersion(availableUpdate, text)} has been released.`,
        )}
      </p>
      {updateInstallerDetailsStale && (
        <p>
          {text(
            "这是之前在后台检查时找到的版本，发布页上的安装包可能已经更新。请点「检查更新」获取当前的安装包和校验值。",
            "An earlier background check found this release. Check for updates again to get the current installer and checksum.",
          )}
        </p>
      )}
      {installerTrust?.warning && <p className={doc.updateWarning}>{installerTrust.warning}</p>}
      {installerTrust?.verify && (
        <>
          <p>
            {text("下载后请核对 SHA256：", "Verify SHA-256 after downloading: ")}
            <code>{installerTrust.verify.sha256}</code>
          </p>
          <p>
            {text("核对命令：", "Verification command: ")}
            <code>{installerTrust.verify.command}</code>
          </p>
        </>
      )}
      {/* 国内连 GitHub 发布页常常只有几十 KB/s，镜像是同一个文件，上面的 SHA256 照样适用。 */}
      {mirrorUrl && (
        <ActionButton
          action={() => void openExternalUrl(mirrorUrl)}
          label={text("国内镜像下载", "Download from China mirror")}
        />
      )}
      <ActionButton
        action={() => void openExternalUrl(releasePageUrl)}
        label={
          releasePageUrl === desktopDownloadUrl
            ? text("前往下载", "Open downloads")
            : text("前往发布页", "Open release")
        }
      />
    </div>
  );
  const openPrivacy = () =>
    void openExternalUrl(clientHostedPlatform && !linuxPlatform ? androidPrivacyUrl : privacyUrl);
  const harmony = settingsPlatform === "harmony" || settingsPlatform === "hm2";
  // 「已屏蔽的作者」在触屏宿主上从「我的 › 隐私」进入；桌面和 2in1 没有那一页，放在「许可与隐私」里。
  const blocks = useCommunityBlocks();
  const blockedAuthorsRow = blocks && !mobilePlatform;
  const { tabList, panel } = useSettingsTabs(
    aboutTabs
      .filter((tab) => tab.id !== "system" || !harmony)
      .map((tab) => ({ ...tab, title: text(tab.title, englishAboutTabs[tab.id]) })),
    text("关于设置分类", "About sections"),
    !mobilePlatform,
    aboutTab,
    setAboutTab,
  );
  // 最新版本并入鸿蒙的检查按钮，其余检查结果仍单独显示。
  const latest = !updateBusy && updateIsCurrentVersion;
  return (
    <SettingsPageFieldset
      disabled={busy}
      hidden={page !== "about"}
      ariaLabel={text("关于", "About")}
    >
      {tabList}
      {panel(
        "version",
        <>
          <GroupList>
            {harmony ? (
              <HarmonyAboutHero
                version={currentAppVersion}
                releaseDate={appReleaseDate}
                platformLabel={aboutPlatformLabel(host, settingsPlatform)}
                update={updateBusy ? "checking" : latest ? "latest" : "idle"}
                updateStatus={updateBusy || latest ? undefined : updateStatus}
                onCheckForUpdate={updateCheckSupported ? onCheckForUpdate : undefined}
              />
            ) : (
              <AboutHeroSection logo={logo} description={platformAboutDescription} />
            )}
          </GroupList>
          {(!harmony || updateResult || !mobilePlatform) && (
            <GroupList title={text("版本与更新", "Version and updates")}>
              {!harmony && (
                <div className={`${doc.linkRow} ${doc.versionRow}`}>
                  <div>
                    <div className={doc.linkTitle}>{text("当前版本", "Current version")}</div>
                    <div className={doc.version}>
                      {formatAppVersion(currentAppVersion, appReleaseDate)}
                    </div>
                    {updateStatus && (
                      <p className={doc.updateStatus} role="status">
                        {updateStatus}
                      </p>
                    )}
                    {latest && <MascotIllustration scene="updated" size={64} className="mt-2" />}
                  </div>
                  {updateCheckSupported && (
                    <ActionButton
                      action={onCheckForUpdate}
                      className={`secondary ${doc.updateButton}`}
                      disabled={updateBusy}
                      label={
                        updateBusy
                          ? text("正在检查…", "Checking…")
                          : text("检查更新", "Check for updates")
                      }
                    />
                  )}
                </div>
              )}
              {showUpdateChannel && (
                <SelectRow
                  title={text("更新通道", "Update channel")}
                  description={
                    linuxPlatform
                      ? text(
                          "测试版先于正式版推送，每日构建每天从开发分支自动生成、可能不稳定。测试版和每日构建不经包管理器分发，需要从发布页下载安装。",
                          "Betas come before stable releases. Nightly builds follow the development branch and may be unstable. Download betas and nightlies from the releases page.",
                        )
                      : text(
                          "测试版先于正式版推送，每日构建每天从开发分支自动生成、可能不稳定。",
                          "Betas come before stable releases. Nightly builds follow the development branch and may be unstable.",
                        )
                  }
                  value={updateChannelOf(draft.update_channel)}
                  onChange={(event) => onUpdateChannelChange(updateChannelOf(event.target.value))}
                >
                  <option value="stable">{text("稳定版", "Stable")}</option>
                  <option value="beta">{text("测试版", "Beta")}</option>
                  <option value="nightly">{text("每日构建", "Nightly")}</option>
                </SelectRow>
              )}
              {updateResult}
              <OtherPlatformDownloadRows />
            </GroupList>
          )}
        </>,
      )}
      {!mobilePlatform && panel("feedback", <FeedbackSections />)}
      {!harmony &&
        panel(
          "system",
          <SystemInfoSection
            appVersion={currentAppVersion}
            releaseDate={appReleaseDate}
            host={host}
            scheme={schemeTitle(draft.scheme)}
            copyText={client.copyText}
            setError={setError}
          />,
        )}
      {panel(
        "privacy",
        harmony ? (
          <>
            <GroupList title={text("法律信息", "Legal information")}>
              <Row title={text("隐私政策", "Privacy policy")}>
                <ActionButton
                  action={openPrivacy}
                  className={doc.rowButton}
                  ariaLabel={text("查看隐私政策", "View privacy policy")}
                  label={text("查看", "View")}
                />
              </Row>
              <PrivacyConsentRow consent={client.privacyConsent} />
              <Row title={text("开源许可", "Open-source licenses")}>
                <ActionButton
                  action={() => void openExternalUrl(platformLicenseUrl)}
                  className={doc.rowButton}
                  ariaLabel={text("查看开源许可", "View open-source licenses")}
                  label={text("查看", "View")}
                />
              </Row>
              <CantoneseShuangpinCreditRow harmony openExternalUrl={openExternalUrl} />
            </GroupList>
            <TelemetrySection
              value={draft?.usage_reporting}
              onChange={onTelemetryChange}
              onOpenDetails={() => selectPage("usage-reporting")}
            />
            {/* 2in1 没有「我的 › 隐私」，「防止截屏」只能在这里；这一页常驻，设置搜索也靠它找到这一项。 */}
            <ScreenCaptureProtectionGroup client={client.screenCaptureProtection} />
            {blockedAuthorsRow && (
              <GroupList title={text("社区", "Community")}>
                <CommunityBlockedAuthorsRow />
              </GroupList>
            )}
          </>
        ) : (
          <GroupList title="许可与隐私">
            <LinkRow
              title="开源许可协议"
              external
              onClick={() => void openExternalUrl(platformLicenseUrl)}
            />
            {/* 第三方声明随 macOS 应用资源和 Windows 安装目录提供。 */}
            {(macosPlatform || windowsPlatform) && (
              <LicenseRows openThirdPartyLicenses={client.openThirdPartyLicenses} />
            )}
            <CantoneseShuangpinCreditRow harmony={false} openExternalUrl={openExternalUrl} />
            <LinkRow title="隐私政策" external onClick={openPrivacy} />
            <TelemetryRow
              value={draft?.usage_reporting}
              onChange={onTelemetryChange}
              onOpenDetails={() => selectPage("usage-reporting")}
            />
            {blockedAuthorsRow && <CommunityBlockedAuthorsRow />}
          </GroupList>
        ),
      )}
    </SettingsPageFieldset>
  );
}
