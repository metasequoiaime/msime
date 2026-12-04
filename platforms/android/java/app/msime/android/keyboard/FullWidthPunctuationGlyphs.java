package app.msime.android;

import java.util.Map;

/** 全角标点按自己的墨迹居中的键面字形表。角标仍按文字框定位。 */
final class FullWidthPunctuationGlyphs {
    private FullWidthPunctuationGlyphs() { }

    static final KeyFaceTemplate.Glyphs FULL_WIDTH = new KeyFaceTemplate.Glyphs(Map.ofEntries(
        Map.entry("，", 1.3f), Map.entry("。", 1.3f), Map.entry("、", 1.3f),
        Map.entry("？", 1.3f), Map.entry("！", 1.3f), Map.entry("：", 1.3f),
        Map.entry("；", 1.3f), Map.entry("（", 1.3f), Map.entry("）", 1.3f),
        Map.entry("【", 1.3f), Map.entry("】", 1.3f), Map.entry("《", 1.3f),
        Map.entry("》", 1.3f)), 0.1f, false);

    static final KeyFaceTemplate.Glyphs MAIN = new KeyFaceTemplate.Glyphs(Map.ofEntries(
        Map.entry(",", 1.3f), Map.entry(".", 1.3f),
        Map.entry("，", 1.3f), Map.entry("。", 1.3f), Map.entry("、", 1.3f),
        Map.entry("？", 1.3f), Map.entry("！", 1.3f), Map.entry("：", 1.3f),
        Map.entry("；", 1.3f), Map.entry("（", 1.3f), Map.entry("）", 1.3f),
        Map.entry("【", 1.3f), Map.entry("】", 1.3f), Map.entry("《", 1.3f),
        Map.entry("》", 1.3f)), 0.1f, false);
}
