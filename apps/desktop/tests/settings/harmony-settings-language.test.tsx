// @vitest-environment jsdom
import { afterEach, expect, test, vi } from "vitest";
import { act, cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { SettingsPage, settingsLanguage, type SettingsClient, type Snapshot } from "@msime/ui";
import { useHarmonySettingsLanguage } from "../../../harmony/src/settings-language";
import { testHost } from "../support/host";
import { settingsFormReady } from "../support/settings-form";

const initial: Snapshot = {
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

function clientFor(platform: string, mobile: boolean): SettingsClient {
  return {
    host: testHost({ platform, mobile_settings: mobile, panel_windows: !mobile }),
    load: vi.fn().mockResolvedValue(initial),
    save: vi.fn(),
    home: mobile ? { openKeyboard: vi.fn().mockResolvedValue(undefined) } : undefined,
  };
}

afterEach(() => {
  cleanup();
  document.documentElement.lang = "";
  document.title = "";
  window.history.replaceState({}, "");
});

test("鸿蒙使用英语语言标签，无法识别时沿用简体中文", () => {
  for (const tag of ["en", "en-US", "en-Latn-GB", "EN-gb", " en-AU "]) {
    expect(settingsLanguage(tag)).toBe("en");
  }
  for (const tag of ["zh-Hans", "zh-Hant", "ja", "english", "en-", "", undefined]) {
    expect(settingsLanguage(tag)).toBe("zh-CN");
  }
});

test("手机返回设置应用时刷新首页、英文搜索与标签，不重载偏好", async () => {
  const client = clientFor("harmony", true);
  const native = { settingsLanguage: vi.fn().mockReturnValue("zh-CN") };
  function Host() {
    return (
      <SettingsPage
        client={client}
        initialPage="home"
        language={useHarmonySettingsLanguage(native)}
      />
    );
  }
  render(<Host />);
  await settingsFormReady();
  expect(screen.getByRole("heading", { name: "水杉输入法" })).toBeTruthy();
  const initialLoads = vi.mocked(client.load).mock.calls.length;
  native.settingsLanguage.mockReturnValue("en-GB");
  act(() => window.dispatchEvent(new Event("focus")));
  expect(document.documentElement.lang).toBe("en");
  expect(document.title).toBe("Metasequoia IME Settings");
  expect(screen.getByRole("heading", { name: "Metasequoia IME" })).toBeTruthy();
  const navigation = screen.getByRole("navigation", { name: "Main navigation" });
  expect(within(navigation).getByRole("button", { name: "Home" })).toBeTruthy();
  expect(screen.getByRole("button", { name: "Try Keyboard" })).toBeTruthy();
  expect(screen.getAllByText("Full Pinyin (26 keys)", { selector: "span" }).length).toBeGreaterThan(
    0,
  );
  const search = screen.getByRole("searchbox", { name: "Search settings" });
  fireEvent.change(search, { target: { value: "punctuation" } });
  const home = within(screen.getByRole("region", { name: "Home" }));
  expect(
    home.getByRole("button", { name: "Expression", description: "Chinese punctuation" }),
  ).toBeTruthy();
  expect(home.queryByRole("button", { name: "Keyboard" })).toBeNull();
  fireEvent.keyDown(search, { key: "Escape" });
  fireEvent.click(home.getByRole("button", { name: "Keyboard" }));
  expect(screen.getByRole("heading", { name: "Keyboard" })).toBeTruthy();
  expect(screen.getByRole("button", { name: "Back" })).toBeTruthy();

  native.settingsLanguage.mockReturnValue("zh-CN");
  act(() => window.dispatchEvent(new Event("focus")));
  expect(screen.getByRole("heading", { name: "键盘" })).toBeTruthy();
  expect(client.load).toHaveBeenCalledTimes(initialLoads);
  expect(client.save).not.toHaveBeenCalled();
});

test("鸿蒙二合一的侧栏提供英语入口，其他宿主沿用原页面语言", async () => {
  render(<SettingsPage client={clientFor("harmony", false)} initialPage="input" language="en" />);
  await settingsFormReady();
  const sidebar = screen.getByRole("navigation", { name: "Settings categories" });
  expect(within(sidebar).getByRole("button", { name: "Keyboard & Handwriting" })).toBeTruthy();
  expect(within(sidebar).getByRole("searchbox", { name: "Search settings" })).toBeTruthy();
  cleanup();
  render(<SettingsPage client={clientFor("linux", false)} initialPage="input" language="en" />);
  await settingsFormReady();
  expect(screen.getByRole("navigation", { name: "设置分类" })).toBeTruthy();
});

test("鸿蒙标点选择面板与帮助跟随语言，并保存同一个引号样式字段", async () => {
  const client = clientFor("harmony", true);
  client.host = testHost({ platform: "harmony", mobile_settings: true, english_suggestions: true });
  vi.mocked(client.save).mockImplementation(async (revision, preferences) => ({
    format_version: 1,
    revision: revision + 1,
    preferences,
  }));
  const native = { settingsLanguage: vi.fn().mockReturnValue("zh-CN") };
  function Host() {
    return (
      <SettingsPage
        client={client}
        initialPage="expression"
        language={useHarmonySettingsLanguage(native)}
      />
    );
  }
  render(<Host />);
  await settingsFormReady();
  expect(
    within(screen.getByRole("region", { name: "智能" })).getAllByRole("switch", {
      name: "英文联想",
    }),
  ).toHaveLength(1);
  const initialLoads = vi.mocked(client.load).mock.calls.length;
  const expand = screen
    .getAllByText("更多选项", { selector: "summary span" })
    .find((label) => label.closest("fieldset")?.getAttribute("aria-label") === "表达");
  expect(expand).toBeTruthy();
  const details = expand?.closest("details");
  if (!details) throw new Error("找不到标点更多选项");
  details.open = true;
  expect(within(details).getByRole("button", { name: /引号样式/ })).toBeTruthy();

  native.settingsLanguage.mockReturnValue("en-US");
  act(() => window.dispatchEvent(new Event("focus")));
  expect(details.open).toBe(true);
  expect(
    within(screen.getByRole("region", { name: "Suggestions" })).getAllByRole("switch", {
      name: "English suggestions",
    }),
  ).toHaveLength(1);
  expect(within(details).getByRole("button", { name: /Help for Smart punctuation:/ })).toBeTruthy();
  fireEvent.click(within(details).getByRole("button", { name: /^Quotation marks/ }));
  const dialog = screen.getByRole("dialog", { name: "Quotation marks" });
  expect(within(dialog).getByRole("button", { name: "Cancel" })).toBeTruthy();
  expect(client.save).not.toHaveBeenCalled();
  fireEvent.click(within(dialog).getByRole("button", { name: "Corner quotes 「 」『 』" }));
  await waitFor(() => {
    expect(client.save).toHaveBeenCalledWith(1, expect.objectContaining({ quote_style: "corner" }));
  });
  expect(vi.mocked(client.save).mock.calls).toHaveLength(1);

  native.settingsLanguage.mockReturnValue("zh-CN");
  act(() => window.dispatchEvent(new Event("focus")));
  expect(within(details).getByRole("button", { name: /^引号样式.*直角引号/ })).toBeTruthy();
  expect(client.load).toHaveBeenCalledTimes(initialLoads);
  expect(client.save).toHaveBeenCalledTimes(1);
});
