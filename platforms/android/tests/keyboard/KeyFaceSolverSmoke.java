package app.msime.android;

import java.util.EnumMap;
import java.util.List;
import java.util.Map;

/** 键面排版规则：字号随键高变化并夹在上下限之间，按内容域留位置，提示与主标签的墨迹不相碰，放不下时按模板的顺序退让。 */
public final class KeyFaceSolverSmoke {
    private KeyFaceSolverSmoke() { }

    static final KeyFaceTemplate.SlotSpec MAIN = new KeyFaceTemplate.SlotSpec(0.48f, 12, 26, 0, 255);
    static final KeyFaceTemplate.SlotSpec CORNER = new KeyFaceTemplate.SlotSpec(0.22f, 8, 12, 0.3f, 255);
    static final KeyFaceTemplate.SlotSpec BOTTOM = new KeyFaceTemplate.SlotSpec(0.2f, 7, 10, 0.2f, 204);
    static final List<KeyFaceTemplate.Strategy> ORDER = List.of(KeyFaceTemplate.Strategy.CENTERED,
        KeyFaceTemplate.Strategy.SIDE_BY_SIDE, KeyFaceTemplate.Strategy.STACKED, KeyFaceTemplate.Strategy.SHRINK_MAIN);
    static final KeyFaceEnvironment ENVIRONMENT = new KeyFaceEnvironment(3f, 1f);

    /** 假字体：字宽和墨迹都是字号的固定倍数，W 最宽；墨迹从基线到 0.7 个字号高，Q 的尾巴挂到基线下 0.2 个字号。 */
    static final KeyFaceMeasurer MEASURER = new KeyFaceMeasurer() {
        @Override public float advance(KeyFaceSlot slot, String text, float sizePx) {
            float width = 0;
            for (char c : text.toCharArray()) width += (c == 'W' || c == 'M' ? 0.9f : 0.6f) * sizePx;
            return slot == KeyFaceSlot.MAIN ? width : width * 0.8f;
        }

        @Override public Ink ink(KeyFaceSlot slot, String text, float sizePx) {
            float below = text.contains("Q") ? 0.2f * sizePx : 0;
            return new Ink(0.05f * sizePx, -0.7f * sizePx, advance(slot, text, sizePx) - 0.05f * sizePx, below);
        }

        @Override public float ascent(KeyFaceSlot slot, float sizePx) { return -0.9f * sizePx; }
    };

    static KeyFaceTemplate template(boolean corner, boolean bottom) {
        Map<KeyFaceSlot, KeyFaceTemplate.SlotSpec> slots = new EnumMap<>(KeyFaceSlot.class);
        slots.put(KeyFaceSlot.MAIN, MAIN);
        if (corner) slots.put(KeyFaceSlot.TOP_RIGHT, CORNER);
        if (bottom) slots.put(KeyFaceSlot.BOTTOM, BOTTOM);
        return new KeyFaceTemplate("smoke", slots, 2, 1, 0, BaselineAnchor.CAP, 0.15f, ORDER);
    }

    static KeyFaceDomain domain(boolean corner, boolean bottom) {
        Map<KeyFaceSlot, List<String>> texts = new EnumMap<>(KeyFaceSlot.class);
        texts.put(KeyFaceSlot.MAIN, List.of("A", "Q", "W", "M"));
        if (corner) texts.put(KeyFaceSlot.TOP_RIGHT, List.of("!", "@", "（"));
        if (bottom) texts.put(KeyFaceSlot.BOTTOM, List.of("iu", "ong"));
        return new KeyFaceDomain(texts);
    }

    static KeyFaceParams solve(boolean corner, boolean bottom, KeyFaceEnvironment environment, int width, int height) {
        KeyFaceTemplate template = template(corner, bottom);
        Map<KeyFaceSlot, KeyFaceSolver.Cell> cells = new EnumMap<>(KeyFaceSlot.class);
        for (KeyFaceSlot slot : template.slots().keySet()) cells.put(slot, new KeyFaceSolver.Cell(width, height));
        return KeyFaceSolver.solve(template, domain(corner, bottom).measure(MEASURER, 0, BaselineAnchor.CAP), environment, cells);
    }

    /** 假字体里的全角逗号：墨迹只占字身左下角一小块（基线附近），和其他字差得很远。 */
    static final KeyFaceMeasurer PUNCTUATION = new KeyFaceMeasurer() {
        @Override public float advance(KeyFaceSlot slot, String text, float sizePx) { return sizePx; }

        @Override public Ink ink(KeyFaceSlot slot, String text, float sizePx) {
            if ("，".equals(text)) return new Ink(0.1f * sizePx, -0.15f * sizePx, 0.3f * sizePx, 0.15f * sizePx);
            if ("……".equals(text)) return new Ink(0.1f * sizePx, -0.45f * sizePx, 1.9f * sizePx, -0.3f * sizePx);
            return new Ink(0.2f * sizePx, -0.75f * sizePx, 0.8f * sizePx, 0);
        }

        @Override public float ascent(KeyFaceSlot slot, float sizePx) { return -0.9f * sizePx; }
    };

    /**
     * 按自己的墨迹居中（字形表 {@link KeyGlyphs}）：字号全组一个，每个字的墨迹中点落在主标签区中线上（「，」再往下挪 0.1 个字号），放大的字和最宽的字都落在键格里。模板按一个汉字的墨迹中线居中（{@link BaselineAnchor#EM}）。
     */
    static void glyphCentring() {
        Map<KeyFaceSlot, KeyFaceTemplate.SlotSpec> slots = new EnumMap<>(KeyFaceSlot.class);
        slots.put(KeyFaceSlot.MAIN, MAIN);
        KeyFaceTemplate template = new KeyFaceTemplate("glyphs", slots, 2, 1, 0, BaselineAnchor.EM, 0.15f, ORDER);
        List<String> texts = List.of("，", "？", "……");
        Map<KeyFaceSlot, List<String>> domainTexts = new EnumMap<>(KeyFaceSlot.class);
        domainTexts.put(KeyFaceSlot.MAIN, texts);
        Map<KeyFaceSlot, KeyFaceDomain.SlotMetrics> metrics = new KeyFaceDomain(domainTexts).measure(PUNCTUATION, 0, BaselineAnchor.EM);
        KeyFaceDomain.SlotMetrics main = metrics.get(KeyFaceSlot.MAIN);
        // 最宽的墨迹是 ……（1.8 个字号），最高的是 ？（0.75 个字号）；中线是参照汉字的墨迹中线（假字体里 -0.375 个字号），按墨迹居中的字都以它为中点。
        float em = KeyFaceDomain.REFERENCE_PX;
        check(near(main.width(), 1.8f * em) && near(main.middle(), -0.375f * em) && near(main.inkTop(), -0.75f * em)
            && near(main.fitHeight(em), 0.75f * em), "按墨迹量的框不对：" + main);
        for (int[] cell : new int[][] {{160, 93}, {60, 93}, {160, 40}}) {
            Map<KeyFaceSlot, KeyFaceSolver.Cell> cells = Map.of(KeyFaceSlot.MAIN, new KeyFaceSolver.Cell(cell[0], cell[1]));
            KeyFaceParams params = KeyFaceSolver.solve(template, metrics, ENVIRONMENT, cells);
            float size = params.main().sizePx();
            for (String text : texts) {
                KeyGlyphs.Placement placement = KeyGlyphs.place(text);
                check(placement.ink(), text + " 应按自己的墨迹居中");
                KeyFaceMeasurer.Ink ink = PUNCTUATION.ink(KeyFaceSlot.MAIN, text, size * placement.scale());
                float x = params.main().glyphX(cell[0], ink.left(), ink.right());
                // 与 KeyFaceRenderer 相同：按墨迹居中的基线，再往下挪。
                float baseline = params.main().glyphBaseline(cell[1], ink.top(), ink.bottom()) + placement.drop(size);
                String where = text + " in " + cell[0] + "x" + cell[1];
                check(Math.abs(x + (ink.left() + ink.right()) / 2f - cell[0] / 2f) < 0.01f, "墨迹应水平居中：" + where);
                check(Math.abs(baseline - placement.drop(size) + (ink.top() + ink.bottom()) / 2f - cell[1] / 2f) < 0.01f,
                    "墨迹应竖直居中（小标点再往下挪）：" + where);
                check(x + ink.left() >= ENVIRONMENT.px(2) - 0.5f && x + ink.right() <= cell[0] - ENVIRONMENT.px(2) + 0.5f
                    && baseline + ink.top() >= -0.5f && baseline + ink.bottom() <= cell[1] + 0.5f, "墨迹出了键格：" + where);
            }
        }
        // 只有逗号时：放大以后墨迹高 0.39 个字号，中点在中线下 0.1 个字号，按中线居中要上下各留 0.195 + 0.1 个字号。
        check(near(new KeyFaceDomain(Map.of(KeyFaceSlot.MAIN, List.of("，"))).measure(PUNCTUATION, 0, BaselineAnchor.EM)
            .get(KeyFaceSlot.MAIN).fitHeight(em), 0.59f * em), "放大的字应按放大、下移后的墨迹量");
        check(KeyGlyphs.place("？").dropEm() == 0 && KeyGlyphs.place("？").scale() == 1, "？ 原大、不往下挪");
        // 参照只定位置、不定字号：内容域里加一个半角字，中线不变；加的字不比标点高时字号也不变。
        Map<KeyFaceSlot, KeyFaceDomain.SlotMetrics> withDot = new KeyFaceDomain(Map.of(KeyFaceSlot.MAIN, List.of("，", "？", "……", ".")))
            .measure(PUNCTUATION, 0, BaselineAnchor.EM);
        check(near(withDot.get(KeyFaceSlot.MAIN).middle(), main.middle()), "EM 的中线不随内容域变：" + withDot);
    }

    /** 声调（字形表里放大 1.8 倍、往下挪的字）和注音符号同组：注音符号与没有声调时落在同一条基线上，声调落在主标签区中线再往下挪一点。 */
    static void registeredGlyphs() {
        KeyFaceMeasurer tones = new KeyFaceMeasurer() {
            @Override public float advance(KeyFaceSlot slot, String text, float sizePx) { return sizePx; }

            @Override public Ink ink(KeyFaceSlot slot, String text, float sizePx) {
                if ("ˊ".equals(text)) return new Ink(0.4f * sizePx, -0.8f * sizePx, 0.6f * sizePx, -0.65f * sizePx);
                if ("ㄑ".equals(text)) return new Ink(0.1f * sizePx, -0.8f * sizePx, 0.9f * sizePx, 0.1f * sizePx);
                return new Ink(0.1f * sizePx, -0.7f * sizePx, 0.9f * sizePx, 0);
            }

            @Override public float ascent(KeyFaceSlot slot, float sizePx) { return -0.9f * sizePx; }
        };
        Map<KeyFaceSlot, KeyFaceTemplate.SlotSpec> slots = new EnumMap<>(KeyFaceSlot.class);
        slots.put(KeyFaceSlot.MAIN, MAIN);
        KeyFaceTemplate template = new KeyFaceTemplate("dachen-like", slots, 2, 1, 0, BaselineAnchor.INK, 0.15f, ORDER);
        KeyGlyphs.Placement tone = KeyGlyphs.place("ˊ");
        check(!KeyGlyphs.place("ㄅ").ink() && tone.ink() && near(tone.scale(), KeyGlyphs.TONE_SCALE), "只有声调按自己的墨迹居中、放大");
        Map<KeyFaceSlot, KeyFaceSolver.Cell> cells = Map.of(KeyFaceSlot.MAIN, new KeyFaceSolver.Cell(160, 150));
        KeyFaceParams without = KeyFaceSolver.solve(template,
            new KeyFaceDomain(Map.of(KeyFaceSlot.MAIN, List.of("ㄅ", "ㄑ"))).measure(tones, 0, BaselineAnchor.INK), ENVIRONMENT, cells);
        KeyFaceParams with = KeyFaceSolver.solve(template,
            new KeyFaceDomain(Map.of(KeyFaceSlot.MAIN, List.of("ㄅ", "ㄑ", "ˊ"))).measure(tones, 0, BaselineAnchor.INK), ENVIRONMENT,
            cells);
        check(near(with.main().sizePx(), without.main().sizePx()), "声调不大时不改变组的字号：" + with + " " + without);
        check(near(with.main().baseline(150), without.main().baseline(150)), "其余的字应仍在原来的基线上：" + with + " " + without);
        float size = with.main().sizePx();
        KeyFaceMeasurer.Ink ink = tones.ink(KeyFaceSlot.MAIN, "ˊ", size * tone.scale());
        float baseline = with.main().glyphBaseline(150, ink.top(), ink.bottom()) + tone.drop(size);
        check(Math.abs(baseline + (ink.top() + ink.bottom()) / 2f - with.main().center(150) - KeyGlyphs.DROP_EM * size) < 0.01f,
            "声调应落在主标签区中线再往下 0.1 个字号：" + baseline);
    }

    /** 画图标、能带角标的模板：图标设计 22 dp（52 dp 键高上），16–26 dp。 */
    static KeyFaceTemplate iconTemplate() {
        Map<KeyFaceSlot, KeyFaceTemplate.SlotSpec> slots = new EnumMap<>(KeyFaceSlot.class);
        slots.put(KeyFaceSlot.MAIN, MAIN);
        slots.put(KeyFaceSlot.TOP_RIGHT, CORNER);
        return new KeyFaceTemplate("icons", slots, 2, 1, 0, BaselineAnchor.INK, 0.15f, ORDER,
            new KeyFaceTemplate.IconSpec(22f / 52f, 16, 26));
    }

    /**
     * 图标与文字并列的一维（KeyFaceSolver.Icons）：边长按画图标的键的键格算、不大过上限；带角标的图标键里图标和角标墨迹隔开，碰上时缩小，缩到下限仍碰就不画角标。不给图标这一维时结果与原来相同。
     */
    static void iconDimension() {
        KeyFaceTemplate template = iconTemplate();
        Map<KeyFaceSlot, List<String>> texts = new EnumMap<>(KeyFaceSlot.class);
        texts.put(KeyFaceSlot.MAIN, List.of("A"));
        texts.put(KeyFaceSlot.TOP_RIGHT, List.of("WWWW"));
        Map<KeyFaceSlot, KeyFaceDomain.SlotMetrics> metrics = new KeyFaceDomain(texts).measure(MEASURER, 0);
        boolean shrank = false, hid = false;
        for (int width = 60; width <= 240; width += 12) {
            for (int height = 90; height <= 240; height += 15) {
                Map<KeyFaceSlot, KeyFaceSolver.Cell> cells = new EnumMap<>(KeyFaceSlot.class);
                KeyFaceSolver.Cell cell = new KeyFaceSolver.Cell(width, height);
                for (KeyFaceSlot slot : template.slots().keySet()) cells.put(slot, cell);
                KeyFaceParams plain = KeyFaceSolver.solve(template, metrics, ENVIRONMENT, cells, cells, Float.POSITIVE_INFINITY);
                KeyFaceParams none = KeyFaceSolver.solve(template, metrics, ENVIRONMENT, cells, cells, Float.POSITIVE_INFINITY,
                    KeyFaceSolver.Icons.NONE);
                check(plain.equals(none), "不给图标这一维时结果应与原来相同：" + width + "×" + height);
                KeyFaceParams cornered = KeyFaceSolver.solve(template, metrics, ENVIRONMENT, cells, cells,
                    Float.POSITIVE_INFINITY, new KeyFaceSolver.Icons(cell, cell, Float.POSITIVE_INFINITY));
                String where = width + "×" + height;
                check(cornered.iconPx() <= plain.iconPx(), "核对角标后图标只会变小：" + where);
                check(cornered.main().equals(plain.main()), "核对图标不应改变文字：" + where);
                KeyFaceParams.Hint corner = cornered.topRight();
                if (corner == null) {
                    if (plain.topRight() != null) hid = true;
                    continue;
                }
                if (cornered.iconPx() < plain.iconPx()) shrank = true;
                // 按绘制规则：图标在键格里居中；角标按文字框靠右上角，墨迹按最宽的角标算。
                float icon = cornered.iconPx();
                float cornerLeft = width - corner.insetXPx() - metrics.get(KeyFaceSlot.TOP_RIGHT).width(corner.sizePx());
                float cornerBottom = corner.topBaseline() + corner.inkBottomPx();
                float gap = ENVIRONMENT.px(1);
                check((height - icon) / 2f >= cornerBottom + gap - 0.01f || (width + icon) / 2f + gap <= cornerLeft + 0.01f,
                    "图标压住了角标：" + where + " icon=" + icon);
            }
        }
        check(shrank, "应有键格里图标缩小来让开角标");
        check(hid, "应有键格里图标缩到下限仍碰、不画角标");

        // 上限：另一组的图标边长。
        Map<KeyFaceSlot, KeyFaceSolver.Cell> cells = new EnumMap<>(KeyFaceSlot.class);
        KeyFaceSolver.Cell cell = new KeyFaceSolver.Cell(156, 156);
        for (KeyFaceSlot slot : template.slots().keySet()) cells.put(slot, cell);
        KeyFaceParams capped = KeyFaceSolver.solve(template, metrics, ENVIRONMENT, cells, cells, Float.POSITIVE_INFINITY,
            new KeyFaceSolver.Icons(null, null, 50f));
        check(capped.iconPx() <= 50f, "图标应不大过上限：" + capped.iconPx());
        // 键格：画图标的键比画字的键宽时，图标按画图标的键算，不被窄的文字键压小。
        KeyFaceSolver.Cell narrow = new KeyFaceSolver.Cell(48, 156);
        for (KeyFaceSlot slot : template.slots().keySet()) cells.put(slot, narrow);
        float byText = KeyFaceSolver.solve(template, metrics, ENVIRONMENT, cells, cells, Float.POSITIVE_INFINITY).iconPx();
        float byIcons = KeyFaceSolver.solve(template, metrics, ENVIRONMENT, cells, cells, Float.POSITIVE_INFINITY,
            new KeyFaceSolver.Icons(new KeyFaceSolver.Cell(156, 156), null, Float.POSITIVE_INFINITY)).iconPx();
        check(byIcons > byText, "图标应按画图标的键的键格算：" + byIcons + " " + byText);
    }

    /**
     * 全角标点在不同语言下的两种字形：简体、英文手机上 ，。、 靠左下、：；？！ 靠左，繁体手机上都居中。墨迹框是 2026-11-29 在模拟器（API 35，Noto Sans CJK，100 像素）上量的简体字形；繁体字形在这里取同一个框平移到量得的繁体墨迹中点，只差位置。真实的繁体字形框还略有大小差别（？ 宽 0.44 → 0.49 个字号），那由设备上按真实内容域比较键组参数的检查兜着。
     */
    static final Map<String, float[]> HANS_INK = Map.of(
        "，", new float[] {13, -24, 33, 12}, "。", new float[] {4, -25, 35, 7}, "、", new float[] {5, -23, 35, 7},
        "：", new float[] {17, -64, 33, 1}, "；", new float[] {14, -64, 35, 17}, "？", new float[] {3, -77, 47, 1},
        "！", new float[] {18, -76, 32, 1});
    /** 繁体字形的墨迹中点减简体的（同一次测量）。 */
    static final Map<String, float[]> HANT_SHIFT = Map.of(
        "，", new float[] {26.5f, -30}, "。", new float[] {31, -29}, "、", new float[] {30, -29.5f},
        "：", new float[] {25, -6}, "；", new float[] {25, -6}, "？", new float[] {24.5f, 0}, "！", new float[] {25, 0});

    /** 两种字形的假字体：{@code hant} 为真时全角标点按繁体手机的位置画，其他字两边一样（「中」照实量的框）。 */
    static KeyFaceMeasurer variant(boolean hant) {
        return new KeyFaceMeasurer() {
            @Override public float advance(KeyFaceSlot slot, String text, float sizePx) {
                return (HANS_INK.containsKey(text) || "中".equals(text) ? 1f : 0.6f * text.length()) * sizePx;
            }

            @Override public Ink ink(KeyFaceSlot slot, String text, float sizePx) {
                float[] box = HANS_INK.getOrDefault(text, "中".equals(text) ? new float[] {9, -85, 91, 9} : new float[] {5, -70, 55, 0});
                float[] shift = hant ? HANT_SHIFT.getOrDefault(text, new float[] {0, 0}) : new float[] {0, 0};
                float k = sizePx / 100f;
                return new Ink((box[0] + shift[0]) * k, (box[1] + shift[1]) * k, (box[2] + shift[0]) * k, (box[3] + shift[1]) * k);
            }

            @Override public float ascent(KeyFaceSlot slot, float sizePx) { return -0.93f * sizePx; }
        };
    }

    /**
     * 语言不变：每个模板在两种字形下字号、基线和退让都一样，每个全角标点画出来的墨迹中点也一样，所以繁体手机和简体手机上同一个键一样大、标点落在同一处。全角标点都按自己的墨迹居中（字形表），字形在字身里的位置不再影响任何东西；内容域里另放一个汉字和一个字母，共用基线的字两种字形下相同。
     */
    static void localeVariants() {
        KeyFaceMeasurer hans = variant(false), hant = variant(true);
        int checked = 0;
        for (KeyFaceRole role : KeyFaceRole.values()) {
            KeyFaceTemplate template = role.template();
            List<String> texts = new java.util.ArrayList<>(HANS_INK.keySet());
            texts.add("中");
            texts.add("A");
            Map<KeyFaceSlot, List<String>> domainTexts = new EnumMap<>(KeyFaceSlot.class);
            domainTexts.put(KeyFaceSlot.MAIN, texts);
            KeyFaceDomain domain = new KeyFaceDomain(domainTexts);
            Map<KeyFaceSlot, KeyFaceDomain.SlotMetrics> hansMetrics = domain.measure(hans, template.pairGapEm(), template.anchor());
            Map<KeyFaceSlot, KeyFaceDomain.SlotMetrics> hantMetrics = domain.measure(hant, template.pairGapEm(), template.anchor());
            for (int[] cell : new int[][] {{160, 156}, {96, 120}, {60, 87}, {160, 60}}) {
                Map<KeyFaceSlot, KeyFaceSolver.Cell> cells = Map.of(KeyFaceSlot.MAIN, new KeyFaceSolver.Cell(cell[0], cell[1]));
                KeyFaceParams.Main a = KeyFaceSolver.solve(template, hansMetrics, ENVIRONMENT, cells).main();
                KeyFaceParams.Main b = KeyFaceSolver.solve(template, hantMetrics, ENVIRONMENT, cells).main();
                String where = role + " " + cell[0] + "x" + cell[1];
                check(near(a.sizePx(), b.sizePx()) && near(a.shiftXPx(), b.shiftXPx()) && near(a.boxTopPx(), b.boxTopPx())
                    && near(a.baseline(cell[1]), b.baseline(cell[1])), "两种字形下字号和位置应相同：" + where + " " + a + " " + b);
                for (String text : HANS_INK.keySet()) {
                    KeyGlyphs.Placement placement = KeyGlyphs.place(text);
                    check(placement.ink(), text + " 应按自己的墨迹居中");
                    float[] at = new float[4];
                    int i = 0;
                    for (KeyFaceMeasurer measurer : new KeyFaceMeasurer[] {hans, hant}) {
                        KeyFaceParams.Main face = measurer == hans ? a : b;
                        KeyFaceMeasurer.Ink ink = measurer.ink(KeyFaceSlot.MAIN, text, face.sizePx() * placement.scale());
                        float x = face.glyphX(cell[0], ink.left(), ink.right());
                        float baseline = face.glyphBaseline(cell[1], ink.top(), ink.bottom()) + placement.drop(face.sizePx());
                        at[i++] = x + (ink.left() + ink.right()) / 2f;
                        at[i++] = baseline + (ink.top() + ink.bottom()) / 2f;
                    }
                    check(near(at[0], at[2]) && near(at[1], at[3]),
                        "两种字形下「" + text + "」的墨迹中点应相同：" + where + " " + java.util.Arrays.toString(at));
                }
                checked++;
            }
        }
        check(checked == KeyFaceRole.values().length * 4, "每个模板都应查过：" + checked);
    }

    /** 右上角按墨迹居中的角标（全角标点）按它放在一个数字的位置上时的墨迹量：墨迹中点在「0」的墨迹中线再往下挪，按放大后的墨迹。 */
    static void cornerMarks() {
        KeyFaceMeasurer fake = variant(false);
        float em = KeyFaceDomain.REFERENCE_PX;
        KeyFaceDomain.SlotMetrics corner = new KeyFaceDomain(Map.of(KeyFaceSlot.TOP_RIGHT, List.of("，"))).measure(fake, 0)
            .get(KeyFaceSlot.TOP_RIGHT);
        KeyFaceMeasurer.Ink digit = fake.ink(KeyFaceSlot.TOP_RIGHT, KeyGlyphs.CORNER_REFERENCE, em);
        KeyFaceMeasurer.Ink comma = fake.ink(KeyFaceSlot.TOP_RIGHT, "，", em * KeyGlyphs.SMALL_MARK_SCALE);
        float centre = (digit.top() + digit.bottom()) / 2f + KeyGlyphs.DROP_EM * em;
        // 提示的上下沿照旧从基线算起（基线本身也在里面）。
        check(near(corner.inkTop(), centre - comma.height() / 2f) && near(corner.inkBottom(), Math.max(0, centre + comma.height() / 2f)),
            "角标里的「，」应按放在数字位置上的墨迹量：" + corner);
        KeyFaceDomain.SlotMetrics digits = new KeyFaceDomain(Map.of(KeyFaceSlot.TOP_RIGHT, List.of("1", "?"))).measure(fake, 0)
            .get(KeyFaceSlot.TOP_RIGHT);
        check(near(digits.inkTop(), -0.7f * em) && near(digits.inkBottom(), 0), "数字和半角角标照旧按基线量：" + digits);
    }

    public static void main(String[] args) {
        cornerMarks();
        localeVariants();
        glyphCentring();
        registeredGlyphs();
        iconDimension();
        // 字号随键高变化，夹在上下限之间。
        check(near(solve(false, false, ENVIRONMENT, 300, 150).main().sizePx(), 0.48f * 150), "首选字号应按键高比例");
        check(near(solve(false, false, ENVIRONMENT, 600, 400).main().sizePx(), 26 * 3), "大键应封顶在最大字号");
        check(near(solve(false, false, new KeyFaceEnvironment(3f, 1.15f), 600, 400).main().sizePx(), 26 * 3 * 1.15f),
            "上下限应跟随字体缩放");
        // 按大写字母高居中：基线以上的墨迹的中线落在键格中线上，Q 的尾巴往下挂。
        KeyFaceParams centered = solve(false, false, ENVIRONMENT, 300, 150);
        float capCenter = centered.main().baseline(150) + centered.main().inkTopPx() / 2f;
        check(Math.abs(capCenter - 75) < 0.01f, "大写字母应在键格中线上：" + capCenter);
        // 窄键按最宽的字收字号：W 宽 0.9 个字号。
        float narrow = solve(false, false, ENVIRONMENT, 60, 150).main().sizePx();
        check(near(narrow, (60 - 12) / 0.9f), "窄键应按最宽的主标签收字号：" + narrow);

        // 内容域里有提示就为它留位置：底部提示占一条，主标签区变矮。
        KeyFaceParams plain = solve(false, false, ENVIRONMENT, 120, 120);
        KeyFaceParams withBottom = solve(false, true, ENVIRONMENT, 120, 120);
        check(withBottom.bottom() != null && withBottom.main().boxBottomInsetPx() > 0, "底部提示应在下方占一条");
        check(withBottom.main().baseline(120) < plain.main().baseline(120), "留出底部提示后主标签应上移");
        // 键太小、主标签会小于最小字号时，先放弃底部提示。
        KeyFaceParams tiny = solve(false, true, ENVIRONMENT, 200, 40);
        check(tiny.bottom() == null, "主标签放不下最小字号时应先放弃底部提示");
        check(solve(false, true, ENVIRONMENT, 200, 70).bottom() != null, "主标签放得下最小字号时应保留底部提示");

        // 宽键：角标在右上角，居中的主标签碰不到。
        check(solve(true, false, ENVIRONMENT, 300, 150).strategy() == KeyFaceTemplate.Strategy.CENTERED, "宽键应照常居中");
        // 缩小主标签有上限：居中缩小超过 15% 才能避开时改试别的退让。
        KeyFaceTemplate shrinkFirst = new KeyFaceTemplate("shrink-first", template(true, false).slots(), 2, 1, 0, BaselineAnchor.CAP, 0.15f,
            List.of(KeyFaceTemplate.Strategy.SHRINK_MAIN, KeyFaceTemplate.Strategy.STACKED));
        for (int width = 60; width <= 330; width += 10) {
            Map<KeyFaceSlot, KeyFaceSolver.Cell> cells = new EnumMap<>(KeyFaceSlot.class);
            for (KeyFaceSlot slot : shrinkFirst.slots().keySet()) cells.put(slot, new KeyFaceSolver.Cell(width, 150));
            KeyFaceParams shrunk = KeyFaceSolver.solve(shrinkFirst, domain(true, false).measure(MEASURER, 0, BaselineAnchor.CAP), ENVIRONMENT, cells);
            KeyFaceParams free = solve(false, false, ENVIRONMENT, width, 150);
            if (shrunk.strategy() == KeyFaceTemplate.Strategy.SHRINK_MAIN)
                check(shrunk.main().sizePx() >= free.main().sizePx() * 0.85f - 0.01f, "居中缩小超过了上限：" + width);
        }

        // 各种尺寸下：画出来的东西不相碰、不出键格。
        int strategies = 0;
        boolean[] seen = new boolean[KeyFaceTemplate.Strategy.values().length];
        for (int width = 60; width <= 330; width += 10) {
            for (int height = 60; height <= 200; height += 10) {
                for (boolean bottom : new boolean[] {false, true}) {
                    KeyFaceParams params = solve(true, bottom, ENVIRONMENT, width, height);
                    seen[params.strategy().ordinal()] = true;
                    verify(params, bottom, width, height);
                }
            }
        }
        for (boolean value : seen) if (value) strategies++;
        check(strategies >= 3, "尺寸网格应走到至少三种退让方式，实际 " + strategies);

        // 主标签另有上限时首选字号不超过它；不画图标的模板图标边长为 0。
        Map<KeyFaceSlot, KeyFaceSolver.Cell> wideCells = new EnumMap<>(KeyFaceSlot.class);
        wideCells.put(KeyFaceSlot.MAIN, new KeyFaceSolver.Cell(300, 150));
        KeyFaceParams capped = KeyFaceSolver.solve(template(false, false), domain(false, false).measure(MEASURER, 0, BaselineAnchor.CAP),
            ENVIRONMENT, wideCells, 40);
        check(near(capped.main().sizePx(), 40), "主标签应封顶在给定的上限：" + capped.main().sizePx());
        check(capped.iconPx() == 0, "不画图标的模板不应有图标边长");

        // 图标边长按键高比例、夹在上下限之间，不跟字体缩放，也不超过键格的短边。
        KeyFaceTemplate icons = new KeyFaceTemplate("icons", template(false, false).slots(), 2, 1, 0, BaselineAnchor.INK, 0.15f, ORDER,
            new KeyFaceTemplate.IconSpec(0.4f, 16, 26));
        check(near(icon(icons, ENVIRONMENT, 300, 150), 0.4f * 150), "图标边长应按键高比例");
        check(near(icon(icons, new KeyFaceEnvironment(3f, 1.15f), 300, 150), 0.4f * 150), "图标不应跟字体缩放");
        check(near(icon(icons, ENVIRONMENT, 300, 400), 26 * 3), "大键上的图标应封顶");
        check(near(icon(icons, ENVIRONMENT, 300, 60), 16 * 3), "矮键上的图标不应小于下限");
        check(near(icon(icons, ENVIRONMENT, 40, 150), 40 - 2 * 6), "窄键上的图标不应超出左右边距");

                // 两个字母的键面按「左字 + 间距 + 右字」算宽度。
        float pair = KeyFaceDomain.mainWidth(MEASURER, "WE", 100, 0.15f);
        check(near(pair, 90 + 15 + 60), "双字母宽度应含间距：" + pair);
        check(near(KeyFaceDomain.mainWidth(MEASURER, "WE", 100, 0), 150), "没有间距时应整串排");
        // 键帽轮廓：各种键形和尺寸下，右上角提示挪进键帽后仍不压住主标签，主标签不出轮廓；凸起键帽的底部提示离开厚度。
        int moved = 0;
        for (KeyOutline.Shape shape : KeyOutline.Shape.values()) {
            for (float depth : new float[] {0, 9}) {
                KeyOutline outline = new KeyOutline(shape, 30, 3, depth, 6);
                KeyFaceEnvironment framed = new KeyFaceEnvironment(3f, 1f, outline);
                for (int width = 60; width <= 330; width += 30) {
                    for (int height = 120; height <= 240; height += 20) {
                        for (boolean bottom : new boolean[] {false, true}) {
                            KeyFaceParams params = solve(true, bottom, framed, width, height);
                            moved += verifyOutline(params, bottom, outline, width, height);
                            KeyFaceParams.Hint under = params.bottom();
                            if (under != null) {
                                String at = shape + " " + width + "×" + height;
                                check(under.insetPx() - BOTTOM.insetEm() * under.sizePx() >= depth - 0.01f,
                                    "凸起键帽的底部提示应离开厚度：" + at);
                                float hintWidth = domain(true, true).measure(MEASURER, 0, BaselineAnchor.CAP).get(KeyFaceSlot.BOTTOM)
                                    .width(under.sizePx());
                                float edge = height - under.insetPx();
                                check(outline.spans(width, height).fits((width - hintWidth) / 2f, edge - under.inkHeight(),
                                    (width + hintWidth) / 2f, edge), "底部提示出了键帽轮廓：" + at);
                            }
                        }
                    }
                }
            }
        }
        check(moved > 0, "轮廓网格里应有挪进键帽的角标");
        System.out.println("KeyFaceSolverSmoke passed");
    }

    /** 在轮廓里按绘制规则（与 {@link KeyFaceRenderer} 相同）摆出主标签和挪过的角标，检查都在键帽里、互不相碰；返回角标是否挪过（0 或 1）。 */
    private static int verifyOutline(KeyFaceParams params, boolean bottom, KeyOutline outline, int width, int height) {
        String where = outline.shape() + " 深 " + outline.bottomDepthPx() + " " + width + "×" + height
            + (bottom ? " 带底部提示" : "") + " " + params.strategy();
        KeyOutline.Spans spans = outline.spans(width, height);
        Map<KeyFaceSlot, KeyFaceDomain.SlotMetrics> metrics = domain(true, bottom).measure(MEASURER, 0, BaselineAnchor.CAP);
        KeyFaceDomain.SlotMetrics main = metrics.get(KeyFaceSlot.MAIN);
        KeyFaceParams.Main face = params.main();
        float size = face.sizePx();
        float left = (width - main.width(size)) / 2f + face.shiftXPx();
        float right = left + main.width(size);
        float baseline = face.baseline(height);
        float inkTop = baseline + face.inkTopPx(), inkBottom = baseline + face.inkBottomPx();
        check(spans.fits(left, inkTop, right, inkBottom), "主标签出了键帽轮廓：" + where);
        KeyFaceParams.Hint corner = params.topRight();
        if (corner == null) return 0;
        KeyFaceDomain.SlotMetrics hint = metrics.get(KeyFaceSlot.TOP_RIGHT);
        float boxRight = width - corner.insetXPx(), boxWidth = hint.width(corner.sizePx());
        float boxTop = corner.topBaseline() + corner.inkTopPx();
        float offset = spans.cornerOffset(boxRight, boxTop, boxWidth, corner.inkHeight());
        check(!Float.isNaN(offset), "画出来的角标应放得进键帽：" + where);
        float gap = ENVIRONMENT.px(1);
        float cornerLeft = boxRight - boxWidth - offset, cornerBottom = boxTop + corner.inkHeight() + offset;
        check(inkTop >= cornerBottom + gap - 0.5f || right + gap <= cornerLeft + 0.5f, "挪过的角标压住主标签：" + where);
        check(inkBottom <= height, "主标签出了键格：" + where);
        return offset > 0 ? 1 : 0;
    }

    private static float icon(KeyFaceTemplate template, KeyFaceEnvironment environment, int width, int height) {
        Map<KeyFaceSlot, KeyFaceSolver.Cell> cells = new EnumMap<>(KeyFaceSlot.class);
        cells.put(KeyFaceSlot.MAIN, new KeyFaceSolver.Cell(width, height));
        return KeyFaceSolver.solve(template, domain(false, false).measure(MEASURER, 0, BaselineAnchor.CAP), environment, cells).iconPx();
    }

    /** 主标签在键格里、不压住提示：按与 {@link KeyFaceParams} 说明相同的绘制规则算出墨迹框再比较。 */
    private static void verify(KeyFaceParams params, boolean bottom, int width, int height) {
        String where = width + "×" + height + (bottom ? " 带底部提示" : "") + " " + params.strategy();
        KeyFaceDomain.SlotMetrics main = domain(true, bottom).measure(MEASURER, 0, BaselineAnchor.CAP).get(KeyFaceSlot.MAIN);
        KeyFaceParams.Main face = params.main();
        float size = face.sizePx();
        check(size > 0, "主标签字号应为正：" + where);
        float left = (width - main.width(size)) / 2f + face.shiftXPx();
        float right = left + main.width(size);
        float baseline = face.baseline(height);
        float inkTop = baseline + face.inkTopPx();
        float inkBottom = baseline + face.inkBottomPx();
        float side = ENVIRONMENT.px(2), gap = ENVIRONMENT.px(1);
        check(left >= side - 0.5f && right <= width - side + 0.5f, "主标签超出左右边距：" + where);
        check(inkTop >= face.boxTopPx() - 0.5f && inkBottom <= height - face.boxBottomInsetPx() + 0.5f,
            "主标签超出主标签区：" + where);
        KeyFaceParams.Hint corner = params.topRight();
        if (corner != null) {
            KeyFaceDomain.SlotMetrics hint = domain(true, bottom).measure(MEASURER, 0, BaselineAnchor.CAP).get(KeyFaceSlot.TOP_RIGHT);
            float cornerLeft = width - corner.insetXPx() - hint.width(corner.sizePx());
            float cornerBottom = corner.topBaseline() + corner.inkBottomPx();
            check(inkTop >= cornerBottom + gap - 0.5f || right + gap <= cornerLeft + 0.5f, "主标签压住角标：" + where);
        } else {
            check(params.strategy() == KeyFaceTemplate.Strategy.HIDE_HINTS, "角标只应在隐藏退让时缺席：" + where);
        }
        KeyFaceParams.Hint under = params.bottom();
        if (under != null) {
            KeyFaceDomain.SlotMetrics hint = domain(true, bottom).measure(MEASURER, 0, BaselineAnchor.CAP).get(KeyFaceSlot.BOTTOM);
            check(hint.width(under.sizePx()) <= width - 2 * side + 0.5f, "底部提示超出键宽：" + where);
            check(inkBottom <= height - under.insetPx() - under.inkHeight() + 0.5f, "主标签压住底部提示：" + where);
        }
    }

    static boolean near(float actual, float expected) {
        return Math.abs(actual - expected) < 0.01f;
    }

    static void check(boolean condition, String message) {
        if (!condition) throw new AssertionError(message);
    }
}
