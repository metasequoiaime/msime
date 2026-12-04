package app.msime.android;

/**
 * 键组之外画字的地方（按键气泡、日语九键的滑动提示）按字形表在一格里放字（{@link GlyphLabel#origin}）：按墨迹居中的字的墨迹中点落在格子中心再往下挪，字号乘放大倍数；共用基线的字按排版宽度和字身居中，与原来一样。
 */
public final class GlyphLabelSmoke {
    private GlyphLabelSmoke() { }

    public static void main(String[] args) {
        float cx = 50, cy = 40, size = 30;
        // 「，」：放大 1.3 倍后的墨迹框（相对起点和基线）在左下角。
        KeyGlyphs.Placement comma = KeyGlyphs.place("，");
        KeyFaceMeasurer.Ink inkAtScale = new KeyFaceMeasurer.Ink(5, -9, 13, 5);
        GlyphLabel.Origin origin = GlyphLabel.origin(comma, cx, cy, size, 30, -28, 7, inkAtScale);
        check(near(origin.sizePx(), size * KeyGlyphs.SMALL_MARK_SCALE), "「，」应放大画：" + origin);
        check(near(origin.left() + (inkAtScale.left() + inkAtScale.right()) / 2f, cx), "「，」的墨迹应水平居中：" + origin);
        check(near(origin.baseline() + (inkAtScale.top() + inkAtScale.bottom()) / 2f, cy + KeyGlyphs.DROP_EM * size),
            "「，」的墨迹中点应在格子中心再往下 0.1 个字号：" + origin);

        // 「？」：原大、不往下挪。
        KeyFaceMeasurer.Ink question = new KeyFaceMeasurer.Ink(1, -23, 14, 0);
        GlyphLabel.Origin centred = GlyphLabel.origin(KeyGlyphs.place("？"), cx, cy, size, 30, -28, 7, question);
        check(near(centred.sizePx(), size) && near(centred.baseline() + (question.top() + question.bottom()) / 2f, cy),
            "「？」应原大、墨迹居中：" + centred);

        // 假名和字母：按排版宽度和字身（上行线、下行线）居中，墨迹框不用。
        GlyphLabel.Origin kana = GlyphLabel.origin(KeyGlyphs.place("あ"), cx, cy, size, 30, -28, 7, null);
        check(near(kana.left(), cx - 15) && near(kana.baseline(), cy + 10.5f) && near(kana.sizePx(), size),
            "共用基线的字应按字身居中：" + kana);
        System.out.println("GlyphLabelSmoke passed");
    }

    private static boolean near(float actual, float expected) {
        return Math.abs(actual - expected) < 0.01f;
    }

    private static void check(boolean condition, String message) {
        if (!condition) throw new AssertionError(message);
    }
}
