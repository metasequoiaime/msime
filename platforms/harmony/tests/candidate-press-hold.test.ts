import { CandidatePressHold } from "../entry/src/main/ets/keyboard/candidate/CandidatePressHold";
import { NativeReplyPolicy } from "../entry/src/main/ets/keyboard/NativeReplyPolicy";

declare function require(name: "fs"): { readFileSync(path: string, encoding: "utf8"): string };
declare function require(name: "module"): { stripTypeScriptTypes(source: string): string };

function check(condition: boolean, message: string): void {
  if (!condition) throw new Error(message);
}

const hold = new CandidatePressHold();
check(!hold.held(0), "没按过时不拦");
hold.release(5);
check(!hold.held(5), "没有按下的抬起不算");
hold.press(100);
check(hold.held(100) && hold.held(1000), "按着时一直拦");
hold.release(1000);
check(hold.held(1000 + CandidatePressHold.RELEASE_MS - 1), "抬起后留给点击先执行");
check(!hold.held(1000 + CandidatePressHold.RELEASE_MS), "点击之后放行");
hold.press(5000);
check(!hold.held(5000 + CandidatePressHold.MAX_HOLD_MS), "收不到抬起时也不会一直压着");

// 执行真实宿主的方法体，只替换原生回复、时钟和渲染边界。
const source = require("fs").readFileSync(
  "platforms/harmony/entry/src/main/ets/keyboard/KeyboardSession.ets",
  "utf8",
);
function method(name: string): string {
  const match = source.match(new RegExp(`^  (?:private )?(?:async )?${name}\\([^]*?^  }`, "m"));
  if (match === null) throw new Error(`找不到会话方法 ${name}`);
  return match[0];
}
const compiled = require("module").stripTypeScriptTypes(
  `class KeyboardSession {${["holdCandidates", "candidatesReleased", "fetchCloud", "applyCloudBody"]
    .map(method)
    .join("\n")}}`,
);

let now = 0;
let timers: (() => void)[] = [];
const shown: number[] = [];
const Session = new Function(
  "client",
  "NativeReplyPolicy",
  "OnlineCandidatePolicy",
  "AiEndpoint",
  "Date",
  "setTimeout",
  `${compiled}; return KeyboardSession;`,
)(
  {
    applyCloudResponse: (): string =>
      JSON.stringify({ ok: true, value: { applied: true, view: { generation: 9 } } }),
  },
  NativeReplyPolicy,
  { MAX_CLOUD_RESPONSE_BYTES: 64, acceptsCloudBody: (): boolean => true },
  { allowed: (): boolean => true },
  { now: (): number => now },
  (callback: () => void): number => timers.push(callback),
);
function create() {
  const session = new Session();
  session.handle = 7;
  session.onlineEpoch = 1;
  session.candidatePress = new CandidatePressHold();
  session.render = (view: { generation: number }): void => {
    shown.push(view.generation);
  };
  return session;
}
const query = JSON.stringify({
  cloud_request: {
    url: "https://example.invalid/",
    method: "GET",
    timeout_ms: 1000,
    max_response_bytes: 64,
    cached_response: "合成回复",
  },
});
async function settle(): Promise<void> {
  for (let turn = 0; turn < 8; turn++) await Promise.resolve();
}
async function tick(at: number): Promise<void> {
  now = at;
  const due = timers;
  timers = [];
  for (const callback of due) callback();
  await settle();
}

async function run(): Promise<void> {
  const free = create();
  check((await free.fetchCloud(7, query, 1)) === true, "没按着时照常应用云候选");
  check(shown.join() === "9" && timers.length === 0, "没按着时不排计时器");

  const held = create();
  now = 100;
  held.holdCandidates(true);
  const applied: Promise<boolean> = held.fetchCloud(7, query, 1);
  await settle();
  await tick(200);
  check(shown.length === 1, "按着候选时云候选不换代");
  held.holdCandidates(false);
  await tick(210);
  check(shown.length === 1, "抬起后先让点击执行");
  now = 260;
  check(
    !held.candidatePress.held(now) && held.candidatePress.defersRerank(now),
    "在线结果还在等时，停顿重解不能抢先换代",
  );
  await tick(260);
  check((await applied) === true && shown.length === 2, "松手后应用云候选");
  check(!held.candidatePress.defersRerank(now), "应用之后停顿重解照常");

  const typed = create();
  now = 1000;
  typed.holdCandidates(true);
  const stale: Promise<boolean> = typed.fetchCloud(7, query, 1);
  await settle();
  typed.onlineEpoch = 2;
  typed.holdCandidates(false);
  await tick(1100);
  check((await stale) === false && shown.length === 2, "等待期间有了新输入，旧结果作废");
  console.log("PASS 按着候选时在线结果等到松手");
}
void run().catch((error: Error): void => {
  console.error(error);
  throw error;
});
