// 执行实际设置桥的方法，控制 ArkWeb 监听器和脚本回执的时机。
const assert = require('node:assert/strict');
const fs = require('node:fs');
const { stripTypeScriptTypes } = require('node:module');
const path = require('node:path');
const vm = require('node:vm');

const root = path.resolve(__dirname, '../entry/src/main/ets');
const compiled = path.resolve(__dirname, '../../../target/harmony-tests/entry/src/main/ets');
const { PreferenceRevisionPolicy } = require(path.join(compiled, 'keyboard/input/PreferenceRevisionPolicy.js'));
const { WebDavSettingsSync } = require(path.join(compiled, 'pages/WebDavSettingsSync.js'));
const settings = fs.readFileSync(path.join(root, 'pages/Settings.ets'), 'utf8');
function method(name) {
  const match = settings.match(new RegExp(`^  (?:private )?${name}\\([^]*?^  }`, 'm'));
  assert.ok(match, `找不到设置桥方法 ${name}`);
  return match[0];
}

let revision = 2;
const errors = [];
const reply = (value) => JSON.stringify({ ok: true, value: { revision: value, preferences: { touch_number_row: true } } });
const code = `class Bridge { ${method('refreshPreferencesIfChanged')} ${method('rememberRevision')}
  ${method('observePreferenceRevision')} } Bridge;`;
const Bridge = vm.runInNewContext(stripTypeScriptTypes(code), {
  client: { loadPreferences: () => reply(revision) }, PreferenceRevisionPolicy, WebDavSettingsSync,
  KeyboardLog: { error: (value) => errors.push(value) }, describeError: (error) => error.message,
});
const bridge = new Bridge();
bridge.observedRevision = 1;
bridge.preferenceDeliveryGeneration = 0;
const page = vm.createContext({});
const delivered = [];
const tick = () => new Promise((resolve) => setImmediate(resolve));
const evaluate = (script) => String(vm.runInContext(script, page));

async function checkDelivery() {
  bridge.webview = { async runJavaScript(script) { return evaluate(script); } };
  bridge.refreshPreferencesIfChanged();
  await tick();
  assert.equal(bridge.observedRevision, 1, '页面未注册监听器时不能吞掉修订号');

  page.msimeHarmonyPreferencesChanged = (raw) => {
    delivered.push(JSON.parse(raw).value.revision);
    return true;
  };
  bridge.refreshPreferencesIfChanged();
  await tick();
  assert.equal(bridge.observedRevision, 2);
  assert.deepEqual(delivered, [2], '监听器挂载后重送同一个修订号');
  bridge.refreshPreferencesIfChanged();
  await tick();
  assert.deepEqual(delivered, [2], '确认交付后去重');

  revision = 3;
  bridge.webview = { async runJavaScript() { throw new Error('synthetic ArkWeb failure'); } };
  bridge.refreshPreferencesIfChanged();
  await tick();
  assert.equal(bridge.observedRevision, 2, '脚本拒绝时保留待送修订号');
  assert.equal(errors.length, 1);

  const pending = [];
  bridge.webview = { runJavaScript(script) {
    evaluate(script);
    return new Promise((resolve) => pending.push(resolve));
  } };
  bridge.refreshPreferencesIfChanged();
  revision = 4;
  bridge.refreshPreferencesIfChanged();
  pending[1]('true');
  await tick();
  pending[0]('true');
  await tick();
  assert.equal(bridge.observedRevision, 4, '旧脚本回执不能盖回已经送达的新修订号');

  revision = 5;
  bridge.refreshPreferencesIfChanged();
  bridge.rememberRevision(reply(6));
  pending[2]('true');
  await tick();
  assert.equal(bridge.observedRevision, 6, '新读取或保存打断旧的异步回执');
  assert.deepEqual(delivered, [2, 3, 4, 5]);
}

checkDelivery().then(() => {
  console.log('鸿蒙设置偏好交付：监听器迟到、脚本拒绝、去重及回执顺序通过');
}).catch((error) => {
  console.error(error);
  process.exitCode = 1;
});
