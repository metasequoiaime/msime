// 执行实际会话方法，检查旧点选保留画面原始字段、失配时刷新且不上屏。
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');
const {stripTypeScriptTypes} = require('node:module');
const root = path.resolve(__dirname, '../entry/src/main/ets/keyboard');
const policy = fs.readFileSync(path.join(root, 'candidate/CandidatePresentationPolicy.ts'), 'utf8')
  .replace(/export /g, '');
const source = fs.readFileSync(path.join(root, 'KeyboardSession.ets'), 'utf8');
const viewSource = fs.readFileSync(path.join(root, 'KeyboardView.ets'), 'utf8');
function method(name, program = source) {
  const pattern = new RegExp(`^  (?:private )?${name}\\([^]*?^  }`, 'm');
  const match = program.match(pattern);
  assert.ok(match, `找不到会话方法 ${name}`);
  return match[0];
}
const names = ['choose', 'chooseDrawnCandidate', 'selectDrawnCandidate', 'selectEdge', 'allCandidates', 'pageCandidateIdentity',
  'promoteCandidate', 'fixCandidatePosition', 'clearCandidatePosition', 'removeCandidate',
  'removeManagedCandidate', 'chooseAny', 'refreshCandidateView', 'apply', 'applyView'];
const code = `${policy}\nclass Session {\n${names.map(name => method(name)).join('\n')}\n}`;
const calls = [];
const errors = [];
const action = name => (...args) => { calls.push([name, ...args]); return 'ok'; };
const client = {selectChecked: action('select'), pinCandidate: action('pin'),
  fixCandidatePosition: action('fix'), clearCandidatePosition: action('clear'),
  removeCandidate: action('remove'), selectAnyCandidateChecked: action('any'),
  view: action('view'), selectEdge: (...args) => { calls.push(['edge', ...args]);
    return JSON.stringify({ok:true,value:{commit:'字'}}); },
  allCandidates: () => JSON.stringify({ok:true,value:{generation:44,candidates:allRows}})};
const context = {client, JSON, Number, CandidateTextEdge: {FIRST: 0},
  CandidateManagementAction: {validatePosition: p => p, candidateActionsAvailable: () => true},
  KeyboardScheme: {engineSchemeName: () => ''}, SchemeTraits: {KOREAN: 1},
  EngineViewValuePolicy: {isObject: x => typeof x === 'object' && x !== null,
    isGeneration: Number.isSafeInteger, isValid: x => Number.isSafeInteger(x.generation)},
  CandidateGlossPolicy: {annotation: () => '', annotationIsTranslation: () => false,
    slotAnnotation: () => '', hunEum: () => ''},
  TranslationPolicy: {sourceGetsNoGloss: () => false}, CorrectionMarkPolicy: {confident: () => false},
  KeyboardLog: {error: e => errors.push(e)}};
const Session = vm.runInNewContext(`${stripTypeScriptTypes(code)}; Session`, context);
const session = new Session();
Object.assign(session, {handle: 7, generation: 40, translationPage: null,
  currentCandidates: [], visibleCandidateIndices: [], lastView: {scheme:0},
  apply: () => true, applyView: action('applyView'), candidateManagementAllowed: () => true,
  engineCandidateIndex: i => session.visibleCandidateIndices[i] ?? -1,
  candidateListOpen: () => false, asTraditional: s => `轉換${s}`});
const row = (index, generation = 42, source = 0) =>
  ({id: {session:7,generation,index}, source, text:`候选${index}`, highlighted:false});
const page = [row(10,42,15),row(11),row(12)];
session.currentCandidates = page;
session.lastView.candidates = page;
session.visibleCandidateIndices = [1,2];
session.choose(0); session.promoteCandidate(1); session.fixCandidatePosition(0, 2);
session.clearCandidatePosition(1); session.removeCandidate(0); session.removeManagedCandidate(1);
page[2].highlighted = true; session.selectEdge(0);
assert.deepEqual(calls.splice(0), [['select',7,42,11,'候选11',0],['pin',7,42,12],['fix',7,42,11,2],
  ['clear',7,42,12],['remove',7,42,11],['remove',7,42,12],['edge',7,42,12,0]]);
session.choose(7); session.choose(-1); assert.equal(calls.length, 0);
page[1].id.session = 8; session.choose(0); assert.equal(calls.length, 0);
let allRows = [row(0,44,15),row(1,44),row(20,44,3)];
const expanded = session.allCandidates();
assert.equal(expanded.length, 2);
assert.equal(expanded[1].text, '轉換候选20');
allRows = [row(0,44,15),row(1,44),row(21,44,2)];
session.allCandidates();
session.chooseAny(expanded[1]);
assert.deepEqual(calls.splice(0), [['any',7,44,20,'候选20',3]]);

// 网格为每个格子保留排版当时的候选，新列表同一个格子换词也不会改掉旧格的操作。
const drawingMethods = ['expandedRows', 'expandedCellKey'].map(name => method(name, viewSource));
const View = vm.runInNewContext(stripTypeScriptTypes(`class View {\n${drawingMethods.join('\n')}\n}; View`), {
  ExpandedCandidateLayout: {rows: (indices, spans) => [indices.map((index, i) => ({index, span: spans[i]}))]},
});
const view = Object.assign(new View(), {
  expanded, expandedIndices: () => [0, 1], expandedSpan: () => 1,
  expandedColumns: () => 2, expandedHighlighted: () => false,
});
const oldCell = view.expandedRows()[0][1];
const oldKey = view.expandedCellKey(oldCell);
view.expanded = session.allCandidates();
const newCell = view.expandedRows()[0][1];
assert.equal(oldCell.candidate.id.index, 20);
assert.equal(newCell.candidate.id.index, 21);
assert.notEqual(view.expandedCellKey(newCell), oldKey);

session.lastView.generation = 42;
session.refreshCandidateView(); assert.deepEqual(calls.splice(0), [['view',7],['applyView','ok']]);
// 代次没变（选词后的 render 已经换上新代次）时收起不再重画，避免在 onChanged 里重入 render。
session.lastView.generation = 44;
session.refreshCandidateView(); assert.deepEqual(calls.splice(0), []);

// 当前页的同一位置已经换成不同候选，点击仍提交画出来的原始候选。
const drawn = {text: '㐀試', selection: {id: {session:7,generation:42,index:12}, text:'㐀试', source:2}};
session.chooseDrawnCandidate(drawn, 1);
assert.deepEqual(calls.splice(0), [['select',7,42,12,'㐀试',2]]);
session.chooseDrawnCandidate({text:'旧译文',selection:null}, 1);
assert.deepEqual(calls.splice(0), []);

// 运行会话的真实回包处理，失配时只读视图，已经选出的组合前缀及拼写仍在。
const composingView = {generation:45, editing_text:'ceshi', phrase_prefix:'合成'};
session.apply = Session.prototype.apply;
session.applyView = Session.prototype.applyView;
session.exitTranslationPage = () => {};
session.applyGeneration = 0;
session.render = action('render');
session.editing = composingView.editing_text;
session.phrasePrefix = composingView.phrase_prefix;
session.inputClient = {};
session.insertEditorText = action('insert');
client.selectChecked = (...args) => {
  calls.push(['reject', ...args]);
  return JSON.stringify({ok:false,error:'candidate text does not match the current view'});
};
client.view = handle => {
  calls.push(['view', handle]);
  return JSON.stringify({ok:true,value:composingView});
};
session.chooseDrawnCandidate(drawn, 1);
assert.deepEqual(JSON.parse(JSON.stringify(calls.splice(0))), [
  ['reject',7,42,12,'㐀试',2], ['view',7], ['render',composingView],
]);
assert.equal(session.editing, 'ceshi');
assert.equal(session.phrasePrefix, '合成');
assert.deepEqual(errors, ['engine refused: candidate text does not match the current view']);
console.log('候选适配器：原始点选字段、失配保留组字、跨页、过滤与管理通过');
