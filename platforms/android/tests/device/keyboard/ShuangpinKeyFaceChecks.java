package app.msime.android.test;

import android.app.Instrumentation;

/**
 * 键面几何的设备检查入口：先看真实键盘上的组（漏网的字按前后计数差算，带提示的键都在组里），再跑会有意换上列表外的字的合成键组，最后按语言列表逐遍检查（{@link KeyFaceLocaleChecks}）。键面只由键组排、由键组画，键组之外的带提示键不再有自己的排法，所以不再单独检查键组之外的键。
 */
final class ShuangpinKeyFaceChecks {
    private ShuangpinKeyFaceChecks() { }

    /** {@code faceLocales} 是 {@code -e face_locales}（只在本机试用），为空时按 {@link KeyFaceLocaleChecks#PASSES}。 */
    static void verify(Instrumentation test, String faceLocales) throws Exception {
        KeyFaceLayoutChecks.verify(test);
        KeyFaceGroupChecks.verify(test);
        KeyFaceLocaleChecks.verify(test, faceLocales);
    }
}
