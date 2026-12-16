// @vitest-environment jsdom
import { testHost } from "../support/host";
import { afterEach, expect, test, vi } from "vitest";
import { act, cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import { SettingsPage, type EditionInfo, type FeedbackClient, type Snapshot } from "@msime/ui";
import { feedbackDiagnostics } from "../../../../packages/ui/src/settings/feedback-report-fields";

afterEach(() => {
  cleanup();
  vi.restoreAllMocks();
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
    touch_keyboard_layout: "nine_key",
    global_theme: "paper",
  },
};

const fullEdition: EditionInfo = {
  id: "full",
  input_schemes: ["quanpin", "shuangpin", "wubi"],
  default_scheme: "quanpin",
  temporary_japanese: true,
  neural_keyboard: true,
  offline_glosses: true,
  handwriting: true,
  wubi_mixed_pinyin_default: false,
};

function renderFeedback({
  feedback,
  host = {},
  language = "zh-CN",
}: {
  feedback?: FeedbackClient;
  host?: Record<string, unknown>;
  language?: "en" | "zh-CN";
}) {
  const openExternalUrl = vi.fn<(url: string) => Promise<void>>().mockResolvedValue(undefined);
  const copyText = vi.fn<(text: string) => Promise<void>>().mockResolvedValue(undefined);
  const client = {
    load: vi.fn().mockResolvedValue(initial),
    save: vi.fn(),
    readAppVersion: vi.fn().mockResolvedValue("1.4.2"),
    openExternalUrl,
    copyText,
    host: testHost({
      platform: "harmony",
      os_version: "5.0.1",
      edition: fullEdition,
      ...host,
    }),
    home: {
      openSystemKeyboardSettings: vi.fn(),
      setup: {
        read: () => ({ enabled: true, current: false }),
        subscribe: () => () => {},
      },
    },
    feedback,
  };
  const tree = (locale: "en" | "zh-CN") => (
    <SettingsPage initialPage="feedback" client={client} language={locale} />
  );
  const view = render(tree(language));
  return {
    setLanguage: (locale: "en" | "zh-CN") => view.rerender(tree(locale)),
    openExternalUrl,
    copyText,
  };
}

async function feedbackPage() {
  return screen.findByRole("group", { name: "帮助与反馈" });
}

function describeField(page: HTMLElement) {
  return within(page).getByRole("textbox", { name: "反馈描述" }) as HTMLTextAreaElement;
}

test("the phone form has the design's type group, description card, counter and an idle submit button", async () => {
  renderFeedback({ feedback: { submit: vi.fn() } });
  const page = await feedbackPage();

  const titles = [...page.querySelectorAll("[data-group-title]")].map((node) => node.textContent);
  expect(titles.slice(0, 2)).toEqual(["类型", "描述"]);
  expect(within(page).getByRole("button", { name: /反馈类型/ }).textContent).toContain("问题");
  const attach = within(page).getByRole("switch", { name: "附带诊断信息" }) as HTMLInputElement;
  expect(attach.checked).toBe(false);
  expect(
    within(page).getByText("包含系统版本、应用版本、当前方案与键盘设置，不含输入内容"),
  ).toBeTruthy();

  const text = describeField(page);
  expect(text.placeholder).toBe("遇到了什么问题？可以写复现步骤、出错的词或期望的结果");
  expect(text.maxLength).toBe(500);
  expect(within(page).getByText("0 / 500")).toBeTruthy();
  const submit = within(page).getByRole("button", { name: "提交" }) as HTMLButtonElement;
  expect(submit.disabled).toBe(true);

  // 只有空白不算一份反馈。
  fireEvent.change(text, { target: { value: "   " } });
  expect(submit.disabled).toBe(true);
  fireEvent.change(text, { target: { value: "候选不对" } });
  expect(within(page).getByText("4 / 500")).toBeTruthy();
  expect(submit.disabled).toBe(false);

  // GitHub 反馈表单是其他宿主的页面；手机上不会两者都绘制。
  expect(within(page).queryByRole("button", { name: "在 GitHub 提交" })).toBeNull();
});

test("submitting sends the chosen type and the trimmed text, then says 已提交 with a toast", async () => {
  const submit = vi.fn().mockResolvedValue(undefined);
  renderFeedback({ feedback: { submit } });
  const page = await feedbackPage();

  const select = page.querySelector("select") as HTMLSelectElement;
  fireEvent.change(select, { target: { value: "dictionary" } });
  fireEvent.change(describeField(page), { target: { value: "  「水杉」打成了「水衫」 " } });
  fireEvent.click(within(page).getByRole("button", { name: "提交" }));

  await waitFor(() =>
    expect(submit).toHaveBeenCalledWith({
      type: "dictionary",
      text: "「水杉」打成了「水衫」",
      diagnostics: null,
    }),
  );
  const done = (await within(page).findByRole("button", { name: "已提交" })) as HTMLButtonElement;
  expect(done.disabled).toBe(true);
  expect(await screen.findByText("已提交，感谢反馈")).toBeTruthy();

  // 之后再编辑文字就是一份新的反馈。
  fireEvent.change(describeField(page), { target: { value: "还有一处" } });
  expect((within(page).getByRole("button", { name: "提交" }) as HTMLButtonElement).disabled).toBe(
    false,
  );
});

test("附带诊断信息 attaches the whitelisted fields and nothing typed", async () => {
  const submit = vi.fn().mockResolvedValue(undefined);
  renderFeedback({ feedback: { submit } });
  const page = await feedbackPage();

  fireEvent.click(within(page).getByRole("switch", { name: "附带诊断信息" }));
  fireEvent.change(describeField(page), { target: { value: "九宫格偶尔不出候选" } });
  fireEvent.click(within(page).getByRole("button", { name: "提交" }));

  await waitFor(() => expect(submit).toHaveBeenCalledTimes(1));
  expect(submit.mock.calls[0][0].diagnostics).toEqual({
    os: "HarmonyOS 5.0.1",
    app_version: "1.4.2",
    edition: "full",
    scheme: "quanpin",
    keyboard_layout: "nine_key",
    skin: "paper",
    ime_enabled: "true",
    ime_default: "false",
  });
});

test("a refused submission says why under the button and leaves it ready to retry", async () => {
  const submit = vi.fn().mockRejectedValue({ code: "account_rate_limited" });
  renderFeedback({ feedback: { submit } });
  const page = await feedbackPage();

  fireEvent.change(describeField(page), { target: { value: "候选不对" } });
  fireEvent.click(within(page).getByRole("button", { name: "提交" }));

  expect((await within(page).findByRole("alert")).textContent).toBe(
    "提交得太频繁了，请过一会儿再试",
  );
  expect((within(page).getByRole("button", { name: "提交" }) as HTMLButtonElement).disabled).toBe(
    false,
  );
  expect(screen.queryByText("已提交，感谢反馈")).toBeNull();
});

test("a signed-out refusal points at the other channels", async () => {
  const submit = vi.fn().mockRejectedValue({ code: "account_unauthorized" });
  renderFeedback({ feedback: { submit } });
  const page = await feedbackPage();

  fireEvent.change(describeField(page), { target: { value: "候选不对" } });
  fireEvent.click(within(page).getByRole("button", { name: "提交" }));
  expect((await within(page).findByRole("alert")).textContent).toContain("改用下面的渠道");
});

test("帮助 and the community channels stay, below the submit button", async () => {
  renderFeedback({ feedback: { submit: vi.fn() } });
  const page = await feedbackPage();

  const submit = within(page).getByRole("button", { name: "提交" });
  const help = within(page).getByRole("button", { name: "帮助" });
  expect(submit.compareDocumentPosition(help) & Node.DOCUMENT_POSITION_FOLLOWING).toBeTruthy();
  for (const channel of ["GitHub Issues", "QQ 交流群", "Telegram 群组"]) {
    expect(within(page).getByText(channel)).toBeTruthy();
  }
  expect(within(page).getByText("群号：829919142")).toBeTruthy();
});

test("a host without in-app feedback keeps the GitHub report", async () => {
  renderFeedback({});
  const page = await feedbackPage();
  expect(await within(page).findByRole("button", { name: "在 GitHub 提交" })).toBeTruthy();
  expect(within(page).queryByRole("switch", { name: "附带诊断信息" })).toBeNull();
});

test("the 2in1 keeps the GitHub report even when the host can submit", async () => {
  renderFeedback({
    feedback: { submit: vi.fn() },
    host: { mobile_settings: false, panel_windows: true },
  });
  // 2in1 是桌面形态：「帮助与反馈」并进「关于」，打开 `feedback` 显示的是「关于」。
  const page = await screen.findByRole("group", { name: "关于" });
  expect(await within(page).findByRole("button", { name: "在 GitHub 提交" })).toBeTruthy();
  expect(within(page).queryByRole("switch", { name: "附带诊断信息" })).toBeNull();
});

test("diagnostics leave out what the host cannot answer instead of sending it empty", () => {
  expect(
    feedbackDiagnostics({
      appVersion: "1.4.2",
      host: { platform: "harmony" },
      preferences: { scheme: "shuangpin" },
      setup: { enabled: null, current: true },
    }),
  ).toEqual({ app_version: "1.4.2", scheme: "shuangpin", ime_default: "true" });
});

test("鸿蒙英语反馈切换语言保留报告和错误，重试仍发送原诊断字段", async () => {
  let rejectFirst!: (error: unknown) => void;
  const submit = vi
    .fn<FeedbackClient["submit"]>()
    .mockImplementationOnce(
      () =>
        new Promise<void>((_, reject) => {
          rejectFirst = reject;
        }),
    )
    .mockResolvedValue(undefined);
  const { setLanguage } = renderFeedback({ feedback: { submit }, language: "en" });
  const page = await screen.findByRole("group", { name: "Help & Feedback" });
  fireEvent.change(page.querySelector("select")!, { target: { value: "dictionary" } });
  fireEvent.click(within(page).getByRole("switch", { name: "Include diagnostics" }));
  const field = within(page).getByRole("textbox", { name: "Feedback description" });
  fireEvent.change(field, { target: { value: "  Synthetic feedback  " } });
  fireEvent.click(within(page).getByRole("button", { name: "Send feedback" }));
  await within(page).findByRole("button", { name: "Sending…" });

  setLanguage("zh-CN");
  await act(async () =>
    rejectFirst({ code: "account_rate_limited", detail: "synthetic private payload" }),
  );
  expect(within(page).getByRole("alert").textContent).toBe("提交得太频繁了，请过一会儿再试");
  setLanguage("en");
  expect(within(page).getByRole("alert").textContent).toBe(
    "Too many submissions. Try again in a moment.",
  );
  expect(field).toHaveProperty("value", "  Synthetic feedback  ");
  expect(page.querySelector("select")).toHaveProperty("value", "dictionary");
  expect(within(page).getByRole("switch", { name: "Include diagnostics" })).toHaveProperty(
    "checked",
    true,
  );

  fireEvent.click(within(page).getByRole("button", { name: "Send feedback" }));
  expect(await within(page).findByRole("button", { name: "Sent" })).toHaveProperty(
    "disabled",
    true,
  );
  expect(await screen.findByText("Feedback sent. Thank you.")).toBeTruthy();
  expect(submit.mock.calls[1][0]).toEqual(submit.mock.calls[0][0]);
  expect(submit.mock.calls[1][0]).toEqual({
    type: "dictionary",
    text: "Synthetic feedback",
    diagnostics: {
      os: "HarmonyOS 5.0.1",
      app_version: "1.4.2",
      edition: "full",
      scheme: "quanpin",
      keyboard_layout: "nine_key",
      skin: "paper",
      ime_enabled: "true",
      ime_default: "false",
    },
  });
});

test("英语二合一在关于页保留 GitHub 报告模板、内容和原反馈链接", async () => {
  const { copyText, openExternalUrl } = renderFeedback({
    language: "en",
    host: { mobile_settings: false, panel_windows: true },
  });
  const page = await screen.findByRole("group", { name: "About" });
  expect(within(page).getByRole("tab", { name: "Help & Feedback" })).toHaveProperty(
    "ariaSelected",
    "true",
  );
  const field = await within(page).findByRole("textbox", { name: "Feedback description" });
  await waitFor(() => expect(field).toHaveProperty("disabled", false));
  const select = within(page).getByRole("combobox", { name: "Feedback type" });
  expect(within(select).getByRole("option", { name: "Incorrect suggestions" })).toHaveProperty(
    "value",
    "候选词不对",
  );
  fireEvent.change(select, { target: { value: "候选词不对" } });
  fireEvent.change(field, { target: { value: "Synthetic feedback" } });
  fireEvent.click(within(page).getByRole("button", { name: "Copy report" }));
  await within(page).findByRole("button", { name: "Report copied" });
  const report = copyText.mock.calls[0][0];
  expect(report).toContain("### 类型\n候选词不对\n\n### 描述\nSynthetic feedback");
  fireEvent.click(within(page).getByRole("button", { name: "Open GitHub report" }));
  await waitFor(() => expect(openExternalUrl).toHaveBeenCalledOnce());
  const url = new URL(openExternalUrl.mock.calls[0][0]);
  expect(url.origin).toBe("https://github.com");
  expect(url.pathname).toBe("/metasequoiaime/msime/issues/new");
  expect(url.searchParams.get("title")).toBe("候选词不对");
  expect(url.searchParams.get("body")).toBe(report);
  fireEvent.click(within(page).getByRole("button", { name: "Copy group ID" }));
  await waitFor(() => expect(copyText).toHaveBeenLastCalledWith("829919142"));
});
