import { SmartPunctuationContext } from './SmartPunctuationContext';

export interface SpaceTapContext {
  cursor: number;
  before: string;
  after: string;
  editor: number;
  english: boolean;
}

export interface SpaceTapChange {
  removed: number;
  inserted: string;
}

export interface SpaceTapEditor {
  read: () => SpaceTapContext | null;
  insert: (text: string) => void;
  insertSpace: () => SpaceTapChange | null;
  deleteSpace: () => void;
  decide: (elapsed: number, preceding: number, english: boolean) => string | null;
}

interface SpaceTapSnapshot {
  cursor: number;
  /** 光标前应有文字的哈希和长度；短文里它可能短于 `CONTEXT`。 */
  before: number;
  beforeLength: number;
  after: number;
  editor: number;
  english: boolean;
  time: number;
}

export interface SpacePeriodReply {
  ok: boolean;
  value?: SpacePeriodValue;
}

interface SpacePeriodValue {
  replacement?: string;
}

/**
 * 只记住已经写入的空格位置。时间和标点规则由共享 Rust 决定。
 *
 * ArkUI 文本框把上屏和删除排队到下一次布局，写完立刻读到的还是旧文本。所以写入后不回读：第一次按下按写入的内容算出空格到达后应有的光标和上文，第二次按下时再核对；替换时删除和插入依次发出，由编辑器按顺序执行。
 */
export class DoubleSpacePeriod {
  static readonly CONTEXT: number = 8;
  private pending: SpaceTapSnapshot | null = null;

  clear(): void {
    this.pending = null;
  }

  press(editor: SpaceTapEditor, time: number): string | null {
    const before: SpaceTapContext | null = editor.read();
    const replacement: string | null = before === null ? null : this.consume(before, time, editor.decide);
    this.clear();
    if (replacement === null || before === null) {
      const change: SpaceTapChange | null = editor.insertSpace();
      if (change === null) return null;
      if (before !== null) this.arm(before, change, time);
      return ' ';
    }
    editor.deleteSpace();
    try {
      editor.insert(replacement);
      return replacement;
    } catch {
      editor.insert(' ');
      return null;
    }
  }

  private arm(before: SpaceTapContext, change: SpaceTapChange, time: number): void {
    if (before.cursor < change.removed) return;
    const kept: string = before.before.slice(0, Math.max(0, before.before.length - change.removed));
    const expected: string = (kept + change.inserted).slice(-DoubleSpacePeriod.CONTEXT);
    this.pending = {
      cursor: before.cursor - change.removed + change.inserted.length,
      before: DoubleSpacePeriod.hash(expected),
      beforeLength: expected.length,
      after: DoubleSpacePeriod.hash(before.after),
      editor: before.editor,
      english: before.english,
      time: time,
    };
  }

  private consume(context: SpaceTapContext, time: number,
    decide: (elapsed: number, preceding: number, english: boolean) => string | null): string | null {
    const pending: SpaceTapSnapshot | null = this.pending;
    this.clear();
    if (pending === null || context.editor !== pending.editor || context.english !== pending.english ||
        context.cursor !== pending.cursor || !context.before.endsWith(' ') || time < pending.time ||
        DoubleSpacePeriod.hash(context.before.slice(-pending.beforeLength)) !== pending.before ||
        DoubleSpacePeriod.hash(context.after) !== pending.after) return null;
    const preceding: number = SmartPunctuationContext.precedingCodePoint(context.before.slice(0, -1));
    return preceding === 0 ? null : decide(time - pending.time, preceding, context.english);
  }

  private static hash(text: string): number {
    let hash: number = 2166136261;
    for (let i: number = 0; i < text.length; i++) {
      hash = Math.imul(hash ^ text.charCodeAt(i), 16777619);
    }
    return hash;
  }
}
