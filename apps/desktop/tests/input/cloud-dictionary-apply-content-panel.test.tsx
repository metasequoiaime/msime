// @vitest-environment jsdom
import { afterEach, expect, test, vi } from "vitest";
import { act, cleanup, fireEvent, render, screen, waitFor, within } from "@testing-library/react";
import {
  CloudDictionaryApplyPanel,
  SettingsLanguageContext,
  type CloudDictionaryPanelClient,
} from "@msime/ui";

const snapshot = {
  cloudRevision: 7,
  sha256: "a".repeat(64),
  bytes: 128,
  records: 4,
  entries: 2,
  overlays: 1,
  positions: 1,
  selections: 0,
};
function host(previewToken: string): CloudDictionaryPanelClient {
  return {
    close: vi.fn(),
    request: vi
      .fn()
      .mockImplementation(async ({ operation }) =>
        operation === "snapshot_status"
          ? { localVersion: "synthetic-local-version" }
          : { snapshot, previewToken },
      ),
  };
}
async function download() {
  await waitFor(() =>
    expect(screen.getByRole("button", { name: "下载云词库并预览" })).toHaveProperty(
      "disabled",
      false,
    ),
  );
  fireEvent.click(screen.getByRole("button", { name: "下载云词库并预览" }));
  await screen.findByRole("region", { name: "确认应用" });
  await waitFor(() =>
    expect(screen.getByRole("button", { name: "丢弃预览" })).toHaveProperty("disabled", false),
  );
}
afterEach(() => {
  cleanup();
  vi.useRealTimers();
});

test("面板丢弃预览后清理展示且可重新下载，不请求入列", async () => {
  const client = host("synthetic-preview-token");
  render(<CloudDictionaryApplyPanel client={client} />);
  await download();
  expect(screen.getByRole("button", { name: "替换本机词库" })).toHaveProperty("disabled", false);
  fireEvent.click(screen.getByRole("button", { name: "丢弃预览" }));
  expect(screen.queryByRole("region", { name: "确认应用" })).toBeNull();
  expect(screen.queryByRole("alertdialog")).toBeNull();
  expect(client.request).not.toHaveBeenCalledWith(
    expect.objectContaining({ operation: "snapshot_enqueue" }),
  );
  await download();
  expect(
    vi
      .mocked(client.request)
      .mock.calls.filter(([action]) => action.operation === "snapshot_preview"),
  ).toHaveLength(2);
});

test("面板收到空预览令牌时显示元数据但禁止替换", async () => {
  const client = host("");
  render(<CloudDictionaryApplyPanel client={client} />);
  await download();
  expect(screen.getByText("云端 revision 7 · 4 条记录 · 128 字节")).toBeTruthy();
  expect(screen.getByRole("button", { name: "替换本机词库" })).toHaveProperty("disabled", true);
  fireEvent.click(screen.getByRole("button", { name: "替换本机词库" }));
  expect(screen.queryByRole("alertdialog")).toBeNull();
  expect(client.request).not.toHaveBeenCalledWith(
    expect.objectContaining({ operation: "snapshot_enqueue" }),
  );
});

test("状态读取慢于两秒时仍展示本机版本并允许下载", async () => {
  vi.useFakeTimers();
  const client: CloudDictionaryPanelClient = {
    close: vi.fn(),
    request: vi.fn(
      () =>
        new Promise<{ localVersion: string }>((resolve) => {
          setTimeout(() => resolve({ localVersion: "synthetic-slow-version" }), 2500);
        }),
    ),
  };
  render(<CloudDictionaryApplyPanel client={client} />);
  const downloadButton = screen.getByRole("button", { name: "下载云词库并预览" });
  expect(downloadButton).toHaveProperty("disabled", true);
  await act(async () => {
    await vi.advanceTimersByTimeAsync(2500);
  });
  expect(screen.getByText("synthetic-slow-version")).toBeTruthy();
  expect(downloadButton).toHaveProperty("disabled", false);
  expect(client.request).toHaveBeenCalledTimes(1);
});

test("英语快照预览保留原始元数据，确认后使用宿主令牌入列", async () => {
  const request = vi.fn<CloudDictionaryPanelClient["request"]>(async ({ operation }) => {
    if (operation === "snapshot_status") return { localVersion: "synthetic-local-version" };
    if (operation === "snapshot_preview") return { snapshot, previewToken: "synthetic-token" };
    return {
      request: {
        id: "synthetic-queue",
        status: "queued",
        fileSha256: snapshot.sha256,
        cloudRevision: snapshot.cloudRevision,
      },
    };
  });
  render(
    <SettingsLanguageContext.Provider value="en">
      <CloudDictionaryApplyPanel client={{ close: vi.fn(), request }} />
    </SettingsLanguageContext.Provider>,
  );
  await screen.findByText("synthetic-local-version");
  fireEvent.click(screen.getByRole("button", { name: "Download and preview cloud dictionary" }));
  const preview = await screen.findByRole("region", { name: "Confirm and apply" });
  expect(within(preview).getByText("Cloud revision 7 · 4 records · 128 bytes")).toBeTruthy();
  fireEvent.click(within(preview).getByRole("button", { name: "Replace local dictionary" }));
  const dialog = await screen.findByRole("alertdialog", { name: "Replace local dictionary" });
  fireEvent.click(within(dialog).getByRole("button", { name: "Cancel" }));
  expect(request).not.toHaveBeenCalledWith(
    expect.objectContaining({ operation: "snapshot_enqueue" }),
  );

  fireEvent.click(within(preview).getByRole("button", { name: "Replace local dictionary" }));
  fireEvent.click(
    within(await screen.findByRole("alertdialog")).getByRole("button", { name: "Replace" }),
  );
  expect(await screen.findByText("Status: Queued · Cloud revision 7")).toBeTruthy();
  expect(request).toHaveBeenCalledWith({ operation: "snapshot_enqueue", token: "synthetic-token" });
});
