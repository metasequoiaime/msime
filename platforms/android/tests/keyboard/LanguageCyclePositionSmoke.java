import app.msime.android.KeyboardActionRow;
import app.msime.android.KeyboardActionRow.DesignEntry;
import app.msime.android.KeyboardActionRow.DesignSlot;
import app.msime.android.KeyboardLayout;
import app.msime.android.LanguageCyclePosition;
import app.msime.android.TouchKeyStyle;
import java.util.List;

public final class LanguageCyclePositionSmoke {
    public static void main(String[] args) {
        for (boolean swap : new boolean[] {false, true}) {
            LanguageCyclePosition cycle = LanguageCyclePosition.of(true, swap, false);
            for (boolean globe : new boolean[] {false, true})
                for (boolean symbolFirst : new boolean[] {false, true})
                    for (TouchKeyStyle.Row style : TouchKeyStyle.Row.values())
                        for (int layout : new int[] {KeyboardLayout.STANDARD_TOUCH_LAYOUT,
                                KeyboardLayout.QUANPIN_NINE_KEY_LAYOUT, KeyboardLayout.FOURTEEN_KEY_LAYOUT,
                                KeyboardLayout.EIGHTEEN_KEY_LAYOUT}) {
                            List<DesignEntry> original = KeyboardActionRow.designEntries(layout, globe, swap,
                                false, false, style, symbolFirst, TouchKeyStyle.NumberPadSpace.PLATFORM_DEFAULT);
                            check(LanguageCyclePosition.of(false, swap, false).align(original).equals(original),
                                "关闭轮换保留原有排布");
                            if (original.isEmpty()) continue;
                            List<DesignEntry> adjusted = cycle.align(original);
                            check(adjusted.size() == original.size(), "按键数量不变");
                            for (DesignEntry key : original)
                                check(adjusted.stream().filter(entry -> entry.slot() == key.slot()).count() == 1,
                                    "不丢键不重复");
                            float width = 0;
                            float center = -1;
                            for (DesignEntry entry : adjusted) {
                                check(entry.weight() > 0, "按键宽度为正");
                                if (entry.slot() == DesignSlot.LANGUAGE) center = width + entry.weight() / 2;
                                width += entry.weight();
                            }
                            check(Math.abs(width - 10f) < 0.001f, "整行总份额不变");
                            float anchor = KeyboardActionRow.DESIGN_NINE_SIDE_WEIGHT
                                + KeyboardActionRow.DESIGN_NINE_HALF_COLUMN_WEIGHT / 2;
                            check(Math.abs(center - (swap ? anchor : width - anchor)) < 0.001f,
                                "轮换键靠九宫格侧栏的半列居中 " + original + " → " + adjusted);
                        }
        }
        check(LanguageCyclePosition.of(true, false, true) == LanguageCyclePosition.ORIGINAL,
            "保留用户显式选择的空格左侧位置");
    }

    private static void check(boolean ok, String message) {
        if (!ok) throw new AssertionError(message);
    }
}
