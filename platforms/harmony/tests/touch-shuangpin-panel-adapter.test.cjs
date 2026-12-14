// 执行真实原生面板、页面生命周期和桥接方法；布局语法由 HAP 编译检查。
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');
const { execFileSync } = require('node:child_process');
const root = path.resolve(__dirname, '../../..');
const sources = path.join(root, 'platforms/harmony/entry/src/main/ets');
const compiled = path.join(root, 'target/harmony-tests/entry/src/main/ets');
const staging = path.join(root, 'target/harmony-tests/touch-shuangpin-adapter');
fs.mkdirSync(staging, { recursive: true });
function evaluate(source, dependencies, globals = {}) {
  const input = path.join(staging, 'methods.ts');
  fs.writeFileSync(input, source);
  execFileSync(path.join(root, 'apps/desktop/node_modules/.bin/tsc'), ['--ignoreConfig', '--noCheck', '--target', 'es2021',
    '--module', 'commonjs', '--outDir', path.join(staging, 'compiled'), input], { stdio: 'inherit' });
  const module = { exports: {} };
  vm.runInNewContext(fs.readFileSync(path.join(staging, 'compiled/methods.js'), 'utf8'), {
    module, exports: module.exports, require(id) { assert.ok(id in dependencies); return dependencies[id]; }, ...globals
  });
  return module.exports;
}
const original = fs.readFileSync(path.join(sources, 'pages/TouchShuangpinPanel.ets'), 'utf8');
const panelSource = (original.slice(0, original.indexOf('  build()')) + '}')
  .replace('@Component', '').replace('export struct ', 'export class ')
  .replace(/@Prop @Watch\('refresh'\)/g, '').replace(/@State /g, '');
let locale = 'base';
const labels = new Map(['base', 'en'].map(language => [
  language,
  new Map(JSON.parse(fs.readFileSync(path.join(sources, '../resources', language, 'element/string.json'), 'utf8'))
    .string.map(({ name, value }) => [name, value]))
]));
const { TouchShuangpinPanel } = evaluate(panelSource, {
  '../keyboard/AppEdition': { AppEdition: { current: () => ({ id: 'full' }) } },
  '../keyboard/settings/TouchShuangpinSettings': require(path.join(compiled, 'keyboard/settings/TouchShuangpinSettings.js'))
}, {
  $r(id) {
    const value = labels.get(locale).get(id.replace('app.string.', ''));
    assert.ok(value, id);
    return value;
  }
});
let profile = 'xiaohe'; let revision = 4; let writes = 0;
const panel = new TouchShuangpinPanel();
panel.bridge = {
  loadPreferences() { return JSON.stringify({ok:true,value:{format_version:1,revision,preferences:{profile}}}); },
  plan(document) {
    const request = JSON.parse(document);
    return JSON.stringify({ok:true,value:{options:[{profile:'sogou',title:'搜狗双拼',touch_scheme:'sogou'}],
      profile:request.profile || request.preferences.profile, preferences:{profile:request.profile || request.preferences.profile}}});
  },
  savePreferences(expected, document) {
    assert.equal(expected, revision); writes++; revision++;
    profile = JSON.parse(document).preferences.profile;
    return panel.bridge.loadPreferences();
  }
};
panel.aboutToAppear();
assert.equal(writes, 0);
assert.equal(panel.options.length, 1);
assert.equal(panel.profileTitle(panel.options[0]), '搜狗双拼');
locale = 'en';
assert.equal(panel.profileTitle(panel.options[0]), 'Sogou Double Pinyin');
assert.equal(panel.profileTitle({ profile: 'future', title: 'Future layout' }), 'Future layout');
assert.equal(writes, 0, '切换文案不写入输入方案');
panel.select('sogou');
assert.equal(panel.profile, 'sogou');
assert.equal(writes, 1);
profile = 'xiaohe'; panel.refresh();
assert.equal(panel.profile, 'xiaohe', '前台刷新回读外部修改');
panel.bridge.loadPreferences = () => JSON.stringify({ ok: false });
panel.refresh();
assert.equal(panel.settingMessage(), 'Couldn’t load Double Pinyin settings. Try again.');
locale = 'base';
assert.equal(panel.settingMessage(), '读取双拼设置失败，请重试');
const hostSource = fs.readFileSync(path.join(sources, 'pages/Settings.ets'), 'utf8');
function method(name, source = hostSource) {
  const result = source.match(new RegExp(`^  (?:private )?${name}\\([^]*?^  }`, 'm'));
  assert.ok(result, name); return result[0];
}
const entry = {};
const { Host } = evaluate(`export class Host { ${method('aboutToAppear')} ${method('closeShuangpin')} ${method('onBackPress')} }`, {}, {
  HarmonyPrivacyConsent: { networkAllowed: () => true }, EntryAbility: entry, setTimeout: () => {}, LAUNCH_COVER_LIMIT_MS: 1
});
const host = new Host();
host.bridge = new Proxy({}, { get(target, name) { return target[name] || (() => {}); } });
host.getUIContext = () => ({}); host.loadNotices = () => {}; host.openPrivacyDialog = () => {};
host.aboutToAppear();
assert.equal(host.privacyGranted, true, '已有授权在重开页面时恢复，不依赖再弹一次授权框');
let forced = 0; let webBack = 0;
host.bridge.refreshPreferencesIfChanged = force => { assert.equal(force, true); forced++; };
host.controller = { accessBackward: () => true, backward: () => webBack++ };
host.showShuangpin = true;
assert.equal(host.onBackPress(), true);
assert.equal(host.showShuangpin, false);
assert.equal(forced, 1); assert.equal(webBack, 0);
assert.equal(host.onBackPress(), true); assert.equal(webBack, 1);
const revisionPolicy = require(path.join(compiled, 'keyboard/input/PreferenceRevisionPolicy.js'));
const delivered = [];
const { Bridge } = evaluate(`export class Bridge { ${method('refreshPreferencesIfChanged')} }`, {}, {
  WebDavSettingsSync: require('../../../target/harmony-tests/entry/src/main/ets/pages/WebDavSettingsSync.js').WebDavSettingsSync,
  client: { loadPreferences: () => JSON.stringify({ok:true,value:{revision}}) },
  PreferenceRevisionPolicy: revisionPolicy.PreferenceRevisionPolicy
});
const bridge = new Bridge(); bridge.observedRevision = revision;
bridge.webview = { runJavaScript(script) { delivered.push(script); return Promise.resolve(); } };
bridge.refreshPreferencesIfChanged(); assert.equal(delivered.length, 0);
bridge.refreshPreferencesIfChanged(true); assert.equal(delivered.length, 1);
console.log('双拼原生面板、前台刷新、返回、授权恢复和网页快照刷新通过');

const { KeyboardScheme } = require(path.join(compiled, 'keyboard/KeyboardScheme.js'));
const sessionSource = fs.readFileSync(path.join(sources, 'keyboard/KeyboardSession.ets'), 'utf8');
const viewSource = fs.readFileSync(path.join(sources, 'keyboard/KeyboardView.ets'), 'utf8');
const saved = {
  scheme: 'quanpin',
  last_chinese_scheme: 'quanpin',
  shuangpin_profile: 'xiaohe',
  touch_keyboard_schemes: { enabled: ['quanpin', 'xiaohe', 'japanese', 'cantonese'], selected: 'quanpin' }
};
let savedRevision = 1;
const previousSnapshot = () => ({ format_version: 1, revision: savedRevision, preferences: saved });
const { Session } = evaluate(`export class Session {
  ${method('schemeChanges', sessionSource)}
  ${method('changePreferences', sessionSource)}
  ${method('text', sessionSource)}
}`, {}, {
  KeyboardScheme,
  client: {
    loadPreferences: () => JSON.stringify({ ok: true, value: previousSnapshot() }),
    updatePreferences: () => JSON.stringify({ ok: true, value: { view: null } }),
    savePreferences: (_directory, expected, document) => {
      assert.equal(expected, savedRevision);
      Object.assign(saved, JSON.parse(document).preferences);
      savedRevision++;
      return JSON.stringify({ ok: true, value: previousSnapshot() });
    },
  },
  ClipboardHistoryPreferencePolicy: { enabled: () => false, shouldClearHistory: () => false },
  EngineViewValuePolicy: { isValid: () => false },
  PrivacyGate: { sessionPreferences: (snapshot) => JSON.stringify(snapshot) },
});
const session = new Session();
session.handle = 1;
session.refreshPreparedPreferences = () => {};

let cantoneseInstalled = false;
session.preferences = () => ({
  enabledSchemes: KeyboardScheme.withInstalledDictionaries(
    KeyboardScheme.enabledFromPreferenceIds(saved.touch_keyboard_schemes?.enabled ?? null),
    () => cantoneseInstalled,
  ).map(scheme => scheme.preferenceId),
});
session.loadPreferenceDocument = () => saved;
session.useScheme = () => {};
session.setKeyGrid = () => {};
const { View } = evaluate(`export class View { ${method('selectScheme', viewSource)} }`, {}, {
  KeyboardScheme, KeyboardSession: { shared: session }, SURFACE_NONE: 'none'
});
const view = new View();
Object.assign(view, {
  settings: session.preferences(), leaveComposition() {}, hasHandwritingContext: () => false,
  offersFourteenKey: () => false, offersEighteenKey: () => false, keyGrid: () => 0, show() {},
});
assert.deepEqual(view.settings.enabledSchemes, ['quanpin', 'xiaohe', 'japanese']);
assert.equal(view.selectScheme(KeyboardScheme.JAPANESE), true);
assert.deepEqual(saved.touch_keyboard_schemes, {
  enabled: ['quanpin', 'xiaohe', 'japanese', 'cantonese'],
  selected: 'japanese',
}, '选择已启用的日语不能删掉词典暂缺的粤拼');
assert.equal(saved.scheme, 'japanese');
assert.equal(view.scheme, KeyboardScheme.JAPANESE);
assert.equal(view.selectScheme(KeyboardScheme.XIAOHE), true);
assert.equal(saved.scheme, 'shuangpin');
assert.equal(saved.shuangpin_profile, 'xiaohe');
assert.equal(saved.touch_keyboard_schemes.selected, 'xiaohe');
cantoneseInstalled = true;
assert.ok(session.preferences().enabledSchemes.includes('cantonese'), '词典就绪时恢复用户原选项');

assert.equal(view.selectScheme(KeyboardScheme.HANDWRITING), true);
assert.deepEqual(saved.touch_keyboard_schemes.enabled, ['quanpin', 'xiaohe', 'japanese', 'cantonese', 'handwriting']);
assert.equal(saved.touch_keyboard_schemes.selected, 'handwriting');
delete saved.touch_keyboard_schemes;
assert.equal(view.selectScheme(KeyboardScheme.QUANPIN), true);
assert.deepEqual(saved.touch_keyboard_schemes, {
  enabled: KeyboardScheme.DEFAULT_ENABLED.map(scheme => scheme.preferenceId),
  selected: 'quanpin',
}, '旧文档没有列表时仍沿用原默认方案');
console.log('输入方式选择保留已配置方案，词典就绪后恢复可见');
