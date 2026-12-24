import { DoubleSpacePeriod, SpaceTapEditor } from "../entry/src/main/ets/keyboard/input/DoubleSpacePeriod";

function equal(actual: string, expected: string): void {
  if (actual !== expected) throw new Error(`预期 ${JSON.stringify(expected)}，得到 ${JSON.stringify(actual)}`);
}

/** `queued` 为真时照 ArkUI 文本框：上屏和删除排队，`layout` 之后才落地。 */
function fixture(initial: string, english: boolean = false, queued: boolean = false) {
  const gesture = new DoubleSpacePeriod();
  let text = initial;
  let cursor = text.length;
  let editorId = 1;
  let selected = false;
  let swallowSpace = false;
  let rejectReplacement = false;
  let correction = "";
  const queue: (() => void)[] = [];
  const edit = (change: () => void): void => {
    if (queued) queue.push(change);
    else change();
  };
  const insert = (value: string): void => {
    if (rejectReplacement && value !== " ") throw new Error("synthetic_insert_failure");
    edit(() => {
      text = text.slice(0, cursor) + value + text.slice(cursor);
      cursor += value.length;
    });
  };
  const editor: SpaceTapEditor = {
    read: () => selected ? null : {
      cursor,
      before: text.slice(Math.max(0, cursor - DoubleSpacePeriod.CONTEXT), cursor),
      after: text.slice(cursor, cursor + DoubleSpacePeriod.CONTEXT),
      editor: editorId,
      english,
    },
    insert,
    insertSpace: () => {
      if (swallowSpace) {
        swallowSpace = false;
        return { removed: 0, inserted: " " };
      }
      if (correction.length > 0) {
        const removed = cursor;
        const inserted = correction + " ";
        correction = "";
        edit(() => {
          text = text.slice(cursor);
          cursor = 0;
        });
        insert(inserted);
        return { removed, inserted };
      }
      insert(" ");
      return { removed: 0, inserted: " " };
    },
    deleteSpace: () => edit(() => {
      text = text.slice(0, cursor - 1) + text.slice(cursor);
      cursor--;
    }),
    decide: (elapsed, preceding, latin) =>
      elapsed <= 500 && !/\s/u.test(String.fromCodePoint(preceding)) ? latin ? ". " : "。" : null,
  };
  return {
    press: (time: number) => {
      const output = gesture.press(editor, time);
      for (const change of queue.splice(0)) change();
      return output;
    },
    text: () => text,
    switchEditor: () => editorId++,
    move: (position: number) => { cursor = position; },
    select: () => { selected = true; },
    swallowSpace: () => { swallowSpace = true; },
    rejectReplacement: () => { rejectReplacement = true; },
    correct: (word: string) => { correction = word; },
    outsideEdit: (value: string) => { text = value; },
    interrupt: () => gesture.clear(),
  };
}

for (const [initial, english, result] of [
  ["你好", false, "你好。"],
  ["hello", true, "hello. "],
  ["😀", false, "😀。"],
] as const) {
  const f = fixture(initial, english);
  f.press(100);
  equal(f.text(), initial + " ");
  f.press(600);
  equal(f.text(), result);
}

for (const [initial, second, result] of [
  ["你好", 601, "你好  "],
  ["", 110, "  "],
  ["你 ", 110, "你   "],
  ["你好", 99, "你好  "],
] as const) {
  const f = fixture(initial);
  f.press(100);
  f.press(second);
  equal(f.text(), result);
}

for (const interrupt of [
  (f: ReturnType<typeof fixture>) => f.switchEditor(),
  (f: ReturnType<typeof fixture>) => f.select(),
  (f: ReturnType<typeof fixture>) => f.interrupt(),
]) {
  const f = fixture("你好");
  f.press(100);
  interrupt(f);
  f.press(110);
  equal(f.text(), "你好  ");
}

{
  const f = fixture("你好");
  f.press(100);
  f.move(1);
  f.press(110);
  equal(f.text(), "你 好 ");
}

{
  const f = fixture("你好");
  f.press(100);
  f.outsideEdit("天晴 ");
  f.press(110);
  equal(f.text(), "天晴  ");
}

{
  const f = fixture("你好");
  f.swallowSpace();
  f.press(100);
  f.press(110);
  equal(f.text(), "你好 ");
}

{
  const f = fixture("你好");
  f.press(100);
  f.rejectReplacement();
  f.press(110);
  equal(f.text(), "你好 ");
}

{
  const f = fixture("teh", true);
  f.correct("the");
  f.press(100);
  f.press(110);
  equal(f.text(), "the. ");
}

// 编辑器到下一次布局才落地：照样换成句号，写入失败时空格还在。
for (const [initial, english, result] of [
  ["你好", false, "你好。"],
  ["hello", true, "hello. "],
  ["今天天气非常不错", false, "今天天气非常不错。"],
] as const) {
  const f = fixture(initial, english, true);
  f.press(100);
  equal(f.text(), initial + " ");
  f.press(600);
  equal(f.text(), result);
  f.press(700);
  equal(f.text(), result + " ");
}

{
  const f = fixture("teh", true, true);
  f.correct("the");
  f.press(100);
  f.press(110);
  equal(f.text(), "the. ");
}

{
  const f = fixture("你好", false, true);
  f.press(100);
  f.rejectReplacement();
  f.press(110);
  equal(f.text(), "你好 ");
}

console.log("鸿蒙双击空格：中英文、编辑器身份、光标、选区、纠错、排队落地及写入失败通过");
