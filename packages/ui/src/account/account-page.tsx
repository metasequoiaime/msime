import type {
  AccountUser,
  AccountProviders,
  AccountProfile,
  AppIconClient,
  AccountClient,
  AccountCommunityDestination,
} from "./account-model";
import { useEffect, useState } from "react";
import { StatisticsAuthenticationRow } from "./statistics-authentication-row";
import type { StatisticsAuthenticationSettings } from "../settings/statistics-authentication-gate";
import type { Preferences } from "../core/preferences-model";
import { ActionButton } from "../core/action-button";
import { errorCode } from "../core/error-code";
import { FluentIcon, type FluentIconName } from "../core/fluent-icons";
import type { AppThemeClient } from "../core/host-contracts";
import { GroupList, NavRow, Row } from "../core/platform-controls";
import { useToast } from "../core/toast";
import { useTemporaryFlag } from "../core/use-temporary-flag";
import { privacyUrl } from "../settings/app-resources";
import type { SettingsPageId } from "../settings/settings-page-registry";
import { useLatestRef } from "../core/use-latest-ref";
import { useSettingsText } from "../settings/settings-language";
import * as account from "./account-style";
import { AccountAvatar } from "./account-avatar";
import { accountMessage, isAccountCancellation } from "./account-errors";
import { AccountConfirmation } from "./account-confirmation";
import { HarmonyProfilePage, MobileAccountProfilePage } from "./account-profile-pages";
import { AccountNicknameEditor } from "./account-nickname-editor";
import { AccountVerificationForm } from "./account-verification-form";
import { AccountStatusMessages } from "./account-status-messages";
import { AccountIdentityDetails } from "./account-identity-details";
import { SettingsSyncCard } from "./settings-sync-card";
import { AppIconSettingsCard } from "./app-icon-settings-card";
import { AppThemeRow } from "./app-theme-row";
import { MobileQqLinksPage, QqLinkCard } from "./qq-link-card";
import { LoginSheet } from "./login-sheet";
import { LoginConsent, useLoginConsent } from "./login-consent";
import { StatusMessage } from "../core/status-message";
import { copyAccountId as copyAccountIdToClipboard } from "./account-id-copy";
import { useAccountAction } from "./account-operation";
import { useAccountRecoveryActions } from "./use-account-recovery-actions";
import {
  ACCOUNT_DELETED_VOICE_SAMPLES_KEPT,
  runAccountSessionAction,
  useAccountSessionActions,
} from "./use-account-session-actions";
import { useAccountRename } from "./use-account-rename";
import { useAccountGoogleLogin } from "./use-account-google-login";
import { useAccountVerification, type AccountChannel } from "./use-account-verification";
import { useMobileSettingsSubview } from "../settings/use-mobile-settings-subview";
import { AccountMeGroup, AccountMeRow, AccountMeSupportGroup } from "./account-me-components";
import { HuaweiIdLabel } from "./huawei-id-label";

export type {
  AccountUser,
  AccountProviders,
  AccountChallenge,
  AccountProfile,
  AccountPreferenceValue,
  AccountPreferences,
  AccountPreferenceSchema,
  AppIconInfo,
  AppIconClient,
  SettingsSyncClient,
  AccountClient,
  AccountCommunityDestination,
} from "./account-model";

type Confirmation = "logout-all" | "delete" | null;

/** 触屏宿主在「我的」里推入资料和 QQ 群助手页。它们记在历史条目的 `accountSubpage` 里，所以系统返回手势能关掉它们。 */
type AccountSubpage = "profile" | "qq-links";

function accountSubpageOf(state: unknown): AccountSubpage | null {
  const value =
    state && typeof state === "object"
      ? (state as { accountSubpage?: unknown }).accountSubpage
      : null;
  return value === "profile" || value === "qq-links" ? value : null;
}

export function AccountPage({
  client,
  appIcon,
  platform,
  mobile,
  onCancelLogin,
  onLoginComplete,
  onOpenPublishedSkins,
  onOpenLocalDesigns,
  onOpenCommunity,
  communityHasSkins,
  communityHasReplies,
  onOpenCloudDictionary,
  onOpenCloudClipboard,
  onOpenAbout,
  onOpenFeedback,
  onOpenDesktopDownload,
  onReplayOnboarding,
  ...meProps
}: {
  client?: AccountClient;
  appIcon?: AppIconClient;
  platform?: "android" | "ios" | "harmony";
  /** Host form factor, when a platform such as HarmonyOS has both touch and desktop hosts. */
  mobile?: boolean;
  onCancelLogin?: () => void;
  onLoginComplete?: () => void;
  onOpenPublishedSkins?: () => void;
  onOpenLocalDesigns?: () => void;
  onOpenCommunity?: (destination: AccountCommunityDestination) => void;
  /** 社区页里有没有皮肤画廊。没有时（Windows 的社区页只有词包与回复模板）「我发布的皮肤」不经社区页打开。缺省为有。 */
  communityHasSkins?: boolean;
  /** 「我的内容」里列不列回复模板的两行。回复模板是高情商回复的提示词，不提供 AI 生成类功能的宿主（HarmonyOS）不列。缺省为列出。 */
  communityHasReplies?: boolean;
  onOpenCloudDictionary?: () => void;
  onOpenCloudClipboard?: () => void;
  onOpenAbout?: () => void;
  /** Opens 反馈 (with 使用帮助 under it). A touch host passes it: 我的 is where the design keeps 帮助与反馈. */
  onOpenFeedback?: () => void;
  onOpenDesktopDownload?: () => void;
  onReplayOnboarding?: () => void;
} & HarmonyMeProps) {
  const text = useSettingsText();
  const resolvedAppIcon = appIcon ?? client?.appIcon;
  if (!client) {
    // 鸿蒙手机拒绝隐私授权后没有账号客户端，授权弹窗和键盘都让用户去「我的 › 隐私」重新同意，所以这一行在这里也要有；其他宿主的隐私入口不在这个分支里。
    const onOpenPrivacy =
      platform === "harmony" && (mobile ?? true) && meProps.onOpenPage
        ? () => meProps.onOpenPage?.("privacy")
        : undefined;
    return (
      <div className={account.page}>
        {resolvedAppIcon && (
          <AppIconSettingsCard
            client={resolvedAppIcon}
            platform={platform === "harmony" ? undefined : platform}
          />
        )}
        {onOpenPrivacy && (
          <AccountMeGroup title={text("通用", "General")}>
            <NavRow
              variant="me"
              icon={<FluentIcon name="shield_lock" size={18} />}
              title={text("隐私", "Privacy")}
              value={text("本地优先", "Local first")}
              onClick={onOpenPrivacy}
            />
          </AccountMeGroup>
        )}
        <AccountMeSupportGroup
          onReplayOnboarding={onReplayOnboarding}
          onOpenFeedback={onOpenFeedback}
          onOpenAbout={onOpenAbout}
        />
      </div>
    );
  }
  return (
    <AccountDetailsPage
      client={client}
      appIcon={resolvedAppIcon}
      platform={platform}
      mobile={mobile}
      onCancelLogin={onCancelLogin}
      onLoginComplete={onLoginComplete}
      onOpenPublishedSkins={onOpenPublishedSkins}
      onOpenLocalDesigns={onOpenLocalDesigns}
      onOpenCommunity={onOpenCommunity}
      communityHasSkins={communityHasSkins}
      communityHasReplies={communityHasReplies}
      onOpenCloudDictionary={onOpenCloudDictionary}
      onOpenCloudClipboard={onOpenCloudClipboard}
      onOpenAbout={onOpenAbout}
      onOpenFeedback={onOpenFeedback}
      onOpenDesktopDownload={onOpenDesktopDownload}
      onReplayOnboarding={onReplayOnboarding}
      {...meProps}
    />
  );
}

/** 鸿蒙手机「我的」页所需的附加能力；其他触屏宿主也可复用其中的通用入口。 */
type HarmonyMeProps = {
  statisticsAuthentication?: StatisticsAuthenticationSettings;
  /** 已保存的偏好；保留宿主接线兼容性，鸿蒙手机「我的」页不再重复展示设置入口。 */
  preferences?: Preferences;
  /** 打开共享设置页，例如「隐私」。 */
  onOpenPage?: (id: SettingsPageId) => void;
  /** 应用主题，用于「应用主题」行及其面板。 */
  appTheme?: AppThemeClient;
  /** 在系统浏览器里打开网页，例如隐私政策。 */
  onOpenUrl?: (url: string) => void;
  /** 「关于」行显示的版本号，与「关于」页读到的一致。 */
  appVersion?: string;
};

function AccountDetailsPage({
  client,
  appIcon,
  platform,
  mobile: mobileOverride,
  onCancelLogin,
  onLoginComplete,
  onOpenPublishedSkins,
  onOpenLocalDesigns,
  onOpenCommunity,
  communityHasSkins = true,
  communityHasReplies = true,
  onOpenCloudDictionary,
  onOpenCloudClipboard,
  onOpenAbout,
  onOpenFeedback,
  onOpenDesktopDownload,
  onReplayOnboarding,
  preferences: _preferences,
  statisticsAuthentication,
  onOpenPage,
  appTheme,
  onOpenUrl,
  appVersion,
}: HarmonyMeProps & {
  client: AccountClient;
  appIcon?: AppIconClient;
  platform?: "android" | "ios" | "harmony";
  mobile?: boolean;
  onCancelLogin?: () => void;
  onLoginComplete?: () => void;
  onOpenPublishedSkins?: () => void;
  onOpenLocalDesigns?: () => void;
  onOpenCommunity?: (destination: AccountCommunityDestination) => void;
  communityHasSkins?: boolean;
  communityHasReplies?: boolean;
  /** 触屏宿主的「我的」里打开云词库。桌面的云词库入口在「词库」页，账号页不再列出。 */
  onOpenCloudDictionary?: () => void;
  onOpenCloudClipboard?: () => void;
  onOpenAbout?: () => void;
  /** Opens 反馈 (with 使用帮助 under it). A touch host passes it: 我的 is where the design keeps 帮助与反馈. */
  onOpenFeedback?: () => void;
  onOpenDesktopDownload?: () => void;
  onReplayOnboarding?: () => void;
}) {
  const text = useSettingsText();
  const currentText = useLatestRef(text);
  const mobile =
    mobileOverride ?? (platform === "android" || platform === "ios" || platform === "harmony");
  // 鸿蒙手机画重新设计的「我的」；它的 2-in-1 保留桌面页，其他触屏宿主保留各自原来的页面。
  const harmony = mobile && platform === "harmony";
  const showToast = useToast();
  const [loading, setLoading] = useState(true);
  const [error, setError] = useState("");
  const [notice, setNotice] = useState("");
  const [providers, setProviders] = useState<AccountProviders>({ email: false, phone: false });
  const [providersLoaded, setProvidersLoaded] = useState(false);
  const [user, setUser] = useState<AccountUser | null>(null);
  // 读不出本机保存的登录状态（`status()` 失败，例如登录状态文件坏了）。只有这时才给「清除失效登录状态」，平常未登录时它只是噪音。
  const [sessionUnreadable, setSessionUnreadable] = useState(false);
  const [profile, setProfile] = useState<AccountProfile | null>(null);
  const [name, setName] = useState("");
  const [confirmation, setConfirmation] = useState<Confirmation>(null);
  const [editingProfile, setEditingProfile] = useState(false);
  const {
    value: mobileSubpage,
    open: openMobileSubpage,
    close: closeMobileSubpage,
    reset: resetMobileSubpage,
  } = useMobileSettingsSubview<AccountSubpage>({
    mobile,
    initialValue:
      mobile && typeof window !== "undefined" ? accountSubpageOf(window.history.state) : null,
    stateKey: "accountSubpage",
    decode: (state) => (state?.msimeSettings === true ? accountSubpageOf(state) : null),
    encode: (value) => ({ page: "account", accountSubpage: value }),
  });
  const [loginOpen, setLoginOpen] = useState(false);
  const [copiedAccountId, showCopiedAccountId] = useTemporaryFlag(1800);
  const { busy, mounted, clientGeneration, perform } = useAccountAction(
    client,
    setError,
    setNotice,
  );
  const clearSession = () => {
    setUser(null);
    setProfile(null);
    setName("");
  };
  const { signOut, deleteAccount } = useAccountSessionActions({
    client,
    mounted,
    clientGeneration,
    perform,
    onSignedOut: (all) => {
      clearSession();
      setConfirmation(null);
      setNotice(
        all
          ? currentText.current("已退出所有设备。", "Signed out of all devices.")
          : currentText.current("已退出登录。", "Signed out."),
      );
    },
    onDeleted: (voiceSamplesKept) => {
      clearSession();
      setConfirmation(null);
      setNotice(
        voiceSamplesKept
          ? currentText.current(
              ACCOUNT_DELETED_VOICE_SAMPLES_KEPT,
              "Your account was deleted. Anonymous voice samples for this device could not be removed.",
            )
          : currentText.current("账号已注销。", "Account deleted."),
      );
    },
  });
  const applyProviders = (value: AccountProviders) => {
    setProviders(value);
    setProvidersLoaded(true);
  };
  const { refreshProviders: reloadProviders, clearExpired } = useAccountRecoveryActions({
    client,
    mounted,
    clientGeneration,
    perform,
    onProvidersChange: applyProviders,
    onClearedExpired: () => {
      clearSession();
      setSessionUnreadable(false);
      setNotice(currentText.current("已清除失效登录状态。", "Cleared the expired sign-in."));
    },
  });
  const refreshProviders = () => {
    if (busy) return;
    setProvidersLoaded(false);
    return reloadProviders();
  };
  const verification = useAccountVerification({ client, mounted, clientGeneration, setNotice });
  const {
    channel,
    setChannel,
    setCode,
    setChallenge,
    selectChannel,
    sendCode,
    signIn: runVerificationSignIn,
  } = verification;
  const {
    waiting: googleWaiting,
    cancel: cancelGoogle,
    signIn: runGoogleLogin,
  } = useAccountGoogleLogin({ client, mounted, clientGeneration });
  // 桌面式登录卡片（macOS、Linux、鸿蒙 2in1）的同意勾选；鸿蒙手机的登录面板自己持有一份。
  const consent = useLoginConsent();

  // Leaving the page must not leave the loopback listener waiting for a browser the user abandoned.
  useEffect(() => () => cancelGoogle(), [client]);

  const openSubpage = openMobileSubpage;
  const closeSubpage = closeMobileSubpage;

  const applyProfile = (value: AccountProfile) => {
    setProfile(value);
    setUser(value.user);
    setName(value.user.displayName);
  };
  const { normalizedName, validName, rename, editorState } = useAccountRename({
    client,
    name,
    mounted,
    clientGeneration,
    perform,
    onRenamed: (updated) => {
      applyProfile(updated);
      setNotice(currentText.current("昵称已更新。", "Nickname updated."));
    },
  });

  // 登录成功（任何一种方式）或者读出了已登录的用户，说明保存的登录状态是可读的，之前那次读不出来的结论作废；否则退出登录后又会冒出「清除失效登录状态」。
  // 同意勾选也一并清掉：退出登录后再登录要重新勾选。
  useEffect(() => {
    if (!user) return;
    setSessionUnreadable(false);
    consent.reset();
  }, [user]);

  const loadProfile = async (generation = clientGeneration.current) => {
    const value = await client.profile();
    if (mounted.current && generation === clientGeneration.current) applyProfile(value);
  };

  useEffect(() => {
    const generation = clientGeneration.current;
    setLoading(true);
    setProviders({ email: false, phone: false });
    setProvidersLoaded(false);
    void Promise.allSettled([client.status(), client.providers()]).then(async (results) => {
      if (!mounted.current || generation !== clientGeneration.current) return;
      const [status, available] = results;
      if (available.status === "fulfilled") applyProviders(available.value);
      else if (!isAccountCancellation(available.reason))
        setError(accountMessage(available.reason, currentText.current));
      if (status.status === "fulfilled") {
        setSessionUnreadable(false);
        const nextUser = status.value.user ?? null;
        setUser(nextUser);
        if (nextUser) {
          setName(nextUser.displayName);
          try {
            const value = await client.profile();
            if (mounted.current && generation === clientGeneration.current) applyProfile(value);
          } catch (profileError) {
            if (
              mounted.current &&
              generation === clientGeneration.current &&
              !isAccountCancellation(profileError)
            )
              setError(accountMessage(profileError, currentText.current));
          }
        }
      } else {
        if (!isAccountCancellation(status.reason)) {
          setError(accountMessage(status.reason, currentText.current));
          setSessionUnreadable(true);
        }
      }
      if (mounted.current && generation === clientGeneration.current) setLoading(false);
    });
  }, [client, clientGeneration, currentText, mounted]);

  const chooseChannel = (value: AccountChannel) => {
    cancelGoogle();
    selectChannel(value);
    setError("");
    setNotice("");
  };

  const requestCode = () => {
    if (consent.confirm()) void perform(sendCode);
  };

  const signIn = () => {
    if (!consent.confirm()) return;
    void perform(async () => {
      const result = await runVerificationSignIn();
      if (!result) return;
      setUser(result.user);
      setChannel(null);
      setChallenge(null);
      setCode("");
      await loadProfile(result.generation);
      if (!mounted.current || result.generation !== clientGeneration.current) return;
      setNotice(currentText.current("登录成功。", "Signed in."));
      onLoginComplete?.();
    });
  };

  // Only the user and profile change: the nickname field keeps whatever is being typed in the dialog.
  const applyAvatar = (updated: AccountProfile) => {
    setProfile(updated);
    setUser(updated.user);
  };

  const chooseAvatar = () =>
    void perform(async () => {
      const generation = clientGeneration.current;
      let updated: AccountProfile | null | undefined;
      try {
        updated = await client.chooseAvatar?.();
      } catch (error) {
        // The host refuses a file that is not a small PNG or JPEG as an invalid request; say what was wrong with it rather than with "the input".
        if (errorCode(error) === "account_invalid") throw { code: "account_avatar_invalid" };
        throw error;
      }
      if (!updated || !mounted.current || generation !== clientGeneration.current) return;
      applyAvatar(updated);
      setNotice(currentText.current("头像已更新。", "Profile photo updated."));
    });

  const removeAvatar = () =>
    void perform(async () => {
      const generation = clientGeneration.current;
      if (!client.removeAvatar) return;
      const updated = await client.removeAvatar();
      if (!mounted.current || generation !== clientGeneration.current) return;
      applyAvatar(updated);
      setNotice(currentText.current("已移除头像。", "Profile photo removed."));
    });

  const copyAccountId = () => {
    copyAccountIdToClipboard({
      id: user?.id,
      isMounted: () => mounted.current,
      onCopied: showCopiedAccountId,
      setError,
      text: (chinese, english) => currentText.current(chinese, english),
    });
  };

  const openPublishedSkins =
    onOpenCommunity && communityHasSkins
      ? () => onOpenCommunity("published-skins")
      : onOpenPublishedSkins;

  if (loading)
    return (
      <div className={account.page}>
        <StatusMessage role="status">
          {text("正在读取账号状态…", "Loading account status…")}
        </StatusMessage>
      </div>
    );

  if (harmony && mobileSubpage === "profile" && user)
    return (
      <HarmonyProfilePage
        client={client}
        user={user}
        profile={profile}
        onBack={closeSubpage}
        onSignedOut={(message) => {
          resetMobileSubpage();
          setUser(null);
          setProfile(null);
          setName("");
          showToast(message);
          if (typeof window !== "undefined") window.history.back();
        }}
        onProfileUpdated={applyProfile}
      />
    );

  if (mobileSubpage === "qq-links" && user && client.qqLinks)
    return <MobileQqLinksPage client={client.qqLinks} userId={user.id} onBack={closeSubpage} />;

  if (mobileSubpage === "profile" && user)
    return (
      <MobileAccountProfilePage
        client={client}
        user={user}
        profile={profile}
        onBack={closeSubpage}
        onSignedOut={() => {
          resetMobileSubpage();
          setUser(null);
          setProfile(null);
          setName("");
          if (typeof window !== "undefined") window.history.back();
        }}
        onProfileUpdated={applyProfile}
      />
    );

  // 只数本宿主画得出的登录方式：服务端可能为没有对应原生客户端的宿主也开着 Apple、Google 或华为账号。
  const appleAvailable = providers.apple === true && Boolean(client.appleLogin);
  const googleAvailable = providers.google === true && Boolean(client.googleLogin);
  const huaweiAvailable = providers.huawei === true && Boolean(client.huaweiLogin);
  const enabledProviders =
    Number(providers.email) +
    Number(providers.phone) +
    Number(appleAvailable) +
    Number(googleAvailable) +
    Number(huaweiAvailable);

  const signInWithApple = () => {
    if (!consent.confirm()) return;
    void perform(async () => {
      const generation = clientGeneration.current;
      if (!client.appleLogin) throw { code: "account_unavailable" };
      const result = await client.appleLogin();
      if (!mounted.current || generation !== clientGeneration.current) return;
      if (!result.user) throw { code: "account_unavailable" };
      setUser(result.user);
      await loadProfile(generation);
      if (!mounted.current || generation !== clientGeneration.current) return;
      setNotice(currentText.current("登录成功。", "Signed in."));
      onLoginComplete?.();
    });
  };

  // 鸿蒙 2in1 的桌面式登录卡片：Account Kit 的授权页由宿主拉起，页面只等结果。
  const signInWithHuawei = () => {
    if (!consent.confirm()) return;
    void perform(async () => {
      const generation = clientGeneration.current;
      if (!client.huaweiLogin) throw { code: "account_unavailable" };
      const result = await client.huaweiLogin();
      if (!mounted.current || generation !== clientGeneration.current) return;
      if (!result.user) throw { code: "account_unavailable" };
      setUser(result.user);
      await loadProfile(generation);
      if (!mounted.current || generation !== clientGeneration.current) return;
      setNotice(currentText.current("登录成功。", "Signed in."));
      onLoginComplete?.();
    });
  };

  const signInWithGoogle = () => {
    if (!consent.confirm()) return;
    void perform(async () => {
      const result = await runGoogleLogin();
      if (!result) return;
      setUser(result.user);
      await loadProfile(result.generation);
      if (!mounted.current || result.generation !== clientGeneration.current) return;
      setNotice(currentText.current("登录成功。", "Signed in."));
      onLoginComplete?.();
    });
  };

  if (harmony) {
    // 别的页面请求了登录（`onCancelLogin` 是回去的路），所以面板直接打开；关掉它就回到那里。
    const loginShown = !user && (loginOpen || Boolean(onCancelLogin));
    const closeLogin = () => {
      setLoginOpen(false);
      onCancelLogin?.();
    };
    const signedIn = (nextUser: AccountUser) => {
      const generation = clientGeneration.current;
      setUser(nextUser);
      setName(nextUser.displayName);
      setLoginOpen(false);
      showToast(text("已登录", "Signed in"));
      void perform(() => loadProfile(generation));
      onLoginComplete?.();
    };
    const icon = (name: FluentIconName) => <FluentIcon name={name} size={18} />;
    return (
      <div className={account.mePage}>
        <AccountStatusMessages
          error={error}
          notice={notice}
          noticeClassName={`notice ${account.status}`}
        />
        <button
          type="button"
          className={account.meCard}
          disabled={busy}
          aria-label={
            user
              ? text("编辑个人资料", "Edit profile")
              : text("未登录，点按登录", "Signed out. Sign in")
          }
          onClick={() => (user ? openSubpage("profile") : setLoginOpen(true))}
        >
          {user ? (
            <AccountAvatar user={user} load={client.avatar} size="card" />
          ) : (
            <span className={account.meCardAnonymous} aria-hidden="true">
              ?
            </span>
          )}
          <span className={account.meCardText}>
            <span className={account.meCardName}>
              {user ? user.preferredName : text("未登录", "Signed out")}
            </span>
            <span className={account.meCardSubtitle}>
              {user
                ? (user.email ?? text("水杉账号已登录", "Signed in to Metasequoia"))
                : text("登录后同步词库、皮肤和设置", "Sync dictionaries, skins & settings")}
            </span>
          </span>
          <FluentIcon name="chevron_right" size={20} className={account.meCardChevron} />
        </button>
        {appIcon && <AppIconSettingsCard client={appIcon} />}
        {client.qqLinks && (
          <AccountMeGroup title={text("同步", "Sync")}>
            <NavRow
              variant="me"
              icon={icon("link")}
              title={text("绑定 QQ 群助手", "Link QQ group assistant")}
              description={
                user
                  ? text(
                      "在群里发 /stats 查看打字数据",
                      "Send /stats in the group to see typing statistics",
                    )
                  : text("登录后可用", "Available after signing in")
              }
              disabled={busy || !user}
              onClick={() => openSubpage("qq-links")}
            />
          </AccountMeGroup>
        )}
        {(appTheme || onOpenPage || onOpenUrl || statisticsAuthentication) && (
          <AccountMeGroup title={text("通用", "General")}>
            {statisticsAuthentication && (
              <StatisticsAuthenticationRow client={statisticsAuthentication} />
            )}
            {appTheme && <AppThemeRow client={appTheme} disabled={busy} />}
            {(onOpenPage || onOpenUrl) && (
              <NavRow
                variant="me"
                icon={icon("shield_lock")}
                title={text("隐私", "Privacy")}
                value={text("本地优先", "Local first")}
                disabled={busy}
                // 打开应用里的「隐私」页（数据怎么处理、使用统计开关），完整的隐私政策网页在那一页的最后一行；没有设置页可开的宿主才直接打开网页。
                onClick={() => (onOpenPage ? onOpenPage("privacy") : onOpenUrl?.(privacyUrl))}
              />
            )}
          </AccountMeGroup>
        )}
        {(onOpenFeedback || onOpenAbout || onReplayOnboarding) && (
          <AccountMeGroup>
            {onOpenFeedback && (
              <NavRow
                variant="me"
                icon={icon("person_feedback")}
                title={text("帮助与反馈", "Help & feedback")}
                disabled={busy}
                onClick={onOpenFeedback}
              />
            )}
            {onOpenAbout && (
              <NavRow
                variant="me"
                icon={icon("info")}
                title={text("关于", "About")}
                value={appVersion}
                disabled={busy}
                onClick={onOpenAbout}
              />
            )}
            {onReplayOnboarding && (
              <NavRow
                variant="me"
                icon={icon("keyboard")}
                title={text("新手引导", "Getting started")}
                disabled={busy}
                onClick={onReplayOnboarding}
              />
            )}
          </AccountMeGroup>
        )}
        {loginShown && (
          <LoginSheet
            client={client}
            providers={providers}
            onProvidersChange={applyProviders}
            onSignedIn={signedIn}
            onClearedExpired={() => {
              setUser(null);
              setProfile(null);
              setName("");
              showToast(text("已清除失效登录状态", "Cleared the expired sign-in"));
            }}
            onClose={closeLogin}
            onOpenUrl={onOpenUrl}
          />
        )}
      </div>
    );
  }

  const accountIntro =
    platform === "harmony"
      ? client.settingsSync
        ? text(
            "登录后在设备之间同步设置和词库",
            "Sign in to sync settings and dictionaries across devices.",
          )
        : text("登录后在设备之间同步词库", "Sign in to sync dictionaries across devices.")
      : mobile
        ? "登录，分享你的键盘设计"
        : client.settingsSync
          ? "登录后在设备之间同步设置和词库，还可以发布你的候选窗口皮肤"
          : "登录后在设备之间同步词库，还可以发布你的候选窗口皮肤";

  return (
    <div className={account.page}>
      {!user && onCancelLogin && (
        <div className={account.profilePageHeader}>
          <ActionButton
            action={() => {
              cancelGoogle();
              onCancelLogin();
            }}
            className="secondary"
            disabled={busy && !(googleWaiting && client.googleCancel)}
            label={text("取消", "Cancel")}
          />
          <h2 className={account.heading}>{text("登录水杉", "Sign in to Metasequoia")}</h2>
        </div>
      )}
      <AccountStatusMessages
        error={error}
        notice={notice}
        noticeClassName={`notice ${account.status}`}
      />
      {user ? (
        <button
          type="button"
          className={`${account.section} ${account.hero} ${account.profileCard}`}
          disabled={busy}
          aria-label={text("编辑个人资料", "Edit profile")}
          onClick={() => {
            if (mobile && typeof window !== "undefined") {
              openSubpage("profile");
            } else {
              setName(user.displayName);
              setEditingProfile(true);
            }
          }}
        >
          <AccountAvatar user={user} load={client.avatar} size="medium" />
          <div>
            <h2 className={account.heading}>{user.preferredName}</h2>
            <p className={account.note}>
              {user.email ?? text("水杉账号已登录", "Signed in to Metasequoia")}
            </p>
          </div>
          <span className={account.profileChevron} aria-hidden="true">
            ›
          </span>
        </button>
      ) : (
        <section className={`${account.section} ${account.signIn}`}>
          <div className={account.signInHeader}>
            <div className={account.avatar("large")} aria-hidden="true">
              杉
            </div>
            <div>
              <h2 className={account.heading}>
                {channel === "email"
                  ? text("邮箱登录", "Email sign-in")
                  : channel === "phone"
                    ? text("手机号登录", "Phone sign-in")
                    : text("欢迎来到水杉", "Welcome to Metasequoia")}
              </h2>
              <p className={account.note}>
                {channel
                  ? text(
                      "我们会发送一个 6 位验证码完成登录",
                      "We’ll send a 6-digit code to sign you in.",
                    )
                  : accountIntro}
              </p>
            </div>
          </div>
          {!channel ? (
            <>
              <div className={account.signInBody}>
                {huaweiAvailable && (
                  <ActionButton
                    action={signInWithHuawei}
                    className={account.provider}
                    disabled={busy}
                    label={<HuaweiIdLabel />}
                  />
                )}
                {appleAvailable && (
                  <ActionButton
                    action={signInWithApple}
                    className={account.provider}
                    disabled={busy}
                    label={text("使用 Apple 登录", "Continue with Apple")}
                  />
                )}
                {googleAvailable && (
                  <ActionButton
                    action={signInWithGoogle}
                    className={account.provider}
                    disabled={busy}
                    label={
                      googleWaiting
                        ? text(
                            "正在等待浏览器完成 Google 登录…",
                            "Waiting for Google sign-in in your browser…",
                          )
                        : text("使用 Google 登录", "Continue with Google")
                    }
                  />
                )}
                {googleWaiting && client.googleCancel && (
                  <ActionButton
                    action={cancelGoogle}
                    className={account.link}
                    label={text("取消 Google 登录", "Cancel Google sign-in")}
                  />
                )}
                {providers.email && (
                  <ActionButton
                    action={() => chooseChannel("email")}
                    className={account.provider}
                    label={text("邮箱登录", "Continue with email")}
                  />
                )}
                {providers.phone && (
                  <ActionButton
                    action={() => chooseChannel("phone")}
                    className={account.provider}
                    label={text("手机号登录", "Continue with phone number")}
                  />
                )}
                {enabledProviders === 0 && (
                  <p className={`${account.muted} text-center`}>
                    {providersLoaded
                      ? text(
                          "当前没有可用的验证码登录方式，请稍后重试。",
                          "No verification methods are available. Try again later.",
                        )
                      : busy
                        ? text("正在加载登录方式…", "Loading sign-in methods…")
                        : text(
                            "登录方式加载失败，请重试。",
                            "Could not load sign-in methods. Try again.",
                          )}
                  </p>
                )}
              </div>
              {/* 两个恢复动作只在出了问题时出现：登录方式只在进入本页时读一次，读失败或一个都没有时（上面那句「请稍后重试」）才给「刷新登录方式」；读不出本机登录状态时才给「清除失效登录状态」。 */}
              {(enabledProviders === 0 || sessionUnreadable) && (
                <div className={account.signInFooter}>
                  {enabledProviders === 0 && (
                    <ActionButton
                      action={refreshProviders}
                      className={account.link}
                      disabled={busy}
                      label={text("刷新登录方式", "Refresh sign-in methods")}
                    />
                  )}
                  {sessionUnreadable && (
                    <ActionButton
                      action={clearExpired}
                      className={account.link}
                      disabled={busy}
                      label={text("清除失效登录状态", "Clear expired sign-in")}
                    />
                  )}
                </div>
              )}
            </>
          ) : (
            <div className={account.signInBody}>
              <AccountVerificationForm
                variant="page"
                verification={verification}
                busy={busy}
                onRequestCode={requestCode}
                onSignIn={signIn}
              />
              <div className={account.signInFooter}>
                <ActionButton
                  action={() => setChannel(null)}
                  className={account.link}
                  disabled={busy}
                  label={text("取消", "Cancel")}
                />
              </div>
            </div>
          )}
          <LoginConsent consent={consent} onOpenUrl={onOpenUrl} />
        </section>
      )}
      {appIcon && (
        <AppIconSettingsCard
          client={appIcon}
          platform={platform === "harmony" ? undefined : platform}
        />
      )}
      {user && !mobile && editingProfile && (
        <div
          className={account.modalBackdrop}
          role="presentation"
          onMouseDown={(event) => {
            if (event.target === event.currentTarget && !busy) setEditingProfile(false);
          }}
        >
          <section
            className={account.modal}
            role="dialog"
            aria-modal="true"
            aria-label={text("编辑个人资料", "Edit profile")}
          >
            <div className={account.modalHeading}>
              <h2 className={account.heading}>{text("编辑资料", "Edit profile")}</h2>
              <ActionButton
                action={() => setEditingProfile(false)}
                className="secondary"
                disabled={busy}
                label={text("关闭", "Close")}
              />
            </div>
            <div className={account.profilePreview}>
              {client.chooseAvatar ? (
                <button
                  type="button"
                  className={account.avatarButton}
                  disabled={busy}
                  aria-label={text("更换头像", "Change profile photo")}
                  title={text("更换头像", "Change profile photo")}
                  onClick={chooseAvatar}
                >
                  <AccountAvatar user={user} load={client.avatar} size="small" />
                </button>
              ) : (
                <AccountAvatar user={user} load={client.avatar} size="small" />
              )}
              <strong>{normalizedName || text("你的昵称", "Your nickname")}</strong>
              {user.avatarUploaded && client.removeAvatar && (
                <ActionButton
                  action={removeAvatar}
                  className={account.link}
                  disabled={busy}
                  label={text("移除头像", "Remove profile photo")}
                />
              )}
            </div>
            {client.chooseAvatar && (
              <p className={account.muted}>
                {text(
                  "点头像可更换，支持 1 MiB 以内的 PNG 或 JPEG。",
                  "Select your profile photo to change it. Choose a PNG or JPEG up to 1 MiB.",
                )}
              </p>
            )}
            <AccountNicknameEditor
              {...editorState}
              variant="desktop"
              value={name}
              disabled={busy}
              normalizedName={normalizedName}
              validName={validName}
              onChange={setName}
            />
            <AccountIdentityDetails
              user={user}
              providers={profile?.providers ?? []}
              providerNames={profile?.providerNames ?? {}}
              copied={copiedAccountId}
              onCopy={copyAccountId}
            />
            <div className={account.actionRow}>
              <ActionButton
                action={() => {
                  rename();
                  setEditingProfile(false);
                }}
                className={account.primary}
                disabled={busy || !validName || normalizedName === user.displayName}
                label={text("保存修改", "Save changes")}
              />
              <ActionButton
                action={() => setEditingProfile(false)}
                className="secondary"
                disabled={busy}
                label={text("取消", "Cancel")}
              />
            </div>
          </section>
        </div>
      )}
      {user && !mobile && client.settingsSync && (
        <SettingsSyncCard client={client.settingsSync} userId={user.id} />
      )}
      {user && !mobile && client.qqLinks && <QqLinkCard client={client.qqLinks} userId={user.id} />}
      {/* 桌面的云词库入口只在「词库」页：那里不登录也看得到，这里不再放第二个。macOS 不在设置里打开云剪贴板（要输入法提供输入会话），这一组在 macOS 上因此整组不出现。 */}
      {user && !mobile && onOpenCloudClipboard && (
        <GroupList title={text("云端", "Cloud")}>
          <AccountMeRow
            title={text("云剪贴板", "Cloud Clipboard")}
            disabled={busy}
            onClick={onOpenCloudClipboard}
          />
        </GroupList>
      )}
      {!mobile && (onOpenLocalDesigns || (user && (openPublishedSkins || onOpenCommunity))) && (
        <GroupList title={text("我的内容", "My content")}>
          {onOpenLocalDesigns && (
            <Row
              title={text("我的设计", "My designs")}
              description={text(
                "保存在本机的键盘皮肤，不会因登录账号而上传。",
                "Keyboard skins stay on this device when you sign in.",
              )}
            >
              <ActionButton
                action={onOpenLocalDesigns}
                className={account.rowButton}
                disabled={busy}
                label={text("打开设计器", "Open editor")}
              />
            </Row>
          )}
          {user && openPublishedSkins && (
            <AccountMeRow
              title={text("我发布的皮肤", "Published skins")}
              disabled={busy}
              onClick={openPublishedSkins}
            />
          )}
          {user && onOpenCommunity && (
            <>
              <AccountMeRow
                title={text("我发布的词库", "Published dictionaries")}
                disabled={busy}
                onClick={() => onOpenCommunity("published-dictionary")}
              />
              {communityHasReplies && (
                <AccountMeRow
                  title="我发布的回复模板"
                  disabled={busy}
                  onClick={() => onOpenCommunity("published-reply")}
                />
              )}
              <AccountMeRow
                title={text("收藏的词库", "Saved dictionaries")}
                disabled={busy}
                onClick={() => onOpenCommunity("saved-dictionary")}
              />
              {communityHasReplies && (
                <AccountMeRow
                  title="收藏的回复模板"
                  disabled={busy}
                  onClick={() => onOpenCommunity("saved-reply")}
                />
              )}
            </>
          )}
        </GroupList>
      )}
      {user && !mobile && (
        <GroupList title={text("账号", "Account")}>
          <Row
            title={text("这台设备", "This device")}
            description={text(
              "退出后，设置同步、云词库、云剪贴板和发布作品都需要重新登录才能使用。",
              "Sign in again to sync settings, access cloud dictionaries and the cloud clipboard, or publish your work.",
            )}
          >
            <ActionButton
              action={() => signOut(false)}
              className={account.rowButton}
              disabled={busy}
              label={text("退出登录", "Sign out")}
            />
          </Row>
          <Row
            title={text("所有设备", "All devices")}
            description={text(
              "所有已登录的设备都需要重新登录。",
              "You will need to sign in again on all devices.",
            )}
          >
            <ActionButton
              action={() => setConfirmation("logout-all")}
              className={account.rowButton}
              disabled={busy}
              label={text("退出所有设备", "Sign out of all devices")}
            />
          </Row>
          <Row
            title={text("注销账号", "Delete account")}
            description={text(
              "删除账号及已发布的作品、评分等云端数据，无法撤销。",
              "Permanently deletes your account, published work, ratings, and other cloud data.",
            )}
          >
            <ActionButton
              action={() => setConfirmation("delete")}
              className={account.rowDanger}
              disabled={busy}
              label={text("注销账号", "Delete account")}
            />
          </Row>
          {confirmation && (
            <div className={account.rowBlock}>
              <AccountConfirmation
                action={confirmation}
                busy={busy}
                onConfirm={() => {
                  if (confirmation)
                    runAccountSessionAction(confirmation, { signOut, deleteAccount });
                }}
                onCancel={() => setConfirmation(null)}
              />
            </div>
          )}
        </GroupList>
      )}
      {mobile && (
        // The design's 我的 groups (dc.html `meGroups`), less the rows with nothing behind them (我的设备, 隐私, 开屏动画) and the ones the 设置 list already holds (词库, 自造词). The account's own settings stay on the profile page behind the card above.
        <>
          {((user && (onOpenCloudClipboard || onOpenCloudDictionary)) ||
            (onOpenDesktopDownload && !harmony)) && (
            <GroupList title="工具">
              {user && onOpenCloudClipboard && (
                <AccountMeRow title="云剪贴板" disabled={busy} onClick={onOpenCloudClipboard} />
              )}
              {user && onOpenCloudDictionary && (
                <AccountMeRow title="云词库" disabled={busy} onClick={onOpenCloudDictionary} />
              )}
              {onOpenDesktopDownload && !harmony && (
                <AccountMeRow
                  title="其他平台下载"
                  disabled={busy}
                  onClick={onOpenDesktopDownload}
                />
              )}
            </GroupList>
          )}
          {user && client.settingsSync && (
            <SettingsSyncCard client={client.settingsSync} userId={user.id} />
          )}
          {user && client.qqLinks && (
            <GroupList title="同步">
              <AccountMeRow
                title="绑定 QQ 群助手"
                disabled={busy}
                onClick={() => openSubpage("qq-links")}
              />
            </GroupList>
          )}
          {(onOpenLocalDesigns || (user && (openPublishedSkins || onOpenCommunity))) && (
            <GroupList title={text("我的内容", "My content")}>
              {onOpenLocalDesigns && (
                <AccountMeRow
                  title={text("我的设计", "My designs")}
                  disabled={busy}
                  onClick={onOpenLocalDesigns}
                />
              )}
              {user && openPublishedSkins && (
                <AccountMeRow
                  title={text("我发布的皮肤", "Published skins")}
                  disabled={busy}
                  onClick={openPublishedSkins}
                />
              )}
              {user && onOpenCommunity && (
                <>
                  <AccountMeRow
                    title={text("我发布的词库", "Published dictionaries")}
                    disabled={busy}
                    onClick={() => onOpenCommunity("published-dictionary")}
                  />
                  {communityHasReplies && (
                    <AccountMeRow
                      title="我发布的回复模板"
                      disabled={busy}
                      onClick={() => onOpenCommunity("published-reply")}
                    />
                  )}
                  <AccountMeRow
                    title={text("收藏的词库", "Saved dictionaries")}
                    disabled={busy}
                    onClick={() => onOpenCommunity("saved-dictionary")}
                  />
                  {communityHasReplies && (
                    <AccountMeRow
                      title="收藏的回复模板"
                      disabled={busy}
                      onClick={() => onOpenCommunity("saved-reply")}
                    />
                  )}
                </>
              )}
            </GroupList>
          )}
          <AccountMeSupportGroup
            disabled={busy}
            onReplayOnboarding={onReplayOnboarding}
            onOpenFeedback={onOpenFeedback}
            onOpenAbout={onOpenAbout}
          />
        </>
      )}
      {!mobile && (onOpenAbout || onOpenDesktopDownload || onReplayOnboarding) && (
        <GroupList title="关于">
          {onOpenAbout && <AccountMeRow title="关于水杉" disabled={busy} onClick={onOpenAbout} />}
          {onOpenDesktopDownload && (
            <AccountMeRow title="电脑版下载" disabled={busy} onClick={onOpenDesktopDownload} />
          )}
          {onReplayOnboarding && (
            <AccountMeRow title="重新查看新手引导" disabled={busy} onClick={onReplayOnboarding} />
          )}
        </GroupList>
      )}
    </div>
  );
}
