// @vitest-environment jsdom
import { accountProviderNames } from "../support/account-provider-names";
import { presentAccountName } from "../support/account-name";
import { cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";
import {
  AccountPage,
  SettingsPage,
  type AccountClient,
  type AccountProviders,
  type AccountUser,
} from "@msime/ui";
import { testHost } from "../support/host";
import { termsUrl, privacyUrl } from "../../../../packages/ui/src/settings/app-resources";
import { SettingsLanguageContext } from "../../../../packages/ui/src/settings/settings-language";
import { LoginSheet } from "../../../../packages/ui/src/account/login-sheet";

afterEach(cleanup);

const user: AccountUser = {
  id: "synthetic-huawei-user",
  displayName: "合成华为用户",
  preferredName: "合成华为用户",
  createdAt: "2026-01-01T00:00:00Z",
};
const consentName = "我已阅读并同意《用户协议》和《隐私政策》";
const prompt = "请先阅读并勾选同意《用户协议》和《隐私政策》";
/** 服务端两种第三方登录都开着；按钮出不出现只看宿主提供了哪一个。 */
const bothEnabled: AccountProviders = { email: true, phone: false, google: true, huawei: true };

function baseClient(overrides: Partial<AccountClient> = {}): AccountClient {
  return {
    status: vi.fn().mockResolvedValue({ user: null }),
    providers: vi.fn().mockResolvedValue(bothEnabled),
    requestCode: vi.fn().mockResolvedValue({ challengeId: "synthetic-challenge", expiresIn: 300 }),
    login: vi.fn().mockResolvedValue({ user }),
    profile: vi
      .fn()
      .mockResolvedValue({ user, providers: ["huawei"], providerNames: accountProviderNames }),
    namePresentation: presentAccountName,
    rename: vi.fn(),
    logout: vi.fn().mockResolvedValue(undefined),
    deleteAccount: vi.fn(),
    clearExpired: vi.fn(),
    ...overrides,
  };
}

/** 鸿蒙宿主的形状（apps/harmony/src/main.tsx）：提供 huaweiLogin，不提供 googleLogin。 */
function harmonyClient(overrides: Partial<AccountClient> = {}): AccountClient {
  return baseClient({ huaweiLogin: vi.fn().mockResolvedValue({ user }), ...overrides });
}

/** 桌面宿主的形状：提供 Google 回环登录，没有 Account Kit。 */
function desktopClient(): AccountClient {
  return baseClient({
    googleLogin: vi.fn().mockResolvedValue({ user }),
    googleCancel: vi.fn().mockResolvedValue(undefined),
  });
}

function sheet(account: AccountClient, providers: AccountProviders = bothEnabled) {
  const onSignedIn = vi.fn();
  render(
    <LoginSheet
      client={account}
      providers={providers}
      onProvidersChange={vi.fn()}
      onSignedIn={onSignedIn}
      onClearedExpired={vi.fn()}
      onClose={vi.fn()}
    />,
  );
  return { onSignedIn, dialog: within(screen.getByRole("dialog", { name: "登录水杉" })) };
}

test("英语登录保留同意状态、验证码挑战和原宿主请求", async () => {
  const account = harmonyClient({
    requestCode: vi
      .fn()
      .mockRejectedValueOnce({ code: "account_rate_limited" })
      .mockResolvedValueOnce({ challengeId: "synthetic-challenge", expiresIn: 300 }),
  });
  const onSignedIn = vi.fn();
  const onOpenUrl = vi.fn();
  const view = (language: "en" | "zh-CN") => (
    <SettingsLanguageContext.Provider value={language}>
      <LoginSheet
        client={account}
        providers={bothEnabled}
        onProvidersChange={vi.fn()}
        onSignedIn={onSignedIn}
        onClearedExpired={vi.fn()}
        onClose={vi.fn()}
        onOpenUrl={onOpenUrl}
      />
    </SettingsLanguageContext.Provider>
  );
  const { rerender } = render(view("en"));
  const dialog = within(screen.getByRole("dialog", { name: "Sign in to Metasequoia" }));
  expect(dialog.getByRole("button", { name: "Sign in with HUAWEI ID" })).toBeTruthy();
  fireEvent.click(dialog.getByRole("button", { name: "Terms of Service" }));
  fireEvent.click(dialog.getByRole("button", { name: "Privacy Policy" }));
  expect(onOpenUrl.mock.calls).toEqual([[termsUrl], [privacyUrl]]);
  fireEvent.click(dialog.getByRole("button", { name: "Continue with email" }));
  fireEvent.change(dialog.getByRole("textbox", { name: "Email address" }), {
    target: { value: "synthetic@example.test" },
  });
  fireEvent.click(dialog.getByRole("button", { name: "Send code" }));
  expect(dialog.getByRole("alert").textContent).toContain(
    "Read and accept the Terms of Service and Privacy Policy",
  );
  expect(account.requestCode).not.toHaveBeenCalled();
  expect(document.activeElement).toBe(dialog.getByRole("checkbox"));

  fireEvent.click(dialog.getByRole("checkbox"));
  fireEvent.click(dialog.getByRole("button", { name: "Send code" }));
  expect(await dialog.findByText("Too many requests. Try again later.")).toBeTruthy();
  fireEvent.click(dialog.getByRole("button", { name: "Send code" }));
  const code = await dialog.findByRole("textbox", { name: "6-digit code" });
  expect(dialog.getByText("Check your messages for the verification code.")).toBeTruthy();
  fireEvent.change(code, { target: { value: "123456" } });
  expect(account.requestCode).toHaveBeenLastCalledWith("email", "synthetic@example.test");

  rerender(view("zh-CN"));
  const chinese = within(screen.getByRole("dialog", { name: "登录水杉" }));
  expect((chinese.getByRole("checkbox") as HTMLInputElement).checked).toBe(true);
  expect((chinese.getByRole("textbox", { name: "6 位验证码" }) as HTMLInputElement).value).toBe(
    "123456",
  );
  expect(account.requestCode).toHaveBeenCalledTimes(2);
  fireEvent.click(chinese.getByRole("button", { name: "登录" }));
  await waitFor(() => expect(onSignedIn).toHaveBeenCalledWith(user));
  expect(account.login).toHaveBeenCalledExactlyOnceWith("synthetic-challenge", "123456");
});

test("鸿蒙登录面板给出「华为账号登录」，不再给 Google 登录", () => {
  const { dialog } = sheet(harmonyClient());
  const button = dialog.getByRole("button", { name: "华为账号登录" });
  // 按华为账号登录按钮规范，按钮里带华为标志：浅色主题的红色版和深色主题的白色版各一张，都只是装饰，不改按钮的名字。
  const logos = button.querySelectorAll("img");
  expect(logos).toHaveLength(2);
  logos.forEach((logo) => expect(logo.getAttribute("alt")).toBe(""));
  // 邮箱登录同样是图标加文字，与华为账号那一行对齐。
  expect(
    dialog.getByRole("button", { name: "使用邮箱登录" }).querySelector("svg[aria-hidden='true']"),
  ).not.toBeNull();
  expect(dialog.queryByRole("button", { name: "使用 Google 登录" })).toBeNull();
  expect(dialog.queryByText("当前没有可用的登录方式，请稍后重试。")).toBeNull();
});

test("华为账号登录与其他登录方式走同一个同意勾选，勾上之后才拉起授权", async () => {
  const account = harmonyClient();
  const { dialog, onSignedIn } = sheet(account);
  const checkbox = dialog.getByRole("checkbox", { name: consentName });

  fireEvent.click(dialog.getByRole("button", { name: "华为账号登录" }));
  expect(account.huaweiLogin).not.toHaveBeenCalled();
  expect(dialog.getByRole("alert").textContent).toBe(prompt);
  expect(document.activeElement).toBe(checkbox);

  fireEvent.click(checkbox);
  fireEvent.click(dialog.getByRole("button", { name: "华为账号登录" }));
  await waitFor(() => expect(onSignedIn).toHaveBeenCalledWith(user));
  expect(account.huaweiLogin).toHaveBeenCalledTimes(1);
});

test("服务端没开华为账号时鸿蒙面板不给按钮；只剩它一种时也会提示没有可用的登录方式", () => {
  sheet(harmonyClient(), { email: true, phone: false, huawei: false });
  expect(screen.queryByRole("button", { name: "华为账号登录" })).toBeNull();
  cleanup();

  const { dialog } = sheet(harmonyClient(), { email: false, phone: false, huawei: false });
  expect(dialog.getByText("当前没有可用的登录方式，请稍后重试。")).not.toBeNull();
  cleanup();

  // 华为账号是唯一一种时不算「没有可用的登录方式」。
  const only = sheet(harmonyClient(), { email: false, phone: false, huawei: true }).dialog;
  expect(only.getByRole("button", { name: "华为账号登录" })).not.toBeNull();
  expect(only.queryByText("当前没有可用的登录方式，请稍后重试。")).toBeNull();
});

test("华为账号授权被取消或失败时面板留着，提示走账号页的错误文案", async () => {
  const account = harmonyClient({
    huaweiLogin: vi.fn().mockRejectedValue({ code: "account_network" }),
  });
  const { dialog, onSignedIn } = sheet(account);
  fireEvent.click(dialog.getByRole("checkbox", { name: consentName }));
  fireEvent.click(dialog.getByRole("button", { name: "华为账号登录" }));
  expect(await dialog.findByText("网络连接失败，请检查网络后重试。")).not.toBeNull();
  expect(onSignedIn).not.toHaveBeenCalled();
});

test("别的平台不变：没有 huaweiLogin 的宿主即使服务端开着华为账号也不给按钮，Google 照旧", () => {
  const { dialog } = sheet(desktopClient());
  expect(dialog.queryByRole("button", { name: "华为账号登录" })).toBeNull();
  expect(dialog.getByRole("button", { name: "使用 Google 登录" })).not.toBeNull();
});

test("鸿蒙二合一的英文账号入口按已有能力显示并沿用同意门", async () => {
  const account = harmonyClient();
  render(
    <SettingsPage
      initialPage="account"
      language="en"
      client={{
        host: testHost({ platform: "harmony", mobile_settings: false, panel_windows: true }),
        load: vi.fn().mockResolvedValue({ format_version: 1, revision: 1, preferences: {} }),
        save: vi.fn(),
        account,
      }}
    />,
  );
  expect(await screen.findByRole("heading", { name: "Welcome to Metasequoia" })).toBeTruthy();
  expect(screen.getByText("Manage your account and sync settings across devices.")).toBeTruthy();
  expect(screen.getByText("Sign in to sync dictionaries across devices.")).toBeTruthy();
  fireEvent.click(screen.getByRole("button", { name: "Continue with email" }));
  expect(screen.getByRole("heading", { name: "Email sign-in" })).toBeTruthy();
  fireEvent.change(screen.getByRole("textbox", { name: "Email address" }), {
    target: { value: "synthetic@example.test" },
  });
  fireEvent.click(screen.getByRole("button", { name: "Get code" }));
  expect(account.requestCode).not.toHaveBeenCalled();

  fireEvent.click(screen.getByRole("checkbox"));
  fireEvent.click(screen.getByRole("button", { name: "Get code" }));
  const code = await screen.findByRole("textbox", { name: "6-digit code" });
  fireEvent.change(code, { target: { value: "123456" } });
  fireEvent.click(screen.getByRole("button", { name: "Sign in" }));
  expect(await screen.findByRole("button", { name: "Edit profile" })).toBeTruthy();
  expect(account.requestCode).toHaveBeenCalledExactlyOnceWith("email", "synthetic@example.test");
  expect(account.login).toHaveBeenCalledExactlyOnceWith("synthetic-challenge", "123456");
});

test("桌面式账号页（鸿蒙 2in1）同样给出华为账号登录、要先勾选同意，登录后读个人资料", async () => {
  const account = harmonyClient();
  render(<AccountPage client={account} />);
  const button = await screen.findByRole("button", { name: "华为账号登录" });
  expect(button.querySelectorAll("img")).toHaveLength(2);
  expect(screen.queryByRole("button", { name: "使用 Google 登录" })).toBeNull();

  fireEvent.click(button);
  expect(account.huaweiLogin).not.toHaveBeenCalled();
  expect(screen.getByRole("alert").textContent).toBe(prompt);

  fireEvent.click(screen.getByRole("checkbox", { name: consentName }));
  fireEvent.click(screen.getByRole("button", { name: "华为账号登录" }));
  await waitFor(() => expect(account.profile).toHaveBeenCalled());
  expect(await screen.findByText("登录成功。")).not.toBeNull();
});

test("桌面式账号页在 macOS、Linux 上不变：没有华为账号按钮，Google 按钮还在", async () => {
  render(<AccountPage client={desktopClient()} />);
  expect(await screen.findByRole("button", { name: "使用 Google 登录" })).not.toBeNull();
  expect(screen.queryByRole("button", { name: "华为账号登录" })).toBeNull();
});
