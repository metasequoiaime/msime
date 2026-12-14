import { ToolbarButton } from "./FloatingToolbarLayout";
import { KeyboardIconPaths } from "./KeyboardIconPaths";

/** 悬浮工具栏的动作按钮使用固定线条图标，避免系统 emoji 字体改变图标外观。 */
export class FloatingToolbarIconPolicy {
  static path(button: ToolbarButton): string | null {
    switch (button) {
      case ToolbarButton.SCREEN_KEYBOARD:
        return KeyboardIconPaths.FLOATING;
      case ToolbarButton.VOICE:
        return KeyboardIconPaths.VOICE;
      case ToolbarButton.SETTINGS:
        return KeyboardIconPaths.SETTINGS;
      default:
        return null;
    }
  }

  static stroke(button: ToolbarButton): number {
    return FloatingToolbarIconPolicy.path(button) === null ? 0 : KeyboardIconPaths.PANEL_STROKE;
  }
}
