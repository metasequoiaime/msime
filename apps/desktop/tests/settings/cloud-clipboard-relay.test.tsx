// @vitest-environment jsdom
import { afterEach, expect, test, vi } from "vitest";
import { act, cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import {
  CLOUD_CLIPBOARD_RELAY_UNAUTHORIZED,
  CLOUD_CLIPBOARD_RELAY_UNSUPPORTED,
  CLOUD_CLIPBOARD_SIGNED_OUT,
  CLOUD_CLIPBOARD_WEBDAV_NOTE,
  SettingsPage,
  cloudClipboardWebDavProbeMessage,
  cloudClipboardAvailabilityNote,
  cloudClipboardErrorMessage,
  cloudClipboardFailure,
  type Preferences,
} from "@msime/ui";
import {
  cloudClipboardRelayTokenIssue,
  cloudClipboardRelayUrlIssue,
  cloudClipboardWebDavPasswordIssue,
  cloudClipboardWebDavUrlIssue,
  cloudClipboardWebDavUsernameIssue,
  withCloudClipboardRelay,
  withCloudClipboardWebDav,
} from "../../../../packages/ui/src/settings/cloud-clipboard-relay";
import { settingsFormReady, saveSettingsNow } from "../support/settings-form";
import { testHost } from "../support/host";

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
});

const TOKEN = "synthetic-relay-token-0001";

test("relay addresses follow the Rust rule: https, or http only to loopback, with no query, fragment or userinfo", () => {
  // 与 crates/client-services/src/clipboard_relay_tests.rs 的用例一一对应。
  for (const [url, valid] of [
    ["https://relay.example.test", true],
    ["https://relay.example.test:8443/msime/", true],
    ["http://127.0.0.1:8787", true],
    ["http://localhost/msime", true],
    ["http://[::1]:8787", true],
    ["http://relay.example.test", false],
    ["http://192.168.1.2:8787", false],
    ["https://relay.example.test/?token=x", false],
    ["https://relay.example.test?x", false],
    ["https://relay.example.test/?", false],
    ["https://relay.example.test/#x", false],
    ["https://relay.example.test/#", false],
    ["https://user@relay.example.test", false],
    ["https://user:secret@relay.example.test", false],
    ["https:///msime", false],
    ["wss://relay.example.test", false],
    ["relay.example.test", false],
    ["", false],
    ["https://relay.example.test/\u0007", false],
  ] as const) {
    expect(cloudClipboardRelayUrlIssue(url) === "", url).toBe(valid);
  }
  expect(cloudClipboardRelayUrlIssue(`https://relay.example.test/${"a".repeat(2048)}`)).toBe(
    "中继地址过长。",
  );
  expect(cloudClipboardRelayUrlIssue("http://relay.example.test")).toContain("HTTPS");
});

test("relay tokens are 16 to 256 printable ASCII characters", () => {
  expect(cloudClipboardRelayTokenIssue(TOKEN)).toBe("");
  expect(cloudClipboardRelayTokenIssue("a".repeat(16))).toBe("");
  expect(cloudClipboardRelayTokenIssue("a".repeat(256))).toBe("");
  for (const token of [
    "",
    "a".repeat(15),
    "a".repeat(257),
    "synthetic relay token",
    "synthetic-relay-令牌-0001",
  ]) {
    expect(cloudClipboardRelayTokenIssue(token), token).not.toBe("");
  }
});

test("clearing the relay removes the key instead of writing an empty value", () => {
  const base: Preferences = {
    scheme: "quanpin",
    shuangpin_profile: "xiaohe",
    candidate_page_size: 5,
    learning: true,
    chinese_punctuation: true,
  };
  const configured = withCloudClipboardRelay(base, {
    url: "https://relay.example.test",
    token: TOKEN,
  });
  expect(configured.cloud_clipboard_relay).toEqual({
    url: "https://relay.example.test",
    token: TOKEN,
  });
  const cleared = withCloudClipboardRelay(configured, undefined);
  expect("cloud_clipboard_relay" in cleared).toBe(false);
  expect(cleared).toEqual(base);
});

test("a refused relay token is not read as signed out of the account", () => {
  const refused = { code: "relay_unauthorized" };
  expect(cloudClipboardFailure(refused)).toBe("relay_unauthorized");
  expect(cloudClipboardErrorMessage(refused, "失败")).toBe(CLOUD_CLIPBOARD_RELAY_UNAUTHORIZED);
  expect(cloudClipboardAvailabilityNote("relay_unauthorized")).toBe(
    CLOUD_CLIPBOARD_RELAY_UNAUTHORIZED,
  );
  expect(cloudClipboardFailure({ code: "account_unauthorized" })).toBe("signed_out");
  expect(cloudClipboardErrorMessage({ code: "account_unauthorized" }, "失败")).toBe(
    CLOUD_CLIPBOARD_SIGNED_OUT,
  );
  for (const code of [
    "relay_not_configured",
    "relay_unavailable",
    "relay_storage",
    "clipboard_full",
  ]) {
    expect(cloudClipboardFailure({ code })).toBe("unavailable");
    expect(cloudClipboardErrorMessage({ code }, "失败")).not.toBe("失败");
  }
});

test("a host that refuses the account while a relay is configured says so instead of asking to sign in", () => {
  // iOS、Android 的 Tauri 工程只能经水杉账号收发，配置了中继时 `cloud_clipboard_request` 答 relay_unsupported。
  const refused = { code: "relay_unsupported" };
  expect(cloudClipboardFailure(refused)).toBe("relay_unsupported");
  expect(cloudClipboardErrorMessage(refused, "失败")).toBe(CLOUD_CLIPBOARD_RELAY_UNSUPPORTED);
  expect(cloudClipboardAvailabilityNote("relay_unsupported")).toBe(
    CLOUD_CLIPBOARD_RELAY_UNSUPPORTED,
  );
});

function snapshot(preferences: Preferences, revision = 7) {
  return { format_version: 1, revision, preferences };
}

const base: Preferences = {
  scheme: "quanpin",
  shuangpin_profile: "xiaohe",
  candidate_page_size: 5,
  learning: true,
  chinese_punctuation: true,
};

test("the clipboard page saves a checked relay and switches back to the account", async () => {
  const save = vi.fn(async (revision: number, preferences: Preferences) =>
    snapshot(preferences, revision + 1),
  );
  render(
    <SettingsPage
      initialPage="tools"
      client={{
        load: vi.fn().mockResolvedValue(snapshot(base)),
        save,
        cloudClipboardRelay: true,
      }}
    />,
  );
  await settingsFormReady();
  expect(screen.queryByRole("textbox", { name: "中继地址" })).toBeNull();
  fireEvent.click(await screen.findByRole("radio", { name: "自建中继" }));

  const saveButton = screen.getByRole("button", { name: "保存中继设置" }) as HTMLButtonElement;
  expect(saveButton.disabled).toBe(true);
  fireEvent.change(screen.getByRole("textbox", { name: "中继地址" }), {
    target: { value: "http://relay.example.test" },
  });
  expect(screen.getByText(/中继必须使用 HTTPS/)).toBeDefined();
  fireEvent.change(screen.getByRole("textbox", { name: "中继地址" }), {
    target: { value: "https://relay.example.test/msime" },
  });
  fireEvent.change(screen.getByLabelText("中继令牌"), { target: { value: "short" } });
  expect(saveButton.disabled).toBe(true);
  fireEvent.change(screen.getByLabelText("中继令牌"), { target: { value: ` ${TOKEN} ` } });
  expect(saveButton.disabled).toBe(false);
  // 填写本身不写进设置，点了保存才写。
  saveSettingsNow();
  expect(save).not.toHaveBeenCalled();

  fireEvent.click(saveButton);
  saveSettingsNow();
  await waitFor(() => expect(save).toHaveBeenCalledTimes(1));
  expect(save.mock.calls[0][1].cloud_clipboard_relay).toEqual({
    url: "https://relay.example.test/msime",
    token: TOKEN,
  });
  expect(
    await screen.findByText(/云剪贴板现在经 https:\/\/relay\.example\.test\/msime 同步/),
  ).toBeDefined();

  fireEvent.click(screen.getByRole("radio", { name: "水杉账号" }));
  fireEvent.click(screen.getByRole("button", { name: "改回水杉账号" }));
  saveSettingsNow();
  await waitFor(() => expect(save).toHaveBeenCalledTimes(2));
  expect("cloud_clipboard_relay" in save.mock.calls[1][1]).toBe(false);
});

test("does not echo a saved relay token and keeps it when only the address changes", async () => {
  const save = vi.fn(async (revision: number, preferences: Preferences) =>
    snapshot(preferences, revision + 1),
  );
  render(
    <SettingsPage
      initialPage="tools"
      client={{
        load: vi.fn().mockResolvedValue(
          snapshot({
            ...base,
            cloud_clipboard_relay: { url: "https://relay.example.test/old", token: TOKEN },
          }),
        ),
        save,
        cloudClipboardRelay: true,
      }}
    />,
  );
  await settingsFormReady();

  const token = screen.getByLabelText("中继令牌") as HTMLInputElement;
  expect(token.value).toBe("");
  const address = screen.getByRole("textbox", { name: "中继地址" }) as HTMLInputElement;
  // 草稿先挂载，加载请求的 finally 才解除禁用；等到用户实际可编辑时再输入。
  await waitFor(() => {
    expect(address.matches(":disabled")).toBe(false);
    expect(address.value).toBe("https://relay.example.test/old");
  });
  fireEvent.change(address, {
    target: { value: "https://relay.example.test/new" },
  });
  const saveButton = screen.getByRole("button", { name: "保存中继设置" }) as HTMLButtonElement;
  await waitFor(() => expect(saveButton.matches(":disabled")).toBe(false));
  fireEvent.click(saveButton);
  saveSettingsNow();
  await waitFor(() => expect(save).toHaveBeenCalledTimes(1));
  expect(save.mock.calls[0][1].cloud_clipboard_relay).toEqual({
    url: "https://relay.example.test/new",
    token: TOKEN,
  });
});

test("hosts that cannot route through a relay do not offer it", async () => {
  render(
    <SettingsPage
      initialPage="tools"
      client={{ load: vi.fn().mockResolvedValue(snapshot(base)), save: vi.fn() }}
    />,
  );
  await settingsFormReady();
  expect(screen.queryByText("云剪贴板同步方式")).toBeNull();
});

test("saving a relay on the clipboard page checks the cloud clipboard again over the new route", async () => {
  const save = vi.fn(async (revision: number, preferences: Preferences) =>
    snapshot(preferences, revision + 1),
  );
  // 没登录时账号路径答未登录；保存中继之后同一个请求经中继答可用。
  const cloudClipboardRequest = vi
    .fn()
    .mockRejectedValueOnce({ code: "account_unauthorized" })
    .mockResolvedValue({ enabled: true, items: [], e2e: { status: "ready" } });
  render(
    <SettingsPage
      initialPage="tools"
      client={{
        load: vi.fn().mockResolvedValue(snapshot({ ...base, clipboard_history: true })),
        save,
        cloudClipboardRelay: true,
        cloudClipboardRequest,
        clipboard: {
          clear: vi.fn(),
          list: vi
            .fn()
            .mockResolvedValue([
              { text: "合成剪贴板记录", timestampMs: 1_700_000_000_000, pinned: false },
            ]),
        },
      }}
    />,
  );
  await settingsFormReady();
  // 历史记录和中继配置分在「历史记录」「设置」两个标签里。
  fireEvent.click(screen.getByRole("tab", { name: "历史记录" }));
  expect(await screen.findByText(CLOUD_CLIPBOARD_SIGNED_OUT)).toBeDefined();
  const send = await screen.findByRole("button", { name: "发到云剪贴板" });
  expect(send.hasAttribute("disabled")).toBe(true);

  fireEvent.click(screen.getByRole("tab", { name: "设置" }));
  fireEvent.click(screen.getByRole("radio", { name: "自建中继" }));
  fireEvent.change(screen.getByRole("textbox", { name: "中继地址" }), {
    target: { value: "https://relay.example.test/msime" },
  });
  fireEvent.change(screen.getByLabelText("中继令牌"), { target: { value: TOKEN } });
  fireEvent.click(screen.getByRole("button", { name: "保存中继设置" }));
  saveSettingsNow();
  await waitFor(() => expect(save).toHaveBeenCalledTimes(1));

  await waitFor(() => expect(cloudClipboardRequest).toHaveBeenCalledTimes(2));
  fireEvent.click(screen.getByRole("tab", { name: "历史记录" }));
  await waitFor(() =>
    expect(screen.getByRole("button", { name: "发到云剪贴板" }).hasAttribute("disabled")).toBe(
      false,
    ),
  );
  expect(screen.queryByText(CLOUD_CLIPBOARD_SIGNED_OUT)).toBeNull();
});

const WEBDAV = {
  url: "https://dav.example.test/dav/msime",
  username: "synthetic@example.test",
  password: "synthetic-app-password",
};

test("webdav accounts and app passwords follow the Rust rules", () => {
  // 与 crates/client-core/src/preferences/tests.rs 的 cloud_clipboard_webdav_is_all_or_nothing_and_exclusive_with_the_relay 对应。
  expect(cloudClipboardWebDavUrlIssue("https://dav.example.test/dav/msime")).toBe("");
  expect(cloudClipboardWebDavUrlIssue("http://127.0.0.1:8080/dav")).toBe("");
  expect(cloudClipboardWebDavUrlIssue("http://dav.example.test/dav")).toContain(
    "WebDAV 服务器必须使用 HTTPS",
  );
  expect(cloudClipboardWebDavUrlIssue("https://user:secret@dav.example.test/dav")).toContain(
    "账号和应用密码请填在下面",
  );
  expect(cloudClipboardWebDavUrlIssue("")).toBe("请填写服务器地址。");
  expect(cloudClipboardWebDavUsernameIssue("synthetic@example.test")).toBe("");
  for (const username of ["", "has:colon", "bad\u0007", "u".repeat(257)]) {
    expect(cloudClipboardWebDavUsernameIssue(username), username).not.toBe("");
  }
  expect(cloudClipboardWebDavPasswordIssue("synthetic-app-password")).toBe("");
  expect(cloudClipboardWebDavPasswordIssue("with space and 中文")).toBe("");
  for (const password of ["", "bad\n", "p".repeat(257)]) {
    expect(cloudClipboardWebDavPasswordIssue(password), password).not.toBe("");
  }
});

test("a relay and a webdav drive replace each other and the account removes both", () => {
  const relay = withCloudClipboardRelay(base, { url: "https://relay.example.test", token: TOKEN });
  const drive = withCloudClipboardWebDav(relay, WEBDAV);
  expect("cloud_clipboard_relay" in drive).toBe(false);
  expect(drive.cloud_clipboard_webdav).toEqual(WEBDAV);
  const back = withCloudClipboardRelay(drive, { url: "https://relay.example.test", token: TOKEN });
  expect("cloud_clipboard_webdav" in back).toBe(false);
  expect(withCloudClipboardRelay(drive, undefined)).toEqual(base);
  expect(withCloudClipboardWebDav(drive, undefined)).toEqual(base);
});

test("the clipboard page saves a webdav drive only after the connection test passes", async () => {
  const save = vi.fn(async (revision: number, preferences: Preferences) =>
    snapshot(preferences, revision + 1),
  );
  const probeCloudClipboardWebDav = vi
    .fn()
    .mockRejectedValueOnce({ code: "webdav_unsupported" })
    .mockResolvedValue(undefined);
  render(
    <SettingsPage
      initialPage="tools"
      client={{
        load: vi.fn().mockResolvedValue(
          snapshot({
            ...base,
            cloud_clipboard_relay: { url: "https://relay.example.test/msime", token: TOKEN },
          }),
        ),
        save,
        cloudClipboardRelay: true,
        probeCloudClipboardWebDav,
      }}
    />,
  );
  await settingsFormReady();
  fireEvent.click(await screen.findByRole("radio", { name: "WebDAV" }));
  expect(screen.getByText(CLOUD_CLIPBOARD_WEBDAV_NOTE)).toBeDefined();
  const saveButton = screen.getByRole("button", { name: "保存 WebDAV 设置" }) as HTMLButtonElement;
  const probeButton = screen.getByRole("button", { name: "测试连接" }) as HTMLButtonElement;
  expect(saveButton.disabled).toBe(true);
  expect(probeButton.disabled).toBe(true);
  fireEvent.change(screen.getByRole("textbox", { name: "服务器地址" }), {
    target: { value: "http://dav.example.test/dav" },
  });
  expect(screen.getByText(/WebDAV 服务器必须使用 HTTPS/)).toBeDefined();
  fireEvent.change(screen.getByRole("textbox", { name: "服务器地址" }), {
    target: { value: ` ${WEBDAV.url} ` },
  });
  fireEvent.change(screen.getByRole("textbox", { name: "账号" }), {
    target: { value: WEBDAV.username },
  });
  // 应用密码遮罩输入。
  const password = screen.getByLabelText("应用密码") as HTMLInputElement;
  expect(password.type).toBe("password");
  fireEvent.change(password, { target: { value: WEBDAV.password } });
  await waitFor(() => expect(saveButton.disabled).toBe(false));
  // 填写本身不写进设置。
  saveSettingsNow();
  expect(save).not.toHaveBeenCalled();

  // 网盘没通过测试连接：不保存，说明原因。
  fireEvent.click(saveButton);
  expect(await screen.findByText(/这个网盘不支持云剪贴板需要的文件操作/)).toBeDefined();
  saveSettingsNow();
  expect(save).not.toHaveBeenCalled();
  expect(probeCloudClipboardWebDav).toHaveBeenCalledWith(WEBDAV);

  // 只测试连接：通过，仍不保存。
  fireEvent.click(probeButton);
  expect(await screen.findByText("连接正常，可以保存。")).toBeDefined();
  saveSettingsNow();
  expect(save).not.toHaveBeenCalled();

  // 通过后保存：写进网盘、去掉中继。
  fireEvent.click(saveButton);
  await waitFor(() => expect(probeCloudClipboardWebDav).toHaveBeenCalledTimes(3));
  saveSettingsNow();
  await waitFor(() => expect(save).toHaveBeenCalledTimes(1));
  expect(save.mock.calls[0][1].cloud_clipboard_webdav).toEqual(WEBDAV);
  expect("cloud_clipboard_relay" in save.mock.calls[0][1]).toBe(false);
  expect(
    await screen.findByText(
      /云剪贴板现在经 WebDAV 网盘 https:\/\/dav\.example\.test\/dav\/msime 同步/,
    ),
  ).toBeDefined();

  fireEvent.click(screen.getByRole("radio", { name: "水杉账号" }));
  fireEvent.click(screen.getByRole("button", { name: "改回水杉账号" }));
  saveSettingsNow();
  await waitFor(() => expect(save).toHaveBeenCalledTimes(2));
  expect("cloud_clipboard_webdav" in save.mock.calls[1][1]).toBe(false);
  expect("cloud_clipboard_relay" in save.mock.calls[1][1]).toBe(false);
});

test.each(["水杉账号", "自建中继"])(
  "WebDAV 保存测试期间切到%s后，旧结果不能写入配置",
  async (mode) => {
    let finishProbe!: () => void;
    const probeCloudClipboardWebDav = vi
      .fn()
      .mockImplementationOnce(
        () =>
          new Promise<void>((resolve) => {
            finishProbe = resolve;
          }),
      )
      .mockResolvedValue(undefined);
    const save = vi.fn(async (revision: number, preferences: Preferences) =>
      snapshot(preferences, revision + 1),
    );
    render(
      <SettingsPage
        initialPage="tools"
        client={{
          load: vi.fn().mockResolvedValue(snapshot({ ...base, cloud_clipboard_webdav: WEBDAV })),
          save,
          cloudClipboardRelay: true,
          probeCloudClipboardWebDav,
        }}
      />,
    );
    await settingsFormReady();
    const next = { ...WEBDAV, url: "https://dav.example.test/dav/other" };
    const address = screen.getByRole("textbox", { name: "服务器地址" }) as HTMLInputElement;
    // 表单出现时加载仍可能收尾，先等已保存配置回填且输入框可用。
    await waitFor(() => {
      expect(address.matches(":disabled")).toBe(false);
      expect(address.value).toBe(WEBDAV.url);
    });
    fireEvent.change(address, { target: { value: next.url } });
    const saveButton = screen.getByRole("button", { name: "保存 WebDAV 设置" });
    await waitFor(() => expect(saveButton.matches(":disabled")).toBe(false));
    fireEvent.click(saveButton);
    await waitFor(() => expect(probeCloudClipboardWebDav).toHaveBeenCalledExactlyOnceWith(next));
    fireEvent.click(screen.getByRole("radio", { name: mode }));
    await act(async () => {
      finishProbe();
    });
    saveSettingsNow();
    expect(save).not.toHaveBeenCalled();
    expect((screen.getByRole("radio", { name: mode }) as HTMLInputElement).checked).toBe(true);

    // 切回后保留未提交的草稿，旧测试不能冒充当前草稿的测试结果。
    fireEvent.click(screen.getByRole("radio", { name: "WebDAV" }));
    expect((screen.getByRole("textbox", { name: "服务器地址" }) as HTMLInputElement).value).toBe(
      next.url,
    );
    expect(screen.queryByText("连接正常，可以保存。")).toBeNull();
    fireEvent.click(screen.getByRole("button", { name: "保存 WebDAV 设置" }));
    await waitFor(() => expect(probeCloudClipboardWebDav).toHaveBeenCalledTimes(2));
    saveSettingsNow();
    await waitFor(() => expect(save).toHaveBeenCalledTimes(1));
    expect(save.mock.calls[0][1].cloud_clipboard_webdav).toEqual(next);
  },
);

test("a saved app password is never echoed and is kept when only the folder changes", async () => {
  const save = vi.fn(async (revision: number, preferences: Preferences) =>
    snapshot(preferences, revision + 1),
  );
  const probeCloudClipboardWebDav = vi.fn().mockResolvedValue(undefined);
  render(
    <SettingsPage
      initialPage="tools"
      client={{
        load: vi.fn().mockResolvedValue(snapshot({ ...base, cloud_clipboard_webdav: WEBDAV })),
        save,
        cloudClipboardRelay: true,
        probeCloudClipboardWebDav,
      }}
    />,
  );
  await settingsFormReady();
  const password = screen.getByLabelText("应用密码") as HTMLInputElement;
  expect(password.value).toBe("");
  expect(document.body.textContent).not.toContain(WEBDAV.password);
  const address = screen.getByRole("textbox", { name: "服务器地址" }) as HTMLInputElement;
  await waitFor(() => {
    expect(address.matches(":disabled")).toBe(false);
    expect(address.value).toBe(WEBDAV.url);
  });
  fireEvent.change(address, { target: { value: "https://dav.example.test/dav/other" } });
  const saveButton = screen.getByRole("button", { name: "保存 WebDAV 设置" }) as HTMLButtonElement;
  await waitFor(() => expect(saveButton.matches(":disabled")).toBe(false));
  fireEvent.click(saveButton);
  await waitFor(() => expect(probeCloudClipboardWebDav).toHaveBeenCalledTimes(1));
  expect(probeCloudClipboardWebDav.mock.calls[0][0].password).toBe(WEBDAV.password);
  saveSettingsNow();
  await waitFor(() => expect(save).toHaveBeenCalledTimes(1));
  expect(save.mock.calls[0][1].cloud_clipboard_webdav).toEqual({
    ...WEBDAV,
    url: "https://dav.example.test/dav/other",
  });
});

test("hosts without the connection test do not offer webdav", async () => {
  render(
    <SettingsPage
      initialPage="tools"
      client={{
        load: vi.fn().mockResolvedValue(snapshot(base)),
        save: vi.fn(),
        cloudClipboardRelay: true,
      }}
    />,
  );
  await settingsFormReady();
  expect(await screen.findByRole("radio", { name: "自建中继" })).toBeDefined();
  expect(screen.queryByRole("radio", { name: "WebDAV" })).toBeNull();
});

test("the drive's own failures have their own words and are not read as signed out", () => {
  for (const code of ["webdav_rate_limited", "webdav_rollback", "webdav_unsupported"]) {
    expect(cloudClipboardFailure({ code })).toBe("unavailable");
    expect(cloudClipboardErrorMessage({ code }, "失败")).not.toBe("失败");
  }
  expect(cloudClipboardErrorMessage({ code: "webdav_rollback" }, "失败")).toContain(
    "重新测试连接并保存",
  );
  expect(cloudClipboardWebDavProbeMessage({ code: "relay_unauthorized" })).toBe(
    "网盘拒绝了这个账号或应用密码。",
  );
  expect(cloudClipboardWebDavProbeMessage({ code: "relay_unavailable" })).toContain("连不上网盘");
});

test("the HarmonyOS phone's clipboard page offers the relay and a tested WebDAV drive", async () => {
  // 鸿蒙设置应用（apps/harmony）在同意隐私政策后提供这两项，「测试连接」经宿主的 `cloud_clipboard_webdav_probe` 请求由 Rust 跑。
  const save = vi.fn(async (revision: number, preferences: Preferences) =>
    snapshot(preferences, revision + 1),
  );
  const probeCloudClipboardWebDav = vi.fn().mockResolvedValue(undefined);
  render(
    <SettingsPage
      initialPage="tools"
      client={{
        host: testHost({ platform: "harmony" }),
        load: vi.fn().mockResolvedValue(snapshot(base)),
        save,
        cloudClipboardRelay: true,
        probeCloudClipboardWebDav,
      }}
    />,
  );
  await settingsFormReady();
  expect(await screen.findByRole("radio", { name: "自建中继" })).toBeDefined();
  fireEvent.click(screen.getByRole("radio", { name: "WebDAV" }));
  fireEvent.change(screen.getByRole("textbox", { name: "服务器地址" }), {
    target: { value: WEBDAV.url },
  });
  fireEvent.change(screen.getByRole("textbox", { name: "账号" }), {
    target: { value: WEBDAV.username },
  });
  fireEvent.change(screen.getByLabelText("应用密码"), { target: { value: WEBDAV.password } });
  const saveButton = screen.getByRole("button", { name: "保存 WebDAV 设置" }) as HTMLButtonElement;
  await waitFor(() => expect(saveButton.disabled).toBe(false));
  fireEvent.click(saveButton);
  await waitFor(() => expect(probeCloudClipboardWebDav).toHaveBeenCalledWith(WEBDAV));
  saveSettingsNow();
  await waitFor(() => expect(save).toHaveBeenCalledTimes(1));
  expect(save.mock.calls[0][1].cloud_clipboard_webdav).toEqual(WEBDAV);
});

test("英语鸿蒙剪贴板的 WebDAV 结果随语言变化，保存与系统入口沿用原协议", async () => {
  const save = vi.fn(async (revision: number, preferences: Preferences) =>
    snapshot(preferences, revision + 1),
  );
  let rejectProbe!: (error: { code: string }) => void;
  const probeCloudClipboardWebDav = vi
    .fn()
    .mockImplementationOnce(
      () =>
        new Promise<void>((_resolve, reject) => {
          rejectProbe = reject;
        }),
    )
    .mockResolvedValue(undefined);
  const openCloudClipboard = vi.fn();
  const client = {
    host: testHost({ platform: "harmony", mobile_settings: false, panel_windows: true }),
    load: vi.fn().mockResolvedValue(snapshot(base)),
    save,
    cloudClipboardRelay: true,
    probeCloudClipboardWebDav,
    openCloudClipboard,
  };
  const view = (language: "en" | "zh-CN") => (
    <SettingsPage initialPage="tools" client={client} language={language} />
  );
  const { rerender } = render(view("en"));
  await settingsFormReady();
  fireEvent.click(screen.getByRole("switch", { name: "Clipboard history" }));
  fireEvent.change(screen.getByRole("combobox", { name: "History limit" }), {
    target: { value: "100" },
  });
  saveSettingsNow();
  await waitFor(() =>
    expect(save.mock.lastCall?.[1]).toMatchObject({
      clipboard_history: true,
      clipboard_history_limit: 100,
    }),
  );
  fireEvent.click(screen.getByRole("button", { name: "Open Cloud Clipboard" }));
  expect(openCloudClipboard).toHaveBeenCalledTimes(1);
  fireEvent.click(screen.getByRole("radio", { name: "Self-hosted relay" }));
  fireEvent.change(screen.getByRole("textbox", { name: "Relay URL" }), {
    target: { value: "http://relay.example.test" },
  });
  expect(screen.getByText(/The server must use HTTPS/)).toBeTruthy();
  fireEvent.change(screen.getByLabelText("Relay token"), { target: { value: "short" } });
  expect(screen.getByText(/The relay token must be 16 to 256 characters long/)).toBeTruthy();
  expect(screen.getByRole("button", { name: "Save relay settings" })).toHaveProperty(
    "disabled",
    true,
  );

  fireEvent.click(screen.getByRole("radio", { name: "WebDAV" }));
  fireEvent.change(screen.getByRole("textbox", { name: "Server URL" }), {
    target: { value: WEBDAV.url },
  });
  fireEvent.change(screen.getByRole("textbox", { name: "Username" }), {
    target: { value: WEBDAV.username },
  });
  const password = screen.getByLabelText("App password");
  expect(password).toHaveProperty("type", "password");
  fireEvent.change(password, { target: { value: WEBDAV.password } });
  fireEvent.click(screen.getByRole("button", { name: "Test connection" }));
  await screen.findByText("Testing connection…");
  rerender(view("zh-CN"));
  expect(screen.getByText("正在测试连接……")).toBeTruthy();
  expect(screen.getByLabelText("应用密码")).toBe(password);
  expect(password).toHaveProperty("value", WEBDAV.password);
  expect(probeCloudClipboardWebDav).toHaveBeenCalledExactlyOnceWith(WEBDAV);
  await act(async () => rejectProbe({ code: "relay_unauthorized" }));
  expect(screen.getByText("网盘拒绝了这个账号或应用密码。")).toBeTruthy();
  rerender(view("en"));
  expect(screen.getByText("The server rejected your username or app password.")).toBeTruthy();
  expect(save).toHaveBeenCalledTimes(1);
  fireEvent.click(screen.getByRole("button", { name: "Save WebDAV settings" }));
  await waitFor(() => expect(probeCloudClipboardWebDav).toHaveBeenCalledTimes(2));
  expect(probeCloudClipboardWebDav).toHaveBeenLastCalledWith(WEBDAV);
  await screen.findByText(`Cloud Clipboard syncs through WebDAV at ${WEBDAV.url}.`, {
    exact: false,
  });
  saveSettingsNow();
  await waitFor(() =>
    expect(save.mock.lastCall?.[1]).toMatchObject({ cloud_clipboard_webdav: WEBDAV }),
  );
});
