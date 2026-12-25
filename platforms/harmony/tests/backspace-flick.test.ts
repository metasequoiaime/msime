import {
  BackspaceFlickAction,
  BackspaceFlickGesture,
  BackspaceFlickPolicy,
  BackspaceFlickTextPolicy,
  BackspaceFlickTextSnapshot,
} from "../entry/src/main/ets/keyboard/input/BackspaceFlickPolicy";

declare const process: { exitCode?: number };

let failures = 0;

function group(name: string, body: () => void): void {
  try {
    body();
    console.log(`  ok  ${name}`);
  } catch (error) {
    failures++;
    console.log(`FAIL  ${name}`);
    console.log(`      ${error instanceof Error ? error.message : String(error)}`);
  }
}

function check(condition: boolean, message: string): void {
  if (!condition) throw new Error(message);
}

group("四向映射按上、下、左、右分开", () => {
  check(BackspaceFlickPolicy.action(0, -25) === BackspaceFlickAction.CLEAR, "上滑清空");
  check(BackspaceFlickPolicy.action(0, 25) === BackspaceFlickAction.RESTORE, "下滑恢复");
  check(BackspaceFlickPolicy.action(-25, 0) === BackspaceFlickAction.DELETE_ONE, "左滑删一个");
  check(BackspaceFlickPolicy.action(25, 0) === BackspaceFlickAction.RESTORE_ONE, "右滑恢复一个");
});

group("短距离和斜向移动不误触发", () => {
  check(BackspaceFlickPolicy.action(24, 0) === BackspaceFlickAction.NONE, "阈值严格大于");
  check(BackspaceFlickPolicy.action(10, 20) === BackspaceFlickAction.NONE, "未越过阈值");
  check(BackspaceFlickPolicy.action(30, 30) === BackspaceFlickAction.RESTORE, "垂直轴优先");
});

group("一次触摸锁定首个动作并在抬手后清理", () => {
  const gesture = new BackspaceFlickGesture();
  gesture.down(7, 100, 100);
  check(gesture.move(7, 75, 100) === BackspaceFlickAction.DELETE_ONE, "左滑判定");
  check(gesture.move(7, 100, 70) === BackspaceFlickAction.NONE, "滑回不切换");
  check(gesture.up(7) === BackspaceFlickAction.DELETE_ONE, "抬手交付左滑");
  check(gesture.up(7) === BackspaceFlickAction.NONE, "抬手后没有残留");
});

group("多指和取消不交付动作", () => {
  const gesture = new BackspaceFlickGesture();
  gesture.down(1, 0, 0);
  check(gesture.move(2, 0, -30) === BackspaceFlickAction.NONE, "别的手指不能接管");
  gesture.cancel();
  check(gesture.up(1) === BackspaceFlickAction.NONE, "取消后不执行");
});

const deletedOne: BackspaceFlickTextSnapshot = {
  before: "甲乙🙂",
  after: "丙",
  cursor: 4,
  generation: 4,
  cleared: false,
};

group("撤回补上编辑器实际删掉的那个字", () => {
  const cases: [string, string, string][] = [
    ["甲乙🙂", "甲乙", "🙂"],
    ["🙂", "", "🙂"],
    ["哈哈哈", "哈哈", "哈"],
    ["家👨‍👩‍👧", "家", "👨‍👩‍👧"],
    ["赞👍🏽", "赞", "👍🏽"],
    ["🇨🇳🇨🇳", "🇨🇳", "🇨🇳"],
    ["键1️⃣", "键", "1️⃣"],
    // 按码点删除的编辑器只去掉最后一个码点。
    ["赞👍🏽", "赞👍", "🏽"],
  ];
  for (const [before, left, deleted] of cases) {
    const text = BackspaceFlickTextPolicy.restorable({ ...deletedOne, before, cursor: 99 }, 1, left, "丙", 4);
    check(text === deleted, `${before} 删成 ${left} 应补回 ${deleted}，实际「${text}」`);
  }
});

group("清空后补回全部文本，光标前又有了内容就不补", () => {
  const cleared = { ...deletedOne, cleared: true };
  check(BackspaceFlickTextPolicy.restorable(cleared, 0, "", "丙", 4) === "甲乙🙂", "补回全部");
  check(BackspaceFlickTextPolicy.restorable(cleared, 1, "新", "丙", 4) === "", "清空后又输入过");
});

group("撤回只接受原位置、上下文和会话代数都未变化的快照", () => {
  const text = (cursor: number, before: string, after: string, generation: number): string =>
    BackspaceFlickTextPolicy.restorable(deletedOne, cursor, before, after, generation);
  check(text(2, "甲乙", "丙", 4) === "🙂", "原上下文允许恢复");
  check(text(4, "甲乙🙂", "丙", 4) === "", "删除还没生效");
  check(text(5, "甲乙", "丙", 4) === "", "光标移动后拒绝恢复");
  check(text(2, "甲", "丙", 4) === "", "之后又删了字");
  check(text(2, "甲丁", "丙", 4) === "", "外部编辑后拒绝恢复");
  check(text(1, "甲", "乙丙", 4) === "", "光标左移后拒绝恢复");
  check(text(2, "甲乙", "丙", 5) === "", "换编辑框后拒绝恢复");
});

if (failures > 0) process.exitCode = 1;
