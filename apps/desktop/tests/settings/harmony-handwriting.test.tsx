// @vitest-environment jsdom
import { testHost } from "../support/host";
import { settingsFormReady } from "../support/settings-form";
import { afterEach, expect, test, vi } from "vitest";
import { cleanup, render, screen, within } from "@testing-library/react";
import { SettingsPage, type Snapshot } from "@msime/ui";

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
});

const initial: Snapshot = {
  format_version: 1,
  revision: 3,
  preferences: {
    scheme: "quanpin",
    shuangpin_profile: "xiaohe",
    candidate_page_size: 5,
    learning: true,
    chinese_punctuation: true,
  },
};

function renderSettings(platform: string, host: Record<string, unknown> = {}) {
  render(
    <SettingsPage
      client={{
        load: vi.fn().mockResolvedValue(initial),
        save: vi.fn(),
        host: testHost({ platform, ...host }),
        openSystemKeyboardSettings: vi.fn(),
        home: { openKeyboard: vi.fn(), openSystemKeyboardSettings: vi.fn() },
      }}
    />,
  );
}

// 手机从首页进入独立手写页；2-in-1 从侧栏「键盘手写」进入后切到「手写」标签。
async function handwritingPage(mobile = true) {
  await settingsFormReady();
  const { fireEvent } = await import("@testing-library/react");
  if (mobile) {
    const home = screen.getByRole("region", { name: "首页" });
    fireEvent.click(within(home).getByRole("button", { name: "手写输入" }));
    return screen.getByRole("group", { name: "手写输入" });
  }
  const list = screen.getByRole("navigation", { name: "设置分类" });
  const row = [...list.querySelectorAll("button")].find(
    (item) => item.textContent?.trim() === "键盘与手写",
  );
  if (!row) throw new Error("no row for 屏幕键盘与手写");
  fireEvent.click(row);
  const page = screen.getByRole("group", { name: "键盘与手写" });
  fireEvent.click(within(page).getByRole("tab", { name: "手写" }));
  return within(page).getByRole("tabpanel", { name: "手写" });
}

// HarmonyOS reaches handwriting by switching the keyboard's input scheme, the way the other
// keyboard hosts do. It fell into the desktop branch instead, which offers a button wired to
// client.openHandwriting — a settings window cannot raise a keyboard extension's panel, so that
// host never provides it and the button was permanently disabled with nothing to explain it.
test("HarmonyOS is told how to reach handwriting instead of being offered a dead button", async () => {
  renderSettings("harmony");
  const page = await handwritingPage();

  expect(within(page).getByText("HarmonyOS 键盘手写")).toBeTruthy();
  expect(within(page).getByText(/方案选择器/)).toBeTruthy();
  expect(within(page).queryByRole("button", { name: "打开" })).toBeNull();
});

test("the 2in1 route to the scheme picker is spelled out", async () => {
  // A 2in1 draws a candidate window with no key faces, so the picker is not where a phone user
  // would look for it. Saying "switch the scheme" without saying where would be advice nobody
  // could follow on that form factor.
  renderSettings("harmony", { mobile_settings: false, panel_windows: true });
  const page = await handwritingPage(false);
  expect(within(page).getByText(/先从悬浮工具栏打开屏幕键盘/)).toBeTruthy();
});

test("非华为 OpenHarmony 设备的手写分组标题使用 OpenHarmony", async () => {
  renderSettings("harmony", {
    mobile_settings: false,
    panel_windows: true,
    os_name: "OpenHarmony",
    device_type: "pc",
  });
  const page = await handwritingPage(false);
  expect(within(page).getByText("OpenHarmony 键盘手写")).toBeTruthy();
  expect(within(page).queryByText("HarmonyOS 键盘手写")).toBeNull();
});

test("a desktop host still gets the launch button", async () => {
  // The branch this adds must not take the desktop path with it: Windows and Linux do open a handwriting panel from the settings window, on the merged 屏幕键盘与手写 page.
  renderSettings("windows");
  const { fireEvent } = await import("@testing-library/react");
  await settingsFormReady();
  fireEvent.click(screen.getByRole("button", { name: "键盘与手写" }));
  const page = screen.getByRole("group", { name: "键盘与手写" });
  fireEvent.click(within(page).getByRole("tab", { name: "手写" }));
  expect(within(page).getByText("打开手写识别板")).toBeTruthy();
});
