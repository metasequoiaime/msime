// 豆包错误帧从 NAPI 到提示文案：编译并执行 client_napi.cpp 的两个实际解帧函数，再执行实际 ArkTS 识别器的收帧。帧是合成的；共享解帧用替身，它自己的行为由 Rust 测试覆盖。
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');
const {execFileSync} = require('node:child_process');
const {stripTypeScriptTypes} = require('node:module');
const repo = path.resolve(__dirname, '../../..');
const ets = path.join(repo, 'platforms/harmony/entry/src/main/ets/keyboard/input');

const native = fs.readFileSync(path.join(repo, 'platforms/harmony/native/client_napi.cpp'), 'utf8');
const begin = native.indexOf('static napi_value DoubaoDecodeFrame(');
const end = native.indexOf('// Decoding and pitching a pack', begin);
assert.ok(begin >= 0 && end > begin, '找不到豆包解帧代码');
assert.ok(native.includes('ENTRY("doubaoDecodeError", DoubaoDecodeError)'), '错误帧入口没有导出');
const out = path.join(repo, 'target/harmony-tests/doubao-error-frame');
fs.mkdirSync(out, {recursive: true});
fs.writeFileSync(path.join(out, 'test.cpp'), String.raw`
#include <cstdint>
#include <cstdio>
#include <cstring>
#include <string>
#include <vector>
using napi_env = void *; using napi_callback_info = void *; using napi_value = void *;
constexpr int napi_ok = 0;
static std::vector<uint8_t> input;
static bool oversized = false;
static std::string answer;
static bool arguments(napi_env, napi_callback_info, size_t count, std::vector<napi_value> &out) {
    out.assign(count, nullptr); return true;
}
static bool argumentArrayBuffer(napi_env, napi_value, std::vector<uint8_t> &out, size_t) {
    if (oversized) return false;
    out = input; return true;
}
static bool gzipDecompress(const uint8_t *, size_t, std::vector<uint8_t> &) { return false; }
static napi_value nullValue(napi_env) { return nullptr; }
static int napi_create_object(napi_env, napi_value *) { return 1; }
static int napi_get_boolean(napi_env, bool, napi_value *) { return 1; }
static int napi_create_string_utf8(napi_env, const char *, size_t, napi_value *) { return 1; }
static int napi_set_named_property(napi_env, napi_value, const char *, napi_value) { return 1; }
// 替身只读错误码在线上的位置，用来确认帧原样到达共享解帧。
static char *msime_client_doubao_decode_frame(const uint8_t *frame, size_t length) {
    if (!frame || length < 12 || (frame[1] >> 4) != 0x0f) {
        answer = "{\"ok\":false,\"error\":\"synthetic\"}";
    } else {
        const uint32_t code = (uint32_t(frame[4]) << 24) | (uint32_t(frame[5]) << 16)
            | (uint32_t(frame[6]) << 8) | frame[7];
        answer = "{\"ok\":true,\"value\":{\"error_code\":" + std::to_string(int32_t(code)) + "}}";
    }
    return answer.data();
}
static napi_value response(napi_env, char *value) { return value; }
${native.slice(begin, end)}
int main(int argc, char **argv) {
    if (argc != 2) return 1;
    oversized = std::strcmp(argv[1], "oversized") == 0;
    for (size_t at = 0; !oversized && at + 1 < std::strlen(argv[1]); at += 2) {
        input.push_back(uint8_t(std::stoul(std::string(argv[1] + at, 2), nullptr, 16)));
    }
    if (DoubaoDecodeFrame(nullptr, nullptr) != nullptr) return 2;
    std::puts(static_cast<const char *>(DoubaoDecodeError(nullptr, nullptr)));
}
`);
const binary = path.join(out, 'test');
execFileSync(process.env.CXX || 'c++',
  ['-std=c++17', '-Wall', '-Wextra', '-Werror', path.join(out, 'test.cpp'), '-o', binary], {stdio: 'inherit'});
const decodeError = frame => execFileSync(binary, [String(frame)], {encoding: 'utf8'}).trim();

/** 服务端实际发出的错误帧：不压缩（第三字节 0x00），错误码、消息长度、UTF-8 消息。 */
function errorFrame(code) {
  const message = Buffer.from('合成错误');
  const frame = Buffer.alloc(12 + message.length);
  frame.set([0x11, 0xf0, 0x00, 0x00]);
  frame.writeUInt32BE(code, 4);
  frame.writeUInt32BE(message.length, 8);
  message.copy(frame, 12);
  return frame.toString('hex');
}

const load = (name, exported, context) => vm.runInNewContext(
  `${stripTypeScriptTypes(fs.readFileSync(path.join(ets, name), 'utf8').replace(/^import .*;\r?\n/gm, '')
    .replaceAll('export class ', 'class ').replaceAll('export type ', 'type ')
    .replaceAll('export interface ', 'interface '), {mode: 'transform'})}; ${exported};`, context);
const DoubaoErrorPolicy = load('DoubaoErrorPolicy.ts', 'DoubaoErrorPolicy', {});

/** 收一帧之后识别器给出的提示。 */
async function shown(frame) {
  const Recognizer = load('HarmonyDoubaoRecognizer.ets', 'HarmonyDoubaoRecognizer', {
    client: {doubaoDecodeFrame: () => null, doubaoDecodeError: decodeError},
    DoubaoErrorPolicy, KeyboardLog: {error() {}}, clearTimeout() {}, Uint8Array, Promise,
  });
  const recognizer = new Recognizer();
  const errors = [];
  const socket = {close: async () => true};
  recognizer.socket = socket;
  recognizer.errorHandler = message => errors.push(message);
  recognizer.receive(frame, recognizer.sessionToken, socket);
  await new Promise(resolve => setImmediate(resolve));
  return errors;
}

(async () => {
  // ArkTS 收到的是 ArrayBuffer，字符串会走「不是二进制」的分支，所以用对象包住十六进制。
  const frame = hex => ({toString: () => hex});
  const cases = [
    [45000002, '没有听到内容。'],
    [45000081, '豆包语音服务请求超时，请稍后重试。'],
    [55000000, '豆包语音服务暂时不可用，请稍后重试。'],
    [55000031, '豆包语音服务暂时不可用，请稍后重试。'],
    [55099999, '豆包语音服务暂时不可用，请稍后重试。'],
    [55100000, '豆包语音服务拒绝了请求，请检查服务配置。'],
    [45000001, '豆包语音服务拒绝了请求，请检查服务配置。'],
    [45000151, '豆包语音服务拒绝了请求，请检查服务配置。'],
  ];
  for (const [code, message] of cases) {
    assert.deepEqual(await shown(frame(errorFrame(code))), [message], `错误码 ${code}`);
  }
  for (const broken of ['11900000', 'oversized']) {
    assert.deepEqual(await shown(frame(broken)), ['豆包返回了无效响应。'], broken);
  }
  for (const reply of ['', 'null', '{}', '{"ok":true,"value":null}', '{"ok":true,"value":{"error_code":"1"}}']) {
    assert.equal(DoubaoErrorPolicy.failure(reply), '豆包返回了无效响应。', reply);
  }
  console.log(`Harmony Doubao error frames: ${cases.length} codes reach the user as their own reason`);
})().catch(error => { console.error(error); process.exitCode = 1; });
