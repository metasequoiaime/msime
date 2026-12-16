// @vitest-environment jsdom
import { accountProviderNames } from "../support/account-provider-names";
import { accountNameResult, presentAccountName } from "../support/account-name";
import { testHost } from "../support/host";
import { settingsFormReady } from "../support/settings-form";
import { useState } from "react";
import { afterEach, expect, test, vi } from "vitest";
import { act, cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import {
  AccountPage,
  SettingsPage,
  ToastProvider,
  WelcomeFlowPage,
  type AccountClient,
  type AccountProfile,
  type AccountUser,
  type AppThemeCatalogEntry,
  type AppThemeClient,
  type AppThemeId,
  type SettingsSyncClient,
  type Snapshot,
} from "@msime/ui";
import { SettingsLanguageContext } from "../../../../packages/ui/src/settings/settings-language";

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
  window.history.replaceState({}, "");
});

const user: AccountUser = {
  id: "fixture-user-id",
  displayName: "水杉测试用户",
  preferredName: "水杉测试用户",
  createdAt: "2026-01-01T00:00:00Z",
};
const profile: AccountProfile = { user, providers: ["email"], providerNames: accountProviderNames };

function account(overrides: Partial<AccountClient> = {}): AccountClient {
  return {
    status: vi.fn().mockResolvedValue({ user: null }),
    providers: vi.fn().mockResolvedValue({ email: true, phone: true }),
    requestCode: vi.fn().mockResolvedValue({ challengeId: "fixture-challenge", expiresIn: 300 }),
    login: vi.fn().mockResolvedValue({ user }),
    profile: vi.fn().mockResolvedValue(profile),
    namePresentation: presentAccountName,
    rename: vi.fn().mockResolvedValue(profile),
    logout: vi.fn().mockResolvedValue(undefined),
    deleteAccount: vi.fn().mockResolvedValue(undefined),
    clearExpired: vi.fn().mockResolvedValue(undefined),
    ...overrides,
  };
}

function deferred<T>() {
  let resolve!: (value: T) => void;
  let reject!: (reason: unknown) => void;
  const promise = new Promise<T>((accept, fail) => {
    resolve = accept;
    reject = fail;
  });
  return { promise, resolve, reject };
}

/** 勾上登录前的隐私政策同意；不勾时验证码、Google 和 Apple 登录都不会发出请求。 */
async function agreeToPrivacyPolicy(scope: Pick<typeof screen, "findByRole"> = screen) {
  fireEvent.click(
    await scope.findByRole("checkbox", { name: "我已阅读并同意《用户协议》和《隐私政策》" }),
  );
}

test("code login trims the target, requires six ASCII digits and loads the profile", async () => {
  const client = account();
  const onLoginComplete = vi.fn();
  render(<AccountPage client={client} onLoginComplete={onLoginComplete} />);
  await agreeToPrivacyPolicy();
  fireEvent.click(await screen.findByRole("button", { name: "邮箱登录" }));
  fireEvent.change(screen.getByRole("textbox", { name: "邮箱地址" }), {
    target: { value: "  fixture@example.test  " },
  });
  fireEvent.click(screen.getByRole("button", { name: "获取验证码" }));
  await waitFor(() =>
    expect(client.requestCode).toHaveBeenCalledWith("email", "fixture@example.test"),
  );
  const login = await screen.findByRole("button", { name: "登录" });
  expect((login as HTMLButtonElement).disabled).toBe(true);
  fireEvent.change(screen.getByRole("textbox", { name: "6 位验证码" }), {
    target: { value: "12a３3456" },
  });
  expect((screen.getByRole("textbox", { name: "6 位验证码" }) as HTMLInputElement).value).toBe(
    "123456",
  );
  fireEvent.click(screen.getByRole("button", { name: "登录" }));
  await waitFor(() => expect(client.login).toHaveBeenCalledWith("fixture-challenge", "123456"));
  expect(await screen.findByText("水杉测试用户")).not.toBeNull();
  expect(onLoginComplete).toHaveBeenCalledOnce();
  fireEvent.click(screen.getByRole("button", { name: "编辑个人资料" }));
  expect(
    within(screen.getByRole("dialog", { name: "编辑个人资料" })).getByText("邮箱"),
  ).not.toBeNull();
  expect(screen.queryByText("fixture-challenge")).toBeNull();
});

test("ignores a same-tick duplicate verification-code request", async () => {
  const pending = deferred<{ challengeId: string; expiresIn: number }>();
  const requestCode = vi.fn().mockReturnValue(pending.promise);
  const client = account({
    providers: vi.fn().mockResolvedValue({ email: true, phone: false }),
    requestCode,
  });
  render(<AccountPage client={client} />);
  await agreeToPrivacyPolicy();
  fireEvent.click(await screen.findByRole("button", { name: "邮箱登录" }));
  fireEvent.change(screen.getByRole("textbox", { name: "邮箱地址" }), {
    target: { value: "fixture@example.test" },
  });
  const request = screen.getByRole("button", { name: "获取验证码" });
  act(() => {
    fireEvent.click(request);
    fireEvent.click(request);
  });
  expect(requestCode).toHaveBeenCalledOnce();
  pending.resolve({ challengeId: "fixture-challenge", expiresIn: 300 });
  await waitFor(() => expect(screen.getByRole("textbox", { name: "6 位验证码" })).not.toBeNull());
});

test("profile rename, logout-all confirmation and account deletion use explicit actions", async () => {
  const renamed = { ...user, displayName: "新昵称", preferredName: "新昵称" };
  const client = account({
    namePresentation: async (name) => accountNameResult(name === "  新昵称  " ? "新昵称" : name),
    status: vi.fn().mockResolvedValue({ user }),
    rename: vi.fn().mockResolvedValue({
      user: renamed,
      providers: ["email"],
      providerNames: accountProviderNames,
    }),
  });
  render(<AccountPage client={client} />);
  fireEvent.click(await screen.findByRole("button", { name: "编辑个人资料" }));
  // The profile dialog is the only place the nickname is edited; the page itself has no second nickname field.
  expect(screen.getAllByRole("textbox", { name: /社区昵称/ })).toHaveLength(1);
  const name = screen.getByRole("textbox", { name: "编辑社区昵称" });
  fireEvent.change(name, { target: { value: "  新昵称  " } });
  await waitFor(() =>
    expect(screen.getByRole("button", { name: "保存修改" })).toHaveProperty("disabled", false),
  );
  fireEvent.click(screen.getByRole("button", { name: "保存修改" }));
  await waitFor(() => expect(client.rename).toHaveBeenCalledWith("新昵称"));
  expect(await screen.findByText("昵称已更新。")).not.toBeNull();

  fireEvent.click(screen.getByRole("button", { name: "退出所有设备" }));
  expect(screen.getByRole("alertdialog", { name: "确认退出所有设备" })).not.toBeNull();
  fireEvent.click(screen.getByRole("button", { name: "取消" }));
  expect(client.logout).not.toHaveBeenCalled();
  fireEvent.click(screen.getByRole("button", { name: "退出所有设备" }));
  fireEvent.click(screen.getByRole("button", { name: "确认退出所有设备" }));
  await waitFor(() => expect(client.logout).toHaveBeenCalledWith(true));
});

test("鸿蒙二合一资料随应用语言显示并保留昵称草稿与会话操作", async () => {
  const renamed = { ...user, displayName: "Example Forest", preferredName: "Example Forest" };
  const client = account({
    status: vi.fn().mockResolvedValue({ user }),
    namePresentation: async (name) => accountNameResult(name.trim()),
    rename: vi.fn().mockResolvedValue({ ...profile, user: renamed }),
  });
  const view = (language: "en" | "zh-CN") => (
    <SettingsLanguageContext.Provider value={language}>
      <AccountPage client={client} platform="harmony" mobile={false} />
    </SettingsLanguageContext.Provider>
  );
  const { rerender } = render(view("en"));
  fireEvent.click(await screen.findByRole("button", { name: "Edit profile" }));
  const dialog = within(screen.getByRole("dialog", { name: "Edit profile" }));
  expect(dialog.getByText("Community nickname", { exact: true })).toBeTruthy();
  expect(dialog.getByText("Account ID", { exact: true })).toBeTruthy();
  expect(dialog.getByText("Sign-in methods", { exact: true })).toBeTruthy();
  expect(dialog.getByText("Email", { exact: true })).toBeTruthy();
  const name = dialog.getByRole("textbox", { name: "Edit community nickname" });
  fireEvent.change(name, { target: { value: "  Example Forest  " } });

  rerender(view("zh-CN"));
  expect(screen.getByRole("textbox", { name: "编辑社区昵称" })).toHaveProperty(
    "value",
    "  Example Forest  ",
  );
  rerender(view("en"));
  const save = dialog.getByRole("button", { name: "Save changes" });
  await waitFor(() => expect(save).toHaveProperty("disabled", false));
  fireEvent.click(save);
  await screen.findByText("Nickname updated.");
  expect(client.rename).toHaveBeenCalledExactlyOnceWith("Example Forest");

  fireEvent.click(screen.getByRole("button", { name: "Delete account" }));
  const deletion = within(screen.getByRole("alertdialog", { name: "Confirm account deletion" }));
  fireEvent.click(deletion.getByRole("button", { name: "Cancel" }));
  expect(client.deleteAccount).not.toHaveBeenCalled();

  fireEvent.click(screen.getByRole("button", { name: "Sign out of all devices" }));
  const logout = within(
    screen.getByRole("alertdialog", { name: "Confirm sign-out on all devices" }),
  );
  fireEvent.click(logout.getByRole("button", { name: "Confirm sign-out on all devices" }));
  await screen.findByText("Signed out of all devices.");
  expect(client.logout).toHaveBeenCalledExactlyOnceWith(true);
});

test("a late profile mutation is ignored after the profile page unmounts", async () => {
  let finish!: (value: AccountProfile) => void;
  const client = account({
    status: vi.fn().mockResolvedValue({ user }),
    rename: vi.fn(
      () =>
        new Promise<AccountProfile>((resolve) => {
          finish = resolve;
        }),
    ),
  });
  const view = render(<AccountPage client={client} platform="ios" />);
  fireEvent.click(await screen.findByRole("button", { name: "编辑个人资料" }));
  fireEvent.change(await screen.findByRole("textbox", { name: "编辑社区昵称" }), {
    target: { value: "晚到的昵称" },
  });
  await waitFor(() =>
    expect(screen.getByRole("button", { name: "保存昵称" })).toHaveProperty("disabled", false),
  );
  fireEvent.click(screen.getByRole("button", { name: "保存昵称" }));
  await waitFor(() => expect(client.rename).toHaveBeenCalledOnce());
  view.unmount();
  finish({
    user: { ...user, displayName: "晚到的昵称", preferredName: "晚到的昵称" },
    providers: ["email"],
    providerNames: accountProviderNames,
  });
  await Promise.resolve();
});

test("a desktop profile rename response from a replaced client is ignored", async () => {
  let resolveOld!: (value: AccountProfile) => void;
  const oldClient = account({
    status: vi.fn().mockResolvedValue({ user }),
    rename: vi.fn(
      () =>
        new Promise<AccountProfile>((resolve) => {
          resolveOld = resolve;
        }),
    ),
  });
  const nextClient = account({
    status: vi.fn().mockResolvedValue({ user }),
  });
  const view = render(<AccountPage client={oldClient} />);
  fireEvent.click(await screen.findByRole("button", { name: "编辑个人资料" }));
  const name = screen.getByRole("textbox", { name: "编辑社区昵称" });
  fireEvent.change(name, { target: { value: "旧客户端昵称" } });
  await waitFor(() =>
    expect(screen.getByRole("button", { name: "保存修改" })).toHaveProperty("disabled", false),
  );
  fireEvent.click(screen.getByRole("button", { name: "保存修改" }));
  await waitFor(() => expect(oldClient.rename).toHaveBeenCalledWith("旧客户端昵称"));

  view.rerender(<AccountPage client={nextClient} />);
  await screen.findByRole("button", { name: "编辑个人资料" });
  await act(async () => {
    resolveOld({
      user: { ...user, displayName: "响应旧昵称", preferredName: "响应旧昵称" },
      providers: ["email"],
      providerNames: accountProviderNames,
    });
    await Promise.resolve();
    await Promise.resolve();
  });
  expect(screen.queryByText("响应旧昵称")).toBeNull();
  fireEvent.click(screen.getByRole("button", { name: "编辑个人资料" }));
  expect(screen.queryByDisplayValue("响应旧昵称")).toBeNull();
});

test("mobile accounts keep profile editing and session actions on the pushed profile page", async () => {
  window.history.replaceState({ msimeSettings: true, page: "account" }, "");
  const client = account({ status: vi.fn().mockResolvedValue({ user }) });
  render(<AccountPage client={client} platform="ios" />);
  const profileCard = await screen.findByRole("button", { name: "编辑个人资料" });
  expect(screen.queryByRole("heading", { name: "个人资料" })).toBeNull();
  expect(screen.queryByRole("heading", { name: "账号" })).toBeNull();
  expect(screen.queryByText("账号操作")).toBeNull();
  fireEvent.click(profileCard);
  expect(await screen.findByRole("heading", { name: "编辑资料" })).not.toBeNull();
  fireEvent.click(screen.getByRole("button", { name: "重新登录" }));
  expect(screen.getByRole("alertdialog", { name: "确认重新登录" })).not.toBeNull();
  fireEvent.click(screen.getByRole("button", { name: "确认" }));
  await waitFor(() => expect(client.clearExpired).toHaveBeenCalledTimes(1));
});

test("mobile profile ignores a same-tick duplicate nickname save", async () => {
  const pending = deferred<AccountProfile>();
  const rename = vi.fn().mockReturnValue(pending.promise);
  const client = account({
    status: vi.fn().mockResolvedValue({ user }),
    rename,
  });
  render(<AccountPage client={client} platform="ios" />);
  fireEvent.click(await screen.findByRole("button", { name: "编辑个人资料" }));
  const name = screen.getByRole("textbox", { name: "编辑社区昵称" });
  fireEvent.change(name, { target: { value: "移动端新昵称" } });
  const save = screen.getByRole("button", { name: "保存昵称" });
  await waitFor(() => expect(save).toHaveProperty("disabled", false));
  act(() => {
    fireEvent.click(save);
    fireEvent.click(save);
  });
  await waitFor(() => expect(rename).toHaveBeenCalledOnce());
  pending.resolve({
    user: { ...user, displayName: "移动端新昵称", preferredName: "移动端新昵称" },
    providers: ["email"],
    providerNames: accountProviderNames,
  });
  await waitFor(() => expect(screen.getByText("昵称已更新。")).not.toBeNull());
});

test("a mobile profile rename response from a replaced client is ignored", async () => {
  let resolveOld!: (value: AccountProfile) => void;
  const oldClient = account({
    status: vi.fn().mockResolvedValue({ user }),
    rename: vi.fn(() => new Promise<AccountProfile>((resolve) => (resolveOld = resolve))),
  });
  const nextClient = account({ status: vi.fn().mockResolvedValue({ user }) });
  const view = render(<AccountPage client={oldClient} platform="ios" />);
  fireEvent.click(await screen.findByRole("button", { name: "编辑个人资料" }));
  fireEvent.change(await screen.findByRole("textbox", { name: "编辑社区昵称" }), {
    target: { value: "旧客户端昵称" },
  });
  await waitFor(() =>
    expect(screen.getByRole("button", { name: "保存昵称" })).toHaveProperty("disabled", false),
  );
  fireEvent.click(screen.getByRole("button", { name: "保存昵称" }));
  await waitFor(() => expect(oldClient.rename).toHaveBeenCalled());
  view.rerender(<AccountPage client={nextClient} platform="ios" />);
  resolveOld({
    user: { ...user, displayName: "响应旧昵称", preferredName: "响应旧昵称" },
    providers: ["email"],
    providerNames: accountProviderNames,
  });
  await Promise.resolve();
  expect(screen.queryByText("响应旧昵称")).toBeNull();
});

test("Harmony uses the mobile account flow instead of desktop account controls", async () => {
  window.history.replaceState({ msimeSettings: true, page: "account" }, "");
  const client = account({ status: vi.fn().mockResolvedValue({ user }) });
  render(<AccountPage client={client} platform="harmony" />);

  const profileCard = await screen.findByRole("button", { name: "编辑个人资料" });
  expect(screen.queryByRole("heading", { name: "个人资料" })).toBeNull();
  expect(screen.queryByText("账号操作")).toBeNull();
  fireEvent.click(profileCard);
  expect(await screen.findByRole("heading", { name: "个人资料" })).not.toBeNull();
  expect(window.history.state).toMatchObject({ accountSubpage: "profile" });
});

test("Harmony ignores the removed download subpage from stale history", async () => {
  window.history.replaceState(
    { msimeSettings: true, page: "account", accountSubpage: "download" },
    "",
  );
  harmonyMe({ client: account() });

  expect(await screen.findByRole("button", { name: "未登录，点按登录" })).not.toBeNull();
  expect(screen.queryByRole("heading", { name: "其他平台下载" })).toBeNull();
});

test("Harmony 2-in-1 uses desktop account controls even though its platform is Harmony", async () => {
  window.history.replaceState({ msimeSettings: true, page: "account" }, "");
  const client = account({ status: vi.fn().mockResolvedValue({ user }) });
  render(<AccountPage client={client} platform="harmony" mobile={false} />);

  expect(await screen.findByRole("heading", { name: "账号" })).not.toBeNull();
  fireEvent.click(screen.getByRole("button", { name: "编辑个人资料" }));
  expect(await screen.findByRole("dialog", { name: "编辑个人资料" })).not.toBeNull();
});

test("settings passes the Harmony 2-in-1 form factor into the account page", async () => {
  const client = account({ status: vi.fn().mockResolvedValue({ user }) });
  render(
    <SettingsPage
      initialPage="account"
      client={{
        load: async () => preferences,
        save: vi.fn(),
        host: testHost({ platform: "harmony", mobile_settings: false }),
        account: client,
      }}
    />,
  );

  expect(await screen.findByRole("heading", { name: "账号" })).not.toBeNull();
  expect(screen.getByRole("button", { name: "编辑个人资料" })).not.toBeNull();
});

test("the mobile login sheet exposes its caller's cancel action", async () => {
  const onCancelLogin = vi.fn();
  render(<AccountPage client={account()} platform="harmony" onCancelLogin={onCancelLogin} />);

  expect(await screen.findByRole("heading", { name: "登录水杉" })).not.toBeNull();
  fireEvent.click(screen.getByRole("button", { name: "关闭" }));
  expect(onCancelLogin).toHaveBeenCalledOnce();
});

// 对话是常驻标签，打开时不自动聚焦输入框（不弹键盘）；登录面板关掉后回到对话。
test("Harmony chat login leaves the composer unfocused and cancel returns to it", async () => {
  window.history.replaceState({ msimeSettings: true, page: "chat" }, "");
  render(
    <SettingsPage
      initialPage="chat"
      client={{
        load: async () => preferences,
        save: vi.fn(),
        // 鸿蒙按 AI 生成类资质到位、总闸打开时的样子报 `ai_generation`。
        host: testHost({ platform: "harmony", ai_generation: true }),
        home: {},
        chat: {
          models: vi.fn().mockRejectedValue({ code: "account_unauthorized" }),
          complete: vi.fn(),
        },
        account: account(),
      }}
    />,
  );

  const composer = await screen.findByRole("textbox", { name: "聊天消息" });
  fireEvent.click(await screen.findByRole("button", { name: "登录使用 AI" }));
  expect(document.activeElement).not.toBe(composer);
  expect(await screen.findByRole("heading", { name: "登录水杉" })).not.toBeNull();
  expect(screen.queryByText("账号操作")).toBeNull();
  fireEvent.click(screen.getByRole("button", { name: "关闭" }));
  expect(await screen.findByRole("button", { name: "登录使用 AI" })).not.toBeNull();
});

// Apple's account detail rows are 账号 ID, 登录方式 and 加入水杉, and the ID row is
// itself the copy button. The desktop editor had a case for that; the mobile
// page it pushes did not, so the parity was only true by inspection.
test("the mobile profile page copies the account ID and shows the join date", async () => {
  window.history.replaceState({ msimeSettings: true, page: "account" }, "");
  const writeText = vi.fn().mockResolvedValue(undefined);
  Object.defineProperty(navigator, "clipboard", { configurable: true, value: { writeText } });
  const client = account({ status: vi.fn().mockResolvedValue({ user }) });
  render(<AccountPage client={client} platform="android" />);
  fireEvent.click(await screen.findByRole("button", { name: "编辑个人资料" }));
  await screen.findByRole("heading", { name: "编辑资料" });

  expect(screen.getByText("加入水杉")).not.toBeNull();
  fireEvent.click(screen.getByRole("button", { name: "#FIXTUR" }));
  await waitFor(() => expect(writeText).toHaveBeenCalledWith("fixture-user-id"));
  expect(await screen.findByRole("button", { name: "已复制" })).not.toBeNull();
});

test("profile card opens the shared editor and copies the complete account ID", async () => {
  const writeText = vi.fn().mockResolvedValue(undefined);
  Object.defineProperty(navigator, "clipboard", { configurable: true, value: { writeText } });
  const client = account({ status: vi.fn().mockResolvedValue({ user }) });
  render(<AccountPage client={client} />);
  fireEvent.click(await screen.findByRole("button", { name: "编辑个人资料" }));
  const dialog = screen.getByRole("dialog", { name: "编辑个人资料" });
  expect(within(dialog).getByText("加入水杉")).not.toBeNull();
  fireEvent.click(within(dialog).getByRole("button", { name: "#FIXTUR" }));
  await waitFor(() => expect(writeText).toHaveBeenCalledWith("fixture-user-id"));
  fireEvent.click(screen.getByRole("button", { name: "关闭" }));
  expect(screen.queryByRole("dialog", { name: "编辑个人资料" })).toBeNull();
});

test("iOS Apple sign-in stays behind the native account client boundary", async () => {
  const appleLogin = vi.fn().mockResolvedValue({ user });
  const client = account({
    providers: vi.fn().mockResolvedValue({ email: false, phone: false, apple: true }),
    appleLogin,
  });
  render(<AccountPage client={client} />);
  await agreeToPrivacyPolicy();
  fireEvent.click(await screen.findByRole("button", { name: "使用 Apple 登录" }));
  await waitFor(() => expect(appleLogin).toHaveBeenCalledTimes(1));
  expect(screen.queryByText(/token|nonce/i)).toBeNull();
});

test("an Apple sign-in response from a replaced account client is ignored", async () => {
  let resolveOld!: (value: { user?: AccountUser | null }) => void;
  const oldClient = account({
    providers: vi.fn().mockResolvedValue({ email: false, phone: false, apple: true }),
    appleLogin: vi.fn(
      () =>
        new Promise<{ user?: AccountUser | null }>((resolve) => {
          resolveOld = resolve;
        }),
    ),
  });
  const nextClient = account({
    providers: vi.fn().mockResolvedValue({ email: true, phone: false }),
    status: vi.fn().mockResolvedValue({ user: null }),
  });
  const view = render(<AccountPage client={oldClient} />);
  await agreeToPrivacyPolicy();
  fireEvent.click(await screen.findByRole("button", { name: "使用 Apple 登录" }));
  await waitFor(() => expect(oldClient.appleLogin).toHaveBeenCalledTimes(1));

  view.rerender(<AccountPage client={nextClient} />);
  await screen.findByRole("button", { name: "邮箱登录" });
  await act(async () => {
    resolveOld({ user });
    await Promise.resolve();
    await Promise.resolve();
  });
  expect(oldClient.profile).not.toHaveBeenCalled();
  expect(screen.queryByText("水杉测试用户")).toBeNull();
});

test("an Apple-only backend without a native Apple client shows the empty login state", async () => {
  const client = account({
    providers: vi.fn().mockResolvedValue({ email: false, phone: false, apple: true }),
  });
  render(<AccountPage client={client} />);
  expect(await screen.findByText("当前没有可用的验证码登录方式，请稍后重试。")).not.toBeNull();
  expect(screen.queryByRole("button", { name: "使用 Apple 登录" })).toBeNull();
});

test("desktop Google sign-in runs through the native account client", async () => {
  const googleLogin = vi.fn().mockResolvedValue({ user });
  const onLoginComplete = vi.fn();
  const client = account({
    providers: vi.fn().mockResolvedValue({ email: true, phone: false, google: true }),
    profile: vi
      .fn()
      .mockResolvedValue({ user, providers: ["google"], providerNames: accountProviderNames }),
    googleLogin,
  });
  render(<AccountPage client={client} onLoginComplete={onLoginComplete} />);
  await agreeToPrivacyPolicy();
  fireEvent.click(await screen.findByRole("button", { name: "使用 Google 登录" }));
  await waitFor(() => expect(googleLogin).toHaveBeenCalledTimes(1));
  await waitFor(() => expect(onLoginComplete).toHaveBeenCalledTimes(1));
  expect(client.profile).toHaveBeenCalled();
  fireEvent.click(await screen.findByRole("button", { name: "编辑个人资料" }));
  expect(
    await within(screen.getByRole("dialog", { name: "编辑个人资料" })).findByText("Google"),
  ).not.toBeNull();
  expect(client.requestCode).not.toHaveBeenCalled();
  expect(screen.queryByText(/token|code|state/i)).toBeNull();
});

test("a Google sign-in response from a replaced account client is ignored", async () => {
  let resolveOld!: (value: { user?: AccountUser | null }) => void;
  const oldClient = account({
    providers: vi.fn().mockResolvedValue({ email: false, phone: false, google: true }),
    googleLogin: vi.fn(
      () =>
        new Promise<{ user?: AccountUser | null }>((resolve) => {
          resolveOld = resolve;
        }),
    ),
  });
  const nextClient = account({
    providers: vi.fn().mockResolvedValue({ email: true, phone: false }),
    status: vi.fn().mockResolvedValue({ user: null }),
  });
  const view = render(<AccountPage client={oldClient} />);
  await agreeToPrivacyPolicy();
  fireEvent.click(await screen.findByRole("button", { name: "使用 Google 登录" }));
  await waitFor(() => expect(oldClient.googleLogin).toHaveBeenCalledTimes(1));

  view.rerender(<AccountPage client={nextClient} />);
  await screen.findByRole("button", { name: "邮箱登录" });
  await act(async () => {
    resolveOld({ user });
    await Promise.resolve();
    await Promise.resolve();
  });
  expect(oldClient.profile).not.toHaveBeenCalled();
  expect(screen.queryByText("水杉测试用户")).toBeNull();
});

test("Google sign-in needs both the backend provider and a native Google client", async () => {
  const withoutClient = account({
    providers: vi.fn().mockResolvedValue({ email: false, phone: false, google: true }),
  });
  render(<AccountPage client={withoutClient} />);
  expect(await screen.findByText("当前没有可用的验证码登录方式，请稍后重试。")).not.toBeNull();
  expect(screen.queryByRole("button", { name: "使用 Google 登录" })).toBeNull();
  cleanup();

  const googleLogin = vi.fn();
  const withoutProvider = account({
    providers: vi.fn().mockResolvedValue({ email: true, phone: false, google: false }),
    googleLogin,
  });
  render(<AccountPage client={withoutProvider} />);
  expect(await screen.findByRole("button", { name: "邮箱登录" })).not.toBeNull();
  expect(screen.queryByRole("button", { name: "使用 Google 登录" })).toBeNull();
  expect(googleLogin).not.toHaveBeenCalled();
});

test("a cancelled Google sign-in stays silent", async () => {
  const googleLogin = vi.fn().mockRejectedValue({ code: "account_cancelled" });
  const client = account({
    providers: vi.fn().mockResolvedValue({ email: false, phone: false, google: true }),
    googleLogin,
  });
  render(<AccountPage client={client} />);
  await agreeToPrivacyPolicy();
  fireEvent.click(await screen.findByRole("button", { name: "使用 Google 登录" }));
  await waitFor(() => expect(googleLogin).toHaveBeenCalledTimes(1));
  await waitFor(() =>
    expect(
      (screen.getByRole("button", { name: "使用 Google 登录" }) as HTMLButtonElement).disabled,
    ).toBe(false),
  );
  expect(screen.queryByRole("alert")).toBeNull();
});

test("a pending Google sign-in can be abandoned without waiting for the browser", async () => {
  let rejectLogin: (reason: unknown) => void = () => undefined;
  const googleLogin = vi.fn(
    () =>
      new Promise<{ user?: null }>((_, reject) => {
        rejectLogin = reject;
      }),
  );
  const googleCancel = vi.fn(async () => rejectLogin({ code: "account_cancelled" }));
  const onCancelLogin = vi.fn();
  const client = account({
    providers: vi.fn().mockResolvedValue({ email: true, phone: false, google: true }),
    googleLogin,
    googleCancel,
  });
  render(<AccountPage client={client} onCancelLogin={onCancelLogin} />);
  await agreeToPrivacyPolicy();
  fireEvent.click(await screen.findByRole("button", { name: "使用 Google 登录" }));
  const cancel = await screen.findByRole("button", { name: "取消 Google 登录" });
  expect(
    (screen.getByRole("button", { name: "正在等待浏览器完成 Google 登录…" }) as HTMLButtonElement)
      .disabled,
  ).toBe(true);
  expect((screen.getByRole("button", { name: "取消" }) as HTMLButtonElement).disabled).toBe(false);
  fireEvent.click(cancel);
  expect(googleCancel).toHaveBeenCalledTimes(1);
  await waitFor(() =>
    expect(
      (screen.getByRole("button", { name: "使用 Google 登录" }) as HTMLButtonElement).disabled,
    ).toBe(false),
  );
  expect(screen.queryByRole("button", { name: "取消 Google 登录" })).toBeNull();
  expect(screen.queryByRole("alert")).toBeNull();

  fireEvent.click(screen.getByRole("button", { name: "使用 Google 登录" }));
  await screen.findByRole("button", { name: "取消 Google 登录" });
  fireEvent.click(screen.getByRole("button", { name: "取消" }));
  expect(googleCancel).toHaveBeenCalledTimes(2);
  expect(onCancelLogin).toHaveBeenCalledTimes(1);
});

test("mobile profile card opens a back-stack page with account actions", async () => {
  window.history.replaceState({ msimeSettings: true, page: "account" }, "");
  const client = account({ status: vi.fn().mockResolvedValue({ user }) });
  render(<AccountPage client={client} platform="android" />);
  fireEvent.click(await screen.findByRole("button", { name: "编辑个人资料" }));
  expect(await screen.findByRole("heading", { name: "编辑资料" })).not.toBeNull();
  expect(screen.getByRole("button", { name: "退出登录" })).not.toBeNull();
  fireEvent.click(screen.getByRole("button", { name: "‹ 返回" }));
  await waitFor(() => expect(screen.getByRole("button", { name: "编辑个人资料" })).not.toBeNull());
});
test("account deletion requires its destructive confirmation", async () => {
  const client = account({ status: vi.fn().mockResolvedValue({ user }) });
  render(<AccountPage client={client} />);
  await screen.findByRole("button", { name: "编辑个人资料" });
  fireEvent.click(screen.getByRole("button", { name: "注销账号" }));
  expect(client.deleteAccount).not.toHaveBeenCalled();
  fireEvent.click(screen.getByRole("button", { name: "确认注销账号" }));
  await waitFor(() => expect(client.deleteAccount).toHaveBeenCalledTimes(1));
});

test("account errors are stable and never expose backend text", async () => {
  const client = account({
    providers: vi
      .fn()
      .mockRejectedValue({ code: "account_rate_limited", message: "private backend detail" }),
  });
  render(<AccountPage client={client} />);
  expect((await screen.findByRole("alert")).textContent).toBe("操作过于频繁，请稍后再试。");
  expect(screen.queryByText(/private backend detail/)).toBeNull();
});

test("account cancellation does not show a stale error alert", async () => {
  const client = account({
    status: vi.fn().mockRejectedValue({ code: "account_cancelled" }),
  });
  render(<AccountPage client={client} />);
  expect(await screen.findByRole("heading", { name: "欢迎来到水杉" })).not.toBeNull();
  expect(screen.queryByRole("alert")).toBeNull();
});

test("an aborted profile request leaves the account page quiet", async () => {
  const client = account({
    status: vi.fn().mockResolvedValue({ user }),
    profile: vi
      .fn()
      .mockRejectedValue(new DOMException("The user aborted a request.", "AbortError")),
  });
  render(<AccountPage client={client} />);
  expect(await screen.findByRole("heading", { name: "账号" })).not.toBeNull();
  expect(screen.queryByRole("alert")).toBeNull();
});

test("settings sync cancellation does not become a visible account error", async () => {
  const cancelled = vi.fn().mockRejectedValue({ code: "account_cancelled" });
  const client = account({
    status: vi.fn().mockResolvedValue({ user }),
    settingsSync: {
      schema: cancelled,
      load: cancelled,
      upload: vi.fn(),
      apply: vi.fn(),
    },
  });
  render(<AccountPage client={client} />);
  expect(await screen.findByRole("heading", { name: "设置同步" })).not.toBeNull();
  await waitFor(() => expect(screen.queryByText("操作已取消，请重试。")).toBeNull());
  expect(screen.queryByRole("alert")).toBeNull();
});

test("ignores a same-tick duplicate cloud settings refresh", async () => {
  const schema = {
    fields: { "input.schema": { type: "string" } },
    maximumBytes: 65536,
    updateMode: "replace" as const,
    revisionRequired: true,
  };
  const load = vi.fn().mockResolvedValue({ revision: 7, settings: { "input.schema": "quanpin" } });
  const client = account({
    status: vi.fn().mockResolvedValue({ user }),
    settingsSync: {
      schema: vi.fn().mockResolvedValue(schema),
      load,
      upload: vi.fn(),
      apply: vi.fn(),
    },
  });
  render(<AccountPage client={client} />);
  expect(await screen.findByText("云端版本：7")).not.toBeNull();
  const refresh = screen.getByRole("button", { name: "刷新云端设置" });

  act(() => {
    fireEvent.click(refresh);
    fireEvent.click(refresh);
  });
  expect(load).toHaveBeenCalledTimes(2);
  await waitFor(() => expect(load).toHaveBeenCalledTimes(2));
});

test("logged-in accounts can open their published skin list", async () => {
  const openPublishedSkins = vi.fn();
  const client = account({ status: vi.fn().mockResolvedValue({ user }) });
  render(<AccountPage client={client} onOpenPublishedSkins={openPublishedSkins} />);
  fireEvent.click(await screen.findByRole("button", { name: "我发布的皮肤" }));
  expect(openPublishedSkins).toHaveBeenCalledTimes(1);
});

test("logged-in accounts expose local designs and every community collection", async () => {
  const openLocalDesigns = vi.fn();
  const openCommunity = vi.fn();
  const client = account({ status: vi.fn().mockResolvedValue({ user }) });
  render(
    <AccountPage
      client={client}
      onOpenLocalDesigns={openLocalDesigns}
      onOpenCommunity={openCommunity}
    />,
  );
  fireEvent.click(await screen.findByRole("button", { name: "打开设计器" }));
  fireEvent.click(screen.getByRole("button", { name: "我发布的皮肤" }));
  fireEvent.click(screen.getByRole("button", { name: "我发布的词库" }));
  fireEvent.click(screen.getByRole("button", { name: "我发布的回复模板" }));
  fireEvent.click(screen.getByRole("button", { name: "收藏的词库" }));
  fireEvent.click(screen.getByRole("button", { name: "收藏的回复模板" }));
  expect(openLocalDesigns).toHaveBeenCalledTimes(1);
  expect(openCommunity.mock.calls).toEqual([
    ["published-skins"],
    ["published-dictionary"],
    ["published-reply"],
    ["saved-dictionary"],
    ["saved-reply"],
  ]);
});

// 回复模板是高情商回复的提示词：不提供 AI 生成类功能的宿主（鸿蒙版拿到资质之前）「我的内容」里不列这两行。
test("a host without AI generation lists no reply template collections", async () => {
  const openCommunity = vi.fn();
  const client = account({ status: vi.fn().mockResolvedValue({ user }) });
  render(
    <AccountPage client={client} onOpenCommunity={openCommunity} communityHasReplies={false} />,
  );
  fireEvent.click(await screen.findByRole("button", { name: "我发布的词库" }));
  fireEvent.click(screen.getByRole("button", { name: "收藏的词库" }));
  expect(screen.queryByRole("button", { name: "我发布的回复模板" })).toBeNull();
  expect(screen.queryByRole("button", { name: "收藏的回复模板" })).toBeNull();
  expect(openCommunity.mock.calls).toEqual([["published-dictionary"], ["saved-dictionary"]]);
});

test("a community page without the skin gallery offers only its dictionary and reply collections", async () => {
  const openCommunity = vi.fn();
  const client = account({ status: vi.fn().mockResolvedValue({ user }) });
  // Windows：社区页只有词包与回复模板，「我发布的皮肤」不能经社区页打开。
  render(<AccountPage client={client} onOpenCommunity={openCommunity} communityHasSkins={false} />);
  fireEvent.click(await screen.findByRole("button", { name: "我发布的词库" }));
  fireEvent.click(screen.getByRole("button", { name: "收藏的回复模板" }));
  expect(screen.queryByRole("button", { name: "我发布的皮肤" })).toBeNull();
  expect(openCommunity.mock.calls).toEqual([["published-dictionary"], ["saved-reply"]]);
});

test("a logged-in desktop account opens the cloud clipboard, and leaves the cloud dictionary to the 词库 page", async () => {
  const openCloudDictionary = vi.fn();
  const openCloudClipboard = vi.fn();
  const client = account({ status: vi.fn().mockResolvedValue({ user }) });
  render(
    <AccountPage
      client={client}
      onOpenCloudDictionary={openCloudDictionary}
      onOpenCloudClipboard={openCloudClipboard}
    />,
  );
  fireEvent.click(await screen.findByRole("button", { name: "云剪贴板" }));
  expect(openCloudClipboard).toHaveBeenCalledTimes(1);
  // 桌面的云词库入口只在「词库」页（不登录也看得到），账号页不再列出第二个。
  expect(screen.queryByRole("button", { name: "云词库" })).toBeNull();
  expect(openCloudDictionary).not.toHaveBeenCalled();

  cleanup();
  // macOS 不在设置里打开云剪贴板：「云端」组因此整组不出现。
  render(<AccountPage client={client} onOpenCloudDictionary={openCloudDictionary} />);
  await screen.findByRole("button", { name: "编辑个人资料" });
  expect(screen.queryByRole("region", { name: "云端" })).toBeNull();
  expect(screen.queryByText("云端")).toBeNull();
});

test("the signed-out page offers the recovery actions only when something went wrong", async () => {
  render(<AccountPage client={account()} />);
  await screen.findByRole("button", { name: "邮箱登录" });
  expect(screen.queryByRole("button", { name: "刷新登录方式" })).toBeNull();
  expect(screen.queryByRole("button", { name: "清除失效登录状态" })).toBeNull();

  cleanup();
  // 登录方式没读到：只在进入本页时读一次，所以要给重试。
  const providers = vi
    .fn()
    .mockRejectedValueOnce({ code: "account_network" })
    .mockResolvedValue({ email: true, phone: false });
  render(<AccountPage client={account({ providers })} />);
  fireEvent.click(await screen.findByRole("button", { name: "刷新登录方式" }));
  await screen.findByRole("button", { name: "邮箱登录" });
  expect(screen.queryByRole("button", { name: "刷新登录方式" })).toBeNull();
  expect(screen.queryByRole("button", { name: "清除失效登录状态" })).toBeNull();

  cleanup();
  // 读不出本机保存的登录状态：给「清除失效登录状态」，清掉以后它就不再出现。
  const clearExpired = vi.fn().mockResolvedValue(undefined);
  render(
    <AccountPage
      client={account({
        status: vi.fn().mockRejectedValue({ code: "account_storage" }),
        clearExpired,
      })}
    />,
  );
  fireEvent.click(await screen.findByRole("button", { name: "清除失效登录状态" }));
  await waitFor(() => expect(clearExpired).toHaveBeenCalledOnce());
  await waitFor(() =>
    expect(screen.queryByRole("button", { name: "清除失效登录状态" })).toBeNull(),
  );
});

test.each(["account_network", "account_unavailable"])(
  "登录方式请求失败时不误报服务端未配置登录方式：%s",
  async (code) => {
    const providers = vi
      .fn()
      .mockRejectedValueOnce({ code })
      .mockResolvedValue({ email: true, phone: false });
    render(<AccountPage client={account({ providers })} />);
    expect(await screen.findByText("登录方式加载失败，请重试。")).not.toBeNull();
    expect(screen.queryByText("当前没有可用的验证码登录方式，请稍后重试。")).toBeNull();
    expect(screen.getByRole("alert")).not.toBeNull();
    fireEvent.click(screen.getByRole("button", { name: "刷新登录方式" }));
    await screen.findByRole("button", { name: "邮箱登录" });
    expect(screen.queryByText("登录方式加载失败，请重试。")).toBeNull();
    expect(screen.queryByRole("alert")).toBeNull();
  },
);

test("重试成功但服务端没有启用登录方式时才显示空状态", async () => {
  const providers = vi
    .fn()
    .mockRejectedValueOnce({ code: "account_unavailable" })
    .mockResolvedValue({ email: false, phone: false });
  render(<AccountPage client={account({ providers })} />);
  await screen.findByText("登录方式加载失败，请重试。");
  fireEvent.click(screen.getByRole("button", { name: "刷新登录方式" }));
  expect(await screen.findByText("当前没有可用的验证码登录方式，请稍后重试。")).not.toBeNull();
  expect(screen.queryByText("登录方式加载失败，请重试。")).toBeNull();
  expect(screen.queryByRole("alert")).toBeNull();
});

test("空列表刷新失败后不沿用之前的空状态结论", async () => {
  const pending = deferred<{ email: boolean; phone: boolean }>();
  const providers = vi
    .fn()
    .mockResolvedValueOnce({ email: false, phone: false })
    .mockReturnValueOnce(pending.promise);
  render(<AccountPage client={account({ providers })} />);
  await screen.findByText("当前没有可用的验证码登录方式，请稍后重试。");
  fireEvent.click(screen.getByRole("button", { name: "刷新登录方式" }));
  expect(await screen.findByText("正在加载登录方式…")).not.toBeNull();
  expect(screen.queryByText("当前没有可用的验证码登录方式，请稍后重试。")).toBeNull();
  pending.reject({ code: "account_unavailable" });
  expect(await screen.findByText("登录方式加载失败，请重试。")).not.toBeNull();
  expect(screen.queryByText("当前没有可用的验证码登录方式，请稍后重试。")).toBeNull();
  expect(screen.getByRole("button", { name: "刷新登录方式" }).hasAttribute("disabled")).toBe(false);
});

test("切换客户端后登录方式请求失败不沿用旧列表", async () => {
  const view = render(<AccountPage client={account()} />);
  await screen.findByRole("button", { name: "邮箱登录" });
  view.rerender(
    <AccountPage
      client={account({ providers: vi.fn().mockRejectedValue({ code: "account_unavailable" }) })}
    />,
  );
  expect(await screen.findByText("登录方式加载失败，请重试。")).not.toBeNull();
  expect(screen.queryByRole("button", { name: "邮箱登录" })).toBeNull();
  expect(screen.queryByRole("button", { name: "手机号登录" })).toBeNull();
});

test("a successful sign-in after an unreadable session drops the stale clear action", async () => {
  // 进页面时读不出登录状态，随后登录成功：登录状态显然可读，退出登录后不应再给「清除失效登录状态」。
  const client = account({
    status: vi.fn().mockRejectedValue({ code: "account_storage" }),
    providers: vi.fn().mockResolvedValue({ email: true, phone: false }),
  });
  render(<AccountPage client={client} />);
  expect(await screen.findByRole("button", { name: "清除失效登录状态" })).toBeTruthy();
  await agreeToPrivacyPolicy();
  fireEvent.click(screen.getByRole("button", { name: "邮箱登录" }));
  fireEvent.change(screen.getByRole("textbox", { name: "邮箱地址" }), {
    target: { value: "fixture@example.test" },
  });
  fireEvent.click(screen.getByRole("button", { name: "获取验证码" }));
  fireEvent.change(await screen.findByRole("textbox", { name: "6 位验证码" }), {
    target: { value: "123456" },
  });
  fireEvent.click(screen.getByRole("button", { name: "登录" }));
  await screen.findByRole("button", { name: "编辑个人资料" });
  fireEvent.click(screen.getByRole("button", { name: "退出登录" }));
  await waitFor(() => expect(client.logout).toHaveBeenCalledWith(false));
  await screen.findByRole("button", { name: "邮箱登录" });
  expect(screen.queryByRole("button", { name: "清除失效登录状态" })).toBeNull();
});

test("the desktop sign-in copy promises settings sync only where the host syncs settings", async () => {
  render(<AccountPage client={account()} />);
  expect(
    await screen.findByText("登录后在设备之间同步词库，还可以发布你的候选窗口皮肤"),
  ).toBeTruthy();
});

test("mobile accounts expose about and desktop download actions while signed out", async () => {
  const openAbout = vi.fn();
  const openDesktopDownload = vi.fn();
  render(
    <AccountPage
      client={account()}
      onOpenAbout={openAbout}
      onOpenDesktopDownload={openDesktopDownload}
    />,
  );
  fireEvent.click(await screen.findByRole("button", { name: /^(关于|关于水杉)$/ }));
  fireEvent.click(screen.getByRole("button", { name: "电脑版下载" }));
  expect(openAbout).toHaveBeenCalledTimes(1);
  expect(openDesktopDownload).toHaveBeenCalledTimes(1);
});

test("mobile accounts can replay the onboarding flow without account state", async () => {
  const replayOnboarding = vi.fn();
  render(<AccountPage client={account()} onReplayOnboarding={replayOnboarding} />);
  fireEvent.click(await screen.findByRole("button", { name: "重新查看新手引导" }));
  expect(replayOnboarding).toHaveBeenCalledTimes(1);
});

test("mobile settings return to My after replaying and skipping onboarding", async () => {
  window.history.replaceState({}, "");
  const client = {
    load: async () => preferences,
    save: vi.fn(),
    host: testHost({ platform: "harmony" }),
    home: {},
    account: account(),
  };
  function ReplayHarness() {
    const [replaying, setReplaying] = useState(false);
    if (replaying) {
      return (
        <WelcomeFlowPage
          actions={{
            platform: "harmony",
            prepareResources: vi.fn().mockResolvedValue(undefined),
            openSystemKeyboardSettings: vi.fn().mockResolvedValue(undefined),
            showInputMethodPicker: vi.fn().mockResolvedValue(undefined),
          }}
          onComplete={async () => setReplaying(false)}
          onSkip={async () => setReplaying(false)}
        />
      );
    }
    return <SettingsPage client={client} onReplayOnboarding={() => setReplaying(true)} />;
  }

  render(<ReplayHarness />);
  const mobileTabs = within(screen.getByRole("navigation", { name: "主要功能" }));
  fireEvent.click(mobileTabs.getByRole("button", { name: "我的" }));
  fireEvent.click(await screen.findByRole("button", { name: "新手引导" }));
  fireEvent.click(await screen.findByRole("button", { name: "跳过" }));

  expect(
    within(await screen.findByRole("navigation", { name: "主要功能" })).getByRole("button", {
      name: "我的",
      current: "page",
    }),
  ).not.toBeNull();
});

test("mobile accounts group published and saved community resources", async () => {
  const openCommunity = vi.fn();
  const client = account({ status: vi.fn().mockResolvedValue({ user }) });
  render(<AccountPage client={client} platform="ios" onOpenCommunity={openCommunity} />);
  const content = within(await screen.findByRole("region", { name: "我的内容" }));
  fireEvent.click(content.getByRole("button", { name: "我发布的皮肤" }));
  fireEvent.click(content.getByRole("button", { name: "我发布的词库" }));
  fireEvent.click(content.getByRole("button", { name: "我发布的回复模板" }));
  fireEvent.click(content.getByRole("button", { name: "收藏的词库" }));
  fireEvent.click(content.getByRole("button", { name: "收藏的回复模板" }));
  expect(openCommunity.mock.calls).toEqual([
    ["published-skins"],
    ["published-dictionary"],
    ["published-reply"],
    ["saved-dictionary"],
    ["saved-reply"],
  ]);
});

test("mobile 我的 follows the design's groups: tools, content, then the walkthrough, help and about", async () => {
  const calls: string[] = [];
  const record = (name: string) => () => void calls.push(name);
  const client = account({ status: vi.fn().mockResolvedValue({ user }) });
  render(
    <AccountPage
      client={client}
      mobile
      onOpenCloudClipboard={record("clipboard")}
      onOpenCloudDictionary={record("dictionary")}
      onOpenDesktopDownload={record("download")}
      onOpenLocalDesigns={record("designs")}
      onReplayOnboarding={record("onboarding")}
      onOpenFeedback={record("feedback")}
      onOpenAbout={record("about")}
    />,
  );
  const tools = within(await screen.findByRole("region", { name: "工具" }));
  expect(tools.getAllByRole("button").map((button) => button.textContent)).toEqual([
    "云剪贴板›",
    "云词库›",
    "其他平台下载›",
  ]);
  fireEvent.click(tools.getByRole("button", { name: "云剪贴板" }));
  fireEvent.click(tools.getByRole("button", { name: "云词库" }));
  fireEvent.click(tools.getByRole("button", { name: "其他平台下载" }));
  fireEvent.click(
    within(screen.getByRole("region", { name: "我的内容" })).getByRole("button", {
      name: "我的设计",
    }),
  );
  fireEvent.click(screen.getByRole("button", { name: "新手引导" }));
  fireEvent.click(screen.getByRole("button", { name: "帮助与反馈" }));
  fireEvent.click(screen.getByRole("button", { name: /^(关于|关于水杉)$/ }));
  expect(calls).toEqual([
    "clipboard",
    "dictionary",
    "download",
    "designs",
    "onboarding",
    "feedback",
    "about",
  ]);
  // The desktop sections this replaces are gone, not doubled.
  expect(screen.queryByRole("button", { name: "打开设计器" })).toBeNull();
  expect(screen.queryByRole("button", { name: "重新查看新手引导" })).toBeNull();
});

test.each(["android", "ios"] as const)(
  "%s 我的 keeps the cross-platform download entry",
  async (platform) => {
    const openDownload = vi.fn();
    render(
      <AccountPage client={account()} platform={platform} onOpenDesktopDownload={openDownload} />,
    );

    const tools = within(await screen.findByRole("region", { name: "工具" }));
    fireEvent.click(tools.getByRole("button", { name: "其他平台下载" }));
    expect(openDownload).toHaveBeenCalledOnce();
  },
);

test("a touch host without an account client still reaches help and about from 我的", () => {
  const openFeedback = vi.fn();
  const openAbout = vi.fn();
  render(<AccountPage platform="android" onOpenFeedback={openFeedback} onOpenAbout={openAbout} />);
  fireEvent.click(screen.getByRole("button", { name: "帮助与反馈" }));
  fireEvent.click(screen.getByRole("button", { name: /^(关于|关于水杉)$/ }));
  expect(openFeedback).toHaveBeenCalledOnce();
  expect(openAbout).toHaveBeenCalledOnce();
});

test("local designs remain available without an account", async () => {
  const openLocalDesigns = vi.fn();
  render(<AccountPage client={account()} onOpenLocalDesigns={openLocalDesigns} />);
  fireEvent.click(await screen.findByRole("button", { name: "打开设计器" }));
  expect(openLocalDesigns).toHaveBeenCalledTimes(1);
});

test("mobile app icon choices read system state and use an explicit selection", async () => {
  const set = vi.fn().mockResolvedValue({ supported: true, selected: "forest" });
  const client = account({
    appIcon: {
      info: vi.fn().mockResolvedValue({ supported: true, selected: "classic" }),
      set,
    },
  });
  render(<AccountPage client={client} />);
  expect(
    (await screen.findByRole("button", { name: "原版，经典黑白，简洁如初" })).getAttribute(
      "aria-pressed",
    ),
  ).toBe("true");
  fireEvent.click(screen.getByRole("button", { name: "杉林，杉叶青绿，沉静自然" }));
  await waitFor(() => expect(set).toHaveBeenCalledWith("forest"));
  expect(
    screen.getByRole("button", { name: "杉林，杉叶青绿，沉静自然" }).getAttribute("aria-pressed"),
  ).toBe("true");
});

test("app icon selection ignores a same-tick duplicate", async () => {
  const pending = deferred<{ supported: boolean; selected: string }>();
  const set = vi.fn().mockReturnValue(pending.promise);
  render(
    <AccountPage
      client={account({
        appIcon: {
          info: vi.fn().mockResolvedValue({ supported: true, selected: "classic" }),
          set,
        },
      })}
    />,
  );
  await screen.findByRole("button", { name: "原版，经典黑白，简洁如初" });
  const forest = screen.getByRole("button", { name: "杉林，杉叶青绿，沉静自然" });
  act(() => {
    fireEvent.click(forest);
    fireEvent.click(forest);
  });
  expect(set).toHaveBeenCalledOnce();
  pending.resolve({ supported: true, selected: "forest" });
  await waitFor(() => expect(forest.getAttribute("aria-pressed")).toBe("true"));
});

test("app icon errors are ignored only when the reread system state matches", async () => {
  const info = vi
    .fn()
    .mockResolvedValueOnce({ supported: true, selected: "classic" })
    .mockResolvedValueOnce({ supported: true, selected: "forest" });
  const applied = account({
    appIcon: { info, set: vi.fn().mockRejectedValue({ code: "app_icon" }) },
  });
  const result = render(<AccountPage client={applied} />);
  fireEvent.click(await screen.findByRole("button", { name: "杉林，杉叶青绿，沉静自然" }));
  await waitFor(() => expect(info).toHaveBeenCalledTimes(2));
  expect(screen.queryByRole("alert")).toBeNull();
  result.unmount();

  const unchangedInfo = vi
    .fn()
    .mockResolvedValueOnce({ supported: true, selected: "classic" })
    .mockResolvedValueOnce({ supported: true, selected: "classic" });
  render(
    <AccountPage
      client={account({
        appIcon: {
          info: unchangedInfo,
          set: vi.fn().mockRejectedValue({ code: "app_icon" }),
        },
      })}
    />,
  );
  fireEvent.click(await screen.findByRole("button", { name: "杉林，杉叶青绿，沉静自然" }));
  expect((await screen.findByRole("alert")).textContent).toContain("图标未能更换，请稍后重试。");
});

test("a stale app icon response cannot overwrite a replacement client", async () => {
  let resolveOld!: (value: { supported: boolean; selected: string }) => void;
  const oldInfo = vi.fn(
    () =>
      new Promise<{ supported: boolean; selected: string }>((resolve) => {
        resolveOld = resolve;
      }),
  );
  const nextInfo = vi.fn().mockResolvedValue({ supported: true, selected: "forest" });
  const view = render(
    <AccountPage client={account({ appIcon: { info: oldInfo, set: vi.fn() } })} />,
  );
  await waitFor(() => expect(oldInfo).toHaveBeenCalled());
  view.rerender(<AccountPage client={account({ appIcon: { info: nextInfo, set: vi.fn() } })} />);
  expect(
    (await screen.findByRole("button", { name: "杉林，杉叶青绿，沉静自然" })).getAttribute(
      "aria-pressed",
    ),
  ).toBe("true");
  resolveOld({ supported: true, selected: "classic" });
  await Promise.resolve();
  expect(
    screen.getByRole("button", { name: "杉林，杉叶青绿，沉静自然" }).getAttribute("aria-pressed"),
  ).toBe("true");
});

test("settings sync requires confirmation and preserves a remote conflict error", async () => {
  const upload = vi
    .fn()
    .mockResolvedValue({ revision: 8, settings: { "input.schema": "shuangpin" } });
  const apply = vi.fn().mockRejectedValue({ code: "account_conflict" });
  const client = account({
    status: vi.fn().mockResolvedValue({ user }),
    settingsSync: {
      schema: vi.fn().mockResolvedValue({
        fields: { "input.schema": { type: "string" } },
        maximumBytes: 65536,
        updateMode: "replace",
        revisionRequired: true,
      }),
      load: vi.fn().mockResolvedValue({ revision: 7, settings: { "input.schema": "quanpin" } }),
      upload,
      apply,
    },
  });
  render(<AccountPage client={client} />);
  expect(await screen.findByText("云端版本：7")).not.toBeNull();
  fireEvent.click(screen.getByRole("button", { name: "上传本机设置" }));
  expect(upload).not.toHaveBeenCalled();
  fireEvent.click(screen.getByRole("button", { name: "确认上传" }));
  await waitFor(() => expect(upload).toHaveBeenCalledTimes(1));

  fireEvent.click(screen.getByRole("button", { name: "下载并应用云端设置" }));
  fireEvent.click(screen.getByRole("button", { name: "确认应用" }));
  await waitFor(() =>
    expect(apply).toHaveBeenCalledWith("fixture-user-id", {
      revision: 8,
      settings: { "input.schema": "shuangpin" },
    }),
  );
  expect(await screen.findByText("云端设置已被其他设备更新，请刷新后重新确认。")).not.toBeNull();
});

test("鸿蒙二合一设置同步切换语言时保留确认、云端快照和原请求", async () => {
  const next = { revision: 8, settings: { "input.schema": "shuangpin" } };
  const settingsSync = {
    schema: vi.fn().mockResolvedValue({
      fields: { "input.schema": { type: "string" } },
      maximumBytes: 65536,
      updateMode: "merge",
      revisionRequired: true,
    }),
    load: vi.fn().mockResolvedValue({ revision: 7, settings: { "input.schema": "quanpin" } }),
    upload: vi.fn().mockResolvedValue(next),
    apply: vi.fn().mockResolvedValue(undefined),
  };
  const client = account({ status: vi.fn().mockResolvedValue({ user }), settingsSync });
  const view = (language: "en" | "zh-CN") => (
    <SettingsLanguageContext.Provider value={language}>
      <AccountPage client={client} platform="harmony" mobile={false} />
    </SettingsLanguageContext.Provider>
  );
  const { rerender } = render(view("en"));
  await screen.findByText("Cloud revision: 7");
  fireEvent.click(screen.getByRole("button", { name: "Upload this device’s settings" }));
  expect(settingsSync.upload).not.toHaveBeenCalled();

  rerender(view("zh-CN"));
  const upload = within(screen.getByRole("alertdialog", { name: "确认上传本机设置" }));
  fireEvent.click(upload.getByRole("button", { name: "确认上传" }));
  await screen.findByText("本机设置已上传。");
  expect(settingsSync.upload).toHaveBeenCalledExactlyOnceWith();

  rerender(view("en"));
  expect(screen.getByText("This device’s settings were uploaded.")).toBeTruthy();
  expect(screen.getByText("Cloud revision: 8")).toBeTruthy();
  expect(settingsSync.load).toHaveBeenCalledOnce();
  fireEvent.click(screen.getByRole("button", { name: "Download and apply cloud settings" }));
  const apply = within(
    screen.getByRole("alertdialog", { name: "Confirm applying cloud settings" }),
  );
  fireEvent.click(apply.getByRole("button", { name: "Confirm and apply" }));
  await screen.findByText("Cloud settings applied. Reopen the keyboard to apply all changes.");
  expect(settingsSync.apply).toHaveBeenCalledExactlyOnceWith(user.id, next);
});

test("settings sync shows the host's own message after applying cloud settings", async () => {
  const apply = vi.fn().mockResolvedValue(undefined);
  const client = account({
    status: vi.fn().mockResolvedValue({ user }),
    settingsSync: {
      appliedMessage: "已应用云端设置。",
      schema: vi.fn().mockResolvedValue({
        fields: { "input.schema": { type: "string" } },
        maximumBytes: 65536,
        updateMode: "replace",
        revisionRequired: true,
      }),
      load: vi.fn().mockResolvedValue({ revision: 7, settings: { "input.schema": "quanpin" } }),
      upload: vi.fn(),
      apply,
    },
  });
  render(<AccountPage client={client} />);
  expect(await screen.findByText("云端版本：7")).not.toBeNull();
  fireEvent.click(screen.getByRole("button", { name: "下载并应用云端设置" }));
  fireEvent.click(screen.getByRole("button", { name: "确认应用" }));
  await waitFor(() => expect(apply).toHaveBeenCalledTimes(1));
  expect(await screen.findByText("已应用云端设置。")).not.toBeNull();
  expect(screen.queryByText(/重新打开键盘/)).toBeNull();
});

test("ignores a second settings upload while the first is pending", async () => {
  let resolveUpload!: (value: { revision: number; settings: Record<string, string> }) => void;
  const upload = vi.fn(
    () =>
      new Promise<{ revision: number; settings: Record<string, string> }>((resolve) => {
        resolveUpload = resolve;
      }),
  );
  const client = account({
    status: vi.fn().mockResolvedValue({ user }),
    settingsSync: {
      schema: vi.fn().mockResolvedValue({
        fields: { "input.schema": { type: "string" } },
        maximumBytes: 65536,
        updateMode: "replace",
        revisionRequired: true,
      }),
      load: vi.fn().mockResolvedValue({ revision: 7, settings: { "input.schema": "quanpin" } }),
      upload,
      apply: vi.fn(),
    },
  });
  render(<AccountPage client={client} />);
  expect(await screen.findByText("云端版本：7")).not.toBeNull();
  fireEvent.click(await screen.findByRole("button", { name: "上传本机设置" }));
  const confirm = screen.getByRole("button", { name: "确认上传" });
  act(() => {
    fireEvent.click(confirm);
    fireEvent.click(confirm);
  });
  expect(upload).toHaveBeenCalledOnce();
  resolveUpload({ revision: 8, settings: { "input.schema": "quanpin" } });
  await waitFor(() => expect(upload).toHaveBeenCalledOnce());
});

const preferences: Snapshot = {
  format_version: 1,
  revision: 1,
  preferences: {
    scheme: "quanpin",
    shuangpin_profile: "xiaohe",
    candidate_page_size: 5,
    learning: true,
    chinese_punctuation: true,
  },
};

test("settings expose My only with a personal capability and omit preference actions there", async () => {
  const without = render(
    <SettingsPage client={{ load: async () => preferences, save: vi.fn() }} />,
  );
  await settingsFormReady();
  expect(screen.queryByRole("button", { name: /^(账号与同步|账号管理)$/ })).toBeNull();
  without.unmount();

  render(
    <SettingsPage
      client={{ load: async () => preferences, save: vi.fn(), account: account() }}
      initialPage="account"
    />,
  );
  expect(await screen.findByRole("heading", { name: /^(账号与同步|账号管理)$/ })).not.toBeNull();
  await screen.findByText("欢迎来到水杉");
  expect(screen.queryByRole("form", { name: "设置" })).toBeNull();
  expect(screen.queryByRole("button", { name: "重新读取" })).toBeNull();
});

test("iOS exposes My and alternate icons without a fake account client", async () => {
  const appIcon = {
    info: vi.fn().mockResolvedValue({ supported: true, selected: "sky" }),
    set: vi.fn(),
  };
  render(
    <SettingsPage
      client={{
        load: async () => preferences,
        save: vi.fn(),
        host: testHost({ platform: "ios" }),
        appIcon,
      }}
      initialPage="account"
    />,
  );
  expect(await screen.findByRole("heading", { name: "我的" })).not.toBeNull();
  expect(
    (await screen.findByRole("heading", { name: "App 图标" })).closest("section")?.textContent,
  ).toContain("iOS 会使用系统备用图标接口保存选择。");
  expect(
    screen.getByRole("button", { name: "晴空，清透蓝调，轻盈明亮" }).getAttribute("aria-pressed"),
  ).toBe("true");
  expect(screen.queryByText("欢迎来到水杉")).toBeNull();
});

test("macOS settings offer no setup guide to replay; the status notice covers the input source", async () => {
  const replay = vi.fn();
  render(
    <SettingsPage
      client={{
        load: async () => preferences,
        save: vi.fn(),
        account: account(),
        host: testHost({ platform: "macos" }),
        inputSourceStartup: {
          status: vi.fn().mockResolvedValue(null),
          openSettings: vi.fn().mockResolvedValue(undefined),
        },
      }}
      initialPage="account"
      onReplayOnboarding={replay}
    />,
  );
  await screen.findByText("欢迎来到水杉");
  expect(screen.queryByRole("button", { name: "重新查看新手引导" })).toBeNull();
});

const avatarImage = "data:image/png;base64,iVBORw0KGgo=";

test("a signed-in card shows the avatar the host fetched and the Google email", async () => {
  const signedIn: AccountUser = {
    ...user,
    email: "person@example.test",
    avatarUrl: "https://lh3.googleusercontent.com/a/card",
  };
  const avatar = vi.fn().mockResolvedValue(avatarImage);
  render(
    <AccountPage
      client={account({
        status: vi.fn().mockResolvedValue({ user: signedIn }),
        profile: vi.fn().mockResolvedValue({
          user: signedIn,
          providers: ["google"],
          providerNames: accountProviderNames,
        }),
        avatar,
      })}
    />,
  );
  const card = await screen.findByRole("button", { name: "编辑个人资料" });
  expect(within(card).getByText("person@example.test")).not.toBeNull();
  await waitFor(() => expect(card.querySelector("img")?.getAttribute("src")).toBe(avatarImage));
  // The dialog shows the same avatar without asking the host again.
  fireEvent.click(card);
  const dialog = screen.getByRole("dialog", { name: "编辑个人资料" });
  await waitFor(() => expect(dialog.querySelector("img")?.getAttribute("src")).toBe(avatarImage));
  expect(avatar).toHaveBeenCalledOnce();
  expect(within(dialog).getByText("person@example.test")).not.toBeNull();
});

test("without an avatar, or on a host that does not fetch one, the name's first character stands in", async () => {
  render(
    <AccountPage
      client={account({
        status: vi.fn().mockResolvedValue({
          user: { ...user, avatarUrl: "https://lh3.googleusercontent.com/a/no-loader" },
        }),
      })}
    />,
  );
  const card = await screen.findByRole("button", { name: "编辑个人资料" });
  expect(card.querySelector("img")).toBeNull();
  expect(within(card).getByText("水")).not.toBeNull();
  expect(within(card).getByText("水杉账号已登录")).not.toBeNull();
});

test("the edit dialog uploads and removes a custom avatar without losing the name being typed", async () => {
  const google = "https://lh3.googleusercontent.com/a/dialog";
  const uploaded = "https://media.msime.app/avatars/dialog.jpg";
  const signedIn: AccountUser = { ...user, avatarUrl: google };
  const withUpload: AccountProfile = {
    user: { ...signedIn, avatarUrl: uploaded, avatarUploaded: true },
    providers: ["google"],
    providerNames: accountProviderNames,
  };
  const avatar = vi.fn().mockImplementation(async () => avatarImage);
  const chooseAvatar = vi.fn().mockResolvedValue(withUpload);
  const removeAvatar = vi.fn().mockResolvedValue({
    user: signedIn,
    providers: ["google"],
    providerNames: accountProviderNames,
  });
  render(
    <AccountPage
      client={account({
        status: vi.fn().mockResolvedValue({ user: signedIn }),
        profile: vi.fn().mockResolvedValue({
          user: signedIn,
          providers: ["google"],
          providerNames: accountProviderNames,
        }),
        avatar,
        chooseAvatar,
        removeAvatar,
      })}
    />,
  );
  fireEvent.click(await screen.findByRole("button", { name: "编辑个人资料" }));
  const dialog = screen.getByRole("dialog", { name: "编辑个人资料" });
  // Only an uploaded avatar can be removed.
  expect(within(dialog).queryByRole("button", { name: "移除头像" })).toBeNull();
  fireEvent.change(within(dialog).getByLabelText("编辑社区昵称"), {
    target: { value: "正在输入的昵称" },
  });
  fireEvent.click(within(dialog).getByRole("button", { name: "更换头像" }));
  expect(await screen.findByText("头像已更新。")).not.toBeNull();
  expect(chooseAvatar).toHaveBeenCalledOnce();
  // The new URL asks the host for the new image.
  await waitFor(() => expect(avatar).toHaveBeenCalledTimes(2));
  expect((within(dialog).getByLabelText("编辑社区昵称") as HTMLInputElement).value).toBe(
    "正在输入的昵称",
  );
  fireEvent.click(within(dialog).getByRole("button", { name: "移除头像" }));
  expect(await screen.findByText("已移除头像。")).not.toBeNull();
  expect(removeAvatar).toHaveBeenCalledOnce();
  expect(within(dialog).queryByRole("button", { name: "移除头像" })).toBeNull();
});

test("closing the file dialog changes nothing, and a file the host refuses says what to pick", async () => {
  const chooseAvatar = vi
    .fn()
    .mockResolvedValueOnce(null)
    .mockRejectedValueOnce({ code: "account_invalid" });
  render(
    <AccountPage client={account({ status: vi.fn().mockResolvedValue({ user }), chooseAvatar })} />,
  );
  fireEvent.click(await screen.findByRole("button", { name: "编辑个人资料" }));
  const dialog = screen.getByRole("dialog", { name: "编辑个人资料" });
  fireEvent.click(within(dialog).getByRole("button", { name: "更换头像" }));
  await waitFor(() => expect(chooseAvatar).toHaveBeenCalledOnce());
  await waitFor(() =>
    expect(
      (within(dialog).getByRole("button", { name: "更换头像" }) as HTMLButtonElement).disabled,
    ).toBe(false),
  );
  expect(screen.queryByText("头像已更新。")).toBeNull();
  expect(screen.queryByRole("alert")).toBeNull();
  fireEvent.click(within(dialog).getByRole("button", { name: "更换头像" }));
  expect((await screen.findByRole("alert")).textContent).toBe(
    "请选择 1 MiB 以内的 PNG 或 JPEG 图片。",
  );
});

test("a host without avatar upload offers no avatar button", async () => {
  render(<AccountPage client={account({ status: vi.fn().mockResolvedValue({ user }) })} />);
  fireEvent.click(await screen.findByRole("button", { name: "编辑个人资料" }));
  const dialog = screen.getByRole("dialog", { name: "编辑个人资料" });
  expect(within(dialog).queryByRole("button", { name: "更换头像" })).toBeNull();
  expect(within(dialog).queryByText(/点头像可更换/)).toBeNull();
});

// ---- HarmonyOS 手机上的 我的 ----

const appThemeCatalog: AppThemeCatalogEntry[] = [
  { id: "siji", title: "水杉四季", season: null, seasonal: true },
  { id: "chunya", title: "春芽", season: "spring", seasonal: false },
  { id: "xiayin", title: "夏荫", season: "summer", seasonal: false },
  { id: "qiushan", title: "秋杉", season: "autumn", seasonal: false },
  { id: "dongxue", title: "冬雪", season: "winter", seasonal: false },
];

function appThemeClient(initial: AppThemeId = "siji") {
  let saved = initial;
  const listeners = new Set<() => void>();
  const client = {
    load: () => saved,
    save: vi.fn((id: AppThemeId) => {
      saved = id;
      for (const listener of listeners) listener();
      return true;
    }),
    resolve: () => ({
      id: saved,
      season: "autumn" as const,
      accent: "#B07800",
      accent_soft: "#B0780038",
      on_accent: "#1A1200",
      background: "#FAF5E8",
      card: "#FFFDF6",
      hair: "#0000000F",
      candidate_accent: "#905A00",
    }),
    catalog: () => appThemeCatalog,
    subscribe: (listener: () => void) => {
      listeners.add(listener);
      return () => void listeners.delete(listener);
    },
  } satisfies AppThemeClient;
  return client;
}

function harmonyMe(props: Partial<Parameters<typeof AccountPage>[0]> = {}) {
  return render(
    <ToastProvider>
      <AccountPage platform="harmony" mobile {...props} />
    </ToastProvider>,
  );
}

test("Harmony 我的 shows a signed-out card that opens the code sign-in sheet", async () => {
  const client = account({ providers: vi.fn().mockResolvedValue({ email: true, phone: false }) });
  const onOpenUrl = vi.fn();
  harmonyMe({ client, onOpenUrl });

  const card = await screen.findByRole("button", { name: "未登录，点按登录" });
  expect(card.textContent).toContain("未登录");
  expect(card.textContent).toContain("登录后同步词库、皮肤和设置");
  // 登录现在放在弹窗里，不再内嵌在页面上。
  expect(screen.queryByRole("button", { name: "使用邮箱登录" })).toBeNull();
  expect(screen.queryByText("欢迎来到水杉")).toBeNull();

  fireEvent.click(card);
  const sheet = within(await screen.findByRole("dialog", { name: "登录水杉" }));
  expect(sheet.getByText("在手机、平板和电脑之间同步词库、皮肤和云剪贴板")).not.toBeNull();
  expect(sheet.queryByRole("button", { name: "使用手机号登录" })).toBeNull();
  expect(sheet.queryByRole("button", { name: /Apple|Google/ })).toBeNull();
  fireEvent.click(sheet.getByRole("button", { name: "《隐私政策》" }));
  expect(onOpenUrl).toHaveBeenCalledWith("https://msime.app/privacy/");
  await agreeToPrivacyPolicy(sheet);

  fireEvent.click(sheet.getByRole("button", { name: "使用邮箱登录" }));
  const send = sheet.getByRole("button", { name: "发送验证码" }) as HTMLButtonElement;
  expect(send.disabled).toBe(true);
  fireEvent.change(sheet.getByRole("textbox", { name: "邮箱地址" }), {
    target: { value: " fixture@example.test " },
  });
  fireEvent.click(send);
  await waitFor(() =>
    expect(client.requestCode).toHaveBeenCalledWith("email", "fixture@example.test"),
  );
  fireEvent.change(await sheet.findByRole("textbox", { name: "6 位验证码" }), {
    target: { value: "123456" },
  });
  fireEvent.click(sheet.getByRole("button", { name: "登录" }));
  await waitFor(() => expect(client.login).toHaveBeenCalledWith("fixture-challenge", "123456"));

  await waitFor(() => expect(screen.queryByRole("dialog", { name: "登录水杉" })).toBeNull());
  expect(await screen.findByText("已登录")).not.toBeNull();
  const signedIn = await screen.findByRole("button", { name: "编辑个人资料" });
  expect(signedIn.textContent).toContain("水杉测试用户");
  expect(signedIn.textContent).toContain("水杉账号已登录");
  await waitFor(() => expect(client.profile).toHaveBeenCalled());
});

test.each(
  ["登录水杉", "昵称"].flatMap((title) =>
    [
      { name: "组词期间", event: { isComposing: true } },
      { name: "组词结束兼容事件", event: { isComposing: false, keyCode: 229 } },
    ].map((event) => ({ title, ...event })),
  ),
)("账号 $title 面板保留$name 的 Escape", async ({ title, event }) => {
  const client = account({
    status: vi.fn().mockResolvedValue({ user: title === "昵称" ? user : null }),
  });
  harmonyMe({ client });
  if (title === "昵称") {
    fireEvent.click(await screen.findByRole("button", { name: "编辑个人资料" }));
    fireEvent.click(await screen.findByRole("button", { name: "昵称，水杉测试用户" }));
  } else {
    fireEvent.click(await screen.findByRole("button", { name: "未登录，点按登录" }));
    fireEvent.click(await screen.findByRole("button", { name: "使用邮箱登录" }));
  }
  const dialog = screen.getByRole("dialog", { name: title });
  const field = within(dialog).getByRole("textbox", {
    name: title === "昵称" ? "编辑社区昵称" : "邮箱地址",
  }) as HTMLInputElement;
  const draft = title === "昵称" ? "合成昵称" : "fixture@example.test";
  fireEvent.change(field, { target: { value: draft } });

  expect(fireEvent.keyDown(field, { key: "Escape", ...event })).toBe(true);
  expect(screen.getByRole("dialog", { name: title })).toBe(dialog);
  expect(field.value).toBe(draft);
  expect(client.rename).not.toHaveBeenCalled();
  expect(client.login).not.toHaveBeenCalled();

  fireEvent.keyDown(field, { key: "Escape", keyCode: 27 });
  await waitFor(() => expect(screen.queryByRole("dialog", { name: title })).toBeNull());
});

test("the Harmony sheet offers Google only when the host can run it", async () => {
  harmonyMe({
    client: account({
      providers: vi.fn().mockResolvedValue({ email: true, phone: false, google: true }),
    }),
  });
  fireEvent.click(await screen.findByRole("button", { name: "未登录，点按登录" }));
  const sheet = within(await screen.findByRole("dialog", { name: "登录水杉" }));
  expect(sheet.getByRole("button", { name: "使用邮箱登录" })).not.toBeNull();
  expect(sheet.queryByRole("button", { name: "使用 Google 登录" })).toBeNull();
});

test("the Harmony sheet signs in with Google through the host and closes", async () => {
  const pending = deferred<{ user?: typeof user | null }>();
  const googleLogin = vi.fn(() => pending.promise);
  const client = account({
    providers: vi.fn().mockResolvedValue({ email: true, phone: false, google: true }),
    googleLogin,
    googleCancel: vi.fn().mockResolvedValue(undefined),
  });
  harmonyMe({ client });
  fireEvent.click(await screen.findByRole("button", { name: "未登录，点按登录" }));
  const sheet = within(await screen.findByRole("dialog", { name: "登录水杉" }));
  await agreeToPrivacyPolicy(sheet);

  fireEvent.click(sheet.getByRole("button", { name: "使用 Google 登录" }));
  expect(googleLogin).toHaveBeenCalledOnce();
  expect(
    await sheet.findByRole("button", { name: "正在等待浏览器完成 Google 登录…" }),
  ).not.toBeNull();
  expect(sheet.getByRole("button", { name: "取消 Google 登录" })).not.toBeNull();

  await act(async () => pending.resolve({ user }));
  await waitFor(() => expect(screen.queryByRole("dialog", { name: "登录水杉" })).toBeNull());
  expect(await screen.findByText("已登录")).not.toBeNull();
  expect(client.googleCancel).not.toHaveBeenCalled();
});

test("cancelling or closing the Harmony sheet ends a Google sign-in that is waiting", async () => {
  const pending = deferred<{ user?: typeof user | null }>();
  const googleCancel = vi.fn(async () => {
    pending.resolve({ user: null });
  });
  const client = account({
    providers: vi.fn().mockResolvedValue({ email: true, phone: false, google: true }),
    googleLogin: vi.fn(() => pending.promise),
    googleCancel,
  });
  harmonyMe({ client });
  fireEvent.click(await screen.findByRole("button", { name: "未登录，点按登录" }));
  const sheet = within(await screen.findByRole("dialog", { name: "登录水杉" }));
  await agreeToPrivacyPolicy(sheet);
  fireEvent.click(sheet.getByRole("button", { name: "使用 Google 登录" }));
  fireEvent.click(await sheet.findByRole("button", { name: "取消 Google 登录" }));
  expect(googleCancel).toHaveBeenCalledOnce();
  expect(await sheet.findByRole("button", { name: "使用 Google 登录" })).not.toBeNull();
  expect(sheet.queryByRole("button", { name: "取消 Google 登录" })).toBeNull();

  // 等浏览器时关面板，也会结束本机监听。
  const second = deferred<{ user?: typeof user | null }>();
  vi.mocked(client.googleLogin!).mockImplementation(() => second.promise);
  googleCancel.mockImplementation(async () => second.resolve({ user: null }));
  fireEvent.click(sheet.getByRole("button", { name: "使用 Google 登录" }));
  await sheet.findByRole("button", { name: "取消 Google 登录" });
  fireEvent.click(sheet.getByRole("button", { name: "关闭" }));
  expect(googleCancel).toHaveBeenCalledTimes(2);
});

test("Harmony 我的 groups its rows with real values and destinations", async () => {
  const calls: string[] = [];
  const record = (name: string) => () => void calls.push(name);
  const onOpenPage = vi.fn();
  const onOpenUrl = vi.fn();
  const mailUser = { ...user, email: "fixture@example.test" };
  const client = account({
    status: vi.fn().mockResolvedValue({ user: mailUser }),
    profile: vi.fn().mockResolvedValue({
      user: mailUser,
      providers: ["email"],
      providerNames: accountProviderNames,
    }),
  });
  harmonyMe({
    client,
    onOpenPage,
    onOpenUrl,
    appTheme: appThemeClient(),
    appVersion: "1.2.3",
    onOpenCloudDictionary: record("dictionary"),
    onOpenCloudClipboard: record("clipboard"),
    onOpenLocalDesigns: record("designs"),
    onOpenCommunity: record("community"),
    onOpenPublishedSkins: record("published-skins"),
    onOpenFeedback: record("feedback"),
    onOpenAbout: record("about"),
    onReplayOnboarding: record("onboarding"),
  });

  const card = await screen.findByRole("button", { name: "编辑个人资料" });
  expect(card.textContent).toContain("fixture@example.test");

  // 本地内容留在设置页，发布与收藏留在社区；宿主仍传入这些能力时也不重复列入口。
  expect(screen.queryByRole("region", { name: "我的内容" })).toBeNull();
  for (const title of [
    "我的皮肤",
    "我的词库",
    "云词库",
    "云剪贴板",
    "我的设计",
    "我发布的皮肤",
    "我发布的词库",
    "我发布的回复模板",
    "收藏的词库",
    "收藏的回复模板",
  ]) {
    expect(screen.queryByRole("button", { name: title })).toBeNull();
  }

  expect(screen.queryByRole("region", { name: "社区作品" })).toBeNull();

  const general = within(screen.getByRole("region", { name: "通用" }));
  expect(general.getByRole("button", { name: "应用主题" }).textContent).toContain("四季 · 秋杉");
  const privacy = general.getByRole("button", { name: "隐私" });
  expect(privacy.textContent).toContain("本地优先");
  // 打开应用里的「隐私」页，不直接跳去浏览器看隐私政策网页。
  fireEvent.click(privacy);
  expect(onOpenPage).toHaveBeenLastCalledWith("privacy");
  expect(onOpenUrl).not.toHaveBeenCalledWith("https://msime.app/privacy/");

  expect(screen.queryByRole("button", { name: "其他平台下载" })).toBeNull();
  expect(screen.getByRole("button", { name: /^(关于|关于水杉)$/ }).textContent).toContain("1.2.3");
  fireEvent.click(screen.getByRole("button", { name: "帮助与反馈" }));
  fireEvent.click(screen.getByRole("button", { name: /^(关于|关于水杉)$/ }));
  fireEvent.click(screen.getByRole("button", { name: "新手引导" }));
  expect(calls).toEqual(["feedback", "about", "onboarding"]);

  // 旧的区块都没了：没有工具分组，没有内嵌的同步卡片，也没有数据区块标题。
  expect(screen.queryByRole("region", { name: "工具" })).toBeNull();
  expect(screen.queryByRole("heading", { name: "本地数据与云端作品" })).toBeNull();
  // 底部那段「保存在本机、不会自动上传」的说明也删了：Android 会自动同步，鸿蒙和 iOS 也要改成自动同步，这句话不成立。
  expect(screen.queryByText(/皮肤设计和打字统计保存在本机/)).toBeNull();
});

test("Harmony 应用主题 saves the theme chosen in its action sheet", async () => {
  const appTheme = appThemeClient();
  harmonyMe({ client: account(), appTheme });

  const row = await screen.findByRole("button", { name: "应用主题" });
  fireEvent.click(row);
  const sheet = within(screen.getByRole("dialog", { name: "应用主题" }));
  expect(sheet.getByText("四季会随季节自动更换配色")).not.toBeNull();
  expect(sheet.getAllByRole("button").map((button) => button.textContent?.trim())).toEqual([
    "水杉四季（自动）",
    "春芽",
    "夏荫",
    "秋杉",
    "冬雪",
    "取消",
  ]);
  expect(sheet.getByRole("button", { name: "水杉四季（自动）" }).getAttribute("aria-current")).toBe(
    "true",
  );
  fireEvent.click(sheet.getByRole("button", { name: "冬雪" }));

  expect(appTheme.save).toHaveBeenCalledWith("dongxue");
  expect(screen.queryByRole("dialog", { name: "应用主题" })).toBeNull();
  expect(await screen.findByText("已切换为「冬雪」")).not.toBeNull();
  expect(screen.getByRole("button", { name: "应用主题" }).textContent).toContain("冬雪");
});

test("Harmony 我的 does not expose the cross-platform download entry", async () => {
  const onOpenUrl = vi.fn();
  harmonyMe({
    client: account(),
    onOpenUrl,
  });

  expect(await screen.findByRole("button", { name: "未登录，点按登录" })).not.toBeNull();
  expect(screen.queryByRole("button", { name: "其他平台下载" })).toBeNull();
  expect(screen.queryByRole("heading", { name: "其他平台下载" })).toBeNull();
  expect(onOpenUrl).not.toHaveBeenCalled();
});

test("Harmony 个人资料 lists the account, copies its ID, renames in a sheet and signs out", async () => {
  window.history.replaceState({ msimeSettings: true, page: "account" }, "");
  const writeText = vi.fn().mockResolvedValue(undefined);
  Object.defineProperty(navigator, "clipboard", { configurable: true, value: { writeText } });
  const renamed: AccountProfile = {
    user: { ...user, displayName: "新的名字", preferredName: "新的名字" },
    providers: ["email"],
    providerNames: accountProviderNames,
  };
  const client = account({
    status: vi.fn().mockResolvedValue({ user }),
    namePresentation: async (name) =>
      accountNameResult(name === "  新的名字  " ? "新的名字" : name),
    rename: vi.fn().mockResolvedValue(renamed),
  });
  harmonyMe({ client });

  fireEvent.click(await screen.findByRole("button", { name: "编辑个人资料" }));
  expect(await screen.findByRole("heading", { name: "个人资料" })).not.toBeNull();
  expect(screen.getByText("通过 邮箱 登录")).not.toBeNull();
  const methods = within(screen.getByRole("region", { name: "登录方式" }));
  expect(methods.getByText("已关联")).not.toBeNull();
  expect(methods.queryByRole("button")).toBeNull();
  expect(screen.getByText("关联后可以用任意一种方式登录同一个账号")).not.toBeNull();

  fireEvent.click(screen.getByRole("button", { name: "复制水杉 ID，fixture-user-id" }));
  expect(writeText).toHaveBeenCalledWith("fixture-user-id");
  expect(await screen.findByText("已复制")).not.toBeNull();

  fireEvent.click(screen.getByRole("button", { name: "昵称，水杉测试用户" }));
  const sheet = within(await screen.findByRole("dialog", { name: "昵称" }));
  const save = sheet.getByRole("button", { name: "保存" }) as HTMLButtonElement;
  expect(save.disabled).toBe(true);
  fireEvent.change(sheet.getByRole("textbox", { name: "编辑社区昵称" }), {
    target: { value: "  新的名字  " },
  });
  await waitFor(() => expect(save.disabled).toBe(false));
  fireEvent.click(save);
  await waitFor(() => expect(client.rename).toHaveBeenCalledWith("新的名字"));
  await waitFor(() => expect(screen.queryByRole("dialog", { name: "昵称" })).toBeNull());
  expect(await screen.findByRole("button", { name: "昵称，新的名字" })).not.toBeNull();

  fireEvent.click(screen.getByRole("button", { name: "退出登录" }));
  fireEvent.click(await screen.findByRole("button", { name: "确认退出登录" }));
  await waitFor(() => expect(client.logout).toHaveBeenCalledWith(false));
  expect(await screen.findByText("已退出登录")).not.toBeNull();
  expect(await screen.findByRole("button", { name: "未登录，点按登录" })).not.toBeNull();
});

// 鸿蒙手机的「我的」不画「同步」组：键盘扩展有独立沙箱，设置应用里上传、应用的只是它自己那份偏好，键盘读不到。
test("Harmony 我的 has no manual 同步 rows even with a settings sync client", async () => {
  const settingsSync: SettingsSyncClient = {
    schema: vi.fn().mockResolvedValue({
      fields: {},
      maximumBytes: 1024,
      updateMode: "merge",
      revisionRequired: true,
    }),
    load: vi.fn().mockResolvedValue({ revision: 7, settings: {} }),
    upload: vi.fn(),
    apply: vi.fn(),
  };
  harmonyMe({ client: account({ status: vi.fn().mockResolvedValue({ user }), settingsSync }) });

  expect((await screen.findAllByText("水杉测试用户")).length).toBeGreaterThan(0);
  expect(screen.queryByRole("region", { name: "同步" })).toBeNull();
  expect(screen.queryByRole("button", { name: "上传本机设置" })).toBeNull();
  expect(screen.queryByRole("button", { name: "下载并应用云端设置" })).toBeNull();
});

test.each(["harmony", "ios", "android"] as const)(
  "%s 手机的 QQ 群助手从同步行推入二级页，返回后收起表单",
  async (platform) => {
    window.history.replaceState({ msimeSettings: true, page: "account" }, "");
    const qqLinks = {
      list: vi.fn().mockResolvedValue([]),
      redeem: vi.fn(),
      remove: vi.fn(),
    };
    render(
      <AccountPage
        client={account({ status: vi.fn().mockResolvedValue({ user }), qqLinks })}
        platform={platform}
      />,
    );
    const entry = await screen.findByRole("button", { name: "绑定 QQ 群助手" });
    expect(
      within(screen.getByRole("region", { name: "同步" })).getByRole("button", {
        name: "绑定 QQ 群助手",
      }),
    ).toBe(entry);
    expect(screen.queryByLabelText("绑定码")).toBeNull();
    expect(qqLinks.list).not.toHaveBeenCalled();

    fireEvent.click(entry);
    await screen.findByLabelText("绑定码");
    expect(screen.getAllByRole("heading", { name: "绑定 QQ 群助手" })).toHaveLength(1);
    expect(window.history.state).toMatchObject({ accountSubpage: "qq-links" });
    expect(screen.queryByRole("button", { name: "编辑个人资料" })).toBeNull();
    fireEvent.click(screen.getByRole("button", { name: "返回我的" }));
    await screen.findByRole("button", { name: "编辑个人资料" });
    expect(screen.queryByLabelText("绑定码")).toBeNull();
    expect(window.history.state.accountSubpage).toBeUndefined();
  },
);

test("鸿蒙 QQ 群助手恢复历史页并展示已有绑定，系统返回手势回到我的", async () => {
  window.history.replaceState(
    { msimeSettings: true, page: "account", accountSubpage: "qq-links" },
    "",
  );
  const qqLinks = {
    list: vi.fn().mockResolvedValue([{ id: "fixture-link", createdAt: "2026-10-17T08:00:00Z" }]),
    redeem: vi.fn(),
    remove: vi.fn(),
  };
  harmonyMe({ client: account({ status: vi.fn().mockResolvedValue({ user }), qqLinks }) });
  await screen.findByRole("button", { name: "解绑" });
  expect(screen.queryByLabelText("绑定码")).toBeNull();
  act(() => {
    window.history.replaceState({ msimeSettings: true, page: "account" }, "");
    window.dispatchEvent(new PopStateEvent("popstate", { state: window.history.state }));
  });
  await screen.findByRole("button", { name: "绑定 QQ 群助手" });
  expect(screen.queryByRole("button", { name: "解绑" })).toBeNull();
});

test("鸿蒙未登录时显示禁用的 QQ 群助手入口，不读取绑定", async () => {
  const qqLinks = { list: vi.fn(), redeem: vi.fn(), remove: vi.fn() };
  harmonyMe({ client: account({ qqLinks }) });
  const entry = await screen.findByRole("button", { name: "绑定 QQ 群助手" });
  expect(entry).toHaveProperty("disabled", true);
  expect(screen.getByText("登录后可用")).toBeTruthy();
  fireEvent.click(entry);
  expect(qqLinks.list).not.toHaveBeenCalled();
  expect(screen.queryByLabelText("绑定码")).toBeNull();
});

test("鸿蒙 2in1 保留 QQ 群助手卡片，缺少宿主能力时不显示入口", async () => {
  const qqLinks = { list: vi.fn().mockResolvedValue([]), redeem: vi.fn(), remove: vi.fn() };
  const tablet = render(
    <AccountPage
      client={account({ status: vi.fn().mockResolvedValue({ user }), qqLinks })}
      platform="harmony"
      mobile={false}
    />,
  );
  expect(await screen.findByRole("heading", { name: "绑定 QQ 群助手" })).toBeTruthy();
  tablet.unmount();
  harmonyMe({ client: account({ status: vi.fn().mockResolvedValue({ user }) }) });
  await screen.findByRole("button", { name: "编辑个人资料" });
  expect(screen.queryByRole("button", { name: "绑定 QQ 群助手" })).toBeNull();
  expect(screen.queryByRole("heading", { name: "绑定 QQ 群助手" })).toBeNull();
});

test("桌面昵称共享校验失败时保留编辑能力并禁用保存", async () => {
  const client = account({
    status: vi.fn().mockResolvedValue({ user }),
    namePresentation: vi.fn().mockRejectedValue({ code: "account_unavailable" }),
  });
  render(<AccountPage client={client} />);
  fireEvent.click(await screen.findByRole("button", { name: "编辑个人资料" }));
  expect(await screen.findByText("昵称校验暂不可用，请稍后重试。")).not.toBeNull();
  expect(screen.getByRole("textbox", { name: "编辑社区昵称" })).toHaveProperty("disabled", false);
  expect(screen.getByRole("button", { name: "保存修改" })).toHaveProperty("disabled", true);
  expect(client.rename).not.toHaveBeenCalled();
});
