package app.msime.android;

import app.msime.android.KeyboardActionRow.DesignEntry;
import app.msime.android.KeyboardActionRow.DesignSlot;
import java.util.ArrayList;
import java.util.List;

/** 连点轮换时对齐拼音九键的语言键。九宫格两边各占 3/20，紧挨侧栏的半列为轮换键。 */
public enum LanguageCyclePosition {
    ORIGINAL, LEFT, RIGHT;

    public static LanguageCyclePosition of(boolean cycle, boolean swap, boolean languageBeforeSpace) {
        if (!cycle) return ORIGINAL;
        if (swap) return LEFT;
        // 明确选择放在空格左边时，原有排布按空格之前的实际按键决定位置。
        return languageBeforeSpace ? ORIGINAL : RIGHT;
    }

    /** 只调整字母层。分离式键盘的空格与两侧按键另行切分，不套用整行的坐标。 */
    public List<DesignEntry> align(List<DesignEntry> entries) {
        if (this == ORIGINAL || entries.isEmpty()) return entries;
        int language = index(entries, DesignSlot.LANGUAGE);
        int space = index(entries, DesignSlot.SPACE);
        if (language < 0 || space < 0) return entries;
        // 只调整语言键紧靠回车的底行或交换后靠左的底行。手写另有重写、删除两键。
        if (this == RIGHT && language != entries.size() - 2) return entries;
        if (this == LEFT && (language > 1 || space <= 1)) return entries;
        float side = KeyboardActionRow.DESIGN_NINE_SIDE_WEIGHT;
        float half = KeyboardActionRow.DESIGN_NINE_HALF_COLUMN_WEIGHT;
        int edge = this == RIGHT ? entries.size() - 1 : language == 0 ? 1 : 0;
        float remaining = entries.get(space).weight()
            + (entries.get(edge).weight() - side) + (entries.get(language).weight() - half);
        if (remaining < 1f) return entries;
        if (entries.get(edge).weight() == side && entries.get(language).weight() == half && language != 0)
            return entries;
        List<DesignEntry> result = new ArrayList<>(entries);
        result.set(space, new DesignEntry(DesignSlot.SPACE, remaining));
        result.set(this == RIGHT ? edge : 0, new DesignEntry(entries.get(edge).slot(), side));
        result.set(this == RIGHT ? language : 1, new DesignEntry(DesignSlot.LANGUAGE, half));
        return List.copyOf(result);
    }

    /** 手写底行把右侧轮换键放到回车左边。重写和删除仍保持原先的相对顺序。 */
    List<DesignEntry> alignHandwriting(List<DesignEntry> entries) {
        if (this != RIGHT) return align(entries);
        int language = index(entries, DesignSlot.LANGUAGE);
        int last = entries.size() - 1;
        if (language < 0 || entries.get(last).slot() != DesignSlot.RETURN) return entries;
        List<DesignEntry> moved = new ArrayList<>(entries);
        DesignEntry cycleKey = moved.remove(language);
        moved.add(moved.size() - 1, cycleKey);
        return align(moved);
    }

    /** 分离的字母行插入中缝前，按当前九键的外框对齐语言键。手机横屏九键仍铺满窗口。 */
    List<DesignEntry> alignSplit(List<DesignEntry> entries, NineKeySplitPolicy.Columns columns,
            boolean phoneSplit, float gap, boolean commaVisible) {
        if (this == ORIGINAL || (columns == null && !phoneSplit)) return entries;
        int language = index(entries, DesignSlot.LANGUAGE);
        int space = index(entries, DesignSlot.SPACE);
        if (language < 0 || space < 0) return entries;
        if (this == RIGHT && language != entries.size() - 2) return entries;
        if (this == LEFT && language > 1) return entries;
        float originalLanguageWeight = entries.get(language).weight();
        if (phoneSplit) {
            entries = align(entries);
            language = index(entries, DesignSlot.LANGUAGE);
        }

        float rowWeight = 0;
        for (DesignEntry entry : entries) {
            if (commaVisible || entry.slot() != DesignSlot.COMMA) rowWeight += entry.weight();
        }
        float languageWeight;
        float edgeWeight;
        if (phoneSplit) {
            // 换算全宽九键的中心位置，保留英文语言键本身的宽度，把调整留给外侧键和空格。
            float anchor = rowWeight / (1f - gap) * fullWidthAnchorShare();
            languageWeight = originalLanguageWeight;
            edgeWeight = anchor - languageWeight / 2f;
        } else {
            float width = columns.digits() + columns.gap() + columns.keys();
            float weightPerDp = rowWeight / ((1f - gap) * width);
            float gridTotal = NineKeyLayout.GRID_WEIGHT + 2 * NineKeyLayout.SIDE_COLUMN_WEIGHT;
            languageWeight = (this == LEFT ? columns.digits() / 6f
                : columns.keys() * NineKeyLayout.GRID_WEIGHT / (6f * gridTotal)) * weightPerDp;
            edgeWeight = this == LEFT ? languageWeight
                : columns.keys() * NineKeyLayout.SIDE_COLUMN_WEIGHT / gridTotal * weightPerDp;
        }
        int edge = this == RIGHT ? language + 1 : language - 1;
        float spaceWeight = entries.get(space).weight() + entries.get(language).weight() - languageWeight;
        if (edge >= 0) spaceWeight += entries.get(edge).weight() - edgeWeight;
        if (spaceWeight < 1f) return entries;
        List<DesignEntry> result = new ArrayList<>(entries);
        if (edge >= 0) result.set(edge, new DesignEntry(entries.get(edge).slot(), edgeWeight));
        result.set(language, new DesignEntry(DesignSlot.LANGUAGE, languageWeight));
        result.set(space, new DesignEntry(DesignSlot.SPACE, spaceWeight));
        return List.copyOf(result);
    }

    /** 借用的数字层在交换后，左侧轮换键的中心与字母层对齐。 */
    List<DesignEntry> alignBorrowedNumberPad(List<DesignEntry> entries) {
        if (this != LEFT || entries.size() < 2) return entries;
        List<DesignEntry> ordered = new ArrayList<>(entries);
        if (ordered.get(0).slot() == DesignSlot.LANGUAGE)
            java.util.Collections.swap(ordered, 0, 1);
        float[] weights = new float[ordered.size()];
        float total = 0;
        for (int i = 0; i < weights.length; i++) {
            weights[i] = ordered.get(i).weight();
            total += weights[i];
        }
        if (!alignNumericAnchor(ordered, weights, total * fullWidthAnchorShare())) return entries;
        for (int i = 0; i < weights.length; i++)
            ordered.set(i, new DesignEntry(ordered.get(i).slot(), weights[i]));
        return List.copyOf(ordered);
    }

    /** 大屏交换时，轮换键移到数字左翼外侧，另外的入口仍留在原来的分段。 */
    List<DesignEntry> arrangeBorrowedSplitNumberPad(List<DesignEntry> entries) {
        if (this != LEFT || index(entries, DesignSlot.LANGUAGE) != 1) return entries;
        List<DesignEntry> ordered = new ArrayList<>(entries);
        java.util.Collections.swap(ordered, 0, 1);
        return List.copyOf(ordered);
    }

    /** 数字层先完成原有分段，再在轮换键所在的一段内分配宽度。 */
    void alignBorrowedSplitNumberPad(List<DesignEntry> entries, float[] weights, float gap,
            NineKeySplitPolicy.Columns columns, boolean symbolFirst) {
        if (this == ORIGINAL || (columns == null && this == LEFT)) return;
        float total = gap;
        for (float weight : weights) total += weight;
        float width = columns == null ? 0 : columns.digits() + columns.gap() + columns.keys();
        if (this == LEFT) {
            if (index(entries, DesignSlot.LANGUAGE) != 0 || weights.length < 2) return;
            float anchor = total * columns.digits() / width / (symbolFirst ? 4f : 12f);
            float languageWeight = 2f * anchor;
            float neighborWeight = weights[0] + weights[1] - languageWeight;
            if (languageWeight < 1f || neighborWeight < 1f) return;
            weights[0] = languageWeight;
            weights[1] = neighborWeight;
        } else {
            float contentShare = columns == null ? 1f : columns.keys() / width;
            alignNumericAnchor(entries, weights, total * contentShare * fullWidthAnchorShare());
        }
    }

    private static float fullWidthAnchorShare() {
        return (KeyboardActionRow.DESIGN_NINE_SIDE_WEIGHT
            + KeyboardActionRow.DESIGN_NINE_HALF_COLUMN_WEIGHT / 2f) / KeyboardActionRow.ROW_SHARES;
    }

    private boolean alignNumericAnchor(List<DesignEntry> entries, float[] weights, float anchor) {
        int language = index(entries, DesignSlot.LANGUAGE);
        if (language < 0 || (this == LEFT ? language != 1 : language != entries.size() - 2))
            return false;
        int edge = this == LEFT ? language - 1 : language + 1;
        int zero = index(entries, DesignSlot.ZERO);
        int space = index(entries, DesignSlot.SPACE);
        int fill = space < 0 || (zero >= 0 && weights[zero] >= weights[space]) ? zero : space;
        if (fill < 0) return false;
        float edgeWeight = anchor - weights[language] / 2f;
        float fillWeight = weights[fill] + weights[edge] - edgeWeight;
        if (edgeWeight <= 0f || fillWeight < 1f) return false;
        weights[edge] = edgeWeight;
        weights[fill] = fillWeight;
        return true;
    }

    private static int index(List<DesignEntry> entries, DesignSlot slot) {
        for (int i = 0; i < entries.size(); i++) if (entries.get(i).slot() == slot) return i;
        return -1;
    }
}
