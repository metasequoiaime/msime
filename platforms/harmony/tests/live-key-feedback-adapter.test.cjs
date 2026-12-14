// 执行原生镜像和会话的实际方法，模拟同一个编辑框里的键盘收到新振动配置。
const assert = require('node:assert/strict');
const fs = require('node:fs');
const { stripTypeScriptTypes } = require('node:module');
const path = require('node:path');
const vm = require('node:vm');

const root = path.resolve(__dirname, '../../..');
const source = path.join(root, 'platforms/harmony/entry/src/main/ets/keyboard');
const compiled = path.join(root, 'target/harmony-tests/entry/src/main/ets/keyboard');
const { KeyboardFeedback, HapticStrength } = require(path.join(compiled, 'KeyboardFeedback.js'));
const { KeyboardFeedbackBridge } = require(path.join(compiled, 'KeyboardFeedbackBridge.js'));
const { SharedStateSyncPolicy } = require(path.join(compiled, 'input/SharedStateSyncPolicy.js'));
const { UserWordsMirrorPolicy } = require(path.join(compiled, 'UserWordsMirrorPolicy.js'));
const {
  ABSENT_FINGERPRINT, SharedStateMirrorPolicy, SETTINGS_ENTRIES,
} = require(path.join(compiled, 'SharedStateMirrorPolicy.js'));

function method(file, name) {
  const sourceText = fs.readFileSync(path.join(source, file), 'utf8');
  const match = sourceText.match(new RegExp(`^  (?:private |static )?${name}\\([^]*?^  }`, 'm'));
  assert.ok(match, name);
  return match[0];
}

const program = `
class SharedStateSync {
  ${method('SharedStateSync.ets', 'keyboardSync')}
  ${method('SharedStateSync.ets', 'keyboardLiveSettingsPending')}
}
class KeyboardSession {
  ${method('KeyboardSession.ets', 'syncSharedState')}
  ${method('KeyboardSession.ets', 'pollSharedPreferences')}
  ${method('KeyboardSession.ets', 'importSettingsFeedback')}
  ${method('KeyboardSession.ets', 'readFeedback')}
  ${method('KeyboardSession.ets', 'refreshFeedback')}
}
`;
let privateFeedback = { ...KeyboardFeedback.DEFAULTS, incognito: true, haptics: false, floating: true };
let writeSucceeds = true;
let writes = 0;
let userWordsMark = 'old-words';
const KeyboardSession = vm.runInNewContext(`${stripTypeScriptTypes(program)}; KeyboardSession`, {
  SharedStateMirrorPolicy, SETTINGS_ENTRIES, SharedStateSyncPolicy,
  KeyboardFeedback, KeyboardFeedbackBridge,
  KeyboardFormFactor: { isDesktop: () => false },
  KeyboardLog: { info() {}, error(message) { assert.fail(message); } },
  SharedDictionaryResources: { removePrivateCopies() {} },
  UserWordsMirrorPolicy,
  UserWordsMirror: { fileMark: () => userWordsMark },
  fs: { accessSync: () => true },
});
KeyboardSession.feedbackFileIn = (directory) => `${directory}/key-feedback.json`;
KeyboardSession.readPrivateText = () => JSON.stringify(privateFeedback);
KeyboardSession.saveFeedbackIn = (_directory, value) => {
  writes++;
  if (!writeSucceeds) return false;
  privateFeedback = value;
  return true;
};

const initial = {
  format: 1,
  publisher: 'settings',
  entries: [
    { name: 'preferences', fingerprint: 'prefs', changedMs: 5 },
    { name: 'key-feedback', fingerprint: 'feedback-old', changedMs: 5 },
  ],
  applied: [],
};
let manifest = initial;
let record = null;
for (const { name, fingerprint } of initial.entries) {
  record = SharedStateMirrorPolicy.recordImport(record, name, fingerprint);
}
const desired = JSON.stringify({
  ...KeyboardFeedback.DEFAULTS, haptics: true, strength: HapticStrength.HEAVY, keyPopup: false,
});
let document = desired;
const mirror = {
  manifest(publisher) { return publisher === 'settings' ? manifest : null; },
  importRecord() { return record; },
  userWordsFile(publisher) {
    assert.equal(publisher, 'settings');
    return '/synthetic/user-words';
  },
  importFrom(_publisher, entries, fullMode, handlers) {
    const imported = [];
    for (const entry of SharedStateMirrorPolicy.pending(manifest, record, null, entries, fullMode)) {
      assert.equal(entry.name, 'key-feedback');
      const absent = entry.fingerprint === ABSENT_FINGERPRINT;
      if (handlers.beforeFile(entry.name, absent ? null : document, absent) !== 'handled') continue;
      record = SharedStateMirrorPolicy.recordImport(record, entry.name, entry.fingerprint);
      imported.push(entry.name);
    }
    return imported;
  },
};
const keyboard = new KeyboardSession();
keyboard.sharedMirror = mirror;
keyboard.sharedFullMode = () => false;
keyboard.stateDirectory = '/synthetic/keyboard';
keyboard.localMode = 'none';
keyboard.liveSettingsToken = SharedStateSyncPolicy.liveSettingsToken(initial, false);
keyboard.composing = () => false;
keyboard.userWordsDue = false;
keyboard.userWordsMergedMark = userWordsMark;
keyboard.personalDictionarySettled = true;
let dictionaryDrains = 0;
keyboard.schedulePersonalDictionaryDrain = () => dictionaryDrains++;
let feedbackApplied = 0;
keyboard.feedbackFile = () => '/synthetic/keyboard/key-feedback.json';
keyboard.configureSounds = () => feedbackApplied++;
let viewFeedback = null;
keyboard.onViewFeedbackReloaded = (feedback) => { viewFeedback = feedback; };
keyboard.reloadChangedPreferences = () => assert.fail('按键反馈更新不应重建会话');

keyboard.pollSharedPreferences();
assert.equal(writes, 0);
manifest = {
  ...initial,
  entries: [initial.entries[0], { name: 'key-feedback', fingerprint: 'feedback-new', changedMs: 6 }],
};
keyboard.composing = () => true;
keyboard.pollSharedPreferences();
assert.equal(writes, 0, '正在组字时延后导入');

keyboard.composing = () => false;
document = null;
keyboard.pollSharedPreferences();
assert.equal(writes, 0, '暂时读不到共享文件时等待下次轮询');
assert.equal(keyboard.liveSettingsToken, SharedStateSyncPolicy.liveSettingsToken(initial, false));

document = desired;
writeSucceeds = false;
keyboard.pollSharedPreferences();
assert.equal(writes, 1);
assert.equal(feedbackApplied, 0, '未保存的镜像不应生效');
assert.equal(keyboard.liveSettingsToken, SharedStateSyncPolicy.liveSettingsToken(initial, false));

writeSucceeds = true;
keyboard.pollSharedPreferences();
assert.equal(writes, 2, '反馈写入失败后下次轮询重试');
assert.equal(feedbackApplied, 1);
assert.equal(privateFeedback.haptics, true);
assert.equal(privateFeedback.strength, HapticStrength.HEAVY);
assert.equal(privateFeedback.incognito, true, '应用端的旧反馈不能关掉键盘隐私模式');
assert.equal(privateFeedback.floating, true);
assert.equal(viewFeedback.keyPopup, false, '已显示的键盘视图立即收到新反馈');
keyboard.pollSharedPreferences();
assert.equal(writes, 2, '已导入的反馈不重复写入');
assert.equal(feedbackApplied, 1);

// 设置端清单删除了条目时，键盘保留本地按键反馈和隐私状态。
manifest = {
  ...initial,
  entries: [initial.entries[0], { name: 'key-feedback', fingerprint: ABSENT_FINGERPRINT, changedMs: 7 }],
};
keyboard.pollSharedPreferences();
assert.equal(writes, 2);
assert.equal(privateFeedback.incognito, true);
assert.equal(viewFeedback.haptics, true);
assert.equal(keyboard.liveSettingsToken, SharedStateSyncPolicy.liveSettingsToken(manifest, false));

assert.equal(dictionaryDrains, 0, '旧的词条发布无需重排任务');
userWordsMark = 'new-words';
keyboard.syncSharedState();
assert.equal(dictionaryDrains, 1, '设置端有新词条时仍排一次空闲重建');
assert.equal(keyboard.userWordsDue, true);
assert.equal(keyboard.personalDictionarySettled, false);

console.log('键盘可见时刷新反馈与视图，组字期间延迟，读写失败可重试，保留本地隐私状态');
