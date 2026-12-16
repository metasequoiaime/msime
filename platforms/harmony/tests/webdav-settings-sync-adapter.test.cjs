// 执行原生设置页和宿主请求方法，网盘返回由合成设备场景提供。
const assert = require('node:assert/strict');
const fs = require('node:fs');
const { stripTypeScriptTypes } = require('node:module');
const path = require('node:path');
const { mock } = require('node:test');
const vm = require('node:vm');

const pages = path.join(__dirname, '../entry/src/main/ets/pages');
const modulePath = path.resolve(__dirname, '../../../target/harmony-tests/entry/src/main/ets/pages/WebDavSettingsSync.js');
const { WebDavSettingsSync } = require(modulePath);
const { WebDavSettingsSyncForeground } = require(path.join(path.dirname(modulePath), 'WebDavSettingsSyncForeground.js'));
const resources = path.resolve(pages, '../../resources');
const strings = Object.fromEntries(['base', 'en'].map((locale) => [locale, new Map(
  JSON.parse(fs.readFileSync(path.join(resources, locale, 'element/string.json'), 'utf8'))
    .string.map(({ name, value }) => [name, value]),
)]));
let language = 'base';
function resourceText(ref, ...parameters) {
  const value = strings[language].get(ref.replace(/^app\.string\./, ''));
  assert.equal(typeof value, 'string', `缺少 ${language} 资源 ${ref}`);
  return value.replace(/%(\d+)\$s/g, (_, index) => parameters[Number(index) - 1]);
}

function methods(file, names, from = '') {
  const input = fs.readFileSync(path.join(pages, file), 'utf8');
  const source = input.slice(input.indexOf(from));
  return names.map((name) => {
    const method = source.match(
      new RegExp(`^  (?:(?:private|async) )*${name}(?:<T>)?\\([^]*?^  }`, 'm'),
    );
    assert.ok(method, name);
    return method[0];
  }).join('\n');
}

const connection = { url: 'https://settings.example.test/dav', username: 'synthetic-user', password: 'synthetic-password' };
const own = { device_id: 'a'.repeat(32), name: '合成本机', code: '1111 2222 3333 4444', current: true, approved: true };
const other = { device_id: 'b'.repeat(32), name: '合成设备', code: '5555 6666 7777 8888', current: false, approved: false };
const calls = [];
let allowed = false;
let configured = false;
let enrolled = false;
let revision = 4;
let published = 0;
let refreshed = 0;
let conflict = false;
let syntheticTransport;
const reply = (value) => JSON.stringify({ ok: true, value });
const summary = () => ({
  revision, configured, url: configured ? connection.url : '', username: configured ? connection.username : '',
  password_saved: configured,
});
const client = {
  async settingsWebDavSync(document) {
    const call = JSON.parse(document);
    assert.equal(call.preferences_directory, '/synthetic/settings');
    calls.push(call);
    if (syntheticTransport) return syntheticTransport(call);
    const { action } = call;
    switch (action.operation) {
      case 'configuration': return reply(summary());
      case 'configure':
        assert.equal(action.expected_revision, revision++);
        assert.equal(action.keep_password, false);
        assert.deepEqual(call.config, connection);
        configured = true;
        return reply(summary());
      case 'status':
        return reply(enrolled ? own : { device_id: null, approved: false, code: null });
      case 'devices':
        assert.equal(call.create_identity, true, '只有明确登记设备才创建身份');
        enrolled = true;
        return reply({ status: 'ready', code: own.code, devices: [own, other] });
      case 'approve':
        assert.equal(call.create_identity, false);
        assert.equal(action.device_id, other.device_id);
        return reply({ status: 'ready', code: own.code, devices: [own, { ...other, approved: true }] });
      case 'scheduled':
        assert.equal(action.trigger, 'manual');
        assert.equal(call.create_identity, false);
        return reply({ network: true, report: { Ok: {
          downloaded: !conflict, uploaded: !conflict, conflicts: conflict ? ['scheme'] : [],
        } } });
      default: assert.fail(action.operation);
    }
  },
  loadPreferences() {
    return reply({ revision, preferences: { scheme: 'quanpin', settings_sync_webdav: connection } });
  },
  savePreferences(directory, expectedRevision, document) {
    assert.equal(directory, '/synthetic/settings');
    assert.equal(expectedRevision, revision);
    const preferences = JSON.parse(document).preferences;
    assert.deepEqual(preferences.settings_sync_webdav, connection);
    assert.equal(preferences.scheme, 'shuangpin');
    return reply({ revision: revision + 1, preferences });
  },
};

const program = `
class Host {
  ${methods('Settings.ets', ['webDavSettingsSync', 'setWebDavForeground', 'requestWebDavSettingsSync',
    'loadPreferences', 'savePreferences', 'decidePrivacy'], 'class SettingsBridge')}
}
class Panel {
  ${methods('WebDavSettingsSyncPanel.ets', ['execute', 'perform', 'operationError', 'reload', 'applyConfiguration', 'readDevice', 'save', 'stop', 'listDevices', 'approve', 'sync', 'deviceLabel'])}
}
`;
const { Host, Panel } = vm.runInNewContext(
  `${stripTypeScriptTypes(program)}; ({ Host, Panel })`,
  {
    client, WebDavSettingsSync, $r: resourceText, HarmonyPrivacyConsent: {
      networkAllowed: () => allowed,
      decide: (_directory, granted) => { allowed = granted; },
    },
    PreferencesErrorCode: { rewrite: text => text },
    HarmonyTelemetry: { preferencesChanged() {}, privacyChanged() {} },
  },
);

function hostBridge(uptime = () => 0) {
  const host = new Host();
  host.stateDirectory = '/synthetic/settings';
  host.schedulePublish = () => published++;
  host.refreshPreferencesIfChanged = () => refreshed++;
  host.publishShared = () => {};
  host.webDavForeground = new WebDavSettingsSyncForeground(
    (call) => host.requestWebDavSettingsSync(call), () => allowed, uptime);
  return host;
}

async function checkSettingsFlow() {
  const host = hostBridge();
  const panel = new Panel();
  Object.assign(panel, {
    active: true, saved: null, device: null, devices: [], busy: false,
    request: (call) => host.webDavSettingsSync(call),
  });
  await panel.perform(() => panel.reload());
  assert.equal(panel.saved.configured, false);
  await panel.perform(() => panel.save(connection));
  assert.equal(panel.saved.configured, true);
  assert.equal(panel.password, '');
  assert.equal(panel.device.device_id, null);
  assert.equal(refreshed, 1, '配置修订号及时通知设置页');
  assert.equal(published, 0, '离线连接配置不发布到键盘');

  const offlineCalls = calls.length;
  await panel.perform(() => panel.listDevices({ operation: 'devices' }, true));
  assert.equal(calls.length, offlineCalls);
  assert.match(panel.message, /隐私政策/);
  allowed = true;
  await panel.perform(() => panel.listDevices({ operation: 'devices' }, true));
  assert.equal(panel.devices.length, 2);
  assert.equal(panel.device.approved, true);
  await panel.perform(() => panel.listDevices({ operation: 'approve', device_id: other.device_id }));
  assert.equal(panel.devices[1].approved, true);
  await panel.perform(() => panel.sync());
  assert.equal(panel.message, '设置已同步');
  assert.equal(published, 1);
  assert.equal(refreshed, 2);
  conflict = true;
  await panel.perform(() => panel.sync());
  assert.match(panel.message, /保留两份设置/);
  assert.equal(published, 1, '未应用冲突设置时不发布');
}

function checkCredentialIsolation() {
  const document = { format_version: 1, revision, preferences: { settings_sync_webdav: connection } };
  const current = reply(document);
  assert.equal(JSON.parse(WebDavSettingsSync.pagePreferences(current)).value.preferences.settings_sync_webdav, undefined);
  const repaired = WebDavSettingsSync.pagePreferences(reply({ snapshot: document }));
  assert.equal(JSON.parse(repaired).value.snapshot.preferences.settings_sync_webdav, undefined);
  const submitted = JSON.stringify({
    ...document, preferences: { scheme: 'shuangpin', settings_sync_webdav: { password: 'ignored' } },
  });
  const preserved = WebDavSettingsSync.withLocalConnection(submitted, current);
  assert.deepEqual(JSON.parse(preserved).preferences, { scheme: 'shuangpin', settings_sync_webdav: connection });
  assert.equal(WebDavSettingsSync.configurationCall(summary(), { ...connection, password: '' }).action.keep_password, true);
  const changed = { ...connection, url: 'https://other.example.test/dav', password: '' };
  assert.equal(WebDavSettingsSync.configurationCall(summary(), changed).action.keep_password, false);

  const host = hostBridge();
  host.rememberRevision = () => {};
  const sharedPage = JSON.parse(host.loadPreferences()).value;
  assert.equal(sharedPage.preferences.settings_sync_webdav, undefined);
  sharedPage.preferences.scheme = 'shuangpin';
  const saved = JSON.parse(host.savePreferences(revision, JSON.stringify(sharedPage))).value;
  assert.equal(saved.preferences.scheme, 'shuangpin');
  assert.equal(saved.preferences.settings_sync_webdav, undefined);
}

async function checkForegroundSync() {
  mock.timers.enable({ apis: ['setTimeout'] });
  let now = 0;
  const host = hostBridge(() => now);
  const settle = () => new Promise(resolve => setImmediate(resolve));
  const advance = async (delay) => {
    now += delay;
    mock.timers.tick(delay);
    await settle();
  };
  const triggers = () => calls.filter(({ action }) => action.operation === 'scheduled').map(({ action }) => action.trigger);
  const scheduled = (delay, downloaded = false) => reply({
    network: downloaded,
    report: downloaded ? { Ok: { downloaded: true, uploaded: false, conflicts: [] } } : null,
    next_check_ms: delay,
  });
  let release;
  let hold = false;
  let reject = false;
  let wakeDelay = 7000;
  syntheticTransport = async ({ action, create_identity }) => {
    switch (action.operation) {
      case 'configuration': return reply(summary());
      case 'configure':
        configured = false;
        revision++;
        return reply(summary());
      case 'devices':
        assert.equal(create_identity, true);
        enrolled = true;
        return reply({ status: 'ready', code: own.code, devices: [own] });
      case 'scheduled':
        assert.equal(create_identity, false);
        if (!enrolled) return JSON.stringify({ ok: false, error: 'clipboard_identity_missing' });
        if (reject) throw new Error('synthetic transport failure');
        if (hold) return new Promise(resolve => { release = () => resolve(scheduled(wakeDelay, true)); });
        return scheduled(wakeDelay);
      default: assert.fail(action.operation);
    }
  };

  try {
    calls.length = 0;
    configured = false;
    enrolled = false;
    allowed = false;
    host.setWebDavForeground(true);
    await settle();
    assert.deepEqual(calls, [], '没有联网同意时无需启动轮询');
    host.decidePrivacy(true);
    await settle();
    await advance(30_000);
    assert.deepEqual(calls.map(({ action }) => action.operation), ['configuration'], '未配置时停止自动调度');

    configured = true;
    host.setWebDavForeground(false);
    host.setWebDavForeground(true);
    await settle();
    assert.deepEqual(triggers(), ['opened']);
    await advance(30_000);
    assert.deepEqual(triggers(), ['opened'], '无身份时不会反复尝试');
    await host.webDavSettingsSync({ action: { operation: 'devices' }, createIdentity: true });
    await settle();
    assert.deepEqual(triggers(), ['opened', 'opened'], '登记后无需关闭再打开应用');

    await advance(5000);
    assert.deepEqual(triggers(), ['opened', 'opened']);
    await advance(1999);
    assert.equal(triggers().at(-1), 'opened', '定时触发遵循共享层的时间');
    await advance(1);
    assert.equal(triggers().at(-1), 'periodic');
    revision++;
    wakeDelay = 60_000;
    await advance(5000);
    assert.equal(triggers().at(-1), 'local_change', '其他原生页面或键盘导入造成的修订也会触发同步');

    hold = true;
    revision++;
    await advance(5000);
    const publishedBefore = published;
    const refreshedBefore = refreshed;
    host.setWebDavForeground(false);
    host.setWebDavForeground(true);
    await settle();
    const beforeManual = triggers().length;
    const manual = host.webDavSettingsSync({ action: { operation: 'scheduled', trigger: 'manual' } });
    await settle();
    assert.equal(triggers().length, beforeManual, '手动请求等正在执行的自动请求返回');
    host.setWebDavForeground(false);
    hold = false;
    release();
    await manual;
    await advance(120_000);
    assert.equal(triggers().length, beforeManual + 1, '已撤销的前台轮次不会在队列清空后发出请求');
    assert.equal(triggers().at(-1), 'manual');
    assert.equal(published, publishedBefore + 1, '已应用的下载仍需发布给键盘');
    assert.equal(refreshed, refreshedBefore + 1);

    reject = true;
    host.setWebDavForeground(true);
    await settle();
    const beforeRetry = triggers().length;
    await advance(59_999);
    assert.equal(triggers().length, beforeRetry);
    reject = false;
    await advance(1);
    assert.equal(triggers().length, beforeRetry + 1, '异步错误之后按一次延时重试');
    host.decidePrivacy(false);
    await advance(120_000);
    assert.equal(triggers().length, beforeRetry + 1, '撤回授权会取消已有前台计时器');
    host.decidePrivacy(true);
    await settle();
    await host.webDavSettingsSync({ action: { operation: 'configure', expected_revision: revision } });
    await settle();
    const stopped = triggers().length;
    await advance(120_000);
    assert.equal(triggers().length, stopped, '停用连接后不再排同步请求');
  } finally {
    host.setWebDavForeground(false);
    syntheticTransport = undefined;
    mock.timers.reset();
  }
}

async function checkEnglishPanel() {
  language = 'en';
  const panel = new Panel();
  let dialog;
  Object.assign(panel, {
    active: true, busy: false,
    getUIContext: () => ({ showAlertDialog(value) { dialog = value; } }),
    request: async () => reply({ network: true, report: { Ok: { conflicts: [] } } }),
  });
  panel.stop();
  assert.equal(dialog.title, 'Stop settings sync?');
  assert.equal(dialog.primaryButton.value, 'Cancel');
  panel.approve(other);
  assert.equal(dialog.title, 'Approve this device?');
  assert.equal(dialog.message, `Check the verification code ${other.code} shown on the other device.`);
  assert.equal(panel.deviceLabel(own), `This device · ${own.code}`);
  assert.equal(panel.deviceLabel(other), `Pending · ${other.code}`);
  assert.equal(panel.deviceLabel({ ...other, approved: true }), `Approved · ${other.code}`);
  await panel.perform(() => panel.sync());
  assert.equal(panel.message, 'Settings synced');
  panel.request = async () => JSON.stringify({ ok: false, error: 'conflict' });
  await panel.perform(() => panel.sync());
  assert.equal(panel.message, 'Settings changed. Reload before saving.');
}

checkSettingsFlow().then(async () => {
  checkCredentialIsolation();
  await checkEnglishPanel();
  await checkForegroundSync();
  console.log('鸿蒙原生 WebDAV 设置：离线保存、授权、设备批准、手动与前台自动同步、冲突、凭据隔离及英文反馈通过');
}).catch((error) => {
  console.error(error);
  process.exitCode = 1;
});
