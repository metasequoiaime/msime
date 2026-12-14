import { ToolbarButton } from './FloatingToolbarLayout';
import { KeyboardIconPaths } from './KeyboardIconPaths';
import { FloatingToolbarIconPolicy } from './FloatingToolbarIconPolicy';
import { KeyboardLineIcon } from './faces/KeyboardLineIcon';

/** 悬浮工具栏动作按钮的内容，状态按钮仍显示文字。 */
@Component
export struct FloatingToolbarIcon {
  @Require @Prop button: ToolbarButton;
  @Require @Prop face: string;
  @Require @Prop color: string;
  @Require @Prop fontSize: number;
  @Require @Prop fontFamily: string;

  private iconPath(): string | null {
    return FloatingToolbarIconPolicy.path(this.button);
  }

  build() {
    if (this.iconPath() !== null) {
      KeyboardLineIcon({
        d: this.iconPath() ?? '',
        iconSize: this.fontSize,
        stroke: FloatingToolbarIconPolicy.stroke(this.button),
        color: this.color,
        viewWidth: KeyboardIconPaths.VIEW_BOX,
        viewHeight: KeyboardIconPaths.VIEW_BOX
      })
    } else {
      Text(this.face)
        .fontSize(this.fontSize)
        .fontColor(this.color)
        .fontFamily(this.fontFamily)
        .textAlign(TextAlign.Center)
    }
  }
}
