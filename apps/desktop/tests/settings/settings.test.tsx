// @vitest-environment jsdom
import { presentAccountName } from "../support/account-name";
import { testHost } from "../support/host";
import {
  findVisibleText,
  openVoiceServiceConfig,
  selectDictionaryTab,
  selectSettingsTab,
  settingsFormReady,
  saveSettingsNow,
} from "../support/settings-form";
import { afterEach, expect, test, vi } from "vitest";
import { StrictMode } from "react";
import { act, cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import minimizeIcon from "../../../../packages/ui/src/assets/minimize.svg";
import maximizeIcon from "../../../../packages/ui/src/assets/maximize.svg";
import restoreIcon from "../../../../packages/ui/src/assets/restore.svg";
import closeIcon from "../../../../packages/ui/src/assets/close.svg";
import keyboardCapability from "../../src-tauri/capabilities/keyboard.json";
import {
  aiProviderOptionsFor,
  CloudCandidatesPanel,
  CloudClipboardPanel,
  CloudDictionaryApplyPanel,
  CloudDictionaryCatalogPanel,
  CloudDictionaryFilesPanel,
  CloudDictionaryPanel,
  EmojiPanel,
  HandwritingPanel,
  KeyboardPanel,
  VoicePanel,
  SettingsPage,
  aiCredentialOrigin,
  aiProviderUpdate,
  type AiAssistantPreferences,
  type CustomSkinLibraryAction,
  type FloatingToolbarPreferences,
  type HostCapabilities,
  type Preferences,
  type SavedTouchKeyboardSkin,
  type SettingsClient,
  type UpdateCheckResult,
  type Snapshot,
  type TouchKeyboardSkinDesign,
  themeEntry,
} from "@msime/ui";
import { describeInstallerTrust } from "../../../../packages/ui/src/settings/update-manifest";
import { defaultFloatingToolbar } from "../../../../packages/ui/src/settings/floating-toolbar-defaults";
import { defaultShuangpinHelpcodeModes } from "../../../../packages/ui/src/settings/helpcode-preferences";
import { answerConfirm } from "../support/confirm";

afterEach(cleanup);

/**
 * Wait until the settings page has finished its initial load.
 *
 * Clicking a category in the sidebar before then is a race: the page is still resolving the
 * snapshot, and the selection it makes when that resolves replaces whatever was clicked. It
 * passes whenever the mocked load happens to settle first, and fails when the machine is busy
 * -- which is exactly the shape of a test that reports a product regression that is not there.
 */
async function settingsReady() {
  await settingsFormReady();
}

async function openInputSettings(tab?: string) {
  await settingsReady();
  fireEvent.click(screen.getByRole("button", { name: /^(输入|输入设置)$/ }));
  if (tab) selectSettingsTab(tab);
}

function deferred<T>() {
  let resolve!: (value: T) => void;
  const promise = new Promise<T>((accept) => {
    resolve = accept;
  });
  return { promise, resolve };
}

test("macOS voice shortcuts use native key names and space-lock semantics", async () => {
  render(
    <SettingsPage
      initialPage="voice"
      client={{
        load: async () => initial,
        save: vi.fn(),
        host: testHost({ platform: "macos" }),
      }}
    />,
  );
  await settingsReady();
  // 三个按住录音的组合键是一个选择；macOS 把空格锁定固定为开，不给开关。
  const hold = await screen.findByRole("combobox", { name: "按住录音" });
  expect(
    within(hold)
      .getAllByRole("option")
      .map((option) => option.textContent),
  ).toEqual(["右 Option", "右 Control+右 Option", "Control+Command", "不使用"]);
  expect(screen.queryByRole("switch", { name: "空格锁定语音" })).toBeNull();
  expect(screen.getByLabelText("Ctrl+F9 切换语音")).toBeTruthy();
  expect(screen.queryByRole("option", { name: "Ctrl+Win" })).toBeNull();
  expect(screen.getByText(/首次授权后请重新按键/)).toBeTruthy();
});

// The Windows host records while a modifier shortcut is held, the two-key chord takes the right Ctrl specifically, and Space locks a held recording. The labels used to read as toggles on a plain Ctrl.
test("Windows voice shortcuts describe hold-to-record, the right Ctrl chord and space lock", async () => {
  render(
    <SettingsPage
      initialPage="voice"
      client={{
        load: async () => initial,
        save: vi.fn(),
        host: testHost({ platform: "windows" }),
      }}
    />,
  );
  await settingsReady();
  const hold = await screen.findByRole("combobox", { name: "长按录音" });
  expect(
    within(hold)
      .getAllByRole("option")
      .map((option) => option.textContent),
  ).toEqual(["右 Alt", "右 Ctrl+右 Alt", "Ctrl+Win", "不使用"]);
  // Windows 的 TSF 宿主把空格锁定固定为开（`voice_space_lock_switch` 为 false），不给开关；说明里照旧写着按空格锁定。
  expect(screen.queryByRole("switch", { name: "长按录音时按空格锁定" })).toBeNull();
  expect(screen.getByLabelText("Ctrl+F9 切换语音")).toBeTruthy();
  expect(screen.queryByRole("combobox", { name: "切换语音" })).toBeNull();
  expect(screen.getByText(/按住期间按空格锁定录音/)).toBeTruthy();
});

// Both Linux hosts (IBus ClientEngine voice_hotkey, Fcitx5 FcitxEngine) record while a modifier shortcut is held and lock on Space, as Windows does. Only IBus requires the right Ctrl in the two-key chord; Fcitx5 also accepts left Ctrl+Right Alt and stops only when Right Alt or Right Ctrl is released, but the right-Ctrl label is true on both. The labels used to read 切换语音, a toggle, which only Ctrl+F9 is.
test("Linux voice shortcuts describe hold-to-record like Windows and keep Ctrl+F9 a toggle", async () => {
  render(
    <SettingsPage
      initialPage="voice"
      client={{
        load: async () => initial,
        save: vi.fn(),
        host: testHost({ platform: "linux", panel_windows: true }),
      }}
    />,
  );
  await settingsReady();
  const hold = await screen.findByRole("combobox", { name: "长按录音" });
  expect(within(hold).getByRole("option", { name: "右 Ctrl+右 Alt" })).toBeTruthy();
  // IBus 和 Fcitx5 都把空格锁定固定为开，不给开关。
  expect(screen.queryByRole("switch", { name: "长按录音时按空格锁定" })).toBeNull();
  expect(screen.getByLabelText("Ctrl+F9 切换语音")).toBeTruthy();
  expect(screen.queryByRole("combobox", { name: "切换语音" })).toBeNull();
  expect(screen.queryByRole("switch", { name: "空格锁定语音" })).toBeNull();
  expect(screen.getByText(/长按快捷键录音，松开结束/)).toBeTruthy();
  expect(screen.getByText(/没有 provider 时快捷键不会拦截编辑器输入/)).toBeTruthy();
  expect(screen.queryByText(/切换语音录音/)).toBeNull();
});

test("macOS exposes the non-activating input-mode HUD preference", async () => {
  const save = vi.fn().mockImplementation(async (_revision, preferences) => ({
    ...initial,
    revision: 8,
    preferences,
  }));
  render(
    <SettingsPage
      client={{
        load: async () => initial,
        save,
        // 中英文切换提示在所有平台都放在输入页「中英文」组，macOS 也不例外。
        host: testHost({ platform: "macos", mode_switch_shortcuts: true }),
      }}
    />,
  );
  await openInputSettings("中英文");
  const toggle = screen.getByRole("switch", {
    name: "中英文切换提示",
  }) as HTMLInputElement;
  expect(toggle.checked).toBe(true);
  fireEvent.click(toggle);
  saveSettingsNow();
  await screen.findByText("已保存");
  expect(save).toHaveBeenCalledWith(7, expect.objectContaining({ input_mode_hud: false }));
});

test("macOS offers the menu bar input mode status item, off by default", async () => {
  const save = vi.fn().mockImplementation(async (_revision, preferences) => ({
    ...initial,
    revision: 8,
    preferences,
  }));
  render(
    <SettingsPage
      client={{
        load: async () => initial,
        save,
        host: testHost({ platform: "macos" }),
      }}
    />,
  );
  await openInputSettings("中英文");
  // 状态项和切换提示同在「中英文」组；缺字段的文档读成关闭，和 Rust 的默认值一致。
  const toggle = screen.getByRole("switch", { name: "菜单栏显示中/英状态" }) as HTMLInputElement;
  expect(toggle.checked).toBe(false);
  fireEvent.click(toggle);
  saveSettingsNow();
  await screen.findByText("已保存");
  expect(save).toHaveBeenCalledWith(7, expect.objectContaining({ input_mode_status_item: true }));
});

test("Wubi unique-candidate auto-commit is a shared preference on every host", async () => {
  const wubiInitial = {
    ...initial,
    preferences: {
      ...initial.preferences,
      scheme: "wubi" as const,
      wubi_auto_commit_unique: true,
    },
  };
  const save = vi.fn().mockImplementation(async (_revision, preferences) => ({
    ...wubiInitial,
    revision: 8,
    preferences,
  }));
  for (const platform of ["macos", "windows"] as const) {
    save.mockClear();
    const mounted = render(
      <SettingsPage
        client={{ load: async () => wubiInitial, save, host: testHost({ platform }) }}
      />,
    );
    await openInputSettings();
    const toggle = (await screen.findByRole("switch", {
      name: "五笔四码唯一候选自动上屏",
    })) as HTMLInputElement;
    expect(toggle.checked).toBe(true);
    fireEvent.click(toggle);
    saveSettingsNow();
    await screen.findByText("已保存");
    expect(save).toHaveBeenCalledWith(
      7,
      expect.objectContaining({ wubi_auto_commit_unique: false }),
    );
    mounted.unmount();
  }
});

test("titlebar sits above the shared sidebar and content body", async () => {
  const mounted = render(
    <SettingsPage
      client={{
        load: async () => initial,
        save: vi.fn(),
        windowControl: vi.fn().mockResolvedValue(undefined),
      }}
    />,
  );
  await settingsFormReady();
  const body = mounted.container.querySelector("[data-settings-body]")!;
  expect(body.contains(screen.getByRole("navigation", { name: "设置分类" }))).toBe(true);
  expect(body.contains(screen.getByRole("main"))).toBe(true);
  expect(body.contains(screen.getByRole("banner", { name: "窗口控制" }))).toBe(false);
  expect(body.previousElementSibling).toBe(screen.getByRole("banner", { name: "窗口控制" }));
  expect(screen.getByRole("button", { name: "关闭" }).classList.contains("window-close")).toBe(
    true,
  );
  expect(
    within(screen.getByRole("banner", { name: "窗口控制" })).getByText("水杉输入法").textContent,
  ).toBe("水杉输入法");
});

test("Android fuzzy-pinyin settings preserve rules while disabled and reset explicitly", async () => {
  const save = vi.fn().mockResolvedValue(initial);
  render(<SettingsPage client={{ load: async () => initial, save, fuzzyPinyin: true }} />);
  await settingsFormReady();
  fireEvent.click(screen.getByRole("button", { name: /^(输入|输入设置)$/ }));
  selectSettingsTab("进阶");
  const enabled = screen.getByRole("switch", { name: "启用模糊音" }) as HTMLInputElement;
  // 总开关关着时规则列表收起，只留总开关。
  expect(enabled.checked).toBe(false);
  expect(screen.queryByRole("checkbox", { name: "模糊音规则 z-zh" })).toBeNull();
  fireEvent.click(enabled);
  const rule = screen.getByRole("checkbox", { name: "模糊音规则 z-zh" }) as HTMLInputElement;
  expect(rule.checked).toBe(true);
  fireEvent.click(rule);
  expect(rule.checked).toBe(false);
  fireEvent.click(rule);
  expect(rule.checked).toBe(true);
  fireEvent.click(enabled);
  expect(screen.queryByRole("checkbox", { name: "模糊音规则 z-zh" })).toBeNull();
  // 关掉再打开，之前选的规则原样还在。
  fireEvent.click(enabled);
  expect(rule.checked).toBe(true);
  expect(rule.disabled).toBe(false);
  fireEvent.click(screen.getByRole("button", { name: "重置模糊音配置" }));
  expect((await screen.findByRole("alertdialog")).textContent).toContain("所有模糊音规则会被清空");
  await answerConfirm("confirm");
  expect(enabled.checked).toBe(false);
  expect(rule.checked).toBe(false);
});

test("Android fuzzy-pinyin first enable seeds every rule once", async () => {
  const save = vi.fn().mockImplementation(async (_revision, preferences) => ({
    ...initial,
    revision: 8,
    preferences,
  }));
  render(<SettingsPage client={{ load: async () => initial, save, fuzzyPinyin: true }} />);
  await openInputSettings("进阶");
  const enabled = screen.getByRole("switch", { name: "启用模糊音" }) as HTMLInputElement;
  fireEvent.click(enabled);
  for (const id of [
    "z-zh",
    "c-ch",
    "s-sh",
    "n-l",
    "f-h",
    "r-l",
    "an-ang",
    "en-eng",
    "in-ing",
    "ian-iang",
    "uan-uang",
    "un-ong",
  ]) {
    expect(
      (screen.getByRole("checkbox", { name: `模糊音规则 ${id}` }) as HTMLInputElement).checked,
    ).toBe(true);
  }
  saveSettingsNow();
  await screen.findByText("已保存");
  expect(save).toHaveBeenCalledWith(
    7,
    expect.objectContaining({
      fuzzy_pinyin: {
        enabled: true,
        rules: [
          "z-zh",
          "c-ch",
          "s-sh",
          "n-l",
          "f-h",
          "r-l",
          "an-ang",
          "en-eng",
          "in-ing",
          "ian-iang",
          "uan-uang",
          "un-ong",
        ],
        seeded: true,
      },
    }),
  );
});

const touchSchemeLabels = [
  "全拼 26 键",
  "全拼 9 键",
  "小鹤双拼",
  "自然码双拼",
  "微软双拼",
  "首道双拼",
  "86 五笔",
  "日语 9 键",
  "日语 26 键",
  "手写",
  "韩语 26 键",
];
const touchSchemeIds = [
  "quanpin",
  "nine_key",
  "xiaohe",
  "ziranma",
  "microsoft",
  "shoudao",
  "wubi",
  "japanese_nine_key",
  "japanese",
  "handwriting",
  "korean",
];

test("Android touch schemes follow Apple order and stay absent on hosts without the capability", async () => {
  const enabled = render(
    <SettingsPage
      client={{ load: async () => initial, save: vi.fn(), touchKeyboardSchemes: true }}
    />,
  );
  await openInputSettings();
  const group = screen.getByRole("group", { name: "输入方案" });
  expect(
    within(group)
      .getAllByRole("button")
      .filter((button) => !button.hasAttribute("data-info-tip"))
      .map((button) => button.textContent?.replace("✓", "")),
  ).toEqual([...touchSchemeLabels, "全拼 14 键", "九键双拼", "全拼 18 键"]);
  // 高情商回复是键盘工具栏上的工具，不是输入方案。
  expect(within(group).queryByText("高情商回复")).toBeNull();
  expect(within(group).getAllByRole("switch")).toHaveLength(14);
  // 全拼 14 键、九键双拼与全拼 18 键追加在原有列表后，默认不启用。
  expect(
    (screen.getByRole("switch", { name: "显示输入方案 全拼 14 键" }) as HTMLInputElement).checked,
  ).toBe(false);
  expect(
    (screen.getByRole("switch", { name: "显示输入方案 九键双拼" }) as HTMLInputElement).checked,
  ).toBe(false);
  enabled.unmount();
  render(<SettingsPage client={{ load: async () => initial, save: vi.fn() }} />);
  await openInputSettings();
  expect(screen.queryByRole("switch", { name: "显示输入方案 全拼 26 键" })).toBeNull();
});

test("touch hosts offering Cantonese, Zhuyin, Vietnamese, Tibetan and Stroke list their touch schemes last and off", async () => {
  const host = testHost({
    platform: "android",
    input_schemes: [
      "quanpin",
      "shuangpin",
      "wubi",
      "japanese",
      "korean",
      "cantonese",
      "zhuyin",
      "vietnamese",
      "tibetan",
      "stroke",
    ],
  });
  render(
    <SettingsPage
      client={{ load: async () => initial, save: vi.fn(), touchKeyboardSchemes: true, host }}
    />,
  );
  await openInputSettings();
  const group = screen.getByRole("group", { name: "输入方案" });
  expect(
    within(group)
      .getAllByRole("button")
      .filter((button) => !button.hasAttribute("data-info-tip"))
      .map((button) => button.textContent?.replace("✓", "")),
  ).toEqual([
    ...touchSchemeLabels,
    "粤拼 26 键",
    "大千注音",
    "越南语 26 键",
    "藏文 26 键",
    "笔画",
    "注音 9 键",
    "全拼 14 键",
    "九键双拼",
    "全拼 18 键",
    "粤语双拼",
  ]);
  expect(within(group).getAllByRole("switch")).toHaveLength(21);
  for (const label of [
    "粤拼 26 键",
    "粤语双拼",
    "大千注音",
    "越南语 26 键",
    "藏文 26 键",
    "笔画",
    "注音 9 键",
  ]) {
    expect(
      (screen.getByRole("switch", { name: `显示输入方案 ${label}` }) as HTMLInputElement).checked,
    ).toBe(false);
  }
});

test("a touch host without the Cantonese dictionary does not list the Cantonese touch scheme", async () => {
  const host = testHost({
    platform: "ios",
    input_schemes: ["quanpin", "shuangpin", "wubi", "japanese", "korean", "zhuyin", "vietnamese"],
  });
  render(
    <SettingsPage
      client={{ load: async () => initial, save: vi.fn(), touchKeyboardSchemes: true, host }}
    />,
  );
  await openInputSettings();
  expect(screen.queryByRole("switch", { name: "显示输入方案 粤拼 26 键" })).toBeNull();
  // 粤语双拼用同一份粤拼词典，和粤拼一起隐藏。
  expect(screen.queryByRole("switch", { name: "显示输入方案 粤语双拼" })).toBeNull();
  expect(screen.queryByRole("switch", { name: "显示输入方案 笔画" })).toBeNull();
  expect(screen.getByRole("switch", { name: "显示输入方案 大千注音" })).toBeTruthy();
  // 宿主没有列出藏文时也不显示藏文触屏键盘。
  expect(screen.queryByRole("switch", { name: "显示输入方案 藏文 26 键" })).toBeNull();
});

test("offline candidate gloss is host-enabled, defaults off and persists", async () => {
  const save = vi.fn().mockImplementation(async (_revision, preferences) => ({
    ...initial,
    revision: 8,
    preferences,
  }));
  const enabled = render(
    <SettingsPage client={{ load: async () => initial, save, candidateEnglishGloss: true }} />,
  );
  fireEvent.click(await screen.findByRole("button", { name: /^(标点与翻译|标点翻译)$/ }));
  selectSettingsTab("候选释义");
  const toggle = screen.getByRole("switch", { name: "显示英文释义" }) as HTMLInputElement;
  expect(toggle.checked).toBe(false);
  expect(screen.getByText(/释义来自随键盘打包的离线词库，不联网/)).toBeDefined();
  fireEvent.click(toggle);
  saveSettingsNow();
  await screen.findByText("已保存");
  expect(save).toHaveBeenCalledWith(7, {
    ...initial.preferences,
    candidate_english_gloss: true,
  });
  enabled.unmount();
  render(<SettingsPage client={{ load: async () => initial, save: vi.fn() }} />);
  fireEvent.click(await screen.findByRole("button", { name: /^(标点与翻译|标点翻译)$/ }));
  selectSettingsTab("候选释义");
  expect(screen.queryByRole("switch", { name: "显示英文释义" })).toBeNull();
});

test("candidate pronunciation is host-enabled, defaults off, persists and needs a gloss", async () => {
  const save = vi.fn().mockImplementation(async (_revision, preferences) => ({
    ...initial,
    revision: 8,
    preferences,
  }));
  const enabled = render(
    <SettingsPage
      client={{
        load: async () => initial,
        save,
        candidateEnglishGloss: true,
        candidatePronunciation: true,
      }}
    />,
  );
  fireEvent.click(await screen.findByRole("button", { name: /^(标点与翻译|标点翻译)$/ }));
  selectSettingsTab("候选释义");
  const toggle = screen.getByRole("switch", { name: "显示读音" }) as HTMLInputElement;
  expect(toggle.checked).toBe(false);
  expect(screen.getByText(/英文释义给音标，日文和韩文释义给罗马音/)).toBeDefined();
  fireEvent.click(toggle);
  saveSettingsNow();
  await screen.findByText("已保存");
  expect(save).toHaveBeenCalledWith(7, {
    ...initial.preferences,
    candidate_pronunciation: true,
  });
  enabled.unmount();

  // With every gloss source off there is nothing to read, so the row is not shown at all; the stored value stays as it was.
  const glossless = {
    ...initial,
    preferences: {
      ...initial.preferences,
      candidate_translations: false,
      candidate_english_gloss: false,
      candidate_pronunciation: true,
    },
  };
  const disabled = render(
    <SettingsPage
      client={{
        load: async () => glossless,
        save: vi.fn(),
        candidateEnglishGloss: true,
        candidatePronunciation: true,
      }}
    />,
  );
  fireEvent.click(await screen.findByRole("button", { name: /^(标点与翻译|标点翻译)$/ }));
  selectSettingsTab("候选释义");
  expect(screen.queryByRole("switch", { name: "显示读音" })).toBeNull();
  // 打开任一释义来源后，它作为释义的子行出现在目标语言之后，已存的值原样显示。
  fireEvent.click(screen.getByRole("switch", { name: "显示英文释义" }));
  const reading = screen.getByRole("switch", { name: "显示读音" }) as HTMLInputElement;
  expect(reading.checked).toBe(true);
  const controls = Array.from(document.querySelectorAll("input, select"));
  expect(controls.indexOf(reading)).toBe(
    controls.indexOf(screen.getByRole("combobox", { name: "候选词翻译目标语言" })) + 1,
  );
  disabled.unmount();

  render(
    <SettingsPage
      client={{ load: async () => initial, save: vi.fn(), candidateEnglishGloss: true }}
    />,
  );
  fireEvent.click(await screen.findByRole("button", { name: /^(标点与翻译|标点翻译)$/ }));
  selectSettingsTab("候选释义");
  expect(screen.queryByRole("switch", { name: "显示读音" })).toBeNull();
});

test("Windows describes candidate pronunciation for English and Japanese glosses", async () => {
  render(
    <SettingsPage
      client={{
        load: async () => initial,
        save: vi.fn(),
        candidateEnglishGloss: true,
        candidatePronunciation: true,
        host: testHost({ platform: "windows" }),
      }}
    />,
  );
  fireEvent.click(await screen.findByRole("button", { name: /^(标点与翻译|标点翻译)$/ }));
  selectSettingsTab("候选释义");
  expect(screen.getByRole("switch", { name: "显示读音" })).toBeDefined();
  expect(screen.getByText(/英文释义给音标，日文和韩文释义给罗马音/)).toBeDefined();
});

test("HarmonyOS phones offer English pronunciations under the gloss switch, without romaji", async () => {
  const save = vi.fn().mockImplementation(async (_revision, preferences) => ({
    ...initial,
    revision: 8,
    preferences,
  }));
  render(
    <SettingsPage
      client={{
        load: async () => initial,
        save,
        candidateEnglishGloss: true,
        candidatePronunciation: true,
        host: testHost({ platform: "harmony", mobile_settings: true }),
      }}
    />,
  );
  await openInputSettings();
  // 鸿蒙的读音都来自随包的离线词表，日文罗马音不由系统生成。
  const toggle = screen.getByRole("switch", { name: "显示读音" }) as HTMLInputElement;
  expect(toggle.checked).toBe(false);
  expect(screen.queryByRole("switch", { name: "显示英文音标" })).toBeNull();
  expect(screen.getByText(/在英文候选和释义下面标出读音/)).toBeDefined();
  expect(screen.queryByText(/罗马音由系统生成/)).toBeNull();
  fireEvent.click(toggle);
  saveSettingsNow();
  await screen.findByText("已保存");
  expect(save).toHaveBeenCalledWith(7, expect.objectContaining({ candidate_pronunciation: true }));
});

test("HarmonyOS keeps the English pronunciation switch with every gloss source off", async () => {
  // 鸿蒙键盘给英文候选标音标不看释义开关，关掉释义以后这一行仍在，用户还能把音标关掉。
  const glossless = {
    ...initial,
    preferences: {
      ...initial.preferences,
      candidate_translations: false,
      candidate_english_gloss: false,
      candidate_pronunciation: true,
    },
  };
  const phone = render(
    <SettingsPage
      client={{
        load: async () => glossless,
        save: vi.fn(),
        candidateEnglishGloss: true,
        candidatePronunciation: true,
        host: testHost({ platform: "harmony", mobile_settings: true }),
      }}
    />,
  );
  await openInputSettings();
  const phoneToggle = screen.getByRole("switch", { name: "显示读音" }) as HTMLInputElement;
  expect(phoneToggle.checked).toBe(true);
  expect(screen.getByText(/英文候选不用打开释义也会标出/)).toBeDefined();
  expect(screen.queryByText(/需要先打开释义/)).toBeNull();
  phone.unmount();

  // 2in1 的设置页走表达页的「候选释义」分类，说明同样是随包的离线词表，不提系统生成的罗马音。
  render(
    <SettingsPage
      client={{
        load: async () => glossless,
        save: vi.fn(),
        candidateEnglishGloss: true,
        candidatePronunciation: true,
        host: testHost({ platform: "harmony", mobile_settings: false }),
      }}
    />,
  );
  fireEvent.click(await screen.findByRole("button", { name: /^(标点与翻译|标点翻译)$/ }));
  selectSettingsTab("候选释义");
  const tabletToggle = screen.getByRole("switch", { name: "显示读音" }) as HTMLInputElement;
  expect(tabletToggle.checked).toBe(true);
  expect(screen.queryByRole("switch", { name: "显示英文音标" })).toBeNull();
  expect(screen.getByText(/在英文候选和释义下面标出读音/)).toBeDefined();
  expect(screen.queryByText(/罗马音由系统生成/)).toBeNull();
});

test("Android English suggestions default on and persist independently", async () => {
  const save = vi.fn().mockImplementation(async (_revision, preferences) => ({
    ...initial,
    revision: 8,
    preferences,
  }));
  render(
    <SettingsPage
      client={{
        load: async () => initial,
        save,
        host: testHost({ platform: "android" }),
      }}
    />,
  );
  fireEvent.click(await screen.findByRole("button", { name: "表达" }));
  const toggle = screen.getByRole("switch", { name: "英文建议" }) as HTMLInputElement;
  expect(toggle.checked).toBe(true);
  expect(screen.getByText(/英文 26 键直接输入时/)).toBeDefined();
  fireEvent.click(toggle);
  saveSettingsNow();
  await screen.findByText("已保存");
  expect(save).toHaveBeenCalledWith(7, expect.objectContaining({ english_suggestions: false }));
});

test("Linux can expose the shared offline candidate gloss setting", async () => {
  render(
    <SettingsPage
      client={{
        load: async () => initial,
        save: vi.fn(),
        host: testHost({ platform: "linux" }),
        candidateEnglishGloss: true,
      }}
    />,
  );
  fireEvent.click(await screen.findByRole("button", { name: /^(标点与翻译|标点翻译)$/ }));
  selectSettingsTab("候选释义");
  expect(screen.getByRole("switch", { name: "显示英文释义" })).toBeTruthy();
});

test("iOS exposes the shared offline candidate gloss setting", async () => {
  const save = vi.fn().mockImplementation(async (_revision, preferences) => ({
    ...initial,
    revision: 8,
    preferences,
  }));
  const openExternalUrl = vi.fn().mockResolvedValue(undefined);
  render(
    <SettingsPage
      client={{
        load: async () => initial,
        save,
        openExternalUrl,
        host: testHost({ platform: "ios" }),
        candidateEnglishGloss: true,
      }}
    />,
  );
  fireEvent.click(await screen.findByRole("button", { name: "手写输入" }));
  // 每个平台只有一组：开启步骤、隐私说明和 SDK 隐私行都在这一组里，隐私文案只出现一次。
  const handwriting = screen.getByRole("group", { name: "手写输入" });
  expect(
    [...handwriting.querySelectorAll("[data-group-title]")].map((node) => node.textContent),
  ).toEqual(["iOS 键盘手写"]);
  expect(within(handwriting).getAllByText(/笔迹和识别结果不会上传/)).toHaveLength(1);
  expect(screen.getByText(/首次在键盘中使用手写时下载中文模型/)).toBeDefined();
  fireEvent.click(screen.getByRole("button", { name: "手写 SDK 隐私说明" }));
  await waitFor(() =>
    expect(openExternalUrl).toHaveBeenCalledWith("https://developers.google.com/ml-kit/terms"),
  );
  fireEvent.click(screen.getByRole("button", { name: "表达" }));
  const toggle = screen.getByRole("switch", { name: "显示英文释义" }) as HTMLInputElement;
  expect(toggle.checked).toBe(false);
  fireEvent.click(toggle);
  saveSettingsNow();
  await screen.findByText("已保存");
  expect(save).toHaveBeenCalledWith(7, expect.objectContaining({ candidate_english_gloss: true }));
});

test("Android exposes handwriting model privacy and system settings", async () => {
  const openExternalUrl = vi.fn().mockResolvedValue(undefined);
  const openSystemKeyboardSettings = vi.fn().mockResolvedValue(undefined);
  render(
    <SettingsPage
      client={{
        load: async () => initial,
        save: vi.fn(),
        openExternalUrl,
        openSystemKeyboardSettings,
        host: testHost({ platform: "android" }),
      }}
    />,
  );
  fireEvent.click(await screen.findByRole("button", { name: "手写输入" }));
  expect(screen.getByText(/Android 键盘中切换到手写时/)).toBeDefined();
  fireEvent.click(screen.getByRole("button", { name: "手写 SDK 隐私说明" }));
  await waitFor(() =>
    expect(openExternalUrl).toHaveBeenCalledWith("https://developers.google.com/ml-kit/terms"),
  );
  expect(screen.getByText("Android 键盘手写")).toBeDefined();
  expect(screen.getByText(/Android 系统输入法设置中启用水杉键盘/)).toBeDefined();
  fireEvent.click(screen.getByRole("button", { name: "打开系统输入法设置" }));
  expect(openSystemKeyboardSettings).toHaveBeenCalledTimes(1);
  expect(screen.queryByRole("button", { name: "打开手写识别板" })).toBeNull();
});

test("mobile input settings expose the keyboard AI entry", async () => {
  render(
    <SettingsPage
      client={{
        load: async () => initial,
        save: vi.fn(),
        host: testHost({ platform: "android" }),
      }}
    />,
  );
  fireEvent.click(await screen.findByRole("button", { name: "表达" }));
  expect(screen.getByText(/点键盘工具栏上的回复/)).toBeDefined();
  fireEvent.click(screen.getByRole("button", { name: "配置键盘 AI" }));
  expect(await screen.findByText("启用 AI 辅助")).toBeDefined();
});

test("Android touch scheme selection, fallback, last-visible guard and save payload match Apple", async () => {
  const save = vi.fn().mockImplementation(async (_revision, preferences) => ({
    ...initial,
    revision: 8,
    preferences,
  }));
  render(<SettingsPage client={{ load: async () => initial, save, touchKeyboardSchemes: true }} />);
  await openInputSettings();
  fireEvent.click(screen.getByRole("button", { name: "设为当前输入方案 全拼 9 键" }));
  expect(
    screen.getByRole("button", { name: "设为当前输入方案 全拼 9 键" }).getAttribute("aria-pressed"),
  ).toBe("true");
  fireEvent.click(screen.getByRole("switch", { name: "显示输入方案 全拼 9 键" }));
  expect(
    screen
      .getByRole("button", { name: "设为当前输入方案 全拼 26 键" })
      .getAttribute("aria-pressed"),
  ).toBe("true");
  const last = screen.getByRole("switch", {
    name: "显示输入方案 全拼 26 键",
  }) as HTMLInputElement;
  for (const toggle of screen.getAllByRole("switch") as HTMLInputElement[]) {
    if (toggle === last) continue;
    if (toggle.checked) fireEvent.click(toggle);
  }
  expect(last.checked).toBe(true);
  expect(last.disabled).toBe(true);
  saveSettingsNow();
  await screen.findByText("已保存");
  expect(save).toHaveBeenCalledWith(
    7,
    expect.objectContaining({
      scheme: "quanpin",
      last_chinese_scheme: "quanpin",
      touch_keyboard_layout: "twenty_six_key",
      touch_keyboard_schemes: { enabled: ["quanpin"], selected: "quanpin" },
    }),
  );
});

test("Android selecting nine-key saves the shared selected scheme and matching engine layout", async () => {
  const save = vi.fn().mockImplementation(async (_revision, preferences) => ({
    ...initial,
    revision: 8,
    preferences,
  }));
  render(<SettingsPage client={{ load: async () => initial, save, touchKeyboardSchemes: true }} />);
  await openInputSettings();
  fireEvent.click(screen.getByRole("button", { name: "设为当前输入方案 全拼 9 键" }));
  saveSettingsNow();
  await screen.findByText("已保存");
  expect(save).toHaveBeenCalledWith(
    7,
    expect.objectContaining({
      scheme: "quanpin",
      touch_keyboard_layout: "nine_key",
      touch_keyboard_schemes: { enabled: touchSchemeIds, selected: "nine_key" },
    }),
  );
});

test("Android touch schemes display the first enabled fallback for a valid selection-less snapshot", async () => {
  const snapshot = {
    ...initial,
    preferences: { ...initial.preferences, touch_keyboard_schemes: { enabled: ["wubi" as const] } },
  };
  render(
    <SettingsPage
      client={{ load: async () => snapshot, save: vi.fn(), touchKeyboardSchemes: true }}
    />,
  );
  await openInputSettings();
  expect(
    screen.getByRole("button", { name: "设为当前输入方案 86 五笔" }).getAttribute("aria-pressed"),
  ).toBe("true");
  expect(
    (screen.getByRole("switch", { name: "显示输入方案 86 五笔" }) as HTMLInputElement).disabled,
  ).toBe(true);
});

test("the touch Wubi keyboard is titled by the Wubi profile, which stays selectable", async () => {
  const snapshot = {
    ...initial,
    preferences: {
      ...initial.preferences,
      wubi_profile: "wubi98" as const,
      touch_keyboard_schemes: { enabled: ["quanpin" as const, "wubi" as const] },
    },
  };
  const onSave = vi.fn(async (revision: number, preferences: Snapshot["preferences"]) => ({
    ...snapshot,
    revision: revision + 1,
    preferences,
  }));
  render(
    <SettingsPage
      client={{ load: async () => snapshot, save: onSave, touchKeyboardSchemes: true }}
    />,
  );
  await openInputSettings();
  expect(screen.getByRole("button", { name: "设为当前输入方案 98 五笔" })).toBeDefined();
  expect(screen.queryByRole("button", { name: "设为当前输入方案 86 五笔" })).toBeNull();
  fireEvent.change(screen.getByRole("combobox", { name: "五笔方案" }), {
    target: { value: "wubi86" },
  });
  expect(screen.getByRole("button", { name: "设为当前输入方案 86 五笔" })).toBeDefined();
  saveSettingsNow();
  await screen.findByText("已保存");
  expect(onSave).toHaveBeenCalledWith(7, expect.objectContaining({ wubi_profile: "wubi86" }));
});

test("window SVGs follow host state and retain accessible controls", async () => {
  let publish: (maximized: boolean) => void = () => {};
  const windowControl = vi.fn().mockResolvedValue(undefined);
  render(
    <SettingsPage
      client={{
        load: async () => initial,
        save: vi.fn(),
        windowControl,
        onWindowStateChanged: async (listener) => {
          publish = listener;
          return () => {};
        },
      }}
    />,
  );
  await settingsFormReady();
  function icon(label: string, source: string) {
    const button = screen.getByRole("button", { name: label });
    const img = button.querySelector("img")!;
    expect(img).not.toBeNull();
    expect(img.getAttribute("src")).toBe(source);
    expect(img.alt).toBe("");
    expect(img.draggable).toBe(false);
    // The glyph ships white and is inverted on a light theme; that is the contract, not a class name.
    expect(img.className).toContain("light-theme:[filter:invert(1)_brightness(0.2)]");
    expect(img.className).toContain("object-contain");
    expect(button.textContent).toBe("");
    return button;
  }
  fireEvent.click(icon("最小化", minimizeIcon));
  expect(windowControl).toHaveBeenLastCalledWith("minimize");
  fireEvent.click(icon("最大化", maximizeIcon));
  expect(windowControl).toHaveBeenLastCalledWith("maximize");
  act(() => publish(true));
  expect(screen.queryByRole("button", { name: "最大化" })).toBeNull();
  fireEvent.click(icon("还原", restoreIcon));
  expect(windowControl).toHaveBeenLastCalledWith("restore");
  act(() => publish(false));
  expect(screen.queryByRole("button", { name: "还原" })).toBeNull();
  icon("最大化", maximizeIcon);
  fireEvent.click(icon("关闭", closeIcon));
  expect(windowControl).toHaveBeenLastCalledWith("close");
});

test("resize starts on edge press, not pointer movement", async () => {
  const resizeWindow = vi.fn().mockResolvedValue(undefined);
  const mounted = render(
    <SettingsPage client={{ load: async () => initial, save: vi.fn(), resizeWindow }} />,
  );
  await settingsFormReady();
  const shell = mounted.container.querySelector("[data-settings-shell]")!;
  vi.spyOn(shell, "getBoundingClientRect").mockReturnValue({
    left: 0,
    top: 0,
    right: 800,
    bottom: 600,
    width: 800,
    height: 600,
    x: 0,
    y: 0,
    toJSON() {},
  });
  fireEvent(
    shell,
    new MouseEvent("pointermove", { bubbles: true, buttons: 1, clientX: 1, clientY: 1 }),
  );
  expect(resizeWindow).not.toHaveBeenCalled();
  fireEvent(
    shell,
    new MouseEvent("pointerdown", { bubbles: true, button: 0, clientX: 799, clientY: 599 }),
  );
  expect(resizeWindow).toHaveBeenCalledWith("se");
  fireEvent(
    shell,
    new MouseEvent("pointerdown", { bubbles: true, button: 2, clientX: 1, clientY: 1 }),
  );
  expect(resizeWindow).toHaveBeenCalledTimes(1);
});

function titlebarPointer(
  target: Element,
  type: string,
  x: number,
  y: number,
  detail = 1,
  buttons = 1,
) {
  fireEvent(
    target,
    new MouseEvent(type, { bubbles: true, button: 0, buttons, clientX: x, clientY: y, detail }),
  );
}

test("titlebar drag waits for upstream two-pixel threshold and starts only once", async () => {
  const beginWindowDrag = vi.fn().mockResolvedValue(undefined);
  render(<SettingsPage client={{ load: async () => initial, save: vi.fn(), beginWindowDrag }} />);
  await settingsFormReady();
  const titlebar = screen.getByRole("banner", { name: "窗口控制" });
  titlebarPointer(titlebar, "pointerdown", 100, 16);
  expect(beginWindowDrag).not.toHaveBeenCalled();
  titlebarPointer(titlebar, "pointermove", 101, 16);
  expect(beginWindowDrag).not.toHaveBeenCalled();
  titlebarPointer(titlebar, "pointermove", 101, 17);
  expect(beginWindowDrag).toHaveBeenCalledTimes(1);
  titlebarPointer(titlebar, "pointermove", 110, 17);
  expect(beginWindowDrag).toHaveBeenCalledTimes(1);
});

test.each(["pointerup", "pointercancel", "pointerout", "blur", "released", "double-press"])(
  "%s cancels or excludes a pending titlebar drag",
  async (reason) => {
    const beginWindowDrag = vi.fn().mockResolvedValue(undefined);
    render(<SettingsPage client={{ load: async () => initial, save: vi.fn(), beginWindowDrag }} />);
    await settingsFormReady();
    const titlebar = screen.getByRole("banner", { name: "窗口控制" });
    titlebarPointer(titlebar, "pointerdown", 100, 16, reason === "double-press" ? 2 : 1);
    if (reason === "blur") fireEvent(window, new Event("blur"));
    else if (reason === "released") titlebarPointer(titlebar, "pointermove", 100, 16, 1, 0);
    else if (reason !== "double-press") titlebarPointer(titlebar, reason, 100, 16);
    titlebarPointer(titlebar, "pointermove", 110, 16);
    expect(beginWindowDrag).not.toHaveBeenCalled();
  },
);

test("resize edges do not drag or double-click maximize the titlebar", async () => {
  const beginWindowDrag = vi.fn().mockResolvedValue(undefined);
  const resizeWindow = vi.fn().mockResolvedValue(undefined);
  const windowControl = vi.fn().mockResolvedValue(undefined);
  const mounted = render(
    <SettingsPage
      client={{
        load: async () => initial,
        save: vi.fn(),
        beginWindowDrag,
        resizeWindow,
        windowControl,
      }}
    />,
  );
  await settingsFormReady();
  vi.spyOn(
    mounted.container.querySelector("[data-settings-shell]")!,
    "getBoundingClientRect",
  ).mockReturnValue({
    left: 0,
    top: 0,
    right: 800,
    bottom: 780,
    width: 800,
    height: 780,
    x: 0,
    y: 0,
    toJSON() {},
  });
  const titlebar = screen.getByRole("banner", { name: "窗口控制" });
  titlebarPointer(titlebar, "pointerdown", 100, 2);
  titlebarPointer(titlebar, "pointermove", 110, 16);
  expect(resizeWindow).toHaveBeenCalledWith("n");
  expect(beginWindowDrag).not.toHaveBeenCalled();
  fireEvent.doubleClick(titlebar, { button: 0, clientX: 100, clientY: 2 });
  fireEvent.doubleClick(titlebar, { button: 2, clientX: 100, clientY: 16 });
  expect(windowControl).not.toHaveBeenCalled();
  fireEvent.doubleClick(titlebar, { button: 0, clientX: 100, clientY: 16 });
  expect(windowControl).toHaveBeenCalledWith("maximize");
});

test.each([false, true])(
  "titlebar drag handles host failure (synchronous=%s)",
  async (synchronous) => {
    const beginWindowDrag = vi.fn(() => {
      if (synchronous) throw new Error("host unavailable");
      return Promise.reject(new Error("host unavailable"));
    });
    render(<SettingsPage client={{ load: async () => initial, save: vi.fn(), beginWindowDrag }} />);
    await settingsFormReady();
    const titlebar = screen.getByRole("banner", { name: "窗口控制" });
    titlebarPointer(titlebar, "pointerdown", 100, 16);
    titlebarPointer(titlebar, "pointermove", 110, 16);
    expect(await screen.findByText("无法移动窗口，请重试。")).toBeTruthy();
  },
);

test("window state subscription failures are handled", async () => {
  render(
    <SettingsPage
      client={{
        load: async () => initial,
        save: vi.fn(),
        onWindowStateChanged: async () => {
          throw new Error("unavailable");
        },
      }}
    />,
  );
  expect(await screen.findByText("无法读取窗口状态，请重试。")).toBeTruthy();
});

test("window state update errors are shown and detached hosts cannot report errors", async () => {
  let reportError = () => {};
  const client: SettingsClient = {
    load: async () => initial,
    save: vi.fn(),
    onWindowStateChanged: async (_listener, onError) => {
      reportError = onError!;
      return () => {};
    },
  };
  const mounted = render(<SettingsPage client={client} />);
  await settingsFormReady();
  act(() => reportError());
  expect(screen.getByText("无法读取窗口状态，请重试。")).toBeTruthy();
  mounted.rerender(<SettingsPage client={{ load: async () => initial, save: vi.fn() }} />);
  await settingsReady();
  fireEvent.click(screen.getByRole("button", { name: "重新读取" }));
  await waitFor(() => expect(screen.queryByText("无法读取窗口状态，请重试。")).toBeNull());
  act(() => reportError());
  expect(screen.queryByText("无法读取窗口状态，请重试。")).toBeNull();
});

test("late window subscriptions are disposed and old callbacks ignored", async () => {
  let publish: (value: boolean) => void = () => {};
  let finish: (cleanup: () => void) => void = () => {};
  const unsubscribe = vi.fn();
  const windowControl = vi.fn().mockResolvedValue(undefined);
  const client: SettingsClient = {
    load: async () => initial,
    save: vi.fn(),
    windowControl,
    onWindowStateChanged: (listener) => {
      publish = listener;
      return new Promise((resolve) => {
        finish = resolve;
      });
    },
  };
  const mounted = render(<SettingsPage client={client} />);
  await settingsFormReady();
  mounted.rerender(
    <SettingsPage client={{ load: async () => initial, save: vi.fn(), windowControl }} />,
  );
  finish(unsubscribe);
  await waitFor(() => expect(unsubscribe).toHaveBeenCalledTimes(1));
  publish(true);
  expect(screen.queryByRole("button", { name: "还原" })).toBeNull();
  expect(screen.getByRole("button", { name: "最大化" })).toBeTruthy();
});

test("drag-only hosts do not expose unavailable window controls", async () => {
  render(
    <SettingsPage
      client={{ load: async () => initial, save: vi.fn(), beginWindowDrag: vi.fn() }}
    />,
  );
  await settingsFormReady();
  expect(screen.queryByRole("button", { name: "关闭" })).toBeNull();
  expect(screen.queryByRole("button", { name: "最大化" })).toBeNull();
});

test("window buttons do not bubble drag or double-click maximize", async () => {
  const windowControl = vi.fn().mockResolvedValue(undefined);
  const beginWindowDrag = vi.fn().mockResolvedValue(undefined);
  render(
    <SettingsPage
      client={{
        load: async () => initial,
        save: vi.fn(),
        windowControl,
        beginWindowDrag,
        onWindowStateChanged: async (listener) => {
          listener(true);
          return () => {};
        },
      }}
    />,
  );
  const restore = await screen.findByRole("button", { name: "还原" });
  fireEvent.pointerDown(restore, { button: 0 });
  fireEvent.doubleClick(restore);
  expect(beginWindowDrag).not.toHaveBeenCalled();
  expect(windowControl).not.toHaveBeenCalled();
  fireEvent.click(restore);
  expect(windowControl).toHaveBeenLastCalledWith("restore");
  fireEvent.doubleClick(screen.getByRole("banner", { name: "窗口控制" }));
  expect(windowControl).toHaveBeenLastCalledWith("restore");
});

test("mixed candidate defaults, independent switches and threshold persist", async () => {
  const client: SettingsClient = {
    load: vi.fn().mockResolvedValue(initial),
    save: vi.fn().mockImplementation(async (_revision, preferences) => ({
      ...initial,
      revision: 8,
      preferences,
    })),
  };
  render(<SettingsPage client={client} />);
  await settingsReady();
  fireEvent.click(screen.getByRole("button", { name: /^(输入|输入设置)$/ }));
  selectSettingsTab("候选与联想");
  const english = (await screen.findByRole("switch", { name: /^中英混输/ })) as HTMLInputElement;
  const emoji = screen.getByRole("switch", { name: /^emoji 混输/ }) as HTMLInputElement;
  const kaomoji = screen.getByRole("switch", { name: /^颜文字混输/ }) as HTMLInputElement;
  const threshold = screen.getByLabelText("触发字符数") as HTMLSelectElement;
  expect(english.checked).toBe(true);
  expect(emoji.checked).toBe(false);
  expect(kaomoji.checked).toBe(false);
  expect(threshold.value).toBe("5");
  expect(threshold.options.length).toBe(8);
  fireEvent.change(threshold, { target: { value: "8" } });
  fireEvent.click(english);
  expect(threshold.disabled).toBe(true);
  expect(threshold.value).toBe("8");
  fireEvent.click(emoji);
  fireEvent.click(kaomoji);
  saveSettingsNow();
  await screen.findByText("已保存");
  expect(client.save).toHaveBeenCalledWith(7, {
    ...initial.preferences,
    mixed_input: { english: false, minimum_prefix: 8, emoji: true, kaomoji: true },
  });
});

test("symbol mixed input starts on and saves false alongside the other mixed switches", async () => {
  const client: SettingsClient = {
    load: vi.fn().mockResolvedValue(initial),
    save: vi.fn().mockImplementation(async (_revision, preferences) => ({
      ...initial,
      revision: 8,
      preferences,
    })),
  };
  render(<SettingsPage client={client} />);
  await settingsReady();
  fireEvent.click(screen.getByRole("button", { name: /^(输入|输入设置)$/ }));
  selectSettingsTab("候选与联想");
  const symbols = (await screen.findByRole("switch", {
    name: /^符号混输/,
  })) as HTMLInputElement;
  expect(symbols.checked).toBe(true);
  fireEvent.click(symbols);
  saveSettingsNow();
  await screen.findByText("已保存");
  expect(client.save).toHaveBeenCalledWith(7, {
    ...initial.preferences,
    mixed_input: { english: true, minimum_prefix: 5, emoji: false, kaomoji: false, symbols: false },
  });
});

test("Japanese mixed input starts off and saves alongside the other mixed switches", async () => {
  const client: SettingsClient = {
    load: vi.fn().mockResolvedValue(initial),
    save: vi.fn().mockImplementation(async (_revision, preferences) => ({
      ...initial,
      revision: 8,
      preferences,
    })),
  };
  render(<SettingsPage client={client} />);
  await settingsReady();
  fireEvent.click(screen.getByRole("button", { name: /^(输入|输入设置)$/ }));
  selectSettingsTab("候选与联想");
  const japanese = (await screen.findByRole("switch", {
    name: /^日文混输（实验）/,
  })) as HTMLInputElement;
  expect(japanese.checked).toBe(false);
  fireEvent.click(japanese);
  saveSettingsNow();
  await screen.findByText("已保存");
  expect(client.save).toHaveBeenCalledWith(7, {
    ...initial.preferences,
    mixed_input: { english: true, minimum_prefix: 5, emoji: false, kaomoji: false, japanese: true },
  });
});

test("traditional Chinese output toggle persists", async () => {
  const client: SettingsClient = {
    load: vi.fn().mockResolvedValue(initial),
    save: vi.fn().mockImplementation(async (_revision, preferences) => ({
      ...initial,
      revision: 8,
      preferences,
    })),
  };
  render(<SettingsPage client={client} />);
  await settingsReady();
  fireEvent.click(screen.getByRole("button", { name: /^(输入|输入设置)$/ }));
  selectSettingsTab("输出");
  const traditional = (await screen.findByRole("radio", {
    name: "繁体",
  })) as HTMLInputElement;
  expect(traditional.checked).toBe(false);
  expect((screen.getByRole("radio", { name: "简体" }) as HTMLInputElement).checked).toBe(true);
  fireEvent.click(traditional);
  saveSettingsNow();
  await screen.findByText("已保存");
  expect(client.save).toHaveBeenCalledWith(7, {
    ...initial.preferences,
    traditional_chinese_output: true,
  });
});

test("Chinese-English spacing toggle persists", async () => {
  const client: SettingsClient = {
    load: vi.fn().mockResolvedValue(initial),
    save: vi.fn().mockImplementation(async (_revision, preferences) => ({
      ...initial,
      revision: 8,
      preferences,
    })),
  };
  render(<SettingsPage client={client} />);
  await settingsReady();
  fireEvent.click(screen.getByRole("button", { name: /^(输入|输入设置)$/ }));
  selectSettingsTab("输出");
  const toggle = (await screen.findByRole("switch", {
    name: "中英文之间加空格",
  })) as HTMLInputElement;
  expect(toggle.checked).toBe(false);
  fireEvent.click(toggle);
  saveSettingsNow();
  await screen.findByText("已保存");
  expect(client.save).toHaveBeenCalledWith(7, {
    ...initial.preferences,
    chinese_english_spacing: true,
  });
});

test("voice settings persist under the shared voice_input contract", async () => {
  const client: SettingsClient = {
    load: vi.fn().mockResolvedValue(initial),
    save: vi.fn().mockImplementation(async (_revision, preferences) => ({
      ...initial,
      revision: 8,
      preferences,
    })),
  };
  render(<SettingsPage client={client} />);
  await settingsReady();
  fireEvent.click(screen.getByRole("button", { name: "语音输入" }));
  const enabled = (await screen.findByRole("switch", {
    name: "启用语音输入",
  })) as HTMLInputElement;
  expect(enabled.checked).toBe(true);
  fireEvent.click(enabled);
  // 识别语言会同步到云端：先在还显示这一行的服务下改掉它，再确认换成豆包后改过的值照样保存。
  fireEvent.change(screen.getByRole("combobox", { name: "识别服务" }), {
    target: { value: "openai" },
  });
  fireEvent.change(screen.getByLabelText("识别语言"), { target: { value: "en-US" } });
  fireEvent.change(screen.getByRole("combobox", { name: "识别服务" }), {
    target: { value: "doubao" },
  });
  // 豆包的识别请求不读识别语言，选豆包时不画这一行，存的语言原样保留。
  expect(screen.queryByLabelText("识别语言")).toBeNull();
  openVoiceServiceConfig();
  fireEvent.change(screen.getByRole("combobox", { name: "豆包鉴权方式" }), {
    target: { value: "legacy" },
  });
  saveSettingsNow();
  await screen.findByText("已保存");
  expect(client.save).toHaveBeenCalledWith(7, {
    ...initial.preferences,
    // Picking a provider now also writes that provider's endpoint and model.
    // That is the point of the change: the shipped endpoint default is Doubao's
    // websocket URL, and leaving it behind routed other providers' tokens to
    // ByteDance.
    voice_input: {
      enabled: false,
      asr_provider: "doubao",
      language: "en-US",
      doubao_auth_mode: "legacy",
      asr_resource_id: "volc.seedasr.sauc.duration",
      asr_endpoint: "wss://openspeech.bytedance.com/api/v3/sauc/bigmodel_async",
      asr_model: "",
      // Tokens are kept per provider, so switching also moves the credential
      // into the slot being left rather than carrying it to the new endpoint.
      asr_token: "",
      asr_tokens: {},
    },
  });
});

test("voice settings default to the single API Key mode", async () => {
  const save = vi.fn().mockImplementation(async (_revision, preferences) => ({
    ...initial,
    revision: 8,
    preferences,
  }));
  // 出厂服务是本地模型，鉴权方式只在选了豆包时出现。
  const doubao: Snapshot = {
    ...initial,
    preferences: {
      ...initial.preferences,
      voice_input: { enabled: true, language: "zh-CN", asr_provider: "doubao" },
    },
  };
  const client: SettingsClient = { load: vi.fn().mockResolvedValue(doubao), save };
  render(<SettingsPage client={client} />);
  await settingsReady();
  fireEvent.click(screen.getByRole("button", { name: "语音输入" }));
  fireEvent.click(await screen.findByRole("button", { name: "服务配置" }));
  const authMode = (await screen.findByRole("combobox", {
    name: "豆包鉴权方式",
  })) as HTMLSelectElement;
  expect(authMode.value).toBe("api_key");
  fireEvent.change(authMode, { target: { value: "legacy" } });
  fireEvent.change(authMode, { target: { value: "api_key" } });
  saveSettingsNow();
  await vi.waitFor(() => expect(save).toHaveBeenCalled());
  expect(save.mock.calls[0][1].voice_input.doubao_auth_mode).toBe("api_key");
});

test("voice capture backend choices follow the host platform", async () => {
  const options = async (platform: HostCapabilities["platform"]) => {
    const mounted = render(
      <SettingsPage
        initialPage="voice"
        client={{
          load: vi.fn().mockResolvedValue(initial),
          save: vi.fn(),
          host: testHost({ platform, voice_capture_devices: true }),
          listVoiceCaptureDevices: vi.fn().mockResolvedValue([]),
        }}
      />,
    );
    await settingsReady();
    fireEvent.click(screen.getByRole("tab", { name: "录音行为" }));
    const select = screen.queryByRole("combobox", { name: "录音后端" }) as HTMLSelectElement | null;
    const values = select ? Array.from(select.options).map((option) => option.value) : null;
    mounted.unmount();
    return values;
  };
  expect(await options("linux")).toEqual(["", "auto", "pulse", "pipewire", "alsa"]);
  // macOS（CoreAudio）和 Windows 各只有一种录音方式，不给后端选择，只有一个「麦克风」下拉。
  expect(await options("windows")).toBeNull();
  expect(await options("macos")).toBeNull();
});

test("AI credentials stay scoped to the normalized HTTPS origin", async () => {
  expect(aiCredentialOrigin("https://Fixture.Invalid/v1/chat/completions")).toBe(
    "https://fixture.invalid:443",
  );
  expect(aiCredentialOrigin("https://fixture.invalid:444/v1/chat/completions")).toBe(
    "https://fixture.invalid:444",
  );
  expect(aiCredentialOrigin("http://fixture.invalid/v1/chat/completions")).toBeNull();
  const firstOrigin = "https://fixture.invalid:443";
  const snapshot: Snapshot = {
    ...initial,
    preferences: {
      ...initial.preferences,
      ai_assistant: {
        enabled: true,
        provider: "openai",
        model: "fixture-model",
        endpoint: "https://fixture.invalid/v1/chat/completions",
        candidate_limit: 3,
        tokens: { [firstOrigin]: "first-origin-fixture" },
        prompt_id: "polish",
        prompt_custom_1: "",
        prompt_custom_2: "",
        prompt_custom_3: "",
      },
    },
  };
  const client: SettingsClient = {
    load: vi.fn().mockResolvedValue(snapshot),
    save: vi.fn().mockImplementation(async (_revision, preferences) => ({
      ...snapshot,
      revision: 8,
      preferences,
    })),
  };
  render(<SettingsPage client={client} />);
  await settingsReady();
  fireEvent.click(screen.getByRole("button", { name: /^(AI|AI 辅助)$/ }));
  const endpoint = (await screen.findByLabelText("AI 接口地址")) as HTMLInputElement;
  const token = screen.getByLabelText("AI API Token") as HTMLInputElement;
  expect(token.value).toBe("first-origin-fixture");
  fireEvent.change(endpoint, { target: { value: "https://fixture.invalid/v2/chat/completions" } });
  expect(token.value).toBe("first-origin-fixture");
  fireEvent.change(endpoint, { target: { value: "https://other.invalid/v1/chat/completions" } });
  expect(token.value).toBe("");
  fireEvent.change(token, { target: { value: "second-origin-fixture" } });
  fireEvent.change(endpoint, { target: { value: "https://fixture.invalid/v1/chat/completions" } });
  expect(token.value).toBe("first-origin-fixture");
  saveSettingsNow();
  await screen.findByText("已保存");
  const saved = vi.mocked(client.save).mock.calls[0][1].ai_assistant!;
  expect(saved.token).toBe("");
  expect(saved.tokens).toEqual({
    [firstOrigin]: "first-origin-fixture",
    "https://other.invalid:443": "second-origin-fixture",
  });
});

test("mobile AI settings expose the Apple provider catalog and preserve custom edits", async () => {
  // 手机上不提供只在桌面接入的 Ollama。
  expect(aiProviderOptionsFor(false, "deepseek").map((option) => option.id)).toEqual([
    "everyapi",
    "openai",
    "anthropic",
    "gemini",
    "deepseek",
    "qwen",
    "kimi",
    "zhipu",
    "minimax",
    "volcengine",
    "siliconflow",
    "groq",
    "openrouter",
    "custom",
  ]);
  const base: AiAssistantPreferences = {
    enabled: true,
    provider: "deepseek",
    model: "deepseek-v4-flash",
    endpoint: "https://api.deepseek.com/chat/completions",
    candidate_limit: 3,
    prompt_custom_1: "",
    prompt_custom_2: "",
    prompt_custom_3: "",
  };
  expect(aiProviderUpdate("anthropic", base)).toMatchObject({
    provider: "anthropic",
    endpoint: "https://api.anthropic.com/v1/chat/completions",
    model: "claude-sonnet-4-6",
  });
  // 自定义值进 deepseek 的槽位，新提供方用自己的默认值；切回来原样返回。
  const patched = aiProviderUpdate("openai", {
    ...base,
    endpoint: "https://private.invalid/v1/chat/completions",
    model: "private-model",
  });
  expect(patched).toMatchObject({
    provider: "openai",
    endpoint: "https://api.openai.com/v1/chat/completions",
    model: "gpt-4.1-mini",
    endpoints: { deepseek: "https://private.invalid/v1/chat/completions" },
    models: { deepseek: "private-model" },
  });
  expect(aiProviderUpdate("deepseek", { ...base, ...patched })).toMatchObject({
    endpoint: "https://private.invalid/v1/chat/completions",
    model: "private-model",
  });
});

test("Android AI settings fetch models and run a native-hosted polish test", async () => {
  const fetchModels = vi.fn().mockResolvedValue(["fixture-model", "fixture-fast"]);
  const testAi = vi.fn().mockResolvedValue("fixture-polished");
  render(
    <SettingsPage
      client={{
        load: async () => initial,
        save: vi.fn(),
        aiAssistant: { fetchModels, test: testAi },
      }}
    />,
  );
  fireEvent.click(await screen.findByRole("button", { name: /^(AI|AI 辅助)$/ }));
  fireEvent.change(screen.getByLabelText("AI API Token"), { target: { value: "fixture-token" } });
  fireEvent.click(screen.getByRole("button", { name: "获取模型列表" }));
  await screen.findByText("已获取 2 个可用模型。");
  fireEvent.change(screen.getByRole("combobox", { name: "AI 模型" }), {
    target: { value: "fixture-fast" },
  });
  fireEvent.change(screen.getByLabelText("AI 测试输入"), { target: { value: "fixture input" } });
  fireEvent.click(screen.getByRole("button", { name: "发送并润色" }));
  await screen.findByText("fixture-polished");
  // `provider` travels with both calls now: the hosts whose provider service
  // holds the credential check their private configuration against it, and the
  // hosts that hold the token themselves ignore it.
  expect(fetchModels).toHaveBeenCalledWith({
    endpoint: "https://api.deepseek.com/chat/completions",
    token: "fixture-token",
    provider: "deepseek",
  });
  expect(testAi).toHaveBeenCalledWith({
    endpoint: "https://api.deepseek.com/chat/completions",
    model: "fixture-fast",
    prompt: "请润色以下文字，保持原意，只返回修改后的文字。",
    token: "fixture-token",
    text: "fixture input",
    provider: "deepseek",
  });
});

test("a provider-credential host runs the AI service controls without a token", async () => {
  // On this host the credential is in the provider service's owner-only file, so
  // the page offers no token field at all. Both service controls still have to
  // work: they reach the service through that provider. Before the capability
  // existed, the model listing was hidden by platform name and the polish test
  // refused for want of a token the page is not allowed to hold.
  const fetchModels = vi.fn().mockResolvedValue(["fixture-model", "fixture-fast"]);
  const testAi = vi.fn().mockResolvedValue("fixture-polished");
  render(
    <SettingsPage
      client={{
        load: async () => initial,
        save: vi.fn(),
        host: testHost({
          platform: "linux",
          ai_provider_credentials: true,
        }),
        aiAssistant: { fetchModels, test: testAi },
      }}
    />,
  );
  fireEvent.click(await screen.findByRole("button", { name: /^(AI|AI 辅助)$/ }));
  expect(screen.queryByLabelText("AI API Token")).toBeNull();
  fireEvent.click(screen.getByRole("button", { name: "获取模型列表" }));
  await screen.findByText("已获取 2 个可用模型。");
  // An empty token goes out because there is none to send; the provider ignores
  // it and authenticates from its own configuration.
  expect(fetchModels.mock.calls[0][0]).toMatchObject({ provider: "deepseek", token: "" });
  // Linux 是桌面：这份配置只给拼音联想用，润色测试测不出用户实际得到的结果，已经撤掉。
  expect(screen.queryByLabelText("AI 测试输入")).toBeNull();
  expect(screen.queryByRole("button", { name: "发送并润色" })).toBeNull();
  expect(testAi).not.toHaveBeenCalled();
  cleanup();
});

test("AI settings explain the platform-specific keyboard surface", async () => {
  const client = {
    load: async () => initial,
    save: vi.fn(),
    host: testHost({ platform: "ios" }),
  };
  render(<SettingsPage initialPage="ai" client={client} />);
  expect(await screen.findByText("为键盘 AI 联想、回复与润色提供共享配置")).toBeTruthy();
  cleanup();
  render(
    <SettingsPage
      initialPage="ai"
      client={{ ...client, host: testHost({ platform: "android" }) }}
    />,
  );
  expect(await screen.findByText("为拼音联想和 Android 选中文字润色提供共享配置")).toBeTruthy();
});

test("input parity controls persist cloud, translation and punctuation settings", async () => {
  const client: SettingsClient = {
    load: vi.fn().mockResolvedValue(initial),
    save: vi.fn().mockImplementation(async (_revision, preferences) => ({
      ...initial,
      revision: 8,
      preferences,
    })),
  };
  render(<SettingsPage client={client} />);
  await settingsReady();
  fireEvent.click(screen.getByRole("button", { name: /^(输入|输入设置)$/ }));
  expect(((await screen.findByLabelText("默认中英文")) as HTMLSelectElement).value).toBe("chinese");
  selectSettingsTab("候选与联想");
  // Anchored: the emoji and kaomoji toggles mention 云候选 in their own descriptions.
  fireEvent.click(await screen.findByRole("switch", { name: /^云候选/ }));
  // 翻译和标点都在「标点与翻译」页；两个页面编辑的是同一份草稿。
  fireEvent.click(screen.getByRole("button", { name: /^(标点与翻译|标点翻译)$/ }));
  selectSettingsTab("候选释义");
  fireEvent.click(screen.getByRole("switch", { name: /候选词翻译/ }));
  fireEvent.change(screen.getByLabelText("候选词翻译目标语言"), { target: { value: "ja" } });
  selectSettingsTab("标点");
  // Anchored too: 重复标点转中文 names 智能标点 in its description, because the reference's wording
  // for it states the precondition rather than leaving the pair's relationship to be guessed.
  // 用户切换智能标点总开关时（默认开，收在「更多选项」里），数字后直出和字母后直出跟着写成同一个值。
  fireEvent.click(screen.getByRole("switch", { name: /^智能标点/ }));
  // 「标点」选择合并了中文标点开关和固定标点；选「始终英文标点」只写锁定，会上云的起始标点保持原值。
  fireEvent.change(screen.getByRole("combobox", { name: /^标点/ }), {
    target: { value: "always_english" },
  });
  saveSettingsNow();
  await screen.findByText("已保存");
  expect(client.save).toHaveBeenCalledWith(7, {
    ...initial.preferences,
    cloud_candidates: false,
    candidate_translations: false,
    translation_target_language: "ja",
    smart_punctuation: false,
    smart_punctuation_direct_digit: false,
    smart_punctuation_direct_letter: false,
    punctuation_lock: "english",
  });
});

test("Android 只编辑首选译文语言并保留共享的第二语言", async () => {
  const snapshot: Snapshot = {
    ...initial,
    preferences: { ...initial.preferences, translation_secondary_language: "ko" },
  };
  const save = vi.fn().mockImplementation(async (_revision, preferences) => ({
    ...initial,
    revision: 8,
    preferences,
  }));
  render(
    <SettingsPage
      client={{
        load: async () => snapshot,
        save,
        host: testHost({ platform: "android" }),
      }}
    />,
  );
  fireEvent.click(await screen.findByRole("button", { name: "表达" }));
  expect(screen.queryByRole("combobox", { name: "候选词翻译第二种语言" })).toBeNull();
  fireEvent.change(screen.getByRole("combobox", { name: "候选词翻译目标语言" }), {
    target: { value: "ja" },
  });
  saveSettingsNow();
  await screen.findByText("已保存");
  expect(save).toHaveBeenCalledWith(
    7,
    expect.objectContaining({
      translation_target_language: "ja",
      translation_secondary_language: "ko",
    }),
  );
});

test("macOS candidate translations expose the shared second language", async () => {
  const save = vi.fn().mockImplementation(async (_revision, preferences) => ({
    ...initial,
    revision: 8,
    preferences,
  }));
  render(
    <SettingsPage
      client={{
        load: async () => initial,
        save,
        host: testHost({ platform: "macos" }),
      }}
    />,
  );
  fireEvent.click(await screen.findByRole("button", { name: /^(标点与翻译|标点翻译)$/ }));
  selectSettingsTab("候选释义");
  const secondary = screen.getByRole("combobox", {
    name: "候选词翻译第二种语言",
  }) as HTMLSelectElement;
  expect(secondary.value).toBe("");
  expect([...secondary.options].map((option) => option.value)).toEqual([
    "",
    "en",
    "fr",
    "ja",
    "es",
    "ru",
    "de",
    "ko",
  ]);
  fireEvent.change(secondary, { target: { value: "ko" } });
  saveSettingsNow();
  await screen.findByText("已保存");
  expect(save).toHaveBeenCalledWith(
    7,
    expect.objectContaining({
      translation_secondary_language: "ko",
    }),
  );
});

test("手机离线释义开启时可编辑首选译文语言", async () => {
  const snapshot: Snapshot = {
    ...initial,
    preferences: {
      ...initial.preferences,
      candidate_translations: false,
      candidate_english_gloss: true,
    },
  };
  render(
    <SettingsPage
      client={{
        load: async () => snapshot,
        save: vi.fn(),
        host: testHost({ platform: "android" }),
        candidateEnglishGloss: true,
      }}
    />,
  );
  fireEvent.click(await screen.findByRole("button", { name: "表达" }));
  const primary = screen.getByRole("combobox", { name: "候选词翻译目标语言" }) as HTMLSelectElement;
  expect(screen.queryByRole("combobox", { name: "候选词翻译第二种语言" })).toBeNull();
  expect([...primary.options].map((option) => option.value)).not.toContain("ru");
  expect(primary.disabled).toBe(false);
  fireEvent.click(screen.getByRole("switch", { name: "显示英文释义" }));
  expect(primary.disabled).toBe(true);
});

test("手机保留已存俄语释义但不污染新页面选项", async () => {
  const legacy: Snapshot = {
    ...initial,
    preferences: {
      ...initial.preferences,
      translation_target_language: "ru",
      translation_secondary_language: "ru",
    },
  };
  const client = {
    load: async () => legacy,
    save: vi.fn(),
    host: testHost({ platform: "ios" }),
  };
  const first = render(<SettingsPage client={client} />);
  fireEvent.click(await screen.findByRole("button", { name: "表达" }));
  expect(
    (screen.getByRole("combobox", { name: "候选词翻译目标语言" }) as HTMLSelectElement)
      .selectedOptions[0].textContent,
  ).toContain("已保存");
  expect(screen.queryByRole("combobox", { name: "候选词翻译第二种语言" })).toBeNull();
  first.unmount();
  render(<SettingsPage client={{ ...client, load: async () => initial }} />);
  fireEvent.click(await screen.findByRole("button", { name: "表达" }));
  expect(
    [
      ...(screen.getByRole("combobox", { name: "候选词翻译目标语言" }) as HTMLSelectElement)
        .options,
    ].map((option) => option.value),
  ).not.toContain("ru");
});

test("frequency values above the upstream dropdown range remain visible", async () => {
  const snapshot: Snapshot = {
    ...initial,
    preferences: {
      ...initial.preferences,
      frequency: { mode: "linear", trigger_count: 10, linear_step: 7 },
    },
  };
  const client: SettingsClient = {
    load: vi.fn().mockResolvedValue(snapshot),
    save: vi.fn().mockImplementation(async (_revision, preferences) => ({
      ...snapshot,
      revision: 8,
      preferences,
    })),
  };
  render(<SettingsPage client={client} />);
  await settingsReady();
  fireEvent.click(screen.getByRole("button", { name: /^(输入|输入设置)$/ }));
  selectSettingsTab("进阶");
  const trigger = await screen.findByRole("combobox", { name: "触发频次(第几次上屏触发)" });
  expect(trigger.textContent).toContain("10");
  expect(screen.getByRole("combobox", { name: "线性调频步长" }).textContent).toContain("7");
  fireEvent.change(screen.getByRole("combobox", { name: "调频方式" }), {
    target: { value: "pin" },
  });
  fireEvent.click(screen.getByRole("option", { name: "一次置顶" }));
  saveSettingsNow();
  await screen.findByText("已保存");
  expect(client.save).toHaveBeenCalledWith(7, {
    ...snapshot.preferences,
    frequency: { mode: "pin", trigger_count: 10, linear_step: 7 },
  });
});

test("frequency modes, threshold and step persist independently", async () => {
  const client: SettingsClient = {
    load: vi.fn().mockResolvedValue(initial),
    save: vi.fn().mockImplementation(async (_revision, preferences) => ({
      ...initial,
      revision: 8,
      preferences,
    })),
  };
  render(<SettingsPage client={client} />);
  await settingsReady();
  fireEvent.click(screen.getByRole("button", { name: /^(输入|输入设置)$/ }));
  selectSettingsTab("进阶");
  const mode = await screen.findByRole("combobox", { name: "调频方式" });
  expect(mode.textContent).toContain("一次置前");
  fireEvent.change(mode, { target: { value: "linear" } });
  fireEvent.change(screen.getByRole("combobox", { name: "触发频次(第几次上屏触发)" }), {
    target: { value: "3" },
  });
  fireEvent.change(screen.getByRole("combobox", { name: "线性调频步长" }), {
    target: { value: "2" },
  });
  saveSettingsNow();
  await screen.findByText("已保存");
  expect(client.save).toHaveBeenCalledWith(7, {
    ...initial.preferences,
    frequency: { mode: "linear", trigger_count: 3, linear_step: 2 },
  });
});

test("frequency rows appear only while learning is on and their mode reads them", async () => {
  const client: SettingsClient = { load: vi.fn().mockResolvedValue(initial), save: vi.fn() };
  render(<SettingsPage client={client} />);
  await settingsReady();
  fireEvent.click(screen.getByRole("button", { name: /^(输入|输入设置)$/ }));
  selectSettingsTab("候选与联想");
  const learning = (await screen.findByRole("switch", {
    name: /学习选词习惯/,
  })) as HTMLInputElement;
  selectSettingsTab("进阶");
  // 缺省的一次置前读触发频次，不读步长。
  expect(screen.getByRole("combobox", { name: "触发频次(第几次上屏触发)" })).toBeTruthy();
  expect(screen.queryByRole("combobox", { name: "线性调频步长" })).toBeNull();
  fireEvent.change(screen.getByRole("combobox", { name: "调频方式" }), {
    target: { value: "linear" },
  });
  expect(screen.getByRole("combobox", { name: "线性调频步长" })).toBeTruthy();
  // 不学习选词习惯时调频不起作用，整组藏起来；重新打开后原样出现。
  selectSettingsTab("候选与联想");
  fireEvent.click(learning);
  selectSettingsTab("进阶");
  expect(screen.queryByRole("combobox", { name: "调频方式" })).toBeNull();
  selectSettingsTab("候选与联想");
  fireEvent.click(learning);
  selectSettingsTab("进阶");
  expect((screen.getByRole("combobox", { name: "调频方式" }) as HTMLSelectElement).value).toBe(
    "linear",
  );
  fireEvent.change(screen.getByRole("combobox", { name: "调频方式" }), {
    target: { value: "disabled" },
  });
  expect(screen.queryByRole("combobox", { name: "触发频次(第几次上屏触发)" })).toBeNull();
  expect(screen.queryByRole("combobox", { name: "线性调频步长" })).toBeNull();
});

test("word-to-character and paging disable each other while preserving the chosen keys", async () => {
  const client: SettingsClient = {
    load: vi.fn().mockResolvedValue(initial),
    save: vi.fn().mockImplementation(async (_revision, preferences) => ({
      ...initial,
      revision: 8,
      preferences,
    })),
  };
  render(<SettingsPage client={client} />);
  await settingsReady();
  fireEvent.click(screen.getByRole("button", { name: /^(输入|输入设置)$/ }));
  selectSettingsTab("选词与翻页");
  // 以词定字是一个「关闭 / [ / ] / - / =」选择；翻页方式是复选框，同名的键组用角色区分。
  const off = (await screen.findByRole("radio", { name: "关闭" })) as HTMLInputElement;
  const brackets = screen.getByRole("radio", { name: "[ / ]" }) as HTMLInputElement;
  const minus = screen.getByRole("radio", { name: "- / =" }) as HTMLInputElement;
  expect(brackets.checked).toBe(true);
  expect(minus.disabled).toBe(true);
  // 翻页方式和以词定字同在输入页「选词与翻页」组，在一处勾选会同屏改掉另一处。
  fireEvent.click(screen.getByRole("checkbox", { name: "[ / ]" }));
  expect(off.checked).toBe(true);
  expect(brackets.disabled).toBe(true);
  fireEvent.click(screen.getByRole("checkbox", { name: "[ / ]" }));
  expect(brackets.disabled).toBe(false);
  expect(off.checked).toBe(true);
  fireEvent.click(screen.getByRole("checkbox", { name: "- / =" }));
  expect(minus.disabled).toBe(false);
  fireEvent.click(minus);
  saveSettingsNow();
  await screen.findByText("已保存");
  expect(client.save).toHaveBeenCalledWith(7, {
    ...initial.preferences,
    word_character: { enabled: true, keys: "minus_equal" },
    navigation: {
      minus_equal: false,
      comma_period: true,
      brackets: false,
      tab: true,
      page_up_down: true,
      arrows: true,
      left_right: true,
    },
  });
});

test("paging defaults match Windows and individual edits persist", async () => {
  const client: SettingsClient = {
    load: vi.fn().mockResolvedValue(initial),
    save: vi.fn().mockImplementation(async (_revision, preferences) => ({
      ...initial,
      revision: 8,
      preferences,
    })),
  };
  render(<SettingsPage client={client} />);
  await settingsReady();
  fireEvent.click(screen.getByRole("button", { name: /^(输入|输入设置)$/ }));
  selectSettingsTab("选词与翻页");
  const brackets = (await screen.findByRole("checkbox", { name: "[ / ]" })) as HTMLInputElement;
  expect(brackets.checked).toBe(false);
  for (const name of [
    "- / =",
    ", / .",
    "Shift+Tab / Tab",
    "PageUp / PageDown",
    "上 / 下（移动候选项）",
  ]) {
    expect((screen.getByRole("checkbox", { name }) as HTMLInputElement).checked).toBe(true);
  }
  // 左右键移动候选默认开启；用户仍可显式关闭并保存。
  const leftRight = screen.getByRole("checkbox", {
    name: "左 / 右（移动候选项）",
  }) as HTMLInputElement;
  expect(leftRight.checked).toBe(true);
  fireEvent.click(brackets);
  fireEvent.click(screen.getByRole("checkbox", { name: "Shift+Tab / Tab" }));
  fireEvent.click(leftRight);
  saveSettingsNow();
  await screen.findByText("已保存");
  expect(client.save).toHaveBeenCalledWith(7, {
    ...initial.preferences,
    word_character: { enabled: false, keys: "brackets" },
    navigation: {
      minus_equal: true,
      comma_period: true,
      brackets: true,
      tab: false,
      page_up_down: true,
      arrows: true,
      left_right: false,
    },
  });
});

test("candidate-panel mouse-wheel paging is opt-in and persists", async () => {
  const client: SettingsClient = {
    load: vi.fn().mockResolvedValue(initial),
    save: vi.fn().mockImplementation(async (_revision, preferences) => ({
      ...initial,
      revision: 8,
      preferences,
    })),
  };
  render(<SettingsPage client={client} />);
  await settingsReady();
  fireEvent.click(screen.getByRole("button", { name: /^(输入|输入设置)$/ }));
  selectSettingsTab("选词与翻页");
  const wheel = (await screen.findByRole("checkbox", {
    name: "鼠标滚轮（候选窗口支持时翻页）",
  })) as HTMLInputElement;
  expect(wheel.checked).toBe(false);
  fireEvent.click(wheel);
  saveSettingsNow();
  await screen.findByText("已保存");
  expect(client.save).toHaveBeenCalledWith(
    7,
    expect.objectContaining({
      navigation: expect.objectContaining({ mouse_wheel: true }),
    }),
  );
});

// On Linux the switch reaches the IBus panel's wheel directly but Fcitx5 classic UI only through its own desktop-wide WheelForPaging option (platforms/linux/README.md), so Linux explains both; other hosts do not get the note.
test("Linux explains what the mouse-wheel paging switch does on IBus and Fcitx5", async () => {
  for (const [platform, shown] of [
    ["linux", true],
    ["windows", false],
  ] as const) {
    render(
      <SettingsPage
        client={{
          load: vi.fn().mockResolvedValue(initial),
          save: vi.fn(),
          host: testHost({ platform }),
        }}
      />,
    );
    await settingsReady();
    fireEvent.click(screen.getByRole("button", { name: /^(输入|输入设置)$/ }));
    selectSettingsTab("选词与翻页");
    await screen.findByRole("checkbox", { name: "鼠标滚轮（候选窗口支持时翻页）" });
    const note = screen.queryByText(/在 IBus 候选窗口上滚动即翻页/);
    if (shown) {
      expect(note?.textContent).toContain("关闭时滚轮不做任何事");
      expect(note?.textContent).toContain("对 Fcitx5 中的所有输入法生效");
    } else {
      expect(note).toBeNull();
    }
    cleanup();
  }
});
test("helpcode schemes save independently and retain disabled selections", async () => {
  const client: SettingsClient = {
    load: vi.fn().mockResolvedValue(initial),
    save: vi.fn().mockImplementation(async (_revision, preferences) => ({
      ...initial,
      revision: 8,
      preferences,
    })),
  };
  render(<SettingsPage client={client} />);
  await settingsReady();
  fireEvent.click(screen.getByRole("button", { name: /^(输入|输入设置)$/ }));
  selectSettingsTab("进阶");
  const quanpin = (await screen.findByRole("combobox", {
    name: "全拼辅助码方案",
  })) as HTMLSelectElement;
  const shuangpin = screen.getByRole("combobox", { name: "双拼辅助码方案" }) as HTMLSelectElement;
  const displays = [
    screen.getByRole("switch", { name: "在候选窗口中显示双拼辅助码" }),
    screen.getByRole("switch", { name: "在候选窗口中显示全拼辅助码" }),
  ] as HTMLInputElement[];
  expect(quanpin.value).toBe("ziranma");
  expect(shuangpin.value).toBe("lantian");
  expect(displays.map((display) => display.checked)).toEqual([true, false]);
  fireEvent.change(quanpin, { target: { value: "xiaohe" } });
  fireEvent.click(screen.getByRole("switch", { name: "全拼辅助码" }));
  expect(quanpin.disabled).toBe(true);
  expect(quanpin.textContent).toContain("小鹤");
  fireEvent.change(shuangpin, { target: { value: "wubi86" } });
  saveSettingsNow();
  await screen.findByText("已保存");
  expect(client.save).toHaveBeenCalledWith(7, {
    ...initial.preferences,
    quanpin_helpcode: {
      enabled: false,
      schema: "xiaohe",
      show_in_candidate_window: false,
      strict_filter: false,
    },
    shuangpin_helpcode: {
      enabled: true,
      schema: "wubi86",
      show_in_candidate_window: true,
      strict_filter: false,
      modes: defaultShuangpinHelpcodeModes,
    },
  });
});

// 输入页的辅助码组从插件目录读出已安装的辅助码表，作为两个方案下拉框的选项。
test("the 输入 page offers installed helpcode packs as helpcode schemes", async () => {
  const catalog = vi.fn().mockResolvedValue({
    packages: [{ id: "radicals", kind: "helpcode", name: "部首码" }],
    issues: [],
  });
  render(
    <SettingsPage
      client={{
        load: vi.fn().mockResolvedValue(initial),
        save: vi.fn(),
        plugins: {
          catalog,
          importPack: vi.fn(),
          remove: vi.fn(),
          loadMentions: vi.fn().mockResolvedValue([]),
          saveMentions: vi.fn(),
        } as never,
      }}
    />,
  );
  await settingsReady();
  fireEvent.click(screen.getByRole("button", { name: /^(输入|输入设置)$/ }));
  selectSettingsTab("进阶");
  const quanpin = (await screen.findByRole("combobox", {
    name: "全拼辅助码方案",
  })) as HTMLSelectElement;
  await waitFor(() => expect(within(quanpin).getByRole("option", { name: "部首码（插件）" })));
  const shuangpin = screen.getByRole("combobox", { name: "双拼辅助码方案" });
  expect(within(shuangpin).getByRole("option", { name: "部首码（插件）" })).toBeTruthy();
});

test("clears helpcode packs when the active host has no plugin catalog", async () => {
  const catalog = vi.fn().mockResolvedValue({
    packages: [{ id: "radicals", kind: "helpcode", name: "部首码" }],
    issues: [],
  });
  const withPlugins: SettingsClient = {
    load: vi.fn().mockResolvedValue(initial),
    save: vi.fn(),
    plugins: {
      catalog,
      importPack: vi.fn(),
      remove: vi.fn(),
      loadMentions: vi.fn().mockResolvedValue([]),
      saveMentions: vi.fn(),
    } as never,
  };
  const withoutPlugins: SettingsClient = {
    load: vi.fn().mockResolvedValue(initial),
    save: vi.fn(),
  };
  const view = render(<SettingsPage initialPage="input" client={withPlugins} />);
  await settingsReady();
  selectSettingsTab("进阶");
  const quanpin = (await view.findByRole("combobox", {
    name: "全拼辅助码方案",
  })) as HTMLSelectElement;
  await waitFor(() => expect(within(quanpin).getByRole("option", { name: "部首码（插件）" })));

  view.rerender(<SettingsPage initialPage="input" client={withoutPlugins} />);
  // 宿主切换会清空并重建表单，断言当前页面，不能继续检查已经卸载的旧节点。
  await settingsReady();
  selectSettingsTab("进阶");
  const currentQuanpin = screen.getByRole("combobox", { name: "全拼辅助码方案" });
  await waitFor(() =>
    expect(within(currentQuanpin).queryByRole("option", { name: "部首码（插件）" })).toBeNull(),
  );
});

test("shortcut page reflects enabled navigation shortcuts", async () => {
  render(<SettingsPage client={{ load: vi.fn().mockResolvedValue(initial), save: vi.fn() }} />);
  await settingsReady();
  fireEvent.click(screen.getByRole("button", { name: /^(快捷键|按键设置)$/ }));
  // 桌面速查在顶部标签中直接展示，切换入口无需先展开「更多选项」。
  expect(await screen.findByRole("tab", { name: "按键设置", selected: true })).toBeDefined();
  fireEvent.click(screen.getByRole("tab", { name: "按键速查" }));
  const reference = screen.getByRole("tabpanel", { name: "按键速查" });
  expect(reference.querySelector("details")).toBeNull();
  expect(within(reference).getByText("选择候选")).toBeDefined();
  expect(screen.queryByText("候选操作")).toBeNull();
  expect(screen.getAllByText("- / =").length).toBeGreaterThan(0);
  // 开着的几组翻页键合在同一行里，不再各占一行同名的「向前 / 向后翻页」。
  expect(screen.getAllByText("向前 / 向后翻页")).toHaveLength(1);
  // 以词定字默认开着，用 [ / ] 上屏首字和末字。
  expect(screen.getByText("以词定字（上屏首字 / 末字）")).toBeDefined();
  expect(screen.getByText("↑ / ↓")).toBeDefined();
  expect(screen.getByText("Home / End")).toBeDefined();
  // Home/End 跨整个候选列表移动，而非仅在当前页内移动；桌面的 Home 在首项上再按一次移到输入串开头。
  expect(
    screen.getByText(
      "移动到候选列表首项 / 末项（页码随之切换；已在首项时 Home 把光标移到输入串开头）",
    ),
  ).toBeDefined();
  // 组字时 Shift+左右按音节移动输入串光标，停在哪个候选上都一样。
  expect(screen.getByText("按音节移动输入串光标")).toBeDefined();
  expect(screen.getByText("Shift + ← / →")).toBeDefined();
  expect(screen.queryByText("Ctrl+Shift+Alt+C")).toBeNull();
});

// The 候选窗口主题 row's description, found from its title since every surface row's description starts with 覆盖颜色模式.
function candidateThemeNote() {
  const title = screen
    .getAllByText("候选窗口主题")
    .find((element) => element.hasAttribute("data-row-title"));
  return title?.nextElementSibling?.textContent;
}

test("Linux appearance and service copy names both hosts and the Fcitx5 reload", async () => {
  render(
    <SettingsPage
      client={{
        load: vi.fn().mockResolvedValue(initial),
        save: vi.fn(),
        restartInputMethod: vi.fn().mockResolvedValue(undefined),
        host: testHost({ platform: "linux", panel_windows: true, restart_input_method: true }),
      }}
    />,
  );
  await settingsReady();
  fireEvent.click(screen.getByRole("button", { name: /^(主题|主题外观)$/ }));
  expect(await screen.findByRole("combobox", { name: "候选窗口主题" })).toBeDefined();
  expect(candidateThemeNote()).toBe("覆盖颜色模式；IBus 候选窗口与 Fcitx5 经典界面按此明暗着色");
  // 重启输入法服务在「维护与诊断」页；Fcitx5 hosts MSIME in process, so its half reads as a plugin reload rather than a restart.
  fireEvent.click(screen.getByRole("button", { name: /^(维护与诊断|维护诊断)$/ }));
  const service = screen.getByRole("region", { name: "输入法服务" }).textContent ?? "";
  expect(service).toContain("重启 IBus 输入法服务");
  expect(service).toContain("使用 Fcitx5 时重载水杉插件");
});

test.each(["windows", "macos"] as const)(
  "%s candidate theme note does not mention the Linux hosts",
  async (platform) => {
    render(
      <SettingsPage
        client={{
          load: vi.fn().mockResolvedValue(initial),
          save: vi.fn(),
          host: testHost({ platform, panel_windows: true }),
        }}
      />,
    );
    await settingsReady();
    fireEvent.click(screen.getByRole("button", { name: /^(主题|主题外观)$/ }));
    expect(await screen.findByRole("combobox", { name: "候选窗口主题" })).toBeDefined();
    expect(candidateThemeNote()).toBe("覆盖颜色模式，只影响候选窗口");
  },
);

test("the macOS shortcuts page omits the maintenance chords and 维护与诊断 still restarts", async () => {
  const restartInputMethod = vi.fn().mockResolvedValue(undefined);
  render(
    <SettingsPage
      client={{
        load: vi.fn().mockResolvedValue(initial),
        save: vi.fn(),
        restartInputMethod,
        host: testHost({
          platform: "macos",
          restart_input_method: true,
          panel_windows: true,
          mode_switch_shortcuts: true,
          panel_shortcuts: true,
        }),
      }}
    />,
  );
  fireEvent.click(screen.getByRole("button", { name: /^(快捷键|按键设置)$/ }));
  // The maintenance chords are not listed on the shortcuts page.
  expect(await screen.findByRole("group", { name: "快捷键" })).toBeDefined();
  expect(screen.queryByText("输入上下文维护快捷键")).toBeNull();
  expect(screen.queryByText("Ctrl+Shift+Option+T")).toBeNull();
  fireEvent.click(screen.getByRole("button", { name: /^(维护与诊断|维护诊断)$/ }));
  fireEvent.click(screen.getByRole("button", { name: "修复" }));
  await waitFor(() => expect(restartInputMethod).toHaveBeenCalledOnce());
  expect(await screen.findByText("输入源已修复。")).toBeDefined();
});

test("Linux restart copy covers both input method frameworks", async () => {
  // 页面不判断当前运行 IBus 还是 Fcitx5，提示同时说明服务重启与插件会话重建。
  const restartInputMethod = vi.fn().mockResolvedValue(undefined);
  render(
    <SettingsPage
      client={{
        load: vi.fn().mockResolvedValue(initial),
        save: vi.fn(),
        restartInputMethod,
        host: testHost({ platform: "linux", restart_input_method: true }),
      }}
    />,
  );
  await settingsReady();
  fireEvent.click(screen.getByRole("button", { name: /^(维护与诊断|维护诊断)$/ }));
  expect(
    await screen.findByText(
      "重启 IBus 输入法服务；使用 Fcitx5 时重载水杉插件，关闭并重建所有输入会话，不影响其他输入法。",
    ),
  ).toBeDefined();
  fireEvent.click(screen.getByRole("button", { name: "重启" }));
  await waitFor(() => expect(restartInputMethod).toHaveBeenCalledOnce());
  expect(await screen.findByText("已请求重启输入法服务。")).toBeDefined();
});

test("the macOS service page repairs the input source in one action: install, then register", async () => {
  const installation = deferred<void>();
  const registration = deferred<void>();
  const installInputSource = vi.fn().mockReturnValue(installation.promise);
  const restartInputMethod = vi.fn().mockReturnValue(registration.promise);
  render(
    <SettingsPage
      client={{
        load: vi.fn().mockResolvedValue(initial),
        save: vi.fn(),
        restartInputMethod,
        installInputSource,
        host: testHost({ platform: "macos", restart_input_method: true, panel_windows: true }),
      }}
    />,
  );
  await settingsReady();
  fireEvent.click(screen.getByRole("button", { name: /^(维护与诊断|维护诊断)$/ }));
  expect(await screen.findByText("修复输入源")).toBeDefined();
  expect(screen.queryByText("安装或更新水杉输入源")).toBeNull();
  expect(screen.queryByRole("button", { name: "重新注册" })).toBeNull();
  fireEvent.click(screen.getByRole("button", { name: "修复" }));
  await waitFor(() => expect(installInputSource).toHaveBeenCalledOnce());
  expect(restartInputMethod).not.toHaveBeenCalled();
  await act(async () => installation.resolve());
  await waitFor(() => expect(restartInputMethod).toHaveBeenCalledOnce());
  expect(installInputSource).toHaveBeenCalledOnce();
  expect(installInputSource.mock.invocationCallOrder[0]).toBeLessThan(
    restartInputMethod.mock.invocationCallOrder[0],
  );
  expect(screen.queryByText("输入源已修复。")).toBeNull();
  await act(async () => registration.resolve());
  expect(screen.getByText("输入源已修复。")).toBeDefined();
});

test("macOS reports the start-time input method refresh and a source that still needs enabling", async () => {
  const openSettings = vi.fn().mockResolvedValue(undefined);
  render(
    <SettingsPage
      client={{
        load: vi.fn().mockResolvedValue(initial),
        save: vi.fn(),
        inputSourceStartup: {
          status: vi.fn().mockResolvedValue({
            action: "updated",
            enabled: false,
            bundled_version: "0.51.0 (7300)",
            installed_version: "0.51.0 (7300)",
          }),
          openSettings,
        },
        host: testHost({ platform: "macos" }),
      }}
    />,
  );
  const banner = await screen.findByRole("status", { name: "水杉输入法安装状态" });
  expect(within(banner).getByText("把水杉输入法加入输入法列表")).toBeDefined();
  expect(
    within(banner).getByText(/^已更新到 0\.51\.0 \(7300\)。macOS 只允许你自己把输入法加入列表/),
  ).toBeDefined();
  expect(
    within(banner).getByText(/在左侧选「简体中文」，再选「水杉输入法」，然后点「添加」/),
  ).toBeDefined();
  expect(within(banner).getByText(/系统对所有第三方输入法都会显示的标准提示/)).toBeDefined();
  // macOS 27 does not let a process enable the source, so nothing offers to do it for the user.
  expect(within(banner).queryByRole("button", { name: /启用/ })).toBeNull();
  fireEvent.click(within(banner).getByRole("button", { name: "打开键盘设置" }));
  await waitFor(() => expect(openSettings).toHaveBeenCalledOnce());
  fireEvent.click(within(banner).getByRole("button", { name: "知道了" }));
  expect(screen.queryByRole("status", { name: "水杉输入法安装状态" })).toBeNull();
});

test("macOS names a system-wide copy of the input method even when everything else is current", async () => {
  render(
    <SettingsPage
      client={{
        load: vi.fn().mockResolvedValue(initial),
        save: vi.fn(),
        inputSourceStartup: {
          status: vi.fn().mockResolvedValue({
            action: "up_to_date",
            enabled: true,
            bundled_version: "0.50.0 (1)",
            installed_version: "0.50.0 (1)",
            system_bundles: ["/Library/Input Methods/水杉输入法.app"],
          }),
          openSettings: vi.fn(),
        },
        host: testHost({ platform: "macos" }),
      }}
    />,
  );
  const banner = await screen.findByRole("status", { name: "水杉输入法安装状态" });
  expect(within(banner).getByText(/\/Library\/Input Methods\/水杉输入法\.app/)).toBeDefined();
  expect(within(banner).queryByRole("button", { name: "打开键盘设置" })).toBeNull();
});

test("macOS stays quiet when the input method is current and enabled, and points to the manual button on failure", async () => {
  const quiet = vi.fn().mockResolvedValue({
    action: "up_to_date",
    enabled: true,
    bundled_version: "0.50.0 (1)",
    installed_version: "0.50.0 (2)",
  });
  const { unmount } = render(
    <SettingsPage
      client={{
        load: vi.fn().mockResolvedValue(initial),
        save: vi.fn(),
        inputSourceStartup: { status: quiet, openSettings: vi.fn() },
        host: testHost({ platform: "macos" }),
      }}
    />,
  );
  await settingsReady();
  await waitFor(() => expect(quiet).toHaveBeenCalledOnce());
  expect(screen.queryByLabelText("水杉输入法安装状态")).toBeNull();
  unmount();

  render(
    <SettingsPage
      client={{
        load: vi.fn().mockResolvedValue(initial),
        save: vi.fn(),
        inputSourceStartup: {
          status: vi.fn().mockResolvedValue({
            action: "failed",
            enabled: null,
            bundled_version: "0.50.0 (1)",
            installed_version: null,
          }),
          openSettings: vi.fn(),
        },
        host: testHost({ platform: "macos" }),
      }}
    />,
  );
  const banner = await screen.findByRole("alert", { name: "水杉输入法安装状态" });
  expect(within(banner).getByText(/点「修复」重试/)).toBeDefined();
  expect(within(banner).queryByRole("button", { name: "打开键盘设置" })).toBeNull();
});

test("macOS asks for a new login when a first install waits for the input source list", async () => {
  render(
    <SettingsPage
      client={{
        load: vi.fn().mockResolvedValue(initial),
        save: vi.fn(),
        inputSourceStartup: {
          status: vi.fn().mockResolvedValue({
            action: "login_required",
            enabled: false,
            bundled_version: "0.50.0 (1)",
            installed_version: "0.50.0 (1)",
          }),
          openSettings: vi.fn(),
        },
        host: testHost({ platform: "macos" }),
      }}
    />,
  );
  const banner = await screen.findByRole("status", { name: "水杉输入法安装状态" });
  expect(within(banner).getByText(/请注销并重新登录/)).toBeDefined();
  expect(within(banner).queryByRole("button", { name: "打开键盘设置" })).toBeNull();
});

test("macOS keeps reading the input source list while the notice waits for the user", async () => {
  vi.useFakeTimers({ shouldAdvanceTime: true });
  try {
    const status = vi
      .fn()
      .mockResolvedValueOnce({
        action: "up_to_date",
        enabled: false,
        bundled_version: "0.51.0 (7300)",
        installed_version: "0.51.0 (7300)",
      })
      .mockResolvedValue({
        action: "up_to_date",
        enabled: true,
        bundled_version: "0.51.0 (7300)",
        installed_version: "0.51.0 (7300)",
      });
    render(
      <SettingsPage
        client={{
          load: vi.fn().mockResolvedValue(initial),
          save: vi.fn(),
          inputSourceStartup: { status, openSettings: vi.fn() },
          host: testHost({ platform: "macos" }),
        }}
      />,
    );
    await screen.findByRole("status", { name: "水杉输入法安装状态" });
    // System Settings sits beside the window, so no focus event arrives; the interval still notices the added source.
    await vi.advanceTimersByTimeAsync(3000);
    await waitFor(() => expect(screen.queryByLabelText("水杉输入法安装状态")).toBeNull());
    expect(status).toHaveBeenCalledTimes(2);
    // Nothing is left to wait for, so the reads stop.
    await vi.advanceTimersByTimeAsync(9000);
    expect(status).toHaveBeenCalledTimes(2);
  } finally {
    vi.useRealTimers();
  }
});

test("macOS reads the input source again when the window regains focus, but not after a dismissal", async () => {
  const status = vi
    .fn()
    .mockResolvedValueOnce({
      action: "up_to_date",
      enabled: false,
      bundled_version: "0.51.0 (7300)",
      installed_version: "0.51.0 (7300)",
    })
    .mockResolvedValue({
      action: "up_to_date",
      enabled: true,
      bundled_version: "0.51.0 (7300)",
      installed_version: "0.51.0 (7300)",
    });
  render(
    <SettingsPage
      client={{
        load: vi.fn().mockResolvedValue(initial),
        save: vi.fn(),
        inputSourceStartup: { status, openSettings: vi.fn() },
        host: testHost({ platform: "macos" }),
      }}
    />,
  );
  await screen.findByRole("status", { name: "水杉输入法安装状态" });
  // The user added the source in System Settings and came back.
  fireEvent.focus(window);
  await waitFor(() => expect(screen.queryByLabelText("水杉输入法安装状态")).toBeNull());
  expect(status).toHaveBeenCalledTimes(2);
});

test("macOS keeps a dismissed input source notice hidden on later focus", async () => {
  const status = vi.fn().mockResolvedValue({
    action: "up_to_date",
    enabled: false,
    bundled_version: "0.51.0 (7300)",
    installed_version: "0.51.0 (7300)",
  });
  render(
    <SettingsPage
      client={{
        load: vi.fn().mockResolvedValue(initial),
        save: vi.fn(),
        inputSourceStartup: { status, openSettings: vi.fn() },
        host: testHost({ platform: "macos" }),
      }}
    />,
  );
  const banner = await screen.findByRole("status", { name: "水杉输入法安装状态" });
  fireEvent.click(within(banner).getByRole("button", { name: "知道了" }));
  fireEvent.focus(window);
  await settingsReady();
  expect(screen.queryByLabelText("水杉输入法安装状态")).toBeNull();
  expect(status).toHaveBeenCalledOnce();
});

test("the start-time input method report is macOS only", async () => {
  const status = vi.fn().mockResolvedValue({
    action: "installed",
    enabled: false,
    bundled_version: "0.50.0 (1)",
    installed_version: "0.50.0 (1)",
  });
  render(
    <SettingsPage
      client={{
        load: vi.fn().mockResolvedValue(initial),
        save: vi.fn(),
        inputSourceStartup: { status, openSettings: vi.fn() },
        host: testHost({ platform: "windows" }),
      }}
    />,
  );
  await settingsReady();
  expect(status).not.toHaveBeenCalled();
  expect(screen.queryByLabelText("水杉输入法安装状态")).toBeNull();
});

test("macOS 维护与诊断 page exposes reversible uninstall with explicit data removal", async () => {
  const uninstallInputSource = vi.fn().mockResolvedValue(undefined);
  render(
    <SettingsPage
      client={{
        load: vi.fn().mockResolvedValue(initial),
        save: vi.fn(),
        restartInputMethod: vi.fn().mockResolvedValue(undefined),
        uninstallInputSource,
        dataDirectory: {
          status: vi.fn().mockResolvedValue({ path: "/synthetic/default-state", isDefault: true }),
          pick: vi.fn(),
          move: vi.fn(),
        },
        host: testHost({ platform: "macos", restart_input_method: true, panel_windows: true }),
      }}
    />,
  );
  fireEvent.click(screen.getByRole("button", { name: /^(关于|关于水杉)$/ }));
  const about = await screen.findByRole("group", { name: "关于" });
  expect(within(about).getByText("© 2026 Metasequoia IME")).toBeDefined();
  // 卸载属于维护，不是产品信息：它已从「关于」移出，放在「维护与诊断」的最后。
  expect(within(about).queryByText("卸载水杉输入法")).toBeNull();
  const groupTitles = (scope: HTMLElement) =>
    [...scope.querySelectorAll("[data-group-title]")].map((node) => node.textContent);
  // 桌面上「帮助与反馈」并进「关于」，几组接在「版本与更新」后面。
  expect(groupTitles(about)).toEqual([
    "版本与更新",
    "帮助",
    "提交可复现的问题",
    "反馈与交流",
    "系统信息",
    "许可与隐私",
  ]);
  fireEvent.click(screen.getByRole("button", { name: /^(维护与诊断|维护诊断)$/ }));
  const developer = await screen.findByRole("group", { name: "维护与诊断" });
  expect(await within(developer).findByText("卸载水杉输入法")).toBeDefined();
  expect(await within(developer).findByText("/synthetic/default-state")).toBeDefined();
  // 基础的服务操作在前，破坏性的那个在最后。
  expect(groupTitles(developer)).toEqual([
    "输入法服务",
    "诊断日志",
    "命令行工具",
    "数据目录",
    "卸载",
  ]);
  const remove = screen.getByRole("checkbox", { name: /同时删除词库/ }) as HTMLInputElement;
  expect(remove.checked).toBe(false);
  fireEvent.click(screen.getByRole("button", { name: "卸载…" }));
  expect(uninstallInputSource).not.toHaveBeenCalled();
  expect(await screen.findByRole("alertdialog", { name: "确认卸载水杉输入法" })).toBeDefined();
  fireEvent.click(screen.getByRole("button", { name: "取消" }));
  expect(uninstallInputSource).not.toHaveBeenCalled();
  fireEvent.click(screen.getByRole("button", { name: "卸载…" }));
  fireEvent.click(screen.getByRole("button", { name: "确认卸载" }));
  await waitFor(() => expect(uninstallInputSource).toHaveBeenCalledWith(false));
  expect(await screen.findByText("输入法已移到废纸篓。")).toBeDefined();
  fireEvent.click(remove);
  fireEvent.click(screen.getByRole("button", { name: "卸载…" }));
  fireEvent.click(screen.getByRole("button", { name: "确认卸载" }));
  await waitFor(() => expect(uninstallInputSource).toHaveBeenCalledWith(true));
});

test("macOS developer page moves the shared data root only after an explicit confirmation", async () => {
  const status = vi.fn().mockResolvedValue({ path: "/synthetic/default-state", isDefault: true });
  const pick = vi.fn().mockResolvedValue("/synthetic/second-volume/MetasequoiaIME");
  const move = vi.fn().mockResolvedValue({
    path: "/synthetic/second-volume/MetasequoiaIME",
    isDefault: false,
    retainedOldData: false,
  });
  render(
    <SettingsPage
      client={{
        load: vi.fn().mockResolvedValue(initial),
        save: vi.fn(),
        dataDirectory: { status, pick, move },
        host: testHost({ platform: "macos", panel_windows: true }),
      }}
    />,
  );
  fireEvent.click(screen.getByRole("button", { name: /^(维护与诊断|维护诊断)$/ }));
  expect(await screen.findByText("/synthetic/default-state")).toBeDefined();
  expect(screen.getByText("（默认）")).toBeDefined();
  fireEvent.click(screen.getByRole("button", { name: "选择位置…" }));
  expect(await screen.findByText(/词库、学习记录、皮肤、剪贴板历史和设置将移动到/)).toBeDefined();
  expect(move).not.toHaveBeenCalled();
  await answerConfirm("confirm");
  await waitFor(() => expect(move).toHaveBeenCalledWith());
  expect(await screen.findByText(/数据已移动。设置窗口即将关闭/)).toBeDefined();
});

test("Linux developer page moves the data root and says the fixed configuration stays behind", async () => {
  const status = vi
    .fn()
    .mockResolvedValue({ path: "/synthetic/home/.config/msime-client", isDefault: true });
  const pick = vi
    .fn()
    .mockResolvedValueOnce("/synthetic/data/msime")
    .mockRejectedValueOnce({ code: "data_directory_picker_unavailable" });
  const move = vi.fn().mockResolvedValue({
    path: "/synthetic/data/msime",
    isDefault: false,
    retainedOldData: false,
  });
  render(
    <SettingsPage
      client={{
        load: vi.fn().mockResolvedValue(initial),
        save: vi.fn(),
        dataDirectory: { status, pick, move },
        host: testHost({ platform: "linux", panel_windows: true }),
      }}
    />,
  );
  fireEvent.click(screen.getByRole("button", { name: /^(维护与诊断|维护诊断)$/ }));
  expect(await screen.findByText("/synthetic/home/.config/msime-client")).toBeDefined();
  // 说明收进了组名旁的「?」，按整组（含气泡里的说明文字）读。
  expect(screen.getByRole("group", { name: "数据目录" }).closest("section")?.textContent).toContain(
    "凭据固定保存在 ~/.config/msime-client",
  );
  fireEvent.click(screen.getByRole("button", { name: "选择位置…" }));
  await answerConfirm("confirm");
  await waitFor(() => expect(move).toHaveBeenCalledWith());
  expect(await screen.findByText(/数据已移动。设置窗口即将关闭/)).toBeDefined();
  fireEvent.click(screen.getByRole("button", { name: "选择位置…" }));
  expect(await screen.findByText(/请安装 zenity 或 kdialog/)).toBeDefined();
  expect(move).toHaveBeenCalledTimes(1);
});

test("Linux data move reports busy input sessions and a restart it could not do", async () => {
  const status = vi
    .fn()
    .mockResolvedValue({ path: "/synthetic/home/.config/msime-client", isDefault: true });
  const pick = vi.fn().mockResolvedValue("/synthetic/data/msime");
  const move = vi
    .fn()
    .mockRejectedValueOnce({ code: "data_directory_busy" })
    .mockResolvedValueOnce({
      path: "/synthetic/data/msime",
      isDefault: false,
      retainedOldData: false,
      inputMethodRestarted: false,
    });
  render(
    <SettingsPage
      client={{
        load: vi.fn().mockResolvedValue(initial),
        save: vi.fn(),
        dataDirectory: { status, pick, move },
        host: testHost({ platform: "linux", panel_windows: true }),
      }}
    />,
  );
  fireEvent.click(screen.getByRole("button", { name: /^(维护与诊断|维护诊断)$/ }));
  expect(await screen.findByText("/synthetic/home/.config/msime-client")).toBeDefined();
  fireEvent.click(screen.getByRole("button", { name: "选择位置…" }));
  await answerConfirm("confirm");
  expect(await screen.findByText("输入法仍在使用数据目录，请稍后重试。")).toBeDefined();
  expect(screen.getByText("/synthetic/home/.config/msime-client")).toBeDefined();
  fireEvent.click(screen.getByRole("button", { name: "选择位置…" }));
  await answerConfirm("confirm");
  expect(
    await screen.findByText(
      "数据已移动。输入法未能自动重启，请手动重启输入法后再继续输入。设置窗口即将关闭，请重新打开后继续使用。",
    ),
  ).toBeDefined();
  expect(move).toHaveBeenCalledTimes(2);
});

test("shortcut page reflects enabled candidate mouse-wheel paging", async () => {
  const preferences = {
    ...initial.preferences,
    navigation: {
      minus_equal: true,
      comma_period: true,
      brackets: false,
      tab: true,
      page_up_down: true,
      mouse_wheel: true,
      arrows: true,
    },
  };
  render(
    <SettingsPage
      client={{ load: vi.fn().mockResolvedValue({ ...initial, preferences }), save: vi.fn() }}
    />,
  );
  await settingsReady();
  fireEvent.click(screen.getByRole("button", { name: /^(快捷键|按键设置)$/ }));
  expect(await screen.findByText("鼠标滚轮")).toBeDefined();
});

test("utility mode switches preserve defaults and drafts across pages", async () => {
  const client: SettingsClient = {
    load: vi.fn().mockResolvedValue(initial),
    save: vi.fn().mockImplementation(async (_revision, preferences) => ({
      ...initial,
      revision: 8,
      preferences,
    })),
  };
  render(<SettingsPage client={client} />);
  await settingsReady();
  fireEvent.click(screen.getByRole("button", { name: /^(输入|输入设置)$/ }));
  selectSettingsTab("进阶");
  const unicode = (await screen.findByRole("switch", {
    name: /^Unicode 便捷录入/,
  })) as HTMLInputElement;
  expect(unicode.checked).toBe(true);
  fireEvent.click(unicode);
  fireEvent.click(screen.getByRole("button", { name: /^(标点与翻译|标点翻译)$/ }));
  fireEvent.click(screen.getByRole("button", { name: /^(输入|输入设置)$/ }));
  selectSettingsTab("进阶");
  expect(unicode.checked).toBe(false);
  saveSettingsNow();
  await screen.findByText("已保存");
  expect(client.save).toHaveBeenCalledWith(7, {
    ...initial.preferences,
    local_modes: {
      unicode: false,
      date_time: true,
      quick_phrase: true,
      emoji: true,
      kaomoji: true,
      symbol: true,
      super_jianpin: true,
      temporary_english: true,
      temporary_japanese: true,
    },
  });
});

test("HarmonyOS phones and tablets hide the shortcut-mode settings while 2-in-1 keeps them", async () => {
  render(
    <SettingsPage
      client={{
        load: vi.fn().mockResolvedValue(initial),
        save: vi.fn(),
        host: testHost({ platform: "harmony", mobile_settings: true }),
      }}
    />,
  );
  await openInputSettings();
  expect(screen.queryByRole("region", { name: "快捷模式" })).toBeNull();
  expect(screen.queryByText("Shift+字母进入快捷模式")).toBeNull();
  // 日期时间混入候选作用于普通打字，手机和平板上仍要能关；快捷模式的开关一个都不列。
  const dateTime = screen.getByRole("region", { name: "日期时间候选" });
  expect(within(dateTime).getAllByRole("switch")).toHaveLength(2);
  expect(within(dateTime).getByRole("switch", { name: "日期时间混入候选" })).toBeTruthy();
  expect(within(dateTime).getByRole("switch", { name: "日期格式入口" })).toBeTruthy();
  expect(screen.queryByRole("switch", { name: /T 模式/ })).toBeNull();

  cleanup();
  render(
    <SettingsPage
      client={{
        load: vi.fn().mockResolvedValue(initial),
        save: vi.fn(),
        host: testHost({ platform: "harmony", mobile_settings: false }),
      }}
    />,
  );
  await openInputSettings("进阶");
  expect(screen.getByRole("region", { name: "快捷模式" })).toBeDefined();
});

test("macOS offers every local mode switch, downloaded catalogs included", async () => {
  const save = vi.fn().mockImplementation(async (_revision, preferences) => ({
    ...initial,
    revision: 8,
    preferences,
  }));
  render(
    <SettingsPage
      client={{
        load: vi.fn().mockResolvedValue(initial),
        save,
        host: testHost({ platform: "macos" }),
      }}
    />,
  );
  await settingsReady();
  fireEvent.click(screen.getByRole("button", { name: /^(输入|输入设置)$/ }));
  selectSettingsTab("进阶");
  expect(await screen.findByRole("switch", { name: /^快捷短语/ })).toBeDefined();
  expect(screen.getByRole("switch", { name: /^日期与时间/ })).toBeDefined();
  expect(screen.getByRole("switch", { name: /^Unicode/ })).toBeDefined();
  expect(screen.getByRole("switch", { name: /^超级简拼/ })).toBeDefined();
  expect(screen.getByRole("switch", { name: /^临时英文/ })).toBeDefined();
  // msime-others.db 随 macOS 发布包内置，Emoji 和颜文字一直可用；msime-japanese.dat 改为按需下载，临时日语的开关照常显示，词库下载前由运行时关闭这个模式，输入页另有下载入口。同样依赖 msime-english.db 的临时英文从未隐藏过。
  expect(screen.getByRole("switch", { name: /^Emoji/ })).toBeDefined();
  // 颜文字混输 sits on the same page under 候选与联想, so match the local mode alone.
  expect(screen.getByRole("switch", { name: /^颜文字(?!混输)/ })).toBeDefined();
  expect(screen.getByRole("switch", { name: /^符号快捷输入/ })).toBeDefined();
  expect(screen.getByRole("switch", { name: /^临时日语/ })).toBeDefined();
  fireEvent.click(screen.getByRole("switch", { name: /^Unicode/ }));
  saveSettingsNow();
  await screen.findByText("已保存");
  expect(save).toHaveBeenCalledWith(7, {
    ...initial.preferences,
    local_modes: {
      unicode: false,
      date_time: true,
      quick_phrase: true,
      emoji: true,
      kaomoji: true,
      symbol: true,
      super_jianpin: true,
      temporary_english: true,
      temporary_japanese: true,
    },
  });
});

test("clipboard history defaults off, clears when disabled, and saves independently", async () => {
  const clear = vi.fn().mockResolvedValue(undefined);
  const client: SettingsClient = {
    load: vi.fn().mockResolvedValue(initial),
    save: vi.fn().mockImplementation(async (_revision, preferences) => ({
      ...initial,
      revision: 8,
      preferences,
    })),
    clipboard: { clear },
  };
  render(<SettingsPage client={client} />);
  await settingsReady();
  fireEvent.click(screen.getByRole("button", { name: /^(剪贴板|剪贴管理)$/ }));
  const clipboard = (await screen.findByRole("switch", {
    name: "剪贴板历史",
  })) as HTMLInputElement;
  expect(clipboard.checked).toBe(false);
  fireEvent.click(clipboard);
  expect(clipboard.checked).toBe(true);
  fireEvent.click(clipboard);
  expect(clear).toHaveBeenCalledTimes(1);
  saveSettingsNow();
  await screen.findByText("已保存");
  expect(client.save).toHaveBeenCalledWith(7, { ...initial.preferences, clipboard_history: false });
});

test("clipboard history exposes timestamps, pinning, deletion and two-step clearing", async () => {
  let entries = [
    { text: "synthetic pinned", timestampMs: 1_789_000_000_000, pinned: true },
    { text: "synthetic recent", timestampMs: 1_788_000_000_000, pinned: false },
  ];
  const list = vi.fn().mockImplementation(async () => entries);
  const setPinned = vi.fn().mockImplementation(async (text: string, pinned: boolean) => {
    entries = entries.map((entry) => (entry.text === text ? { ...entry, pinned } : entry));
  });
  const remove = vi.fn().mockImplementation(async (text: string) => {
    entries = entries.filter((entry) => entry.text !== text);
  });
  const clear = vi.fn().mockImplementation(async () => {
    entries = [];
  });
  const snapshot = { ...initial, preferences: { ...initial.preferences, clipboard_history: true } };
  const client: SettingsClient = {
    load: vi.fn().mockResolvedValue(snapshot),
    save: vi.fn(),
    clipboard: { list, setPinned, remove, clear },
  };
  render(<SettingsPage client={client} />);
  await settingsReady();
  fireEvent.click(screen.getByRole("button", { name: /^(剪贴板|剪贴管理)$/ }));
  expect(await screen.findByText("synthetic pinned")).toBeDefined();
  fireEvent.click(screen.getByRole("tab", { name: "历史记录" }));
  expect(screen.getByText(/已固定/)).toBeDefined();

  fireEvent.click(screen.getByRole("button", { name: "固定剪贴板记录" }));
  await waitFor(() => expect(setPinned).toHaveBeenCalledWith("synthetic recent", true));
  expect(await screen.findAllByRole("button", { name: "取消固定剪贴板记录" })).toHaveLength(2);

  const recentRow = screen
    .getByText("synthetic recent")
    .closest("[data-clipboard-entry-row]") as HTMLElement;
  fireEvent.click(within(recentRow).getByRole("button", { name: "删除剪贴板记录" }));
  await waitFor(() => expect(remove).toHaveBeenCalledWith("synthetic recent"));
  await waitFor(() => expect(screen.queryByText("synthetic recent")).toBeNull());

  fireEvent.click(screen.getByRole("button", { name: "清空历史" }));
  expect(clear).not.toHaveBeenCalled();
  fireEvent.click(screen.getByRole("button", { name: "确认清空" }));
  await waitFor(() => expect(clear).toHaveBeenCalledTimes(1));
  expect(await screen.findByText("暂无历史记录")).toBeDefined();
});

test("clipboard history reloads when its page opens while an earlier list is pending", async () => {
  const stale = deferred<Array<{ text: string; timestampMs: number; pinned: boolean }>>();
  const list = vi
    .fn()
    .mockImplementationOnce(() => stale.promise)
    .mockResolvedValue([
      { text: "synthetic current", timestampMs: 1_789_000_000_000, pinned: false },
    ]);
  const snapshot = { ...initial, preferences: { ...initial.preferences, clipboard_history: true } };
  render(
    <SettingsPage
      initialPage="tools"
      client={{
        load: vi.fn().mockResolvedValue(snapshot),
        save: vi.fn(),
        clipboard: { list, clear: vi.fn() },
      }}
    />,
  );
  await settingsReady();
  await waitFor(() => expect(list).toHaveBeenCalledTimes(1));
  fireEvent.click(screen.getByRole("button", { name: /^(输入|输入设置)$/ }));
  fireEvent.click(screen.getByRole("button", { name: /^(剪贴板|剪贴管理)$/ }));
  await waitFor(() => expect(list).toHaveBeenCalledTimes(2));
  expect(await screen.findByText("synthetic current")).toBeDefined();
  await act(async () =>
    stale.resolve([{ text: "synthetic stale", timestampMs: 1_788_000_000_000, pinned: false }]),
  );
  expect(screen.queryByText("synthetic stale")).toBeNull();
});

/** 剪贴板历史从关到开并保存：保存回执里开关是开的，「剪贴板」页据此自动同步一次系统剪贴板。 */
function clipboardHistoryOffClient(clipboard: NonNullable<SettingsClient["clipboard"]>) {
  const save = vi.fn(async (revision: number, preferences: Preferences) => ({
    ...initial,
    revision: revision + 1,
    preferences,
  }));
  const client: SettingsClient = {
    load: vi.fn().mockResolvedValue({
      ...initial,
      preferences: { ...initial.preferences, clipboard_history: false },
    }),
    save,
    clipboard,
  };
  return { client, save };
}

async function turnClipboardHistoryOnAndSave(save: ReturnType<typeof vi.fn>) {
  fireEvent.click(screen.getByRole("switch", { name: "剪贴板历史" }));
  saveSettingsNow();
  await waitFor(() => expect(save).toHaveBeenCalled());
}

test("turning clipboard history on and saving syncs the system clipboard once, and there is no sync button", async () => {
  const list = vi.fn().mockResolvedValue([]);
  const sync = vi
    .fn()
    .mockResolvedValue([
      { text: "synthetic synced", timestampMs: 1_789_000_000_000, pinned: false },
    ]);
  const { client, save } = clipboardHistoryOffClient({ list, sync, clear: vi.fn() });
  render(<SettingsPage client={client} />);
  await settingsReady();
  fireEvent.click(screen.getByRole("button", { name: /^(剪贴板|剪贴管理)$/ }));
  expect(screen.queryByRole("button", { name: "从系统剪贴板同步" })).toBeNull();
  // 只打开开关、还没保存时不同步：宿主读的是保存后的开关。
  fireEvent.click(screen.getByRole("switch", { name: "剪贴板历史" }));
  expect(sync).not.toHaveBeenCalled();
  saveSettingsNow();
  await waitFor(() => expect(save).toHaveBeenCalled());
  expect(await screen.findByText("synthetic synced")).toBeDefined();
  expect(sync).toHaveBeenCalledTimes(1);
  // 之后离开再回来不会再同步。
  fireEvent.click(screen.getByRole("button", { name: /^(输入|输入设置)$/ }));
  fireEvent.click(screen.getByRole("button", { name: /^(剪贴板|剪贴管理)$/ }));
  await waitFor(() => expect(list).toHaveBeenCalledTimes(2));
  expect(sync).toHaveBeenCalledTimes(1);
});

test("opening the page with clipboard history already on does not sync", async () => {
  const list = vi.fn().mockResolvedValue([]);
  const sync = vi.fn().mockResolvedValue([]);
  const snapshot = { ...initial, preferences: { ...initial.preferences, clipboard_history: true } };
  render(
    <SettingsPage
      client={{
        load: vi.fn().mockResolvedValue(snapshot),
        save: vi.fn(),
        clipboard: { list, sync, clear: vi.fn() },
      }}
    />,
  );
  await settingsReady();
  fireEvent.click(screen.getByRole("button", { name: /^(剪贴板|剪贴管理)$/ }));
  await waitFor(() => expect(list).toHaveBeenCalledTimes(1));
  expect(sync).not.toHaveBeenCalled();
});

test("clipboard history ignores a list that finishes after the sync turning it on ran", async () => {
  const initialList = deferred<Array<{ text: string; timestampMs: number; pinned: boolean }>>();
  const list = vi.fn().mockImplementation(() => initialList.promise);
  const sync = vi
    .fn()
    .mockResolvedValue([
      { text: "synthetic synced", timestampMs: 1_789_000_000_000, pinned: false },
    ]);
  const { client, save } = clipboardHistoryOffClient({ list, sync, clear: vi.fn() });
  render(<SettingsPage client={client} />);
  await settingsReady();
  fireEvent.click(screen.getByRole("button", { name: /^(剪贴板|剪贴管理)$/ }));
  await turnClipboardHistoryOnAndSave(save);
  await waitFor(() => expect(list).toHaveBeenCalledTimes(1));
  expect(await screen.findByText("synthetic synced")).toBeDefined();

  await act(async () =>
    initialList.resolve([
      { text: "synthetic stale", timestampMs: 1_788_000_000_000, pinned: false },
    ]),
  );
  expect(screen.getByText("synthetic synced")).toBeDefined();
  expect(screen.queryByText("synthetic stale")).toBeNull();
});

test("clipboard history waits for the sync turning it on before accepting deletion", async () => {
  const pendingSync = deferred<Array<{ text: string; timestampMs: number; pinned: boolean }>>();
  const entry = { text: "synthetic record", timestampMs: 1_789_000_000_000, pinned: false };
  let entries = [entry];
  const list = vi.fn().mockImplementation(async () => entries);
  const remove = vi.fn().mockImplementation(async () => {
    entries = [];
  });
  const { client, save } = clipboardHistoryOffClient({
    list,
    sync: () => pendingSync.promise,
    remove,
    clear: vi.fn(),
  });
  render(<SettingsPage client={client} />);
  await settingsReady();
  fireEvent.click(screen.getByRole("button", { name: /^(剪贴板|剪贴管理)$/ }));
  await turnClipboardHistoryOnAndSave(save);
  const row = (await screen.findByText(entry.text)).closest(
    "[data-clipboard-entry-row]",
  ) as HTMLElement;
  fireEvent.click(screen.getByRole("tab", { name: "历史记录" }));
  const deleteButton = within(row).getByRole("button", {
    name: "删除剪贴板记录",
  }) as HTMLButtonElement;
  expect(deleteButton.disabled).toBe(true);
  fireEvent.click(deleteButton);
  expect(remove).not.toHaveBeenCalled();

  await act(async () => pendingSync.resolve([entry]));
  await waitFor(() => expect(deleteButton.disabled).toBe(false));
  fireEvent.click(deleteButton);
  await waitFor(() => expect(remove).toHaveBeenCalledWith(entry.text));
  expect(await screen.findByText("暂无历史记录")).toBeDefined();
});

test("clipboard history refreshes a deletion that finishes after leaving and reopening the page", async () => {
  const pendingDelete = deferred<void>();
  const entry = { text: "synthetic record", timestampMs: 1_789_000_000_000, pinned: false };
  let entries = [entry];
  const list = vi.fn().mockImplementation(async () => [...entries]);
  const remove = vi.fn().mockImplementation(async () => {
    await pendingDelete.promise;
    entries = [];
  });
  const snapshot = { ...initial, preferences: { ...initial.preferences, clipboard_history: true } };
  render(
    <SettingsPage
      client={{
        load: vi.fn().mockResolvedValue(snapshot),
        save: vi.fn(),
        clipboard: { list, remove, clear: vi.fn().mockResolvedValue(undefined) },
      }}
    />,
  );
  await settingsReady();
  fireEvent.click(screen.getByRole("button", { name: /^(剪贴板|剪贴管理)$/ }));
  const row = (await screen.findByText(entry.text)).closest(
    "[data-clipboard-entry-row]",
  ) as HTMLElement;
  fireEvent.click(screen.getByRole("tab", { name: "历史记录" }));
  fireEvent.click(within(row).getByRole("button", { name: "删除剪贴板记录" }));
  await waitFor(() => expect(remove).toHaveBeenCalledWith(entry.text));

  fireEvent.click(screen.getByRole("button", { name: /^(输入|输入设置)$/ }));
  fireEvent.click(screen.getByRole("button", { name: /^(剪贴板|剪贴管理)$/ }));
  await waitFor(() => expect(list).toHaveBeenCalledTimes(2));
  expect(screen.getByText(entry.text)).toBeDefined();
  const deleteButton = screen.getByRole("button", { name: "删除剪贴板记录" }) as HTMLButtonElement;
  expect(deleteButton.disabled).toBe(true);
  fireEvent.click(screen.getByRole("tab", { name: "设置" }));
  expect((screen.getByRole("switch", { name: "剪贴板历史" }) as HTMLInputElement).disabled).toBe(
    true,
  );
  fireEvent.click(screen.getByRole("tab", { name: "历史记录" }));

  await act(async () => pendingDelete.resolve());
  expect(screen.queryByText(entry.text)).toBeNull();
});

test("clipboard history applies a sync that finishes after leaving and reopening the page", async () => {
  const pendingSync = deferred<Array<{ text: string; timestampMs: number; pinned: boolean }>>();
  const oldEntry = { text: "synthetic old", timestampMs: 1_788_000_000_000, pinned: false };
  const newEntry = { text: "synthetic new", timestampMs: 1_789_000_000_000, pinned: false };
  const list = vi.fn().mockResolvedValue([oldEntry]);
  const { client, save } = clipboardHistoryOffClient({
    list,
    sync: () => pendingSync.promise,
    clear: vi.fn().mockResolvedValue(undefined),
  });
  render(<SettingsPage client={client} />);
  await settingsReady();
  fireEvent.click(screen.getByRole("button", { name: /^(剪贴板|剪贴管理)$/ }));
  await turnClipboardHistoryOnAndSave(save);
  expect(await screen.findByText(oldEntry.text)).toBeDefined();

  fireEvent.click(screen.getByRole("button", { name: /^(输入|输入设置)$/ }));
  fireEvent.click(screen.getByRole("button", { name: /^(剪贴板|剪贴管理)$/ }));
  await waitFor(() => expect(list).toHaveBeenCalledTimes(2));
  // 同步还没回来，开关保持不可用。
  expect((screen.getByRole("switch", { name: "剪贴板历史" }) as HTMLInputElement).disabled).toBe(
    true,
  );

  await act(async () => pendingSync.resolve([newEntry]));
  expect(screen.getByText(newEntry.text)).toBeDefined();
  expect(screen.queryByText(oldEntry.text)).toBeNull();
});

test("clipboard history ignores a pending list after its switch is turned off and on", async () => {
  const pendingList = deferred<Array<{ text: string; timestampMs: number; pinned: boolean }>>();
  const list = vi
    .fn()
    .mockImplementationOnce(() => pendingList.promise)
    .mockResolvedValue([]);
  const snapshot = { ...initial, preferences: { ...initial.preferences, clipboard_history: true } };
  render(
    <SettingsPage
      client={{
        load: vi.fn().mockResolvedValue(snapshot),
        save: vi.fn(),
        clipboard: { list, clear: vi.fn().mockResolvedValue(undefined) },
      }}
    />,
  );
  await settingsReady();
  fireEvent.click(screen.getByRole("button", { name: /^(剪贴板|剪贴管理)$/ }));
  await waitFor(() => expect(list).toHaveBeenCalledTimes(1));
  const history = screen.getByRole("switch", { name: "剪贴板历史" });
  fireEvent.click(history);
  fireEvent.click(history);
  await act(async () =>
    pendingList.resolve([
      { text: "synthetic stale", timestampMs: 1_788_000_000_000, pinned: false },
    ]),
  );
  expect(screen.queryByText("synthetic stale")).toBeNull();
});

test("iOS clipboard history follows keyboard permission instead of the desktop preference", async () => {
  const list = vi
    .fn()
    .mockResolvedValue([
      { text: "synthetic mobile", timestampMs: 1_789_000_000_000, pinned: false },
    ]);
  const sync = vi.fn();
  const clear = vi.fn().mockResolvedValue(undefined);
  const client: SettingsClient = {
    load: vi.fn().mockResolvedValue(initial),
    save: vi.fn(),
    host: testHost({ platform: "ios" }),
    clipboard: { clear, list, sync },
  };
  render(<SettingsPage client={client} />);
  await settingsReady();
  fireEvent.click(screen.getByRole("button", { name: /^(剪贴板|剪贴管理)$/ }));
  expect(await screen.findByText("synthetic mobile")).toBeDefined();
  expect(screen.queryByRole("switch", { name: "剪贴板历史" })).toBeNull();
  expect(screen.queryByRole("button", { name: "从系统剪贴板同步" })).toBeNull();
  expect(screen.getAllByText(/允许完全访问/).length).toBeGreaterThan(0);
});

test("dictionary manager queries, edits and removes Engine entries", async () => {
  const quick = { kind: "quick_phrase" as const, key: "x", value: "fixture", weight: 100000 };
  const list = vi.fn().mockResolvedValue({
    entries: [quick, { kind: "pinyin" as const, key: "ni", value: "你好", weight: 100 }],
    has_more: false,
  });
  const edit = vi.fn().mockResolvedValue(undefined);
  const client: SettingsClient = {
    load: vi.fn().mockResolvedValue(initial),
    save: vi.fn(),
    dictionary: { list, edit },
  };
  render(<SettingsPage client={client} />);
  await settingsReady();
  fireEvent.click(screen.getByRole("button", { name: /^(词库|词库管理)$/ }));
  const dictionaryTabs = screen.getByRole("tablist", { name: "词库设置分类" });
  expect(
    within(dictionaryTabs).getByRole("tab", { name: "查找词库" }).getAttribute("aria-selected"),
  ).toBe("true");
  fireEvent.click(within(dictionaryTabs).getByRole("tab", { name: "管理词库" }));
  expect(screen.queryByRole("region", { name: "本地词库管理" })).toBeNull();
  fireEvent.click(within(dictionaryTabs).getByRole("tab", { name: "查找词库" }));
  expect(await screen.findByText("fixture")).toBeDefined();
  expect(list).toHaveBeenCalledWith(0, 100, "quick_phrase", "");
  expect(
    within(screen.getByRole("region", { name: "本地词库管理" })).queryByText("你好"),
  ).toBeNull();
  // The host now selects the kind and code prefix instead of the client
  // filtering a page it had already fetched.
  expect(list).toHaveBeenCalledWith(0, 100, "quick_phrase", "");
  fireEvent.click(screen.getByRole("button", { name: "编辑" }));
  fireEvent.change(screen.getByLabelText(/^短语/), { target: { value: "updated" } });
  // The entry editor has its own 保存; 保存设置 in the footer writes the preferences document and
  // never touches the dictionary. A rename of the footer button swept this one up with it.
  fireEvent.click(screen.getByRole("button", { name: "保存" }));
  await waitFor(() =>
    expect(edit).toHaveBeenCalledWith(
      quick,
      { ...quick, value: "updated" },
      expect.stringMatching(/^ui-edit-/),
    ),
  );
  // Deletion is not undoable, so it asks first.
  fireEvent.click(await screen.findByRole("button", { name: "删除" }));
  await answerConfirm("confirm");
  await waitFor(() =>
    expect(edit).toHaveBeenCalledWith(quick, null, expect.stringMatching(/^ui-remove-/)),
  );
});

test("dictionary lookup waits for the current debounced query", async () => {
  const entry = { kind: "pinyin" as const, key: "ni'hao", value: "你好", weight: 100 };
  const list = vi.fn().mockResolvedValue({ entries: [entry], has_more: false });
  const client: SettingsClient = {
    load: vi.fn().mockResolvedValue(initial),
    save: vi.fn(),
    dictionary: { list, edit: vi.fn() },
  };
  render(<SettingsPage client={client} />);
  await settingsReady();
  fireEvent.click(screen.getByRole("button", { name: /^(词库|词库管理)$/ }));
  fireEvent.change(await screen.findByLabelText("本地词库类型"), {
    target: { value: "pinyin" },
  });
  const query = await screen.findByRole("searchbox", { name: "词条或编码" });
  fireEvent.change(query, { target: { value: "你好" } });
  await waitFor(() => expect(list).toHaveBeenLastCalledWith(0, 100, "pinyin", "你好"));
  expect(await screen.findByText("你好")).toBeDefined();
});

test("a pinyin prefix typed without separators keeps the rows the host matched", async () => {
  const nihao = { kind: "pinyin" as const, key: "ni'hao", value: "你好", weight: 100 };
  const other = { kind: "pinyin" as const, key: "zai'jian", value: "再见", weight: 100 };
  // The first answer is the shared host's (it already matched `nihao` to `ni'hao`); the second is a host that ignores the query, like the mobile personal dictionary.
  const list = vi
    .fn()
    .mockResolvedValueOnce({ entries: [], has_more: false })
    .mockResolvedValueOnce({ entries: [nihao], has_more: false })
    .mockResolvedValueOnce({ entries: [nihao, other], has_more: false });
  const client: SettingsClient = {
    load: vi.fn().mockResolvedValue(initial),
    save: vi.fn(),
    dictionary: { list, edit: vi.fn() },
  };
  render(<SettingsPage client={client} />);
  await settingsReady();
  fireEvent.click(screen.getByRole("button", { name: /^(词库|词库管理)$/ }));
  fireEvent.change(await screen.findByLabelText("本地词库类型"), { target: { value: "pinyin" } });
  await waitFor(() => expect(list).toHaveBeenCalledTimes(1));
  fireEvent.change(screen.getByRole("searchbox", { name: "词条或编码" }), {
    target: { value: "NiHao" },
  });
  const results = await screen.findByRole("list", { name: "词库查询结果" });
  expect(list).toHaveBeenLastCalledWith(0, 100, "pinyin", "NiHao");
  expect(await within(results).findByText("你好")).toBeDefined();
  fireEvent.change(screen.getByRole("searchbox", { name: "词条或编码" }), {
    target: { value: "NiHao " },
  });
  await waitFor(() => expect(list).toHaveBeenCalledTimes(3));
  await waitFor(() => expect(within(results).queryByText("再见")).toBeNull());
  expect(within(results).getByText("你好")).toBeDefined();
});

test("local dictionary searches Chinese words and clearly reports no match", async () => {
  const entry = { kind: "pinyin" as const, key: "he'cheng", value: "合成", weight: 10 };
  const list = vi
    .fn()
    .mockResolvedValueOnce({ entries: [], has_more: false })
    .mockResolvedValueOnce({ entries: [entry], has_more: false })
    .mockResolvedValueOnce({ entries: [], has_more: false });
  const client: SettingsClient = {
    load: vi.fn().mockResolvedValue(initial),
    save: vi.fn(),
    dictionary: { list, edit: vi.fn() },
  };
  render(<SettingsPage client={client} />);
  await settingsReady();
  fireEvent.click(screen.getByRole("button", { name: /^(词库|词库管理)$/ }));
  fireEvent.change(await screen.findByLabelText("本地词库类型"), { target: { value: "pinyin" } });
  await waitFor(() => expect(list).toHaveBeenCalledTimes(1));
  const query = screen.getByRole("searchbox", { name: "词条或编码" });
  fireEvent.change(query, { target: { value: "合成" } });
  const results = await screen.findByRole("list", { name: "词库查询结果" });
  expect(await within(results).findByText("合成")).toBeDefined();
  expect(list).toHaveBeenLastCalledWith(0, 100, "pinyin", "合成");
  fireEvent.change(query, { target: { value: "无匹配合成词" } });
  await waitFor(() => expect(screen.queryByRole("list", { name: "词库查询结果" })).toBeNull());
  expect(screen.getAllByText("未找到匹配词条").length).toBeGreaterThan(0);
  expect(screen.queryByText("输入关键词后查看拼音词条")).toBeNull();
});

test("a refused pinyin entry says why instead of asking for a retry", async () => {
  const edit = vi.fn().mockRejectedValue({ code: "dictionary_invalid_entry" });
  const client: SettingsClient = {
    load: vi.fn().mockResolvedValue(initial),
    save: vi.fn(),
    dictionary: {
      list: vi.fn().mockResolvedValue({ entries: [], has_more: false }),
      edit,
    },
  };
  render(<SettingsPage client={client} />);
  await settingsReady();
  fireEvent.click(screen.getByRole("button", { name: /^(词库|词库管理)$/ }));
  fireEvent.change(await screen.findByLabelText("本地词库类型"), { target: { value: "pinyin" } });
  fireEvent.click(await screen.findByRole("button", { name: "新增词条" }));
  fireEvent.change(screen.getByRole("textbox", { name: "编码" }), {
    target: { value: "nhao" },
  });
  fireEvent.change(screen.getByRole("textbox", { name: "词条" }), {
    target: { value: "你好" },
  });
  fireEvent.click(screen.getByRole("button", { name: "保存" }));
  const alert = await screen.findByRole("alert");
  expect(alert.textContent).toContain("完整音节");
  expect(alert.textContent).toContain("音节数需与汉字数一致");
  expect(alert.textContent).not.toContain("稍后重试");
});

test("dictionary manager creates entries with the Windows settings default weight", async () => {
  const edit = vi.fn().mockResolvedValue(undefined);
  const client: SettingsClient = {
    load: vi.fn().mockResolvedValue(initial),
    save: vi.fn(),
    dictionary: {
      list: vi.fn().mockResolvedValue({ entries: [], has_more: false }),
      edit,
    },
  };
  render(<SettingsPage client={client} />);
  await settingsReady();
  fireEvent.click(screen.getByRole("button", { name: /^(词库|词库管理)$/ }));
  fireEvent.click(await screen.findByRole("button", { name: "新增词条" }));
  expect(screen.getByRole("spinbutton", { name: "权重" })).toHaveProperty("value", "10");
  fireEvent.change(screen.getByRole("textbox", { name: "编码" }), {
    target: { value: "fixture-code" },
  });
  fireEvent.change(screen.getByRole("textbox", { name: /^短语/ }), {
    target: { value: "synthetic phrase" },
  });
  fireEvent.click(screen.getByRole("button", { name: "保存" }));
  await waitFor(() =>
    expect(edit).toHaveBeenCalledWith(
      null,
      {
        kind: "quick_phrase",
        key: "fixture-code",
        value: "synthetic phrase",
        weight: 10,
      },
      expect.stringMatching(/^ui-add-/),
    ),
  );
});

function exportingDictionaryClient(saveExport?: SettingsClient["saveExport"]): SettingsClient {
  return {
    load: vi.fn().mockResolvedValue(initial),
    save: vi.fn(),
    ...(saveExport ? { saveExport } : {}),
    dictionary: {
      list: vi.fn().mockImplementation(async (_offset: number, _limit: number, kind?: string) => ({
        entries:
          kind === "quick_phrase"
            ? [{ kind: "quick_phrase", key: "fixture", value: "synthetic phrase", weight: 10 }]
            : [],
        has_more: false,
      })),
      edit: vi.fn(),
      export: vi
        .fn()
        .mockResolvedValue({ text: "synthetic phrase\tfixture\t10\n", has_more: false }),
    },
  };
}

test("a host-saved dictionary export reports the path only once the host has written it", async () => {
  let written: (path: string) => void = () => undefined;
  const saveExport = vi.fn(
    () =>
      new Promise<string>((resolve) => {
        written = resolve;
      }),
  );
  const createObjectURL = vi.fn(() => "blob:fixture");
  Object.defineProperty(URL, "createObjectURL", { configurable: true, value: createObjectURL });
  render(<SettingsPage client={exportingDictionaryClient(saveExport)} />);
  await settingsReady();
  fireEvent.click(screen.getByRole("button", { name: /^(词库|词库管理)$/ }));
  // 导出在「管理词库」标签；结果要在用户点按钮的这个标签上看得到。
  selectDictionaryTab("管理词库");
  fireEvent.click(await screen.findByRole("button", { name: "导出当前类型" }));
  await waitFor(() =>
    expect(saveExport).toHaveBeenCalledWith(
      "水杉IME-快捷短语用户词库.txt",
      "\ufeffsynthetic phrase\tfixture\t10\n",
    ),
  );
  expect(screen.queryByText(/已导出/)).toBeNull();
  await act(async () => written("/Users/fixture/Downloads/水杉IME-快捷短语用户词库 (2).txt"));
  await findVisibleText(
    "已导出 1 条用户词条到 /Users/fixture/Downloads/水杉IME-快捷短语用户词库 (2).txt。",
  );

  const exportAll = screen.getByRole<HTMLButtonElement>("button", { name: "导出全部" });
  // The previous export holds the dictionary buttons until it settles.
  await waitFor(() => expect(exportAll.disabled).toBe(false));
  fireEvent.click(exportAll);
  await waitFor(() =>
    expect(saveExport).toHaveBeenLastCalledWith(
      "水杉用户词库.txt",
      "# 类别\t编码\t词条\t权重\n快捷短语\tfixture\tsynthetic phrase\t10\n",
    ),
  );
  expect(screen.queryByText(/已导出全部/)).toBeNull();
  await act(async () => written("/Users/fixture/Downloads/水杉用户词库.txt"));
  await findVisibleText("已导出全部 1 条用户词条到 /Users/fixture/Downloads/水杉用户词库.txt。");
  // The host wrote the file, so the page must not also start a download the webview would drop.
  expect(createObjectURL).not.toHaveBeenCalled();
});

test("a refused host-saved dictionary export shows an error and never claims success", async () => {
  const saveExport = vi.fn().mockRejectedValue({ code: "storage" });
  render(<SettingsPage client={exportingDictionaryClient(saveExport)} />);
  await settingsReady();
  fireEvent.click(screen.getByRole("button", { name: /^(词库|词库管理)$/ }));
  // 导出在「管理词库」标签；结果要在用户点按钮的这个标签上看得到。
  selectDictionaryTab("管理词库");
  fireEvent.click(await screen.findByRole("button", { name: "导出当前类型" }));
  expect((await screen.findByRole("alert")).textContent).toBe("无法写入“下载”文件夹，词库未导出。");
  const exportAll = screen.getByRole<HTMLButtonElement>("button", { name: "导出全部" });
  // The previous export holds the dictionary buttons until it settles.
  await waitFor(() => expect(exportAll.disabled).toBe(false));
  fireEvent.click(exportAll);
  await waitFor(() => expect(saveExport).toHaveBeenCalledTimes(2));
  expect((await screen.findByRole("alert")).textContent).toBe("无法写入“下载”文件夹，词库未导出。");
  expect(screen.queryByText(/已导出/)).toBeNull();
  expect(screen.queryByText("正在读取全部用户词库…")).toBeNull();
});

test("a host save picker the user closes cancels the export without an error or a success", async () => {
  const saveExport = vi.fn().mockResolvedValue(null);
  render(<SettingsPage client={exportingDictionaryClient(saveExport)} />);
  await settingsReady();
  fireEvent.click(screen.getByRole("button", { name: /^(词库|词库管理)$/ }));
  // 导出在「管理词库」标签；结果要在用户点按钮的这个标签上看得到。
  selectDictionaryTab("管理词库");
  fireEvent.click(await screen.findByRole("button", { name: "导出当前类型" }));
  await findVisibleText("已取消导出。");
  expect(screen.queryByRole("alert")).toBeNull();
  expect(screen.queryByText(/已导出/)).toBeNull();
});

test("a host that names its own export failure has that message shown", async () => {
  const saveExport = vi.fn().mockRejectedValue(new Error("无法保存导出文件，词库未导出。"));
  render(<SettingsPage client={exportingDictionaryClient(saveExport)} />);
  await settingsReady();
  fireEvent.click(screen.getByRole("button", { name: /^(词库|词库管理)$/ }));
  // 导出在「管理词库」标签；结果要在用户点按钮的这个标签上看得到。
  selectDictionaryTab("管理词库");
  fireEvent.click(await screen.findByRole("button", { name: "导出当前类型" }));
  expect((await screen.findByRole("alert")).textContent).toBe("无法保存导出文件，词库未导出。");
  expect(screen.queryByText(/已导出/)).toBeNull();
});

test("a host without saveExport keeps the download link", async () => {
  const createObjectURL = vi.fn(() => "blob:fixture");
  Object.defineProperty(URL, "createObjectURL", { configurable: true, value: createObjectURL });
  Object.defineProperty(URL, "revokeObjectURL", { configurable: true, value: vi.fn() });
  const click = vi.spyOn(HTMLAnchorElement.prototype, "click").mockImplementation(() => undefined);
  render(<SettingsPage client={exportingDictionaryClient()} />);
  await settingsReady();
  fireEvent.click(screen.getByRole("button", { name: /^(词库|词库管理)$/ }));
  // 导出在「管理词库」标签；结果要在用户点按钮的这个标签上看得到。
  selectDictionaryTab("管理词库");
  fireEvent.click(await screen.findByRole("button", { name: "导出当前类型" }));
  await findVisibleText("已导出 1 条用户词条。");
  expect(createObjectURL).toHaveBeenCalledTimes(1);
  expect(click).toHaveBeenCalledTimes(1);
  click.mockRestore();
});

// 查询与管理标签共用个人词库类型，实际导出也必须使用管理标签中的当前选择。
test("the desktop transfer kind stays synchronized with lookup and export", async () => {
  const client = exportingDictionaryClient(vi.fn().mockResolvedValue("synthetic-export.tsv"));
  render(<SettingsPage client={client} />);
  await settingsReady();
  fireEvent.click(screen.getByRole("button", { name: /^(词库|词库管理)$/ }));
  const kind = screen.getByRole<HTMLSelectElement>("combobox", { name: "本地词库类型" });
  await waitFor(() => expect(kind.disabled).toBe(false));
  fireEvent.change(kind, { target: { value: "pinyin" } });
  await waitFor(() => expect(kind.disabled).toBe(false));
  selectDictionaryTab("管理词库");
  const transfer = screen.getByRole("region", { name: "导入与导出" });
  const managedKind = within(transfer).getByRole<HTMLSelectElement>("combobox", {
    name: "管理词库类型",
  });
  expect(managedKind.value).toBe("pinyin");
  expect(transfer.textContent).toContain("导入和导出个人新增词条");
  await waitFor(() => expect(managedKind.disabled).toBe(false));
  fireEvent.change(managedKind, { target: { value: "wubi" } });
  await waitFor(() => expect(managedKind.disabled).toBe(false));
  fireEvent.click(within(transfer).getByRole("button", { name: "导出当前类型" }));
  await waitFor(() =>
    expect(client.dictionary!.export).toHaveBeenCalledWith("wubi", "standard", 0, 1000),
  );
  selectDictionaryTab("查词库");
  expect(screen.getByRole<HTMLSelectElement>("combobox", { name: "本地词库类型" }).value).toBe(
    "wubi",
  );
});

// 没有本地词库的桌面宿主没有可查的东西：只剩「管理词库」一项，不画只有一个标签的标签栏，直接展示管理内容，打开词库页也不落在一张空白的标签上。
test("a desktop host without the local dictionary shows 管理词库 without a tab list", async () => {
  render(
    <SettingsPage
      initialPage="dictionary"
      client={{
        load: vi.fn().mockResolvedValue(initial),
        save: vi.fn(),
        openCloudDictionary: vi.fn().mockResolvedValue(undefined),
        host: testHost({ platform: "windows" }),
      }}
    />,
  );
  await settingsReady();
  expect(screen.queryByRole("tablist", { name: "词库设置分类" })).toBeNull();
  expect(screen.queryByRole("tab", { name: "管理词库" })).toBeNull();
  // `getByRole` 跳过隐藏的元素：云词库入口就在用户眼前。
  expect(screen.getByRole("region", { name: "云词库" })).toBeTruthy();
  expect(screen.getByRole("button", { name: "打开云词库" })).toBeTruthy();
});

test("dictionary fallback import uses 10000 by default and preserves an explicit zero", async () => {
  const edit = vi.fn().mockResolvedValue(undefined);
  const client: SettingsClient = {
    load: vi.fn().mockResolvedValue(initial),
    save: vi.fn(),
    dictionary: {
      list: vi.fn().mockResolvedValue({ entries: [], has_more: false }),
      edit,
    },
  };
  render(<SettingsPage client={client} />);
  await settingsReady();
  fireEvent.click(screen.getByRole("button", { name: /^(词库|词库管理)$/ }));
  // 导入在词库页「管理词库」标签的「导入与导出」组。
  selectDictionaryTab("管理词库");
  const manager = screen.getByRole("region", { name: "导入与导出" });
  fireEvent.change(within(manager).getByLabelText("导入"), {
    target: {
      files: [
        new File(["synthetic default\tdefault-code\nsynthetic zero\tzero-code\t0\n"], "words.tsv"),
      ],
    },
  });
  await waitFor(() => expect(edit).toHaveBeenCalledTimes(2));
  expect(edit).toHaveBeenNthCalledWith(
    1,
    null,
    {
      kind: "quick_phrase",
      key: "default-code",
      value: "synthetic default",
      weight: 10000,
    },
    expect.stringMatching(/^ui-import-/),
  );
  expect(edit).toHaveBeenNthCalledWith(
    2,
    null,
    {
      kind: "quick_phrase",
      key: "zero-code",
      value: "synthetic zero",
      weight: 0,
    },
    expect.stringMatching(/^ui-import-/),
  );
});

test("dictionary manager pages through entries instead of loading the whole dictionary", async () => {
  const page = (offset: number, count: number, has_more: boolean) => ({
    entries: Array.from({ length: count }, (_, index) => ({
      kind: "pinyin" as const,
      key: `k${offset + index}`,
      value: `词${offset + index}`,
      weight: 100,
    })),
    has_more,
  });
  const list = vi
    .fn()
    .mockResolvedValueOnce({ entries: [], has_more: false })
    .mockResolvedValueOnce(page(0, 100, true))
    .mockResolvedValueOnce(page(100, 20, false));
  const client: SettingsClient = {
    load: vi.fn().mockResolvedValue(initial),
    save: vi.fn(),
    dictionary: { list, edit: vi.fn() },
  };
  render(<SettingsPage client={client} />);
  await settingsReady();
  fireEvent.click(screen.getByRole("button", { name: /^(词库|词库管理)$/ }));
  // 类型切换会取消上一条防抖查询，先等这个用例预设的空页返回。
  await waitFor(() => expect(list).toHaveBeenCalledTimes(1));
  fireEvent.change(await screen.findByLabelText("本地词库类型"), { target: { value: "pinyin" } });
  await waitFor(() => expect(list).toHaveBeenCalledTimes(2));
  expect(await screen.findByText("第 1–100 条，后面还有结果")).toBeDefined();
  // This case selected 拼音, so that is the kind the host is asked for.
  expect(list).toHaveBeenCalledWith(0, 100, "pinyin", "");
  // 切换类型只发出一次防抖查询，前一次调用返回进入页面时的空页。
  expect(list).toHaveBeenCalledTimes(2);
  expect(screen.getByRole("button", { name: "上一页" })).toHaveProperty("disabled", true);
  const results = screen.getByRole("list", { name: "词库查询结果" });
  results.scrollTop = 480;
  fireEvent.click(screen.getByRole("button", { name: "下一页" }));
  expect(results.scrollTop).toBe(0);
  expect(await screen.findByText("第 101–120 条")).toBeDefined();
  expect(list).toHaveBeenLastCalledWith(100, 100, "pinyin", "");
  expect(screen.getByRole("button", { name: "下一页" })).toHaveProperty("disabled", true);
  expect(screen.getByRole("button", { name: "上一页" })).toHaveProperty("disabled", false);
});

test("dictionary manager ignores a stale page response", async () => {
  let resolveFirst: ((value: { entries: never[]; has_more: boolean }) => void) | undefined;
  let resolveSecond:
    | ((value: {
        entries: { kind: "pinyin"; key: string; value: string; weight: number }[];
        has_more: boolean;
      }) => void)
    | undefined;
  const list = vi
    .fn()
    .mockImplementationOnce(
      () =>
        new Promise((resolve) => {
          resolveFirst = resolve as typeof resolveFirst;
        }),
    )
    .mockImplementationOnce(
      () =>
        new Promise((resolve) => {
          resolveSecond = resolve as typeof resolveSecond;
        }),
    );
  const client: SettingsClient = {
    load: vi.fn().mockResolvedValue(initial),
    save: vi.fn(),
    dictionary: { list, edit: vi.fn() },
  };
  render(<SettingsPage client={client} />);
  await settingsReady();
  fireEvent.click(screen.getByRole("button", { name: /^(词库|词库管理)$/ }));
  const kind = screen.getByLabelText("本地词库类型");
  await waitFor(() => expect(list).toHaveBeenCalledTimes(1));
  act(() => {
    fireEvent.change(kind, { target: { value: "pinyin" } });
  });
  await waitFor(() => expect(list).toHaveBeenCalledTimes(2));
  resolveSecond?.({
    entries: [{ kind: "pinyin", key: "new", value: "新结果", weight: 100 }],
    has_more: false,
  });
  await screen.findByText("新结果");
  resolveFirst?.({ entries: [], has_more: false });
  await act(async () => {
    await Promise.resolve();
  });
  expect(screen.getByText("新结果")).toBeDefined();
  expect(screen.queryByText("查询失败，请重试")).toBeNull();
});

test("diagnostic logging starts off and each host is saved separately", async () => {
  const client: SettingsClient = {
    load: vi.fn().mockResolvedValue(initial),
    save: vi.fn().mockImplementation(async (_revision, preferences) => ({
      ...initial,
      revision: 8,
      preferences,
    })),
  };
  render(<SettingsPage client={client} />);
  await settingsReady();
  fireEvent.click(screen.getByRole("button", { name: /^(关于|关于水杉)$/ }));
  const server = (await screen.findByLabelText("Server 端日志")) as HTMLInputElement;
  const tsf = screen.getByLabelText("TSF 端日志") as HTMLInputElement;
  // A configuration that never mentioned diagnostics must not start logging.
  expect(server.checked).toBe(false);
  expect(tsf.checked).toBe(false);
  fireEvent.click(server);
  saveSettingsNow();
  await screen.findByText("已保存");
  expect(client.save).toHaveBeenCalledWith(7, {
    ...initial.preferences,
    diagnostic_log: { server: true, tsf: false },
  });
  expect(server.checked).toBe(true);
  expect(tsf.checked).toBe(false);
});

test("Linux diagnostics expose the IBus host logger without a TSF switch", async () => {
  const host: HostCapabilities = {
    platform: "linux",
    restart_input_method: true,
    panel_windows: true,
    ime_mode_scope: true,
    typing_statistics: false,
    fuzzy_pinyin: true,
    system_fonts: true,
    window_chrome: true,
    floating_toolbar: true,
    floating_toolbar_appearance: false,
    floating_toolbar_components: false,
    mode_switch_shortcuts: true,
    panel_shortcuts: true,
    voice_capture_devices: true,
    candidate_font_controls: false,
    candidate_row_colors: true,
    candidate_selection_appearance: false,
    candidate_follow_cursor: false,
    mobile_settings: false,
    vocabulary_review: false,
    floating_toolbar_handwriting: false,
    floating_toolbar_voice: false,
    floating_toolbar_input_scheme: false,
    number_row_selection: false,
    candidate_preedit_font: true,
    candidate_page_number: false,
    candidate_border_color: false,
    candidate_window_scale: false,
    candidate_window_opacity: false,
    candidate_corner_radius: false,
    candidate_padding: false,
    input_mode_hud: false,
    input_mode_status_item: false,
    candidate_english_font: false,
    english_suggestions: false,
    helpcode_shift_entry: false,
    skin_directory_import: false,
    touch_toolbar_components: false,
    shuangpin_preedit: false,
    maintenance_shortcuts: false,
    fullwidth_chord: false,
    voice_provider_settings: true,
    voice_stream_preedit: true,
    character_width: true,
    ai_provider_credentials: true,
    voice_commit_mode: false,
    key_sound: false,
    plugin_triggers: false,
    music: false,
    typing_effects: false,
    wordbook_packs: false,
    symbol_set_packs: false,
    input_schemes: ["quanpin", "shuangpin", "wubi", "japanese", "korean"],
  };
  render(
    <SettingsPage client={{ load: vi.fn().mockResolvedValue(initial), save: vi.fn(), host }} />,
  );
  await settingsReady();
  fireEvent.click(screen.getByRole("button", { name: /^(关于|关于水杉)$/ }));
  const log = await screen.findByLabelText("输入法宿主日志");
  // Both Linux frameworks write the log, and the user needs to know which file to send.
  // The switch is named by its row and described by the row's text.
  const description =
    document.getElementById(log.getAttribute("aria-describedby") ?? "")?.textContent ?? "";
  expect(description).toContain("Fcitx5");
  expect(description).toContain("diagnostic.log");
  // The Linux hosts log focus, preference, menu-save and failure stages only; they time nothing and have no server link to trace, so the copy must not promise either.
  expect(description).toContain("操作失败的阶段");
  // IBus refreshes the dictionary generation before the log is configured, so only the maintenance release is promised for both hosts.
  expect(description).toContain("词库维护时释放会话");
  expect(description).not.toContain("词库刷新");
  expect(description).not.toContain("延迟");
  expect(description).not.toContain("通信");
  expect(screen.queryByLabelText("TSF 端日志")).toBeNull();
});

test("macOS exposes its native server logger without a Windows TSF switch", async () => {
  render(
    <SettingsPage
      client={{
        load: vi.fn().mockResolvedValue(initial),
        save: vi.fn(),
        host: testHost({ platform: "macos" }),
      }}
    />,
  );
  fireEvent.click(screen.getByRole("button", { name: /^(关于|关于水杉)$/ }));
  expect(await screen.findByRole("heading", { name: /^(关于|关于水杉)$/ })).toBeDefined();
  // macOS has no Server process, so the switch is named for what it actually logs here.
  expect(screen.getByLabelText("输入法日志")).toBeDefined();
  expect(screen.queryByLabelText("Server 端日志")).toBeNull();
  expect(screen.queryByLabelText("TSF 端日志")).toBeNull();
  expect(screen.queryByLabelText("输入法宿主日志")).toBeNull();
});

test("macOS reveals the diagnostic log in Finder and names what it records", async () => {
  const openDiagnosticLogDirectory = vi.fn().mockResolvedValue(undefined);
  render(
    <SettingsPage
      client={{
        load: vi.fn().mockResolvedValue(initial),
        save: vi.fn(),
        host: testHost({ platform: "macos" }),
        openDiagnosticLogDirectory,
      }}
    />,
  );
  await settingsReady();
  fireEvent.click(screen.getByRole("button", { name: /^(维护与诊断|维护诊断)$/ }));
  const log = await screen.findByLabelText("输入法日志");
  // The macOS log covers key latency, candidate placement and statistics failures as well as focus and preferences, and the copy points at the action instead of a path the Finder hides.
  // The switch is named by its row and described by the row's text.
  const description =
    document.getElementById(log.getAttribute("aria-describedby") ?? "")?.textContent ?? "";
  expect(description).toContain("超过 8 毫秒的按键处理耗时");
  expect(description).toContain("候选窗口的显示位置");
  expect(description).toContain("输入统计写入失败");
  expect(description).toContain("不记录按键、输入内容或候选文本");
  expect(description).toContain("在 Finder 中显示");
  fireEvent.click(screen.getByRole("button", { name: "在 Finder 中显示" }));
  expect(openDiagnosticLogDirectory).toHaveBeenCalledTimes(1);
  expect(openDiagnosticLogDirectory).toHaveBeenCalledWith();
  expect(screen.queryByRole("alert")).toBeNull();

  openDiagnosticLogDirectory.mockRejectedValueOnce(new Error("storage"));
  fireEvent.click(screen.getByRole("button", { name: "在 Finder 中显示" }));
  expect((await screen.findByRole("alert")).textContent).toBe(
    "无法在 Finder 中显示诊断日志，请稍后重试。",
  );
});

test("the diagnostic log action needs a host that can reveal the file", async () => {
  const { unmount } = render(
    <SettingsPage
      client={{
        load: vi.fn().mockResolvedValue(initial),
        save: vi.fn(),
        host: testHost({ platform: "macos" }),
      }}
    />,
  );
  await settingsReady();
  fireEvent.click(screen.getByRole("button", { name: /^(维护与诊断|维护诊断)$/ }));
  expect(await screen.findByLabelText("输入法日志")).toBeDefined();
  // Without the host callback, as on the phones, there is no button that would fail when pressed.
  expect(screen.queryByRole("button", { name: "在 Finder 中显示" })).toBeNull();
  expect(screen.queryByRole("button", { name: "在文件管理器中显示" })).toBeNull();
  expect(screen.queryByRole("button", { name: "打开日志目录" })).toBeNull();
  unmount();

  const openDiagnosticLogDirectory = vi.fn().mockResolvedValue(undefined);
  render(
    <SettingsPage
      client={{
        load: vi.fn().mockResolvedValue(initial),
        save: vi.fn(),
        host: testHost({ platform: "linux" }),
        openDiagnosticLogDirectory,
      }}
    />,
  );
  await settingsReady();
  fireEvent.click(screen.getByRole("button", { name: /^(维护与诊断|维护诊断)$/ }));
  // Linux 也选中文件本身，按钮按文件管理器命名；说明提到选不中时退回打开目录。
  const log = await screen.findByLabelText("输入法宿主日志");
  const description =
    document.getElementById(log.getAttribute("aria-describedby") ?? "")?.textContent ?? "";
  expect(description).toContain("在文件管理器中显示");
  fireEvent.click(await screen.findByRole("button", { name: "在文件管理器中显示" }));
  expect(openDiagnosticLogDirectory).toHaveBeenCalledTimes(1);
  openDiagnosticLogDirectory.mockRejectedValueOnce(new Error("storage"));
  fireEvent.click(screen.getByRole("button", { name: "在文件管理器中显示" }));
  expect((await screen.findByRole("alert")).textContent).toBe(
    "无法在文件管理器中显示诊断日志，可能是文件管理器不可用。",
  );
});

test.each([
  ["macos", true],
  ["linux", true],
  ["windows", true],
  ["harmony", false],
  ["android", false],
  ["ios", false],
  [undefined, false],
] as const)(
  "the command line candidate switch is offered only where the command ships (%s)",
  async (platform, offered) => {
    render(
      <SettingsPage
        client={{
          load: vi.fn().mockResolvedValue(initial),
          save: vi.fn(),
          host: platform ? testHost({ platform }) : undefined,
        }}
      />,
    );
    await settingsReady();
    const toggle = screen.queryByLabelText("命令行查询候选") as HTMLInputElement | null;
    if (!offered) {
      expect(toggle).toBeNull();
      return;
    }
    expect(toggle).not.toBeNull();
    // 没写过这个键的配置一律是关着的。
    expect(toggle?.checked).toBe(false);
    const description =
      document.getElementById(toggle?.getAttribute("aria-describedby") ?? "")?.textContent ?? "";
    // Windows 包里只有 msime-mcp.exe，没有 msime 这个链接。
    expect(description).toContain(
      platform === "windows" ? "msime-mcp candidates" : "msime candidates",
    );
    expect(description).toContain("词库里有你打过的词");
  },
);

test("the command line candidate switch saves under diagnostic_log and keeps the log switches", async () => {
  const loaded: Snapshot = {
    ...initial,
    preferences: { ...initial.preferences, diagnostic_log: { server: true, tsf: false } },
  };
  const client: SettingsClient = {
    load: vi.fn().mockResolvedValue(loaded),
    save: vi.fn().mockImplementation(async (_revision, preferences) => ({
      ...loaded,
      revision: 8,
      preferences,
    })),
    host: testHost({ platform: "macos" }),
  };
  render(<SettingsPage client={client} />);
  await settingsReady();
  fireEvent.click(screen.getByRole("button", { name: /^(维护与诊断|维护诊断)$/ }));
  const toggle = (await screen.findByRole("switch", {
    name: "命令行查询候选",
  })) as HTMLInputElement;
  expect(toggle.checked).toBe(false);
  fireEvent.click(toggle);
  saveSettingsNow();
  await screen.findByText("已保存");
  expect(client.save).toHaveBeenCalledWith(7, {
    ...loaded.preferences,
    diagnostic_log: { server: true, tsf: false, command_line_candidates: true },
  });
  expect(toggle.checked).toBe(true);
  // 已经打开的诊断日志不受影响。
  expect((screen.getByLabelText("输入法日志") as HTMLInputElement).checked).toBe(true);
});

test.each(["windows", "linux", "macos", "android", "ios", "harmony", undefined])(
  "the usage reporting switch is offered on every platform, starts on and says what it sends (%s)",
  async (platform) => {
    const client: SettingsClient = {
      load: vi.fn().mockResolvedValue(initial),
      save: vi.fn().mockImplementation(async (_revision, preferences) => ({
        ...initial,
        revision: 8,
        preferences,
      })),
      host: platform ? testHost({ platform }) : undefined,
    };
    render(<SettingsPage client={client} />);
    await settingsReady();
    fireEvent.click(screen.getByRole("button", { name: /^(关于|关于水杉)$/ }));
    selectSettingsTab("许可与隐私");
    const toggle = (await screen.findByRole("switch", {
      name: "匿名使用统计",
    })) as HTMLInputElement;
    // A configuration that never mentioned usage reporting reports by default.
    expect(toggle.checked).toBe(true);
    // One line under the switch; what is sent lives on its own page, one fact per row.
    expect(screen.getByText("不含输入内容、候选和剪贴板；关闭后不再发送。")).toBeTruthy();
    fireEvent.click(toggle);
    saveSettingsNow();
    await screen.findByText("已保存");
    expect(client.save).toHaveBeenCalledWith(7, {
      ...initial.preferences,
      usage_reporting: false,
    });
    fireEvent.click(screen.getByRole("button", { name: "发送哪些内容" }));
    const details = await screen.findByRole("group", { name: "发送哪些内容" });
    const text = details.textContent ?? "";
    expect(text).toContain("https://api.msime.app/v1/telemetry/events");
    expect(text).toContain("安装 id");
    expect(text).toContain("输入内容、候选和剪贴板");
    expect(text).toContain("清空尚未发送的记录");
  },
);

const initial: Snapshot = {
  format_version: 1,
  revision: 7,
  preferences: {
    scheme: "quanpin",
    shuangpin_profile: "xiaohe",
    candidate_page_size: 5,
    learning: true,
    chinese_punctuation: true,
  },
};

test("macOS exposes learning data reset and keeps its confirmation flow", async () => {
  const resetLearnedData = vi.fn().mockResolvedValue(undefined);
  render(
    <SettingsPage
      initialPage="dictionary"
      client={{
        load: vi.fn().mockResolvedValue(initial),
        save: vi.fn(),
        resetLearnedData,
        dictionary: {
          list: vi.fn().mockResolvedValue({ entries: [], has_more: false }),
          edit: vi.fn(),
        },
        host: testHost({ platform: "macos" }),
      }}
    />,
  );

  await settingsReady();
  // 清除学习数据在「管理词库」标签的页末，清除后的提示也要在这个标签上看得到。
  selectDictionaryTab("管理词库");
  await screen.findByRole("region", { name: "学习数据" });
  // 破坏性操作使用共享的 `danger-button` 工具类（见 `learning-data-section.test.tsx`）。
  expect(
    screen.getByRole("button", { name: "清除全部学习数据" }).classList.contains("danger-button"),
  ).toBe(true);
  fireEvent.click(screen.getByRole("button", { name: "清除全部学习数据" }));
  await answerConfirm("confirm");
  await waitFor(() => expect(resetLearnedData).toHaveBeenCalledTimes(1));
  await findVisibleText("已清除所有学习数据；输入方案和设置保持不变。");
});

test("mobile hosts use Apple-style primary navigation and retain secondary settings", async () => {
  const host: HostCapabilities = {
    platform: "ios",
    restart_input_method: false,
    panel_windows: false,
    ime_mode_scope: false,
    typing_statistics: true,
    fuzzy_pinyin: false,
    system_fonts: false,
    window_chrome: false,
    floating_toolbar: false,
    floating_toolbar_appearance: false,
    floating_toolbar_components: false,
    mode_switch_shortcuts: false,
    panel_shortcuts: false,
    voice_capture_devices: false,
    candidate_font_controls: false,
    candidate_row_colors: false,
    candidate_selection_appearance: false,
    candidate_follow_cursor: false,
    mobile_settings: true,
    vocabulary_review: false,
    floating_toolbar_handwriting: false,
    floating_toolbar_voice: false,
    floating_toolbar_input_scheme: false,
    number_row_selection: false,
    candidate_preedit_font: true,
    candidate_page_number: false,
    candidate_border_color: false,
    candidate_window_scale: false,
    candidate_window_opacity: false,
    candidate_corner_radius: false,
    candidate_padding: false,
    input_mode_hud: false,
    input_mode_status_item: false,
    candidate_english_font: false,
    english_suggestions: false,
    helpcode_shift_entry: true,
    skin_directory_import: false,
    touch_toolbar_components: false,
    shuangpin_preedit: false,
    maintenance_shortcuts: false,
    fullwidth_chord: false,
    voice_provider_settings: true,
    voice_stream_preedit: false,
    character_width: false,
    ai_provider_credentials: false,
    voice_commit_mode: false,
    key_sound: false,
    plugin_triggers: false,
    music: false,
    typing_effects: false,
    wordbook_packs: false,
    symbol_set_packs: false,
    input_schemes: ["quanpin", "shuangpin", "wubi", "japanese", "korean"],
  };
  render(
    <SettingsPage
      client={{
        load: vi.fn().mockResolvedValue(initial),
        save: vi.fn(),
        host,
        home: { openKeyboard: vi.fn(), openSystemKeyboardSettings: vi.fn() },
        typingStatistics: {
          load: vi.fn().mockResolvedValue({
            availability: "neverWritten",
            statistics: { enabled: false, total: 0, days: {}, detail: {} },
          }),
          setEnabled: vi.fn(),
          reset: vi.fn(),
        },
        account: {
          status: vi.fn().mockResolvedValue({ available: false }),
          providers: vi.fn().mockResolvedValue({ apple: false, email: false, phone: false }),
          requestCode: vi.fn(),
          login: vi.fn(),
          profile: vi.fn(),
          namePresentation: presentAccountName,
          rename: vi.fn(),
          logout: vi.fn(),
          deleteAccount: vi.fn(),
          clearExpired: vi.fn(),
        },
        chat: {
          models: vi.fn().mockResolvedValue({ data: [], defaultModel: "" }),
          complete: vi.fn(),
        },
        communitySkins: {
          list: vi.fn(),
          detail: vi.fn(),
          download: vi.fn(),
          rate: vi.fn(),
          publish: vi.fn(),
          unpublish: vi.fn(),
          setCategory: vi.fn(),
          finishTrial: vi.fn(),
        },
        communityResources: {
          list: vi.fn(),
          detail: vi.fn(),
          publish: vi.fn(),
          apply: vi.fn(),
          save: vi.fn(),
          rate: vi.fn(),
          unpublish: vi.fn(),
          storeReply: vi.fn(),
          removeReply: vi.fn(),
        },
      }}
    />,
  );
  await settingsFormReady();
  const primary = screen.getByRole("navigation", { name: "主要功能" });
  // 有社区客户端时第二格是「社区」（皮肤与词库两类图库），与「设置」重复的「全部设置」已去掉。源应用把最后一格叫「我的」，也是这一页自己的标题；标签栏原先写的是「账号」，和它对不上。
  expect(
    within(primary)
      .getAllByRole("button")
      .map((button) => button.textContent),
  ).toEqual(["首页", "社区", "统计", "我的"]);
  // 标签栏只有这四项。其余页面都是「首页」标签根页上的一行，皮肤页也在其中；已有标签页的「社区」和二级页「AI 对话」不在其中。
  const home = screen.getByRole("region", { name: "首页" });
  const secondaryLabels = [...home.querySelectorAll("[data-row-title]")].map(
    (row) => row.textContent ?? "",
  );
  expect(secondaryLabels).toContain("输入");
  expect(secondaryLabels).toContain("剪贴板");
  expect(secondaryLabels).not.toContain("社区");
  expect(secondaryLabels).not.toContain("AI 对话");
  expect(secondaryLabels).toContain("皮肤");
  expect(secondaryLabels).not.toContain("辅助码");
  // A touch host calls the shortcut page 外接键盘快捷键, and this one routes no hardware chords.
  expect(secondaryLabels).not.toContain("外接键盘快捷键");
  expect(secondaryLabels).not.toContain("悬浮工具栏");
  fireEvent.click(within(home).getByRole("button", { name: /^(输入|输入设置)$/ }));
  expect(screen.getByRole("heading", { name: /^(输入|输入设置)$/ })).toBeTruthy();
});

test("mobile input settings expose native keyboard sound and haptic feedback", async () => {
  const load = vi.fn().mockResolvedValue({
    soundEnabled: true,
    hapticsEnabled: false,
    hapticStrength: "medium",
    englishSuggestions: true,
  });
  const save = vi.fn().mockImplementation(async (settings) => settings);
  const preview = vi.fn().mockResolvedValue(undefined);
  render(
    <SettingsPage
      initialPage="screen-keyboard"
      client={{
        load: vi.fn().mockResolvedValue(initial),
        save,
        host: testHost({ platform: "ios" }),
        home: { openKeyboard: vi.fn() },
        mobileKeyboardFeedback: { load, save, preview },
      }}
    />,
  );
  expect(await screen.findByRole("heading", { name: "键盘" })).toBeTruthy();
  const feedback = await screen.findByRole("group", { name: "按键反馈" });
  expect(within(feedback).getByLabelText("按键音")).toBeTruthy();
  const haptics = within(feedback).getByLabelText("按键振动") as HTMLInputElement;
  fireEvent.click(haptics);
  await waitFor(() =>
    expect(save).toHaveBeenCalledWith(expect.objectContaining({ hapticsEnabled: true })),
  );
  expect(within(feedback).getByLabelText("振动强度")).toBeTruthy();
  fireEvent.click(within(feedback).getByRole("button", { name: "试一下振动" }));
  await waitFor(() => expect(preview).toHaveBeenCalledWith("medium"));
  // 「英文建议」管的是候选，在输入页「候选与联想」组，不在按键反馈里重复出现。
  expect(within(feedback).queryByLabelText("英文建议")).toBeNull();
});

test("iOS English suggestions sit with the candidate settings on the input page", async () => {
  const load = vi.fn().mockResolvedValue({
    soundEnabled: true,
    hapticsEnabled: false,
    hapticStrength: "medium",
    englishSuggestions: true,
  });
  const save = vi.fn().mockImplementation(async (settings) => settings);
  render(
    <SettingsPage
      initialPage="input"
      client={{
        load: vi.fn().mockResolvedValue(initial),
        save: vi.fn(),
        host: testHost({ platform: "ios" }),
        home: { openKeyboard: vi.fn() },
        mobileKeyboardFeedback: { load, save },
      }}
    />,
  );
  const candidates = await screen.findByRole("region", { name: "候选与联想" });
  const toggle = (await within(candidates).findByRole("switch", {
    name: "英文建议",
  })) as HTMLInputElement;
  expect(toggle.checked).toBe(true);
  fireEvent.click(toggle);
  await waitFor(() =>
    expect(save).toHaveBeenCalledWith(expect.objectContaining({ englishSuggestions: false })),
  );
});

test("an iPad keeps key sounds but hides vibration it cannot produce", async () => {
  const load = vi.fn().mockResolvedValue({
    soundEnabled: true,
    hapticsEnabled: true,
    hapticStrength: "strong",
    englishSuggestions: true,
    hapticsAvailable: false,
  });
  const save = vi.fn().mockImplementation(async (settings) => settings);
  render(
    <SettingsPage
      initialPage="screen-keyboard"
      client={{
        load: vi.fn().mockResolvedValue(initial),
        save: vi.fn().mockImplementation(async (value) => value),
        host: testHost({ platform: "ios" }),
        home: { openKeyboard: vi.fn() },
        mobileKeyboardFeedback: { load, save, preview: vi.fn() },
      }}
    />,
  );
  const feedback = await screen.findByRole("group", { name: "按键反馈" });
  fireEvent.click(within(feedback).getByLabelText("按键音"));
  // The stored vibration choice travels untouched, so it still reaches the user's iPhone through settings sync.
  await waitFor(() =>
    expect(save).toHaveBeenCalledWith(
      expect.objectContaining({
        soundEnabled: false,
        hapticsEnabled: true,
        hapticStrength: "strong",
      }),
    ),
  );
  expect(within(feedback).queryByLabelText("按键振动")).toBeNull();
  expect(within(feedback).queryByLabelText("振动强度")).toBeNull();
  expect(within(feedback).queryByRole("button", { name: "试一下振动" })).toBeNull();
});

test("the iPad digit row and Tab key switch appears only where the plugin reports it", async () => {
  const feedback = {
    soundEnabled: true,
    hapticsEnabled: false,
    hapticStrength: "medium",
    englishSuggestions: true,
  };
  const phone = render(
    <SettingsPage
      initialPage="screen-keyboard"
      client={{
        load: vi.fn().mockResolvedValue(initial),
        save: vi.fn().mockImplementation(async (value) => value),
        host: testHost({ platform: "ios" }),
        home: { openKeyboard: vi.fn() },
        mobileKeyboardFeedback: { load: vi.fn().mockResolvedValue(feedback), save: vi.fn() },
      }}
    />,
  );
  await screen.findByLabelText("键盘高度", undefined, { timeout: 3000 });
  await waitFor(() => expect(screen.queryByLabelText("按键音")).not.toBeNull());
  expect(screen.queryByLabelText("数字行与 Tab 键")).toBeNull();
  expect(screen.queryByLabelText("分离式键盘")).toBeNull();
  phone.unmount();

  const save = vi.fn().mockImplementation(async (settings) => settings);
  const saveDocument = vi.fn().mockImplementation(async (value) => value);
  render(
    <SettingsPage
      initialPage="screen-keyboard"
      client={{
        load: vi.fn().mockResolvedValue(initial),
        save: saveDocument,
        host: testHost({ platform: "ios" }),
        home: { openKeyboard: vi.fn() },
        mobileKeyboardFeedback: {
          load: vi.fn().mockResolvedValue({
            ...feedback,
            hapticsAvailable: false,
            tabletFullKeys: true,
            tabletSplitKeyboard: false,
          }),
          save,
        },
      }}
    />,
  );
  const fullKeys = (await screen.findByLabelText("数字行与 Tab 键", undefined, {
    timeout: 3000,
  })) as HTMLInputElement;
  expect(fullKeys.checked).toBe(true);
  fireEvent.click(fullKeys);
  await waitFor(() =>
    expect(save).toHaveBeenCalledWith(expect.objectContaining({ tabletFullKeys: false })),
  );
  // 横屏分离式键盘同样存进原生 App Group，不写共享文档。
  await waitFor(() =>
    expect((screen.getByLabelText("分离式键盘") as HTMLInputElement).disabled).toBe(false),
  );
  const split = screen.getByLabelText("分离式键盘") as HTMLInputElement;
  expect(split.checked).toBe(false);
  fireEvent.click(split);
  await waitFor(() =>
    expect(save).toHaveBeenCalledWith(expect.objectContaining({ tabletSplitKeyboard: true })),
  );
  expect(saveDocument).not.toHaveBeenCalled();
});

test("the touch toolbar switches appear only on a host that reads them and save into the document", async () => {
  const android = render(
    <SettingsPage
      initialPage="screen-keyboard"
      client={{
        load: vi.fn().mockResolvedValue(initial),
        save: vi.fn(),
        host: testHost({ platform: "android" }),
      }}
    />,
  );
  await screen.findByLabelText("键盘高度", undefined, { timeout: 3000 });
  expect(screen.queryByLabelText("工具栏：剪贴板历史")).toBeNull();
  android.unmount();

  const save = vi.fn().mockImplementation(async (_revision, preferences) => ({
    ...initial,
    revision: 8,
    preferences,
  }));
  render(
    <SettingsPage
      initialPage="screen-keyboard"
      client={{
        load: vi.fn().mockResolvedValue(initial),
        save,
        host: testHost({ platform: "ios", touch_toolbar_components: true }),
        home: { openKeyboard: vi.fn() },
      }}
    />,
  );
  const clipboard = (await screen.findByLabelText("工具栏：剪贴板历史", undefined, {
    timeout: 3000,
  })) as HTMLInputElement;
  const skin = screen.getByLabelText("工具栏：切换皮肤") as HTMLInputElement;
  // A document that has never said anything keeps the bar the keyboard always had.
  expect(clipboard.checked).toBe(false);
  expect(skin.checked).toBe(true);
  fireEvent.click(clipboard);
  fireEvent.click(skin);
  saveSettingsNow();
  await screen.findByText("已保存");
  expect(save).toHaveBeenCalledWith(7, {
    ...initial.preferences,
    touch_toolbar: {
      layout: true,
      emoji: true,
      skin: false,
      clipboard: true,
      ai: false,
      character_set: false,
      fullwidth: false,
      punctuation: false,
    },
  });
});

test("the shuangpin key hint switch appears only on touch hosts and saves into the document", async () => {
  const desktop = render(
    <SettingsPage
      initialPage="screen-keyboard"
      client={{ load: vi.fn().mockResolvedValue(initial), save: vi.fn() }}
    />,
  );
  await screen.findByLabelText("键盘高度", undefined, { timeout: 3000 });
  expect(screen.queryByRole("switch", { name: "双拼键位提示" })).toBeNull();
  desktop.unmount();

  const save = vi.fn().mockImplementation(async (_revision, preferences) => ({
    ...initial,
    revision: 8,
    preferences,
  }));
  render(
    <SettingsPage
      initialPage="screen-keyboard"
      client={{
        load: vi.fn().mockResolvedValue(initial),
        save,
        host: testHost({ platform: "android" }),
      }}
    />,
  );
  const hints = (await screen.findByRole(
    "switch",
    { name: "双拼键位提示" },
    { timeout: 3000 },
  )) as HTMLInputElement;
  // 文档里没有这个键时按关，新安装的键盘默认不画提示。
  expect(hints.checked).toBe(false);
  fireEvent.click(hints);
  saveSettingsNow();
  await screen.findByText("已保存");
  expect(save).toHaveBeenCalledWith(7, {
    ...initial.preferences,
    touch_shuangpin_key_hints: true,
  });
});

test("the shuangpin key hint switch is not listed on an edition without double pinyin", async () => {
  render(
    <SettingsPage
      initialPage="screen-keyboard"
      client={{
        load: vi.fn().mockResolvedValue(initial),
        save: vi.fn(),
        // 五笔版收窄后的宿主：input_schemes 里没有 shuangpin。
        host: testHost({ platform: "android", input_schemes: ["wubi"] }),
      }}
    />,
  );
  await screen.findByLabelText("键盘高度", undefined, { timeout: 3000 });
  expect(screen.queryByRole("switch", { name: "双拼键位提示" })).toBeNull();
});

test("the shuangpin key hint switch is listed on an edition whose only double pinyin is Cantonese", async () => {
  render(
    <SettingsPage
      initialPage="screen-keyboard"
      client={{
        load: vi.fn().mockResolvedValue(initial),
        save: vi.fn(),
        // 有粤拼就有粤语双拼（#10438），它的 26 键也画键位提示。
        host: testHost({ platform: "android", input_schemes: ["cantonese"] }),
      }}
    />,
  );
  expect(
    await screen.findByRole("switch", { name: "双拼键位提示" }, { timeout: 3000 }),
  ).toBeTruthy();
});

test("the theme page runs from the colour mode to the custom colours", async () => {
  render(
    <SettingsPage
      initialPage="skin"
      client={{
        load: vi.fn().mockResolvedValue(initial),
        save: vi.fn(),
        scanSkinCatalog: vi.fn().mockResolvedValue({ directory: "", packages: [], issues: [] }),
        host: testHost({
          platform: "linux",
          candidate_panel_limit: "fcitx_theme",
          candidate_row_colors: true,
          candidate_selection_appearance: true,
        }),
      }}
    />,
  );
  await settingsReady();
  const skin = screen.getByRole("group", { name: "主题" });
  const groups = [...skin.querySelectorAll("[data-group-title]")].map((title) => title.textContent);
  // Linux 的各界面跟随颜色模式（`surface_themes_follow`），没有「高级」组，候选窗口主题在「明暗」组里。
  expect(groups).toEqual(["明暗", "本地皮肤", "自定义主题"]);
  expect(
    within(skin)
      .getByRole("region", { name: "明暗", hidden: true })
      .contains(within(skin).getByLabelText("候选窗口主题")),
  ).toBe(true);
  // 颜色模式自成一组，排在卡片之前，卡片的明暗预览以它为起点。
  const mode = within(skin).getByRole("radiogroup", { name: "颜色模式" });
  const firstCard = skin.querySelector("article")!;
  expect(mode.compareDocumentPosition(firstCard) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
  // 颜色从背景排到行的各种状态；编号色和边框色跟随主题，Linux 不给取色器（顺序的完整版见 skin-custom-colors.test.tsx）。
  const colours = [
    ...within(skin)
      .getByRole("region", { name: "自定义主题" })
      .querySelectorAll("[data-row-title]"),
  ].map((title) => title.textContent);
  expect(colours).toEqual([
    "候选表面色",
    "候选文字颜色",
    "候选强调色",
    "候选选中色",
    "候选选中文字色",
    "候选悬停色",
  ]);
  // Linux 面板的说明放在页首，排在那些皮肤和颜色会被该面板忽略的组之前。
  const note = within(skin).getByText(/Fcitx5 正在使用你在 Fcitx5 配置中选择的经典界面主题/);
  expect(note.compareDocumentPosition(mode) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
});

test("the floating toolbar page leads with its preview, then 显示, 按钮 and 尺寸", async () => {
  render(
    <SettingsPage
      initialPage="floating-toolbar"
      client={{
        load: vi.fn().mockResolvedValue(initial),
        save: vi.fn(),
        host: testHost({
          platform: "windows",
          floating_toolbar: true,
          floating_toolbar_components: true,
          floating_toolbar_appearance: true,
        }),
      }}
    />,
  );
  await settingsReady();
  const toolbar = screen.getByRole("group", { name: "悬浮工具栏" });
  const preview = within(toolbar).getByLabelText("悬浮工具栏预览");
  const groups = [...toolbar.querySelectorAll("[data-group-title]")];
  expect(groups.map((title) => title.textContent)).toEqual(["显示", "按钮", "尺寸"]);
  expect(
    preview.compareDocumentPosition(groups[0]!) & Node.DOCUMENT_POSITION_FOLLOWING,
  ).toBeTruthy();
  // 预览自成一块，不是「显示」组里的一行。
  expect(
    within(screen.getByRole("region", { name: "显示" })).queryByLabelText("悬浮工具栏预览"),
  ).toBeNull();
  expect(within(toolbar).getByRole("group", { name: "按钮" })).toBeTruthy();
});

test("the iOS skin page hands the candidate strip to the desktop candidate skin", async () => {
  const load = vi.fn().mockResolvedValue({
    soundEnabled: true,
    hapticsEnabled: false,
    hapticStrength: "medium",
    englishSuggestions: true,
    candidatePaletteFollowsDesktop: false,
  });
  const saveFeedback = vi.fn().mockImplementation(async (settings) => settings);
  const client = {
    load: vi.fn().mockResolvedValue(initial),
    save: vi.fn().mockImplementation(async (value) => value),
    host: testHost({ platform: "ios", candidate_row_colors: true }),
    home: { openKeyboard: vi.fn() },
    mobileKeyboardFeedback: { load, save: saveFeedback },
  };
  render(<SettingsPage initialPage="skin" client={client} />);
  const follow = (await screen.findByLabelText("候选栏使用主题配色")) as HTMLInputElement;
  expect(follow.checked).toBe(false);
  // 候选栏跟随键盘皮肤时候选颜色不生效，取色器不显示；打开开关后才出现。
  expect(screen.queryByLabelText("候选表面色")).toBeNull();
  fireEvent.click(follow);
  expect(await screen.findByLabelText("候选表面色")).toBeTruthy();
  await waitFor(() =>
    expect(saveFeedback).toHaveBeenCalledWith(
      expect.objectContaining({ candidatePaletteFollowsDesktop: true, englishSuggestions: true }),
    ),
  );
});

// 触屏键盘固定把拼写以拼音分词写进输入框、候选栏不画它：iOS 不再提供「行内预编辑」开关，也没有「候选栏预编辑」。
test("iOS offers neither 行内预编辑 nor 候选栏预编辑", async () => {
  const load = vi.fn().mockResolvedValue({
    soundEnabled: true,
    hapticsEnabled: false,
    hapticStrength: "medium",
    englishSuggestions: true,
    candidatePaletteFollowsDesktop: false,
    inlinePreedit: false,
  });
  const saveFeedback = vi.fn().mockImplementation(async (settings) => settings);
  const save = vi.fn().mockImplementation(async (value) => value);
  const client = {
    load: vi.fn().mockResolvedValue(initial),
    save,
    host: testHost({ platform: "ios" }),
    home: { openKeyboard: vi.fn() },
    mobileKeyboardFeedback: { load, save: saveFeedback },
  };
  render(<SettingsPage initialPage="appearance" client={client} />);
  await settingsFormReady();
  expect(screen.queryByLabelText("行内预编辑")).toBeNull();
  expect(screen.queryByLabelText("候选栏预编辑")).toBeNull();
  expect(saveFeedback).not.toHaveBeenCalled();
  expect(save).not.toHaveBeenCalled();
});

test("iOS describes local modes and 以词定字 the way its keyboard reaches them", async () => {
  const client = {
    load: vi.fn().mockResolvedValue(initial),
    save: vi.fn(),
    host: testHost({ platform: "ios" }),
    home: { openKeyboard: vi.fn() },
  };
  // Both live on the 输入 page.
  render(<SettingsPage initialPage="input" client={client} />);
  const input = await screen.findByRole("group", { name: "输入" }, { timeout: 3000 });
  expect(within(input).getByText(/「更多 → 本地输入」里选「快捷短语」/)).toBeTruthy();
  expect(within(input).getByText(/「更多 → 本地输入」里选「英文补全」/)).toBeTruthy();
  // 只看快捷模式组：同页「选词与翻页」组的翻页方式里有 Shift+Tab 这样的键名。
  expect(
    within(within(input).getByRole("region", { name: "快捷模式" })).queryByText(/Shift\+[A-Z]/),
  ).toBeNull();
  expect(within(input).getByText(/长按两个字以上的候选/)).toBeTruthy();
  expect(within(input).queryByText("以词定字快捷键")).toBeNull();
});

test("desktop hosts keep the chord wording for local modes and 以词定字", async () => {
  const client = {
    load: vi.fn().mockResolvedValue(initial),
    save: vi.fn(),
    host: testHost({ platform: "windows" }),
  };
  render(<SettingsPage initialPage="input" client={client} />);
  const input = await screen.findByRole("group", { name: "输入" }, { timeout: 3000 });
  expect(within(input).getByText(/中文模式下按 Shift\+K/)).toBeTruthy();
  // 以词定字和它的键组合成一个选择：关闭、[ / ]、- / =。
  expect(within(input).getByText(/按所选键组的左键上屏/)).toBeTruthy();
  expect(within(input).getByRole("radio", { name: "关闭", hidden: true })).toBeTruthy();
});

test("a mobile host without the candidate palette switch shows neither the switch nor the hint", async () => {
  render(
    <SettingsPage
      initialPage="skin"
      client={{
        load: vi.fn().mockResolvedValue(initial),
        save: vi.fn(),
        host: testHost({ platform: "android" }),
        home: { openKeyboard: vi.fn() },
        mobileKeyboardFeedback: {
          load: vi.fn().mockResolvedValue({
            soundEnabled: true,
            hapticsEnabled: true,
            hapticStrength: "medium",
          }),
          save: vi.fn(),
        },
      }}
    />,
  );
  // 触屏外壳把该页标题设为「皮肤」，页面自身也这样命名。
  expect(await screen.findByRole("group", { name: "皮肤" }, { timeout: 3000 })).toBeTruthy();
  expect(screen.queryByLabelText("候选栏使用主题配色")).toBeNull();
  expect(screen.queryByText(/候选栏正在使用键盘皮肤的颜色/)).toBeNull();
});

test("mobile settings pages follow the WebView back stack", async () => {
  const previous = window.history.state;
  window.history.replaceState(null, "");
  try {
    render(
      <SettingsPage
        client={{
          load: vi.fn().mockResolvedValue(initial),
          save: vi.fn(),
          host: testHost({ platform: "ios" }),
          home: { openKeyboard: vi.fn(), openSystemKeyboardSettings: vi.fn() },
        }}
      />,
    );
    await settingsFormReady();
    fireEvent.click(
      within(screen.getByRole("region", { name: "首页" })).getByRole("button", {
        name: "输入",
      }),
    );
    expect(window.history.state).toEqual(
      expect.objectContaining({ msimeSettings: true, page: "input" }),
    );
    act(() => {
      const state = { msimeSettings: true, page: "appearance" };
      window.history.replaceState(state, "");
      window.dispatchEvent(new PopStateEvent("popstate", { state }));
    });
    expect(await screen.findByRole("heading", { name: "候选栏" })).toBeTruthy();
  } finally {
    window.history.replaceState(previous, "");
  }
});

test("mobile settings reload shared preferences after returning to foreground", async () => {
  let hidden = false;
  vi.spyOn(document, "hidden", "get").mockImplementation(() => hidden);
  const load = vi.fn().mockResolvedValue(initial);
  render(
    <SettingsPage
      client={{
        load,
        save: vi.fn(),
        host: testHost({ platform: "android" }),
        home: { openKeyboard: vi.fn(), openSystemKeyboardSettings: vi.fn() },
      }}
    />,
  );
  await settingsFormReady();
  expect(load).toHaveBeenCalledTimes(1);
  hidden = true;
  fireEvent(document, new Event("visibilitychange"));
  hidden = false;
  fireEvent(document, new Event("visibilitychange"));
  await waitFor(() => expect(load).toHaveBeenCalledTimes(2));
});

test("mobile account deep links participate in the back stack", async () => {
  const previous = window.history.state;
  window.history.replaceState(null, "");
  try {
    render(
      <SettingsPage
        client={{
          load: vi.fn().mockResolvedValue(initial),
          save: vi.fn(),
          host: testHost({ platform: "ios" }),
          account: {
            status: vi.fn().mockResolvedValue({ available: false }),
            providers: vi.fn().mockResolvedValue({ apple: false, email: false, phone: false }),
            requestCode: vi.fn(),
            login: vi.fn(),
            profile: vi.fn(),
            namePresentation: presentAccountName,
            rename: vi.fn(),
            logout: vi.fn(),
            deleteAccount: vi.fn(),
            clearExpired: vi.fn(),
          },
        }}
      />,
    );
    await settingsFormReady();
    // The tab and the sidebar entry share the page's title, so reach for the one in the bar.
    const bar = screen.getByRole("navigation", { name: "主要功能" });
    fireEvent.click(within(bar).getByRole("button", { name: "我的" }));
    // 触屏宿主上反馈和关于在「我的」里，「首页」列表不再重复列出。
    expect(screen.queryByRole("button", { name: "帮助与反馈" })).toBeNull();
    fireEvent.click(await screen.findByRole("button", { name: /^(关于|关于水杉)$/ }));
    expect(window.history.state).toEqual(
      expect.objectContaining({ msimeSettings: true, page: "about" }),
    );
    act(() => {
      const state = { msimeSettings: true, page: "account" };
      window.history.replaceState(state, "");
      window.dispatchEvent(new PopStateEvent("popstate", { state }));
    });
    expect(await screen.findByRole("heading", { name: "我的" })).toBeTruthy();
  } finally {
    window.history.replaceState(previous, "");
  }
});

test("candidate appearance settings persist and use Windows baseline defaults", async () => {
  const client: SettingsClient = {
    load: vi.fn().mockResolvedValue(initial),
    save: vi.fn().mockImplementation(async (_revision, preferences) => ({
      ...initial,
      revision: 8,
      preferences,
    })),
  };
  render(<SettingsPage initialPage="appearance" client={client} />);
  // The layout is a segmented control: one radio per arrangement.
  const layout = await screen.findByRole("radiogroup", { name: "候选项排列方式" });
  expect((within(layout).getByRole("radio", { name: "纵向" }) as HTMLInputElement).checked).toBe(
    true,
  );
  selectSettingsTab("字体与大小");
  expect((screen.getByLabelText("字号") as HTMLSelectElement).value).toBe("18");
  selectSettingsTab("预编辑");
  expect((screen.getByRole("combobox", { name: "预编辑字号" }) as HTMLSelectElement).value).toBe(
    "15",
  );
  selectSettingsTab("布局");
  fireEvent.click(within(layout).getByRole("radio", { name: "横向" }));
  selectSettingsTab("字体与大小");
  fireEvent.change(screen.getByLabelText("字号"), { target: { value: "20" } });
  fireEvent.click(screen.getByRole("button", { name: /^(主题|主题外观)$/ }));
  expect(screen.getByRole("switch", { name: /跟随系统/ }).getAttribute("aria-checked")).toBe(
    "true",
  );
  fireEvent.click(screen.getByRole("switch", { name: /夜青/ }));
  saveSettingsNow();
  await screen.findByText("已保存");
  expect(client.save).toHaveBeenCalledWith(7, {
    ...initial.preferences,
    candidate_layout: "horizontal",
    candidate_font_size: 20,
    global_theme: "night",
  });
});

test("macOS shows the shuangpin preedit in the 双拼 details and persists the expanded pinyin choice", async () => {
  const shuangpin: Snapshot = {
    ...initial,
    preferences: { ...initial.preferences, scheme: "shuangpin" },
  };
  const save = vi.fn().mockImplementation(async (_revision, preferences) => ({
    ...shuangpin,
    revision: 8,
    preferences,
  }));
  const client: SettingsClient = {
    load: vi.fn().mockResolvedValue(shuangpin),
    save,
    host: testHost({ platform: "macos" }),
  };
  render(<SettingsPage initialPage="input" client={client} />);
  await settingsReady();
  selectSettingsTab("方案");
  const preedit = (await screen.findByRole("combobox", {
    name: "双拼预编辑",
  })) as HTMLSelectElement;
  expect(preedit.value).toBe("raw");
  fireEvent.change(preedit, { target: { value: "pinyin" } });
  saveSettingsNow();
  await screen.findByText("已保存");
  expect(save).toHaveBeenCalledWith(7, {
    ...shuangpin.preferences,
    shuangpin_preedit_uses_raw: false,
    shuangpin_preedit_separated: false,
  });
  // 「候选窗口」页的预编辑各行不再画它，每项偏好只有一个入口。那几行收在页面的「更多选项」里，所以带上 hidden。
  fireEvent.click(screen.getByRole("button", { name: "候选窗口" }));
  const appearance = screen.getByRole("group", { name: "候选窗口" });
  expect(
    within(appearance).getByRole("combobox", { name: "候选窗口预编辑", hidden: true }),
  ).toBeTruthy();
  expect(
    within(appearance).queryByRole("combobox", { name: "双拼预编辑", hidden: true }),
  ).toBeNull();
});

// 鸿蒙二合一不是手机布局（mobile_settings 为 false），却有触屏方案：方案组不画双拼各行，双拼预编辑必须留在候选窗口页，否则两个页面都找不到它。
test("the HarmonyOS 2-in-1 keeps the shuangpin preedit on exactly one page", async () => {
  const shuangpin: Snapshot = {
    ...initial,
    preferences: { ...initial.preferences, scheme: "shuangpin" },
  };
  render(
    <SettingsPage
      initialPage="input"
      client={{
        load: async () => shuangpin,
        save: vi.fn(),
        touchKeyboardSchemes: true,
        host: testHost({ platform: "harmony", mobile_settings: false, shuangpin_preedit: true }),
      }}
    />,
  );
  await settingsReady();
  selectSettingsTab("方案");
  expect(
    within(screen.getByRole("group", { name: "输入" })).queryByRole("combobox", {
      name: "双拼预编辑",
    }),
  ).toBeNull();
  fireEvent.click(screen.getByRole("button", { name: "候选窗口" }));
  expect(
    within(screen.getByRole("group", { name: "候选窗口" })).getByRole("combobox", {
      name: "双拼预编辑",
      hidden: true,
    }),
  ).toBeTruthy();
  expect(screen.getAllByRole("combobox", { name: "双拼预编辑", hidden: true })).toHaveLength(1);
});

// #10557：粤语双拼的展开显示也跟随这个偏好，用粤语双拼时在当前方案下就能改，不必先切到普通话双拼。
test("macOS offers the shuangpin preedit under 粤语双拼 and saves the shared preference", async () => {
  const cantonese: Snapshot = {
    ...initial,
    preferences: {
      ...initial.preferences,
      scheme: "cantonese",
      cantonese: { input_method: "shuangpin" },
    },
  };
  const save = vi.fn().mockImplementation(async (_revision, preferences) => ({
    ...cantonese,
    revision: 8,
    preferences,
  }));
  render(
    <SettingsPage
      initialPage="input"
      client={{
        load: vi.fn().mockResolvedValue(cantonese),
        save,
        host: testHost({ platform: "macos" }),
      }}
    />,
  );
  await settingsReady();
  selectSettingsTab("方案");
  const preedit = (await screen.findByRole("combobox", {
    name: "双拼预编辑",
  })) as HTMLSelectElement;
  expect(preedit.value).toBe("raw");
  fireEvent.change(preedit, { target: { value: "pinyin" } });
  saveSettingsNow();
  await screen.findByText("已保存");
  // 与普通话双拼那一行一样经 `shuangpinPreeditPatch` 写回，选粤拼分词时「双拼分隔」（#10717）一并清掉。
  expect(save).toHaveBeenCalledWith(7, {
    ...cantonese.preferences,
    shuangpin_preedit_uses_raw: false,
    shuangpin_preedit_separated: false,
  });
  expect(screen.getAllByRole("combobox", { name: "双拼预编辑", hidden: true })).toHaveLength(1);
});

// 鸿蒙手机的「候选栏」页按设计单独布局，双拼预编辑收在「更多选项」里；粤语双拼也跟随它，说明要写明（#10557）。
test("the HarmonyOS phone candidate page offers the shuangpin preedit for 粤语双拼 too", async () => {
  render(
    <SettingsPage
      initialPage="appearance"
      client={{
        load: async () => initial,
        save: vi.fn(),
        touchKeyboardSchemes: true,
        host: testHost({ platform: "harmony", mobile_settings: true, shuangpin_preedit: true }),
      }}
    />,
  );
  await settingsReady();
  const preedit = screen.getByRole("combobox", { name: "双拼预编辑", hidden: true });
  expect(preedit).toBeTruthy();
  const description = document.getElementById(preedit.getAttribute("aria-describedby") ?? "");
  expect(description?.textContent).toMatch(/粤语双拼/);
});

test("font family controls validate drafts and save Unicode without touching the fallback list", async () => {
  const save = vi.fn().mockImplementation(async (_revision, preferences) => ({
    ...initial,
    revision: 8,
    preferences,
  }));
  const mounted = render(<SettingsPage client={{ load: async () => initial, save }} />);
  fireEvent.click(await screen.findByRole("button", { name: "候选窗口" }));
  fireEvent.click(screen.getByRole("tab", { name: "字体与大小" }));
  // 主字体框在「候选字体」选「自定义…」后才出现。
  fireEvent.click(await screen.findByLabelText("自定义…"));
  const primary = await screen.findByLabelText("主字体");
  expect((primary as HTMLInputElement).value).toBe("Noto Sans SC");
  // An empty family holds the automatic save back, and submitting the form does not force one.
  fireEvent.change(primary, { target: { value: "" } });
  saveSettingsNow();
  fireEvent.submit(mounted.container.querySelector("form")!);
  expect(save).not.toHaveBeenCalled();
  fireEvent.change(primary, { target: { value: "示例主字体" } });
  saveSettingsNow();
  await screen.findByText("已保存");
  expect(save).toHaveBeenLastCalledWith(7, {
    ...initial.preferences,
    candidate_font_family: "示例主字体",
  });
  const saves = save.mock.calls.length;
  fireEvent.change(primary, { target: { value: "字".repeat(43) } });
  saveSettingsNow();
  expect(save).toHaveBeenCalledTimes(saves);
  fireEvent.change(primary, { target: { value: "有效示例" } });
  saveSettingsNow();
  await waitFor(() =>
    expect(save).toHaveBeenLastCalledWith(8, {
      ...initial.preferences,
      candidate_font_family: "有效示例",
    }),
  );
});

// The fallback list is written by the 候选字体 presets and has no editor of its own: a stored list, even a full one, is carried through a save unchanged.
test("the candidate window page has no fallback font editor and keeps the stored list", async () => {
  const fallbacks = Array.from({ length: 32 }, (_, i) => `示例${i}`);
  const save = vi.fn().mockImplementation(async (_revision, preferences) => ({
    ...initial,
    revision: 8,
    preferences,
  }));
  render(
    <SettingsPage
      client={{
        load: async () => ({
          ...initial,
          preferences: { ...initial.preferences, candidate_fallback_fonts: fallbacks },
        }),
        save,
      }}
    />,
  );
  fireEvent.click(await screen.findByRole("button", { name: "候选窗口" }));
  fireEvent.click(screen.getByRole("tab", { name: "字体与大小" }));
  // 主字体框在「候选字体」选「自定义…」后才出现。
  fireEvent.click(await screen.findByLabelText("自定义…"));
  const primary = await screen.findByLabelText("主字体");
  expect(screen.queryByRole("button", { name: "添加补充字体" })).toBeNull();
  expect(screen.queryByLabelText(/^补充字体/)).toBeNull();
  expect(screen.queryByText(/补充字体/)).toBeNull();
  fireEvent.change(primary, { target: { value: "示例主字体" } });
  saveSettingsNow();
  await screen.findByText("已保存");
  expect(save).toHaveBeenLastCalledWith(7, {
    ...initial.preferences,
    candidate_font_family: "示例主字体",
    candidate_fallback_fonts: fallbacks,
  });
});

// The Windows renderer reads no candidate_font_family: Chinese text comes from the fallback chain, so there the main font also leads that chain, and the names typed on the way to it do not pile up behind it.
test("on Windows the main font leads the fallback chain", async () => {
  const save = vi.fn().mockImplementation(async (_revision, preferences) => ({
    ...initial,
    revision: 8,
    preferences,
  }));
  render(
    <SettingsPage
      client={{
        load: async () => initial,
        save,
        host: testHost({ platform: "windows", candidate_font_controls: true }),
      }}
    />,
  );
  fireEvent.click(await screen.findByRole("button", { name: "候选窗口" }));
  fireEvent.click(screen.getByRole("tab", { name: "字体与大小" }));
  // 主字体框在「候选字体」选「自定义…」后才出现。
  fireEvent.click(await screen.findByLabelText("自定义…"));
  const primary = await screen.findByLabelText("主字体");
  for (const typed of ["L", "LX", "LXGW WenKai"])
    fireEvent.change(primary, { target: { value: typed } });
  saveSettingsNow();
  await screen.findByText("已保存");
  expect(save).toHaveBeenLastCalledWith(7, {
    ...initial.preferences,
    candidate_font_family: "LXGW WenKai",
    candidate_fallback_fonts: ["LXGW WenKai", "Microsoft YaHei"],
  });
});

test("automatic color swatch follows candidate theme without persisting a color override", async () => {
  const save = vi
    .fn()
    .mockImplementation(async (_revision, preferences) => ({ ...initial, preferences }));
  render(<SettingsPage client={{ load: async () => initial, save }} />);
  const color = (await screen.findByLabelText("候选文字颜色")) as HTMLInputElement;
  const change = (label: string, value: string) =>
    fireEvent.change(screen.getByLabelText(label), { target: { value } });
  // The pickers and the theme selects are on 主题; the full candidate window preview stays on 候选窗口.
  fireEvent.click(screen.getByRole("button", { name: /^(主题|主题外观)$/ }));
  expect(color.value).toBe("#e9e8e8");
  fireEvent.click(
    within(screen.getByRole("radiogroup", { name: "颜色模式" })).getByRole("radio", {
      name: "浅色",
    }),
  );
  expect(color.value).toBe("#1a1a1a");
  change("设置界面主题", "dark");
  expect(color.value).toBe("#1a1a1a");
  change("候选窗口主题", "dark");
  expect(color.value).toBe("#e9e8e8");
  change("候选文字颜色", "#123456");
  change("候选窗口主题", "light");
  expect(color.value).toBe("#123456");
  fireEvent.click(screen.getByRole("button", { name: "跟随主题" }));
  expect(color.value).toBe("#1a1a1a");
  fireEvent.click(screen.getByRole("button", { name: "候选窗口" }));
  const preview = screen
    .getByRole("region", { name: "候选窗口预览" })
    .querySelector<HTMLElement>(".appearance-candidate-preview")!;
  // Picking a colour selected the custom theme; resetting it leaves that selection alone. No override is left, so the preview draws the platform's own text colour rather than the #123456 that was typed and then dropped.
  expect(preview.getAttribute("data-global-theme")).toBe("custom");
  expect(preview.style.getPropertyValue("--cand-text")).toBe("");
  saveSettingsNow();
  await waitFor(() =>
    expect(save).toHaveBeenCalledWith(
      7,
      expect.objectContaining({
        global_theme: "custom",
        // Picking from the system theme customizes that theme: it becomes the base and no package is layered over it.
        custom_theme: {
          base: "system",
          candidate_skin: null,
          candidate_skin_dark: null,
          candidate_colors: { text: null },
        },
      }),
    ),
  );
});

test("screen keyboard header drag is bounded and separate from close and keys", async () => {
  expect(keyboardCapability.windows).toEqual(["keyboard-panel"]);
  expect(keyboardCapability.permissions).toEqual([
    "core:window:allow-start-dragging",
    "core:event:allow-listen",
    "core:event:allow-unlisten",
  ]);
  const beginWindowDrag = vi.fn().mockResolvedValue(undefined);
  const close = vi.fn().mockResolvedValue(undefined);
  const sendKey = vi.fn().mockResolvedValue(undefined);
  const view = render(<KeyboardPanel client={{ close, beginWindowDrag, sendKey }} />);
  const header = view.container.querySelector("main[aria-label='屏幕键盘'] > header")!;
  titlebarPointer(header, "pointerdown", 100, 14);
  titlebarPointer(header, "pointermove", 101, 14);
  expect(beginWindowDrag).not.toHaveBeenCalled();
  titlebarPointer(header, "pointermove", 103, 14);
  titlebarPointer(header, "pointermove", 110, 14);
  expect(beginWindowDrag).toHaveBeenCalledTimes(1);
  for (const target of [
    screen.getByRole("button", { name: "关闭" }),
    screen.getByRole("button", { name: "a" }),
  ]) {
    titlebarPointer(target, "pointerdown", 100, 14);
    titlebarPointer(target, "pointermove", 110, 14);
  }
  expect(beginWindowDrag).toHaveBeenCalledTimes(1);
  expect(close).not.toHaveBeenCalled();
  expect(sendKey).not.toHaveBeenCalled();
  for (const reason of ["pointerup", "pointercancel", "pointerout", "blur"]) {
    titlebarPointer(header, "pointerdown", 100, 14);
    if (reason === "blur") fireEvent(window, new Event("blur"));
    else titlebarPointer(header, reason, 100, 14);
    titlebarPointer(header, "pointermove", 110, 14);
    expect(beginWindowDrag).toHaveBeenCalledTimes(1);
  }
});

test.each([false, true])(
  "keyboard drag reports host failure (synchronous=%s)",
  async (synchronous) => {
    const view = render(
      <KeyboardPanel
        client={{
          close: async () => {},
          beginWindowDrag: () => {
            if (synchronous) throw new Error("synthetic");
            return Promise.reject(new Error("synthetic"));
          },
        }}
      />,
    );
    const header = view.container.querySelector("main[aria-label='屏幕键盘'] > header")!;
    titlebarPointer(header, "pointerdown", 100, 14);
    titlebarPointer(header, "pointermove", 110, 14);
    await waitFor(() =>
      expect(screen.getByRole("status").textContent).toBe("无法移动窗口，请重试。"),
    );
  },
);

test("screen keyboard matches upstream Shift and Caps posting combinations", async () => {
  for (const caps of [false, true])
    for (const shift of [false, true]) {
      const sendKey = vi.fn().mockResolvedValue(undefined);
      const panel = render(<KeyboardPanel client={{ close: async () => {}, sendKey }} />);
      if (caps) fireEvent.click(screen.getByRole("button", { name: "Caps Lock" }));
      if (shift) fireEvent.click(screen.getAllByRole("button", { name: "Shift" })[0]);
      // Find the key by what it types: the preview's row layout is presentation
      // and has already been rearranged once.
      const letter = Array.from(
        panel.container.querySelectorAll<HTMLButtonElement>("[data-keyboard-row] button"),
      ).find((button) => button.textContent === (shift ? "A" : "a"))!;
      expect(letter).toBeDefined();
      expect(screen.getByRole("button", { name: "Space" })).toBeDefined();
      fireEvent.click(letter);
      expect(sendKey).toHaveBeenLastCalledWith(
        expect.objectContaining({
          virtual_key: 0x41,
          shift: caps !== shift,
          include_sticky_modifiers: true,
        }),
      );
      await waitFor(() => expect(screen.getByRole("status").textContent).toContain("已发送"));
      expect(letter.textContent).toBe("a");
      panel.unmount();
    }
});

test("screen keyboard serializes rapid host commands and drops queued keys after failure", async () => {
  const deliveries: Array<{ resolve(): void; reject(): void }> = [];
  const sendKey = vi.fn().mockImplementation(
    () =>
      new Promise<void>((resolve, reject) => {
        deliveries.push({ resolve, reject });
      }),
  );
  render(<KeyboardPanel client={{ close: async () => {}, sendKey }} />);

  fireEvent.click(screen.getByRole("button", { name: "a" }));
  fireEvent.click(screen.getByRole("button", { name: "b" }));
  fireEvent.click(screen.getByRole("button", { name: "c" }));

  expect(sendKey).toHaveBeenCalledTimes(1);
  expect(sendKey.mock.calls[0][0].virtual_key).toBe(0x41);
  deliveries[0].resolve();
  await waitFor(() => expect(sendKey).toHaveBeenCalledTimes(2));
  expect(sendKey.mock.calls[1][0].virtual_key).toBe(0x42);

  deliveries[1].reject();
  await waitFor(() =>
    expect(screen.getByRole("status").textContent).toContain("后续排队按键已取消"),
  );
  expect(sendKey).toHaveBeenCalledTimes(2);

  fireEvent.click(screen.getByRole("button", { name: "d" }));
  await waitFor(() => expect(sendKey).toHaveBeenCalledTimes(3));
  expect(sendKey.mock.calls[2][0].virtual_key).toBe(0x44);
  deliveries[2].resolve();
  await waitFor(() => expect(screen.getByRole("status").textContent).toContain("已发送：d"));
});

test("screen keyboard refreshes the external target before every queued key", async () => {
  const events: string[] = [];
  const rememberInputTarget = vi.fn(async () => {
    events.push("remember");
  });
  const sendKey = vi.fn(async () => {
    events.push("send");
  });
  render(<KeyboardPanel client={{ close: async () => {}, rememberInputTarget, sendKey }} />);
  await waitFor(() => expect(rememberInputTarget).toHaveBeenCalledTimes(1));
  events.length = 0;

  fireEvent.click(screen.getByRole("button", { name: "a" }));
  fireEvent.click(screen.getByRole("button", { name: "b" }));
  await waitFor(() => expect(sendKey).toHaveBeenCalledTimes(2));
  expect(events).toEqual(["remember", "send", "remember", "send"]);
});

test("screen keyboard sends every digit as an unmodified IME selection key", async () => {
  const sendKey = vi.fn().mockResolvedValue(undefined);
  render(<KeyboardPanel client={{ close: async () => {}, sendKey }} />);
  for (const modifier of ["Ctrl", "Alt", "Win"]) {
    fireEvent.click(screen.getAllByRole("button", { name: modifier })[0]);
  }
  for (const [index, digit] of [..."1234567890"].entries()) {
    fireEvent.click(screen.getAllByRole("button", { name: "Shift" })[0]);
    fireEvent.click(screen.getByRole("button", { name: [..."!@#$%^&*()"][index] }));
    await waitFor(() => expect(sendKey).toHaveBeenCalledTimes(index + 1));
    expect(sendKey).toHaveBeenLastCalledWith({
      virtual_key: digit.charCodeAt(0),
      shift: false,
      modifiers: { ctrl: true, alt: true, win: true },
      include_sticky_modifiers: false,
    });
    expect(screen.getAllByRole("button", { name: "Shift" })[0].getAttribute("aria-pressed")).toBe(
      "false",
    );
  }
  await waitFor(() => expect(screen.getByRole("status").textContent).toContain("已发送"));
});

test("screen keyboard Shift key faces match punctuation and preserve virtual keys", async () => {
  const sendKey = vi.fn().mockResolvedValue(undefined);
  render(<KeyboardPanel client={{ close: async () => {}, sendKey }} />);
  const keys: [string, string, number][] = [
    ["`", "~", 0xc0],
    ["-", "_", 0xbd],
    ["=", "+", 0xbb],
    ["[", "{", 0xdb],
    ["]", "}", 0xdd],
    ["\\", "|", 0xdc],
    [";", ":", 0xba],
    ["'", '"', 0xde],
    [",", "<", 0xbc],
    [".", ">", 0xbe],
    ["/", "?", 0xbf],
  ];
  for (const [index, [normal, shifted, code]] of keys.entries()) {
    fireEvent.click(screen.getAllByRole("button", { name: "Shift" })[0]);
    fireEvent.click(screen.getByRole("button", { name: shifted }));
    await waitFor(() => expect(sendKey).toHaveBeenCalledTimes(index + 1));
    expect(sendKey).toHaveBeenLastCalledWith(
      expect.objectContaining({ virtual_key: code, shift: true, include_sticky_modifiers: true }),
    );
    expect(screen.getByRole("button", { name: normal })).toBeDefined();
  }
  await waitFor(() => expect(screen.getByRole("status").textContent).toContain("已发送"));
});

test("screen keyboard theme and Apple skin load, save independently and reload", async () => {
  let snapshot: Snapshot = {
    ...initial,
    preferences: {
      ...initial.preferences,
      theme: "light",
      screen_keyboard_theme: "light",
      toolbar_theme: "dark",
      global_theme: "paper",
    },
  };
  const save = vi.fn().mockImplementation(async (_revision, preferences) => {
    snapshot = { ...snapshot, revision: 8, preferences };
    return snapshot;
  });
  render(<SettingsPage client={{ load: async () => snapshot, save }} />);
  const select = (await screen.findByLabelText("屏幕键盘主题")) as HTMLSelectElement;
  fireEvent.click(screen.getByRole("button", { name: "屏幕键盘" }));
  expect(select.value).toBe("light");
  // The override sits with the other surfaces' under 主题 › 高级; the keyboard page only links there.
  expect(
    within(screen.getByRole("group", { name: "屏幕键盘" })).queryByLabelText("屏幕键盘主题"),
  ).toBeNull();
  fireEvent.click(screen.getByRole("button", { name: "屏幕键盘外观" }));
  expect(
    within(screen.getByRole("group", { name: "主题" })).getByRole("combobox", {
      name: "屏幕键盘主题",
    }),
  ).toBe(select);
  fireEvent.click(screen.getByRole("button", { name: "屏幕键盘" }));
  const preview = screen.getByRole("img", { name: "屏幕键盘完整布局预览" });
  expect(preview.getAttribute("data-preview-theme")).toBe("light");
  expect(preview.getAttribute("data-preview-skin")).toBe("paper");
  // The keyboard follows the global theme, which is picked from the cards on 主题; the keyboard page keeps the full preview.
  fireEvent.click(screen.getByRole("button", { name: /^(主题|主题外观)$/ }));
  const cards = screen
    .getAllByRole("switch")
    .filter((button) => button.closest("article")?.getAttribute("aria-label"));
  expect(cards.map((button) => button.getAttribute("aria-label"))).toEqual([
    "跟随系统",
    "水杉",
    "浅色",
    "纸白",
    "夜青",
    "墨",
    "自定义",
  ]);
  fireEvent.click(screen.getByRole("switch", { name: "夜青" }));
  fireEvent.click(screen.getByRole("button", { name: "屏幕键盘" }));
  expect(preview.getAttribute("data-preview-skin")).toBe("night");
  expect(preview.querySelectorAll("[data-keyboard-key]")).toHaveLength(61);
  expect(
    [...preview.querySelectorAll("[data-keyboard-row]")].map((row) => row.children.length),
  ).toEqual([14, 14, 13, 12, 8]);
  expect(preview.querySelectorAll("button, [tabindex], a")).toHaveLength(0);
  for (const row of preview.querySelectorAll("[data-keyboard-row]")) {
    let right = 0;
    for (const rect of row.querySelectorAll("rect")) {
      const x = Number(rect.getAttribute("x"));
      const y = Number(rect.getAttribute("y"));
      const width = Number(rect.getAttribute("width"));
      const height = Number(rect.getAttribute("height"));
      expect(x).toBeGreaterThanOrEqual(right);
      expect(x + width).toBeLessThanOrEqual(1100);
      expect(y + height).toBeLessThanOrEqual(400);
      expect(width).toBeGreaterThan(0);
      right = x + width;
    }
  }
  fireEvent.change(select, { target: { value: "dark" } });
  expect(preview.getAttribute("data-preview-theme")).toBe("dark");
  saveSettingsNow();
  await waitFor(() =>
    expect(save).toHaveBeenCalledWith(
      7,
      expect.objectContaining({
        screen_keyboard_theme: "dark",
        toolbar_theme: "dark",
        global_theme: "night",
      }),
    ),
  );
  fireEvent.click(screen.getByRole("button", { name: /^(主题|主题外观)$/ }));
  fireEvent.click(screen.getByRole("switch", { name: "水杉" }));
  fireEvent.click(screen.getByRole("button", { name: "屏幕键盘" }));
  expect(preview.getAttribute("data-preview-skin")).toBe("shuishan");
  fireEvent.change(select, { target: { value: "follow" } });
  expect(preview.getAttribute("data-preview-theme")).toBe("light");
  await waitFor(() =>
    expect(save).toHaveBeenLastCalledWith(
      8,
      expect.objectContaining({ screen_keyboard_theme: "follow", global_theme: "shuishan" }),
    ),
  );
});

test("Android custom skin editor applies Apple templates, undo, materials and shared selection", async () => {
  const save = vi.fn().mockImplementation(async (_revision, preferences) => ({
    ...initial,
    revision: 8,
    preferences,
  }));
  render(
    <SettingsPage client={{ load: async () => initial, save, customTouchKeyboardSkins: true }} />,
  );
  await settingsFormReady();
  // 我的皮肤 and its editor sit in the 自定义主题 group of 主题, beside the theme cards it customizes.
  fireEvent.click(screen.getByRole("button", { name: /^(主题|主题外观)$/ }));
  expect(screen.getAllByRole("switch", { name: "屏幕键盘皮肤 我的皮肤" })).toHaveLength(1);
  fireEvent.click(screen.getByRole("button", { name: "设计我的皮肤" }));
  const editor = screen.getByLabelText("自定义皮肤编辑器");
  fireEvent.click(within(editor).getByRole("tab", { name: "设计" }));
  expect(within(editor).getAllByRole("button", { name: /皮肤模板/ })).toHaveLength(15);
  expect(
    within(editor)
      .getAllByRole("button", { name: /皮肤模板/ })[0]
      .getAttribute("aria-label"),
  ).toBe("皮肤模板 薄荷晨光");
  fireEvent.click(within(editor).getByRole("button", { name: "皮肤模板 奶油桃桃" }));
  const preview = within(editor).getByRole("img", { name: "屏幕键盘完整布局预览" });
  expect(preview.getAttribute("data-key-shape")).toBe("pebble");
  expect(preview.getAttribute("data-key-material")).toBe("raised");
  fireEvent.click(within(editor).getByRole("button", { name: "撤销设计" }));
  expect(preview.getAttribute("data-key-shape")).toBe("rounded");
  fireEvent.click(within(editor).getByRole("button", { name: "重做" }));
  expect(preview.getAttribute("data-key-shape")).toBe("pebble");
  fireEvent.click(within(editor).getByRole("button", { name: "皮肤模板 工程蓝图" }));
  expect(preview.getAttribute("data-key-material")).toBe("glass");
  fireEvent.click(within(editor).getByRole("button", { name: "撤销设计" }));
  expect(preview.getAttribute("data-key-shape")).toBe("pebble");
  fireEvent.click(within(editor).getByRole("tab", { name: "按键" }));
  fireEvent.change(within(editor).getByLabelText("键帽不透明度"), { target: { value: ".45" } });
  fireEvent.click(within(editor).getByRole("button", { name: "使用皮肤" }));
  expect(
    screen.getByRole("switch", { name: "屏幕键盘皮肤 我的皮肤" }).getAttribute("aria-checked"),
  ).toBe("true");
  saveSettingsNow();
  await waitFor(() =>
    expect(save).toHaveBeenCalledWith(
      7,
      expect.objectContaining({
        global_theme: "custom",
        custom_theme: expect.objectContaining({
          keyboard: expect.objectContaining({
            background: 0xffe0d0,
            keyShape: "pebble",
            keyMaterial: "raised",
            keyOpacity: 0.45,
            cornerRadius: 18,
            pattern: 3,
          }),
        }),
      }),
    ),
  );
});

test("choosing the custom keyboard customizes the selected theme instead of reviving a stale package", async () => {
  const save = vi.fn().mockImplementation(async (_revision, preferences) => ({
    ...initial,
    revision: 8,
    preferences,
  }));
  const load = async () => ({
    ...initial,
    preferences: {
      ...initial.preferences,
      global_theme: "night" as const,
      custom_theme: { base: "paper" as const, candidate_skin: "sakura" },
    },
  });
  render(<SettingsPage client={{ load, save, customTouchKeyboardSkins: true }} />);
  await settingsFormReady();
  fireEvent.click(screen.getByRole("button", { name: /^(主题|主题外观)$/ }));
  const card = screen.getByRole("switch", { name: "屏幕键盘皮肤 我的皮肤" });
  expect(card.getAttribute("aria-checked")).toBe("false");
  fireEvent.click(card);
  expect(card.getAttribute("aria-checked")).toBe("true");
  saveSettingsNow();
  await waitFor(() =>
    expect(save).toHaveBeenCalledWith(
      7,
      expect.objectContaining({
        global_theme: "custom",
        custom_theme: expect.objectContaining({
          base: "night",
          candidate_skin: null,
          keyboard: expect.objectContaining({ background: 0xe8f0eb }),
        }),
      }),
    ),
  );
});

test("a custom theme without a keyboard design does not mark the custom keyboard selected", async () => {
  const load = async () => ({
    ...initial,
    preferences: {
      ...initial.preferences,
      global_theme: "custom" as const,
      custom_theme: {
        base: "ink" as const,
        candidate_colors: { accent: "#2C7A4B" },
      },
    },
  });
  render(<SettingsPage client={{ load, save: vi.fn(), customTouchKeyboardSkins: true }} />);
  await settingsFormReady();
  fireEvent.click(screen.getByRole("button", { name: /^(主题|主题外观)$/ }));
  const card = screen.getByRole("switch", { name: "屏幕键盘皮肤 我的皮肤" });
  expect(card.getAttribute("aria-checked")).toBe("false");
  expect(card.textContent).not.toContain("✓");
});

const savedSkinDesign = (
  patch: Partial<TouchKeyboardSkinDesign> = {},
): TouchKeyboardSkinDesign => ({
  background: 0xe8f0eb,
  keyBackground: 0xffffff,
  keyForeground: 0x17251d,
  accent: 0x185c47,
  actionBackground: 0x185c47,
  cornerRadius: 8,
  borderWidth: 0,
  shadow: 0,
  pattern: 0,
  monospaced: false,
  ...patch,
});

test("Android named skin library loads and completes create, apply, update, rename and delete", async () => {
  let saved: SavedTouchKeyboardSkin[] = [
    {
      id: "11111111-1111-4111-8111-111111111111",
      name: "雾光样例",
      design: savedSkinDesign({ keyShape: "ticket", keyMaterial: "paper" }),
    },
  ];
  const load = vi.fn(async () => saved);
  const mutate = vi.fn(async (action: CustomSkinLibraryAction) => {
    if (action.operation === "create")
      saved = [
        ...saved,
        { id: "22222222-2222-4222-8222-222222222222", name: action.name, design: action.design },
      ];
    if (action.operation === "rename")
      saved = saved.map((item) => (item.id === action.id ? { ...item, name: action.name } : item));
    if (action.operation === "update")
      saved = saved.map((item) =>
        item.id === action.id ? { ...item, design: action.design } : item,
      );
    if (action.operation === "delete") saved = saved.filter((item) => item.id !== action.id);
    return saved;
  });
  render(
    <SettingsPage
      client={{
        load: async () => initial,
        save: vi.fn(),
        customTouchKeyboardSkins: true,
        customSkinLibrary: { load, mutate },
      }}
    />,
  );
  fireEvent.click(await screen.findByRole("button", { name: /^(主题|主题外观)$/ }));
  fireEvent.click(screen.getByRole("button", { name: "设计我的皮肤" }));
  const editor = screen.getByLabelText("自定义皮肤编辑器");
  await waitFor(() => expect(load).toHaveBeenCalledTimes(1));
  fireEvent.click(within(editor).getByRole("tab", { name: "我的" }));
  await within(editor).findByRole("button", { name: "应用已保存皮肤 雾光样例" });

  fireEvent.click(within(editor).getByRole("button", { name: "应用已保存皮肤 雾光样例" }));
  expect(
    within(editor)
      .getByRole("img", { name: "屏幕键盘完整布局预览" })
      .getAttribute("data-key-shape"),
  ).toBe("ticket");

  fireEvent.click(within(editor).getByRole("tab", { name: "设计" }));
  fireEvent.click(within(editor).getByRole("button", { name: "皮肤模板 奶油桃桃" }));
  fireEvent.click(within(editor).getByRole("tab", { name: "我的" }));
  fireEvent.click(within(editor).getByRole("button", { name: "用当前设计更新 雾光样例" }));
  fireEvent.click(within(editor).getByRole("button", { name: "确认更新" }));
  await waitFor(() =>
    expect(mutate).toHaveBeenCalledWith(
      expect.objectContaining({
        operation: "update",
        id: "11111111-1111-4111-8111-111111111111",
        design: expect.objectContaining({ keyShape: "pebble", keyMaterial: "raised" }),
      }),
    ),
  );

  fireEvent.click(within(editor).getByRole("button", { name: "重命名 雾光样例" }));
  fireEvent.change(within(editor).getByLabelText("皮肤名称"), { target: { value: "桃色样例" } });
  fireEvent.click(within(editor).getByRole("button", { name: "确认重命名" }));
  await within(editor).findByRole("button", { name: "应用已保存皮肤 桃色样例" });
  expect(mutate).toHaveBeenCalledWith({
    operation: "rename",
    id: "11111111-1111-4111-8111-111111111111",
    name: "桃色样例",
  });

  fireEvent.click(within(editor).getByRole("button", { name: "删除 桃色样例" }));
  fireEvent.click(within(editor).getByRole("button", { name: "确认删除" }));
  await waitFor(() =>
    expect(within(editor).queryByRole("button", { name: "应用已保存皮肤 桃色样例" })).toBeNull(),
  );
  expect(mutate).toHaveBeenCalledWith({
    operation: "delete",
    id: "11111111-1111-4111-8111-111111111111",
  });

  fireEvent.click(within(editor).getByRole("button", { name: "保存设计" }));
  fireEvent.change(within(editor).getByLabelText("皮肤名称"), { target: { value: "新建样例" } });
  fireEvent.click(within(editor).getByRole("button", { name: "确认保存" }));
  await within(editor).findByRole("button", { name: "应用已保存皮肤 新建样例" });
  expect(mutate).toHaveBeenCalledWith(
    expect.objectContaining({ operation: "create", name: "新建样例" }),
  );
  expect(
    screen.getByRole("switch", { name: "屏幕键盘皮肤 我的皮肤" }).getAttribute("aria-checked"),
  ).toBe("true");
});

test("Android named skin library reports duplicate names and concurrent twelve-item limits", async () => {
  const mutate = vi
    .fn()
    .mockRejectedValueOnce({ code: "custom_skin_duplicate_name" })
    .mockRejectedValueOnce({ code: "custom_skin_full" });
  render(
    <SettingsPage
      client={{
        load: async () => initial,
        save: vi.fn(),
        customTouchKeyboardSkins: true,
        customSkinLibrary: { load: async () => [], mutate },
      }}
    />,
  );
  fireEvent.click(await screen.findByRole("button", { name: /^(主题|主题外观)$/ }));
  fireEvent.click(screen.getByRole("button", { name: "设计我的皮肤" }));
  const editor = screen.getByLabelText("自定义皮肤编辑器");
  const saveDesign = within(editor).getByRole("button", { name: "保存设计" }) as HTMLButtonElement;
  await waitFor(() => expect(saveDesign.disabled).toBe(false));
  fireEvent.click(saveDesign);
  fireEvent.change(within(editor).getByLabelText("皮肤名称"), { target: { value: "重复样例" } });
  fireEvent.click(within(editor).getByRole("button", { name: "确认保存" }));
  await within(editor).findByText("已经有同名皮肤，请换一个名称。");
  fireEvent.change(within(editor).getByLabelText("皮肤名称"), { target: { value: "容量样例" } });
  fireEvent.click(within(editor).getByRole("button", { name: "确认保存" }));
  await within(editor).findByText("最多保存 12 套皮肤，请先删除不需要的设计。");
  expect(mutate).toHaveBeenCalledTimes(2);
});

test("Android AI skin draw prepares artwork, saves a proposal and continues editing", async () => {
  const aiSkins = {
    generate: vi.fn().mockResolvedValue(
      [1, 2, 3].map((index) => ({
        name: `AI 测试 ${index}`,
        description: "仅用于界面自动化的合成设计",
        artworkPrompt: "原创背景场景，角色位于边缘，柔和插画，中央安静留白",
        design: savedSkinDesign({
          keyShape: index === 1 ? "rounded" : index === 2 ? "capsule" : "ticket",
          keyMaterial: index === 1 ? "flat" : index === 2 ? "raised" : "paper",
        }),
        artwork: {
          b64_json:
            "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII=",
          mime_type: "image/png" as const,
          width: 1,
          height: 1,
        },
      })),
    ),
    cancel: vi.fn().mockResolvedValue(undefined),
    onProgress: vi.fn().mockResolvedValue(() => {}),
  };
  const mutate = vi.fn().mockImplementation(async (action: CustomSkinLibraryAction) => [
    {
      id: "33333333-3333-4333-8333-333333333333",
      name: action.operation === "create" ? action.name : "AI 测试 1",
      design: savedSkinDesign(),
    },
  ]);
  render(
    <StrictMode>
      <SettingsPage
        client={{
          load: async () => initial,
          save: vi.fn(),
          customTouchKeyboardSkins: true,
          aiSkins,
          customSkinLibrary: { load: async () => [], mutate },
        }}
      />
    </StrictMode>,
  );
  fireEvent.click(await screen.findByRole("button", { name: /^(主题|主题外观)$/ }));
  fireEvent.click(screen.getByRole("button", { name: "设计我的皮肤" }));
  const editor = screen.getByLabelText("自定义皮肤编辑器");
  await waitFor(() =>
    expect(
      (within(editor).getByRole("button", { name: "AI 皮肤抽卡" }) as HTMLButtonElement).disabled,
    ).toBe(false),
  );
  fireEvent.click(within(editor).getByRole("button", { name: "AI 皮肤抽卡" }));
  expect(screen.getByRole("button", { name: "关闭 AI 皮肤抽卡" })).toBeTruthy();
  const draw = screen.getByRole("button", { name: "抽三张皮肤" });
  act(() => {
    fireEvent.click(draw);
    fireEvent.click(draw);
  });
  await screen.findByRole("heading", { name: "AI 测试 1" });
  expect(screen.getByRole("button", { name: "抽三张皮肤" })).toBeTruthy();
  fireEvent.click(screen.getAllByRole("button", { name: "保存到我的皮肤" })[0]);
  await screen.findByText("已保存到“我的皮肤”。");
  expect(aiSkins.generate).toHaveBeenCalledTimes(1);
  expect(mutate).toHaveBeenCalledWith(
    expect.objectContaining({
      operation: "create",
      name: "AI 测试 1",
      design: expect.objectContaining({ photo: expect.any(String), keyOpacity: 0.92 }),
    }),
  );
  fireEvent.click(screen.getAllByRole("button", { name: "使用并继续编辑" })[0]);
  expect(screen.queryByRole("dialog", { name: "AI 皮肤抽卡" })).toBeNull();
});

test("AI skin draw drops a result that arrives after cancellation", async () => {
  const generatedProposals = [
    {
      name: "取消后不应显示",
      description: "合成设计说明",
      artworkPrompt: "原创背景场景，中央留白",
      design: savedSkinDesign(),
      artwork: {
        b64_json:
          "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII=",
        mime_type: "image/png" as const,
        width: 1,
        height: 1,
      },
    },
  ];
  const pendingGenerate = deferred<typeof generatedProposals>();
  const pendingRetry = deferred<typeof generatedProposals>();
  const cancel = vi.fn().mockResolvedValue(undefined);
  const aiSkins = {
    generate: vi
      .fn()
      .mockReturnValueOnce(pendingGenerate.promise)
      .mockReturnValueOnce(pendingRetry.promise),
    cancel,
    onProgress: vi.fn().mockResolvedValue(() => {}),
  };
  render(
    <SettingsPage
      client={{
        load: async () => initial,
        save: vi.fn(),
        customTouchKeyboardSkins: true,
        aiSkins,
        customSkinLibrary: { load: async () => [], mutate: vi.fn() },
      }}
    />,
  );
  fireEvent.click(await screen.findByRole("button", { name: /^(主题|主题外观)$/ }));
  fireEvent.click(screen.getByRole("button", { name: "设计我的皮肤" }));
  const editor = screen.getByLabelText("自定义皮肤编辑器");
  await waitFor(() =>
    expect(
      (within(editor).getByRole("button", { name: "AI 皮肤抽卡" }) as HTMLButtonElement).disabled,
    ).toBe(false),
  );
  fireEvent.click(within(editor).getByRole("button", { name: "AI 皮肤抽卡" }));
  fireEvent.click(screen.getByRole("button", { name: "抽三张皮肤" }));
  fireEvent.click(screen.getByRole("button", { name: "取消" }));
  expect(cancel).toHaveBeenCalledOnce();
  expect(screen.getByText("已取消生成")).toBeTruthy();
  const draw = screen.getByRole("button", { name: "抽三张皮肤" }) as HTMLButtonElement;
  expect(draw.disabled).toBe(false);
  fireEvent.click(draw);
  expect(aiSkins.generate).toHaveBeenCalledTimes(2);
  expect(draw.disabled).toBe(true);

  await act(async () => {
    pendingGenerate.resolve(generatedProposals);
    await pendingGenerate.promise;
  });
  expect(screen.queryByRole("heading", { name: "取消后不应显示" })).toBeNull();
  expect(draw.disabled).toBe(true);
  expect(screen.getByRole("button", { name: "取消" })).toBeTruthy();

  await act(async () => {
    pendingRetry.resolve([{ ...generatedProposals[0], name: "重新抽取成功" }]);
    await pendingRetry.promise;
  });
  expect(await screen.findByRole("heading", { name: "重新抽取成功" })).toBeTruthy();
  expect(draw.disabled).toBe(false);
});

test("AI skin publish ignores a same-tick duplicate submission", async () => {
  const pendingPublish = deferred<void>();
  const publish = vi.fn().mockReturnValue(pendingPublish.promise);
  const aiSkins = {
    generate: vi.fn().mockResolvedValue([
      {
        name: "AI 重复测试",
        description: "合成设计说明",
        artworkPrompt: "原创背景场景，中央留白",
        design: savedSkinDesign(),
        artwork: {
          b64_json:
            "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII=",
          mime_type: "image/png" as const,
          width: 1,
          height: 1,
        },
      },
    ]),
    cancel: vi.fn().mockResolvedValue(undefined),
  };
  const saved = {
    id: "44444444-4444-4444-8444-444444444444",
    name: "AI 重复测试",
    design: savedSkinDesign(),
  };
  const client = {
    customSkinLibrary: {
      load: vi.fn().mockResolvedValue([]),
      mutate: vi.fn().mockResolvedValue([saved]),
    },
    aiSkins,
    communitySkins: { publish } as never,
  };
  render(
    <SettingsPage
      client={{
        ...client,
        load: async () => initial,
        save: vi.fn(),
        customTouchKeyboardSkins: true,
      }}
    />,
  );
  fireEvent.click(await screen.findByRole("button", { name: /^(主题|主题外观)$/ }));
  fireEvent.click(screen.getByRole("button", { name: "设计我的皮肤" }));
  const editor = screen.getByLabelText("自定义皮肤编辑器");
  await waitFor(() =>
    expect(
      (within(editor).getByRole("button", { name: "AI 皮肤抽卡" }) as HTMLButtonElement).disabled,
    ).toBe(false),
  );
  fireEvent.click(within(editor).getByRole("button", { name: "AI 皮肤抽卡" }));
  fireEvent.click(screen.getByRole("button", { name: "抽三张皮肤" }));
  await screen.findByRole("heading", { name: "AI 重复测试" });
  fireEvent.click(screen.getByRole("button", { name: "发布到社区" }));
  await screen.findByRole("dialog", { name: "发布 AI 皮肤" });
  fireEvent.click(screen.getByRole("checkbox", { name: /拥有发布所用素材/ }));
  const submit = screen.getByRole("button", { name: "公开发布" });
  act(() => {
    fireEvent.click(submit);
    fireEvent.click(submit);
  });
  expect(publish).toHaveBeenCalledOnce();
  pendingPublish.resolve();
  await waitFor(() => expect(screen.queryByRole("dialog", { name: "发布 AI 皮肤" })).toBeNull());
});

test("AI skin save ignores a same-tick duplicate submission", async () => {
  const pendingMutate = deferred<SavedTouchKeyboardSkin[]>();
  const mutate = vi.fn().mockReturnValue(pendingMutate.promise);
  const aiSkins = {
    generate: vi.fn().mockResolvedValue([
      {
        name: "AI 保存重复测试",
        description: "合成设计说明",
        artworkPrompt: "原创背景场景，中央留白",
        design: savedSkinDesign(),
        artwork: {
          b64_json:
            "iVBORw0KGgoAAAANSUhEUgAAAAEAAAABCAQAAAC1HAwCAAAAC0lEQVR42mNk+A8AAQUBAScY42YAAAAASUVORK5CYII=",
          mime_type: "image/png" as const,
          width: 1,
          height: 1,
        },
      },
    ]),
    cancel: vi.fn().mockResolvedValue(undefined),
  };
  render(
    <SettingsPage
      client={{
        load: async () => initial,
        save: vi.fn(),
        customTouchKeyboardSkins: true,
        aiSkins,
        customSkinLibrary: { load: vi.fn().mockResolvedValue([]), mutate },
      }}
    />,
  );
  fireEvent.click(await screen.findByRole("button", { name: /^(主题|主题外观)$/ }));
  fireEvent.click(screen.getByRole("button", { name: "设计我的皮肤" }));
  const editor = screen.getByLabelText("自定义皮肤编辑器");
  await waitFor(() =>
    expect(
      (within(editor).getByRole("button", { name: "AI 皮肤抽卡" }) as HTMLButtonElement).disabled,
    ).toBe(false),
  );
  fireEvent.click(within(editor).getByRole("button", { name: "AI 皮肤抽卡" }));
  fireEvent.click(screen.getByRole("button", { name: "抽三张皮肤" }));
  await screen.findByRole("heading", { name: "AI 保存重复测试" });
  const save = screen.getByRole("button", { name: "保存到我的皮肤" });
  act(() => {
    fireEvent.click(save);
    fireEvent.click(save);
  });
  await waitFor(() => expect(mutate).toHaveBeenCalled());
  expect(mutate).toHaveBeenCalledOnce();
  pendingMutate.resolve([
    {
      id: "55555555-5555-4555-8555-555555555555",
      name: "AI 保存重复测试",
      design: savedSkinDesign(),
    },
  ]);
  await screen.findByText("已保存到“我的皮肤”。");
});

test("toolbar theme loads, previews independently, saves and reloads", async () => {
  let snapshot: Snapshot = {
    ...initial,
    preferences: {
      ...initial.preferences,
      theme: "dark",
      settings_theme: "dark",
      candidate_theme: "dark",
      toolbar_theme: "light",
    },
  };
  const save = vi.fn().mockImplementation(async (_revision, preferences) => {
    snapshot = { ...snapshot, revision: 8, preferences };
    return snapshot;
  });
  render(<SettingsPage client={{ load: async () => snapshot, save }} />);
  const select = (await screen.findByLabelText("悬浮工具栏主题")) as HTMLSelectElement;
  expect(select.value).toBe("light");
  fireEvent.click(screen.getByRole("button", { name: /^(悬浮工具栏|快捷工具)$/ }));
  const preview = screen.getByLabelText("悬浮工具栏预览").querySelector("[data-toolbar-preview]")!;
  expect(preview.getAttribute("data-preview-theme")).toBe("light");
  fireEvent.click(screen.getByRole("button", { name: "候选窗口" }));
  fireEvent.change(select, { target: { value: "follow" } });
  expect(preview.getAttribute("data-preview-theme")).toBe("dark");
  saveSettingsNow();
  await waitFor(() =>
    expect(save).toHaveBeenCalledWith(
      7,
      expect.objectContaining({
        toolbar_theme: "follow",
        candidate_theme: "dark",
        settings_theme: "dark",
      }),
    ),
  );
  fireEvent.change(select, { target: { value: "dark" } });
  await waitFor(() =>
    expect(save).toHaveBeenLastCalledWith(8, expect.objectContaining({ toolbar_theme: "dark" })),
  );
});

test("candidate text colour loads, previews, saves and resets to theme", async () => {
  const saved = {
    ...initial,
    preferences: {
      ...initial.preferences,
      global_theme: "custom" as const,
      custom_theme: { candidate_colors: { text: "#123456" } },
    },
  };
  const save = vi
    .fn()
    .mockImplementation(async (_revision, preferences) => ({ ...saved, revision: 8, preferences }));
  render(<SettingsPage client={{ load: async () => saved, save }} />);
  const color = (await screen.findByLabelText("候选文字颜色")) as HTMLInputElement;
  expect(color.value).toBe("#123456");
  // The picker is on 主题 and the full candidate window preview on 候选窗口; the preview element stays mounted while its page is hidden.
  fireEvent.click(screen.getByRole("button", { name: /^(主题|主题外观)$/ }));
  expect(screen.getByRole("button", { name: "跟随主题" }).getAttribute("aria-pressed")).toBe(
    "false",
  );
  fireEvent.click(screen.getByRole("button", { name: "候选窗口" }));
  const preview = screen
    .getByRole("region", { name: "候选窗口预览" })
    .querySelector<HTMLElement>(".appearance-candidate-preview")!;
  expect(preview.style.getPropertyValue("--cand-text")).toBe("#123456");
  fireEvent.change(color, { target: { value: "#abcdef" } });
  expect(preview.style.getPropertyValue("--cand-num")).toBe("#ABCDEF9D");
  // 「主题」页上的「自定义」卡片根据同一份草稿重绘；「候选窗口」页已经没有预览，它就是颜色选择器旁边的预览。
  const customCard = document.querySelector<HTMLElement>(
    'article [data-skin-preview][data-global-theme="custom"]',
  )!;
  expect(customCard.style.getPropertyValue("--cand-text")).toBe("#ABCDEF");
  expect(save).not.toHaveBeenCalled();
  saveSettingsNow();
  await screen.findByText("已保存");
  expect(save).toHaveBeenLastCalledWith(7, {
    ...saved.preferences,
    custom_theme: { candidate_colors: { text: "#abcdef" } },
  });
  fireEvent.click(screen.getByRole("button", { name: /^(主题|主题外观)$/ }));
  fireEvent.click(screen.getByRole("button", { name: "跟随主题" }));
  // Dropping the override hands the tokens back to the stylesheet: a custom theme without a package or a picker colour has no candidate slots of its own, so the preview draws the platform defaults.
  expect(preview.getAttribute("data-global-theme")).toBe("custom");
  expect(preview.style.getPropertyValue("--cand-text")).toBe("");
  expect(preview.style.getPropertyValue("--cand-num")).toBe("");
  expect(color.value).toBe("#e9e8e8");
  expect(screen.getByRole("button", { name: "跟随主题" }).getAttribute("aria-pressed")).toBe(
    "true",
  );
  saveSettingsNow();
  await waitFor(() =>
    expect(save).toHaveBeenLastCalledWith(8, {
      ...saved.preferences,
      custom_theme: { candidate_colors: { text: null } },
    }),
  );
});

test("a picker used over a built-in theme customizes that theme, and the package can be removed", async () => {
  const saved = {
    ...initial,
    preferences: {
      ...initial.preferences,
      global_theme: "night" as const,
      custom_theme: { candidate_skin: "sample" },
    },
  };
  const save = vi
    .fn()
    .mockImplementation(async (_revision, preferences) => ({ ...saved, revision: 8, preferences }));
  render(<SettingsPage initialPage="appearance" client={{ load: async () => saved, save }} />);
  const color = (await screen.findByLabelText("候选文字颜色")) as HTMLInputElement;
  fireEvent.change(color, { target: { value: "#ff0000" } });
  const preview = screen
    .getByRole("region", { name: "候选窗口预览" })
    .querySelector<HTMLElement>(".appearance-candidate-preview")!;
  // The night palette stays underneath the picked text: a package's own base would have replaced it, so it is dropped.
  expect(preview.getAttribute("data-global-theme")).toBe("custom");
  expect(preview.getAttribute("data-preview-theme")).toBe("dark");
  expect(preview.style.getPropertyValue("--cand-bg")).toBe(themeEntry("night").candidate!.surface);
  saveSettingsNow();
  await screen.findByText("已保存");
  expect(save).toHaveBeenLastCalledWith(7, {
    ...saved.preferences,
    global_theme: "custom",
    custom_theme: {
      base: "night",
      candidate_skin: null,
      candidate_skin_dark: null,
      candidate_colors: { text: "#ff0000" },
    },
  });
  fireEvent.click(screen.getByRole("button", { name: /^(主题|主题外观)$/ }));
  const card = screen.getByRole("article", { name: "自定义" });
  expect(within(card).getByRole("switch", { name: "自定义" }).getAttribute("aria-checked")).toBe(
    "true",
  );
  expect(card.querySelector("[data-skin-preview]")?.getAttribute("data-preview-theme")).toBe(
    "dark",
  );
});

test("choosing the custom theme card drops its package and keeps the rest of the custom theme", async () => {
  const saved = {
    ...initial,
    preferences: {
      ...initial.preferences,
      global_theme: "paper" as const,
      custom_theme: { candidate_skin: "sample", candidate_colors: { text: "#123456" } },
    },
  };
  const save = vi
    .fn()
    .mockImplementation(async (_revision, preferences) => ({ ...saved, revision: 8, preferences }));
  render(<SettingsPage client={{ load: async () => saved, save }} />);
  await settingsFormReady();
  fireEvent.click(screen.getByRole("button", { name: /^(主题|主题外观)$/ }));
  const card = screen.getByRole("article", { name: "自定义" });
  // The package has its own card in the carousel, so the custom card no longer names it.
  expect(within(card).getByText("外部皮肤、候选颜色与自定义键盘")).not.toBeNull();
  fireEvent.click(within(card).getByRole("switch", { name: "自定义" }));
  expect(within(card).getByRole("switch", { name: "自定义" }).getAttribute("aria-checked")).toBe(
    "true",
  );
  saveSettingsNow();
  await screen.findByText("已保存");
  expect(save).toHaveBeenLastCalledWith(7, {
    ...saved.preferences,
    global_theme: "custom",
    custom_theme: {
      candidate_skin: null,
      candidate_skin_dark: null,
      candidate_colors: { text: "#123456" },
    },
  });
});

test("complete candidate and preedit font sizes load, preview independently and save", async () => {
  const saved = {
    ...initial,
    preferences: {
      ...initial.preferences,
      candidate_font_size: 19,
      candidate_preedit_font_size: 27,
    },
  };
  const save = vi
    .fn()
    .mockImplementation(async (_revision, preferences) => ({ ...saved, revision: 8, preferences }));
  render(<SettingsPage initialPage="appearance" client={{ load: async () => saved, save }} />);
  fireEvent.click(await screen.findByRole("tab", { name: "字体与大小" }));
  const size = screen.getByLabelText("字号") as HTMLSelectElement;
  selectSettingsTab("预编辑");
  const preedit = screen.getByRole("combobox", { name: "预编辑字号" }) as HTMLSelectElement;
  expect(size.value).toBe("19");
  expect(preedit.value).toBe("27");
  expect([...size.options].map((option) => option.value)).toEqual(
    Array.from({ length: 21 }, (_, index) => String(index + 12)),
  );
  expect([...preedit.options].map((option) => option.value)).toEqual(
    [...size.options].map((option) => option.value),
  );
  const preview = screen
    .getByRole("region", { name: "候选窗口预览" })
    .querySelector<HTMLElement>(".appearance-candidate-preview")!;
  // Both ends and a middle value. Every selection runs the same two assignments, and the two
  // assertions above already pin the complete option list, so walking all 21 values only bought
  // 42 further full re-renders of the settings page -- enough to push this past the 20s timeout
  // on its own, which reports as a product failure rather than a slow test.
  for (const value of [12, 22, 32]) {
    selectSettingsTab("字体与大小");
    fireEvent.change(size, { target: { value: String(value) } });
    selectSettingsTab("预编辑");
    fireEvent.change(preedit, { target: { value: String(44 - value) } });
    expect(preview.style.getPropertyValue("--appearance-font-size")).toBe(`${value}px`);
    expect(preview.style.getPropertyValue("--appearance-preedit-font-size")).toBe(
      `${44 - value}px`,
    );
  }
  expect(save).not.toHaveBeenCalled();
  saveSettingsNow();
  await screen.findByText("已保存");
  expect(save).toHaveBeenCalledWith(7, {
    ...saved.preferences,
    candidate_font_size: 32,
    candidate_preedit_font_size: 12,
  });
});

test("appearance preview follows drafts and skin selection before they are saved", async () => {
  const save = vi.fn();
  render(<SettingsPage initialPage="appearance" client={{ load: async () => initial, save }} />);
  const preview = await screen.findByRole("region", { name: "候选窗口预览" });
  // 桌面只按当前样例占高，不为竖排九项增加不可见占位。
  expect(preview.querySelectorAll("[data-preview-layout] .cand")).toHaveLength(5);
  expect(preview.querySelector('[data-preview-layout="vertical"]')).not.toBeNull();
  expect(preview.querySelector("[data-preview-reserve]")).toBeNull();
  expect(preview.querySelector('[data-font-size="18"]')).not.toBeNull();
  fireEvent.click(
    within(screen.getByRole("radiogroup", { name: "候选项排列方式" })).getByRole("radio", {
      name: "横向",
    }),
  );
  fireEvent.change(screen.getByLabelText("每页候选项数量"), { target: { value: "9" } });
  selectSettingsTab("字体与大小");
  fireEvent.change(screen.getByLabelText("字号"), { target: { value: "20" } });
  // 水杉 logo 在首行拼音之前。
  expect(preview.querySelector(".pinyin > .candidate-brand + .text")).not.toBeNull();
  selectSettingsTab("预编辑");
  fireEvent.change(screen.getByRole("combobox", { name: "候选窗口预编辑" }), {
    target: { value: "empty" },
  });
  // 隐藏拼音后，首行仍为 logo 保留。
  expect(
    preview.querySelector(".container.preedit-hidden > .candidate-brand-row > .candidate-brand"),
  ).not.toBeNull();
  expect(preview.querySelectorAll("[data-preview-layout] .cand")).toHaveLength(9);
  expect(preview.querySelector('[data-preview-layout="horizontal"]')).not.toBeNull();
  // 横排只有当前候选行，没有竖排占位。
  expect(preview.querySelector("[data-preview-reserve]")).toBeNull();
  expect(preview.querySelector('[data-font-size="20"]')).not.toBeNull();
  expect(preview.querySelector<HTMLElement>(".pinyin")?.hidden).toBe(true);
  expect(
    preview.querySelector(".container.preedit-hidden > .pinyin + .row-wrapper > .first"),
  ).not.toBeNull();
  fireEvent.click(screen.getByRole("button", { name: /^(主题|主题外观)$/ }));
  fireEvent.click(screen.getByRole("switch", { name: /夜青/ }));
  fireEvent.click(screen.getByRole("button", { name: "候选窗口" }));
  expect(preview.querySelector('[data-global-theme="night"]')).not.toBeNull();
  // The preview follows the draft at once; the draft itself is written once the edits pause.
  expect(save).not.toHaveBeenCalled();
  await waitFor(() => expect(save).toHaveBeenCalledOnce());
  expect(save).toHaveBeenCalledWith(
    7,
    expect.objectContaining({ candidate_page_size: 9, global_theme: "night" }),
  );
});

test("appearance preview identifies external skins instead of showing a false built-in match", async () => {
  render(
    <SettingsPage
      initialPage="appearance"
      client={{
        load: async () => ({
          ...initial,
          preferences: {
            ...initial.preferences,
            global_theme: "custom",
            custom_theme: { candidate_skin: "external.sample" },
          },
        }),
        save: vi.fn(),
      }}
    />,
  );
  const preview = await screen.findByRole("region", { name: "候选窗口预览" });
  expect(preview.textContent).toContain("当前宿主不支持扫描外部皮肤");
  expect(preview.querySelector(".candidate")).toBeNull();
});

test.each(["quanpin", "shuangpin", "wubi", "japanese"] as const)(
  "appearance preview honors helpcode visibility for %s",
  async (scheme) => {
    render(
      <SettingsPage
        initialPage="appearance"
        client={{
          load: async () => ({
            ...initial,
            preferences: {
              ...initial.preferences,
              scheme,
              quanpin_helpcode: { enabled: false, schema: "ziranma" },
              shuangpin_helpcode: { enabled: true, schema: "ziranma" },
            },
          }),
          save: vi.fn(),
        }}
      />,
    );
    const preview = await screen.findByRole("region", { name: "候选窗口预览" });
    expect(preview.querySelectorAll("[data-preview-layout] .cand-helpcode")).toHaveLength(
      scheme === "shuangpin" ? 5 : 0,
    );
  },
);

test("touch keyboard geometry mirrors Apple defaults and persists height and spacing", async () => {
  const save = vi.fn().mockImplementation(async (_revision, preferences) => ({
    ...initial,
    revision: 8,
    preferences,
  }));
  render(<SettingsPage client={{ load: async () => initial, save }} />);
  fireEvent.click(await screen.findByRole("button", { name: "屏幕键盘" }));
  const height = screen.getByRole("slider", { name: "键盘高度" }) as HTMLInputElement;
  const keys = screen.getByRole("slider", { name: "按键间距" }) as HTMLInputElement;
  const rows = screen.getByRole("slider", { name: "行间距" }) as HTMLInputElement;
  expect(height.value).toBe("0");
  expect(keys.value).toBe("60");
  expect(rows.value).toBe("70");
  expect(screen.getByText("0 dp")).toBeDefined();
  expect(screen.getByText("6.0 dp")).toBeDefined();
  expect(screen.getByText("7.0 dp")).toBeDefined();
  const preview = screen.getByRole("img", { name: "屏幕键盘完整布局预览" });
  expect(preview.getAttribute("data-key-spacing")).toBe("6.0");
  expect(preview.getAttribute("data-row-spacing")).toBe("7.0");
  expect(preview.getAttribute("data-keyboard-height")).toBe("400");
  const voice = screen.getByRole("switch", { name: "顶部语音入口" }) as HTMLInputElement;
  expect(voice.checked).toBe(false);
  fireEvent.change(height, { target: { value: "24" } });
  fireEvent.change(keys, { target: { value: "35" } });
  fireEvent.change(rows, { target: { value: "95" } });
  fireEvent.click(voice);
  expect(screen.getByText("+24 dp")).toBeDefined();
  expect(screen.getByText("3.5 dp")).toBeDefined();
  expect(screen.getByText("9.5 dp")).toBeDefined();
  expect(preview.getAttribute("data-key-spacing")).toBe("3.5");
  expect(preview.getAttribute("data-row-spacing")).toBe("9.5");
  expect(preview.getAttribute("data-keyboard-height")).toBe("424");
  const dragSurface = screen.getByLabelText("拖动预览调整键盘间距");
  fireEvent.pointerDown(dragSurface, {
    pointerId: 1,
    pointerType: "touch",
    clientX: 100,
    clientY: 100,
  });
  fireEvent.pointerMove(dragSurface, {
    pointerId: 1,
    pointerType: "touch",
    clientX: 136,
    clientY: 100,
  });
  fireEvent.pointerUp(dragSurface, {
    pointerId: 1,
    pointerType: "touch",
    clientX: 136,
    clientY: 100,
  });
  expect(preview.getAttribute("data-key-spacing")).toBe("5.5");
  fireEvent.pointerDown(dragSurface, {
    pointerId: 2,
    pointerType: "touch",
    clientX: 100,
    clientY: 100,
  });
  fireEvent.pointerMove(dragSurface, {
    pointerId: 2,
    pointerType: "touch",
    clientX: 100,
    clientY: 118,
  });
  fireEvent.pointerUp(dragSurface, {
    pointerId: 2,
    pointerType: "touch",
    clientX: 100,
    clientY: 118,
  });
  expect(preview.getAttribute("data-row-spacing")).toBe("10.0");
  saveSettingsNow();
  await screen.findByText("已保存");
  expect(save).toHaveBeenCalledWith(7, {
    ...initial.preferences,
    touch_keyboard_height_adjustment: 24,
    touch_key_spacing_tenths: 55,
    touch_row_spacing_tenths: 100,
    touch_voice_shortcut: true,
  });
});

// macOS 的键盘窗口高度固定，间距也固定成默认值：屏幕键盘页没有尺寸组，预览画键盘实际的样子，手写并进这一页。
test("macOS shows the screen keyboard without size controls and previews the fixed geometry", async () => {
  const save = vi.fn();
  render(
    <SettingsPage
      client={{
        load: async () => ({
          ...initial,
          preferences: {
            ...initial.preferences,
            touch_keyboard_height_adjustment: 24,
            touch_key_spacing_tenths: 35,
            touch_row_spacing_tenths: 95,
          },
        }),
        save,
        host: testHost({ platform: "macos" }),
        openScreenKeyboard: vi.fn(),
        openHandwriting: vi.fn(),
        loadDefaultPreferences: vi.fn().mockResolvedValue(initial.preferences),
      }}
    />,
  );
  await settingsReady();
  fireEvent.click(screen.getByRole("button", { name: "键盘与手写" }));
  const page = await screen.findByRole("group", { name: "键盘与手写" });
  expect(within(page).getByRole("tab", { name: "键盘", selected: true })).toBeTruthy();
  expect(within(page).queryByRole("tabpanel", { name: "手写" })).toBeNull();
  for (const slider of ["键盘高度", "按键间距", "行间距"])
    expect(within(page).queryByRole("slider", { name: slider })).toBeNull();
  expect(within(page).queryByText("尺寸")).toBeNull();
  expect(within(page).queryByRole("button", { name: "恢复屏幕键盘默认设置" })).toBeNull();
  expect(within(page).queryByLabelText("拖动预览调整键盘间距")).toBeNull();
  const preview = within(page).getByRole("img", { name: "屏幕键盘完整布局预览" });
  expect(preview.getAttribute("data-key-spacing")).toBe("6.0");
  expect(preview.getAttribute("data-row-spacing")).toBe("7.0");
  expect(preview.getAttribute("data-keyboard-height")).toBe("400");
  expect(within(page).getByText("打开屏幕键盘")).toBeTruthy();
  fireEvent.click(within(page).getByRole("tab", { name: "手写" }));
  expect(within(page).getByText("macOS 手写识别板")).toBeTruthy();
  expect(within(page).getByText("打开手写识别板")).toBeTruthy();
  expect(within(page).getByRole("tabpanel", { name: "手写" })).toBeTruthy();
  expect(within(page).queryByRole("img", { name: "屏幕键盘完整布局预览" })).toBeNull();
  fireEvent.click(within(page).getByRole("tab", { name: "键盘" }));
  expect(within(page).getByRole("img", { name: "屏幕键盘完整布局预览" })).toBe(preview);
  // 这一页没有偏好，页脚不给全局的「恢复默认设置」。
  expect(screen.queryByRole("button", { name: "恢复默认设置" })).toBeNull();
  expect(save).not.toHaveBeenCalled();
});

// Linux 的键盘窗口高度固定，间距照旧可调；「恢复默认」只说这一页看得到的几项。
test("Linux keeps the spacing sliders but drops the height that its keyboard window ignores", async () => {
  render(
    <SettingsPage
      client={{
        load: async () => initial,
        save: vi.fn(),
        host: testHost({ platform: "linux" }),
        openScreenKeyboard: vi.fn(),
        openHandwriting: vi.fn(),
      }}
    />,
  );
  await settingsReady();
  fireEvent.click(screen.getByRole("button", { name: "键盘与手写" }));
  const page = await screen.findByRole("group", { name: "键盘与手写" });
  expect(within(page).queryByRole("slider", { name: "键盘高度" })).toBeNull();
  expect(within(page).getByRole("slider", { name: "按键间距" })).toBeTruthy();
  expect(within(page).getByRole("slider", { name: "行间距" })).toBeTruthy();
  expect(within(page).getByLabelText("拖动预览调整键盘间距")).toBeTruthy();
  expect(within(page).getByText("间距和顶部语音入口回到默认")).toBeTruthy();
  fireEvent.click(within(page).getByRole("button", { name: "恢复屏幕键盘默认设置" }));
  const dialog = await screen.findByRole("alertdialog");
  expect(within(dialog).getByText("间距和顶部语音入口都会回到默认。")).toBeTruthy();
  await answerConfirm("cancel");
  fireEvent.click(within(page).getByRole("tab", { name: "手写" }));
  expect(within(page).getByText("打开手写识别板")).toBeTruthy();
});

// Windows 的手写页也只有一个打开按钮，与原生设置窗口一样并进「屏幕键盘与手写」；Windows 有触屏设备，高度和间距都在。
test("Windows folds handwriting into the screen keyboard page and keeps every size control", async () => {
  render(
    <SettingsPage
      client={{
        load: async () => initial,
        save: vi.fn(),
        host: testHost({ platform: "windows" }),
        openScreenKeyboard: vi.fn(),
        openHandwriting: vi.fn(),
      }}
    />,
  );
  await settingsReady();
  expect(screen.queryByRole("button", { name: "手写输入" })).toBeNull();
  fireEvent.click(screen.getByRole("button", { name: "键盘与手写" }));
  const page = await screen.findByRole("group", { name: "键盘与手写" });
  for (const slider of ["键盘高度", "按键间距", "行间距"])
    expect(within(page).getByRole("slider", { name: slider })).toBeTruthy();
  // Windows 不是 touch_toolbar_components 的宿主，说明不再提工具栏按钮。
  expect(within(page).getByText("高度、间距和顶部语音入口回到默认")).toBeTruthy();
  fireEvent.click(within(page).getByRole("tab", { name: "手写" }));
  expect(within(page).getByText("打开手写识别板")).toBeTruthy();
});

test("skin preview switches are independent, reversible and do not change saved selection", async () => {
  const save = vi.fn().mockImplementation(async (_revision, preferences) => ({
    ...initial,
    revision: 8,
    preferences,
  }));
  render(<SettingsPage client={{ load: async () => initial, save }} />);
  await settingsFormReady();
  fireEvent.click(screen.getByRole("button", { name: /^(主题|主题外观)$/ }));
  const cards = screen.getAllByRole("article");
  expect(cards).toHaveLength(7);
  const preview = (card: HTMLElement) =>
    card.querySelector("[data-skin-preview]")?.getAttribute("data-preview-theme");
  // A built-in theme is one fixed palette, so only the system card and the custom card over the system base offer a light/dark preview.
  const toggled = cards.filter((card) => within(card).queryByRole("button", { name: "预览浅色" }));
  expect(toggled).toEqual([
    screen.getByRole("article", { name: "跟随系统" }),
    screen.getByRole("article", { name: "自定义" }),
  ]);
  for (const [title, appearance] of [
    ["水杉", "dark"],
    ["浅色", "light"],
    ["纸白", "light"],
    ["夜青", "dark"],
    ["墨", "dark"],
  ] as const)
    expect(preview(screen.getByRole("article", { name: title }))).toBe(appearance);
  const system = toggled[0];
  expect(preview(system)).toBe("dark");
  fireEvent.click(within(system).getByRole("button", { name: "预览浅色" }));
  expect(preview(system)).toBe("light");
  expect(screen.getByRole("switch", { name: /跟随系统/ }).getAttribute("aria-checked")).toBe(
    "true",
  );
  expect(preview(screen.getByRole("article", { name: "水杉" }))).toBe("dark");
  fireEvent.click(within(system).getByRole("button", { name: "预览深色" }));
  expect(preview(system)).toBe("dark");
  expect(save).not.toHaveBeenCalled();
  fireEvent.click(screen.getByRole("switch", { name: /夜青/ }));
  fireEvent.click(within(system).getByRole("button", { name: "预览浅色" }));
  fireEvent.click(screen.getByRole("button", { name: "候选窗口" }));
  fireEvent.click(screen.getByRole("button", { name: /^(主题|主题外观)$/ }));
  expect(preview(system)).toBe("light");
  saveSettingsNow();
  await screen.findByText("已保存");
  expect(save).toHaveBeenCalledWith(7, { ...initial.preferences, global_theme: "night" });
});

test("each skin card includes both six-candidate previews without duplicate IDs", async () => {
  const mounted = render(<SettingsPage client={{ load: async () => initial, save: vi.fn() }} />);
  await settingsFormReady();
  fireEvent.click(screen.getByRole("button", { name: /^(主题|主题外观)$/ }));
  const cards = screen.getAllByRole("article");
  expect(cards).toHaveLength(7);
  for (const card of cards) {
    const previews = card.querySelectorAll("[data-preview-layout]");
    expect(previews).toHaveLength(2);
    expect(card.querySelectorAll(".ftb-preview-host .status-bar")).toHaveLength(1);
    for (const layout of ["horizontal", "vertical"]) {
      const preview = card.querySelector(`[data-preview-layout="${layout}"]`)!;
      expect(preview.querySelectorAll(".row-wrapper")).toHaveLength(6);
      expect(preview.querySelectorAll(".first")).toHaveLength(1);
      expect(preview.querySelector(".pinyin .text")?.textContent).toBe("ni'mf");
      // Theme cards draw the core default, 全拼 with its helper codes hidden.
      expect(preview.querySelectorAll(".cand-helpcode")).toHaveLength(0);
      expect(preview.querySelector(".first .text")?.textContent).toBe("1你们");
      expect(
        Array.from(
          preview.querySelectorAll(layout === "horizontal" ? ".num" : ".cand-no"),
          (node) => node.textContent,
        ),
      ).toEqual(["1", "2", "3", "4", "5", "6"]);
    }
  }
  expect(mounted.container.querySelectorAll("#realContainer")).toHaveLength(0);
  const ids = Array.from(mounted.container.querySelectorAll("[id]"), (element) => element.id);
  expect(new Set(ids).size).toBe(ids.length);
});

test("skin header controls precede previews and always keep one selected skin", async () => {
  const save = vi.fn();
  render(<SettingsPage client={{ load: async () => initial, save }} />);
  await settingsFormReady();
  fireEvent.click(screen.getByRole("button", { name: /^(主题|主题外观)$/ }));
  const cards = screen.getAllByRole("article");
  for (const card of cards) {
    const header = card.querySelector("[data-skin-card-header]")!;
    expect(header.nextElementSibling).toBe(card.querySelector("[data-skin-preview]"));
    const control = within(card).getByRole("switch");
    expect(control.tagName).toBe("BUTTON");
    expect(header.contains(control)).toBe(true);
    expect(card.querySelectorAll("[data-skin-stage]")).toHaveLength(3);
    fireEvent.click(control);
    fireEvent.click(control);
    expect(control.getAttribute("aria-checked")).toBe("true");
    expect(
      screen.getAllByRole("switch").filter((item) => item.getAttribute("aria-checked") === "true"),
    ).toHaveLength(1);
    // Static samples cannot select a different skin by clicking their labels.
    const other = cards.find((item) => item !== card)!;
    fireEvent.click(other.querySelector("[data-skin-preview]")!);
    expect(control.getAttribute("aria-checked")).toBe("true");
  }
  expect(save).not.toHaveBeenCalled();
});

test("floating toolbar settings use Windows defaults and persist independently", async () => {
  const client: SettingsClient = {
    load: vi.fn().mockResolvedValue(initial),
    save: vi.fn().mockImplementation(async (_revision, preferences) => ({
      ...initial,
      revision: 8,
      preferences,
    })),
  };
  render(<SettingsPage client={client} />);
  await settingsReady();
  fireEvent.click(screen.getByRole("button", { name: /^(悬浮工具栏|快捷工具)$/ }));
  const enabled = (await screen.findByRole("switch", {
    name: "在桌面显示悬浮工具栏",
  })) as HTMLInputElement;
  expect(enabled.checked).toBe(true);
  expect((screen.getByLabelText("工具栏大小") as HTMLSelectElement).value).toBe("100");
  // 中/英按钮的开关叫「中英文切换」，没有另一行锁定的「始终显示」。
  expect(screen.getAllByRole("checkbox", { name: "中英文切换" })).toHaveLength(1);
  expect((screen.getByRole("checkbox", { name: "中英文切换" }) as HTMLInputElement).checked).toBe(
    true,
  );
  expect(screen.queryByText("始终显示")).toBeNull();
  expect((screen.getByRole("checkbox", { name: "全角 / 半角" }) as HTMLInputElement).checked).toBe(
    true,
  );
  expect((screen.getByRole("checkbox", { name: "屏幕键盘" }) as HTMLInputElement).checked).toBe(
    false,
  );
  // 175% 一档写成 150% 缩放加 28 的图标，和以前两个下拉都拉满时一样大。
  fireEvent.change(screen.getByLabelText("工具栏大小"), { target: { value: "175" } });
  // 自动隐藏出厂关（对齐 Windows v0.11.1）；和 Windows 设置页一样，关闭时延时的整行留着但置灰。
  const autoHide = screen.getByRole("switch", { name: "自动隐藏工具栏" }) as HTMLInputElement;
  expect(autoHide.checked).toBe(false);
  expect((screen.getByLabelText("自动隐藏延时") as HTMLInputElement).disabled).toBe(true);
  expect((screen.getByRole("switch", { name: "工具栏阴影" }) as HTMLInputElement).checked).toBe(
    true,
  );
  fireEvent.click(autoHide);
  expect((screen.getByLabelText("自动隐藏延时") as HTMLInputElement).disabled).toBe(false);
  fireEvent.change(screen.getByLabelText("自动隐藏延时"), { target: { value: "12" } });
  fireEvent.click(screen.getByRole("switch", { name: "在桌面显示悬浮工具栏" }));
  fireEvent.click(screen.getByRole("checkbox", { name: "全角 / 半角" }));
  fireEvent.click(screen.getByRole("checkbox", { name: "屏幕键盘" }));
  fireEvent.click(screen.getByRole("checkbox", { name: "中英文切换" }));
  saveSettingsNow();
  await screen.findByText("已保存");
  expect(client.save).toHaveBeenCalledWith(7, {
    ...initial.preferences,
    floating_toolbar: {
      enabled: false,
      english_mode: false,
      // 默认开启，这里没动过。
      input_scheme: true,
      fullwidth: false,
      punctuation: true,
      character_set: true,
      // Opt-in components, at their defaults: this host offers no handwriting or voice switch, and
      // emoji was not touched here. The default toolbar is the compact one.
      emoji: false,
      handwriting: false,
      screen_keyboard: true,
      voice: false,
      settings: true,
      // 自动隐藏在默认快照里是关的，这一轮把它打开并调到 12 秒。
      auto_hide: true,
      auto_hide_delay: 12,
      shadow: true,
      scale_percent: 150,
      font_size: 28,
    },
  });
});

test("the toolbar size shows a combination set elsewhere as custom without rewriting it", async () => {
  const save = vi.fn().mockImplementation(async (_revision, preferences) => ({
    ...initial,
    revision: 8,
    preferences,
  }));
  const stored = {
    ...initial,
    preferences: {
      ...initial.preferences,
      floating_toolbar: {
        ...defaultFloatingToolbar,
        scale_percent: 125 as const,
        font_size: 18 as const,
      },
    },
  };
  render(<SettingsPage client={{ load: vi.fn().mockResolvedValue(stored), save }} />);
  await settingsReady();
  fireEvent.click(screen.getByRole("button", { name: /^(悬浮工具栏|快捷工具)$/ }));
  // Windows 原生设置页仍然分开调缩放和图标；凑不成一档时照实显示，打开页面不改写。
  const size = (await screen.findByLabelText("工具栏大小")) as HTMLSelectElement;
  expect(size.value).toBe("custom");
  expect(size.selectedOptions[0]?.textContent).toBe("自定义（缩放 125%，图标 18）");
  expect(save).not.toHaveBeenCalled();
  fireEvent.change(size, { target: { value: "125" } });
  saveSettingsNow();
  await screen.findByText("已保存");
  expect(save).toHaveBeenCalledWith(7, {
    ...stored.preferences,
    floating_toolbar: { ...stored.preferences.floating_toolbar, scale_percent: 125, font_size: 24 },
  });
});

// The handwriting and voice buttons are this client's own additions to the toolbar and only one host
// draws them. A switch for them anywhere else would turn off something that is not there, and having
// no switch at all - which is how they shipped - leaves two buttons the user cannot remove. Both are
// opt-in now, so the switch a new profile sees is off and the button is not on its toolbar.
test("the toolbar's handwriting and voice switches follow the host that draws them", async () => {
  const client: SettingsClient = {
    load: vi.fn().mockResolvedValue(initial),
    save: vi.fn().mockImplementation(async (_revision, preferences) => ({
      ...initial,
      revision: 8,
      preferences,
    })),
    host: macosHostCapabilities as HostCapabilities,
  };
  render(<SettingsPage client={client} />);
  await settingsReady();
  fireEvent.click(screen.getByRole("button", { name: /^(悬浮工具栏|快捷工具)$/ }));
  const handwriting = (await screen.findByRole("checkbox", {
    name: "手写识别板",
  })) as HTMLInputElement;
  const voice = screen.getByRole("checkbox", { name: "语音输入" }) as HTMLInputElement;
  // Both are opt-in, so a profile that has not chosen sees them off, and the toolbar it gets is the
  // compact one. Turning one on must move only that one.
  expect(handwriting.checked).toBe(false);
  expect(voice.checked).toBe(false);
  // 切换输入方案的按钮默认开启。
  const inputScheme = screen.getByRole("checkbox", { name: "切换输入方案" }) as HTMLInputElement;
  expect(inputScheme.checked).toBe(true);

  fireEvent.click(handwriting);
  saveSettingsNow();
  await waitFor(() => expect(client.save).toHaveBeenCalled());
  const [, saved] = (client.save as ReturnType<typeof vi.fn>).mock.calls.at(-1) as [
    number,
    { floating_toolbar: FloatingToolbarPreferences },
  ];
  expect(saved.floating_toolbar.handwriting).toBe(true);
  expect(saved.floating_toolbar.voice).toBe(false);
  expect(saved.floating_toolbar.input_scheme).toBe(true);
});

test("a host without those toolbar buttons is not offered their switches", async () => {
  render(
    <SettingsPage
      client={{
        load: vi.fn().mockResolvedValue(initial),
        save: vi.fn(),
        host: {
          ...macosHostCapabilities,
          floating_toolbar_handwriting: false,
          floating_toolbar_voice: false,
          floating_toolbar_input_scheme: false,
        } as HostCapabilities,
      }}
    />,
  );
  await settingsReady();
  fireEvent.click(screen.getByRole("button", { name: /^(悬浮工具栏|快捷工具)$/ }));
  // The rest of the component list is still there, so this is about those two and not about the
  // section having failed to render.
  expect(await screen.findByRole("checkbox", { name: "表情与符号" })).toBeTruthy();
  expect(screen.queryByRole("checkbox", { name: "手写识别板" })).toBeNull();
  expect(screen.queryByRole("checkbox", { name: "语音输入" })).toBeNull();
  expect(screen.queryByRole("checkbox", { name: "切换输入方案" })).toBeNull();
});

test("help, about and feedback pages expose their Windows content and actions", async () => {
  const openExternalUrl = vi.fn().mockResolvedValue(undefined);
  const copyText = vi.fn().mockResolvedValue(undefined);
  const client: SettingsClient = {
    load: vi.fn().mockResolvedValue(initial),
    save: vi.fn(),
    openExternalUrl,
    copyText,
  };
  render(<SettingsPage client={client} />);
  await settingsReady();

  fireEvent.click(screen.getByRole("button", { name: /^(关于|关于水杉)$/ }));
  selectSettingsTab("帮助与反馈");
  fireEvent.click(screen.getByRole("button", { name: "帮助" }));
  expect(await screen.findByText("快速上手")).toBeDefined();
  expect(screen.getByText(/Win \+ Space/)).toBeDefined();
  fireEvent.click(screen.getByRole("button", { name: "完整文档（网页）" }));
  await waitFor(() => expect(openExternalUrl).toHaveBeenCalledWith("https://msime.app/docs/"));

  fireEvent.click(screen.getByRole("button", { name: /^(关于|关于水杉)$/ }));
  expect(await screen.findByText("Metasequoia IME")).toBeDefined();
  selectSettingsTab("许可与隐私");
  fireEvent.click(screen.getByRole("button", { name: "开源许可协议" }));
  await waitFor(() =>
    expect(openExternalUrl).toHaveBeenCalledWith(
      "https://github.com/metasequoiaime/msime/blob/main/LICENSE",
    ),
  );

  fireEvent.click(screen.getByRole("button", { name: /^(关于|关于水杉)$/ }));
  selectSettingsTab("帮助与反馈");
  expect(await screen.findByText("GitHub Issues")).toBeDefined();
  fireEvent.click(screen.getByRole("button", { name: "复制群号" }));
  await waitFor(() => expect(copyText).toHaveBeenCalledWith("829919142"));
  fireEvent.click(screen.getByRole("button", { name: "查看 Issues" }));
  await waitFor(() =>
    expect(openExternalUrl).toHaveBeenCalledWith("https://github.com/metasequoiaime/msime/issues"),
  );
});

test("Linux help quick start covers both Fcitx5 and IBus", async () => {
  const client: SettingsClient = {
    load: vi.fn().mockResolvedValue(initial),
    save: vi.fn(),
    host: testHost({ platform: "linux" }),
  };
  render(<SettingsPage client={client} />);
  await settingsReady();

  fireEvent.click(screen.getByRole("button", { name: /^(关于|关于水杉)$/ }));
  selectSettingsTab("帮助与反馈");
  fireEvent.click(screen.getByRole("button", { name: "帮助" }));
  // Linux 与 macOS 一样用术语卡片回答「输入法列表里没有」，两种框架的手动步骤都在那一行里。
  const problems = await screen.findByRole("group", { name: "遇到问题" });
  const quickStart = within(problems).getByText(/fcitx5-configtool/);
  // First-run setup adds the input method on its own; the manual steps are the fallback, and --register adds it back.
  expect(quickStart.textContent).toContain("msime-linux-setup --register");
  expect(quickStart.textContent).toContain(
    "「水杉输入法」（英文界面显示为「MSIME」）加入当前输入法组",
  );
  // The name IBus lists is the component's longname.
  expect(quickStart.textContent).toContain("「Metasequoia 水杉输入法」");
  expect(quickStart.textContent).not.toContain("MSIME Client");
  expect(screen.queryByText(/Win \+ Space/)).toBeNull();
});

test("Linux help network section says what goes online and where credentials live", async () => {
  const client: SettingsClient = {
    load: vi.fn().mockResolvedValue(initial),
    save: vi.fn(),
    host: testHost({ platform: "linux" }),
  };
  render(<SettingsPage client={client} />);
  await settingsReady();

  fireEvent.click(screen.getByRole("button", { name: /^(关于|关于水杉)$/ }));
  selectSettingsTab("帮助与反馈");
  fireEvent.click(screen.getByRole("button", { name: "帮助" }));
  const network = await screen.findByText(/日常拼音输入无需联网/);
  const text = network.textContent ?? "";
  // 云候选新装默认关闭，首次配置时勾选才打开；开启时发送的是正在输入的拼写。
  expect(text).toContain("云候选默认关闭");
  expect(text).toContain("Google input-tools");
  expect(text).toContain("msime-linux-online-provider");
  expect(text).toContain("msime-linux-voice-provider");
  // 候选翻译新装不联网，水杉账号要用户显式选择，文案说明选了它会发送什么；语音和 AI 仍要等配置好服务。
  expect(text).toContain("候选词翻译默认不联网");
  expect(text).toContain("选择水杉账号把当前页的中文候选词发送到 api.msime.app 之后才会发请求");
  expect(text).toContain("语音识别和 AI 功能只在启用并配置好对应服务后联网");
  expect(text).not.toContain("填好凭据后联网");
  // The provider credentials are private files; NiuTrans and custom translation keys are the exception and the copy says so.
  expect(text).toContain("ai-provider.json、tencent-provider.json 和 voice-provider.json");
  expect(text).toContain("不进入共享设置");
  expect(text).toContain("小牛翻译和自定义翻译服务的密钥则保存在共享设置中");
  expect(text).not.toContain("不保存或转发 provider 的凭据");
});

test("Android help and about pages use mobile instructions and project links", async () => {
  const openExternalUrl = vi.fn().mockResolvedValue(undefined);
  const client: SettingsClient = {
    load: vi.fn().mockResolvedValue(initial),
    save: vi.fn(),
    openExternalUrl,
    host: testHost({ platform: "android", floating_toolbar: false }),
  };
  render(<SettingsPage client={client} />);
  await settingsReady();

  fireEvent.click(screen.getByRole("button", { name: "反馈" }));
  fireEvent.click(screen.getByRole("button", { name: "帮助" }));
  expect(await screen.findByText(/Android 平台的中文输入法/)).toBeDefined();
  expect(screen.getByText(/语言和输入法/)).toBeDefined();
  expect(screen.queryByText(/Win \+ Space/)).toBeNull();
  fireEvent.click(screen.getByRole("button", { name: "完整文档（网页）" }));
  await waitFor(() => expect(openExternalUrl).toHaveBeenCalledWith("https://msime.app/docs/"));

  fireEvent.click(screen.getByRole("button", { name: /^(关于|关于水杉)$/ }));
  expect(await screen.findByText(/Android 触屏输入体验/)).toBeDefined();
  expect(screen.queryByRole("button", { name: /^(悬浮工具栏|快捷工具)$/ })).toBeNull();
  fireEvent.click(screen.getByRole("button", { name: "开源许可协议" }));
  await waitFor(() =>
    expect(openExternalUrl).toHaveBeenCalledWith(
      "https://github.com/metasequoiaime/msime/blob/main/LICENSE",
    ),
  );
  fireEvent.click(screen.getByRole("button", { name: "隐私政策" }));
  await waitFor(() => expect(openExternalUrl).toHaveBeenCalledWith("https://msime.app/privacy/"));

  fireEvent.click(screen.getByRole("button", { name: "反馈" }));
  fireEvent.click(screen.getByRole("button", { name: "查看 Issues" }));
  await waitFor(() =>
    expect(openExternalUrl).toHaveBeenCalledWith("https://github.com/metasequoiaime/msime/issues"),
  );
});

// 网站的 Linux 段落已与这个宿主一致（检查更新、凭据存在 0600 文件里），所以 Linux 与其他平台一样打开 msime.app/privacy/。
test("the privacy link opens msime.app/privacy/ on every platform", async () => {
  const expected: Record<string, string> = {
    linux: "https://msime.app/privacy/",
    windows: "https://msime.app/privacy/",
    macos: "https://msime.app/privacy/",
    android: "https://msime.app/privacy/",
    harmony: "https://msime.app/privacy/",
    ios: "https://msime.app/privacy/",
  };
  for (const [platform, url] of Object.entries(expected)) {
    const openExternalUrl = vi.fn().mockResolvedValue(undefined);
    render(
      <SettingsPage
        client={{
          load: vi.fn().mockResolvedValue(initial),
          save: vi.fn(),
          openExternalUrl,
          host: testHost({ platform }),
        }}
      />,
    );
    await settingsReady();
    fireEvent.click(screen.getByRole("button", { name: /^(关于|关于水杉)$/ }));
    selectSettingsTab("许可与隐私");
    // HarmonyOS 关于页把链接放在「隐私政策」行的「查看」按钮上。
    const privacy = platform === "harmony" ? "查看隐私政策" : "隐私政策";
    fireEvent.click(await screen.findByRole("button", { name: privacy }));
    await waitFor(() => expect(openExternalUrl).toHaveBeenCalledWith(url));
    expect(openExternalUrl).toHaveBeenCalledTimes(1);
    cleanup();
  }
});

test("iOS help opens keyboard settings and feedback builds a visible report", async () => {
  const openExternalUrl = vi.fn().mockResolvedValue(undefined);
  const openSystemKeyboardSettings = vi.fn().mockResolvedValue(undefined);
  const copyText = vi.fn().mockResolvedValue(undefined);
  render(
    <SettingsPage
      client={{
        load: vi.fn().mockResolvedValue(initial),
        save: vi.fn(),
        openExternalUrl,
        openSystemKeyboardSettings,
        copyText,
        host: testHost({ platform: "ios" }),
      }}
    />,
  );

  fireEvent.click(screen.getByRole("button", { name: "反馈" }));
  // 帮助 is an entry on the 反馈 page, which is only drawn once the settings have loaded.
  fireEvent.click(await screen.findByRole("button", { name: "帮助" }));
  expect(await screen.findByText("允许完全访问")).toBeDefined();
  fireEvent.click(screen.getByRole("button", { name: "打开系统键盘设置" }));
  await waitFor(() => expect(openSystemKeyboardSettings).toHaveBeenCalledOnce());

  fireEvent.click(screen.getByRole("button", { name: "反馈" }));
  fireEvent.change(screen.getByRole("combobox", { name: "反馈类型" }), {
    target: { value: "候选词不对" },
  });
  fireEvent.change(screen.getByRole("textbox", { name: "反馈描述" }), {
    target: { value: "synthetic repro" },
  });
  fireEvent.click(screen.getByRole("button", { name: "复制报告" }));
  await waitFor(() => expect(copyText).toHaveBeenCalledWith(expect.stringContaining("候选词不对")));
  fireEvent.click(screen.getByRole("button", { name: "在 GitHub 提交" }));
  await waitFor(() =>
    expect(openExternalUrl).toHaveBeenCalledWith(expect.stringContaining("/issues/new?")),
  );
  expect(new URL(openExternalUrl.mock.calls.at(-1)?.[0] ?? "").searchParams.get("body")).toContain(
    "synthetic repro",
  );
});

test("macOS support pages use client project and privacy links", async () => {
  const openExternalUrl = vi.fn().mockResolvedValue(undefined);
  const openThirdPartyLicenses = vi.fn().mockResolvedValue(undefined);
  const copyText = vi.fn().mockResolvedValue(undefined);
  render(
    <SettingsPage
      client={{
        load: vi.fn().mockResolvedValue(initial),
        save: vi.fn(),
        openExternalUrl,
        openThirdPartyLicenses,
        copyText,
        host: testHost({ platform: "macos" }),
      }}
    />,
  );

  fireEvent.click(screen.getByRole("button", { name: /^(关于|关于水杉)$/ }));
  await screen.findByText("Metasequoia IME");
  selectSettingsTab("许可与隐私");
  fireEvent.click(screen.getByRole("button", { name: "开源许可协议" }));
  await waitFor(() =>
    expect(openExternalUrl).toHaveBeenCalledWith(
      "https://github.com/metasequoiaime/msime/blob/main/LICENSE",
    ),
  );
  fireEvent.click(screen.getByRole("button", { name: "隐私政策" }));
  await waitFor(() => expect(openExternalUrl).toHaveBeenCalledWith("https://msime.app/privacy/"));
  fireEvent.click(screen.getByRole("button", { name: "第三方组件许可" }));
  await waitFor(() => expect(openThirdPartyLicenses).toHaveBeenCalledOnce());

  fireEvent.click(screen.getByRole("button", { name: /^(关于|关于水杉)$/ }));
  selectSettingsTab("帮助与反馈");
  fireEvent.change(screen.getByRole("combobox", { name: "反馈类型" }), {
    target: { value: "候选词不对" },
  });
  fireEvent.change(screen.getByRole("textbox", { name: "反馈描述" }), {
    target: { value: "synthetic macOS repro" },
  });
  fireEvent.click(screen.getByRole("button", { name: "复制报告" }));
  await waitFor(() =>
    expect(copyText).toHaveBeenCalledWith(expect.stringContaining("synthetic macOS repro")),
  );
  fireEvent.click(screen.getByRole("button", { name: "在 GitHub 提交" }));
  await waitFor(() =>
    expect(openExternalUrl).toHaveBeenCalledWith(expect.stringContaining("/issues/new?")),
  );
  fireEvent.click(screen.getByRole("button", { name: "查看 Issues" }));
  await waitFor(() =>
    expect(openExternalUrl).toHaveBeenCalledWith("https://github.com/metasequoiaime/msime/issues"),
  );
});

test("macOS and iOS help pages use their native host instructions", async () => {
  const macos = render(
    <SettingsPage
      client={{
        load: vi.fn().mockResolvedValue(initial),
        save: vi.fn(),
        host: testHost({ platform: "macos" }),
      }}
    />,
  );
  fireEvent.click(screen.getByRole("button", { name: /^(关于|关于水杉)$/ }));
  // 帮助 is an entry on the 反馈 page, which is only drawn once the settings have loaded.
  await settingsReady();
  selectSettingsTab("帮助与反馈");
  fireEvent.click(await screen.findByRole("button", { name: "帮助" }));
  // macOS answers the three questions as term/description rows, not prose, so the page carries the
  // reference window's own terms rather than the shared platform intro.
  expect(await screen.findByRole("group", { name: "开始输入" })).toBeDefined();
  expect(screen.getByRole("group", { name: "候选词释义" })).toBeDefined();
  expect(screen.getByRole("group", { name: "遇到问题" })).toBeDefined();
  expect(screen.getByText("数字键 1–9")).toBeDefined();
  expect(screen.getByText("Option / Control + 数字")).toBeDefined();
  expect(screen.getByText(/Shift\+Tab 反向/)).toBeDefined();
  expect(screen.getByText(/系统设置 › 键盘 › 文字输入 › 输入法/)).toBeDefined();
  expect(screen.queryByText(/macOS 平台的中文输入法/)).toBeNull();
  expect(screen.queryByText(/Win \+ Space/)).toBeNull();
  fireEvent.click(screen.getByRole("button", { name: /^(关于|关于水杉)$/ }));
  expect(await screen.findByText(/现代 macOS 桌面体验/)).toBeDefined();
  macos.unmount();

  render(
    <SettingsPage
      client={{
        load: vi.fn().mockResolvedValue(initial),
        save: vi.fn(),
        host: testHost({ platform: "ios" }),
      }}
    />,
  );
  fireEvent.click(screen.getByRole("button", { name: "反馈" }));
  // 帮助 is an entry on the 反馈 page, which is only drawn once the settings have loaded.
  fireEvent.click(await screen.findByRole("button", { name: "帮助" }));
  expect(await screen.findByText(/iOS 平台的中文输入法/)).toBeDefined();
  expect(screen.getByText(/应用的输入源按钮/)).toBeDefined();
  expect(screen.getByText(/键盘扩展的日常拼音输入无需联网/)).toBeDefined();
  expect(screen.queryByText(/Win \+ Space/)).toBeNull();
  fireEvent.click(screen.getByRole("button", { name: /^(关于|关于水杉)$/ }));
  expect(await screen.findByText(/iPhone 与 iPad 触屏输入体验/)).toBeDefined();
});

// 侧栏连续平铺页面；宿主不提供的页不留空位，子页从父页里进入。
test("侧栏连续平铺页面，宿主不提供的页不留空位", async () => {
  render(
    <SettingsPage
      client={{
        load: vi.fn().mockResolvedValue(initial),
        save: vi.fn(),
        host: testHost({ platform: "windows", floating_toolbar: true }),
      }}
    />,
  );
  await settingsReady();
  const sidebar = screen.getByRole("navigation", { name: "设置分类" });
  const titles = within(sidebar)
    .getAllByRole("button")
    .map((item) => item.textContent ?? "");
  expect(titles).toEqual([
    "输入",
    "词库",
    "快捷键",
    "标点与翻译",
    "语音输入",
    "键盘与手写",
    "主题",
    "候选窗口",
    "悬浮工具栏",
    "剪贴板",
    "AI",
    "维护与诊断",
    "关于",
  ]);
  expect(within(sidebar).queryAllByRole("region")).toHaveLength(0);
  for (const title of ["打字", "输入方式", "外观", "工具", "支持"]) {
    expect(within(sidebar).queryByRole("button", { name: title })).toBeNull();
  }
  for (const title of ["AI 对话", "背单词", "帮助", "辅助码", "其他平台下载", "社区"]) {
    expect(titles).not.toContain(title);
  }
});

test("Linux Ctrl+Space dropdown preserves legacy defaults, saves exclusively and reloads disabled", async () => {
  let snapshot = initial;
  const save = vi.fn().mockImplementation(async (_revision, preferences) => {
    snapshot = { ...initial, revision: 8, preferences };
    return snapshot;
  });
  const client = {
    load: async () => snapshot,
    save,
    host: testHost({ platform: "linux", mode_switch_shortcuts: true }),
  };
  const page = render(<SettingsPage initialPage="shortcuts" client={client} />);
  await settingsReady();
  const select = screen.getByRole("combobox", { name: "切换中英文" }) as HTMLSelectElement;
  expect(select.value).toBe("shift");
  expect(screen.queryByRole("switch", { name: "Ctrl+Space 切换中英文" })).toBeNull();
  expect(screen.getByText(/Fcitx5.*全局快捷键/)).toBeTruthy();
  expect(save).not.toHaveBeenCalled();
  fireEvent.change(select, { target: { value: "ctrl_space" } });
  saveSettingsNow();
  await screen.findByText("已保存");
  expect(save).toHaveBeenCalledWith(
    7,
    expect.objectContaining({
      keybindings: expect.objectContaining({
        switch_language_ctrl_space: true,
        switch_language_shift: false,
        switch_language_ctrl: false,
        switch_language_ctrl_alt_space: false,
      }),
    }),
  );
  page.unmount();
  const reloaded = render(<SettingsPage initialPage="shortcuts" client={client} />);
  await settingsReady();
  const reloadedSelect = screen.getByRole("combobox", { name: "切换中英文" }) as HTMLSelectElement;
  expect(reloadedSelect.value).toBe("ctrl_space");
  fireEvent.change(reloadedSelect, { target: { value: "none" } });
  saveSettingsNow();
  await screen.findByText("已保存");
  expect(save).toHaveBeenLastCalledWith(
    8,
    expect.objectContaining({
      keybindings: expect.objectContaining({
        switch_language_ctrl_space: false,
        switch_language_shift: false,
        switch_language_ctrl: false,
        switch_language_ctrl_alt_space: false,
      }),
    }),
  );
  reloaded.unmount();
  render(<SettingsPage initialPage="shortcuts" client={client} />);
  await settingsReady();
  expect((screen.getByRole("combobox", { name: "切换中英文" }) as HTMLSelectElement).value).toBe(
    "none",
  );
});

test.each(["macos", "windows"] as const)(
  "%s omits the Linux Ctrl+Space switch",
  async (platform) => {
    render(
      <SettingsPage
        initialPage="shortcuts"
        client={{
          load: async () => initial,
          save: vi.fn(),
          host: testHost({ platform, mode_switch_shortcuts: true }),
        }}
      />,
    );
    await settingsReady();
    expect(screen.queryByRole("switch", { name: "Ctrl+Space 切换中英文" })).toBeNull();
    if (platform === "windows") {
      expect(screen.getByText("Ctrl+Space（由 Windows 管理）")).toBeTruthy();
    }
  },
);

test("macOS shortcut page owns the full-width chord and the input page the mode HUD", async () => {
  const save = vi.fn().mockResolvedValue({ ...initial, revision: 8 });
  render(
    <SettingsPage
      client={{
        load: vi.fn().mockResolvedValue(initial),
        save,
        host: testHost({ platform: "macos", mode_switch_shortcuts: true }),
      }}
    />,
  );
  await settingsReady();
  fireEvent.click(screen.getByRole("button", { name: /^(快捷键|按键设置)$/ }));
  // The chords are named for the keys a Mac keyboard actually has.
  const languageSwitch = (await screen.findByRole("combobox", {
    name: "切换中英文",
  })) as HTMLSelectElement;
  expect(Array.from(languageSwitch.options).map((option) => option.text)).toEqual([
    "Shift",
    "单击 Control",
    "Control+Option+Space",
    "不使用",
  ]);
  // 中英文切换提示不在快捷键页重复出现。
  expect(screen.queryByRole("switch", { name: "切换中英文时显示提示" })).toBeNull();
  const fullWidth = screen.getByRole("switch", { name: "Option+Shift+H 切换全半角" });
  expect((fullWidth as HTMLInputElement).checked).toBe(true);
  fireEvent.click(fullWidth);
  saveSettingsNow();
  await screen.findByText("已保存");
  expect(save).toHaveBeenCalledWith(
    7,
    expect.objectContaining({
      keybindings: expect.objectContaining({ toggle_fullwidth_option_shift_h: false }),
    }),
  );
  // 它和其他平台一样在输入页「中英文」组。
  fireEvent.click(screen.getByRole("button", { name: /^(输入|输入设置)$/ }));
  selectSettingsTab("中英文");
  const hud = within(screen.getByRole("region", { name: "中英文" })).getByRole("switch", {
    name: "中英文切换提示",
  });
  expect((hud as HTMLInputElement).checked).toBe(true);
});

test("the feedback report leads with the release and the scheme", async () => {
  const copyText = vi.fn().mockResolvedValue(undefined);
  render(
    <SettingsPage
      client={{
        load: vi.fn().mockResolvedValue(initial),
        save: vi.fn(),
        copyText,
        host: testHost({ platform: "macos", os_version: "27.0" }),
      }}
    />,
  );
  await settingsReady();
  fireEvent.click(screen.getByRole("button", { name: /^(关于|关于水杉)$/ }));
  selectSettingsTab("帮助与反馈");
  fireEvent.click(await screen.findByRole("button", { name: "复制报告" }));
  await waitFor(() => expect(copyText).toHaveBeenCalledOnce());
  const report = copyText.mock.calls[0][0] as string;
  expect(report).toContain("macOS 27.0");
  expect(report).toContain("输入方案：全拼");
  // The user agent only names the web view; with a real release to report it is noise.
  expect(report).not.toContain("User-Agent");
});

test("a host that cannot name its release still reports something", async () => {
  const copyText = vi.fn().mockResolvedValue(undefined);
  render(
    <SettingsPage
      client={{
        load: vi.fn().mockResolvedValue(initial),
        save: vi.fn(),
        copyText,
        host: testHost({ platform: "linux" }),
      }}
    />,
  );
  await settingsReady();
  fireEvent.click(screen.getByRole("button", { name: /^(关于|关于水杉)$/ }));
  selectSettingsTab("帮助与反馈");
  fireEvent.click(await screen.findByRole("button", { name: "复制报告" }));
  await waitFor(() => expect(copyText).toHaveBeenCalledOnce());
  const report = copyText.mock.calls[0][0] as string;
  expect(report).toContain("平台：linux");
  expect(report).toContain("User-Agent");
});

test("the full-width chord row is macOS only", async () => {
  render(
    <SettingsPage
      client={{
        load: vi.fn().mockResolvedValue(initial),
        save: vi.fn(),
        host: testHost({ platform: "windows", mode_switch_shortcuts: true }),
      }}
    />,
  );
  await settingsReady();
  fireEvent.click(screen.getByRole("button", { name: /^(快捷键|按键设置)$/ }));
  expect(await screen.findByRole("option", { name: "单击 Ctrl" })).toBeDefined();
  expect(screen.queryByRole("switch", { name: "Option+Shift+H 切换全半角" })).toBeNull();
});

test("restore defaults applies the host's defaults and saves them", async () => {
  const save = vi.fn().mockResolvedValue({ ...initial, revision: 8 });
  // What the host hands back: settings at their defaults, the key it was told to keep still there.
  const restored = {
    ...initial.preferences,
    candidate_page_size: 9,
    voice_input: { ...initial.preferences.voice_input, asr_token: "kept-by-the-host" },
  };
  const loadDefaultPreferences = vi.fn().mockResolvedValue(restored);
  render(
    <SettingsPage
      client={{
        load: vi.fn().mockResolvedValue({
          ...initial,
          preferences: { ...initial.preferences, candidate_page_size: 5 },
        }),
        save,
        loadDefaultPreferences,
        host: testHost({ platform: "macos" }),
      }}
    />,
  );
  await settingsReady();
  fireEvent.click(screen.getByRole("button", { name: "恢复默认设置" }));
  await answerConfirm("confirm");
  // Restoring takes effect at once: the defaults become the draft, and the draft saves itself.
  await screen.findByText("所有设置已恢复默认。");
  expect(loadDefaultPreferences).toHaveBeenCalledOnce();
  await screen.findByText("已保存");
  expect(save).toHaveBeenCalledWith(7, expect.objectContaining({ candidate_page_size: 9 }));
  expect(save).toHaveBeenCalledWith(
    7,
    expect.objectContaining({
      voice_input: expect.objectContaining({ asr_token: "kept-by-the-host" }),
    }),
  );
});

test("restore defaults declined leaves the draft alone", async () => {
  const loadDefaultPreferences = vi.fn();
  render(
    <SettingsPage
      client={{
        load: vi.fn().mockResolvedValue(initial),
        save: vi.fn(),
        loadDefaultPreferences,
        host: testHost({ platform: "macos" }),
      }}
    />,
  );
  await settingsReady();
  fireEvent.click(screen.getByRole("button", { name: "恢复默认设置" }));
  await answerConfirm("cancel");
  expect(loadDefaultPreferences).not.toHaveBeenCalled();
});

test("restore defaults sits in the footer of preference pages only", async () => {
  render(
    <SettingsPage
      client={{
        load: vi.fn().mockResolvedValue(initial),
        save: vi.fn(),
        loadDefaultPreferences: vi.fn(),
        host: testHost({ platform: "macos" }),
      }}
    />,
  );
  await settingsReady();
  expect(screen.getByRole("button", { name: "恢复默认设置" })).toBeTruthy();
  fireEvent.click(screen.getByRole("button", { name: /^(关于|关于水杉)$/ }));
  expect(await screen.findByRole("group", { name: "关于" })).toBeTruthy();
  expect(screen.queryByRole("button", { name: "恢复默认设置" })).toBeNull();
  fireEvent.click(screen.getByRole("button", { name: /^(主题|主题外观)$/ }));
  expect(await screen.findByRole("button", { name: "恢复默认设置" })).toBeTruthy();
});

test("a host without the defaults command shows no restore button", async () => {
  render(
    <SettingsPage
      client={{
        load: vi.fn().mockResolvedValue(initial),
        save: vi.fn(),
        host: testHost({ platform: "windows" }),
      }}
    />,
  );
  await settingsReady();
  expect(screen.queryByRole("button", { name: "恢复默认设置" })).toBeNull();
});

// 「候选窗口」页也不再沿用参考窗口「外观」页的顺序：它从基础排到进阶（见下面的外观顺序测试），只有参考窗口也有的那些部分在这里固定下来。它的颜色和主题部分在「主题」页，那里现在是它们唯一的入口。
// 输入页不再沿用参考窗口的顺序，改按「基础 → 进阶」排（见下面的输入页顺序用例），规则和外观页那条相同：只钉列出的那些节，只钉它们的相对顺序。列表之外的设置（全角输入、整句联想、英文建议等）可以在所属组里自由移动，不用改列表。
// A section title is the element's own text plus a nested <small> description, so read only the
// direct text nodes: "中文标点" has to stay distinguishable from "中文标点后按空格转换".
// A row built from the platform primitives marks its name with `data-row-title` instead, and a group of them its own with `data-group-title`: the reference's 拼音方案调频 is a section of three settings, which is a group here.
const sectionTitles = (scope: HTMLElement) =>
  [...scope.querySelectorAll(".section-title, [data-row-title], [data-group-title]")].map((node) =>
    [...node.childNodes]
      .filter((child) => child.nodeType === 3)
      .map((child) => child.textContent ?? "")
      .join("")
      .replace(/\s+/g, " ")
      .trim(),
  );

/**
 * The reference window's settings sections, page by page, as verified against its partials in
 * `ui-html/webview2/settings/ime-settings/src/partials`.
 *
 * Four slices of this comparison were done by reading both trees, and each one cost time to
 * re-derive because a naive search under-reports both sides: the reference combines class names
 * (`class="section-title ai-heading"`) and this UI renders many titles from an expression rather
 * than literal text. This table is that work, written down so it is checked rather than repeated,
 * and so dropping or renaming one of these sections fails here instead of silently diverging.
 *
 * Where a name differs deliberately it is recorded with the reason, not silently omitted.
 */
const referenceSections: {
  page: string;
  button: string;
  // 子页从父页里进入；与别的组共用一页的组（输入页上的辅助码）按组名找它的 region。
  via?: string;
  group?: string;
  // 只在某个偏好下出现的小节，按这份偏好打开页面。
  preferences?: Partial<Snapshot["preferences"]>;
  titles: string[];
}[] = [
  {
    page: "appearance",
    button: "候选窗口",
    titles: [
      "候选项排列方式",
      "每页候选项数量",
      "跟随光标",
      // 来源的「字体」：这里是「候选字体」预设加「自定义…」，主字体框只在选了「自定义…」或字体不是预设时出现。
      "候选字体",
      "字号",
      "预编辑字号",
      "候选窗口预编辑",
      "行内预编辑",
    ],
  },
  {
    page: "input",
    button: "输入",
    titles: [
      "输入语言",
      "中文方案",
      "双拼方案",
      "五笔方案",
      "日语方案",
      "以词定字",
      // 参考窗口也把翻页放在输入页；这里放在「选词与翻页」组，和与它互斥的以词定字同屏。
      "翻页方式",
      "默认中英文",
      "中英文状态",
      "中文输出",
      "中英文之间加空格",
      "云候选",
      "中英混输",
      "拼音方案调频",
      // The reference's 实用功能 modes; the design keeps them with the other ways of typing.
      "快捷短语(K 模式)",
      "日期与时间快捷输入(T 模式)",
      "Unicode 便捷录入(U 模式)",
      "Emoji 快捷输入(E 模式)",
      "颜文字快捷输入(M 模式)",
      "超级简拼(J 模式)",
      "临时英文(Y 模式)",
      "临时日语(R 模式)",
      "拆字反查(C 模式)",
    ],
  },
  {
    // The reference's 输入 sections that shape what is written rather than how it is typed.
    page: "expression",
    button: "标点与翻译",
    titles: [
      "候选词翻译",
      // 参考窗口的「始终使用英文标点」开关（这里的 `chinese_punctuation`，极性相反）和「固定标点」选择描述的是同一个决定，锁定时宿主根本不看前者，所以这里合成一个「标点」选择，两个参考设置的每种有效组合都还能选到（见下面 referenceOptions 里的这一项）。
      "标点",
      "智能标点",
      "重复标点转中文",
      "成对标点自动补全",
    ],
  },
  {
    page: "input",
    button: "输入",
    group: "辅助码",
    titles: [
      "双拼辅助码",
      "双拼辅助码方案",
      "全拼辅助码",
      "全拼辅助码方案",
      // The display rows name their own scheme, as the reference does. Desktop says 候选窗口,
      // the touch hosts say 候选栏, which is the surface they actually have.
      "在候选窗口中显示双拼辅助码",
      "在候选窗口中显示全拼辅助码",
    ],
  },
  {
    page: "tools",
    button: "剪贴板",
    titles: ["剪贴板历史"],
  },
  {
    page: "floating-toolbar",
    button: "悬浮工具栏",
    // 参考窗口的「工具栏缩放」和「图标尺寸」相乘才是工具栏的大小，这里合成一个「工具栏大小」，选一档同时写两个值。
    titles: ["在桌面显示悬浮工具栏", "按钮", "工具栏大小"],
  },
  {
    page: "screen-keyboard",
    button: "屏幕键盘",
    titles: ["打开屏幕键盘"],
  },
  {
    page: "handwriting",
    button: "手写输入",
    titles: ["打开手写识别板"],
  },
  {
    page: "voice",
    button: "语音输入",
    // 出厂服务是本地模型，豆包的选项只在选了豆包时出现。
    preferences: { voice_input: { enabled: true, language: "zh-CN", asr_provider: "doubao" } },
    titles: [
      // 来源的「基础设置」与「启用语音输入」在这里合成一节。
      "语音输入",
      // 来源：ASR API。
      "识别服务",
      // 来源的「豆包识别选项」一节并进了「服务配置」子视图的「识别服务」组，收在豆包自己的设置后面的「更多选项」里；这里钉其中一行。
      "数字格式化",
      // 来源：文本润色 API。组名不带 provider 字样。
      "文本润色",
      "录音时静音其他声音",
      // 来源：语音输入快捷键。三个长按组合的键名按平台改写（Option/Command 对 Alt/Win），
      // 所以这里只钉小节本身，键名由各自平台的用例覆盖。
      "语音快捷键",
    ],
  },
  {
    page: "skin",
    button: "主题",
    titles: [
      // 来源把四套内置皮肤各自做成一节；这里是一个皮肤选择器，四套在同一个卡片列表里，
      // 所以只有「外部皮肤」是小节。皮肤本身四套都在（CandidateSkin.cpp 与皮肤页的名字）。
      // The reference's 外观 sections that pick colours rather than lay out the window; the design gathers them on 主题. 主题模式 is 颜色模式 here, beside the theme cards it would otherwise read as a second picker of.
      "颜色模式",
      "候选文字颜色",
      "设置界面主题",
      "候选窗口主题",
      "悬浮工具栏主题",
      "菜单主题",
      "表情面板主题",
      "手写识别板主题",
      "语音输入弹出条主题",
      "外部皮肤",
    ],
  },
  {
    page: "dictionary",
    button: "词库",
    titles: [
      // 来源分成「批量导入纯汉字词组」与「导出词库」两节；这里是一节带类别选择的词库管理，
      // 查询、新增、编辑、导入、导出都在其中，导入说明里写明支持纯汉字自动注音。
      "本地词库管理",
    ],
  },
  {
    page: "ai",
    button: "AI",
    titles: [
      // 来源：启用 AI 联想。这里的开关还管 iOS 键盘的 AI 回复与 Android 的选中文字润色，
      // 所以名字不按来源收窄到候选联想。
      "启用 AI 辅助",
      // 来源把这些放在「API 配置」一节里，这里各自成行。
      "服务提供商",
      "模型",
      "接口地址",
      "API Token",
    ],
  },
  {
    page: "shortcuts",
    button: "快捷键",
    titles: [
      // 来源：中英文切换。简繁切换在来源是并列的一节，这里是这一节里的一行，且键名按平台
      // 改写（Control 对 Ctrl），所以不在这里钉。
      "输入模式切换",
      // 来源的「候选操作」和「全局快捷键」两节都是只读的按键说明，这里合进一个收起的「按键速查」组；能改的数字键选词开关仍在「候选操作」组，只有提供它的宿主才有那一组。
      "按键速查",
      "打开屏幕键盘",
    ],
  },
  {
    // 参考窗口把日志放在「关于」；设计稿把它们移到「维护与诊断」。
    page: "developer",
    button: "维护与诊断",
    titles: [
      // 来源另有「TSF 端日志」，那是 Windows 的 TIP 进程，按平台门控。
      "Server 端日志",
    ],
  },
  {
    page: "help",
    button: "帮助",
    via: "关于",
    titles: ["快速上手", "基本功能"],
  },
];

// 桌面宿主（Windows 和 macOS 都是）把「屏幕键盘」和「手写输入」并成一页「屏幕键盘与手写」，两张表项都在那一页上找。
const mergedPages: Record<string, string> = {
  屏幕键盘: "键盘与手写",
  手写输入: "键盘与手写",
};

/** 菜单显示名称与内容分组各自有契约，不能拿菜单名查询页面内的 fieldset。 */
const referencePageGroups: Record<string, string> = {
  input: "输入",
  expression: "标点与翻译",
  tools: "剪贴板",
  "floating-toolbar": "悬浮工具栏",
  skin: "主题",
  dictionary: "词库",
  ai: "AI",
  shortcuts: "快捷键",
  developer: "维护与诊断",
};

/** 参考窗口有、而各界面一律跟随颜色模式的桌面宿主（`surface_themes_follow`：macOS、Windows、Linux）有意不给的主题行：这些界面只看颜色模式，主题页只留「候选窗口主题」。 */
const followedSurfaceThemeSections: Record<string, string> = {
  设置界面主题: "the settings window is drawn in the colour mode",
  悬浮工具栏主题: "the toolbar and the mode badge are drawn in the colour mode",
  菜单主题: "the menus are drawn in the colour mode",
  表情面板主题: "the emoji panel is drawn in the colour mode",
  手写识别板主题: "the handwriting panel is drawn in the colour mode",
  语音输入弹出条主题: "the voice overlay is drawn in the colour mode",
};

test.each(referenceSections)(
  "the $page page still carries the reference window's sections",
  async ({ page: pageId, button, via, group, preferences, titles }) => {
    render(
      <SettingsPage
        client={{
          load: vi.fn().mockResolvedValue({
            ...initial,
            preferences: { ...initial.preferences, ...preferences },
          }),
          save: vi.fn(),
          // The dictionary and skin pages render their sections only once the host offers them
          // anything to show; without these two the pages would be empty and the table would be
          // asserting nothing about them.
          dictionary: {
            list: vi.fn().mockResolvedValue({ entries: [], has_more: false }),
            edit: vi.fn(),
          },
          scanSkinCatalog: vi.fn().mockResolvedValue({ directory: "", packages: [], issues: [] }),
          // 桌面宿主都注入了这个动作（main.tsx），屏幕键盘页只在有它时才画「打开屏幕键盘」。
          openScreenKeyboard: vi.fn(),
          // The capabilities `host_surface.rs` gives the Windows host, since these are the
          // reference's own sections: several of them are behind a capability and a bare fixture
          // would assert they are missing when the host simply never declared it.
          host: testHost({
            platform: "windows",
            floating_toolbar: true,
            floating_toolbar_components: true,
            floating_toolbar_appearance: true,
            candidate_font_controls: true,
            candidate_follow_cursor: true,
            ime_mode_scope: true,
            // `for_platform(Windows)` declares both, and the shortcut page's sections are behind
            // them; without these the table would pass by asserting a page that rendered nothing.
            mode_switch_shortcuts: true,
            panel_shortcuts: true,
          }),
        }}
      />,
    );
    await settingsReady();
    if (via) {
      fireEvent.click(screen.getByRole("button", { name: via }));
      if (via === "关于") selectSettingsTab("帮助与反馈");
    }
    const pageName = mergedPages[button] ?? button;
    fireEvent.click(screen.getByRole("button", { name: pageName }));
    if (pageId === "input" && group === "辅助码") selectSettingsTab("进阶");
    const page = group
      ? await screen.findByRole("region", { name: group })
      : await screen.findByRole("group", { name: referencePageGroups[pageId] ?? pageName });
    const present = sectionTitles(page);
    const wanted = titles.filter((title) => !(title in followedSurfaceThemeSections));
    expect(wanted.filter((title) => !present.includes(title))).toEqual([]);
    for (const [title, reason] of Object.entries(followedSurfaceThemeSections)) {
      if (!titles.includes(title)) continue;
      expect(present.includes(title), `${title} is shown on Windows after all: ${reason}`).toBe(
        false,
      );
    }
  },
);

/**
 * The same sections, asked of the macOS host.
 *
 * The table above renders with Windows' capabilities because the sections are the reference
 * window's. That says nothing about the host this client is migrating them to: a section behind a
 * capability macOS does not declare, or behind a platform name, would be missing there and the
 * assertion above would still pass. This is the same table against `for_platform(Macos)`.
 *
 * A section macOS legitimately does not show is named here with the reason, and an entry that stops
 * being needed fails, so the list cannot outlive what it explains.
 */
/** What `host_surface.rs` answers for HostPlatform::Macos, field for field. */
const macosHostCapabilities = testHost({
  platform: "macos",
  restart_input_method: true,
  panel_windows: true,
  ime_mode_scope: true,
  typing_statistics: true,
  fuzzy_pinyin: true,
  system_fonts: true,
  window_chrome: true,
  floating_toolbar: true,
  floating_toolbar_appearance: true,
  floating_toolbar_components: true,
  // 只有这个宿主的工具栏画手写、语音和切换输入方案三个按钮，所以只在这里提供它们的开关。
  floating_toolbar_handwriting: true,
  floating_toolbar_voice: true,
  floating_toolbar_input_scheme: true,
  mode_switch_shortcuts: true,
  panel_shortcuts: true,
  number_row_selection: false,
  voice_capture_devices: true,
  candidate_font_controls: true,
  candidate_row_colors: true,
  candidate_selection_appearance: true,
  // 边框色和编号色在 macOS 固定跟随主题，宿主不读用户选的值。
  candidate_border_color: false,
  candidate_number_color: false,
  candidate_follow_cursor: true,
  input_mode_hud: true,
  voice_commit_mode: true,
  shuangpin_preedit: true,
  candidate_english_font: true,
  // macOS 把 Tab、PageUp/PageDown 两组翻页键和中英混输的触发字符数固定下来。
  tab_page_paging_switches: false,
  mixed_input_minimum_prefix: false,
  // 设置窗口、工具栏、菜单和各面板一律跟随颜色模式。
  surface_themes_follow: true,
});

const macosAbsentSections: Record<string, string> = {
  // The Windows font row carries this note; macOS applies the family without a restart, and its
  // font controls are the shared three (main, supplementary, English) rather than Windows' pair.
  保存后自动应用: "a Windows-only note on its own font row",
  // The handwriting panel needs the input method process's IMK session, and the settings window is
  // a different process. macOS shows a card saying to open it from the toolbar or the input menu
  // instead of a button that could not work from here.
  打开手写识别板: "the panel is opened from the input method, not from this window",
  // The reference answers a new user's questions as prose. macOS answers the same ones as term and
  // description rows (`macosHelpCards`), because the three that actually come up there - how to
  // switch to English, how to select a candidate, why the input source is missing from the menu -
  // want to be findable rather than read through.
  快速上手: "macOS answers the same questions as help cards",
  // macOS runs no Server process; the same switch is 输入法日志 there, named for the focus and
  // preference events it actually records.
  "Server 端日志": "macOS names this 输入法日志, having no Server process",
  基本功能: "macOS answers the same questions as help cards",
  // macOS 的这些界面一律跟随颜色模式（`surface_themes_follow`），主题页只留「候选窗口主题」。
  ...followedSurfaceThemeSections,
};

test.each(referenceSections)(
  "the $page page carries the reference window's sections on macOS too",
  async ({ page: pageId, button, via, group, preferences, titles }) => {
    render(
      <SettingsPage
        client={{
          load: vi.fn().mockResolvedValue({
            ...initial,
            preferences: { ...initial.preferences, ...preferences },
          }),
          save: vi.fn(),
          // What `host_surface.rs` gives HostPlatform::Macos, so a missing section is a difference
          // in the page rather than a capability the fixture forgot to declare.
          host: macosHostCapabilities,
          dictionary: {
            list: vi.fn().mockResolvedValue({ entries: [], has_more: false }),
            edit: vi.fn(),
          },
          scanSkinCatalog: vi.fn().mockResolvedValue({ directory: "", packages: [], issues: [] }),
          // main.tsx 在 macOS 上同样注入它，见上一张表。
          openScreenKeyboard: vi.fn(),
        }}
      />,
    );
    await settingsReady();
    if (via) {
      fireEvent.click(screen.getByRole("button", { name: via }));
      if (via === "关于") selectSettingsTab("帮助与反馈");
    }
    const pageName = mergedPages[button] ?? button;
    fireEvent.click(screen.getByRole("button", { name: pageName }));
    if (pageId === "input" && group === "辅助码") selectSettingsTab("进阶");
    const page = group
      ? await screen.findByRole("region", { name: group })
      : await screen.findByRole("group", { name: referencePageGroups[pageId] ?? pageName });
    const present = sectionTitles(page);
    const wanted = titles.filter((title) => !(title in macosAbsentSections));
    expect(wanted.filter((title) => !present.includes(title))).toEqual([]);
    for (const [title, reason] of Object.entries(macosAbsentSections)) {
      if (!titles.includes(title)) continue;
      expect(present.includes(title), `${title} is shown on macOS after all: ${reason}`).toBe(
        false,
      );
    }
  },
);

/**
 * The reference's 反馈 page, which the section table above cannot reach.
 *
 * Its three channels are cards rather than sections - the reference draws them that way and so does
 * this client - so `.section-title` finds none of them and the page would sit outside the table
 * unnoticed. The channels are the whole point of that page: an address that quietly disappears is a
 * user who cannot report anything.
 *
 * Asked of both hosts, because the page is behind no capability and a platform branch that hid it
 * on macOS would otherwise pass here.
 */
test.each([
  ["windows", testHost({ platform: "windows" })],
  ["macos", macosHostCapabilities as HostCapabilities],
])("the feedback page keeps the reference's channels on %s", async (_name, host) => {
  render(
    <SettingsPage client={{ load: vi.fn().mockResolvedValue(initial), save: vi.fn(), host }} />,
  );
  await settingsReady();
  // 桌面上「帮助与反馈」并进了「关于」。
  fireEvent.click(screen.getByRole("button", { name: /^(关于|关于水杉)$/ }));
  selectSettingsTab("帮助与反馈");
  const page = await screen.findByRole("group", { name: "关于" });
  for (const channel of ["GitHub Issues", "QQ 交流群", "Telegram 群组"]) {
    expect(within(page).getByText(channel)).toBeTruthy();
  }
  // The addresses themselves, not just the headings: a card with the wrong group number is worse
  // than no card.
  expect(within(page).getByText("群号：829919142")).toBeTruthy();
  expect(within(page).getByText("t.me/msimegroup")).toBeTruthy();
  // 报告组说明提交报告时要附上什么。
  expect(within(page).getByText(/提交问题时建议附上/)).toBeTruthy();
});

test("the feedback page opens with 帮助 and links the report to 诊断日志", async () => {
  render(
    <SettingsPage
      client={{
        load: vi.fn().mockResolvedValue(initial),
        save: vi.fn(),
        host: testHost({ platform: "windows" }),
      }}
    />,
  );
  await settingsReady();
  // 桌面上「帮助与反馈」并进了「关于」。
  fireEvent.click(screen.getByRole("button", { name: /^(关于|关于水杉)$/ }));
  selectSettingsTab("帮助与反馈");
  const page = await screen.findByRole("group", { name: "关于" });
  const help = within(page).getByRole("button", { name: "帮助" });
  const kind = within(page).getByRole("combobox", { name: "反馈类型" });
  expect(help.compareDocumentPosition(kind) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
  expect(within(page).queryByText("提交问题时建议附上")).toBeNull();
  fireEvent.click(within(page).getByRole("button", { name: "诊断日志" }));
  expect(await screen.findByRole("heading", { name: /^(维护与诊断|维护诊断)$/ })).toBeDefined();
});

test("on the desktop 帮助与反馈 lives in 关于: its route opens 关于 and 帮助 returns there", async () => {
  render(
    <SettingsPage
      initialPage="feedback"
      client={{
        load: vi.fn().mockResolvedValue(initial),
        save: vi.fn(),
        copyText: vi.fn(),
        host: testHost({ platform: "macos" }),
      }}
    />,
  );
  const page = await screen.findByRole("group", { name: "关于" });
  expect(screen.queryByRole("group", { name: "帮助与反馈" })).toBeNull();
  expect(within(page).getByRole("button", { name: "复制报告" })).toBeTruthy();
  expect(within(page).getByText("GitHub Issues")).toBeTruthy();
  const sidebar = screen.getByRole("navigation", { name: "设置分类" });
  expect(within(sidebar).queryByRole("button", { name: "帮助与反馈" })).toBeNull();
  fireEvent.click(within(page).getByRole("button", { name: "帮助" }));
  expect(await screen.findByRole("group", { name: "开始输入" })).toBeDefined();
  fireEvent.click(screen.getByRole("button", { name: "返回关于" }));
  expect(await screen.findByRole("group", { name: "关于" })).toBeTruthy();
});

test("桌面账号菜单与标题统一为账号与同步", async () => {
  const accountClient = {
    status: vi.fn().mockResolvedValue({ user: null }),
    providers: vi.fn().mockResolvedValue({ email: true, phone: false }),
    requestCode: vi.fn(),
    login: vi.fn(),
    profile: vi.fn(),
    namePresentation: presentAccountName,
    rename: vi.fn(),
    logout: vi.fn(),
    deleteAccount: vi.fn(),
    clearExpired: vi.fn(),
  };
  for (const [platform, title] of [
    ["macos", "账号与同步"],
    ["linux", "账号与同步"],
    ["windows", "账号与同步"],
  ] as const) {
    render(
      <SettingsPage
        client={{
          load: vi.fn().mockResolvedValue(initial),
          save: vi.fn(),
          account: accountClient,
          host: testHost({ platform }),
        }}
      />,
    );
    await settingsReady();
    const sidebar = screen.getByRole("navigation", { name: "设置分类" });
    fireEvent.click(within(sidebar).getByRole("button", { name: title }));
    expect(await screen.findByRole("heading", { name: title })).toBeTruthy();
    cleanup();
  }
});

test("the feedback page has no 诊断日志 link where 维护与诊断 has no logs", async () => {
  render(
    <SettingsPage
      initialPage="feedback"
      client={{
        load: vi.fn().mockResolvedValue(initial),
        save: vi.fn(),
        host: testHost({ platform: "android" }),
      }}
    />,
  );
  const page = await screen.findByRole("group", { name: "帮助与反馈" });
  expect(await within(page).findByRole("combobox", { name: "反馈类型" })).toBeDefined();
  expect(within(page).queryByRole("button", { name: "诊断日志" })).toBeNull();
});

/**
 * The option lists the reference window offers for a given control, value and label both.
 *
 * Section titles are pinned above; these are the choices inside them, which drifted separately --
 * 候选项排列方式 read 竖排/横排 where the reference names the axis, and 候选窗预编辑 read
 * 显示拼音/隐藏 for the same pinyin/empty pair that 行内预编辑 right above it already called
 * 拼音分词/不显示.
 */
const referenceOptions: {
  page: string;
  button: string;
  control: string;
  // A choice drawn as a segmented control is a radio group rather than a select.
  role?: "radiogroup";
  // 控件所在的组收起时，先打开的那个开关（如语音页的文本润色）。
  expand?: string;
  options: string[];
}[] = [
  {
    // 该页「布局」组里的一个分段控件，提供参考窗口的两个选项。
    page: "appearance",
    button: "候选窗口",
    control: "候选项排列方式",
    role: "radiogroup",
    options: ["横向", "纵向"],
  },
  {
    page: "appearance",
    button: "候选窗口",
    control: "行内预编辑",
    options: ["原始按键", "拼音分词", "不显示"],
  },
  {
    page: "appearance",
    button: "候选窗口",
    control: "候选窗口预编辑",
    options: ["拼音分词", "不显示"],
  },
  {
    page: "appearance",
    button: "候选窗口",
    control: "字号",
    options: Array.from({ length: 21 }, (_, index) => String(index + 12)),
  },
  {
    page: "appearance",
    button: "候选窗口",
    control: "预编辑字号",
    options: Array.from({ length: 21 }, (_, index) => String(index + 12)),
  },
  {
    // The reference's 主题模式 select, a segmented control named 颜色模式 on the design's 主题 page: next to a picker of themes, 主题模式 read as a second one. The choices are the reference's, in the design's order.
    page: "skin",
    button: "主题",
    control: "颜色模式",
    role: "radiogroup",
    options: ["跟随系统", "浅色", "深色"],
  },
  {
    page: "skin",
    button: "主题",
    control: "设置界面主题",
    options: ["跟随颜色模式", "深色", "浅色"],
  },
  {
    // This one once read a bare 跟随; every surface theme names what it follows, 跟随颜色模式.
    page: "skin",
    button: "主题",
    control: "候选窗口主题",
    options: ["跟随颜色模式", "深色", "浅色"],
  },
  {
    page: "input",
    button: "输入",
    control: "双拼方案",
    options: ["小鹤双拼", "自然码双拼", "首道双拼", "微软双拼", "智能 ABC 双拼"],
  },
  {
    page: "input",
    button: "输入",
    control: "触发字符数",
    options: ["1", "2", "3", "4", "5", "6", "7", "8"],
  },
  {
    page: "input",
    button: "输入",
    control: "调频方式",
    options: ["关闭", "一次置顶", "折半调频", "线性调频", "一次置前"],
  },
  {
    page: "input",
    button: "输入",
    control: "触发频次(第几次上屏触发)",
    options: ["1", "2", "3", "4", "5", "6"],
  },
  {
    page: "input",
    button: "输入",
    control: "线性调频步长",
    options: ["1", "2", "3", "4", "5", "6"],
  },
  {
    page: "input",
    button: "输入",
    control: "双拼辅助码方案",
    options: ["蓝天小雨点", "自然码", "首右2.0", "首右plus", "小鹤", "加加", "五笔 86"],
  },
  {
    page: "input",
    button: "输入",
    control: "全拼辅助码方案",
    options: ["蓝天小雨点", "自然码", "首右2.0", "首右plus", "小鹤", "加加", "五笔 86"],
  },
  {
    // 参考窗口的「工具栏缩放」（75–150%）和「图标尺寸」（16–28）合成这一个大小；175% 是 150% 缩放加 28 的图标，最大尺寸和参考窗口相同。
    page: "floating-toolbar",
    button: "悬浮工具栏",
    control: "工具栏大小",
    options: ["75%", "100%", "125%", "150%", "175%"],
  },
  {
    // The four built-in prompts, named as the reference names them in the same table the prompts
    // themselves were copied from. The three custom slots are this client's.
    page: "voice",
    button: "语音输入",
    control: "润色方案",
    // 语音页在润色关闭时只留开关，方案随润色一起展开。
    expand: "启用文本润色",
    options: ["精炼整理", "忠实校对", "中翻英", "口语整理", "自定义一", "自定义二", "自定义三"],
  },
  {
    // 参考窗口「固定标点」的三项加上「始终使用英文标点」开关合成的选择：跟随中英文状态时的起始标点拆成中文标点、英文标点两项，两种锁定各一项。
    page: "expression",
    button: "标点与翻译",
    control: "标点",
    options: ["中文标点", "英文标点", "始终中文标点（英文模式也用）", "始终英文标点"],
  },
  {
    page: "input",
    button: "输入",
    control: "默认中英文",
    options: ["中文", "英文"],
  },
  {
    page: "input",
    button: "输入",
    control: "中英文状态",
    options: ["按应用记忆", "全局统一"],
  },
];

const optionHosts: [string, HostCapabilities][] = [
  [
    "windows",
    testHost({
      platform: "windows",
      floating_toolbar: true,
      floating_toolbar_components: true,
      floating_toolbar_appearance: true,
      candidate_font_controls: true,
      candidate_follow_cursor: true,
      ime_mode_scope: true,
      mode_switch_shortcuts: true,
      panel_shortcuts: true,
      // Windows 和 macOS 一样固定 Tab、PageUp/PageDown 和中英混输的触发字符数。
      tab_page_paging_switches: false,
      mixed_input_minimum_prefix: false,
    }),
  ],
  // The same lists, asked of macOS. A choice that exists on one host and not the other is a
  // difference in the page, and this is the layer where one hid: the candidate page sizes were
  // 5/7/9 here and 3-9 in the reference until the host stopped rewriting them.
  ["macos", macosHostCapabilities],
];

/** 各宿主固定下来、不再给控件的选项。 */
const fixedOptions: Record<string, Record<string, string>> = {
  macos: { 触发字符数: "桌面宿主固定为 5（HostCapabilities.mixed_input_minimum_prefix）" },
  windows: { 触发字符数: "桌面宿主固定为 5（HostCapabilities.mixed_input_minimum_prefix）" },
};

test.each([
  ["macos", macosHostCapabilities],
  ["windows", testHost({ platform: "windows", mixed_input_minimum_prefix: false })],
  ["linux", testHost({ platform: "linux", mixed_input_minimum_prefix: false })],
] as const)("%s offers no 触发字符数, which it fixes at five", async (_platform, host) => {
  render(
    <SettingsPage
      initialPage="input"
      client={{
        load: vi.fn().mockResolvedValue(initial),
        save: vi.fn(),
        host,
      }}
    />,
  );
  await settingsReady();
  selectSettingsTab("候选与联想");
  expect(await screen.findByRole("switch", { name: /^中英混输/ })).toBeTruthy();
  expect(screen.queryByRole("combobox", { name: "触发字符数" })).toBeNull();
});

test.each(
  referenceOptions.flatMap((entry) =>
    optionHosts
      .map(([platform, host]) => ({ ...entry, platform, host }))
      // 跟随颜色模式的宿主（macOS、Windows）不给的那几行在上面的小节表里按 `macosAbsentSections` 和 `followedSurfaceThemeSections` 核对过不出现；各宿主固定下来的几项（`fixedOptions`）也不在页面上。
      .filter(
        ({ control, host, platform }) =>
          !(host.surface_themes_follow && control in macosAbsentSections) &&
          !(control in (fixedOptions[platform] ?? {})),
      ),
  ),
)(
  "$control offers the reference window's choices on $platform",
  async ({ page, button, control, role, expand, options, host }) => {
    render(
      <SettingsPage
        client={{
          load: vi.fn().mockResolvedValue(initial),
          save: vi.fn(),
          host,
          dictionary: {
            list: vi.fn().mockResolvedValue({ entries: [], has_more: false }),
            edit: vi.fn(),
          },
          scanSkinCatalog: vi.fn().mockResolvedValue({ directory: "", packages: [], issues: [] }),
        }}
      />,
    );
    await settingsReady();
    fireEvent.click(screen.getByRole("button", { name: button }));
    if (button === "候选窗口") {
      selectSettingsTab(
        control.includes("预编辑") ? "预编辑" : control === "字号" ? "字体与大小" : "布局",
      );
    }
    if (page === "input") {
      selectSettingsTab(
        ["默认中英文", "中英文状态"].includes(control)
          ? "中英文"
          : control === "触发字符数"
            ? "候选与联想"
            : control === "双拼方案"
              ? "方案"
              : "进阶",
      );
      // 双拼方案只在双拼下出现，线性调频步长只在线性调频下出现。
      if (control === "双拼方案")
        fireEvent.click(await screen.findByRole("radio", { name: "双拼" }));
      if (control === "线性调频步长")
        fireEvent.change(await screen.findByRole("combobox", { name: "调频方式" }), {
          target: { value: "linear" },
        });
    }
    // 润色收在语音页的「服务配置」子视图里。
    if (button === "语音输入" && control === "润色方案")
      fireEvent.click(await screen.findByRole("button", { name: "服务配置" }));
    if (expand) fireEvent.click(await screen.findByRole("switch", { name: expand }));
    if (role === "radiogroup") {
      const group = await screen.findByRole("radiogroup", { name: control });
      expect(
        within(group)
          .getAllByRole("radio")
          .map((radio) => radio.closest("label")?.textContent),
      ).toEqual(options);
      return;
    }
    const select = (await screen.findByRole("combobox", { name: control })) as HTMLSelectElement;
    expect([...select.options].map((option) => option.textContent)).toEqual(options);
  },
);

test.each(optionHosts)(
  "the input page goes from the basic groups to the advanced ones on %s",
  async (_platform, host) => {
    render(
      <SettingsPage
        client={{
          load: vi.fn().mockResolvedValue(initial),
          save: vi.fn(),
          host,
          fuzzyPinyin: true,
        }}
      />,
    );
    await settingsReady();
    fireEvent.click(screen.getByRole("button", { name: /^(输入|输入设置)$/ }));
    const input = await screen.findByRole("group", { name: "输入" });
    // 组的顺序：方案 → 中英文 → 选词与翻页 → 候选与联想 → 输出 → 快捷模式 → 模糊音 → 全拼纠错 → 辅助码 → 拼音方案调频。不再沿用参考窗口的顺序。
    const groups = [...input.querySelectorAll("[data-group-title]")].map(
      (node) => node.textContent ?? "",
    );
    expect(groups).toEqual([
      "方案",
      "中英文",
      "选词与翻页",
      "候选与联想",
      "输出",
      "快捷模式",
      "模糊音",
      "全拼纠错",
      "辅助码",
      "拼音方案调频",
    ]);
    const present = sectionTitles(input);
    const expected = [
      "输入语言",
      "中文方案",
      "双拼方案",
      // 双拼方案只在双拼下显示，五笔方案只在五笔下显示，日语只有一个方案、只在日语下显示，但都仍在页面里。
      "五笔方案",
      "日语方案",
      "默认中英文",
      "中英文状态",
      "以词定字",
      "翻页方式",
      "云候选",
      "中文输出",
      "中英文之间加空格",
      "拼音方案调频",
    ];
    const ordered = present.filter((text) => expected.includes(text));
    // 同名设置可能因宿主分支保留在树中，核对顺序前先合并相邻重复项。
    const collapsed = ordered.filter((title, index) => title !== ordered[index - 1]);
    expect(collapsed).toEqual(expected);
  },
);

test.each(optionHosts)("候选窗口在 %s 上按四个顶部标签分组", async (platform, host) => {
  render(
    <SettingsPage
      initialPage="appearance"
      client={{
        load: vi.fn().mockResolvedValue(initial),
        save: vi.fn(),
        host: { ...host, candidate_page_number: true, shuangpin_preedit: true },
      }}
    />,
  );
  await settingsReady();
  const appearance = screen.getByRole("group", { name: "候选窗口" });
  const present = sectionTitles(appearance);
  // 分区按布局、字体与大小、窗口样式、预编辑排列，主题和颜色仍在主题页。
  const expected = [
    "布局",
    "候选项排列方式",
    "每页候选项数量",
    "显示页码和翻页按钮",
    "跟随光标",
    "字体与大小",
    "候选字体",
    "字号",
    "窗口样式",
    "预编辑",
    "预编辑字号",
    "候选窗口预编辑",
    "行内预编辑",
  ];
  const ordered = present.filter((text) => expected.includes(text));
  expect(ordered).toEqual(expected);
  // 双拼预编辑在「输入 › 方案」的双拼详情里。
  expect(present).not.toContain("双拼预编辑");
  // 每项偏好只有一个入口：主题和颜色选择器不在这里重复。
  expect(within(appearance).queryByRole("combobox", { name: "主题" })).toBeNull();
  expect(appearance.querySelector('input[type="color"]')).toBeNull();
  expect(within(appearance).queryByRole("button", { name: "皮肤、颜色与明暗" })).toBeNull();
  expect(
    within(appearance)
      .getAllByRole("tab")
      .map((tab) => tab.textContent),
  ).toEqual(["布局", "字体与大小", "窗口样式", "预编辑"]);
});

test("the page number row needs a host that draws one", async () => {
  render(
    <SettingsPage
      initialPage="appearance"
      client={{
        load: vi.fn().mockResolvedValue(initial),
        save: vi.fn(),
        host: testHost({ platform: "windows", candidate_font_controls: true }),
      }}
    />,
  );
  await settingsReady();
  const appearance = screen.getByRole("group", { name: "候选窗口" });
  expect(within(appearance).queryByLabelText(/^显示页码/)).toBeNull();
});

test("the page number switch saves show_candidate_page_number", async () => {
  const save = vi.fn().mockImplementation(async (_revision, preferences) => ({
    ...initial,
    revision: 8,
    preferences,
  }));
  render(
    <SettingsPage
      initialPage="appearance"
      client={{
        load: vi.fn().mockResolvedValue(initial),
        save,
        host: testHost({ platform: "windows", candidate_page_number: true }),
      }}
    />,
  );
  await settingsReady();
  // Windows 候选窗首行的页码和 ‹ › 一起隐藏，行名同 macOS（#10709）。
  const toggle = screen.getByLabelText("显示页码和翻页按钮") as HTMLInputElement;
  expect(toggle.checked).toBe(true);
  fireEvent.click(toggle);
  saveSettingsNow();
  await screen.findByText("已保存");
  expect(save).toHaveBeenLastCalledWith(
    7,
    expect.objectContaining({ show_candidate_page_number: false }),
  );
});

// macOS 候选窗首行的「1 / 3」和 ‹ › 由同一个开关管，行名要说出翻页按钮也会一起藏起来（#7316）。
test("on macOS the page number switch names the page arrows and saves show_candidate_page_number", async () => {
  const save = vi.fn().mockImplementation(async (_revision, preferences) => ({
    ...initial,
    revision: 8,
    preferences,
  }));
  render(
    <SettingsPage
      initialPage="appearance"
      client={{
        load: vi.fn().mockResolvedValue(initial),
        save,
        host: testHost({ platform: "macos", candidate_page_number: true }),
      }}
    />,
  );
  await settingsReady();
  const appearance = screen.getByRole("group", { name: "候选窗口" });
  expect(within(appearance).queryByLabelText("显示页码")).toBeNull();
  const toggle = within(appearance).getByLabelText("显示页码和翻页按钮") as HTMLInputElement;
  expect(toggle.checked).toBe(true);
  expect(
    within(appearance).getByText(
      "关闭后候选窗不再显示「1 / 3」和 ‹ ›，仍可用键盘翻页；鼠标滚轮翻页默认关闭，需要时在「输入 › 选词与翻页」里打开。",
    ),
  ).toBeTruthy();
  fireEvent.click(toggle);
  saveSettingsNow();
  await screen.findByText("已保存");
  expect(save).toHaveBeenLastCalledWith(
    7,
    expect.objectContaining({ show_candidate_page_number: false }),
  );
});

// 没声明 app_logo 的宿主（如鸿蒙）照常画 logo，不提供这个开关；Linux 的 Fcitx5 主题现在按它画（host_surface.rs），这里显式关掉能力位。
test("the app logo row needs a host that hides the logo", async () => {
  render(
    <SettingsPage
      initialPage="appearance"
      client={{
        load: vi.fn().mockResolvedValue(initial),
        save: vi.fn(),
        host: testHost({ platform: "linux", candidate_font_controls: true, app_logo: false }),
      }}
    />,
  );
  await settingsReady();
  const appearance = screen.getByRole("group", { name: "候选窗口" });
  expect(within(appearance).queryByLabelText("显示水杉 logo")).toBeNull();
});

test("the app logo switch starts off and saves show_app_logo", async () => {
  const save = vi.fn().mockImplementation(async (_revision, preferences) => ({
    ...initial,
    revision: 8,
    preferences,
  }));
  render(
    <SettingsPage
      initialPage="appearance"
      client={{
        load: vi.fn().mockResolvedValue(initial),
        save,
        host: testHost({ platform: "macos" }),
      }}
    />,
  );
  await settingsReady();
  const toggle = screen.getByLabelText("显示水杉 logo") as HTMLInputElement;
  // 新装的文档里是关的，缺字段也按关显示。
  expect(toggle.checked).toBe(false);
  fireEvent.click(toggle);
  saveSettingsNow();
  await screen.findByText("已保存");
  expect(save).toHaveBeenLastCalledWith(7, expect.objectContaining({ show_app_logo: true }));
});

test("the expand candidates switch is macOS only, starts off and saves expand_candidates", async () => {
  for (const platform of ["windows", "linux"] as const) {
    const { unmount } = render(
      <SettingsPage
        initialPage="appearance"
        client={{
          load: vi.fn().mockResolvedValue(initial),
          save: vi.fn(),
          host: testHost({ platform }),
        }}
      />,
    );
    await settingsReady();
    // Windows 和 Linux 的候选窗还没有展开网格，不给一个宿主不理会的开关。
    expect(screen.queryByLabelText("展开候选")).toBeNull();
    unmount();
  }
  const save = vi.fn().mockImplementation(async (_revision, preferences) => ({
    ...initial,
    revision: 8,
    preferences,
  }));
  render(
    <SettingsPage
      initialPage="appearance"
      client={{
        load: vi.fn().mockResolvedValue(initial),
        save,
        host: testHost({ platform: "macos" }),
      }}
    />,
  );
  await settingsReady();
  const toggle = screen.getByLabelText("展开候选") as HTMLInputElement;
  // 默认关闭，缺字段也按关显示。
  expect(toggle.checked).toBe(false);
  expect(screen.queryByLabelText("显示展开键")).toBeNull();
  fireEvent.click(toggle);
  const expandButton = screen.getByLabelText("显示展开键") as HTMLInputElement;
  expect(expandButton.checked).toBe(true);
  fireEvent.click(expandButton);
  saveSettingsNow();
  await screen.findByText("已保存");
  expect(save).toHaveBeenLastCalledWith(
    7,
    expect.objectContaining({ expand_candidates: true, show_candidate_expand_button: false }),
  );
});

test("中英混输 sits on the input page's 候选与联想 group, not on 标点与翻译", async () => {
  render(
    <SettingsPage
      initialPage="input"
      client={{
        load: vi.fn().mockResolvedValue(initial),
        save: vi.fn(),
        host: testHost({ platform: "macos" }),
      }}
    />,
  );
  await settingsReady();
  selectSettingsTab("中英文");
  const mode = screen.getByRole("region", { name: "中英文" });
  expect(within(mode).queryByRole("button", { name: "中英混输" })).toBeNull();
  selectSettingsTab("候选与联想");
  const candidates = screen.getByRole("region", { name: "候选与联想" });
  expect(within(candidates).getByRole("switch", { name: /^中英混输/ })).toBeTruthy();
  fireEvent.click(screen.getByRole("button", { name: /^(标点与翻译|标点翻译)$/ }));
  const expression = screen.getByRole("group", { name: "标点与翻译" });
  expect(within(expression).queryByRole("switch", { name: /^中英混输/ })).toBeNull();
});

test("candidate rows stay folded while full-width input is shown directly in output", async () => {
  render(
    <SettingsPage
      initialPage="input"
      client={{
        load: vi.fn().mockResolvedValue(initial),
        save: vi.fn(),
        host: testHost({ platform: "macos" }),
      }}
    />,
  );
  await settingsReady();
  selectSettingsTab("候选与联想");
  const candidates = screen.getByRole("region", { name: "候选与联想" });
  const candidatesFold = candidates.querySelector("details") as HTMLDetailsElement;
  expect(candidatesFold.open).toBe(false);
  for (const name of [/^中英混输/, /^emoji 混输/, /^学习选词习惯/]) {
    expect(candidatesFold.contains(within(candidates).getByRole("switch", { name }))).toBe(false);
  }
  for (const name of [/^符号混输/, /^颜文字混输/, /^日文混输/, /^只出单字/, /^本地整句联想/]) {
    expect(candidatesFold.contains(within(candidates).getByRole("switch", { name }))).toBe(true);
  }
  selectSettingsTab("输出");
  const output = screen.getByRole("region", { name: "输出" });
  expect(output.querySelector("details")).toBeNull();
  expect(within(output).getByRole("switch", { name: /^全角输入/ })).toBeTruthy();
});

// Windows 和 macOS 一样：关掉的 Tab、PageUp/PageDown 在组字时被吃掉，不会还给应用，所以两组固定开启。
test.each(["macos", "windows"] as const)(
  "%s fixes Tab and PageUp/PageDown paging: no switches, and the reference still lists them",
  async (platform) => {
    const stored: Snapshot = {
      ...initial,
      preferences: {
        ...initial.preferences,
        navigation: {
          minus_equal: true,
          comma_period: true,
          brackets: false,
          tab: false,
          page_up_down: false,
          arrows: true,
        },
      },
    };
    render(
      <SettingsPage
        initialPage="input"
        client={{
          load: vi.fn().mockResolvedValue(stored),
          save: vi.fn(),
          host: testHost({ platform, tab_page_paging_switches: false }),
        }}
      />,
    );
    await settingsReady();
    selectSettingsTab("选词与翻页");
    expect(await screen.findByRole("checkbox", { name: "- / =" })).toBeTruthy();
    expect(screen.queryByRole("checkbox", { name: "Shift+Tab / Tab" })).toBeNull();
    expect(screen.queryByRole("checkbox", { name: "PageUp / PageDown" })).toBeNull();
    // 速查列出实际生效的翻页键，不看文档里存的关。
    fireEvent.click(screen.getByRole("button", { name: /^(快捷键|按键设置)$/ }));
    selectSettingsTab("按键速查");
    const reference = screen.getByRole("region", { name: "按键速查" });
    expect(within(reference).getByText("Shift+Tab / Tab")).toBeTruthy();
    expect(within(reference).getByText("Page Up / Page Down")).toBeTruthy();
  },
);

// Linux 的 fcitx5 对关掉的 Tab、PageUp/PageDown 结束组字并把键还给应用，开关有实际作用，照旧列出。
test("Linux keeps the Tab and PageUp/PageDown paging switches", async () => {
  render(
    <SettingsPage
      initialPage="input"
      client={{
        load: vi.fn().mockResolvedValue(initial),
        save: vi.fn(),
        host: testHost({ platform: "linux", tab_page_paging_switches: true }),
      }}
    />,
  );
  await settingsReady();
  selectSettingsTab("选词与翻页");
  expect(await screen.findByRole("checkbox", { name: "Shift+Tab / Tab" })).toBeTruthy();
  expect(screen.getByRole("checkbox", { name: "PageUp / PageDown" })).toBeTruthy();
});

test.each(["macos", "windows", "linux"] as const)(
  "the shuangpin profile menu shows only under shuangpin on %s",
  async (platform) => {
    render(
      <SettingsPage
        client={{
          load: vi.fn().mockResolvedValue(initial),
          save: vi.fn(),
          host: testHost({ platform }),
        }}
      />,
    );
    await settingsReady();
    fireEvent.click(screen.getByRole("button", { name: /^(输入|输入设置)$/ }));
    // 夹具是全拼，选了也不起作用，所以这一行藏起来而不是灰着显示。
    await screen.findByRole("radio", { name: "双拼" });
    expect(screen.queryByRole("combobox", { name: "双拼方案" })).toBeNull();
    fireEvent.click(screen.getByRole("radio", { name: "双拼" }));
    const menu = screen.getByRole("combobox", { name: "双拼方案" }) as HTMLSelectElement;
    expect(menu.disabled).toBe(false);
    fireEvent.click(screen.getByRole("radio", { name: "全拼" }));
    expect(screen.queryByRole("combobox", { name: "双拼方案" })).toBeNull();
  },
);

test("macOS 侧栏连续平铺所有可用页面", async () => {
  render(
    <SettingsPage
      client={{
        load: vi.fn().mockResolvedValue(initial),
        save: vi.fn(),
        host: testHost({ platform: "macos", floating_toolbar: true }),
      }}
    />,
  );
  await settingsReady();
  const sidebar = screen.getByRole("navigation", { name: "设置分类" });
  expect(
    within(sidebar)
      .getAllByRole("button")
      .map((item) => item.textContent ?? ""),
  ).toEqual([
    "输入",
    "词库",
    "快捷键",
    "标点与翻译",
    "语音输入",
    "键盘与手写",
    "主题",
    "候选窗口",
    "悬浮工具栏",
    "剪贴板",
    "AI",
    "维护与诊断",
    "关于",
  ]);
  expect(within(sidebar).queryAllByRole("region")).toHaveLength(0);
});

// 宿主提供哪个发布、哪个安装包由 Rust 决定（`crates/client-services/src/update_check.rs`）；这里覆盖的是关于页向宿主问什么、拿到答复后怎么做。
const releasesPage = "https://github.com/metasequoiaime/msime/releases";

function hostRelease(
  tag: string,
  fields: Partial<Extract<UpdateCheckResult, { update: unknown }>["update"]> = {},
): Extract<UpdateCheckResult, { update: unknown }>["update"] {
  const display = tag.replace(/^[a-z]+-v/, "");
  return {
    version: { display, parts: display.split(".").map(Number) },
    release_url: `${releasesPage}/tag/${tag}`,
    installer_name: null,
    installer_sha256: null,
    signed: null,
    ...fields,
  };
}

test("macOS 关于页优先启动完整应用更新，不提供手动下载", async () => {
  const checkForApplicationUpdate = vi.fn().mockResolvedValue(undefined);
  const checkUpdate = vi.fn();
  const openExternalUrl = vi.fn();
  render(
    <SettingsPage
      client={{
        load: vi.fn().mockResolvedValue(initial),
        save: vi.fn(),
        checkForApplicationUpdate,
        checkUpdate,
        openExternalUrl,
        host: testHost({ platform: "macos" }),
      }}
    />,
  );
  await settingsReady();
  fireEvent.click(screen.getByRole("button", { name: /^(关于|关于水杉)$/ }));
  fireEvent.click(await screen.findByRole("button", { name: "检查更新" }));
  await waitFor(() => expect(checkForApplicationUpdate).toHaveBeenCalledOnce());
  expect(checkUpdate).not.toHaveBeenCalled();
  expect(openExternalUrl).not.toHaveBeenCalled();
  expect(screen.queryByRole("button", { name: "前往下载" })).toBeNull();
});

test("原生应用更新启动失败后可重试，不能误报已是最新版本", async () => {
  const checkForApplicationUpdate = vi
    .fn()
    .mockRejectedValueOnce(new Error("synthetic failure"))
    .mockResolvedValue(undefined);
  render(
    <SettingsPage
      client={{
        load: vi.fn().mockResolvedValue(initial),
        save: vi.fn(),
        checkForApplicationUpdate,
        host: testHost({ platform: "macos" }),
      }}
    />,
  );
  await settingsReady();
  fireEvent.click(screen.getByRole("button", { name: /^(关于|关于水杉)$/ }));
  fireEvent.click(await screen.findByRole("button", { name: "检查更新" }));
  expect(await screen.findByText("无法打开自动更新，请稍后重试")).toBeDefined();
  expect(screen.queryByText("已是最新版本")).toBeNull();
  fireEvent.click(screen.getByRole("button", { name: "检查更新" }));
  await waitFor(() => expect(checkForApplicationUpdate).toHaveBeenCalledTimes(2));
  await waitFor(() => expect(screen.queryByText("无法打开自动更新，请稍后重试")).toBeNull());
});

test("about page offers no update check without a host to ask", async () => {
  render(<SettingsPage client={{ load: vi.fn().mockResolvedValue(initial), save: vi.fn() }} />);
  await settingsReady();
  fireEvent.click(screen.getByRole("button", { name: /^(关于|关于水杉)$/ }));
  expect(await screen.findByText("当前版本")).toBeDefined();
  expect(screen.queryByRole("button", { name: "检查更新" })).toBeNull();
});

test.each(["macos", "windows", "linux"] as const)(
  "%s 关于页发现更新后打开官网下载页",
  async (platform) => {
    const checkUpdate = vi.fn().mockResolvedValue({
      status: "available",
      update: hostRelease(`${platform}-v1.2.0`, { signed: true }),
    } satisfies UpdateCheckResult);
    const openExternalUrl = vi.fn().mockResolvedValue(undefined);
    render(
      <SettingsPage
        client={{
          load: vi.fn().mockResolvedValue(initial),
          save: vi.fn(),
          openExternalUrl,
          checkUpdate,
          host: testHost({ platform }),
        }}
      />,
    );
    await settingsReady();
    fireEvent.click(screen.getByRole("button", { name: /^(关于|关于水杉)$/ }));
    fireEvent.click(await screen.findByRole("button", { name: "检查更新" }));
    expect(await screen.findByText("发现新版本 v1.2.0")).toBeDefined();
    expect(checkUpdate).toHaveBeenCalledWith(
      expect.objectContaining({ platform, currentVersion: expect.any(String) }),
    );
    fireEvent.click(screen.getByRole("button", { name: "前往下载" }));
    await waitFor(() =>
      expect(openExternalUrl).toHaveBeenCalledWith("https://msime.app/download/"),
    );
  },
);

test("a platform without a published release is a normal result", async () => {
  render(
    <SettingsPage
      client={{
        load: vi.fn().mockResolvedValue(initial),
        save: vi.fn(),
        checkUpdate: vi.fn().mockResolvedValue({ status: "none" } satisfies UpdateCheckResult),
        host: testHost({ platform: "linux" }),
      }}
    />,
  );
  await settingsReady();
  fireEvent.click(screen.getByRole("button", { name: /^(关于|关于水杉)$/ }));
  fireEvent.click(await screen.findByRole("button", { name: "检查更新" }));
  expect(await screen.findByText("暂无可用发行版")).toBeDefined();
  expect(screen.queryByRole("button", { name: "前往下载" })).toBeNull();
});

test("a Linux release without a chosen package points at SHA256SUMS instead of inventing a digest", async () => {
  render(
    <SettingsPage
      client={{
        load: vi.fn().mockResolvedValue(initial),
        save: vi.fn(),
        checkUpdate: vi.fn().mockResolvedValue({
          status: "available",
          update: hostRelease("linux-v1.2.0", { signed: false }),
        } satisfies UpdateCheckResult),
        host: testHost({ platform: "linux" }),
      }}
    />,
  );
  fireEvent.click(screen.getByRole("button", { name: /^(关于|关于水杉)$/ }));
  fireEvent.click(await screen.findByRole("button", { name: "检查更新" }));
  expect(await screen.findByText("发现新版本 v1.2.0")).toBeDefined();
  expect(screen.queryByText(/下载后请核对 SHA256/)).toBeNull();
  expect(
    screen.getByText(/该软件包未签名。.*sha256sum -c SHA256SUMS --ignore-missing/),
  ).toBeDefined();
});

test.each(["立即返回", "延后返回"])(
  "关于页首次可点击时的更新检查保留结果（%s）",
  async (completion) => {
    const load = deferred<Snapshot>();
    const response = deferred<UpdateCheckResult>();
    const update: UpdateCheckResult = {
      status: "available",
      update: hostRelease("linux-v1.2.0"),
    };
    const checkUpdate = vi.fn(() =>
      completion === "立即返回" ? Promise.resolve(update) : response.promise,
    );
    render(
      <SettingsPage
        client={{
          load: () => load.promise,
          save: vi.fn(),
          checkUpdate,
          host: testHost({ platform: "linux", arch: "x86_64" }),
        }}
      />,
    );
    fireEvent.click(screen.getByRole("button", { name: /^(关于|关于水杉)$/ }));
    let disabledAtClick: boolean | undefined;
    // 在 DOM 提交后的第一个可点击时刻操作，不让测试框架先冲刷 passive effects。
    const observer = new MutationObserver(() => {
      const button = screen.queryByRole<HTMLButtonElement>("button", { name: "检查更新" });
      if (!button) return;
      observer.disconnect();
      disabledAtClick = button.matches(":disabled");
      act(() => button.click());
    });
    observer.observe(document.body, { childList: true, subtree: true });
    try {
      load.resolve(initial);
      await waitFor(() => expect(checkUpdate).toHaveBeenCalledOnce());
      expect(disabledAtClick).toBe(false);
      if (completion === "延后返回") {
        expect(await screen.findByRole("button", { name: "正在检查…" })).toBeDefined();
        await act(async () => response.resolve(update));
      }
      expect(await screen.findByText("发现新版本 v1.2.0")).toBeDefined();
    } finally {
      observer.disconnect();
    }
  },
);

test("Linux update notice shows the .deb digest and the sha256sum command", async () => {
  const digest = "0123456789abcdef".repeat(4);
  render(
    <SettingsPage
      client={{
        load: vi.fn().mockResolvedValue(initial),
        save: vi.fn(),
        checkUpdate: vi.fn().mockResolvedValue({
          status: "available",
          update: hostRelease("linux-v1.2.0", {
            installer_name: "msime-linux_1.2.0_amd64.deb",
            installer_sha256: digest,
            signed: false,
          }),
        } satisfies UpdateCheckResult),
        host: testHost({ platform: "linux", arch: "x86_64" }),
      }}
    />,
  );
  fireEvent.click(screen.getByRole("button", { name: /^(关于|关于水杉)$/ }));
  fireEvent.click(await screen.findByRole("button", { name: "检查更新" }));
  expect(await screen.findByText("发现新版本 v1.2.0")).toBeDefined();
  expect(screen.getByText("该软件包未签名，请务必核对下面的校验值。")).toBeDefined();
  expect(screen.getByText(digest)).toBeDefined();
  expect(screen.getByText("sha256sum msime-linux_1.2.0_amd64.deb")).toBeDefined();
  expect(screen.queryByText(/Get-FileHash/)).toBeNull();
});

test("Windows update notice shows the installer digest and the unsigned warning", async () => {
  const checkUpdate = vi.fn().mockResolvedValue({
    status: "available",
    update: hostRelease("windows-v1.2.0", {
      installer_name: "MetasequoiaIME-Full_Setup_v1.2.0.exe",
      installer_sha256: "b".repeat(64),
      signed: false,
    }),
  } satisfies UpdateCheckResult);
  const openExternalUrl = vi.fn().mockResolvedValue(undefined);
  render(
    <SettingsPage
      client={{
        load: vi.fn().mockResolvedValue(initial),
        save: vi.fn(),
        openExternalUrl,
        checkUpdate,
        host: testHost({ platform: "windows" }),
      }}
    />,
  );
  fireEvent.click(screen.getByRole("button", { name: /^(关于|关于水杉)$/ }));
  fireEvent.click(await screen.findByRole("button", { name: "检查更新" }));
  expect(await screen.findByText("发现新版本 v1.2.0")).toBeDefined();
  // 与正式发布的设置页一样，安装包摘要和未签名警告会显示在提示里。
  expect(screen.getByText(/SmartScreen 会拦截，且 uiAccess 失效/)).toBeDefined();
  expect(screen.getByText("b".repeat(64))).toBeDefined();
  expect(
    screen.getByText("Get-FileHash .\\MetasequoiaIME-Full_Setup_v1.2.0.exe -Algorithm SHA256"),
  ).toBeDefined();
  fireEvent.click(screen.getByRole("button", { name: "前往下载" }));
  await waitFor(() => expect(openExternalUrl).toHaveBeenCalledWith("https://msime.app/download/"));
});

test("a check the host could not complete says so", async () => {
  render(
    <SettingsPage
      client={{
        load: vi.fn().mockResolvedValue(initial),
        save: vi.fn(),
        checkUpdate: vi.fn().mockRejectedValue({ code: "update_check_unavailable" }),
        host: testHost({ platform: "windows" }),
      }}
    />,
  );
  fireEvent.click(screen.getByRole("button", { name: /^(关于|关于水杉)$/ }));
  fireEvent.click(await screen.findByRole("button", { name: "检查更新" }));
  expect(await screen.findByText("检查失败，请稍后重试")).toBeDefined();
});

test("about page sends the packaged app version and reports the newest release as current", async () => {
  const checkUpdate = vi.fn().mockResolvedValue({
    status: "current",
    update: hostRelease("linux-v1.2.0"),
  } satisfies UpdateCheckResult);
  render(
    <SettingsPage
      client={{
        load: vi.fn().mockResolvedValue(initial),
        save: vi.fn(),
        readAppVersion: vi.fn().mockResolvedValue("v1.2.0"),
        checkUpdate,
        host: testHost({ platform: "linux" }),
      }}
    />,
  );
  fireEvent.click(screen.getByRole("button", { name: /^(关于|关于水杉)$/ }));
  // 「系统信息」也列出应用版本，这里只看「当前版本」那一行。
  const currentVersion = (await screen.findByText("当前版本")).parentElement as HTMLElement;
  expect(await within(currentVersion).findByText("v1.2.0")).toBeDefined();
  fireEvent.click(screen.getByRole("button", { name: "检查更新" }));
  expect(await screen.findByText("已是最新版本")).toBeDefined();
  expect(checkUpdate).toHaveBeenCalledWith(
    expect.objectContaining({ platform: "linux", currentVersion: "1.2.0" }),
  );
  expect(screen.queryByRole("button", { name: "前往下载" })).toBeNull();
});

test("about page writes the release date after the version and still checks updates by the bare version", async () => {
  const checkUpdate = vi.fn().mockResolvedValue({
    status: "current",
    update: hostRelease("linux-v1.2.0"),
  } satisfies UpdateCheckResult);
  render(
    <SettingsPage
      client={{
        load: vi.fn().mockResolvedValue(initial),
        save: vi.fn(),
        readAppVersion: vi.fn().mockResolvedValue("1.2.0"),
        readAppReleaseDate: vi.fn().mockResolvedValue("2026-10-19\n"),
        checkUpdate,
        host: testHost({ platform: "linux" }),
      }}
    />,
  );
  fireEvent.click(screen.getByRole("button", { name: /^(关于|关于水杉)$/ }));
  const currentVersion = (await screen.findByText("当前版本")).parentElement as HTMLElement;
  expect(await within(currentVersion).findByText("v1.2.0（2026-10-19 发布）")).toBeDefined();
  fireEvent.click(screen.getByRole("button", { name: "检查更新" }));
  expect(await screen.findByText("已是最新版本")).toBeDefined();
  expect(checkUpdate).toHaveBeenCalledWith(
    expect.objectContaining({ platform: "linux", currentVersion: "1.2.0" }),
  );
});

test.each([
  ["an empty answer", () => Promise.resolve("")],
  ["a date that is not YYYY-MM-DD", () => Promise.resolve("2026-13-01")],
  ["a failed read", () => Promise.reject(new Error("synthetic"))],
])("about page shows only the version after %s", async (_name, answer) => {
  const readAppReleaseDate = vi.fn(answer);
  render(
    <SettingsPage
      client={{
        load: vi.fn().mockResolvedValue(initial),
        save: vi.fn(),
        readAppVersion: vi.fn().mockResolvedValue("1.2.0"),
        readAppReleaseDate,
        host: testHost({ platform: "linux" }),
      }}
    />,
  );
  fireEvent.click(screen.getByRole("button", { name: /^(关于|关于水杉)$/ }));
  const currentVersion = (await screen.findByText("当前版本")).parentElement as HTMLElement;
  expect(await within(currentVersion).findByText("v1.2.0")).toBeDefined();
  await waitFor(() => expect(readAppReleaseDate).toHaveBeenCalled());
  expect(within(currentVersion).queryByText(/发布/)).toBeNull();
});

test("installer trust uses sha256sum on Linux and keeps Get-FileHash on Windows", () => {
  const digest = "c".repeat(64);
  const version = { display: "1.2.0", parts: [1, 2, 0] };
  const releaseUrl = "https://github.com/metasequoiaime/msime/releases/tag/linux-v1.2.0";
  expect(
    describeInstallerTrust(
      {
        version,
        releaseUrl,
        installerName: "msime-linux_1.2.0_amd64.deb",
        installerSha256: digest,
        signed: false,
        channel: "stable",
        buildRun: null,
      },
      "linux",
    ),
  ).toEqual({
    warning: "该软件包未签名，请务必核对下面的校验值。",
    verify: { command: "sha256sum msime-linux_1.2.0_amd64.deb", sha256: digest },
  });
  expect(
    describeInstallerTrust(
      {
        version,
        releaseUrl,
        installerName: null,
        installerSha256: null,
        signed: false,
        channel: "stable",
        buildRun: null,
      },
      "linux",
    ).verify,
  ).toBeNull();
  const windows = {
    version,
    releaseUrl: "https://github.com/metasequoiaime/msime/releases",
    installerName: "MetasequoiaIME-Full_Setup_v1.2.0.exe",
    installerSha256: digest,
    signed: false,
    channel: "stable" as const,
    buildRun: null,
  };
  const expected = {
    warning:
      "该版本未经代码签名，SmartScreen 会拦截，且 uiAccess 失效（候选窗口无法浮在以管理员身份运行的程序之上）。请务必核对下面的校验值。",
    verify: {
      command: "Get-FileHash .\\MetasequoiaIME-Full_Setup_v1.2.0.exe -Algorithm SHA256",
      sha256: digest,
    },
  };
  expect(describeInstallerTrust(windows, "windows")).toEqual(expected);
  expect(describeInstallerTrust(windows, null)).toEqual(expected);
  // Without a digest the unsigned warning points at the .sha256 file the release carries.
  expect(describeInstallerTrust({ ...windows, installerSha256: null }, "windows")).toEqual({
    warning:
      "该版本未经代码签名，SmartScreen 会拦截，且 uiAccess 失效（候选窗口无法浮在以管理员身份运行的程序之上）。请从发行页一并下载 MetasequoiaIME-Full_Setup_v1.2.0.exe.sha256，用 Get-FileHash .\\MetasequoiaIME-Full_Setup_v1.2.0.exe -Algorithm SHA256 核对。",
    verify: null,
  });
});

test("screen keyboard and handwriting pages expose the native panel actions", async () => {
  const openScreenKeyboard = vi.fn().mockResolvedValue(undefined);
  const openHandwriting = vi.fn().mockResolvedValue(undefined);
  const client: SettingsClient = {
    load: vi.fn().mockResolvedValue(initial),
    save: vi.fn(),
    openScreenKeyboard,
    openHandwriting,
  };
  render(<SettingsPage client={client} />);
  await settingsReady();

  fireEvent.click(screen.getByRole("button", { name: "屏幕键盘" }));
  expect(await screen.findByText("打开屏幕键盘")).toBeDefined();
  expect(screen.getByLabelText("屏幕键盘预览")).toBeDefined();
  fireEvent.click(screen.getByRole("button", { name: "打开" }));
  await waitFor(() => expect(openScreenKeyboard).toHaveBeenCalledTimes(1));

  fireEvent.click(screen.getByRole("button", { name: "手写输入" }));
  expect(await screen.findByText("打开手写识别板")).toBeDefined();
  expect(screen.getByLabelText("手写识别板预览")).toBeDefined();
  fireEvent.click(screen.getByRole("button", { name: "打开" }));
  await waitFor(() => expect(openHandwriting).toHaveBeenCalledTimes(1));
});

test("macOS opens handwriting for copying while input-session panels use the native process", async () => {
  const cloudDictionaryRequest = vi.fn().mockResolvedValue({
    entries: [],
    has_more: false,
    offset: 0,
  });
  const client: SettingsClient = {
    load: vi.fn().mockResolvedValue(initial),
    save: vi.fn(),
    openHandwriting: vi.fn(),
    openCloudClipboard: vi.fn(),
    openCloudDictionary: vi.fn(),
    cloudDictionary: {
      close: vi.fn(),
      request: cloudDictionaryRequest,
    },
    host: testHost({ platform: "macos" }),
  };
  render(<SettingsPage client={client} />);
  await settingsReady();

  // 手写在 macOS 上并进「屏幕键盘与手写」页。
  expect(screen.queryByRole("button", { name: "手写输入" })).toBeNull();
  fireEvent.click(screen.getByRole("button", { name: "键盘与手写" }));
  fireEvent.click(screen.getByRole("tab", { name: "手写" }));
  expect(await screen.findByText("macOS 手写识别板")).toBeDefined();
  expect(screen.getByText(/从这里打开可识别并复制文字/)).toBeDefined();
  expect(screen.getByText(/从输入法悬浮工具栏或菜单打开手写板/)).toBeDefined();
  fireEvent.click(screen.getByRole("button", { name: "打开" }));
  await waitFor(() => expect(client.openHandwriting).toHaveBeenCalledTimes(1));

  fireEvent.click(screen.getByRole("button", { name: /^(剪贴板|剪贴管理)$/ }));
  // 「云剪贴板」组在 macOS 上没有控件，整组撤掉；去哪里打开的那句说明挪进一直显示的「剪贴板」组。
  const note = await screen.findByText(/请从输入法菜单中的「云剪贴板…」打开/);
  const tools = screen.getByRole("group", { name: "剪贴板" });
  expect(within(tools).getByRole("region", { name: "剪贴板" }).contains(note)).toBe(true);
  expect(within(tools).queryByRole("region", { name: "云剪贴板" })).toBeNull();
  expect(screen.queryByRole("button", { name: "打开云剪贴板" })).toBeNull();
  expect(client.openCloudClipboard).not.toHaveBeenCalled();

  fireEvent.click(screen.getByRole("button", { name: /^(词库|词库管理)$/ }));
  const dictionaryTabs = await screen.findByRole("tablist", { name: "词库设置分类" });
  expect(within(dictionaryTabs).getByRole("tab", { name: "云端词库" })).toBeDefined();
  fireEvent.click(within(dictionaryTabs).getByRole("tab", { name: "云端词库" }));
  expect(await screen.findByRole("main", { name: "云词库" })).toBeDefined();
  await waitFor(() =>
    expect(cloudDictionaryRequest).toHaveBeenCalledWith({
      operation: "list",
      kind: "pinyin",
      offset: 0,
      search: "",
    }),
  );
  expect(client.openCloudDictionary).not.toHaveBeenCalled();
});

test("the 剪贴板 page sends a history entry through the host's cloud clipboard, macOS included", async () => {
  const snapshot = { ...initial, preferences: { ...initial.preferences, clipboard_history: true } };
  const cloudClipboardRequest = vi
    .fn()
    .mockResolvedValueOnce({ enabled: true, items: [] })
    .mockResolvedValueOnce({ items: [] });
  const client: SettingsClient = {
    load: vi.fn().mockResolvedValue(snapshot),
    save: vi.fn(),
    host: testHost({ platform: "macos" }),
    clipboard: {
      clear: vi.fn(),
      list: vi
        .fn()
        .mockResolvedValue([
          { text: "synthetic cloud", timestampMs: 1_700_000_000_000, pinned: false },
        ]),
    },
    cloudClipboardRequest,
  };
  render(<SettingsPage client={client} />);
  await settingsReady();
  expect(cloudClipboardRequest).not.toHaveBeenCalled();

  fireEvent.click(screen.getByRole("button", { name: /^(剪贴板|剪贴管理)$/ }));
  fireEvent.click(screen.getByRole("tab", { name: "历史记录" }));
  expect(await screen.findByText("synthetic cloud")).toBeDefined();
  const send = screen.getByRole("button", { name: "发到云剪贴板" });
  await waitFor(() => expect(send.hasAttribute("disabled")).toBe(false));
  fireEvent.click(send);

  await waitFor(() =>
    expect(cloudClipboardRequest).toHaveBeenLastCalledWith({
      operation: "add",
      text: "synthetic cloud",
    }),
  );
  expect(await screen.findByText("已发到云剪贴板")).toBeDefined();
});

test("native panel views support close, modifier, drawing and undo interactions", async () => {
  const close = vi.fn().mockResolvedValue(undefined);
  const keyboard = render(<KeyboardPanel client={{ close }} />);
  const shifts = screen.getAllByRole("button", { name: "Shift" });
  fireEvent.click(shifts[0]);
  expect(shifts[0].getAttribute("aria-pressed")).toBe("true");
  fireEvent.click(screen.getByRole("button", { name: "A" }));
  expect(screen.getByRole("status").textContent).toContain("Shift+A");
  fireEvent.click(screen.getByRole("button", { name: "关闭" }));
  await waitFor(() => expect(close).toHaveBeenCalledTimes(1));
  keyboard.unmount();

  const panel = render(<HandwritingPanel client={{ close }} />);
  const canvas = screen.getByLabelText("手写画布");
  fireEvent.pointerDown(canvas, { isPrimary: true, clientX: 20, clientY: 20, pointerId: 1 });
  fireEvent.pointerMove(canvas, { clientX: 80, clientY: 80, pointerId: 1 });
  fireEvent.pointerUp(canvas, { clientX: 100, clientY: 100, pointerId: 1 });
  expect(screen.getByRole("status").textContent).toContain("识别结果");
  fireEvent.click(screen.getByRole("button", { name: /撤销/ }));
  expect(screen.getByText("请在左侧书写，松开鼠标后自动识别")).toBeDefined();
  panel.unmount();
});

test("emoji panel searches, copies items, tracks recent use and reads clipboard history", async () => {
  const close = vi.fn().mockResolvedValue(undefined);
  const copyText = vi.fn().mockResolvedValue(undefined);
  const list = vi.fn().mockResolvedValue(["fixture clipboard entry"]);
  const panel = render(<EmojiPanel client={{ close, copyText, clipboard: { list } }} />);

  expect(screen.getByRole("heading", { name: "Emoji" })).toBeDefined();
  fireEvent.click(screen.getByRole("button", { name: "😀" }));
  fireEvent.click(screen.getByRole("button", { name: "😂" }));
  await waitFor(() => expect(copyText).toHaveBeenCalledWith("😂"));
  expect(document.querySelector("[data-panel-toast]")?.textContent).toBe("已复制  😂");

  fireEvent.change(screen.getByRole("textbox", { name: "搜索" }), { target: { value: "laugh" } });
  expect(screen.getByRole("button", { name: "😂" })).toBeDefined();
  fireEvent.click(screen.getByRole("button", { name: /^(剪贴板|剪贴管理)$/ }));
  expect(await screen.findByText("fixture clipboard entry")).toBeDefined();
  fireEvent.click(screen.getByRole("button", { name: "fixture clipboard entry" }));
  await waitFor(() => expect(copyText).toHaveBeenLastCalledWith("fixture clipboard entry"));
  expect(list).toHaveBeenCalled();
  fireEvent.click(screen.getByRole("button", { name: "关闭" }));
  await waitFor(() => expect(close).toHaveBeenCalledTimes(1));
  panel.unmount();
});

test("voice panel requests recognition and submits the bounded result", async () => {
  const close = vi.fn().mockResolvedValue(undefined);
  const recognizeVoice = vi.fn().mockResolvedValue({ text: "你好" });
  const sendText = vi.fn().mockResolvedValue(undefined);
  render(<VoicePanel client={{ close, recognizeVoice, sendText }} />);
  fireEvent.click(screen.getByRole("button", { name: "开始录音" }));
  await waitFor(() => expect(recognizeVoice).toHaveBeenCalledWith("zh-CN"));
  expect((screen.getByRole("textbox", { name: "识别结果" }) as HTMLTextAreaElement).value).toBe(
    "你好",
  );
  fireEvent.click(screen.getByRole("button", { name: "提交到当前窗口" }));
  await waitFor(() => expect(sendText).toHaveBeenCalledWith("你好"));
  fireEvent.click(screen.getByRole("button", { name: "关闭" }));
  await waitFor(() => expect(close).toHaveBeenCalledTimes(1));
});

test("cloud clipboard panel lists, uploads, deletes and submits entries", async () => {
  const close = vi.fn().mockResolvedValue(undefined);
  const sendText = vi.fn().mockResolvedValue(undefined);
  const request = vi.fn().mockImplementation(async (action: { operation: string }) => {
    if (action.operation === "list")
      return { items: [{ id: "entry-1", text: "云端内容" }], enabled: true };
    if (action.operation === "set_enabled") return { enabled: true };
    return { items: [{ id: "entry-1", text: "云端内容" }], enabled: true };
  });
  const panel = render(<CloudClipboardPanel client={{ close, sendText, request }} />);
  expect(await screen.findByText("云端内容")).toBeDefined();
  fireEvent.click(screen.getByRole("button", { name: "云端内容" }));
  await waitFor(() => expect(sendText).toHaveBeenCalledWith("云端内容"));
  fireEvent.change(screen.getByRole("textbox", { name: "待上传文本" }), {
    target: { value: "新的云端内容" },
  });
  fireEvent.click(screen.getByRole("button", { name: "上传明确选择的文本" }));
  await waitFor(() =>
    expect(request).toHaveBeenCalledWith({ operation: "add", text: "新的云端内容" }),
  );
  fireEvent.click(screen.getByRole("button", { name: "删除 云端内容" }));
  await waitFor(() => expect(request).toHaveBeenCalledWith({ operation: "delete", id: "entry-1" }));
  fireEvent.click(screen.getByRole("button", { name: "关闭" }));
  await waitFor(() => expect(close).toHaveBeenCalledTimes(1));
  panel.unmount();
});

test("cloud clipboard copy-only capability never submits to an unsupported host", async () => {
  const copyText = vi.fn().mockResolvedValue(undefined);
  const sendText = vi.fn().mockResolvedValue(undefined);
  const request = vi.fn().mockResolvedValue({
    enabled: true,
    items: [{ id: "synthetic", text: "Synthetic clipboard" }],
  });
  render(
    <CloudClipboardPanel
      client={{ close: vi.fn(), request, copyText, sendText, canSendText: async () => false }}
    />,
  );
  fireEvent.click(await screen.findByRole("button", { name: "Synthetic clipboard" }));
  await waitFor(() => expect(copyText).toHaveBeenCalledWith("Synthetic clipboard"));
  expect(sendText).not.toHaveBeenCalled();
});

test("cloud clipboard rejects blank and overlong uploads before contacting the provider", async () => {
  const request = vi.fn().mockResolvedValue({ enabled: true, items: [] });
  render(<CloudClipboardPanel client={{ close: vi.fn(), request }} />);
  await screen.findByText("暂无云端历史");
  const input = screen.getByRole("textbox", { name: "待上传文本" }) as HTMLTextAreaElement;
  const submit = screen.getByRole("button", { name: "上传明确选择的文本" }) as HTMLButtonElement;
  expect(submit.disabled).toBe(true);
  fireEvent.change(input, { target: { value: "x".repeat(4001) } });
  expect(submit.disabled).toBe(true);
  expect(screen.getByText("4001 / 4000")).toBeDefined();
  fireEvent.change(input, { target: { value: "  " } });
  expect(submit.disabled).toBe(true);
  expect(request).not.toHaveBeenCalledWith({ operation: "add", text: expect.any(String) });
});

test("cloud clipboard confirms destructive disable and clears history", async () => {
  const request = vi
    .fn()
    .mockImplementation(async (action: { operation: string }) =>
      action.operation === "list"
        ? { enabled: true, items: [{ id: "synthetic", text: "Synthetic clipboard" }] }
        : { enabled: false },
    );
  render(<CloudClipboardPanel client={{ close: vi.fn(), request }} />);
  await screen.findByText("Synthetic clipboard");
  fireEvent.click(screen.getByRole("checkbox"));
  expect(screen.getByRole("alertdialog")).toBeDefined();
  expect(request).toHaveBeenCalledTimes(1);
  fireEvent.click(screen.getByRole("button", { name: "取消" }));
  expect(screen.queryByRole("alertdialog")).toBeNull();
  expect(request).toHaveBeenCalledTimes(1);
  fireEvent.click(screen.getByRole("checkbox"));
  fireEvent.click(screen.getByRole("button", { name: "确认关闭并删除历史" }));
  await waitFor(() =>
    expect(request).toHaveBeenCalledWith({ operation: "set_enabled", enabled: false }),
  );
  await waitFor(() => expect(screen.queryByText("Synthetic clipboard")).toBeNull());
});

test("cloud clipboard discards stale history after provider access fails", async () => {
  const request = vi
    .fn()
    .mockResolvedValueOnce({
      enabled: true,
      items: [{ id: "synthetic", text: "Synthetic clipboard" }],
    })
    .mockRejectedValue(new Error("unavailable"));
  render(<CloudClipboardPanel client={{ close: vi.fn(), request }} />);
  await screen.findByText("Synthetic clipboard");
  fireEvent.click(screen.getByRole("button", { name: "刷新" }));
  await waitFor(() => expect(screen.queryByText("Synthetic clipboard")).toBeNull());
  expect((screen.getByRole("checkbox") as HTMLInputElement).disabled).toBe(true);
});

test("cloud dictionary clears old account entries when refresh fails", async () => {
  const request = vi
    .fn()
    .mockResolvedValueOnce({
      entries: [
        {
          id: "a".repeat(64),
          kind: "pinyin",
          code: "he",
          word: "合成词条",
          weight: 1,
          revision: 17,
        },
      ],
      has_more: true,
      offset: 0,
    })
    .mockRejectedValue(new Error("unavailable"));
  render(<CloudDictionaryPanel client={{ close: vi.fn(), request }} />);
  await screen.findByText("合成词条");
  fireEvent.click(screen.getByRole("button", { name: "查询" }));
  await waitFor(() => expect(screen.queryByText("合成词条")).toBeNull());
  expect((screen.getByRole("button", { name: "下一页" }) as HTMLButtonElement).disabled).toBe(true);
});

test("cloud dictionary exposes visible kind tabs for mobile layouts", async () => {
  const request = vi.fn().mockResolvedValue({ entries: [], has_more: false, offset: 0 });
  render(<CloudDictionaryPanel client={{ close: vi.fn(), request }} />);
  await screen.findByText("暂无云词条");
  const tabs = screen.getByRole("tablist", { name: "云词库类型" });
  expect(tabs.querySelector("button[aria-selected='true']")?.textContent).toBe("拼音");
  // 请求发出并不表示刷新已结束；等到页签恢复可用后再开始下一次切换。
  await waitFor(() =>
    expect((screen.getByRole("tab", { name: "86 五笔" }) as HTMLButtonElement).disabled).toBe(
      false,
    ),
  );
  fireEvent.click(screen.getByRole("tab", { name: "86 五笔" }));
  await waitFor(() =>
    expect(request).toHaveBeenLastCalledWith({
      operation: "list",
      kind: "wubi",
      offset: 0,
      search: "",
    }),
  );
  expect(tabs.querySelector("button[aria-selected='true']")?.textContent).toBe("86 五笔");
  await waitFor(() =>
    expect((screen.getByRole("tab", { name: "98 五笔" }) as HTMLButtonElement).disabled).toBe(
      false,
    ),
  );
  fireEvent.click(screen.getByRole("tab", { name: "98 五笔" }));
  await waitFor(() =>
    expect(request).toHaveBeenLastCalledWith({
      operation: "list",
      kind: "wubi98",
      offset: 0,
      search: "",
    }),
  );
});

test("cloud dictionary panel supports paging and CRUD actions", async () => {
  const close = vi.fn().mockResolvedValue(undefined);
  const request = vi
    .fn()
    .mockImplementation(async (action: { operation: string; offset?: number }) => {
      if (action.operation === "list")
        return {
          entries: [
            {
              id: "a".repeat(64),
              kind: "pinyin",
              code: "ni",
              word: "你",
              weight: 100,
              revision: 2,
            },
          ],
          has_more: true,
          offset: action.offset ?? 0,
        };
      return {};
    });
  const panel = render(<CloudDictionaryPanel client={{ close, request }} />);
  expect(await screen.findByText("你")).toBeDefined();
  fireEvent.click(screen.getByRole("button", { name: "下一页" }));
  await waitFor(() =>
    expect(request).toHaveBeenCalledWith({
      operation: "list",
      kind: "pinyin",
      offset: 100,
      search: "",
    }),
  );
  fireEvent.click(screen.getByRole("button", { name: "添加词条" }));
  fireEvent.change(screen.getByRole("textbox", { name: "编码" }), { target: { value: "hao" } });
  fireEvent.change(screen.getByRole("textbox", { name: "词条" }), { target: { value: "好" } });
  fireEvent.click(screen.getByRole("button", { name: "保存" }));
  await waitFor(() =>
    expect(request).toHaveBeenCalledWith({
      operation: "add",
      kind: "pinyin",
      code: "hao",
      word: "好",
      weight: 100000,
    }),
  );
  fireEvent.click(screen.getByRole("button", { name: "关闭" }));
  await waitFor(() => expect(close).toHaveBeenCalledTimes(1));
  panel.unmount();
});

test("a cloud dictionary file is decoded the same way the local import decodes it", async () => {
  const request = vi.fn().mockResolvedValue({});
  render(<CloudDictionaryFilesPanel client={{ close: vi.fn(), request }} />);
  // "你好\tni'hao\n" as GB18030, which Windows dictionary tools still write. Decoded as UTF-8
  // it becomes replacement characters and contains no NUL, so the panel's only guard passed and
  // a cloud dictionary of "\ufffd" was uploaded without a word of complaint.
  const bytes = new Uint8Array([
    0xc4, 0xe3, 0xba, 0xc3, 0x09, 0x6e, 0x69, 0x27, 0x68, 0x61, 0x6f, 0x0a,
  ]);
  fireEvent.change(screen.getByLabelText("选择文件"), {
    target: { files: [new File([bytes], "gb18030.tsv")] },
  });
  expect(await screen.findByText("gb18030.tsv")).toBeDefined();
  fireEvent.click(screen.getByRole("button", { name: "确认上传到云端" }));
  await answerConfirm("confirm");
  await waitFor(() =>
    expect(request).toHaveBeenCalledWith({
      operation: "import",
      kind: "pinyin",
      format: "standard",
      text: "你好\tni'hao\n",
    }),
  );
});

test("cloud dictionary files previews, confirms and preserves bounded import/export contracts", async () => {
  const request = vi
    .fn()
    .mockImplementation(async (action: { operation: string; kind?: string; format?: string }) =>
      action.operation === "export" ? { text: "ni\t你\n", filename: "pinyin.tsv" } : {},
    );
  render(<CloudDictionaryFilesPanel client={{ close: vi.fn(), request }} />);
  const file = new File(["ni\t你\n"], "words.tsv", { type: "text/tab-separated-values" });
  fireEvent.change(screen.getByLabelText("选择文件"), { target: { files: [file] } });
  expect(await screen.findByText("words.tsv")).toBeDefined();
  expect(request).not.toHaveBeenCalledWith(expect.objectContaining({ operation: "import" }));
  fireEvent.click(screen.getByRole("button", { name: "确认上传到云端" }));
  expect((await screen.findByRole("alertdialog")).textContent).toContain(
    "按“标准 TSV”导入拼音词库",
  );
  await answerConfirm("confirm");
  await waitFor(() =>
    expect(request).toHaveBeenCalledWith({
      operation: "import",
      kind: "pinyin",
      format: "standard",
      text: "ni\t你\n",
    }),
  );
  fireEvent.click(screen.getByRole("button", { name: "导出当前类型" }));
  await waitFor(() =>
    expect(request).toHaveBeenCalledWith({
      operation: "export",
      kind: "pinyin",
      format: "standard",
    }),
  );
  const oversized = new File(["x".repeat(65537)], "large.tsv", { type: "text/plain" });
  fireEvent.change(screen.getByLabelText("选择文件"), { target: { files: [oversized] } });
  expect(await screen.findByText("导入文件必须大于 0 且不超过 64 KiB")).toBeDefined();
});

test("cloud dictionary entries open their editor from the row on touch layouts", async () => {
  const entry = {
    id: "a".repeat(64),
    kind: "pinyin" as const,
    code: "ni",
    word: "你",
    weight: 100,
    revision: 2,
  };
  const request = vi.fn().mockResolvedValue({ entries: [entry], has_more: false, offset: 0 });
  render(<CloudDictionaryPanel client={{ close: vi.fn(), request }} />);
  await screen.findByText("你");
  fireEvent.click(screen.getByRole("button", { name: "编辑云词条 你" }));
  expect((screen.getByRole("textbox", { name: "编码" }) as HTMLInputElement).value).toBe("ni");
  expect(screen.getByText("点按词条可编辑；窄屏下的下载和删除操作会分组显示。")).toBeTruthy();
});

test("cloud dictionary deletion asks for confirmation before changing the cloud entry", async () => {
  const entry = {
    id: "a".repeat(64),
    kind: "pinyin" as const,
    code: "ni",
    word: "你",
    weight: 100,
    revision: 2,
  };
  const request = vi.fn().mockResolvedValue({ entries: [entry], has_more: false, offset: 0 });
  render(<CloudDictionaryPanel client={{ close: vi.fn(), request }} />);
  await screen.findByText("你");
  fireEvent.click(screen.getByRole("button", { name: "删除" }));
  expect((await screen.findByRole("alertdialog")).textContent).toContain("“你”只会从云端删除");
  await answerConfirm("cancel");
  expect(request).not.toHaveBeenCalledWith(expect.objectContaining({ operation: "delete" }));
});

test("cloud dictionary panel can queue an entry for the local dictionary", async () => {
  const close = vi.fn().mockResolvedValue(undefined);
  const entry = {
    id: "a".repeat(64),
    kind: "pinyin" as const,
    code: "ni",
    word: "你",
    weight: 100,
    revision: 2,
  };
  const downloadToLocal = vi.fn().mockResolvedValue(undefined);
  const request = vi.fn().mockResolvedValue({ entries: [entry], has_more: false, offset: 0 });
  const panel = render(<CloudDictionaryPanel client={{ close, request, downloadToLocal }} />);
  expect(await screen.findByText("你")).toBeDefined();
  fireEvent.click(screen.getByRole("button", { name: "下载到本机 你" }));
  expect((await screen.findByRole("alertdialog")).textContent).toContain(
    "云词条“你”会被加入本机个人词典",
  );
  await answerConfirm("confirm");
  await waitFor(() => expect(downloadToLocal).toHaveBeenCalledWith(entry));
  expect(screen.getByRole("status").textContent).toContain("云词条已加入本机词典队列");
  panel.unmount();
});

test("cloud dictionary apply requires preview and explicit confirmation", async () => {
  const close = vi.fn().mockResolvedValue(undefined);
  const request = vi.fn().mockImplementation(async (action: { operation: string }) => {
    if (action.operation === "snapshot_status") return { localVersion: "local-v1", request: null };
    if (action.operation === "snapshot_preview")
      return {
        previewToken: "snapshot-token",
        snapshot: {
          cloudRevision: 42,
          sha256: "a".repeat(64),
          bytes: 2048,
          records: 12,
          entries: 4,
          overlays: 4,
          positions: 2,
          selections: 2,
        },
      };
    return {
      request: {
        id: "request",
        cloudRevision: 42,
        fileSha256: "a".repeat(64),
        status: action.operation === "snapshot_cancel" ? "cancelled" : "queued",
      },
    };
  });
  render(<CloudDictionaryApplyPanel client={{ close, request, snapshot: true }} />);
  await screen.findByText("已获取本机词库版本");
  fireEvent.click(screen.getByRole("button", { name: "下载云词库并预览" }));
  expect(await screen.findByText(/云端 revision 42/)).toBeDefined();
  expect(request).not.toHaveBeenCalledWith({
    operation: "snapshot_enqueue",
    token: "snapshot-token",
  });
  fireEvent.click(screen.getByRole("button", { name: "替换本机词库" }));
  expect((await screen.findByRole("alertdialog")).textContent).toContain(
    "替换本机个人词库和学习记录",
  );
  await answerConfirm("confirm");
  await waitFor(() =>
    expect(request).toHaveBeenCalledWith({
      operation: "snapshot_enqueue",
      token: "snapshot-token",
    }),
  );
  fireEvent.click(screen.getByRole("button", { name: "取消待应用快照" }));
  await answerConfirm("confirm");
  await waitFor(() => expect(request).toHaveBeenCalledWith({ operation: "snapshot_cancel" }));
});

test("cloud dictionary snapshot backup and restore stay behind validation and confirmation", async () => {
  const close = vi.fn().mockResolvedValue(undefined);
  const request = vi.fn().mockImplementation(async (action: { operation: string }) => {
    if (action.operation === "snapshot_export")
      return { text: '{"type":"header"}\n', filename: "snapshot.ndjson" };
    if (action.operation === "snapshot_restore_preview")
      return {
        snapshot: {
          cloudRevision: 7,
          sha256: "b".repeat(64),
          bytes: 20,
          records: 0,
          entries: 0,
          overlays: 0,
          positions: 0,
          selections: 0,
        },
        expectedRevision: 12,
      };
    if (action.operation === "snapshot_restore") return { revision: 13, reset: true };
    return {};
  });
  render(<CloudDictionaryFilesPanel client={{ close, request, snapshot: true }} />);
  const file = new File(["snapshot fixture"], "snapshot.ndjson", { type: "application/x-ndjson" });
  fireEvent.change(screen.getByLabelText("选择快照恢复到云端"), { target: { files: [file] } });
  expect(await screen.findByText(/云端 revision 7/)).toBeDefined();
  fireEvent.click(screen.getByRole("button", { name: "确认恢复云端词库" }));
  expect((await screen.findByRole("alertdialog")).textContent).toContain(
    "替换全部云端词库和排序记录",
  );
  await answerConfirm("confirm");
  await waitFor(() =>
    expect(request).toHaveBeenCalledWith({
      operation: "snapshot_restore",
      text: "snapshot fixture",
      expected_sha256: "b".repeat(64),
      revision: 12,
    }),
  );
  if (typeof URL.createObjectURL === "function")
    vi.spyOn(URL, "createObjectURL").mockReturnValue("blob:fixture");
  else
    Object.defineProperty(URL, "createObjectURL", {
      configurable: true,
      value: vi.fn(() => "blob:fixture"),
    });
  fireEvent.click(screen.getByRole("button", { name: "导出完整快照" }));
  await waitFor(() => expect(request).toHaveBeenCalledWith({ operation: "snapshot_export" }));
});

test("cloud dictionary catalog panel queries and edits complete directory entries", async () => {
  const close = vi.fn().mockResolvedValue(undefined);
  const back = vi.fn().mockResolvedValue(undefined);
  const request = vi.fn().mockImplementation(async (action: { operation: string }) => {
    if (action.operation === "catalog") {
      return {
        catalog_entries: [{ kind: "pinyin", code: "ni", word: "你", weight: 100 }],
        has_more: false,
        offset: 0,
        revision: 42,
        normalized: "ni",
      };
    }
    return { revision: 43, previous: null, replacement: null };
  });
  render(<CloudDictionaryCatalogPanel client={{ close, back, request }} />);
  fireEvent.change(screen.getByRole("textbox", { name: "完整目录编码" }), {
    target: { value: "ni" },
  });
  fireEvent.click(screen.getByRole("button", { name: "查询完整目录" }));
  expect(await screen.findByText("你")).toBeDefined();
  fireEvent.click(screen.getByRole("button", { name: "编辑" }));
  fireEvent.change(screen.getByRole("textbox", { name: "词条" }), { target: { value: "你们" } });
  fireEvent.click(screen.getByRole("button", { name: "保存" }));
  await waitFor(() =>
    expect(request).toHaveBeenCalledWith({
      operation: "edit_catalog",
      kind: "pinyin",
      code: "ni",
      word: "你",
      revision: 42,
      replacement: { code: "ni", word: "你们", weight: 100 },
    }),
  );
  fireEvent.click(screen.getByRole("button", { name: "返回云词库" }));
  await waitFor(() => expect(back).toHaveBeenCalledTimes(1));
  fireEvent.click(screen.getByRole("button", { name: "关闭" }));
  await waitFor(() => expect(close).toHaveBeenCalledTimes(1));
});

test("cloud candidates panel uses canonical pinyin and manages ranking and fixed positions", async () => {
  const close = vi.fn().mockResolvedValue(undefined);
  const back = vi.fn().mockResolvedValue(undefined);
  const request = vi.fn().mockImplementation(async (action: { operation: string }) => {
    if (action.operation === "candidates")
      return {
        candidates: [{ code: "nihc", canonical_pinyin: "ni'hao", word: "你好", weight: 10 }],
        context: "server:context",
        revision: 42,
      };
    if (action.operation === "fixed_positions")
      return {
        positions: [{ context: "server:context", code: "ni'hao", word: "你好", position: 1 }],
        offset: 0,
        has_more: false,
      };
    if (action.operation === "rank") return { revision: 43, changed: true, selection_count: 0 };
    return { revision: 43 };
  });
  render(<CloudCandidatesPanel client={{ close, back, request }} />);
  fireEvent.change(screen.getByRole("textbox", { name: "云端候选编码" }), {
    target: { value: "nihc" },
  });
  fireEvent.click(screen.getByRole("button", { name: "查询云端候选" }));
  expect(await screen.findByText("你好")).toBeDefined();
  fireEvent.click(screen.getByRole("button", { name: "调频" }));
  await answerConfirm("confirm");
  await waitFor(() =>
    expect(request).toHaveBeenCalledWith(
      expect.objectContaining({ operation: "rank", code: "ni'hao", revision: 42 }),
    ),
  );
  fireEvent.click(screen.getByRole("button", { name: "固定" }));
  await answerConfirm("confirm");
  await waitFor(() =>
    expect(request).toHaveBeenCalledWith(
      expect.objectContaining({ operation: "set_fixed_position", code: "ni'hao", position: 1 }),
    ),
  );
  fireEvent.click(screen.getByRole("button", { name: "取消固定" }));
  await answerConfirm("confirm");
  await waitFor(() =>
    expect(request).toHaveBeenCalledWith(
      expect.objectContaining({ operation: "set_fixed_position", position: null }),
    ),
  );
  fireEvent.click(screen.getByRole("button", { name: "返回云词库" }));
  await waitFor(() => expect(back).toHaveBeenCalledTimes(1));
  fireEvent.click(screen.getByRole("button", { name: "关闭" }));
  await waitFor(() => expect(close).toHaveBeenCalledTimes(1));
});

test("cloud candidate rows trigger ranking and keep secondary actions grouped", async () => {
  const candidate = { code: "nihc", canonical_pinyin: "ni'hao", word: "你好", weight: 10 };
  const request = vi.fn().mockImplementation(async (action: { operation: string }) => {
    if (action.operation === "candidates")
      return { candidates: [candidate], context: "", revision: 42 };
    if (action.operation === "rank") return { changed: true, selection_count: 0 };
    return {};
  });
  render(<CloudCandidatesPanel client={{ close: vi.fn(), request }} />);
  fireEvent.change(screen.getByRole("textbox", { name: "云端候选编码" }), {
    target: { value: "nihc" },
  });
  fireEvent.click(screen.getByRole("button", { name: "查询云端候选" }));
  await screen.findByText("你好");
  fireEvent.click(screen.getByRole("button", { name: "调频候选 你好" }));
  await answerConfirm("confirm");
  await waitFor(() =>
    expect(request).toHaveBeenCalledWith(
      expect.objectContaining({ operation: "rank", code: "ni'hao", word: "你好" }),
    ),
  );
  // "Grouped" means the row's secondary actions sit together in one container rather than scattered
  // through the row. Asserted through the buttons themselves: they are what has to stay grouped, and
  // the container's class is a styling detail with no reason to be stable.
  const row = screen.getByRole("button", { name: "调频候选 你好" }).parentElement!;
  const group = row.querySelector("div")!;
  expect(group).not.toBeNull();
  const grouped = Array.from(group.querySelectorAll("button")).map((button) => button.textContent);
  expect(grouped).toEqual(["调频", "固定", "删除"]);
});

test("saves a shuangpin profile and retains it when switching schemes", async () => {
  const client: SettingsClient = {
    load: vi.fn().mockResolvedValue(initial),
    save: vi.fn().mockImplementation(async (_revision, preferences) => ({
      ...initial,
      revision: 8,
      preferences,
    })),
  };
  render(<SettingsPage client={client} />);
  await settingsReady();
  fireEvent.click(screen.getByRole("button", { name: /^(输入|输入设置)$/ }));
  await screen.findByRole("radio", { name: "全拼" });
  expect(screen.queryByRole("combobox", { name: "双拼方案" })).toBeNull();
  fireEvent.click(screen.getByRole("radio", { name: "双拼" }));
  const profile = screen.getByRole("combobox", { name: "双拼方案" }) as HTMLSelectElement;
  fireEvent.change(profile, { target: { value: "microsoft" } });
  saveSettingsNow();
  await screen.findByText("已保存");
  expect(client.save).toHaveBeenCalledWith(7, {
    ...initial.preferences,
    scheme: "shuangpin",
    last_chinese_scheme: "shuangpin",
    shuangpin_profile: "microsoft",
  });
  // 换回全拼时这一行藏起来，选过的方案留着，再换回双拼时原样出现。
  fireEvent.click(screen.getByRole("radio", { name: "全拼" }));
  expect(screen.queryByRole("combobox", { name: "双拼方案" })).toBeNull();
  fireEvent.click(screen.getByRole("radio", { name: "双拼" }));
  expect(profile.value).toBe("microsoft");
});

test("saves the 98 Wubi profile chosen under Wubi", async () => {
  const client: SettingsClient = {
    load: vi.fn().mockResolvedValue(initial),
    save: vi.fn().mockImplementation(async (_revision, preferences) => ({
      ...initial,
      revision: 8,
      preferences,
    })),
  };
  render(<SettingsPage client={client} />);
  await settingsReady();
  fireEvent.click(screen.getByRole("button", { name: /^(输入|输入设置)$/ }));
  await screen.findByRole("radio", { name: "全拼" });
  expect(screen.queryByRole("combobox", { name: "五笔方案" })).toBeNull();
  fireEvent.click(screen.getByRole("radio", { name: "五笔" }));
  const profile = screen.getByRole("combobox", { name: "五笔方案" }) as HTMLSelectElement;
  expect(profile.value).toBe("wubi86");
  fireEvent.change(profile, { target: { value: "wubi98" } });
  saveSettingsNow();
  await screen.findByText("已保存");
  expect(client.save).toHaveBeenCalledWith(7, {
    ...initial.preferences,
    scheme: "wubi",
    last_chinese_scheme: "wubi",
    wubi_profile: "wubi98",
  });
  expect(profile.value).toBe("wubi98");
});

test.each([
  ["quanpin", "全拼"],
  ["shuangpin", "双拼"],
  ["wubi", "五笔"],
] as const)("Japanese mode retains %s across save and reload", async (scheme, label) => {
  let stored: Snapshot = { ...initial, preferences: { ...initial.preferences, scheme } };
  const client: SettingsClient = {
    load: vi.fn(async () => stored),
    save: vi.fn(
      async (revision, preferences) =>
        (stored = { ...stored, revision: revision + 1, preferences }),
    ),
  };
  const mounted = render(<SettingsPage client={client} />);
  await settingsReady();
  fireEvent.click(screen.getByRole("button", { name: /^(输入|输入设置)$/ }));
  await screen.findByRole("radio", { name: label });
  fireEvent.change(screen.getByRole("combobox", { name: "输入语言" }), {
    target: { value: "japanese" },
  });
  expect(screen.queryByRole("radio", { name: label })).toBeNull();
  // 日语只有一个方案，用一行说明代替只有一项的选择器。
  const romaji = () => screen.getByText(/^罗马音：/);
  expect(romaji().closest("[hidden]")).toBeNull();
  saveSettingsNow();
  await screen.findByText("已保存");
  expect(stored.preferences.scheme).toBe("japanese");
  expect(stored.preferences.last_chinese_scheme).toBe(scheme);
  mounted.unmount();
  render(<SettingsPage client={client} />);
  await settingsReady();
  fireEvent.click(screen.getByRole("button", { name: /^(输入|输入设置)$/ }));
  await screen.findByRole("combobox", { name: "输入语言" });
  expect(romaji().closest("[hidden]")).toBeNull();
  fireEvent.change(screen.getByRole("combobox", { name: "输入语言" }), {
    target: { value: "chinese" },
  });
  expect((screen.getByRole("radio", { name: label }) as HTMLInputElement).checked).toBe(true);
  expect(romaji().closest("[hidden]")).not.toBeNull();
});

test("saves edited preferences against the loaded revision", async () => {
  const client: SettingsClient = {
    load: vi.fn().mockResolvedValue(initial),
    save: vi.fn().mockImplementation(async (_revision, preferences) => ({
      ...initial,
      revision: 8,
      preferences,
    })),
  };
  render(<SettingsPage initialPage="appearance" client={client} />);
  const size = await screen.findByRole("slider", { name: "每页候选项数量" });
  fireEvent.change(size, { target: { value: "9" } });
  // Nothing is written until the edits pause for the autosave delay.
  expect(client.save).not.toHaveBeenCalled();
  await screen.findByText("已保存");
  expect(client.save).toHaveBeenCalledOnce();
  expect(client.save).toHaveBeenCalledWith(7, { ...initial.preferences, candidate_page_size: 9 });
});

test("a late preference save is ignored after settings unmounts", async () => {
  let finish!: (value: Snapshot) => void;
  const client: SettingsClient = {
    load: vi.fn().mockResolvedValue(initial),
    save: vi.fn(
      () =>
        new Promise<Snapshot>((resolve) => {
          finish = resolve;
        }),
    ),
  };
  const view = render(<SettingsPage initialPage="appearance" client={client} />);
  const size = await screen.findByRole("slider", { name: "每页候选项数量" });
  fireEvent.change(size, { target: { value: "9" } });
  saveSettingsNow();
  view.unmount();
  finish({
    ...initial,
    revision: 8,
    preferences: { ...initial.preferences, candidate_page_size: 9 },
  });
  await Promise.resolve();
});

test("an edit made during a preference save is written before settings unmounts", async () => {
  const finishes: ((snapshot: Snapshot) => void)[] = [];
  const client: SettingsClient = {
    load: vi.fn().mockResolvedValue(initial),
    save: vi.fn(
      (revision, preferences) =>
        new Promise<Snapshot>((resolve) => {
          finishes.push(() => resolve({ ...initial, revision: revision + 1, preferences }));
        }),
    ),
  };
  const view = render(<SettingsPage initialPage="appearance" client={client} />);
  const size = await screen.findByLabelText("每页候选项数量");
  fireEvent.change(size, { target: { value: "9" } });
  saveSettingsNow();
  fireEvent.change(screen.getByLabelText("字号"), { target: { value: "20" } });
  view.unmount();

  expect(client.save).toHaveBeenCalledOnce();
  await act(async () => finishes[0](initial));
  await waitFor(() => expect(client.save).toHaveBeenCalledTimes(2));
  expect(client.save).toHaveBeenLastCalledWith(8, {
    ...initial.preferences,
    candidate_page_size: 9,
    candidate_font_size: 20,
  });
  await act(async () => finishes[1](initial));
});

test("macOS offers the same candidate page sizes as every other host and keeps the saved one", async () => {
  // These were 5, 7 and 9 - the Apple reference's set - while the host rewrote anything else to 9. The
  // shared default is six, so the platform displayed and saved nine for a setting nobody had touched.
  const preferences = { ...initial.preferences, candidate_page_size: 6 };
  const save = vi.fn().mockImplementation(async (_revision, next) => ({
    ...initial,
    revision: 8,
    preferences: next,
  }));
  const client: SettingsClient = {
    load: vi.fn().mockResolvedValue({ ...initial, preferences }),
    save,
    host: testHost({ platform: "macos" }),
  };
  render(<SettingsPage initialPage="appearance" client={client} />);
  const size = (await screen.findByRole("slider", {
    name: "每页候选项数量",
  })) as HTMLInputElement;
  expect([size.min, size.max, size.step]).toEqual(["3", "9", "1"]);
  expect(size.value).toBe("6");
  fireEvent.change(size, { target: { value: "4" } });
  saveSettingsNow();
  await screen.findByText("已保存");
  expect(save).toHaveBeenCalledWith(7, { ...preferences, candidate_page_size: 4 });
});

test("a saved page size below the reference's three stays in range and selected", async () => {
  // The shared preference accepts one and two; the page offers the reference's three through nine. A
  // document carrying two must not display as three, or saving any other change would rewrite it.
  const preferences = { ...initial.preferences, candidate_page_size: 2 };
  const client: SettingsClient = {
    load: vi.fn().mockResolvedValue({ ...initial, preferences }),
    save: vi.fn(),
    host: testHost({ platform: "windows" }),
  };
  render(<SettingsPage initialPage="appearance" client={client} />);
  const size = (await screen.findByRole("slider", {
    name: "每页候选项数量",
  })) as HTMLInputElement;
  expect([size.min, size.max]).toEqual(["2", "9"]);
  expect(size.value).toBe("2");
});

test("macOS shows the native shuangpin keymap choice until the shared preference holds one, and saves the switch there", async () => {
  const loadMacosShuangpinKeymap = vi.fn().mockResolvedValue(true);
  const save = vi.fn().mockImplementation(async (revision, preferences) => ({
    ...initial,
    revision: revision + 1,
    preferences,
  }));
  const client: SettingsClient = {
    load: vi.fn().mockResolvedValue(initial),
    save,
    loadMacosShuangpinKeymap,
    host: testHost({ platform: "macos" }),
  };
  render(<SettingsPage client={client} />);
  await settingsReady();
  fireEvent.click(screen.getByRole("button", { name: /^(输入|输入设置)$/ }));
  fireEvent.click(await screen.findByRole("radio", { name: "双拼" }));
  // 先保存方案切换，再验证键位提示沿用返回的文档代次。
  saveSettingsNow();
  await screen.findByText("已保存");
  expect(save).toHaveBeenCalledWith(7, {
    ...initial.preferences,
    scheme: "shuangpin",
    last_chinese_scheme: "shuangpin",
  });
  const keymap = (await screen.findByRole("switch", {
    name: "输入时显示双拼键位提示",
  })) as HTMLInputElement;
  expect(loadMacosShuangpinKeymap).toHaveBeenCalledTimes(1);
  // 文档里还没有这一项，所以显示输入法沿用的本机旧选择。
  expect(keymap.checked).toBe(true);
  fireEvent.click(keymap);
  saveSettingsNow();
  await screen.findByText("已保存");
  expect(save).toHaveBeenLastCalledWith(8, {
    ...initial.preferences,
    scheme: "shuangpin",
    last_chinese_scheme: "shuangpin",
    shuangpin_keymap_hint: false,
  });
});

test("Windows offers the shuangpin keymap switch from the shared preference", async () => {
  const loadMacosShuangpinKeymap = vi.fn().mockResolvedValue(true);
  const save = vi.fn().mockImplementation(async (revision, preferences) => ({
    ...initial,
    revision: revision + 1,
    preferences,
  }));
  const client: SettingsClient = {
    load: vi.fn().mockResolvedValue(initial),
    save,
    loadMacosShuangpinKeymap,
    host: testHost({ platform: "windows" }),
  };
  render(<SettingsPage client={client} />);
  await settingsReady();
  fireEvent.click(screen.getByRole("button", { name: /^(输入|输入设置)$/ }));
  fireEvent.click(await screen.findByRole("radio", { name: "双拼" }));
  // 先保存方案切换，再验证键位提示沿用返回的文档代次。
  saveSettingsNow();
  await screen.findByText("已保存");
  expect(save).toHaveBeenCalledWith(7, {
    ...initial.preferences,
    scheme: "shuangpin",
    last_chinese_scheme: "shuangpin",
  });
  const keymap = (await screen.findByRole("switch", {
    name: "输入时显示双拼键位提示",
  })) as HTMLInputElement;
  // Windows 没有本机旧值可读，文档里没有这一项就是关。
  expect(loadMacosShuangpinKeymap).not.toHaveBeenCalled();
  expect(keymap.checked).toBe(false);
  fireEvent.click(keymap);
  saveSettingsNow();
  await screen.findByText("已保存");
  expect(save).toHaveBeenLastCalledWith(8, {
    ...initial.preferences,
    scheme: "shuangpin",
    last_chinese_scheme: "shuangpin",
    shuangpin_keymap_hint: true,
  });
});

test("a host that draws no shuangpin keymap does not offer the switch", async () => {
  const client: SettingsClient = {
    load: vi.fn().mockResolvedValue({
      ...initial,
      preferences: { ...initial.preferences, scheme: "shuangpin" },
    }),
    save: vi.fn(),
    host: testHost({ platform: "linux", shuangpin_keymap_hint: false }),
  };
  render(<SettingsPage client={client} />);
  await settingsReady();
  fireEvent.click(screen.getByRole("button", { name: /^(输入|输入设置)$/ }));
  await screen.findByRole("combobox", { name: "双拼方案" });
  expect(screen.queryByRole("switch", { name: "输入时显示双拼键位提示" })).toBeNull();
});

test("Linux offers the shuangpin keymap switch and says it only shows for X11 applications", async () => {
  // Linux 宿主只给报根窗口坐标光标的 X11 客户端画键位图：Wayland 桌面上 IBus 不画，Fcitx5 只给经 Xwayland 运行的应用画，描述照实说。
  const client: SettingsClient = {
    load: vi.fn().mockResolvedValue({
      ...initial,
      preferences: { ...initial.preferences, scheme: "shuangpin" },
    }),
    save: vi.fn(),
    host: testHost({ platform: "linux" }),
  };
  render(<SettingsPage client={client} />);
  await settingsReady();
  fireEvent.click(screen.getByRole("button", { name: /^(输入|输入设置)$/ }));
  const keymap = (await screen.findByRole("switch", {
    name: "输入时显示双拼键位提示",
  })) as HTMLInputElement;
  expect(keymap.checked).toBe(false);
  expect(
    screen.getByText(
      /Linux 只为 X11 应用显示：Wayland 桌面上 IBus 不显示，Fcitx5 只为经 Xwayland 运行的应用显示。/,
    ),
  ).toBeTruthy();
});

test("an edit made while a save is in flight is kept and saved after it", async () => {
  const finishes: ((snapshot: Snapshot) => void)[] = [];
  const client: SettingsClient = {
    load: vi.fn().mockResolvedValue(initial),
    save: vi.fn(
      (revision, preferences) =>
        new Promise<Snapshot>((resolve) => {
          finishes.push(() => resolve({ ...initial, revision: revision + 1, preferences }));
        }),
    ),
  };
  render(<SettingsPage client={client} />);
  const size = (await screen.findByLabelText("每页候选项数量")) as HTMLInputElement;
  fireEvent.change(size, { target: { value: "9" } });
  saveSettingsNow();
  expect(client.save).toHaveBeenCalledTimes(1);
  expect(screen.getByText("正在保存…")).toBeTruthy();
  // Nothing is locked while the first save runs.
  fireEvent.change(screen.getByLabelText("字号"), { target: { value: "20" } });
  await act(async () => finishes[0](initial));
  expect((screen.getByLabelText("字号") as HTMLSelectElement).value).toBe("20");
  await waitFor(() => expect(client.save).toHaveBeenCalledTimes(2));
  expect(client.save).toHaveBeenLastCalledWith(8, {
    ...initial.preferences,
    candidate_page_size: 9,
    candidate_font_size: 20,
  });
  await act(async () => finishes[1](initial));
  await screen.findByText("已保存");
});

test("a conflict merges another window's change to a different setting and saves again", async () => {
  const theirs: Snapshot = {
    ...initial,
    revision: 8,
    preferences: { ...initial.preferences, learning: false },
  };
  const client: SettingsClient = {
    load: vi.fn().mockResolvedValueOnce(initial).mockResolvedValue(theirs),
    save: vi
      .fn()
      .mockRejectedValueOnce({ code: "conflict" })
      .mockImplementation(async (revision, preferences) => ({
        ...initial,
        revision: revision + 1,
        preferences,
      })),
  };
  render(<SettingsPage client={client} />);
  const size = await screen.findByLabelText("每页候选项数量");
  fireEvent.change(size, { target: { value: "9" } });
  saveSettingsNow();
  await screen.findByText("已保存");
  expect(client.save).toHaveBeenLastCalledWith(8, {
    ...theirs.preferences,
    candidate_page_size: 9,
  });
  // Different settings changed, so nothing of this window's was overridden and no merge is announced.
  expect(screen.queryByText("设置同时在其他窗口修改，已合并。")).toBeNull();
});

test("a failed save keeps the edit and 重试 saves it again", async () => {
  const client: SettingsClient = {
    load: vi.fn().mockResolvedValue(initial),
    save: vi
      .fn()
      .mockRejectedValueOnce(new Error("磁盘已满"))
      .mockImplementation(async (revision, preferences) => ({
        ...initial,
        revision: revision + 1,
        preferences,
      })),
  };
  render(<SettingsPage client={client} />);
  const size = (await screen.findByLabelText("每页候选项数量")) as HTMLInputElement;
  fireEvent.change(size, { target: { value: "9" } });
  saveSettingsNow();
  expect((await screen.findByRole("button", { name: "重试" })).className).toBe("secondary");
  expect(screen.getByRole("button", { name: "重新读取" })).toBeTruthy();
  expect(size.value).toBe("9");
  fireEvent.click(screen.getByRole("button", { name: "重试" }));
  await screen.findByText("已保存");
  expect(client.save).toHaveBeenCalledTimes(2);
  expect(client.save).toHaveBeenLastCalledWith(7, {
    ...initial.preferences,
    candidate_page_size: 9,
  });
  expect(screen.queryByRole("button", { name: "重试" })).toBeNull();
  expect(screen.queryByRole("button", { name: "重新读取" })).toBeNull();
});

test("a conflict that keeps recurring preserves edits and offers an explicit reload", async () => {
  const client: SettingsClient = {
    load: vi.fn().mockResolvedValue(initial),
    save: vi.fn().mockRejectedValue({ code: "conflict" }),
  };
  render(<SettingsPage initialPage="appearance" client={client} />);
  const size = await screen.findByRole("slider", { name: "每页候选项数量" });
  fireEvent.change(size, { target: { value: "9" } });
  saveSettingsNow();
  expect((await screen.findByRole("alert")).textContent).toContain("其他窗口");
  expect((size as HTMLInputElement).value).toBe("9");
  // Each conflict reads the newer revision and tries again, a bounded number of times, before giving up.
  expect(client.load).toHaveBeenCalledTimes(4);
  expect(client.save).toHaveBeenCalledTimes(4);
  fireEvent.click(screen.getByRole("button", { name: "重新读取" }));
  await answerConfirm("confirm");
  await waitFor(() => expect((size as HTMLInputElement).value).toBe("5"));
});

test.each(["windows", "macos", "linux"])(
  "%s applies external preference revisions when clean and preserves dirty edits",
  async (platform) => {
    let changed: ((snapshot: Snapshot) => void) | undefined;
    const client: SettingsClient = {
      load: vi.fn().mockResolvedValue(initial),
      save: vi.fn(async (revision, preferences) => ({
        ...initial,
        revision: revision + 1,
        preferences,
      })),
      onPreferencesChanged: vi.fn(async (listener) => {
        changed = listener;
        return () => {
          changed = undefined;
        };
      }),
      host: testHost({ platform }),
    };
    render(<SettingsPage initialPage="appearance" client={client} />);
    const size = (await screen.findByRole("slider", {
      name: "每页候选项数量",
    })) as HTMLInputElement;
    await waitFor(() => expect(changed).toBeDefined());
    changed?.({
      ...initial,
      revision: 8,
      preferences: { ...initial.preferences, candidate_page_size: 9 },
    });
    await waitFor(() => expect(size.value).toBe("9"));
    fireEvent.change(size, { target: { value: "7" } });
    changed?.({
      ...initial,
      revision: 9,
      preferences: { ...initial.preferences, candidate_page_size: 5 },
    });
    // Both windows changed the page size: this window's pending edit wins and is saved over the newer revision.
    expect(size.value).toBe("7");
    expect(await screen.findByText("设置同时在其他窗口修改，已合并。")).toBeDefined();
    await waitFor(() =>
      expect(client.save).toHaveBeenCalledWith(9, {
        ...initial.preferences,
        candidate_page_size: 7,
      }),
    );
  },
);

test("this window's own save echoed back by the monitor is not reported as another window's", async () => {
  let changed: ((snapshot: Snapshot) => void) | undefined;
  let finishSave: ((snapshot: Snapshot) => void) | undefined;
  const saved: Snapshot = {
    ...initial,
    revision: 8,
    preferences: { ...initial.preferences, candidate_page_size: 9 },
  };
  const client: SettingsClient = {
    load: vi.fn().mockResolvedValue(initial),
    save: vi.fn(
      () =>
        new Promise<Snapshot>((resolve) => {
          finishSave = resolve;
        }),
    ),
    onPreferencesChanged: vi.fn(async (listener) => {
      changed = listener;
      return () => {
        changed = undefined;
      };
    }),
    host: testHost({ platform: "linux" }),
  };
  render(<SettingsPage initialPage="appearance" client={client} />);
  const size = (await screen.findByRole("slider", {
    name: "每页候选项数量",
  })) as HTMLInputElement;
  await waitFor(() => expect(changed).toBeDefined());
  fireEvent.change(size, { target: { value: "9" } });
  saveSettingsNow();
  await waitFor(() => expect(finishSave).toBeDefined());
  // The echo lands between the file write and the invoke resolving, then again afterwards.
  act(() => changed?.(saved));
  await act(async () => finishSave?.(saved));
  act(() => changed?.(saved));
  // And an event older than what is on screen is ignored.
  act(() => changed?.(initial));
  expect(await screen.findByText("已保存")).toBeDefined();
  expect(screen.queryByText("设置同时在其他窗口修改，已合并。")).toBeNull();
  expect(screen.queryByText("设置已从其他窗口更新。")).toBeNull();
  expect(size.value).toBe("9");

  // A genuinely newer revision from elsewhere still applies.
  act(() =>
    changed?.({
      ...initial,
      revision: 9,
      preferences: { ...initial.preferences, candidate_page_size: 5 },
    }),
  );
  await waitFor(() => expect(size.value).toBe("5"));
  expect(await screen.findByText("设置已从其他窗口更新。")).toBeDefined();
  // 提示可以手动关掉。
  fireEvent.click(screen.getByRole("button", { name: "关闭提示" }));
  expect(screen.queryByText("设置已从其他窗口更新。")).toBeNull();
});

test("failed initial load never enables saving fabricated defaults", async () => {
  const client: SettingsClient = {
    load: vi.fn().mockRejectedValue({ code: "format" }),
    save: vi.fn(),
  };
  render(<SettingsPage client={client} />);
  await screen.findByRole("alert");
  expect(screen.queryByRole("form", { name: "设置" })).toBeNull();
  expect(client.save).not.toHaveBeenCalled();
});

test("autocorrect is enabled by default and its controls stay out of the settings UI", async () => {
  const client: SettingsClient = {
    load: vi.fn().mockResolvedValue(initial),
    save: vi.fn(),
  };
  render(<SettingsPage client={client} />);
  await settingsReady();
  fireEvent.click(screen.getByRole("button", { name: /^(输入|输入设置)$/ }));
  expect(screen.queryByRole("group", { name: "全拼纠错" })).toBeNull();
  expect(screen.queryByLabelText("全拼纠错：字母顺序错位")).toBeNull();
  expect(screen.queryByLabelText("全拼纠错：相邻键误触")).toBeNull();
});

test("category navigation preserves one draft and saves edits across pages", async () => {
  const client: SettingsClient = {
    load: vi.fn().mockResolvedValue(initial),
    save: vi.fn().mockImplementation(async (_revision, preferences) => ({
      ...initial,
      revision: 8,
      preferences,
    })),
  };
  render(<SettingsPage client={client} />);
  // 设置窗口落在导航第一页「输入」。
  const input = screen.getByRole("button", { name: /^(输入|输入设置)$/ });
  expect(input.getAttribute("aria-current")).toBe("page");
  await settingsReady();
  selectSettingsTab("进阶");
  fireEvent.click(await screen.findByRole("switch", { name: "全拼辅助码" }));
  fireEvent.click(screen.getByRole("button", { name: "候选窗口" }));
  expect(screen.getByRole("heading", { level: 1 }).textContent).toBe("候选窗口");
  expect(screen.queryByRole("switch", { name: "全拼辅助码" })).toBeNull();
  fireEvent.change(screen.getByRole("slider", { name: "每页候选项数量" }), {
    target: { value: "9" },
  });
  fireEvent.click(input);
  expect((screen.getByRole("switch", { name: "全拼辅助码" }) as HTMLInputElement).checked).toBe(
    false,
  );
  saveSettingsNow();
  await screen.findByText("已保存");
  expect(client.save).toHaveBeenCalledWith(7, {
    ...initial.preferences,
    candidate_page_size: 9,
    quanpin_helpcode: {
      enabled: false,
      schema: "ziranma",
      show_in_candidate_window: false,
      strict_filter: false,
    },
  });
  expect(client.load).toHaveBeenCalledTimes(1);
});

test("category navigation opens every shared settings page at the top", async () => {
  render(<SettingsPage client={{ load: vi.fn().mockResolvedValue(initial), save: vi.fn() }} />);
  await settingsReady();
  const content = screen.getByRole("main");
  content.scrollTop = 480;
  fireEvent.click(screen.getByRole("button", { name: "候选窗口" }));
  expect(screen.getByRole("heading", { level: 1 }).textContent).toBe("候选窗口");
  expect(content.scrollTop).toBe(0);
});

test.each(["undo", "clear", "next stroke", "host replacement"])(
  "handwriting ignores delayed recognition after %s",
  async (action) => {
    let resolve!: (result: { candidates: string[] }) => void;
    const recognizeHandwriting = vi.fn(
      () =>
        new Promise<{ candidates: string[] }>((done) => {
          resolve = done;
        }),
    );
    const client = { close: vi.fn().mockResolvedValue(undefined), recognizeHandwriting };
    const panel = render(<HandwritingPanel client={client} />);
    const canvas = screen.getByLabelText("手写画布");
    fireEvent.pointerDown(canvas, { isPrimary: true, clientX: 20, clientY: 20, pointerId: 1 });
    fireEvent.pointerMove(canvas, { clientX: 80, clientY: 80, pointerId: 1 });
    fireEvent.pointerUp(canvas, { pointerId: 1 });
    expect(recognizeHandwriting).toHaveBeenCalledTimes(1);
    if (action === "undo") fireEvent.click(screen.getByRole("button", { name: /撤销/ }));
    if (action === "clear") fireEvent.click(screen.getByRole("button", { name: /重写/ }));
    if (action === "next stroke")
      fireEvent.pointerDown(canvas, { isPrimary: true, clientX: 30, clientY: 30, pointerId: 2 });
    if (action === "host replacement")
      panel.rerender(<HandwritingPanel client={{ close: client.close }} />);
    await act(async () => resolve({ candidates: ["fixture-stale"] }));
    expect(screen.queryByRole("button", { name: "fixture-stale" })).toBeNull();
    if (action === "next stroke") {
      fireEvent.pointerMove(canvas, { clientX: 90, clientY: 90, pointerId: 2 });
      fireEvent.pointerUp(canvas, { pointerId: 2 });
      await act(async () => resolve({ candidates: ["fixture-current"] }));
      expect(screen.getByRole("button", { name: "fixture-current" })).toBeDefined();
    }
  },
);

test("handwriting matches Windows candidate priority, uniqueness, and limit", async () => {
  const recognizeHandwriting = vi.fn().mockResolvedValue({
    candidates: [
      "water",
      "水",
      "water",
      "永",
      "A",
      "木",
      "B",
      "本",
      "C",
      "未",
      "D",
      "末",
      "E",
      "术",
      "F",
      "札",
      "G",
      "正",
      "H",
    ],
  });
  render(<HandwritingPanel client={{ close: vi.fn(), recognizeHandwriting }} />);
  const canvas = screen.getByLabelText("手写画布");
  fireEvent.pointerDown(canvas, { isPrimary: true, clientX: 20, clientY: 20, pointerId: 1 });
  fireEvent.pointerMove(canvas, { clientX: 80, clientY: 80, pointerId: 1 });
  fireEvent.pointerUp(canvas, { clientX: 100, clientY: 100, pointerId: 1 });
  await screen.findByRole("button", { name: "水" });
  expect(
    within(screen.getByRole("group", { name: "识别候选" }))
      .getAllByRole("button")
      .map((button) => button.textContent),
  ).toEqual(["水", "永", "木", "本", "未", "末", "术", "札", "正", "water", "A", "B"]);
});

test("a host can open the settings window on the section its menu named", async () => {
  const client: SettingsClient = { load: async () => initial, save: vi.fn() };
  render(<SettingsPage client={client} initialPage="about" />);
  await settingsFormReady();
  expect(await screen.findByRole("heading", { name: /^(关于|关于水杉)$/ })).toBeDefined();
  // 「其他平台下载」在关于页里，不是单独的页面。
  expect(screen.getByRole("button", { name: "其他平台下载" })).toBeDefined();
  expect(screen.getByRole("button", { name: "历史版本" })).toBeDefined();
  cleanup();

  // 本版本没有的页面 id，以及这台宿主不提供的页面（桌面没有「社区」页），都落到默认页（导航第一页「输入」），而不是打开一个空页面。
  for (const id of ["not-a-page", "download", "helpcode", "community"]) {
    render(<SettingsPage client={client} initialPage={id} />);
    await settingsFormReady();
    expect(screen.getByRole("heading", { level: 1 }).textContent).toBe("输入");
    cleanup();
  }
});

test("a host that fixes the candidate page size and layout does not offer them", async () => {
  const client = (host?: HostCapabilities) => ({
    load: vi.fn().mockResolvedValue(initial),
    save: vi.fn(),
    host,
  });
  const { unmount } = render(
    <SettingsPage
      initialPage="appearance"
      client={client(
        testHost({
          platform: "ios",
          candidate_row_colors: true,
          fixed_candidate_page_size: 9,
          fixed_candidate_layout: "horizontal",
        }),
      )}
    />,
  );
  await settingsFormReady();
  expect(screen.queryByLabelText("每页候选项数量")).toBeNull();
  expect(screen.queryByLabelText("候选项排列方式")).toBeNull();
  unmount();

  render(<SettingsPage initialPage="appearance" client={client()} />);
  expect(await screen.findByLabelText("每页候选项数量", undefined, { timeout: 3000 })).toBeTruthy();
  expect(screen.getByLabelText("候选项排列方式")).toBeTruthy();
});

test("配置修复先备份原文档，修复后的修改仍会自动保存", async () => {
  const recovered: Snapshot = {
    ...initial,
    revision: 12,
    preferences: { ...initial.preferences, candidate_page_size: 7 },
  };
  const recoverPreferences = vi.fn().mockResolvedValue({
    snapshot: recovered,
    backupPath: "/Users/synthetic/Library/MSIME/preferences.json.corrupt-20260923-101500",
    salvaged: true,
  });
  const openPreferencesDirectory = vi.fn().mockResolvedValue(undefined);
  const client: SettingsClient = {
    host: testHost({ platform: "macos" }),
    load: vi.fn().mockRejectedValue({ code: "format" }),
    save: vi.fn(),
    recoverPreferences,
    openPreferencesDirectory,
  };
  render(<SettingsPage client={client} />);
  const alert = await screen.findByRole("alert");
  expect(alert.textContent).toContain("配置文件无法读取");

  // 取消确认不调用宿主修复。
  fireEvent.click(within(alert).getByRole("button", { name: "修复配置文件…" }));
  expect((await screen.findByRole("alertdialog")).textContent).toContain(
    "损坏的配置文件会先备份到同一目录",
  );
  await answerConfirm("cancel");
  expect(recoverPreferences).not.toHaveBeenCalled();

  fireEvent.click(within(alert).getByRole("button", { name: "修复配置文件…" }));
  await answerConfirm("confirm");
  expect(recoverPreferences).toHaveBeenCalledTimes(1);
  const notice = await screen.findByText(/配置文件已修复/);
  expect(notice.textContent).toContain("preferences.json.corrupt-20260923-101500");
  expect(screen.queryByRole("alert")).toBeNull();
  await settingsReady();

  fireEvent.click(within(notice).getByRole("button", { name: "在 Finder 中显示" }));
  expect(openPreferencesDirectory).toHaveBeenCalledTimes(1);

  vi.mocked(client.save).mockImplementation(async (revision, preferences) => ({
    ...recovered,
    revision: revision + 1,
    preferences,
  }));
  fireEvent.click(screen.getByRole("radio", { name: "五笔" }));
  saveSettingsNow();
  await waitFor(() => expect(client.save).toHaveBeenCalledOnce());
  expect(client.save).toHaveBeenCalledWith(
    recovered.revision,
    expect.objectContaining({ scheme: "wubi", candidate_page_size: 7 }),
  );
});

test("a host without a repair keeps the unreadable-document message alone", async () => {
  render(
    <SettingsPage
      client={{ load: vi.fn().mockRejectedValue({ code: "format" }), save: vi.fn() }}
    />,
  );
  const alert = await screen.findByRole("alert");
  expect(alert.textContent).toContain("配置文件无法读取");
  expect(within(alert).queryByRole("button")).toBeNull();
});

const pageGroupTitles = (page: HTMLElement) =>
  [...page.querySelectorAll("[data-group-title]")].map((node) => node.textContent ?? "");

// 屏幕键盘页：预览在它影响的尺寸滑块上方，工具栏从尺寸组拆出来，跳到主题的入口放在最后。
test("the screen-keyboard page puts the preview above the size controls", async () => {
  render(
    <SettingsPage
      initialPage="screen-keyboard"
      client={{
        load: vi.fn().mockResolvedValue(initial),
        save: vi.fn(),
        openScreenKeyboard: vi.fn().mockResolvedValue(undefined),
      }}
    />,
  );
  await settingsReady();
  const page = screen.getByRole("group", { name: "屏幕键盘" });
  expect(pageGroupTitles(page)).toEqual(["屏幕键盘", "尺寸", "工具栏", "外观"]);
  const keyboard = within(page).getByRole("region", { name: "屏幕键盘" });
  expect(within(keyboard).getByText("打开屏幕键盘")).toBeTruthy();
  expect(within(keyboard).getByLabelText("屏幕键盘预览")).toBeTruthy();
  expect(within(page).getByRole("region", { name: "工具栏" }).textContent).toContain(
    "顶部语音入口",
  );
  expect(within(page).getByRole("region", { name: "尺寸" }).textContent).not.toMatch(
    /Apple|Engine/,
  );
});

test("the screen-keyboard page offers no launch button the host cannot honour", async () => {
  render(
    <SettingsPage
      initialPage="screen-keyboard"
      client={{ load: vi.fn().mockResolvedValue(initial), save: vi.fn() }}
    />,
  );
  await settingsReady();
  const page = screen.getByRole("group", { name: "屏幕键盘" });
  expect(within(page).queryByText("打开屏幕键盘")).toBeNull();
  expect(within(page).getByLabelText("屏幕键盘预览")).toBeTruthy();
});

// 词库页：先是词库本身，再是导入导出，然后是词库信息和背单词入口，清除学习数据放在页末。
test("the dictionary page ends with the learning data reset", async () => {
  render(
    <SettingsPage
      initialPage="dictionary"
      client={{
        load: vi.fn().mockResolvedValue(initial),
        save: vi.fn(),
        resetLearnedData: vi.fn().mockResolvedValue(undefined),
        dictionary: {
          list: vi.fn().mockResolvedValue({ entries: [], has_more: false }),
          edit: vi.fn(),
          importPersonal: vi.fn(),
        },
        // 背单词入口只在宿主提供 vocabularyReview 时出现；这里提供它，好钉住「更多」在导入导出之后。
        vocabularyReview: {
          load: vi.fn(),
          answer: vi.fn(),
          setSettings: vi.fn(),
          reset: vi.fn(),
        },
        host: testHost({ platform: "windows" }),
      }}
    />,
  );
  await settingsReady();
  const page = screen.getByRole("group", { name: "词库" });
  const groups = pageGroupTitles(page);
  const expected = ["本地词库管理", "导入与导出", "更多", "学习数据"];
  expect(groups.filter((title) => expected.includes(title))).toEqual(expected);
  expect(groups.at(-1)).toBe("学习数据");
  // 词库本身在默认的「查词库」标签，导入导出到页末的学习数据都在「管理词库」标签。
  expect(within(page).getByRole("region", { name: "本地词库管理" }).textContent).not.toContain(
    "Engine",
  );
  selectDictionaryTab("管理词库");
  const transfer = within(page).getByRole("region", { name: "导入与导出" });
  expect(within(transfer).getByLabelText("本地词库文件格式")).toBeTruthy();
  expect(within(transfer).getByRole("group", { name: "个人词库文件" })).toBeTruthy();
});

// 清除学习数据只看宿主有没有提供这个动作，不再限于 macOS。
test.each(["windows", "linux"])("%s offers the learning data reset too", async (platform) => {
  render(
    <SettingsPage
      initialPage="dictionary"
      client={{
        load: vi.fn().mockResolvedValue(initial),
        save: vi.fn(),
        resetLearnedData: vi.fn().mockResolvedValue(undefined),
        dictionary: {} as never,
        host: testHost({ platform }),
      }}
    />,
  );
  await settingsReady();
  // 清除学习数据在词库页「管理词库」标签的页末。
  selectDictionaryTab("管理词库");
  await screen.findByRole("region", { name: "学习数据" });
  expect(screen.getByRole("button", { name: "清除全部学习数据" })).toBeTruthy();
});

test("a host without the reset has no learning data group", async () => {
  render(
    <SettingsPage
      initialPage="dictionary"
      client={{
        load: vi.fn().mockResolvedValue(initial),
        save: vi.fn(),
        dictionary: {} as never,
        host: testHost({ platform: "macos" }),
      }}
    />,
  );
  await settingsReady();
  // 先切到放学习数据的「管理词库」标签，否则这一组本来就被标签藏着，断言什么也证明不了。
  selectDictionaryTab("管理词库");
  expect(screen.queryByRole("region", { name: "学习数据" })).toBeNull();
});

// AI 辅助页用和其他页一样的分组：服务 → 联想 → 提示词 → 测试工具，接口地址收在「更多选项」里，提示词只显示所选槽位的一段。
test("the AI page is grouped like the other pages", async () => {
  render(
    <SettingsPage
      initialPage="ai"
      client={{
        load: vi.fn().mockResolvedValue({
          ...initial,
          preferences: {
            ...initial.preferences,
            ai_assistant: {
              enabled: true,
              provider: "deepseek",
              model: "deepseek-v4-flash",
              endpoint: "https://api.deepseek.com/chat/completions",
              candidate_limit: 3,
              token: "",
              tokens: {},
              prompt_id: "custom_2",
              prompt_custom_1: "",
              prompt_custom_2: "second",
              prompt_custom_3: "",
            },
          },
        }),
        save: vi.fn(),
        aiAssistant: { models: vi.fn(), complete: vi.fn() } as never,
        host: testHost({ platform: "windows" }),
      }}
    />,
  );
  await settingsReady();
  const page = screen.getByRole("group", { name: "AI 辅助" });
  expect(page.querySelector(".section")).toBeNull();
  // 桌面没有润色测试，服务配置直接可见，提示词单独折叠。Windows 固定候选数量，不出现「联想」组；
  // 桌面宿主自己发请求，「网络」组给出代理设置。
  expect(pageGroupTitles(page)).toEqual(["服务", "网络"]);
  const endpoint = within(page).getByLabelText("AI 接口地址");
  expect(endpoint.closest("details")).toBeNull();
  const prompt = within(page).getByLabelText("AI 联想自定义提示词") as HTMLTextAreaElement;
  expect(prompt.value).toBe("second");
  expect(prompt.closest("details")!.open).toBe(false);
  expect(prompt.closest("details")!.querySelector("summary")!.textContent).toContain(
    "自定义提示词",
  );
  expect(within(page).getByRole("button", { name: "获取模型列表" }).closest("details")).toBeNull();
  expect(within(page).queryByRole("button", { name: "发送并润色" })).toBeNull();
});

test.each(["macos", "windows", "linux", "harmony"])(
  "the %s AI page has no candidate count, which the host fixes at three",
  async (platform) => {
    render(
      <SettingsPage
        initialPage="ai"
        client={{
          load: vi.fn().mockResolvedValue(initial),
          save: vi.fn(),
          aiAssistant: { fetchModels: vi.fn(), test: vi.fn() },
          // 鸿蒙按 AI 生成类资质到位、总闸打开时的样子报 `ai_generation`，测的是那时重新出现的 AI 页。
          host: testHost({ platform, ai_generation: true }),
        }}
      />,
    );
    await settingsReady();
    const page = screen.getByRole("group", { name: "AI 辅助" });
    expect(within(page).queryByRole("region", { name: "联想" })).toBeNull();
    expect(within(page).queryByLabelText("AI 候选数量")).toBeNull();
  },
);

test("the macOS AI page shows the service and network groups", async () => {
  render(
    <SettingsPage
      initialPage="ai"
      client={{
        load: vi.fn().mockResolvedValue(initial),
        save: vi.fn(),
        aiAssistant: { fetchModels: vi.fn(), test: vi.fn() },
        host: testHost({ platform: "macos" }),
      }}
    />,
  );
  await settingsReady();
  const page = screen.getByRole("group", { name: "AI 辅助" });
  expect(pageGroupTitles(page)).toEqual(["服务", "网络"]);
  expect(within(page).queryByRole("button", { name: "发送并润色" })).toBeNull();
});

// Android 这一轮没有固定 AI 候选数量，仍按偏好，所以「联想」组和「候选数量」照旧。
test("the Android AI page still offers the candidate count", async () => {
  render(
    <SettingsPage
      initialPage="ai"
      client={{
        load: vi.fn().mockResolvedValue(initial),
        save: vi.fn(),
        aiAssistant: { fetchModels: vi.fn(), test: vi.fn() },
        host: testHost({ platform: "android" }),
      }}
    />,
  );
  await settingsReady();
  const page = screen.getByRole("group", { name: "AI 辅助" });
  expect(within(page).getByRole("region", { name: "联想" }).textContent).toContain("候选数量");
});

test("macOS 从输入法菜单进入云词库，设置页不提供重复入口", async () => {
  const openCloudDictionary = vi.fn();
  render(
    <SettingsPage
      initialPage="dictionary"
      client={{
        load: vi.fn().mockResolvedValue(initial),
        save: vi.fn(),
        openCloudDictionary,
        host: testHost({ platform: "macos" }),
      }}
    />,
  );
  await settingsReady();
  expect(screen.queryByRole("button", { name: "打开云词库" })).toBeNull();
  expect(screen.queryByRole("region", { name: "云词库" })).toBeNull();
  expect(openCloudDictionary).not.toHaveBeenCalled();
});

test("共享设置回显已存原生双拼值但不新增选择入口", async () => {
  const snapshot: Snapshot = {
    ...initial,
    preferences: { ...initial.preferences, scheme: "shuangpin", shuangpin_profile: "sogou" },
  };
  const save = vi.fn(async (revision: number, preferences: Snapshot["preferences"]) => ({
    ...snapshot,
    revision: revision + 1,
    preferences,
  }));
  render(<SettingsPage client={{ load: async () => snapshot, save }} />);
  await openInputSettings();
  const profile = screen.getByRole("combobox", { name: "双拼方案" }) as HTMLSelectElement;
  expect(profile.value).toBe("sogou");
  expect(
    (within(profile).getByRole("option", { name: "搜狗双拼" }) as HTMLOptionElement).disabled,
  ).toBe(true);
  expect(within(profile).queryByRole("option", { name: "加加双拼" })).toBeNull();
  fireEvent.click(screen.getByRole("radio", { name: "全拼" }));
  saveSettingsNow();
  await screen.findByText("已保存");
  expect(save).toHaveBeenCalledWith(7, expect.objectContaining({ shuangpin_profile: "sogou" }));
});

test("共享触屏设置保留原生已启用双拼而不提供其余新方案", async () => {
  const snapshot: Snapshot = {
    ...initial,
    preferences: {
      ...initial.preferences,
      scheme: "shuangpin",
      shuangpin_profile: "sogou",
      touch_keyboard_schemes: { enabled: ["quanpin", "sogou"], selected: "sogou" },
    },
  };
  render(
    <SettingsPage
      client={{ load: async () => snapshot, save: vi.fn(), touchKeyboardSchemes: true }}
    />,
  );
  await openInputSettings();
  expect(
    screen.getByRole("button", { name: "设为当前输入方案 搜狗双拼" }).getAttribute("aria-pressed"),
  ).toBe("true");
  expect(screen.queryByRole("switch", { name: "显示输入方案 加加双拼" })).toBeNull();
});
