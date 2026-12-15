// @vitest-environment jsdom
import { afterEach, expect, test, vi } from "vitest";
import { act, cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { SettingsPage, settingsLanguage, type SettingsClient, type Snapshot } from "@msime/ui";
import { useHarmonySettingsLanguage } from "../../../harmony/src/settings-language";
import { testHost } from "../support/host";
import { settingsFormReady } from "../support/settings-form";
import {
  defaultNavigation,
  NavigationSection,
} from "../../../../packages/ui/src/settings/navigation-section";
import { SettingsLanguageContext } from "../../../../packages/ui/src/settings/settings-language";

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

test("英语二合一本地词库查询、翻页、编辑和删除沿用宿主字段", async () => {
  const entry = { kind: "pinyin" as const, key: "he'cheng", value: "合成", weight: 10 };
  let rows = [entry];
  const list = vi.fn<NonNullable<SettingsClient["dictionary"]>["list"]>(
    async (offset, _limit, kind) => ({
      entries: kind === "pinyin" ? rows : [],
      has_more: kind === "pinyin" && offset === 0 && rows.length > 0,
    }),
  );
  const edit = vi.fn<NonNullable<SettingsClient["dictionary"]>["edit"]>(async (_old, next) => {
    rows = next?.kind === "pinyin" ? [next as typeof entry] : [];
  });
  const client = { ...clientFor("harmony", false), dictionary: { list, edit } };
  const tree = (language: "en" | "zh-CN") => (
    <SettingsPage client={client} initialPage="dictionary" language={language} />
  );
  const rendered = render(tree("en"));
  const kind = await screen.findByRole("combobox", { name: "Local dictionary type" });
  fireEvent.change(kind, { target: { value: "pinyin" } });
  fireEvent.change(screen.getByRole("searchbox", { name: "Word or code" }), {
    target: { value: " he " },
  });
  await screen.findByText("Entry 1 · More results available");
  expect(list).toHaveBeenLastCalledWith(0, 100, "pinyin", "he");
  fireEvent.click(screen.getByRole("button", { name: "Next page" }));
  await screen.findByText("Entry 101");
  expect(list).toHaveBeenLastCalledWith(100, 100, "pinyin", "he");
  const calls = list.mock.calls.length;
  rendered.rerender(tree("zh-CN"));
  expect(screen.getByText("第 101–101 条")).toBeTruthy();
  expect(screen.getByRole("searchbox", { name: "词条或编码" })).toHaveProperty("value", " he ");
  expect(list).toHaveBeenCalledTimes(calls);
  rendered.rerender(tree("en"));
  fireEvent.click(screen.getByRole("button", { name: "Edit" }));
  fireEvent.change(screen.getByRole("textbox", { name: "Code" }), { target: { value: "" } });
  fireEvent.click(screen.getByRole("button", { name: "Save" }));
  await screen.findByText("Enter both a code and an entry.");
  const updated = { ...entry, key: "he", weight: 40 };
  fireEvent.change(screen.getByRole("textbox", { name: "Code" }), { target: { value: " he " } });
  fireEvent.change(screen.getByRole("spinbutton", { name: "Weight" }), { target: { value: "40" } });
  fireEvent.click(screen.getByRole("button", { name: "Save" }));
  await waitFor(() =>
    expect(edit).toHaveBeenCalledExactlyOnceWith(entry, updated, expect.stringMatching(/^ui-edit/)),
  );
  await waitFor(() => expect(screen.queryByRole("textbox", { name: "Code" })).toBeNull());
  fireEvent.click(screen.getByRole("button", { name: "Delete" }));
  const confirmation = await screen.findByRole("alertdialog", { name: "Delete entry" });
  expect(within(confirmation).getByText("Delete “合成” (he) permanently?")).toBeTruthy();
  fireEvent.click(within(confirmation).getByRole("button", { name: "Cancel" }));
  expect(edit).toHaveBeenCalledTimes(1);
  fireEvent.click(screen.getByRole("button", { name: "Delete" }));
  fireEvent.click(
    within(await screen.findByRole("alertdialog", { name: "Delete entry" })).getByRole("button", {
      name: "Delete",
    }),
  );
  await waitFor(() =>
    expect(edit).toHaveBeenLastCalledWith(updated, null, expect.stringMatching(/^ui-remove/)),
  );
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

test("英语二合一的中英模式与候选翻页保存原字段并保留互斥规则", async () => {
  const client = clientFor("harmony", false);
  client.host = testHost({
    platform: "harmony",
    mobile_settings: false,
    panel_windows: true,
    ime_mode_scope: true,
    input_mode_hud: true,
    tab_page_paging_switches: false,
  });
  vi.mocked(client.load).mockResolvedValue({
    ...initial,
    preferences: {
      ...initial.preferences,
      navigation: { ...defaultNavigation, minus_equal: true, brackets: false },
      word_character: { enabled: false, keys: "brackets" },
    },
  });
  vi.mocked(client.save).mockImplementation(async (revision, preferences) => ({
    format_version: 1,
    revision: revision + 1,
    preferences,
  }));
  const view = (language: "en" | "zh-CN") => (
    <SettingsPage client={client} initialPage="input" language={language} />
  );
  const { rerender } = render(view("en"));
  await settingsFormReady();
  expect(
    screen.getByText("Choose input schemes and customize candidate selection and output."),
  ).toBeTruthy();
  fireEvent.click(screen.getByRole("tab", { name: "Chinese & English" }));
  const mode = within(screen.getByRole("tabpanel", { name: "Chinese & English" }));
  const defaultMode = mode.getByRole("combobox", { name: "Default input mode" });
  expect(defaultMode).toHaveProperty("value", "chinese");
  expect(mode.getByRole("combobox", { name: "Remember input mode" })).toHaveProperty(
    "value",
    "app",
  );
  fireEvent.change(defaultMode, { target: { value: "english" } });
  fireEvent.change(mode.getByRole("combobox", { name: "Remember input mode" }), {
    target: { value: "global" },
  });
  fireEvent.click(mode.getByRole("switch", { name: "Show input mode when switching" }));
  await waitFor(() =>
    expect(vi.mocked(client.save).mock.lastCall?.[1]).toMatchObject({
      default_ime_mode: "english",
      ime_mode_scope: "global",
      input_mode_hud: false,
    }),
  );
  const saved = vi.mocked(client.save).mock.calls.length;
  rerender(view("zh-CN"));
  expect(screen.getByRole("combobox", { name: "默认中英文" })).toHaveProperty("value", "english");
  expect(screen.getByRole("combobox", { name: "中英文状态" })).toHaveProperty("value", "global");
  expect(client.save).toHaveBeenCalledTimes(saved);

  rerender(view("en"));
  fireEvent.click(screen.getByRole("tab", { name: "Candidate Selection & Paging" }));
  const selection = within(screen.getByRole("tabpanel", { name: "Candidate Selection & Paging" }));
  const commit = within(
    selection.getByRole("radiogroup", { name: "Commit first or last character" }),
  );
  expect(commit.getByRole("radio", { name: "- / =" })).toHaveProperty("disabled", true);
  fireEvent.click(commit.getByRole("radio", { name: "[ / ]" }));
  await waitFor(() =>
    expect(vi.mocked(client.save).mock.lastCall?.[1]).toMatchObject({
      word_character: { enabled: true, keys: "brackets" },
    }),
  );
  const paging = within(selection.getByRole("group", { name: "Paging keys" }));
  fireEvent.click(paging.getByRole("checkbox", { name: "[ / ]" }));
  await waitFor(() =>
    expect(vi.mocked(client.save).mock.lastCall?.[1]).toMatchObject({
      navigation: { brackets: true },
      word_character: { enabled: false, keys: "brackets" },
    }),
  );
  expect(paging.queryByRole("checkbox", { name: "Shift+Tab / Tab" })).toBeNull();
});

test("英语鸿蒙手机外接键盘翻页组件保留原按键与固定选项", () => {
  render(
    <SettingsLanguageContext.Provider value="en">
      <NavigationSection
        navigation={defaultNavigation}
        wordCharacter={{ enabled: false, keys: "brackets" }}
        linux={false}
        harmonyPhone
        tabPageSwitches={false}
        onChange={vi.fn()}
      />
    </SettingsLanguageContext.Provider>,
  );
  const paging = within(screen.getByRole("group", { name: "Hardware keyboard paging keys" }));
  expect(paging.getByRole("checkbox", { name: "，/ 。" })).toBeTruthy();
  expect(paging.queryByRole("checkbox", { name: "Shift+Tab / Tab" })).toBeNull();
  expect(paging.queryByRole("checkbox", { name: /Mouse wheel/ })).toBeNull();
  expect(
    screen.getByText(
      "Shift+Tab / Tab and PageUp / PageDown always page through visible candidates.",
    ),
  ).toBeTruthy();
});

test("鸿蒙手机译文语言切换保留已保存语种、原枚举和读音开关", async () => {
  const client = { ...clientFor("harmony", true), candidatePronunciation: true };
  vi.mocked(client.load).mockResolvedValue({
    ...initial,
    preferences: { ...initial.preferences, translation_target_language: "ru" },
  });
  vi.mocked(client.save).mockImplementation(async (revision, preferences) => ({
    ...initial,
    revision: revision + 1,
    preferences,
  }));
  const view = (language: "en" | "zh-CN") => (
    <SettingsPage client={client} initialPage="input" language={language} />
  );
  const { rerender } = render(view("en"));
  const translation = within(await screen.findByRole("region", { name: "Translation" }));
  fireEvent.click(translation.getByRole("button", { name: /^Translation target language/ }));
  const picker = screen.getByRole("dialog", { name: "Translation target language" });
  expect(within(picker).getByRole("button", { name: "Russian (saved)" })).toBeTruthy();
  rerender(view("zh-CN"));
  expect(screen.getByRole("dialog", { name: "翻译目标语言" })).toBe(picker);
  expect(within(picker).getByRole("button", { name: "俄语（已保存）" })).toBeTruthy();
  expect(client.save).not.toHaveBeenCalled();

  rerender(view("en"));
  fireEvent.click(within(picker).getByRole("button", { name: "Japanese" }));
  await waitFor(() =>
    expect(vi.mocked(client.save).mock.lastCall?.[1]).toMatchObject({
      translation_target_language: "ja",
    }),
  );
  fireEvent.click(translation.getByRole("button", { name: /^Translation target language/ }));
  const updated = within(screen.getByRole("dialog", { name: "Translation target language" }));
  expect(updated.queryByRole("button", { name: "Russian (saved)" })).toBeNull();
  fireEvent.click(updated.getByRole("button", { name: "Cancel" }));
  fireEvent.click(translation.getByRole("button", { name: /^Translation scope/ }));
  const scope = within(screen.getByRole("dialog", { name: "Translation scope" }));
  fireEvent.click(scope.getByRole("button", { name: "All candidates" }));
  fireEvent.click(translation.getByRole("switch", { name: "Translate candidates" }));
  fireEvent.click(translation.getByRole("switch", { name: "Show pronunciation" }));
  await waitFor(() =>
    expect(vi.mocked(client.save).mock.lastCall?.[1]).toMatchObject({
      translation_target_language: "ja",
      candidate_translation_scope: "all",
      candidate_translations: false,
      candidate_pronunciation: true,
    }),
  );
});

test("鸿蒙二合一的候选译文语言保留桌面目录及第二语言字段", async () => {
  const client = { ...clientFor("harmony", false), candidateEnglishGloss: true };
  client.host = testHost({
    platform: "harmony",
    mobile_settings: false,
    panel_windows: true,
    english_suggestions: true,
  });
  vi.mocked(client.save).mockImplementation(async (revision, preferences) => ({
    ...initial,
    revision: revision + 1,
    preferences,
  }));
  render(<SettingsPage client={client} initialPage="expression" language="en" />);
  await settingsFormReady();
  expect(
    screen.getByText("Configure punctuation, candidate definitions, and translation services."),
  ).toBeTruthy();
  fireEvent.click(screen.getByRole("tab", { name: "Candidate definitions" }));
  const gloss = within(screen.getByRole("tabpanel", { name: "Candidate definitions" }));
  const language = within(gloss.getByRole("region", { name: "Languages and definitions" }));
  expect(language.getByRole("switch", { name: "English suggestions" })).toBeTruthy();
  const target = gloss.getByRole("combobox", { name: "Candidate translation target language" });
  expect(within(target).getByRole("option", { name: "Russian" })).toHaveProperty("value", "ru");
  const details = gloss.getByText("More options", { selector: "summary span" }).closest("details");
  if (!details) throw new Error("找不到第二种语言所在的更多选项");
  details.open = true;
  const secondary = gloss.getByRole("combobox", { name: "Candidate translation second language" });
  expect(within(secondary).getByRole("option", { name: "No second language" })).toHaveProperty(
    "value",
    "",
  );
  fireEvent.change(secondary, { target: { value: "ko" } });
  await waitFor(() =>
    expect(vi.mocked(client.save).mock.lastCall?.[1]).toMatchObject({
      translation_secondary_language: "ko",
    }),
  );
});

test("鸿蒙二合一在翻译服务页用英语配置腾讯云并保存原有字段", async () => {
  const client = clientFor("harmony", false);
  vi.mocked(client.load).mockResolvedValue({
    ...initial,
    preferences: {
      ...initial.preferences,
      tencent_tmt: { enabled: false, secret_id: "", secret_key: "", region: "ap-guangzhou" },
    },
  });
  vi.mocked(client.save).mockImplementation(async (revision, preferences) => ({
    ...initial,
    revision: revision + 1,
    preferences,
  }));
  const view = (language: "en" | "zh-CN") => (
    <SettingsPage client={client} initialPage="expression" language={language} />
  );
  const { rerender } = render(view("en"));
  await settingsFormReady();
  fireEvent.click(screen.getByRole("tab", { name: "Translation services" }));
  const services = within(screen.getByRole("tabpanel", { name: "Translation services" }));
  const select = services.getByRole("combobox", { name: "Candidate translation service" });
  expect(select).toHaveProperty("value", "none");
  expect(within(select).getByRole("option", { name: "No online service" })).toHaveProperty(
    "value",
    "none",
  );
  fireEvent.change(select, { target: { value: "tencent" } });
  const credential = within(
    services.getByRole("group", { name: "Tencent Cloud Machine Translation" }),
  );
  expect(credential.getByText(/Online translation requires a Tencent Cloud SecretId/)).toBeTruthy();
  fireEvent.change(credential.getByLabelText("Tencent Cloud SecretId"), {
    target: { value: "synthetic-id" },
  });
  const secret = credential.getByLabelText("Tencent Cloud SecretKey");
  expect(secret).toHaveProperty("type", "password");
  fireEvent.change(secret, { target: { value: "synthetic-key" } });
  const region = credential.getByLabelText("Tencent Cloud region");
  const details = region.closest("details");
  if (!details) throw new Error("找不到地域所在的更多选项");
  details.open = true;
  fireEvent.change(region, { target: { value: "test region" } });
  expect(
    credential.getByText("A region may contain only letters, digits, and hyphens."),
  ).toBeTruthy();

  rerender(view("zh-CN"));
  expect(screen.getByRole("tabpanel", { name: "翻译服务" })).toBeTruthy();
  expect(screen.getByLabelText("腾讯云地域")).toBe(region);
  expect(region).toHaveProperty("value", "test region");
  expect(details).toHaveProperty("open", true);
  expect(screen.getByText("地域只能包含字母、数字和连字符。")).toBeTruthy();
  expect(screen.getByLabelText("腾讯云 SecretKey")).toBe(secret);
  expect(secret).toHaveProperty("type", "password");
  expect(secret).toHaveProperty("value", "synthetic-key");

  fireEvent.change(region, { target: { value: "ap-singapore" } });
  await waitFor(() =>
    expect(vi.mocked(client.save).mock.lastCall?.[1].tencent_tmt).toEqual({
      enabled: true,
      secret_id: "synthetic-id",
      secret_key: "synthetic-key",
      region: "ap-singapore",
    }),
  );
  const saves = vi.mocked(client.save).mock.calls.length;
  rerender(view("en"));
  expect(screen.getByLabelText("Tencent Cloud region")).toHaveProperty("value", "ap-singapore");
  expect(client.save).toHaveBeenCalledTimes(saves);
});

test("鸿蒙二合一的自定义翻译与 NiuTrans 使用英文校验和原服务请求", async () => {
  const testApiCredential = vi.fn<NonNullable<SettingsClient["testApiCredential"]>>(async () => ({
    ok: true,
    message: "Synthetic credential accepted",
  }));
  const client = { ...clientFor("harmony", false), testApiCredential };
  client.host = testHost({
    platform: "harmony",
    mobile_settings: false,
    panel_windows: true,
    ai_generation: true,
  });
  vi.mocked(client.save).mockImplementation(async (revision, preferences) => ({
    ...initial,
    revision: revision + 1,
    preferences,
  }));
  const view = (language: "en" | "zh-CN") => (
    <SettingsPage client={client} initialPage="expression" language={language} />
  );
  const { rerender } = render(view("en"));
  await settingsFormReady();
  fireEvent.click(screen.getByRole("tab", { name: "Translation services" }));
  const services = within(screen.getByRole("tabpanel", { name: "Translation services" }));
  const select = services.getByRole("combobox", { name: "Candidate translation service" });
  fireEvent.change(select, { target: { value: "custom" } });
  const custom = within(services.getByRole("group", { name: "Custom translation service" }));
  const endpoint = custom.getByRole("textbox", { name: "Custom translation endpoint" });
  const testCustom = custom.getByRole("button", { name: "Test custom translation settings" });
  expect(testCustom).toHaveProperty("disabled", true);
  fireEvent.change(endpoint, { target: { value: "http://translation.example.test/v2" } });
  expect(custom.getByText(/Use HTTPS for remote translation services\./)).toBeTruthy();
  const deepL = "https://api-free.deepl.com/v2/translate";
  fireEvent.change(endpoint, { target: { value: deepL } });
  expect(custom.getByText(/Enter a DeepL Auth Key/)).toBeTruthy();
  expect(testCustom).toHaveProperty("disabled", true);
  rerender(view("zh-CN"));
  expect(screen.getByRole("textbox", { name: "自定义翻译 Endpoint" })).toBe(endpoint);
  expect(screen.getByText(/DeepL 官方 API 需要填写 Auth Key/)).toBeTruthy();
  expect(endpoint).toHaveProperty("value", deepL);
  expect(testApiCredential).not.toHaveBeenCalled();
  rerender(view("en"));
  const customKey = custom.getByLabelText("Custom translation API key");
  expect(customKey).toHaveProperty("type", "password");
  fireEvent.change(customKey, { target: { value: "synthetic-auth-key" } });
  fireEvent.click(testCustom);
  await waitFor(() =>
    expect(testApiCredential).toHaveBeenCalledExactlyOnceWith("translation.custom", {
      endpoint: deepL,
      api_key: "synthetic-auth-key",
    }),
  );
  expect(await custom.findByText("Synthetic credential accepted")).toBeTruthy();

  fireEvent.change(select, { target: { value: "niutrans" } });
  const niutrans = within(services.getByRole("group", { name: "NiuTrans" }));
  const testNiuTrans = niutrans.getByRole("button", { name: "Test NiuTrans settings" });
  expect(testNiuTrans).toHaveProperty("disabled", true);
  fireEvent.change(niutrans.getByRole("textbox", { name: "NiuTrans App ID" }), {
    target: { value: "synthetic-app-id" },
  });
  const niuKey = niutrans.getByLabelText("NiuTrans API Key");
  expect(niuKey).toHaveProperty("type", "password");
  fireEvent.change(niuKey, { target: { value: "synthetic-niu-key" } });
  fireEvent.click(testNiuTrans);
  await waitFor(() =>
    expect(testApiCredential).toHaveBeenLastCalledWith("translation.niutrans", {
      app_id: "synthetic-app-id",
      apikey: "synthetic-niu-key",
    }),
  );
  await waitFor(() =>
    expect(vi.mocked(client.save).mock.lastCall?.[1]).toMatchObject({
      niutrans: { enabled: true, app_id: "synthetic-app-id", apikey: "synthetic-niu-key" },
      custom_translation: { enabled: false, endpoint: deepL, api_key: "synthetic-auth-key" },
    }),
  );
  fireEvent.change(select, { target: { value: "ai" } });
  expect(services.getByRole("option", { name: /Not configured$/ })).toBeTruthy();
  expect(
    services.getByText("Enter an endpoint, token, and model in AI settings first."),
  ).toBeTruthy();
  expect(services.getByRole("button", { name: "Test AI translation settings" })).toHaveProperty(
    "disabled",
    true,
  );
  await waitFor(() => expect(vi.mocked(client.save).mock.lastCall?.[1].translation_ai).toBe(true));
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

test("语音服务配置切换语言时保留子页、密钥和展开状态", async () => {
  const client = clientFor("harmony", true);
  const preferences: Snapshot["preferences"] = {
    ...initial.preferences,
    voice_input: {
      enabled: true,
      asr_provider: "doubao",
      asr_token: "fixture-key",
      language: "",
    },
  };
  vi.mocked(client.load).mockResolvedValue({ ...initial, preferences });
  vi.mocked(client.save).mockImplementation(async (revision, next) => ({
    ...initial,
    revision: revision + 1,
    preferences: next,
  }));
  const native = { settingsLanguage: vi.fn().mockReturnValue("zh-CN") };
  function Host() {
    return (
      <SettingsPage
        client={client}
        initialPage="voice"
        language={useHarmonySettingsLanguage(native)}
      />
    );
  }
  render(<Host />);
  await settingsFormReady();
  fireEvent.click(screen.getByRole("button", { name: "服务配置" }));
  const dialog = screen.getByRole("dialog", { name: "服务配置" });
  const details = within(dialog)
    .getByText("更多选项", { selector: "summary span" })
    .closest("details");
  if (!details) throw new Error("找不到语音服务的更多选项");
  details.open = true;
  const initialLoads = vi.mocked(client.load).mock.calls.length;

  native.settingsLanguage.mockReturnValue("en-GB");
  act(() => window.dispatchEvent(new Event("focus")));
  expect(screen.getByRole("dialog", { name: "Service settings" })).toBe(dialog);
  expect(details.open).toBe(true);
  expect(within(details).getByRole("switch", { name: "Format numbers" })).toBeTruthy();
  const key = within(dialog).getByLabelText("Doubao API Key") as HTMLInputElement;
  expect(key.type).toBe("password");
  expect(key.value).toBe("fixture-key");
  fireEvent.click(within(dialog).getByRole("button", { name: "Show Doubao API Key" }));
  expect(key.type).toBe("text");
  fireEvent.click(within(dialog).getByRole("button", { name: "Hide Doubao API Key" }));
  expect(key.type).toBe("password");
  expect(client.save).not.toHaveBeenCalled();

  fireEvent.click(within(dialog).getByRole("button", { name: /^Streaming endpoint/ }));
  const picker = screen.getByRole("dialog", { name: "Streaming endpoint" });
  fireEvent.click(within(picker).getByRole("button", { name: "Whole sentence" }));
  await waitFor(() =>
    expect(client.save).toHaveBeenCalledWith(
      1,
      expect.objectContaining({
        voice_input: expect.objectContaining({
          asr_token: "fixture-key",
          asr_endpoint: "wss://openspeech.bytedance.com/api/v3/sauc/bigmodel_nostream",
        }),
      }),
    ),
  );

  native.settingsLanguage.mockReturnValue("zh-CN");
  act(() => window.dispatchEvent(new Event("focus")));
  expect(screen.getByRole("dialog", { name: "服务配置" })).toBe(dialog);
  expect(within(dialog).getByRole("button", { name: /^流式接口.*整句流式/ })).toBeTruthy();
  expect(client.load).toHaveBeenCalledTimes(initialLoads);
  expect(client.save).toHaveBeenCalledTimes(1);
});
