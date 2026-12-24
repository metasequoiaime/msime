/**
 * 删除键的四向 flick（#11096）：上滑清空光标前文本，下滑恢复最近一次清空，左滑删一个字符，右滑恢复最近一次单字符删除。
 * 判定只依赖窗口坐标，宿主在触摸取消时不执行动作。
 */
export enum BackspaceFlickAction {
  NONE = "none",
  CLEAR = "clear",
  RESTORE = "restore",
  DELETE_ONE = "delete-one",
  RESTORE_ONE = "restore-one",
}

export class BackspaceFlickPolicy {
  static readonly THRESHOLD_VP: number = 24;

  static action(
    dx: number,
    dy: number,
    threshold: number = BackspaceFlickPolicy.THRESHOLD_VP,
  ): BackspaceFlickAction {
    if (
      !Number.isFinite(dx) ||
      !Number.isFinite(dy) ||
      !Number.isFinite(threshold) ||
      threshold < 0 ||
      Math.max(Math.abs(dx), Math.abs(dy)) <= threshold
    ) {
      return BackspaceFlickAction.NONE;
    }
    if (Math.abs(dy) >= Math.abs(dx)) {
      return dy < 0 ? BackspaceFlickAction.CLEAR : BackspaceFlickAction.RESTORE;
    }
    return dx < 0 ? BackspaceFlickAction.DELETE_ONE : BackspaceFlickAction.RESTORE_ONE;
  }
}

/** 一次删除键触摸只判定一次，判出后滑回也不改动作。 */
export class BackspaceFlickGesture {
  private finger: number = -1;
  private downX: number = 0;
  private downY: number = 0;
  private decided: BackspaceFlickAction = BackspaceFlickAction.NONE;

  down(finger: number, x: number, y: number): void {
    this.cancel();
    this.finger = finger;
    this.downX = x;
    this.downY = y;
  }

  move(finger: number, x: number, y: number): BackspaceFlickAction {
    if (finger !== this.finger || this.decided !== BackspaceFlickAction.NONE) {
      return BackspaceFlickAction.NONE;
    }
    const next: BackspaceFlickAction = BackspaceFlickPolicy.action(x - this.downX, y - this.downY);
    if (next !== BackspaceFlickAction.NONE) this.decided = next;
    return next;
  }

  tracking(finger: number): boolean {
    return finger === this.finger;
  }

  up(finger: number): BackspaceFlickAction {
    if (finger !== this.finger) return BackspaceFlickAction.NONE;
    const result: BackspaceFlickAction = this.decided;
    this.cancel();
    return result;
  }

  cancel(): void {
    this.finger = -1;
    this.downX = 0;
    this.downY = 0;
    this.decided = BackspaceFlickAction.NONE;
  }
}

/** 删除之前的编辑器状态；实际删掉了什么，撤回时才由 `BackspaceFlickTextPolicy` 比出来。 */
export interface BackspaceFlickTextSnapshot {
  /** 光标前的文本。清空时是读到的全部，删一个时只有最后一小段。 */
  readonly before: string;
  readonly after: string;
  readonly cursor: number;
  readonly generation: number;
  readonly cleared: boolean;
}

/**
 * 供宿主行为测试复用的撤回规则。
 *
 * ArkUI 的 `deleteForwardSync` 排队到下一次布局才生效，刚删完就读，读到的还是旧文本；它按整个表情删除，而 `getForwardSync` 按 UTF-16 单元截取，读一个单元会把表情切成两半。所以删除前只记下原文，撤回时再和编辑器现在的文本比，少了什么就补回什么。
 */
export class BackspaceFlickTextPolicy {
  static context(value: string, preceding: boolean, limit: number = 64): string {
    const characters: string[] = TextPolicy.characters(value);
    const length: number = Math.min(Math.max(limit, 0), characters.length);
    return preceding
      ? characters.slice(characters.length - length).join("")
      : characters.slice(0, length).join("");
  }

  /** 要补回的文本；光标、前后文或会话对不上，说明中间有过别的改动，返回空串。 */
  static restorable(
    snapshot: BackspaceFlickTextSnapshot,
    cursor: number,
    before: string,
    after: string,
    generation: number,
  ): string {
    if (snapshot.generation !== generation || snapshot.after !== after || cursor >= snapshot.cursor) {
      return "";
    }
    if (snapshot.cleared) return before.length === 0 ? snapshot.before : "";
    const characters: string[] = TextPolicy.characters(snapshot.before);
    for (let count: number = 1; count <= characters.length; count++) {
      const kept: string = characters.slice(0, characters.length - count).join("");
      if (kept.length === 0 ? before.length > 0 : !before.endsWith(kept)) continue;
      const removed: string[] = characters.slice(characters.length - count);
      return BackspaceFlickTextPolicy.oneVisibleCharacter(removed) ? removed.join("") : "";
    }
    return "";
  }

  /** 几个码点合起来是不是用户看到的一个字：肤色、旗帜、键帽和用零宽连接符连起来的表情。 */
  private static oneVisibleCharacter(characters: string[]): boolean {
    for (let index: number = 1; index < characters.length; index++) {
      const code: number = characters[index].codePointAt(0) as number;
      const extending: boolean =
        code === 0x200d ||
        code === 0xfe0e ||
        code === 0xfe0f ||
        code === 0x20e3 ||
        (code >= 0x1f3fb && code <= 0x1f3ff) ||
        (code >= 0xe0020 && code <= 0xe007f);
      const joined: boolean = characters[index - 1] === "\u200d";
      const flag: boolean =
        characters.length === 2 &&
        BackspaceFlickTextPolicy.regional(characters[0]) &&
        BackspaceFlickTextPolicy.regional(characters[1]);
      if (!extending && !joined && !flag) return false;
    }
    return true;
  }

  private static regional(character: string): boolean {
    const code: number = character.codePointAt(0) as number;
    return code >= 0x1f1e6 && code <= 0x1f1ff;
  }
}
import { TextPolicy } from "../TextPolicy";
