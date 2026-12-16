// 执行原生设置页和宿主请求方法，网盘返回由合成设备场景提供。
const assert = require('node:assert/strict');
const fs = require('node:fs');
const { stripTypeScriptTypes } = require('node:module');
const path = require('node:path');
const vm = require('node:vm');

const pages = path.join(__dirname, '../entry/src/main/ets/pages');
const modulePath = path.resolve(__dirname, '../../../target/harmony-tests/entry/src/main/ets/pages/WebDavSettingsSync.js');
const { WebDavSettingsSync } = require(modulePath);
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

function methods(file, names) {
  const source = fs.readFileSync(path.join(pages, file), 'utf8');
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
  ${methods('Settings.ets', ['webDavSettingsSync', 'loadPreferences', 'savePreferences'])}
}
class Panel {
  ${methods('WebDavSettingsSyncPanel.ets', ['execute', 'perform', 'operationError', 'reload', 'applyConfiguration', 'readDevice', 'save', 'stop', 'listDevices', 'approve', 'sync', 'deviceLabel'])}
}
`;
const { Host, Panel } = vm.runInNewContext(
  `${stripTypeScriptTypes(program)}; ({ Host, Panel })`,
  {
    client, WebDavSettingsSync, $r: resourceText, HarmonyPrivacyConsent: { networkAllowed: () => allowed },
    PreferencesErrorCode: { rewrite: text => text },
    HarmonyTelemetry: { preferencesChanged() {} },
  },
);

async function checkSettingsFlow() {
  const host = new Host();
  host.stateDirectory = '/synthetic/settings';
  host.schedulePublish = () => published++;
  host.refreshPreferencesIfChanged = () => refreshed++;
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

  const host = new Host();
  host.stateDirectory = '/synthetic/settings';
  host.schedulePublish = () => {};
  host.rememberRevision = () => {};
  const sharedPage = JSON.parse(host.loadPreferences()).value;
  assert.equal(sharedPage.preferences.settings_sync_webdav, undefined);
  sharedPage.preferences.scheme = 'shuangpin';
  const saved = JSON.parse(host.savePreferences(revision, JSON.stringify(sharedPage))).value;
  assert.equal(saved.preferences.scheme, 'shuangpin');
  assert.equal(saved.preferences.settings_sync_webdav, undefined);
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
  console.log('鸿蒙原生 WebDAV 设置：离线保存、授权、设备批准、手动同步、冲突、凭据隔离及英文反馈通过');
}).catch((error) => {
  console.error(error);
  process.exitCode = 1;
});
