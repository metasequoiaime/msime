// @vitest-environment jsdom
import { testHost } from "../support/host";
import { afterEach, expect, test, vi } from "vitest";
import { act, cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { AboutHeroSection, SettingsPage, type Snapshot, type UpdateCheckResult } from "@msime/ui";
import { HarmonyAboutHero } from "../../../../packages/ui/src/settings/about-hero-section";

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
  vi.unstubAllGlobals();
});

test("renders the product mark, name, and platform description", () => {
  const { container } = render(
    <AboutHeroSection logo="data:image/svg+xml,synthetic" description="桌面输入体验" />,
  );
  const welcome = container.querySelector('img[data-mascot="welcome"]')!;
  expect(welcome.getAttribute("aria-hidden")).toBe("true");
  expect(welcome.getAttribute("alt")).toBe("");
  expect(screen.getAllByRole("img")).toHaveLength(1);

  expect((screen.getByRole("img", { name: "水杉 IME" }) as HTMLImageElement).src).toBe(
    "data:image/svg+xml,synthetic",
  );
  expect(screen.getByText("Metasequoia IME")).toBeTruthy();
  expect(screen.getByText("水杉 IME")).toBeTruthy();
  expect(screen.getByText("桌面输入体验")).toBeTruthy();
});

test("draws no card of its own inside the group that holds it", () => {
  const { container } = render(
    <AboutHeroSection logo="data:image/svg+xml,synthetic" description="桌面输入体验" />,
  );
  expect(container.firstElementChild?.classList.contains("section")).toBe(false);
});

test("the HarmonyOS hero states the product, the version on this platform and the copyright", () => {
  render(<HarmonyAboutHero version="1.4.2" platformLabel="HarmonyOS" update="idle" />);

  expect(screen.getByText("水杉输入法")).toBeTruthy();
  expect(screen.getByText("版本 1.4.2 · HarmonyOS")).toBeTruthy();
  expect(screen.getByText("© 2026 Metasequoia")).toBeTruthy();
  // 设计稿的标语和眉标只属于桌面版主视觉。
  expect(screen.queryByText("Metasequoia IME")).toBeNull();
});

test("the HarmonyOS hero writes the release date after the version when it is known", () => {
  render(
    <HarmonyAboutHero
      version="1.4.2"
      releaseDate="2026-10-19"
      platformLabel="HarmonyOS"
      update="idle"
    />,
  );
  expect(screen.getByText("版本 1.4.2（2026-10-19 发布） · HarmonyOS")).toBeTruthy();
});

test("the HarmonyOS hero leaves out the update pill when the host has no update check", () => {
  render(<HarmonyAboutHero version="1.4.2" platformLabel="HarmonyOS" update="idle" />);
  expect(screen.queryByRole("button")).toBeNull();
});

test("the update pill walks through 检查更新, 正在检查… and ✓ 已是最新版本", () => {
  const check = vi.fn();
  const { rerender } = render(
    <HarmonyAboutHero
      version="1.4.2"
      platformLabel="HarmonyOS"
      update="idle"
      onCheckForUpdate={check}
    />,
  );
  fireEvent.click(screen.getByRole("button", { name: "检查更新" }));
  expect(check).toHaveBeenCalledTimes(1);

  rerender(
    <HarmonyAboutHero
      version="1.4.2"
      platformLabel="HarmonyOS"
      update="checking"
      onCheckForUpdate={check}
    />,
  );
  const checking = screen.getByRole("button", { name: "正在检查…" }) as HTMLButtonElement;
  // 检查进行中再按一次只会重新开始检查。
  expect(checking.disabled).toBe(true);
  expect(checking.getAttribute("aria-busy")).toBe("true");
  expect(checking.className).not.toContain("bg-transparent");

  rerender(
    <HarmonyAboutHero
      version="1.4.2"
      platformLabel="HarmonyOS"
      update="latest"
      onCheckForUpdate={check}
    />,
  );
  const latest = screen.getByRole("button", { name: "✓ 已是最新版本" });
  // 已是最新版本时为无填充的强调色文字，另外两种状态则是强调色胶囊按钮。
  expect(latest.className).toContain("bg-transparent");
  expect(latest.className).toContain("var(--p-accent-text)");
});

test("an outcome other than current is read out under the copyright", () => {
  render(
    <HarmonyAboutHero
      version="1.4.2"
      platformLabel="HarmonyOS"
      update="idle"
      updateStatus="检查失败，请稍后重试"
      onCheckForUpdate={vi.fn()}
    />,
  );
  expect(screen.getByRole("status").textContent).toBe("检查失败，请稍后重试");
});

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

function release(display: string) {
  return {
    version: { display, parts: display.split(".").map(Number) },
    release_url: `https://github.com/metasequoiaime/msime/releases/tag/harmony-v${display}`,
    installer_name: null,
    installer_sha256: null,
    signed: null,
  };
}

function renderAbout(
  host: Record<string, unknown>,
  openExternalUrl = vi.fn(),
  checkUpdate = vi.fn().mockResolvedValue({ status: "current", update: release("1.4.2") }),
  readAppReleaseDate?: () => Promise<string>,
) {
  render(
    <SettingsPage
      initialPage="about"
      client={{
        load: vi.fn().mockResolvedValue(initial),
        save: vi.fn(),
        readAppVersion: vi.fn().mockResolvedValue("1.4.2"),
        readAppReleaseDate,
        openExternalUrl,
        checkUpdate,
        host: testHost({ platform: "harmony", ...host }),
      }}
    />,
  );
  return openExternalUrl;
}

const groupTitles = (scope: HTMLElement) =>
  [...scope.querySelectorAll("[data-group-title]")].map((node) => node.textContent);

test("HarmonyOS 关于 has the hero, 法律信息 with 查看 buttons and telemetry in its own group", async () => {
  const openExternalUrl = renderAbout({});
  const about = await screen.findByRole("group", { name: "关于" });

  expect(await within(about).findByText("版本 1.4.2 · HarmonyOS")).toBeTruthy();
  expect(within(about).getByRole("button", { name: "检查更新" })).toBeTruthy();
  // 手机没有下载行，所以不会留下空的「版本与更新」分组。
  expect(groupTitles(about)).toEqual(["法律信息", "隐私"]);
  expect(within(about).queryByText("当前版本")).toBeNull();

  fireEvent.click(within(about).getByRole("button", { name: "查看隐私政策" }));
  fireEvent.click(within(about).getByRole("button", { name: "查看开源许可" }));
  await waitFor(() => expect(openExternalUrl).toHaveBeenCalledTimes(2));
  expect(openExternalUrl.mock.calls[0][0]).toBe("https://msime.app/privacy/");
  expect(String(openExternalUrl.mock.calls[1][0])).toMatch(/^https:\/\//);
  expect(within(about).getByRole("switch", { name: "匿名使用统计" })).toBeTruthy();
});

// 粤语双拼的键位方案由陳澍鋒设计（#9799）：鸿蒙把致谢排在「法律信息」的「开源许可」下面，按同组的写法用「查看」按钮。
test("HarmonyOS 法律信息 credits the 粤语双拼 designer under 开源许可", async () => {
  const openExternalUrl = renderAbout({});
  const about = await screen.findByRole("group", { name: "关于" });
  await within(about).findByText("版本 1.4.2 · HarmonyOS");
  expect(within(about).getByText("陳澍鋒设计")).toBeTruthy();

  fireEvent.click(within(about).getByRole("button", { name: "查看粤语双拼键位方案的致谢" }));
  const dialog = await screen.findByRole("alertdialog", { name: "粤语双拼键位方案" });
  expect(dialog.textContent).toContain("#9799");
  fireEvent.click(within(dialog).getByRole("button", { name: "关闭" }));
  expect(screen.queryByRole("alertdialog")).toBeNull();
  expect(openExternalUrl).not.toHaveBeenCalled();
});

test("the 2in1 names its form factor in the version line and keeps its download rows", async () => {
  renderAbout({ mobile_settings: false, panel_windows: true });
  const about = await screen.findByRole("group", { name: "关于" });

  expect(await within(about).findByText("版本 1.4.2 · HarmonyOS 2in1")).toBeTruthy();
  // 2in1 是桌面形态，「帮助与反馈」并进这一页，接在「版本与更新」后面。
  expect(groupTitles(about)).toEqual([
    "版本与更新",
    "帮助",
    "提交可复现的问题",
    "反馈与交流",
    "法律信息",
    "隐私",
  ]);
  expect(within(about).getByRole("button", { name: "其他平台下载" })).toBeTruthy();
});

test("the hero pill runs the release check and reports an outcome that is not current", async () => {
  const checkUpdate = vi.fn().mockResolvedValue({ status: "none" });
  renderAbout({}, vi.fn(), checkUpdate);
  const about = await screen.findByRole("group", { name: "关于" });

  // 版本变化会作废旧检查，先等待宿主版本完成初始化。
  await within(about).findByText("版本 1.4.2 · HarmonyOS");
  fireEvent.click(within(about).getByRole("button", { name: "检查更新" }));
  expect(await within(about).findByText("暂无可用发行版")).toBeTruthy();
  expect(checkUpdate).toHaveBeenCalledTimes(1);
  expect(checkUpdate).toHaveBeenCalledWith(
    expect.objectContaining({ platform: "harmony", currentVersion: "1.4.2" }),
  );
  // 并非最新，所以胶囊按钮再次提供检查，而不是声称当前已是最新版本。
  expect(within(about).getByRole("button", { name: "检查更新" })).toBeTruthy();
});

test("HarmonyOS 关于 reads the release date from the bridge into the hero", async () => {
  renderAbout({}, vi.fn(), undefined, vi.fn().mockResolvedValue("2026-10-19"));
  const about = await screen.findByRole("group", { name: "关于" });
  expect(await within(about).findByText("版本 1.4.2（2026-10-19 发布） · HarmonyOS")).toBeTruthy();
});

test("鸿蒙英语版检查更新时切换语言，保留状态和原宿主请求", async () => {
  let failFirst!: (error: unknown) => void;
  const checkUpdate = vi
    .fn<(request: { platform: string; currentVersion: string }) => Promise<UpdateCheckResult>>()
    .mockImplementationOnce(
      () =>
        new Promise((_, reject) => {
          failFirst = reject;
        }),
    )
    .mockResolvedValueOnce({ status: "none" })
    .mockResolvedValueOnce({ status: "current", update: release("1.4.2") });
  const client = {
    load: vi.fn().mockResolvedValue(initial),
    save: vi.fn(),
    readAppVersion: vi.fn().mockResolvedValue("1.4.2"),
    readAppReleaseDate: vi.fn().mockResolvedValue("2026-10-19"),
    checkUpdate,
    host: testHost({ platform: "harmony" }),
  };
  const tree = (language: "en" | "zh-CN") => (
    <SettingsPage initialPage="about" client={client} language={language} />
  );
  const view = render(tree("en"));
  const about = await screen.findByRole("group", { name: "About" });
  await within(about).findByText("Version 1.4.2 (released 2026-10-19) · HarmonyOS");
  fireEvent.click(within(about).getByRole("button", { name: "Check for updates" }));
  expect(within(about).getByRole("button", { name: "Checking…" })).toHaveProperty("disabled", true);

  view.rerender(tree("zh-CN"));
  expect(within(about).getByRole("button", { name: "正在检查…" })).toHaveProperty("disabled", true);
  await act(async () => failFirst(new Error("synthetic update failure")));
  expect(within(about).getByRole("status").textContent).toBe("检查失败，请稍后重试");
  view.rerender(tree("en"));
  expect(within(about).getByRole("status").textContent).toBe(
    "Could not check for updates. Try again later.",
  );
  expect(checkUpdate).toHaveBeenCalledOnce();

  fireEvent.click(within(about).getByRole("button", { name: "Check for updates" }));
  await within(about).findByText("No release is available yet.");
  fireEvent.click(within(about).getByRole("button", { name: "Check for updates" }));
  await within(about).findByRole("button", { name: "✓ Up to date" });
  expect(checkUpdate.mock.calls).toEqual(
    Array.from({ length: 3 }, () => [
      {
        platform: "harmony",
        currentVersion: "1.4.2",
      },
    ]),
  );
});

test("英语二合一显示新版本并沿用下载及发布入口", async () => {
  const checkUpdate = vi.fn().mockResolvedValue({ status: "available", update: release("1.5.0") });
  const openExternalUrl = vi.fn().mockResolvedValue(undefined);
  render(
    <SettingsPage
      initialPage="about"
      language="en"
      client={{
        load: vi.fn().mockResolvedValue({
          ...initial,
          preferences: { ...initial.preferences, update_channel: "nightly" },
        }),
        save: vi.fn(),
        readAppVersion: vi.fn().mockResolvedValue("1.4.2"),
        checkUpdate,
        openExternalUrl,
        host: testHost({ platform: "harmony", mobile_settings: false, panel_windows: true }),
      }}
    />,
  );
  const about = await screen.findByRole("group", { name: "About" });
  await within(about).findByText("Version 1.4.2 · HarmonyOS 2in1");
  expect(
    within(about).getByRole("tab", { name: "Version & Updates" }).getAttribute("aria-selected"),
  ).toBe("true");
  expect(within(about).queryByRole("combobox", { name: "Update channel" })).toBeNull();

  fireEvent.click(within(about).getByRole("button", { name: "Check for updates" }));
  await within(about).findByText("New version available: v1.5.0");
  expect(within(about).getByText("Metasequoia IME v1.5.0 has been released.")).toBeTruthy();
  expect(checkUpdate).toHaveBeenCalledExactlyOnceWith({
    platform: "harmony",
    currentVersion: "1.4.2",
  });
  fireEvent.click(within(about).getByRole("button", { name: "Open downloads" }));
  fireEvent.click(within(about).getByRole("button", { name: "Downloads for other platforms" }));
  fireEvent.click(within(about).getByRole("button", { name: "Past releases" }));
  await waitFor(() => expect(openExternalUrl).toHaveBeenCalledTimes(3));
  expect(openExternalUrl.mock.calls[0][0]).toBe(openExternalUrl.mock.calls[1][0]);
  expect(openExternalUrl.mock.calls[2][0]).toBe("https://github.com/metasequoiaime/msime/releases");
});
