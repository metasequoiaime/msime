// 日语九键的删除一次删掉一整个假名：执行 `KeyboardSession.ets` 的真实方法，引擎换成只会退格和转读音的替身。
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');
const {stripTypeScriptTypes} = require('node:module');
const root = path.resolve(__dirname, '../entry/src/main/ets/keyboard');
const read = file => fs.readFileSync(path.join(root, file), 'utf8');
const plain = file => read(file).replace(/^import .+;$/gm, '').replace(/export /g, '');
const source = read('KeyboardSession.ets');
function method(name) {
  const match = source.match(new RegExp(`^  (?:private )?${name}\\([^]*?^  }`, 'm'));
  assert.ok(match, `找不到会话方法 ${name}`);
  return match[0];
}
const names = ['backspace', 'backspaceReading', 'flickBackspace', 'flickDeleteOne'];
const code = `${plain('input/JapaneseNineKeyLayout.ts')}
class KeyboardSession {\n${names.map(method).join('\n')}\n}
({KeyboardSession, JapaneseNineKeyLayout})`;
const flick = {CLEAR: 1, RESTORE: 2, DELETE_ONE: 3, RESTORE_ONE: 4};
const {KeyboardSession, JapaneseNineKeyLayout} = vm.runInNewContext(stripTypeScriptTypes(code), {
  InputCommand: {BACKSPACE: 0}, BackspaceFlickAction: flick,
  BackspaceHoldPolicy: {deletesEditor: handled => !handled}, KeyboardLog: {error: assert.fail},
});

// 每个假名和它的罗马字都取自键面和小假名面板，替身按最长匹配转换；末尾单个 n 留作字母，与引擎的 `display_reading` 一致。
const kana = new Map();
for (const entry of [...JapaneseNineKeyLayout.keys(), ...JapaneseNineKeyLayout.variants()]) {
  entry.strokes.forEach((stroke, index) => { if (stroke) kana.set(stroke, entry.kana[index]); });
}
function displayReading(raw) {
  let result = '';
  for (let at = 0; at < raw.length;) {
    const length = [4, 3, 2, 1].find(size => kana.has(raw.slice(at, at + size)) && at + size <= raw.length);
    if (length === undefined) return result + raw.slice(at);
    result += kana.get(raw.slice(at, at + length));
    at += length;
  }
  return result;
}

function open(raw, changes = {}) {
  const session = Object.assign(new KeyboardSession(), {raw, editorDeletes: 0, inputClient: {}});
  session.composing = () => session.raw.length > 0;
  session.publish = () => {
    session.lastView = {editing_text: session.raw, caret_position: session.raw.length, local_mode: 'none',
      display_reading: displayReading(session.raw), ...changes};
  };
  session.command = () => {
    if (session.raw.length === 0) return false;
    session.raw = session.raw.slice(0, -1);
    session.publish();
    return true;
  };
  session.deleteEditorBackwardSync = count => { session.editorDeletes += count; };
  session.refreshEnglishSuggestions = () => {};
  session.publish();
  return session;
}

let checked = 0;
for (const stroke of kana.keys()) {
  // 单独一个假名删完即空，接在别的假名后面只删它自己。
  for (const prefix of ['', 'ka']) {
    const session = open(prefix + stroke);
    session.backspace(true);
    assert.equal(session.raw, prefix, `删除 ${kana.get(stroke)}（${stroke}）后剩下 ${session.raw}`);
    assert.equal(session.editorDeletes, 0);
    checked++;
  }
}
assert.ok(checked > 100);

let session = open('kachi');
session.flickBackspace(flick.DELETE_ONE, true);
assert.equal(session.raw, 'ka', '短滑删一个也删整个假名');

// 26 键和实体键盘照旧一次一个字母。
session = open('kachi');
session.backspace();
assert.equal(session.raw, 'kach');

// 没有组字时删编辑框里的字，且只删一个。
session = open('');
session.backspace(true);
assert.equal(session.editorDeletes, 1);

// 光标不在末尾、本地模式、旧的原生库没有这个字段：只删一次。
for (const changes of [{caret_position: 0}, {local_mode: 'emoji'}, {display_reading: undefined}]) {
  session = open('kachi', changes);
  session.backspace(true);
  assert.equal(session.raw, 'kach', JSON.stringify(changes));
}

// 键面把「正在画假名键面」交给会话。
const view = read('KeyboardView.ets');
assert.match(view, /if \(!repeated\) \{\n\s+KeyboardSession\.shared\.backspace\(this\.japanese\);/);
assert.match(view, /KeyboardSession\.shared\.flickBackspace\(action, this\.japanese\);/);
console.log(`日语九键删除：${checked} 种假名组合一次删净`);
