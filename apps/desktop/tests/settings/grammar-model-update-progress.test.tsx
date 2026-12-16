// @vitest-environment jsdom
import { act, cleanup, fireEvent, render, screen, waitFor } from "@testing-library/react";
import { afterEach, expect, test, vi } from "vitest";
import {
  type ResourcePackClient,
  useResourcePacks,
} from "../../../../packages/ui/src/settings/resource-packs";
import { SentenceAssociationSection } from "../../../../packages/ui/src/settings/sentence-association-section";
import type { LocalVoiceModelProgress } from "../../../../packages/ui/src/voice/local-models";

const id = "grammar-model-wanxiang";
const total = 380_000_000;

function Section({ client }: { client: ResourcePackClient }) {
  const packs = useResourcePacks(client);
  return (
    <SentenceAssociationSection
      value={{ grammar_model: "wanxiang" }}
      mobile={false}
      resourcePacks={packs}
      onChange={() => {}}
    />
  );
}

async function startUpdate() {
  let operation!: { resolve: (path: string) => void; reject: (error: unknown) => void };
  const install = new Promise<string>((resolve, reject) => {
    operation = { resolve, reject };
  });
  let report: ((event: LocalVoiceModelProgress) => void) | undefined;
  const client: ResourcePackClient = {
    list: async () => [{ id, size: total, schemes: [], state: "installed" }],
    checkGrammarUpdates: async () => [{ pack: id, size: total, source_commit: "1".repeat(40) }],
    onProgress: async (listener) => {
      report = listener;
      return () => {};
    },
    install: vi.fn(() => install),
    cancel: vi.fn(),
    remove: vi.fn(),
  };
  render(<Section client={client} />);
  await screen.findByRole("button", { name: "删除语法模型·万象" });
  fireEvent.click(screen.getByRole("button", { name: "检查语法模型·万象更新" }));
  const update = await screen.findByRole("button", { name: "下载语法模型·万象更新" });
  fireEvent.click(update);
  await waitFor(() => expect(client.install).toHaveBeenCalledWith(id));
  return {
    operation,
    update,
    emit: (stage: LocalVoiceModelProgress["stage"], downloaded: number) =>
      act(() => report?.({ id, stage, downloaded, total })),
  };
}

afterEach(cleanup);

test("已安装的语法模型在更新时显示字节进度，校验并发布后提示完成", async () => {
  const { emit, operation, update } = await startUpdate();
  expect((update as HTMLButtonElement).disabled).toBe(true);
  emit("download", total / 2);
  expect(screen.getByText("下载中 50% · 190 MB / 380 MB")).toBeTruthy();
  emit("verify", total);
  expect(screen.getByText("校验中 100%")).toBeTruthy();
  expect(screen.queryByText("模型已更新。")).toBeNull();

  await act(async () => operation.resolve("/synthetic/grammar-model"));
  expect(await screen.findByText("模型已更新。")).toBeTruthy();
  expect(screen.queryByRole("button", { name: "下载语法模型·万象更新" })).toBeNull();
  expect(screen.getByRole("button", { name: "删除语法模型·万象" })).toBeTruthy();
});

test("语法模型更新失败后保留旧模型和重试入口", async () => {
  const { emit, operation, update } = await startUpdate();
  emit("download", total / 2);
  await act(async () => operation.reject({ code: "local_model_network" }));
  expect(screen.getAllByText(/下载失败：无法连接下载服务器/).length).toBeGreaterThan(0);
  expect(screen.queryByText("模型已更新。")).toBeNull();
  expect((update as HTMLButtonElement).disabled).toBe(false);
  expect(screen.getByRole("button", { name: "删除语法模型·万象" })).toBeTruthy();
});
