// 执行实际会话方法，检查旧点选保留画面原始字段、失配时刷新且不上屏。
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');
const {stripTypeScriptTypes} = require('node:module');
const root = path.resolve(__dirname, '../entry/src/main/ets/keyboard');
const policies = ['Utf8.ts', 'TextPolicy.ts', 'AiGenerationGate.ts',
  'candidate/CandidatePresentationPolicy.ts', 'candidate/CandidateGlossLayoutPolicy.ts',
  'candidate/CandidateGlossPolicy.ts', 'candidate/TranslationPolicy.ts', 'candidate/CandidateWrapPolicy.ts',
  'candidate/ExpandedCandidateLayout.ts', 'candidate/CorrectionMarkPolicy.ts',
  'candidate/CandidateCorrectionDisplayPolicy.ts']
  .map(file => fs.readFileSync(path.join(root, file), 'utf8').replace(/^import .+;$/gm, '').replace(/export /g, ''));
const source = fs.readFileSync(path.join(root, 'KeyboardSession.ets'), 'utf8');
const viewSource = fs.readFileSync(path.join(root, 'KeyboardView.ets'), 'utf8');
function method(name, program = source) {
  const pattern = new RegExp(`^  (?:private )?(?:static )?${name}\\([^]*?^  }`, 'm');
  const match = program.match(pattern);
  assert.ok(match, `找不到会话方法 ${name}`);
  return match[0];
}
const names = ['choose', 'chooseDrawnCandidate', 'selectDrawnCandidate', 'selectEdge', 'allCandidates', 'pageCandidateIdentity',
  'promoteCandidate', 'fixCandidatePosition', 'clearCandidatePosition', 'removeCandidate',
  'removeManagedCandidate', 'chooseAny', 'refreshCandidateView', 'apply', 'applyView', 'candidateCorrection',
  'render', 'publishCurrentCandidates', 'translationReserved', 'applyCandidateGloss'];
const viewNames = ['candidateLabel', 'expandedLabel', 'expandedCandidateText', 'expandedSpan', 'expandedRows', 'expandedCellKey'];
const viewMethods = viewNames.map(name => method(name, viewSource));
const code = `${policies.join('\n')}\nclass KeyboardSession {\n${names.map(name => method(name)).join('\n')}
  static drawnReading(view: {preedit: string}): string { return view.preedit; }
  static drawnCaret(): number { return 0; }
}\nclass View {\n${viewMethods.join('\n')}\n}`;
const calls = [];
const errors = [];
const action = name => (...args) => { calls.push([name, ...args]); return 'ok'; };
const client = {selectChecked: action('select'), pinCandidate: action('pin'),
  fixCandidatePosition: action('fix'), clearCandidatePosition: action('clear'),
  removeCandidate: action('remove'), selectAnyCandidateChecked: action('any'),
  view: action('view'), selectEdge: (...args) => { calls.push(['edge', ...args]);
    return JSON.stringify({ok:true,value:{commit:'字'}}); },
  allCandidates: () => JSON.stringify({ok:true,value:{generation:44,preedit:'siton',candidates:allRows}})};
const context = {client, JSON, Number, CandidateTextEdge: {FIRST: 0},
  CandidateManagementAction: {validatePosition: p => p, candidateActionsAvailable: () => true},
  KeyboardScheme: {engineSchemeName: () => ''}, SchemeTraits: {KOREAN: 1},
  EngineViewValuePolicy: {isObject: x => typeof x === 'object' && x !== null, isValid: x => Number.isSafeInteger(x.generation),
    isGeneration: Number.isSafeInteger},
  KeyboardFormFactor: {isDesktop: () => false},
  KoreanCompositionPolicy: {active: () => false},
  NextWordPredictionPolicy: {candidateWindowWanted: () => true, showing: () => false},
  HardwareKeyRouter: {composing: () => true},
  WubiCodeHintPolicy: {hint: () => '', typed: () => ''},
  ChineseSymbolFaces: new Proxy({}, {get: () => () => ''}),
  CandidatePronunciationPolicy: {accessibilitySuffix: () => ''},
  KeyAccessibilityPolicy: {candidate: (_number, word, _hint, suffix) => word + suffix},
  EXPANDED_CELL_PADDING_VP: 6,
  EXPANDED_GAP_VP: 4,
  KeyboardLog: {error: e => errors.push(e)}};
const {Session, View} = vm.runInNewContext(`${stripTypeScriptTypes(code)}; ({Session: KeyboardSession, View})`, context);
const session = new Session();
Object.assign(session, {handle: 7, generation: 40, translationPage: null,
  currentCandidates: [], visibleCandidateIndices: [], lastView: {scheme:0},
  apply: () => true, applyView: action('applyView'), candidateManagementAllowed: () => true,
  engineCandidateIndex: i => session.visibleCandidateIndices[i] ?? -1,
  candidateListOpen: () => false, asTraditional: s => `轉換${s}`});
const row = (index, generation = 42, source = 0) =>
  ({id: {session:7,generation,index}, source, text:`候选${index}`, highlighted:false, annotation:''});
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
const drawingView = Object.assign(new View(), {
  expanded, expandedIndices: () => [0, 1], expandedSpan: () => 1,
  expandedColumns: () => 2, expandedHighlighted: () => false,
});
const oldCell = drawingView.expandedRows()[0][1];
const oldKey = drawingView.expandedCellKey(oldCell);
drawingView.expanded = session.allCandidates();
const newCell = drawingView.expandedRows()[0][1];
assert.equal(oldCell.candidate.id.index, 20);
assert.equal(newCell.candidate.id.index, 21);
assert.notEqual(drawingView.expandedCellKey(newCell), oldKey);

session.lastView.generation = 42;
session.refreshCandidateView(); assert.deepEqual(calls.splice(0), [['view',7],['applyView','ok']]);
// 代次没变（选词后的 render 已经换上新代次）时收起不再重画，避免在 onChanged 里重入 render。
session.lastView.generation = 44;
session.refreshCandidateView(); assert.deepEqual(calls.splice(0), []);
console.log('候选适配器：跨页选择、过滤、管理、展开和收起刷新通过');

// 新偏好使用真正的渲染、释义重画、展开和读屏路径，选择仍传原始候选身份。
Object.assign(allRows[1], {annotation:'siton', corrected:true, confident_correction:true, translation:'sample'});
Object.assign(allRows[2], {annotation:'AB', corrected:true});
allRows.push({...row(23,44), annotation:'siton'});
allRows.push({...row(22,44,6), translation:'emoji sample'});
const engineView = {candidates:allRows, generation:44, editing_text:"SI'TON", preedit:"si'ton", local_mode:'none'};
const view = new View();
Object.assign(view, {expandedFontSize: () => 16, expandedColumnWidth: () => 65,
  expandedInnerWidth: () => 272, expandedColumns: () => 4});
let strip;
const noOp = () => {};
Object.assign(session, {asTraditional: s => s, candidateGlossEnabled:true, candidatePronunciation:() => '',
  resolvePronunciations:noOp, compositionInField:() => false,
  syncPreview:noOp, refreshToolbar:noOp, scheduleOnlineProviders:noOp, scheduleTranslations:noOp,
  schedulePauseRerank:noOp, refreshCaretSuggestions:noOp,
  onChanged: frame => {strip = frame.candidates;}});
for (const display of [undefined, 'full', 'marker', 'hidden', 'invalid']) {
  session.preparedPreferences = {candidate_correction_display:display};
  session.render(engineView);
  const redrawn = strip;
  session.publishCurrentCandidates();
  assert.deepEqual(strip, redrawn);
  view.expanded = session.allCandidates();
  view.expandedGlossLine = index => view.expanded[index].annotation;
  const hidden = display === 'hidden';
  const marker = display === 'marker';
  const annotation = hidden || marker ? 'sample' : 'siton';
  for (const entries of [strip, view.expanded]) {
    assert.equal(entries[0].annotation, annotation);
    assert.equal(entries[0].annotationIsTranslation, hidden || marker);
    assert.equal(entries[0].confidentCorrection, !hidden);
    assert.equal(entries[1].annotation, 'AB');
    assert.equal(entries[1].correctionMarker, marker);
    assert.equal(entries[2].annotation, 'siton');
    assert.equal(entries[2].correctionMarker, false);
  }
  assert.equal(strip[0].badge, marker ? ' *' : '');
  assert.equal(view.expandedCandidateText(view.expanded[0]), marker ? '候选1 *' : '候选1');
  assert.equal(view.expandedSpan(0), marker ? 2 : 1);
  assert.equal(view.candidateLabel(strip[0], 0).includes('已纠正'), !hidden);
  assert.equal(view.expandedLabel(0).includes('已纠正'), !hidden);
  assert.equal(view.candidateLabel(strip[1], 1).includes('已纠正'), marker);
  assert.equal(view.expandedLabel(1).includes('已纠正'), marker);
  session.choose(0); session.chooseAny(view.expanded[1]);
  assert.deepEqual(calls.splice(0), [['select',7,44,1,'候选1',0],['any',7,44,21,'候选21',2]]);
}
console.log('候选纠错：三档投影、释义重画、展开、读屏和原身份选择通过');

// 候选翻译与离线释义各自能打开显示，特殊来源在三条路径都不带释义。
Object.assign(session, {preparedPreferences:{candidate_correction_display:'hidden'},
  installedOfflineGlosses:() => [], candidatePronunciations:new Map()});
const providers = {translation_target_language:'en', custom_translation:{enabled:false, endpoint:''},
  niutrans:{enabled:false, app_id:'', apikey:''}, tencent_tmt:{enabled:false, secret_id:'', secret_key:''}};
for (const [offline, online] of [[false, false], [true, false], [false, true]]) {
  session.candidateEnglishGloss = offline;
  session.applyCandidateGloss({...providers, candidate_translations:online});
  session.render(engineView);
  const initial = strip;
  session.publishCurrentCandidates();
  for (const entries of [initial, strip, session.allCandidates()]) {
    assert.equal(entries[0].annotation, offline || online ? 'sample' : '');
    assert.equal(entries[0].annotationIsTranslation, offline || online);
    assert.equal(entries[3].annotation, '');
    assert.equal(entries[3].annotationIsTranslation, false);
  }
}
console.log('候选翻译：独立开关、特殊来源过滤和三个展示路径通过');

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
