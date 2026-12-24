// 执行实际 ArkTS 豆包识别器，替换麦克风、WebSocket、NAPI 和计时器；凭据与音频都是合成的。
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');
const {stripTypeScriptTypes} = require('node:module');
const filename = path.resolve(__dirname,
  '../entry/src/main/ets/keyboard/input/HarmonyDoubaoRecognizer.ets');
const source = fs.readFileSync(filename, 'utf8').replace(/^import .*;\r?\n/gm, '')
  .replaceAll('export class ', 'class ').replaceAll('export type ', 'type ');

/** 建一个识别器；`connect` 决定握手何时完成，计时器由测试按毫秒拨动。 */
function fixture(connect = async () => true) {
  let now = 0;
  let nextTimer = 1;
  const timers = new Map();
  const handlers = {};
  const sent = [];
  const results = [];
  const errors = [];
  let read;
  const socket = {
    on: (name, handler) => { handlers[name] = handler; },
    connect,
    send: async frame => { sent.push(frame); return true; },
    close: async () => true,
  };
  const capturer = {
    on: (_name, handler) => { read = handler; }, start: async () => {}, stop: async () => {}, release: async () => {},
  };
  const context = {
    NativeCleanup: {detach() {}},
    audio: {
      AudioSamplingRate: {}, AudioChannel: {}, AudioSampleFormat: {}, AudioEncodingType: {}, SourceType: {},
      createAudioCapturer: async () => capturer,
    },
    webSocket: {createWebSocket: () => socket},
    util: {generateRandomUUID: () => 'synthetic', TextEncoder: {create: () => ({encodeInto: text => new TextEncoder().encode(text)})}},
    client: {
      doubaoEncodeFrame: (type, flags, sequence) => ({type, flags, sequence}),
      doubaoDecodeFrame: value => value,
    },
    KeyboardLog: {error() {}},
    describeError: error => String(error),
    HarmonyVoiceCaptureDevices: {select: async () => {}},
    VoiceResponsePolicy: {streamingFrame: (text, last) => ({text, last, failure: ''})},
    DoubaoCredentialPolicy: {endpoint: () => 'wss://synthetic.example.test', token: () => 't', resourceId: () => 'r'},
    DoubaoHeaderPolicy: {validConfiguration: () => true},
    TextPolicy: {validAuthority: () => true},
    setTimeout: (run, delay) => { timers.set(nextTimer, {at: now + delay, run}); return nextTimer++; },
    clearTimeout: id => { timers.delete(id); },
    Promise, Uint8Array, ArrayBuffer, Error, Math, JSON, String,
  };
  const Recognizer = vm.runInNewContext(
    `${stripTypeScriptTypes(source, {mode: 'transform'})}; HarmonyDoubaoRecognizer;`, context, {filename});
  const recognizer = new Recognizer();
  const config = {asr_app_key: '', doubao_auth_mode: 'api_key', doubao_boosting_table_id: ''};
  return {
    recognizer, sent, results, errors, handlers,
    start: () => recognizer.start(config, (text, final) => results.push([text, final]), message => errors.push(message)),
    speak: () => read(new ArrayBuffer(6400)),
    reply: (payload, last) => handlers.message(undefined, {payload, last}),
    async advance(delay) {
      now += delay;
      for (const [id, timer] of [...timers]) {
        if (timer.at > now || !timers.delete(id)) continue;
        timer.run();
      }
      await settle();
    },
  };
}
const settle = () => new Promise(resolve => setImmediate(resolve));
const finals = session => session.sent.filter(frame => frame.flags === 3).length;

(async () => {
  // 说满 120 秒：发结束帧，等到最终结果，而不是报超时。
  const limit = fixture();
  await limit.start();
  limit.speak();
  limit.reply('说到一半', false);
  await limit.advance(120000);
  assert.deepEqual(limit.errors, [], '录到上限不算失败');
  assert.equal(finals(limit), 1, '录到上限要发结束帧');
  await limit.advance(5000);
  limit.reply('说到一半的整句。', true);
  await settle();
  assert.deepEqual(limit.results.at(-1), ['说到一半的整句。', true]);
  assert.equal(limit.recognizer.isActive(), false);

  // 快到上限才停：最终结果有自己的时限，录音用掉的时间不算在内；一直不回仍会报超时。
  const late = fixture();
  await late.start();
  await late.advance(119000);
  late.recognizer.stop();
  await settle();
  await late.advance(5000);
  assert.deepEqual(late.errors, [], '停止后要留时间等最终结果');
  await late.advance(25000);
  assert.deepEqual(late.errors, ['豆包语音识别超时。']);

  // 还没连上就松手：给出空的最终结果，界面才能离开「正在完成识别」。
  let open;
  const early = fixture(() => new Promise(resolve => { open = resolve; }));
  const starting = early.start();
  early.recognizer.stop();
  open(true);
  await starting;
  await settle();
  assert.deepEqual(early.results, [['', true]]);
  assert.deepEqual(early.errors, []);
  assert.equal(early.recognizer.isActive(), false);

  // 松手之后连接失败，同样要收尾。
  let refuse;
  const refused = fixture(() => new Promise((_resolve, reject) => { refuse = reject; }));
  const failing = refused.start();
  refused.recognizer.stop();
  refuse(new Error('synthetic'));
  await failing;
  assert.deepEqual(refused.results, [['', true]]);

  // 取消不交结果；一直连不上照旧报超时。
  const cancelled = fixture();
  await cancelled.start();
  cancelled.recognizer.cancel();
  await cancelled.advance(200000);
  assert.deepEqual([cancelled.results, cancelled.errors], [[], []]);
  const stuck = fixture(() => new Promise(() => {}));
  void stuck.start();
  await stuck.advance(120000);
  assert.deepEqual(stuck.errors, ['豆包语音识别超时。']);
  console.log('Harmony Doubao session end: recording limit, final wait and early stop all settle');
})().catch(error => { console.error(error); process.exitCode = 1; });
