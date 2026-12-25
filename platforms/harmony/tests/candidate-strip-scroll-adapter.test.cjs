// 执行 KeyboardView.ets 里横向候选条回到开头的实际方法和实际规则，滚动控制器用替身；候选条的绑定没有 ArkUI 可跑，只核对源码接线。
const assert = require('node:assert/strict');
const fs = require('node:fs');
const path = require('node:path');
const vm = require('node:vm');
const {stripTypeScriptTypes} = require('node:module');
const root = path.resolve(__dirname, '../entry/src/main/ets/keyboard');
const view = fs.readFileSync(path.join(root, 'KeyboardView.ets'), 'utf8');
const method = view.match(/^  private returnCandidateStripToStart\([^]*?^  }/m);
assert.ok(method, '找不到候选条回到开头的方法');
const policy = fs.readFileSync(path.join(root, 'candidate/CandidateStripScrollPolicy.ts'), 'utf8').replace(/^export /gm, '');

assert.match(view, /this\.candidates = state\.candidates;\n\s*this\.returnCandidateStripToStart\(state\);/,
  '每次回报都要过一遍规则');
const strip = view.match(/Scroll\(this\.candidateStripScroller\) \{[^]*?\.onDisAppear\([^]*?\}\)/);
assert.ok(strip && strip[0].includes('this.candidateChip(candidate, index)'), '滚动控制器要绑在画候选的那一条上');
assert.match(strip[0], /\.onAppear\([^]*?candidateStripShown = true[^]*?\.onDisAppear\([^]*?candidateStripShown = false/);

const session = {generation: 1, candidateListIdentity() { return `7:${this.generation}`; }};
const View = vm.runInNewContext(
  `${stripTypeScriptTypes(`${policy}\nclass View { ${method[0]} }`)}; View;`, {KeyboardSession: {shared: session}});

const typed = {editing: 'ni', editingCaret: 2, page: 0, scheme: 0, localMode: '', nineKeySingleCharacter: false,
  nineKeyStrokes: '', prediction: false};
/** 先显示 `before` 并往后滑，再来一次 `after` 回报；返回候选条是否回到开头。每次回报都换一代候选。 */
function returns(before, after, {shown = true, sameGeneration = false} = {}) {
  const strip = new View();
  let returned = false;
  strip.candidateStripShown = false;
  strip.candidateStripIdentity = '';
  strip.candidateStripScroller = {scrollTo: ({xOffset, yOffset}) => {
    assert.ok(strip.candidateStripShown, '候选条没画出来时不能动滚动控制器');
    assert.deepEqual([xOffset, yOffset], [0, 0]);
    returned = true;
  }};
  strip.returnCandidateStripToStart(before);
  strip.candidateStripShown = shown;
  if (!sameGeneration) session.generation++;
  strip.returnCandidateStripToStart(after);
  return returned;
}
const change = fields => returns(typed, {...typed, ...fields});
assert.equal(change({editing: 'nih', editingCaret: 3}), true, '接着打字');
assert.equal(change({editing: 'n', editingCaret: 1}), true, '退格');
assert.equal(change({editing: '你hao', editingCaret: 4}), true, '选掉前面一段');
assert.equal(change({editingCaret: 1}), true, '移动光标');
assert.equal(change({page: 1}), true, '翻页');
assert.equal(change({scheme: 3}), true, '换方案');
assert.equal(change({localMode: 'emoji'}), true, '进入本地模式');
assert.equal(change({nineKeySingleCharacter: true}), true, '只看单字');
assert.equal(change({nineKeyStrokes: '1'}), true, '按笔画筛选');
assert.equal(change({}), false, '在线候选和停顿重解换了一代，拼写没变');
assert.equal(returns(typed, typed, {sameGeneration: true}), false, '释义晚到');
const predicted = {...typed, editing: '', editingCaret: 0, prediction: true};
assert.equal(returns(predicted, predicted), true, '接着上屏一个联想词');
assert.equal(returns(predicted, predicted, {sameGeneration: true}), false, '联想的释义晚到');
assert.equal(returns(typed, {...typed, editing: 'nih'}, {shown: false}), false, '候选条没画出来');
console.log('Harmony candidate strip: a new list starts from its first candidate, late updates stay put');
