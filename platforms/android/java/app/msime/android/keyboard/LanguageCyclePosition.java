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
            float fullWidthScale = rowWeight / (1f - gap) / KeyboardActionRow.ROW_SHARES;
            float anchor = (KeyboardActionRow.DESIGN_NINE_SIDE_WEIGHT
                + KeyboardActionRow.DESIGN_NINE_HALF_COLUMN_WEIGHT / 2f) * fullWidthScale;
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

    private static int index(List<DesignEntry> entries, DesignSlot slot) {
        for (int i = 0; i < entries.size(); i++) if (entries.get(i).slot() == slot) return i;
        return -1;
    }
}
