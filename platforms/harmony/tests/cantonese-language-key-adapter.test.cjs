// 执行实际的会话和键盘方法：粤语有候选时按键盘上的语言键先上屏汉字，再切到英文；其余入口仍原样上屏。
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');
const {stripTypeScriptTypes} = require('node:module');
const root = path.resolve(__dirname, '../entry/src/main/ets/keyboard');
const read = file => fs.readFileSync(path.join(root, file), 'utf8');
const plain = file => read(file).replace(/^import [^]*?;$/gm, '').replace(/^export /gm, '')
  .replace(/^enum (\w+) \{([^]*?)^\}/gm, (_all, name, body) =>
    `const ${name} = {${body.replace(/^(\s*\w+) =/gm, '$1:')}};`);
function method(source, name) {
  const match = source.match(new RegExp(`^  (?:private )?${name}\\([^]*?^  }`, 'm'));
  assert.ok(match, `找不到方法 ${name}`);
  return match[0];
}
const session = read('KeyboardSession.ets');
const view = read('KeyboardView.ets');
const code = `${['SchemeTraits.ts', 'input/SchemeCompositionPolicy.ts', 'input/CompositionBoundaryPolicy.ts']
  .map(plain).join('\n')}
class KeyboardSession {
${['toggleLanguage', 'finishCompositionBoundary', 'finishComposition', 'rulesScheme', 'runToolbarButton']
    .map(name => method(session, name)).join('\n')}
}
class KeyboardView { ${method(view, 'toggleTouchLanguage')} }
({KeyboardSession, KeyboardView});`;
const context = {
  client: {setEnglishMode: (_handle, english) => { calls.push(english ? '英文' : '中文'); }},
  InputCommand: {COMMIT_RAW_WITHOUT_LEARNING: '原样', FINISH_COMPOSITION: '转换'},
  ToolbarButton: {INPUT_MODE: 0},
  KeyboardScheme: {usesHandwritingFace: () => false},
};
let calls = [];
const {KeyboardSession, KeyboardView} = vm.runInNewContext(
  stripTypeScriptTypes(code, {mode: 'strip'}), context);

function press(schemeName, candidates, options = {}) {
  calls = [];
  const live = Object.assign(new KeyboardSession(), {
    handle: 1, englishMode: false, localMode: 'none', schemeName,
    currentCandidates: Array.from({length: candidates}, () => ({})),
    composing: () => options.composing ?? true,
    modeScope: {remember() {}}, applyView() {}, refreshToolbar() {},
    command: value => { calls.push(value); return true; },
  });
  KeyboardSession.shared = live;
  if (options.toolbar) {
    live.runToolbarButton(0);
  } else {
    const face = Object.assign(new KeyboardView(), {
      english: false, clearHandwritingAfterLeaving() {},
      letterCase: {reset() {}, mode: () => 0},
    });
    face.toggleTouchLanguage();
    assert.equal(face.english, true);
  }
  return calls;
}

assert.deepEqual(press('cantonese', 3), ['转换', '英文'], '粤语有候选时先上屏汉字再切英文');
assert.deepEqual(press('cantonese', 0), ['原样', '英文'], '粤语没有候选时保留键入的内容');
assert.deepEqual(press('cantonese', 0, {composing: false}), ['英文'], '没有组字时只切语言');
assert.deepEqual(press('quanpin', 3), ['原样', '英文'], '全拼按语言键不变');
assert.deepEqual(press('zhuyin', 3), ['转换', '英文'], '注音按语言键不变');
assert.deepEqual(press('cantonese', 3, {toolbar: true}), ['原样', '英文'], '工具栏按钮不变');
console.log('粤语语言键适配：通过');
