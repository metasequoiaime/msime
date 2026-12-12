/**
 * The form-factor boundary for the Harmony input-method panel.
 *
 * A machine with physical keys (a 2-in-1, and KaihongOS's PC-class devices, which report
 * `deviceType: "pc"`) gets a candidate window plus an optional toolbar. Phones and tablets get the
 * touch keyboard. Keep this decision independent of the device-info singleton so the most important
 * product distinction can be tested without a device.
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
