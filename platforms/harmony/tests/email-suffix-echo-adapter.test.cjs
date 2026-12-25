// 执行 KeyboardSession.ets 里上屏、回报和邮箱后缀的实际方法。编辑器替身照 ArkUI 文本框的行为：改动排队到下一次布局才落地，随后先报 textChange 再报 selectionChange。
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');
const {stripTypeScriptTypes} = require('node:module');
const root = path.resolve(__dirname, '../entry/src/main/ets/keyboard');
const read = file => fs.readFileSync(path.join(root, file), 'utf8');
const source = read('KeyboardSession.ets');
const method = name => {
  const match = source.match(new RegExp(`^  (?:private )?${name}\\([^]*?^  }`, 'm'));
  assert.ok(match, `找不到会话方法 ${name}`);
  return match[0];
};
const methods = ['editorTextChanged', 'editorSelectionChanged', 'insertEditorText', 'insertEditorTextSync',
  'editEditorSync', 'refreshCaretSuggestions', 'contextBeforeCaret', 'refreshEnglishSuggestions',
  'refreshEmailSuffixes', 'emailSuffixesReadContext', 'matchEmailSuffixes', 'publishEmailSuffixes',
  'englishWordBeforeCursor'];
const policies = ['TextPolicy.ts', 'input/EditEchoLedger.ts', 'input/CaretContextEcho.ts', 'input/EmailSuffixPolicy.ts',
  'input/EnglishSuggestionPolicy.ts'].map(file => read(file).replace(/^import [^;]+;$/gm, '').replace(/^export /gm, ''));
const context = {KeyboardLog: {error: message => { throw new Error(message); }}, describeError: String,
  KeyboardFormFactor: {isDesktop: () => false}, Date};
const {Session, EditEchoLedger, CaretContextEcho} = vm.runInNewContext(stripTypeScriptTypes(
  `${policies.join('\n')}\nclass Session {\n${methods.map(method).join('\n')}\n}\n({Session, EditEchoLedger, CaretContextEcho});`,
  {mode: 'transform'}), context);

function fixture({english = true} = {}) {
  const editor = {text: '', queued: [], reads: 0};
  const session = new Session();
  const words = [];
  const nothing = () => {};
  Object.assign(session, {
    inputClient: {
      getForwardSync(length) { editor.reads++; return editor.text.slice(-length); },
      insertTextSync: text => { editor.queued.push(before => before + text); },
      insertText: async text => { editor.queued.push(before => before + text); },
      deleteForwardSync: count => { editor.queued.push(before => before.slice(0, -count)); },
    },
    ownEdits: new EditEchoLedger(), caretContextEcho: new CaretContextEcho(), emailSuffixMatch: null,
    previewText: '', commitSynchronously: false, phraseCursor: null, phraseCursorEditing: false,
    editorGeneration: 1, applyGeneration: 1, editorAttributesKnown: true, traits: {password: false},
    doubleSpacePeriod: {clear: nothing}, composing: () => false, englishCorrectionEnabled: () => english,
    englishSuggestionsApply: () => english, suggestEnglish: word => words.push(word),
    clearEnglishSuggestions: nothing, cancelPhraseCursor: nothing, invalidateReplyContext: nothing,
    refocusAfterExternalEdit: nothing,
  });
  // 新输入框的第一次回报。
  session.caretContextEcho.textChanged(false, false, 0);
  return {
    editor, session, words,
    suffixes: () => session.emailSuffixMatch?.suffixes.length ?? 0,
    type(text) { session.insertEditorText(text); session.refreshCaretSuggestions(); },
    layout() {
      for (const change of editor.queued.splice(0)) {
        editor.text = change(editor.text);
        session.editorTextChanged(editor.text.length);
        session.editorSelectionChanged();
      }
    },
  };
}

for (const english of [true, false]) {
  const field = fixture({english});
  for (const letter of 'me@') { field.type(letter); field.layout(); }
  assert.equal(field.suffixes(), 17, '打到 @ 就给后缀，不用再按一键');
  field.type('g');
  field.layout();
  assert.ok(field.session.emailSuffixMatch.suffixes.every(suffix => suffix.startsWith('@g')), '按已打的域名筛选');
  field.session.editEditorSync(() => field.session.inputClient.deleteForwardSync(2));
  field.layout();
  assert.equal(field.editor.text, 'me');
  assert.equal(field.suffixes(), 0, '删掉 @ 就收起');
  if (english) assert.equal(field.words.at(-1), 'me', '英文补全按落地后的词查');
}

// 每个字母最多读两次：上屏后一次，回报时一次。
const counted = fixture();
counted.type('h');
counted.layout();
counted.editor.reads = 0;
counted.type('i');
counted.layout();
assert.equal(counted.editor.reads, 2);
// 点到 `me@` 后面照常重读；选中文字时英文补全收起，后缀照旧匹配。
counted.editor.text = 'me@';
counted.session.editorSelectionChanged();
assert.equal(counted.suffixes(), 17);
console.log('Harmony email suffixes: the @ that was just typed is matched once the editor shows it');
