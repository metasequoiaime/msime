// @vitest-environment jsdom
import { afterEach, expect, test, vi } from "vitest";
import { act, cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { SettingsPage, type Snapshot } from "@msime/ui";
import { normalizeFontCatalog } from "../../../../packages/ui/src/candidate/font-catalog";
import { CandidateFontControls } from "../../../../packages/ui/src/candidate/candidate-font-controls";
import { testHost } from "../support/host";
afterEach(cleanup);
const initial: Snapshot = {
  format_version: 1,
  revision: 1,
  preferences: {
    scheme: "quanpin",
    shuangpin_profile: "xiaohe",
    candidate_page_size: 6,
    learning: true,
    chinese_punctuation: true,
  },
};

test("font catalogs are bounded, validated and deduplicated", () => {
  expect(normalizeFontCatalog(["Beta", "Alpha", "Alpha"])).toEqual(["Alpha", "Beta"]);
  for (const value of [null, {}, [""], [12], ["字".repeat(43)], Array(16385).fill("Font")])
    expect(() => normalizeFontCatalog(value)).toThrow("invalid font catalog");
});
test("search loads once and selects with keyboard without saving", async () => {
  const listFontFamilies = vi.fn().mockResolvedValue(["Alpha", "Beta", "示例字体"]),
    save = vi.fn();
  render(
    <SettingsPage
      initialPage="appearance"
      client={{ load: async () => initial, save, listFontFamilies }}
    />,
  );
  fireEvent.click(await screen.findByRole("tab", { name: "字体与大小" }));
  // 字体框在「候选字体」选「自定义…」后才出现。
  fireEvent.click(await screen.findByRole("radio", { name: "自定义…" }));
  const primary = await screen.findByLabelText("主字体");
  expect(listFontFamilies).not.toHaveBeenCalled();
  fireEvent.focus(primary);
  await screen.findByRole("option", { name: "Alpha" });
  fireEvent.change(primary, { target: { value: "bet" } });
  expect(
    within(screen.getByRole("listbox", { name: "主字体可用字体" })).getAllByRole("option"),
  ).toHaveLength(1);
  fireEvent.keyDown(primary, { key: "ArrowDown" });
  fireEvent.keyDown(primary, { key: "Enter" });
  expect((primary as HTMLInputElement).value).toBe("Beta");
  expect(save).not.toHaveBeenCalled();
  expect(primary.getAttribute("aria-expanded")).toBe("false");
  fireEvent.focus(primary);
  await screen.findByRole("option", { name: "Beta" });
  expect(listFontFamilies).toHaveBeenCalledTimes(1);
  fireEvent.keyDown(primary, { key: "Escape" });
  expect(primary.getAttribute("aria-expanded")).toBe("false");
});
test("替换字体读取器后，旧请求的迟到结果不能重新出现", async () => {
  let resolve!: (fonts: string[]) => void;
  const old = () =>
    new Promise<string[]>((done) => {
      resolve = done;
    });
  const value = { candidate_font_family: "" };
  const onChange = vi.fn();
  const view = render(<CandidateFontControls value={value} onChange={onChange} readFonts={old} />);
  fireEvent.focus(await screen.findByLabelText("主字体"));
  expect(screen.getByText("正在读取字体列表。")).toBeDefined();
  const next = vi.fn().mockResolvedValue(["New font"]);
  view.rerender(<CandidateFontControls value={value} onChange={onChange} readFonts={next} />);
  await screen.findByRole("option", { name: "New font" });
  await act(async () => resolve(["Stale font"]));
  expect(screen.getByRole("option", { name: "New font" })).toBeDefined();
  expect(screen.queryByRole("option", { name: "Stale font" })).toBeNull();
});
test("failed catalog retries while allowing manual font entry", async () => {
  const listFontFamilies = vi
    .fn()
    .mockRejectedValueOnce(Error("synthetic failure"))
    .mockResolvedValue([]);
  render(
    <SettingsPage
      initialPage="appearance"
      client={{ load: async () => initial, save: vi.fn(), listFontFamilies }}
    />,
  );
  fireEvent.click(await screen.findByRole("tab", { name: "字体与大小" }));
  // 字体框在「候选字体」选「自定义…」后才出现。
  fireEvent.click(await screen.findByRole("radio", { name: "自定义…" }));
  const input = await screen.findByLabelText("主字体");
  fireEvent.focus(input);
  await screen.findByText(/读取字体列表失败/);
  fireEvent.change(input, { target: { value: "手动字体" } });
  expect((input as HTMLInputElement).value).toBe("手动字体");
  fireEvent.click(screen.getByRole("button", { name: "刷新字体列表" }));
  await waitFor(() => expect(listFontFamilies).toHaveBeenCalledTimes(2));
  await screen.findByText("系统字体列表为空，可手动输入。");
});

test("disables the font catalog refresh while loading", async () => {
  let finish!: (fonts: string[]) => void;
  const listFontFamilies = vi.fn(() => new Promise<string[]>((resolve) => (finish = resolve)));
  render(
    <SettingsPage
      initialPage="appearance"
      client={{ load: async () => initial, save: vi.fn(), listFontFamilies }}
    />,
  );
  fireEvent.click(await screen.findByRole("tab", { name: "字体与大小" }));
  // 字体框在「候选字体」选「自定义…」后才出现。
  fireEvent.click(await screen.findByRole("radio", { name: "自定义…" }));
  const input = await screen.findByLabelText("主字体");
  fireEvent.focus(input);
  await screen.findByText("正在读取字体列表。");
  expect((screen.getByRole("button", { name: "刷新字体列表" }) as HTMLButtonElement).disabled).toBe(
    true,
  );
  await act(async () => finish(["示例字体"]));
});

test("large catalogs bound visible options without losing searchable entries", async () => {
  render(
    <SettingsPage
      initialPage="appearance"
      client={{
        load: async () => initial,
        save: vi.fn(),
        listFontFamilies: async () => Array.from({ length: 101 }, (_, i) => `Font${i}`),
      }}
    />,
  );
  fireEvent.click(await screen.findByRole("tab", { name: "字体与大小" }));
  // 字体框在「候选字体」选「自定义…」后才出现。
  fireEvent.click(await screen.findByRole("radio", { name: "自定义…" }));
  const input = await screen.findByLabelText("主字体");
  fireEvent.focus(input);
  await screen.findByText("显示前 100 项，请输入名称缩小范围。");
  const list = screen.getByRole("listbox", { name: "主字体可用字体" });
  expect(within(list).getAllByRole("option")).toHaveLength(100);
  fireEvent.change(input, { target: { value: "Font100" } });
  expect(within(list).getAllByRole("option")).toHaveLength(1);
});

// 主字体框收起时（选着预设），「字体与大小」里的英文字体框自己带着读取状态和刷新按钮，读取失败后仍能重试。
test("the English font field carries the catalog status and refresh while the main field is hidden", async () => {
  const listFontFamilies = vi
    .fn()
    .mockRejectedValueOnce(Error("synthetic failure"))
    .mockResolvedValue(["Alpha"]);
  render(
    <SettingsPage
      initialPage="appearance"
      client={{
        load: async () => initial,
        save: vi.fn(),
        listFontFamilies,
        host: testHost({ platform: "macos", candidate_font_controls: true }),
      }}
    />,
  );
  fireEvent.click(await screen.findByRole("tab", { name: "字体与大小" }));
  const english = await screen.findByLabelText("英文字体");
  expect(screen.queryByLabelText("主字体")).toBeNull();
  // 读取状态和刷新不再单独占一行。
  expect(screen.queryByText("系统字体列表")).toBeNull();
  fireEvent.focus(english);
  await screen.findByText(/读取字体列表失败/);
  fireEvent.click(screen.getByRole("button", { name: "刷新字体列表" }));
  await waitFor(() => expect(listFontFamilies).toHaveBeenCalledTimes(2));
  fireEvent.focus(english);
  await screen.findByRole("option", { name: "Alpha" });
});

test("中文字体优先，预览和保存使用原族名", async () => {
  const fonts = [
    { family: "Alpha", label: "Alpha", chinese: false },
    { family: "Sample SC", label: "示例简体", chinese: true },
    { family: "Sample TC", label: "示例繁体", chinese: true },
  ];
  const changed = vi.fn();
  render(
    <CandidateFontControls
      value={{ candidate_font_family: "Sample SC" }}
      readFonts={async () => fonts}
      onChange={changed}
    />,
  );
  const primary = screen.getByRole("combobox", { name: "主字体" });
  fireEvent.focus(primary);
  const sample = await screen.findByRole("option", { name: "示例简体" });
  expect(screen.getAllByRole("option").at(-1)?.textContent).toBe("Alpha");
  expect((primary as HTMLInputElement).value).toBe("示例简体");
  expect(sample.style.fontFamily).toContain("Sample SC");
  expect(changed).not.toHaveBeenCalled();
  fireEvent.click(screen.getByRole("option", { name: "示例繁体" }));
  expect(changed.mock.calls.at(-1)?.[0]).toMatchObject({ candidate_font_family: "Sample TC" });
});

test("中文显示名重复时保留不同族名，拒绝格式错误的显示信息", () => {
  const first = { family: "A", label: "示例", chinese: true };
  const second = { ...first, family: "B" };
  expect(normalizeFontCatalog([second, first, first])).toEqual([first, second]);
  for (const invalid of [
    { ...first, family: "" },
    { ...first, label: "坏\0名" },
    { ...first, chinese: 1 },
  ])
    expect(() => normalizeFontCatalog([invalid])).toThrow("invalid font catalog");
});
