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
  before: number;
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

/** 只记住已经写入的空格位置。时间和标点规则由共享 Rust 决定。 */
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
      const inserted: SpaceTapContext | null = before === null ? null : editor.read();
      if (before !== null && inserted !== null) this.arm(before, inserted, change, time);
      return ' ';
    }
    editor.deleteSpace();
    const removed: SpaceTapContext | null = editor.read();
    if (removed === null || !DoubleSpacePeriod.matchesDeletion(before, removed)) return null;
    try {
      editor.insert(replacement);
      return replacement;
    } catch {
      // 写入失败时，只有光标和两侧正文还停在删去空格后的状态才补回。
      const current: SpaceTapContext | null = editor.read();
      if (current !== null && DoubleSpacePeriod.matchesDeletion(before, current)) editor.insert(' ');
      return null;
    }
  }

  private static matchesDeletion(before: SpaceTapContext, current: SpaceTapContext): boolean {
    return current.editor === before.editor && current.cursor === before.cursor - 1 &&
      current.after === before.after && current.before.endsWith(before.before.slice(0, -1));
  }

  private arm(before: SpaceTapContext, inserted: SpaceTapContext, change: SpaceTapChange, time: number): void {
    const kept: string = before.before.slice(0, Math.max(0, before.before.length - change.removed));
    const expected: string = (kept + change.inserted).slice(-DoubleSpacePeriod.CONTEXT);
    if (before.cursor < 0 || before.cursor - change.removed + change.inserted.length !== inserted.cursor ||
        before.editor !== inserted.editor || before.english !== inserted.english ||
        before.after !== inserted.after || !inserted.before.endsWith(expected)) return;
    this.pending = {
      cursor: inserted.cursor,
      before: DoubleSpacePeriod.hash(inserted.before),
      after: DoubleSpacePeriod.hash(inserted.after),
      editor: inserted.editor,
      english: inserted.english,
      time: time,
    };
  }

  private consume(context: SpaceTapContext, time: number,
    decide: (elapsed: number, preceding: number, english: boolean) => string | null): string | null {
    const pending: SpaceTapSnapshot | null = this.pending;
    this.clear();
    if (pending === null || context.editor !== pending.editor || context.english !== pending.english ||
        context.cursor !== pending.cursor || !context.before.endsWith(' ') || time < pending.time ||
        DoubleSpacePeriod.hash(context.before) !== pending.before ||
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
