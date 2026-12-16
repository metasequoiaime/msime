// @vitest-environment jsdom
import { afterEach, expect, test, vi } from "vitest";
import { act, cleanup, fireEvent, render, screen, within } from "@testing-library/react";
import type { ReactNode } from "react";
import type { NavigationPreferences, Preferences, WordCharacterPreferences } from "@msime/ui";
import { ToastProvider } from "../../../../packages/ui/src/core/toast";
import { CandidateFontSizeSliderRow } from "../../../../packages/ui/src/settings/candidate-sizing-section";
import {
  NavigationSection,
  defaultNavigation,
} from "../../../../packages/ui/src/settings/navigation-section";
import { AppearanceSettingsPage } from "../../../../packages/ui/src/settings/pages/appearance-page";
import { ShortcutSettingsPage } from "../../../../packages/ui/src/settings/pages/shortcuts-page";
import { SettingsLanguageContext } from "../../../../packages/ui/src/settings/settings-language";
import {
  defaultKeybindings,
  defaultNumberRowSelection,
} from "../../../../packages/ui/src/settings/keybinding-defaults";
import {
  SettingsFormContext,
  type SettingsFormModel,
} from "../../../../packages/ui/src/settings/settings-form-context";
import {
  ShortcutsSettingsSection,
  type ShortcutsSettingsSectionProps,
} from "../../../../packages/ui/src/settings/shortcuts-settings-section";

afterEach(() => {
  cleanup();
  vi.useRealTimers();
});

const navigation: NavigationPreferences = {
  minus_equal: true,
  comma_period: true,
  brackets: false,
  tab: true,
  page_up_down: true,
  arrows: true,
};
const wordCharacter: WordCharacterPreferences = { enabled: true, keys: "brackets" };

function groupTitled(name: string): HTMLElement {
  return screen.getByRole("region", { name });
}

// ---- 候选栏 ----

test("the HarmonyOS phone's paging keys use the design's labels in a two-column grid named only for screen readers", () => {
  const onChange = vi.fn();
  render(
    <NavigationSection
      navigation={{ ...navigation, mouse_wheel: true }}
      wordCharacter={wordCharacter}
      linux={false}
      harmonyPhone
      // HarmonyOS 把 Tab 和 PageUp/PageDown 固定为开（HostCapabilities.tab_page_paging_switches 为假），网格里只剩五项。
      tabPageSwitches={false}
      onChange={onChange}
    />,
  );

  const legend = screen.getByText("外接键盘翻页键");
  expect(legend.tagName).toBe("LEGEND");
  expect(legend.hasAttribute("data-row-title")).toBe(true);
  // 外面的「翻页」组标题已经说明了这些是什么，legend 不再画成一行重复它。
  expect(legend.closest("div")?.className).toContain("[&_legend]:sr-only");
  expect(screen.getAllByRole("checkbox").map((box) => box.closest("label")?.textContent)).toEqual([
    "- / =",
    "，/ 。",
    "[ / ]",
    "↑ / ↓",
    "← / →",
  ]);
  expect(
    screen.getByText("Shift+Tab / Tab 和 PageUp / PageDown 在候选栏显示时始终翻页"),
  ).toBeTruthy();
  expect(screen.queryByText(/鼠标滚轮/)).toBeNull();
  expect(screen.getByRole("checkbox", { name: "↑ / ↓" })).toHaveProperty("checked", true);
  // 旧文档缺少左右键开关时，按默认开启显示。
  expect(screen.getByRole("checkbox", { name: "← / →" })).toHaveProperty("checked", true);

  // 打开以词定字正在使用的那对按键时，仍会把它让出去，与「输入」页一致。
  fireEvent.click(screen.getByRole("checkbox", { name: "[ / ]" }));
  expect(onChange).toHaveBeenCalledWith({
    navigation: { ...navigation, mouse_wheel: true, brackets: true },
    wordCharacter: { enabled: false, keys: "brackets" },
  });
});

test("the desktop paging list keeps its labels and the mouse wheel", () => {
  render(
    <NavigationSection
      navigation={navigation}
      wordCharacter={wordCharacter}
      linux={false}
      onChange={vi.fn()}
    />,
  );

  expect(screen.getByText("翻页方式")).toBeTruthy();
  expect(screen.getByRole("checkbox", { name: ", / ." })).toBeTruthy();
  expect(screen.getByRole("checkbox", { name: "鼠标滚轮（候选窗口支持时翻页）" })).toBeTruthy();
});

test("the 候选字号 slider shows a stored size outside 14–24 at the nearest end without writing it", () => {
  const onChange = vi.fn();
  const { rerender } = render(
    <CandidateFontSizeSliderRow preferences={{ candidate_font_size: 30 }} onChange={onChange} />,
  );

  const slider = screen.getByRole("slider", { name: "候选字号" });
  expect(slider.getAttribute("min")).toBe("14");
  expect(slider.getAttribute("max")).toBe("24");
  expect(slider.getAttribute("step")).toBe("1");
  expect(slider).toHaveProperty("value", "24");
  expect(screen.getByText("24px")).toBeTruthy();

  rerender(
    <CandidateFontSizeSliderRow preferences={{ candidate_font_size: 12 }} onChange={onChange} />,
  );
  expect(screen.getByRole("slider", { name: "候选字号" })).toHaveProperty("value", "14");
  expect(onChange).not.toHaveBeenCalled();

  fireEvent.change(screen.getByRole("slider", { name: "候选字号" }), { target: { value: "20" } });
  expect(onChange).toHaveBeenCalledWith({ candidate_font_size: 20 });
});

function appearanceForm(setDraft = vi.fn(), showCandidateWindowScale = false): SettingsFormModel {
  const draft = {
    scheme: "quanpin",
    candidate_page_size: 5,
    candidate_font_size: 18,
    navigation,
  } as unknown as Preferences;
  return {
    client: { listFontFamilies: vi.fn(async () => []) },
    host: { platform: "harmony", fixed_candidate_layout: "horizontal" },
    harmonyPlatform: true,
    mobilePlatform: true,
    settingsPlatform: "harmony",
    showCandidateFontControls: true,
    showCandidatePreeditFont: true,
    showCandidateEnglishFont: true,
    showShuangpinPreedit: true,
    showCandidateFollowCursor: false,
    showCandidateWindowScale,
    showCandidateWindowOpacity: false,
    showCandidateCornerRadius: false,
    snapshot: undefined,
    draft,
    setDraft,
    busy: false,
    page: "appearance",
    mobileKeyboardFeedback: undefined,
    mobileKeyboardFeedbackBusy: false,
    saveMobileKeyboardFeedback: vi.fn(),
    selectPage: vi.fn(),
    wordCharacter,
  } as unknown as SettingsFormModel;
}

test("the HarmonyOS phone 候选栏 page has only the 候选栏 group, with the rest under 更多选项", () => {
  const setDraft = vi.fn();
  render(
    <SettingsFormContext.Provider value={appearanceForm(setDraft)}>
      <div data-platform="harmony">
        <AppearanceSettingsPage />
      </div>
    </SettingsFormContext.Provider>,
  );

  expect(
    Array.from(document.querySelectorAll("[data-group-title]")).map((node) => node.textContent),
  ).toEqual(["候选栏"]);
  // 外接键盘的翻页键在「外接键盘快捷键」页，不在这里。
  expect(screen.queryByText("外接键盘翻页键")).toBeNull();
  // 没有预览、没有主题链接、没有每页数量行（手机候选条从不读取它），也没有「候选栏高度」和「翻页按钮」。
  expect(screen.queryByText("皮肤、颜色与明暗")).toBeNull();
  expect(screen.queryByText("每页候选项数量")).toBeNull();
  expect(screen.queryByText("候选栏高度")).toBeNull();
  expect(screen.queryByText("翻页按钮")).toBeNull();

  const candidate = groupTitled("候选栏");
  expect(within(candidate).getByRole("slider", { name: "候选字号" })).toHaveProperty("value", "18");
  const more = candidate.querySelector("details");
  expect(more).not.toBeNull();
  for (const title of ["候选字体", "预编辑字号"]) {
    expect(screen.getByText(title).closest("details")).toBe(more);
  }
  // 触屏键盘把拼写写进输入框、候选栏不画它，没有「候选栏预编辑」和「行内预编辑」。
  expect(screen.queryByText("候选栏预编辑")).toBeNull();
  expect(screen.queryByText("行内预编辑")).toBeNull();
});

// #10137：手机和平板的设置桥按设备形态声明 `candidate_window_scale` 时，「候选栏大小」紧跟候选字号，不收在「更多选项」里，与 Android、iOS 一样。
test("the HarmonyOS phone 候选栏 group offers 候选栏大小 right after the font size", () => {
  render(
    <SettingsFormContext.Provider value={appearanceForm(vi.fn(), true)}>
      <div data-platform="harmony">
        <AppearanceSettingsPage />
      </div>
    </SettingsFormContext.Provider>,
  );
  const candidate = groupTitled("候选栏");
  const scale = within(candidate).getByRole("slider", { name: "候选栏大小" });
  expect(scale.closest("details")).toBeNull();
  expect(scale.getAttribute("min")).toBe("50");
  expect(scale.getAttribute("max")).toBe("200");
  const all = within(candidate).getAllByRole("slider");
  expect(all.indexOf(scale)).toBe(
    all.indexOf(within(candidate).getByRole("slider", { name: "候选字号" })) + 1,
  );
  expect(screen.queryByRole("slider", { name: "整体大小" })).toBeNull();
});

// #10740：手机候选条只照画自定义主题的候选选中文字色，主题页（只有网格）不给取色器，所以这一行在候选栏页；其余候选取色器不出现。
test("the HarmonyOS phone 候选栏 group offers only the 候选选中文字色 picker, and picking selects the custom theme", () => {
  let draft = {
    scheme: "quanpin",
    candidate_page_size: 5,
    candidate_font_size: 18,
    navigation,
    global_theme: "spring",
  } as unknown as Preferences;
  const setDraft = vi.fn((update: (current: Preferences) => Preferences) => {
    draft = update(draft);
  });
  render(
    <SettingsFormContext.Provider value={appearanceForm(setDraft)}>
      <div data-platform="harmony">
        <AppearanceSettingsPage />
      </div>
    </SettingsFormContext.Provider>,
  );
  const candidate = groupTitled("候选栏");
  const picker = within(candidate).getByLabelText("候选选中文字色") as HTMLInputElement;
  expect(picker.type).toBe("color");
  expect(picker.closest("details")).toBeNull();
  expect(
    within(candidate)
      .getByRole("button", { name: "候选选中文字色跟随主题" })
      .getAttribute("aria-pressed"),
  ).toBe("true");
  for (const other of ["候选文字颜色", "候选强调色", "候选选中色", "候选表面色", "候选编号颜色"]) {
    expect(screen.queryByLabelText(other)).toBeNull();
  }

  fireEvent.change(picker, { target: { value: "#7b3fbf" } });
  expect(draft.global_theme).toBe("custom");
  expect(draft.custom_theme?.base).toBe("spring");
  expect(draft.custom_theme?.candidate_colors?.selected_text).toBe("#7b3fbf");
});

// #10740：选了内置主题时取色器不作用于候选条，这一行按跟随主题显示，存着的值不被清掉。
test("the HarmonyOS phone 候选选中文字色 row follows the theme when the custom theme is not selected", () => {
  let draft = {
    scheme: "quanpin",
    candidate_page_size: 5,
    candidate_font_size: 18,
    navigation,
    global_theme: "spring",
    custom_theme: { base: "spring", candidate_colors: { selected_text: "#7b3fbf" } },
  } as unknown as Preferences;
  const setDraft = vi.fn((update: (current: Preferences) => Preferences) => {
    draft = update(draft);
  });
  render(
    <SettingsFormContext.Provider value={{ ...appearanceForm(setDraft), draft }}>
      <div data-platform="harmony">
        <AppearanceSettingsPage />
      </div>
    </SettingsFormContext.Provider>,
  );
  const candidate = groupTitled("候选栏");
  const picker = within(candidate).getByLabelText("候选选中文字色") as HTMLInputElement;
  expect(picker.value).not.toBe("#7b3fbf");
  const reset = within(candidate).getByRole("button", { name: "候选选中文字色跟随主题" });
  expect(reset.getAttribute("aria-pressed")).toBe("true");
  fireEvent.click(reset);
  expect(draft.custom_theme?.candidate_colors?.selected_text).toBe("#7b3fbf");
});

// ---- 外接键盘快捷键 ----

function shortcuts(
  overrides: Partial<ShortcutsSettingsSectionProps> = {},
  wrap: (node: ReactNode) => ReactNode = (node) => node,
) {
  const props: ShortcutsSettingsSectionProps = {
    disabled: false,
    hidden: false,
    mobile: true,
    keybindings: { ...defaultKeybindings },
    onKeybindingsChange: vi.fn(),
    showModeSwitchShortcuts: true,
    macos: false,
    linux: false,
    showFullwidthChord: false,
    fullwidthChord: "Alt+Shift+H",
    windows: false,
    navigation,
    wordCharacter,
    numberRowSelection: true,
    showNumberRowSelection: true,
    onNumberRowSelectionChange: vi.fn(),
    showPanelShortcuts: false,
    harmony: true,
    ...overrides,
  };
  render(wrap(<ShortcutsSettingsSection {...props} />));
  return props;
}

test("the HarmonyOS phone shortcuts page has no intro or notes and offers only the chords the keyboard routes", () => {
  shortcuts();

  expect(
    Array.from(document.querySelectorAll("[data-group-title]")).map((node) => node.textContent),
  ).toEqual(["通用", "候选", "按键速查"]);
  expect(screen.queryByText(/输入法快捷键仅在/)).toBeNull();
  expect(screen.queryByText("输入和选取候选词时使用")).toBeNull();
  expect(screen.queryByText(/在当前输入上下文中切换中英文模式/)).toBeNull();

  const language = screen.getByRole("combobox", { name: "中/英文切换" });
  expect(Array.from((language as HTMLSelectElement).options).map((option) => option.text)).toEqual([
    "Shift",
    "Ctrl",
    "Ctrl + Alt + Space",
    "无",
  ]);
  const characterSet = screen.getByRole("combobox", { name: "简繁切换" });
  expect(
    Array.from((characterSet as HTMLSelectElement).options).map((option) => option.text),
  ).toEqual(["Ctrl + Shift + F", "无"]);
  for (const unrouted of [
    /CapsLock/,
    /全角/,
    /标点切换/,
    /打开设置/,
    /第二、三候选/,
    /Tab 键在候选间移动/,
  ]) {
    expect(screen.queryByText(unrouted)).toBeNull();
  }

  // 速查行仍在，折叠在「按键速查」下。
  const reference = groupTitled("按键速查");
  expect(within(reference).getByText("编辑输入串").closest("details")).not.toBeNull();
});

test("the HarmonyOS phone shortcut selects write the routed bindings", () => {
  const props = shortcuts();

  fireEvent.change(screen.getByRole("combobox", { name: "中/英文切换" }), {
    target: { value: "none" },
  });
  expect(props.onKeybindingsChange).toHaveBeenLastCalledWith({
    switch_language_shift: false,
    switch_language_ctrl: false,
    switch_language_ctrl_alt_space: false,
  });

  fireEvent.change(screen.getByRole("combobox", { name: "中/英文切换" }), {
    target: { value: "ctrl" },
  });
  expect(props.onKeybindingsChange).toHaveBeenLastCalledWith({
    switch_language_shift: false,
    switch_language_ctrl: true,
    switch_language_ctrl_alt_space: false,
  });

  fireEvent.change(screen.getByRole("combobox", { name: "简繁切换" }), {
    target: { value: "none" },
  });
  expect(props.onKeybindingsChange).toHaveBeenLastCalledWith({
    toggle_character_set_ctrl_shift_f: false,
  });
});

test("the HarmonyOS phone shortcut selects show the stored choice", () => {
  shortcuts({
    keybindings: {
      ...defaultKeybindings,
      switch_language_shift: false,
      switch_language_ctrl: false,
      switch_language_ctrl_alt_space: false,
      toggle_character_set_ctrl_shift_f: false,
    },
  });

  expect(screen.getByRole("combobox", { name: "中/英文切换" })).toHaveProperty("value", "none");
  expect(screen.getByRole("combobox", { name: "简繁切换" })).toHaveProperty("value", "none");
});

test("恢复默认 sits alone at the end of the page, writes the default bindings, number-row selection and paging keys, and confirms with a toast", () => {
  vi.useFakeTimers();
  const props = shortcuts(
    { numberRowSelection: false, paging: <span>翻页键</span>, onRestorePaging: vi.fn() },
    (node) => <ToastProvider>{node}</ToastProvider>,
  );

  const candidate = groupTitled("候选");
  expect(within(candidate).getByRole("switch", { name: "数字键选词" })).toHaveProperty(
    "checked",
    false,
  );
  // 恢复的是整页，所以不在「候选」或其他任何一组里，而是最后一组。
  expect(within(candidate).queryByRole("button", { name: "恢复默认" })).toBeNull();
  const restore = screen.getByRole("button", { name: "恢复默认" });
  const groups = Array.from(document.querySelectorAll("section"));
  expect(restore.closest("section")).toBe(groups.at(-1));
  expect(restore.closest("section")?.querySelector("[data-group-title]")).toBeNull();
  fireEvent.click(restore);

  expect(props.onKeybindingsChange).toHaveBeenCalledWith(defaultKeybindings);
  expect(props.onNumberRowSelectionChange).toHaveBeenCalledWith(defaultNumberRowSelection);
  expect(props.onRestorePaging).toHaveBeenCalledOnce();
  expect(defaultNumberRowSelection).toBe(true);
  expect(screen.getByRole("status").textContent).toBe("已恢复默认快捷键");
  act(() => {
    vi.advanceTimersByTime(1600);
  });
  expect(screen.getByRole("status").textContent).toBe("");
});

test("HarmonyOS 2in1 keeps the desktop shortcuts page", () => {
  shortcuts({ mobile: false });

  expect(screen.getByText(/输入法快捷键仅在/)).toBeTruthy();
  expect(groupTitled("输入模式切换")).toBeTruthy();
  expect(groupTitled("候选操作")).toBeTruthy();
  expect(screen.queryByRole("button", { name: "恢复默认" })).toBeNull();
  expect(screen.getByRole("switch", { name: /Ctrl\+Shift\+F 切换繁体输出/ })).toBeTruthy();
});

test("英语二合一速查保留宿主提供的按键和原中英文切换字段", () => {
  const props = shortcuts({ mobile: false }, (node) => (
    <SettingsLanguageContext.Provider value="en">{node}</SettingsLanguageContext.Provider>
  ));
  const language = screen.getByRole("combobox", { name: "Switch between Chinese and English" });
  expect(within(language).getByRole("option", { name: "Tap Ctrl" })).toHaveProperty(
    "value",
    "ctrl",
  );
  fireEvent.change(language, { target: { value: "ctrl" } });
  expect(props.onKeybindingsChange).toHaveBeenCalledExactlyOnceWith({
    switch_language_shift: false,
    switch_language_ctrl: true,
    switch_language_ctrl_alt_space: false,
  });
  fireEvent.click(screen.getByRole("tab", { name: "Shortcut reference" }));
  const reference = screen.getByRole("tabpanel", { name: "Shortcut reference" });
  expect(within(reference).getByText("Select a candidate")).toBeTruthy();
  expect(within(reference).getByText("Space or 1–9")).toBeTruthy();
  expect(within(reference).getByText("Shift+Tab / Tab")).toBeTruthy();
  expect(within(reference).getByText("Page Up / Page Down")).toBeTruthy();
  expect(within(reference).getByText("Home / End")).toBeTruthy();
  expect(props.onNumberRowSelectionChange).not.toHaveBeenCalled();
});

test("the HarmonyOS phone shortcuts page carries the external keyboard paging keys between 候选 and 按键速查", () => {
  shortcuts({
    paging: (
      <NavigationSection
        navigation={navigation}
        wordCharacter={wordCharacter}
        linux={false}
        harmonyPhone
        onChange={vi.fn()}
      />
    ),
  });

  expect(
    Array.from(document.querySelectorAll("[data-group-title]")).map((node) => node.textContent),
  ).toEqual(["通用", "候选", "翻页", "按键速查"]);
  expect(within(groupTitled("翻页")).getByText("外接键盘翻页键")).toBeTruthy();
});

test("only the HarmonyOS phone shows a paging group on the shortcuts page", () => {
  shortcuts({ harmony: false, paging: <span>翻页键</span> });
  expect(screen.queryByText("翻页键")).toBeNull();
});

function renderShortcutsPage(setDraft = vi.fn(), overrides: Partial<SettingsFormModel> = {}) {
  render(
    <SettingsFormContext.Provider
      value={
        {
          ...appearanceForm(setDraft),
          page: "shortcuts",
          keybindings: { ...defaultKeybindings },
          showModeSwitchShortcuts: true,
          showNumberRowSelection: true,
          showPanelShortcuts: false,
          fullwidthChord: "Alt+Shift+H",
          ...overrides,
        } as unknown as SettingsFormModel
      }
    >
      <ToastProvider>
        <ShortcutSettingsPage />
      </ToastProvider>
    </SettingsFormContext.Provider>,
  );
}

test("the HarmonyOS phone 外接键盘快捷键 page writes the paging keys it shows", () => {
  const setDraft = vi.fn();
  renderShortcutsPage(setDraft, { showTabPagePagingSwitches: false });

  const paging = groupTitled("翻页");
  // Tab 和 PageUp/PageDown 固定开启，这一页不再列出它们。
  expect(within(paging).queryByRole("checkbox", { name: "Shift+Tab / Tab" })).toBeNull();
  expect(within(paging).queryByRole("checkbox", { name: "PgUp / PgDn" })).toBeNull();
  fireEvent.click(within(paging).getByRole("checkbox", { name: "↑ / ↓" }));
  const update = setDraft.mock.calls.at(-1)?.[0] as (current: Preferences) => Preferences;
  expect(update({ navigation } as Preferences).navigation).toEqual({
    ...navigation,
    left_right: true,
    arrows: false,
  });
});

test("恢复默认 on the HarmonyOS phone 外接键盘快捷键 page also restores the paging keys", () => {
  const setDraft = vi.fn();
  renderShortcutsPage(setDraft);

  fireEvent.click(screen.getByRole("button", { name: "恢复默认" }));
  const updates = setDraft.mock.calls.map(
    ([update]) => update as (current: Preferences) => Preferences,
  );
  const restored = updates.reduce((current, update) => update(current), {
    navigation: { ...navigation, page_up_down: false, brackets: true },
    word_character: wordCharacter,
  } as Preferences);
  expect(restored.navigation).toEqual(defaultNavigation);
  // 以词定字用的是默认不翻页的 [ / ]，不用让出来，也不写它。
  expect(restored.word_character).toEqual(wordCharacter);
});

test("恢复默认 releases 以词定字 when it holds a pair the default paging keys take", () => {
  const setDraft = vi.fn();
  const holdingMinusEqual: WordCharacterPreferences = { enabled: true, keys: "minus_equal" };
  renderShortcutsPage(setDraft, { wordCharacter: holdingMinusEqual });

  fireEvent.click(screen.getByRole("button", { name: "恢复默认" }));
  const restored = setDraft.mock.calls
    .map(([update]) => update as (current: Preferences) => Preferences)
    .reduce((current, update) => update(current), {
      navigation: { ...navigation, minus_equal: false },
      word_character: holdingMinusEqual,
    } as Preferences);
  expect(restored.navigation).toEqual(defaultNavigation);
  expect(restored.word_character).toEqual({ enabled: false, keys: "minus_equal" });
});
