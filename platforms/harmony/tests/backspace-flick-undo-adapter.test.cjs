// 执行 KeyboardSession.ets 里删除键滑动的实际方法。编辑器替身照 ArkUI 文本框的行为：读取按 UTF-16 单元截取；删除排队到下一次布局才生效，按整个表情计数。
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');
const {stripTypeScriptTypes} = require('node:module');
const root = path.resolve(__dirname, '../entry/src/main/ets/keyboard');
const read = file => fs.readFileSync(path.join(root, file), 'utf8');
const strip = text => text.replace(/^import .+;$/gm, '').replace(/^export /gm, '');
const session = read('KeyboardSession.ets');
const start = session.indexOf('  flickBackspace(action: BackspaceFlickAction): void {');
const end = session.indexOf('  /** Throw the composition away without committing it', start);
assert.ok(start >= 0 && end > start, '找不到删除键滑动的代码');
const constants = session.match(/^  private static readonly FLICK_[^;]+;$/gm).join('\n');
const program = `${strip(read('TextPolicy.ts'))}\n${strip(read('input/BackspaceFlickPolicy.ts'))}
class KeyboardSession {
${constants}
${session.slice(start, end)}
}
({KeyboardSession, BackspaceFlickAction});`;
const errors = [];
const {KeyboardSession, BackspaceFlickAction: action} = vm.runInNewContext(
  stripTypeScriptTypes(program, {mode: 'transform'}),
  {KeyboardLog: {error: message => errors.push(message)}, describeError: String});

const segments = new Intl.Segmenter('zh', {granularity: 'grapheme'});
const clusters = text => [...segments.segment(text)].map(item => item.segment);

function editor(before, after = '', selected = '') {
  const state = {before, after, selected, queued: [], longest: 0, reads: 0};
  const client = {
    getForwardSync(length) {
      if (++state.reads > 50) throw new Error('反复读取同一段文本');
      if (state.limit !== undefined && length > state.limit) throw new Error('synthetic limit');
      return state.before.slice(Math.max(0, state.before.length - length));
    },
    getBackwardSync: length => state.after.slice(0, length),
    getTextIndexAtCursorSync: () => state.before.length,
    deleteForwardSync(count) {
      if (state.selected.length > 0) state.selected = '';
      else state.queued.push(count);
    },
    insertTextSync: text => { state.before += text; },
  };
  const keyboard = new KeyboardSession();
  Object.assign(keyboard, {
    inputClient: client, editorGeneration: 1, spaceTapSelectionCollapsed: selected.length === 0,
    backspaceFlickUndo: null, backspaceFlickOneUndo: null, composing: () => false,
    editEditorSync: edit => edit(), deleteEditorBackwardSync: count => client.deleteForwardSync(count),
  });
  return {
    state, keyboard,
    flick(kind) { state.reads = 0; keyboard.flickBackspace(kind); },
    layout() {
      for (const count of state.queued.splice(0)) state.before = clusters(state.before).slice(0, -count).join('');
    },
  };
}

// 左滑删一个，右滑原样补回。
for (const last of ['字', 'a', '🙂', '👨‍👩‍👧', '👍🏽', '🇨🇳', '1️⃣']) {
  for (const lead of ['', '甲乙', '🙂'.repeat(40) + 'x']) {
    const field = editor(lead + last, '后文');
    field.flick(action.DELETE_ONE);
    field.layout();
    assert.equal(field.state.before, lead, `左滑删掉 ${last}`);
    field.flick(action.RESTORE_ONE);
    assert.equal(field.state.before, lead + last, `右滑补回 ${last}`);
    field.flick(action.RESTORE_ONE);
    assert.equal(field.state.before, lead + last, '只补一次');
  }
}

// 上滑清空，下滑原样补回；长文也只补一份。
for (const text of ['一句话', '带🙂的👨‍👩‍👧文字', '长文🙂'.repeat(5000)]) {
  const field = editor(text, '后文');
  field.flick(action.CLEAR);
  field.layout();
  assert.equal(field.state.before, '');
  field.flick(action.RESTORE);
  assert.equal(field.state.before, text);
  assert.equal(field.state.after, '后文');
}

// 选中了文字：清空连选区一起去掉；左滑只去掉选区，没有可以补回的字。
const selection = editor('前文', '后文', '选中');
selection.flick(action.CLEAR);
selection.layout();
assert.deepEqual([selection.state.before, selection.state.selected], ['', '']);
const selectedOne = editor('前文', '后文', '选中');
selectedOne.flick(action.DELETE_ONE);
selectedOne.layout();
selectedOne.flick(action.RESTORE_ONE);
assert.equal(selectedOne.state.before, '前文');

// 光标前没有文字时不发删除；接着又打了字就不再补回。
const empty = editor('', '后文');
empty.flick(action.DELETE_ONE);
empty.flick(action.CLEAR);
assert.equal(empty.state.queued.length, 0);
const typed = editor('甲乙');
typed.flick(action.DELETE_ONE);
typed.layout();
typed.state.before += '新';
typed.flick(action.RESTORE_ONE);
assert.equal(typed.state.before, '甲新');
assert.deepEqual(errors, []);

// 编辑器一次给不了太长的文本时，仍清掉读到的那一段。
const limited = editor('长'.repeat(5000));
limited.state.limit = 4096;
limited.flick(action.CLEAR);
limited.layout();
assert.equal(limited.state.before.length, 5000 - 4096);
assert.equal(errors.length, 1);
console.log('Harmony backspace flick: deletes and undo keep whole characters and one copy of the text');
