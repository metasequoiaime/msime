/**
 * 鸿蒙输入法面板的设备形态边界。
 *
 * 带实体键盘的设备（二合一设备 `2in1`，以及自报 `deviceType: "pc"` 的 KaihongOS PC 设备）
 * 使用桌面候选窗和可选悬浮工具栏；手机和平板使用触屏键盘。
 * 保持这一判定不直接依赖 `deviceInfo` 单例，便于无设备单测覆盖核心形态分界。
 */
export class KeyboardFormFactorPolicy {
  static isDesktop(deviceType: string | null | undefined): boolean {
    // KaihongOS 的 PC 设备自报 `deviceType: "pc"`，大小写不敏感；未知形态按触屏处理。
    const type = (deviceType ?? "").toLowerCase();
    return type === "2in1" || type === "pc";
  }

  /** 手机横屏：屏幕宽大于高，且最短边不到 600vp。平板和折叠屏的内屏不算，界线与 Android 的 `smallestScreenWidthDp` 相同。 */
  static phoneLandscape(widthVp: number, heightVp: number): boolean {
    return widthVp > heightVp && Math.min(widthVp, heightVp) < 600;
  }

  /** 大屏：最短边不小于 600vp，平板和折叠屏的内屏，与 Android 的 `KeyboardFormFactorPolicy.expanded` 同一条界线。 */
  static largeScreen(widthVp: number, heightVp: number): boolean {
    return Math.min(widthVp, heightVp) >= 600;
  }
}
