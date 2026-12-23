package app.msime.android;

/** 工具栏常驻按钮（靠边的那一个）的取值规则；按钮身份复用 {@link ToolbarOrderPolicy}。 */
public final class ToolbarPinnedPolicy {
    public static final ToolbarOrderPolicy.Item DEFAULT = ToolbarOrderPolicy.Item.DISMISS;

    private ToolbarPinnedPolicy() {}

    public static String[] choices() {
        ToolbarOrderPolicy.Item[] items = ToolbarOrderPolicy.Item.values();
        String[] ids = new String[items.length];
        for (int index = 0; index < items.length; index++) ids[index] = items[index].id;
        return ids;
    }

    public static ToolbarOrderPolicy.Item item(String value) {
        if (value != null) {
            for (ToolbarOrderPolicy.Item item : ToolbarOrderPolicy.Item.values())
                if (item.id.equals(value)) return item;
        }
        return DEFAULT;
    }
}
