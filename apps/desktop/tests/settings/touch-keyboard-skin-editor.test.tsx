// @vitest-environment jsdom
import { act, cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";
import { SettingsLanguageContext } from "@msime/ui";
import { TouchKeyboardSkinEditor } from "../../../../packages/ui/src/keyboard/touch-keyboard-skin-editor";
import {
  defaultTouchKeyboardSkinDesign,
  type CustomSkinLibraryAction,
  type SavedTouchKeyboardSkin,
} from "../../../../packages/ui/src/keyboard/touch-keyboard-skin-design";

afterEach(() => cleanup());

test("ignores duplicate skin saves while the first save is pending", async () => {
  let resolveMutation!: (items: never[]) => void;
  const mutate = vi.fn(
    (_action: CustomSkinLibraryAction) =>
      new Promise<never[]>((resolve) => {
        resolveMutation = resolve;
      }),
  );
  const library = {
    load: vi.fn().mockResolvedValue([]),
    mutate,
  };
  render(
    <TouchKeyboardSkinEditor
      design={defaultTouchKeyboardSkinDesign}
      selected={false}
      theme="light"
      library={library}
      onChange={vi.fn()}
      onUse={vi.fn()}
      onClose={vi.fn()}
    />,
  );

  await waitFor(() => expect(library.load).toHaveBeenCalledOnce());
  await waitFor(() =>
    expect((screen.getByRole("button", { name: "保存设计" }) as HTMLButtonElement).disabled).toBe(
      false,
    ),
  );
  fireEvent.click(screen.getByRole("button", { name: "保存设计" }));
  fireEvent.change(screen.getByLabelText("皮肤名称"), { target: { value: "合成皮肤" } });
  const confirm = screen.getByRole("button", { name: "确认保存" });
  await act(async () => {
    fireEvent.click(confirm);
    fireEvent.click(confirm);
  });
  expect(mutate).toHaveBeenCalledOnce();
  resolveMutation([]);
  await waitFor(() => expect(mutate).toHaveBeenCalledOnce());
});

test("ignores a stale library load after the client changes", async () => {
  let resolveFirst!: (items: SavedTouchKeyboardSkin[]) => void;
  let resolveSecond!: (items: SavedTouchKeyboardSkin[]) => void;
  const firstItem = { id: "old", name: "旧皮肤", design: defaultTouchKeyboardSkinDesign };
  const secondItem = { id: "new", name: "新皮肤", design: defaultTouchKeyboardSkinDesign };
  const first = {
    load: vi.fn(() => new Promise<SavedTouchKeyboardSkin[]>((resolve) => (resolveFirst = resolve))),
    mutate: vi.fn(),
  };
  const second = {
    load: vi.fn(
      () => new Promise<SavedTouchKeyboardSkin[]>((resolve) => (resolveSecond = resolve)),
    ),
    mutate: vi.fn(),
  };
  const props = {
    design: defaultTouchKeyboardSkinDesign,
    selected: false,
    theme: "light" as const,
    onChange: vi.fn(),
    onUse: vi.fn(),
    onClose: vi.fn(),
  };
  const { rerender } = render(<TouchKeyboardSkinEditor {...props} library={first} />);
  await waitFor(() => expect(first.load).toHaveBeenCalledOnce());
  rerender(<TouchKeyboardSkinEditor {...props} library={second} />);
  await waitFor(() => expect(second.load).toHaveBeenCalledOnce());

  resolveSecond([secondItem]);
  fireEvent.click(screen.getByRole("tab", { name: "我的" }));
  await waitFor(() =>
    expect(screen.getByRole("button", { name: "应用已保存皮肤 新皮肤" })).toBeTruthy(),
  );
  await act(async () => resolveFirst([firstItem]));
  expect(screen.getByRole("button", { name: "应用已保存皮肤 新皮肤" })).toBeTruthy();
  expect(screen.queryByRole("button", { name: "应用已保存皮肤 旧皮肤" })).toBeNull();
});

test("ignores a stale save while the replacement library is loading", async () => {
  let finishSave!: (items: SavedTouchKeyboardSkin[]) => void;
  let finishLoad!: (items: SavedTouchKeyboardSkin[]) => void;
  const first = {
    load: vi.fn().mockResolvedValue([]),
    mutate: vi.fn(() => new Promise<SavedTouchKeyboardSkin[]>((resolve) => (finishSave = resolve))),
  };
  const second = {
    load: vi.fn(() => new Promise<SavedTouchKeyboardSkin[]>((resolve) => (finishLoad = resolve))),
    mutate: vi.fn(),
  };
  const props = {
    design: defaultTouchKeyboardSkinDesign,
    selected: false,
    theme: "light" as const,
    onChange: vi.fn(),
    onUse: vi.fn(),
    onClose: vi.fn(),
  };
  const { rerender } = render(<TouchKeyboardSkinEditor {...props} library={first} />);
  await waitFor(() =>
    expect((screen.getByRole("button", { name: "保存设计" }) as HTMLButtonElement).disabled).toBe(
      false,
    ),
  );
  fireEvent.click(screen.getByRole("button", { name: "保存设计" }));
  fireEvent.click(screen.getByRole("button", { name: "确认保存" }));
  expect(first.mutate).toHaveBeenCalledOnce();
  rerender(<TouchKeyboardSkinEditor {...props} library={second} />);
  expect(second.load).toHaveBeenCalledOnce();
  await act(async () => finishSave([]));
  expect((screen.getByRole("button", { name: "确认保存" }) as HTMLButtonElement).disabled).toBe(
    true,
  );
  expect(screen.queryByRole("status")).toBeNull();
  expect(props.onUse).not.toHaveBeenCalled();
  await act(async () => finishLoad([]));
  expect((screen.getByRole("button", { name: "确认保存" }) as HTMLButtonElement).disabled).toBe(
    false,
  );
});

test("英语皮肤编辑器切换语言后保留命名表单、提交错误和原设计", async () => {
  const design = { ...defaultTouchKeyboardSkinDesign, background: 0x4a615e };
  const item = { id: "synthetic-skin", name: "合成设计", design };
  const library = {
    load: vi.fn().mockResolvedValue([]),
    mutate: vi
      .fn()
      .mockRejectedValueOnce({ code: "custom_skin_duplicate_name" })
      .mockResolvedValue([item]),
  };
  const onUse = vi.fn();
  const onChange = vi.fn();
  const onClose = vi.fn();
  const tree = (language: "en" | "zh-CN") => (
    <SettingsLanguageContext.Provider value={language}>
      <TouchKeyboardSkinEditor
        fullScreen
        design={design}
        selected={false}
        theme="light"
        library={library}
        onChange={onChange}
        onUse={onUse}
        onClose={onClose}
      />
    </SettingsLanguageContext.Provider>
  );
  const view = render(tree("en"));
  const editor = screen.getByRole("dialog", { name: "Design My Skin" });
  expect(within(editor).getByRole("button", { name: "Background preset Pure White" })).toBeTruthy();
  const tabs = within(editor).getByRole("tablist", { name: "Skin editor categories" });
  fireEvent.click(within(tabs).getByRole("tab", { name: "Keys" }));
  const shape = within(editor).getByRole("combobox", { name: "Keycap shape" });
  expect(within(shape).getByRole("option", { name: "Pill" })).toHaveProperty("value", "capsule");
  fireEvent.change(shape, { target: { value: "capsule" } });
  expect(onChange).toHaveBeenLastCalledWith(expect.objectContaining({ keyShape: "capsule" }));
  fireEvent.click(within(tabs).getByRole("tab", { name: "Design" }));
  expect(within(editor).getByRole("button", { name: "Skin template Mint Sunrise" })).toBeTruthy();

  const save = within(editor).getByRole("button", { name: "Save design" });
  await waitFor(() => expect(save).toHaveProperty("disabled", false));
  fireEvent.click(save);
  const dialog = within(editor).getByRole("dialog", { name: "Save My Skin" });
  const name = within(dialog).getByRole("textbox", { name: "Skin name" });
  expect(name).toHaveProperty("value", "我的设计 1");
  fireEvent.change(name, { target: { value: item.name } });
  fireEvent.click(within(dialog).getByRole("button", { name: "Save" }));
  await within(editor).findByText("A skin already has this name. Choose another name.");
  view.rerender(tree("zh-CN"));
  expect(screen.getByText("已经有同名皮肤，请换一个名称。")).toBeTruthy();
  expect(screen.getByRole("textbox", { name: "皮肤名称" })).toBe(name);
  expect(name).toHaveProperty("value", item.name);
  expect(library.load).toHaveBeenCalledTimes(1);
  expect(library.mutate).toHaveBeenCalledTimes(1);

  view.rerender(tree("en"));
  fireEvent.click(within(dialog).getByRole("button", { name: "Save" }));
  await within(editor).findByRole("button", { name: `Load saved skin ${item.name}` });
  expect(onUse).toHaveBeenCalledTimes(1);
  const command = { operation: "create", name: item.name, design };
  expect(library.mutate.mock.calls).toEqual([[command], [command]]);
  expect(within(tabs).getByRole("tab", { name: "My Skins" }).getAttribute("aria-selected")).toBe(
    "true",
  );

  fireEvent.click(within(editor).getByRole("button", { name: `Delete ${item.name}` }));
  const confirmation = within(editor).getByRole("alertdialog", { name: "Delete saved skin" });
  expect(within(confirmation).getByText(`Delete “${item.name}”?`)).toBeTruthy();
  fireEvent.click(within(confirmation).getByRole("button", { name: "Cancel" }));
  expect(library.mutate.mock.calls).toEqual([[command], [command]]);
});
