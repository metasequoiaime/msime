package app.msime.android;

import java.util.ArrayList;
import java.util.Collections;
import java.util.EnumSet;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.Set;
import java.util.function.Predicate;

public final class ToolbarEditPolicy {
    public enum Side {
        LEFT("left"), RIGHT("right");

        public final String id;

        Side(String id) { this.id = id; }

        public static Side of(String id) { return LEFT.id.equals(id) ? LEFT : RIGHT; }
    }

    public record Layout(List<ToolbarOrderPolicy.Item> order, ToolbarOrderPolicy.Item pinned,
            Set<ToolbarOrderPolicy.Item> enabled, Side side) {
        public Layout {
            order = List.copyOf(order);
            enabled = Collections.unmodifiableSet(copy(enabled));
        }

        public boolean shows(ToolbarOrderPolicy.Item item) { return item == pinned || enabled.contains(item); }

        public List<ToolbarOrderPolicy.Item> strip() {
            List<ToolbarOrderPolicy.Item> strip = new ArrayList<>();
            for (ToolbarOrderPolicy.Item item : order) if (item != pinned && enabled.contains(item)) strip.add(item);
            strip.add(side == Side.RIGHT ? strip.size() : 0, pinned);
            return Collections.unmodifiableList(strip);
        }
    }

    public record Write(Map<String, Object> local, Map<String, Boolean> shared) {
        public boolean isEmpty() { return local.isEmpty() && shared.isEmpty(); }
    }

    private static final Set<String> SHARED_ON_BY_FACTORY = Set.of("emoji", "skin");

    private ToolbarEditPolicy() {}

    public static Layout read(String order, String pinned, String side, Predicate<ToolbarOrderPolicy.Item> enabled) {
        Set<ToolbarOrderPolicy.Item> on = EnumSet.noneOf(ToolbarOrderPolicy.Item.class);
        for (ToolbarOrderPolicy.Item item : ToolbarOrderPolicy.DEFAULT_ORDER) if (enabled.test(item)) on.add(item);
        return new Layout(ToolbarOrderPolicy.ordered(order), ToolbarPinnedPolicy.item(pinned), on, Side.of(side));
    }

    public static Layout factory() {
        return read(null, null, null, item -> local(item)
            ? AndroidLocalSettings.defaults().bool(item.preferenceKey)
            : SHARED_ON_BY_FACTORY.contains(item.preferenceKey));
    }

    public static boolean local(ToolbarOrderPolicy.Item item) {
        return AndroidLocalSettings.specs().containsKey(item.preferenceKey);
    }

    public static Layout place(Layout layout, ToolbarOrderPolicy.Item item, int index) {
        List<ToolbarOrderPolicy.Item> strip = new ArrayList<>(layout.strip());
        if (!strip.remove(item)) return layout;
        strip.add(Math.max(0, Math.min(strip.size(), index)), item);
        if (strip.equals(layout.strip())) return layout;
        List<Integer> slots = new ArrayList<>();
        for (ToolbarOrderPolicy.Item shown : strip) slots.add(layout.order().indexOf(shown));
        Collections.sort(slots);
        List<ToolbarOrderPolicy.Item> order = new ArrayList<>(layout.order());
        for (int position = 0; position < strip.size(); position++) order.set(slots.get(position), strip.get(position));
        return repinned(layout, order, strip, copy(layout.enabled()));
    }

    public static Layout shift(Layout layout, ToolbarOrderPolicy.Item item, int delta) {
        int index = layout.strip().indexOf(item);
        return index < 0 ? layout : place(layout, item, index + delta);
    }

    public static boolean rowHidden(Layout layout, boolean symbolShown) {
        return !symbolShown && !layout.enabled().contains(ToolbarPinnedPolicy.DEFAULT)
            && layout.strip().equals(List.of(ToolbarPinnedPolicy.DEFAULT));
    }

    public static boolean removable(Layout layout, ToolbarOrderPolicy.Item item) {
        return layout.shows(item) && !(item == ToolbarPinnedPolicy.DEFAULT && layout.strip().size() == 1);
    }

    public static Layout remove(Layout layout, ToolbarOrderPolicy.Item item) {
        if (!removable(layout, item)) return layout;
        Set<ToolbarOrderPolicy.Item> enabled = copy(layout.enabled());
        enabled.remove(item);
        List<ToolbarOrderPolicy.Item> strip = new ArrayList<>(layout.strip());
        strip.remove(item);
        if (strip.isEmpty()) return new Layout(layout.order(), ToolbarPinnedPolicy.DEFAULT, enabled, layout.side());
        if (item != layout.pinned()) return new Layout(layout.order(), layout.pinned(), enabled, layout.side());
        return repinned(layout, layout.order(), strip, enabled);
    }

    public static Layout add(Layout layout, ToolbarOrderPolicy.Item item) {
        if (layout.shows(item)) return layout;
        List<ToolbarOrderPolicy.Item> others = new ArrayList<>(layout.strip());
        others.remove(layout.pinned());
        List<ToolbarOrderPolicy.Item> order = new ArrayList<>(layout.order());
        if (!others.isEmpty()) {
            order.remove(item);
            order.add(layout.side() == Side.RIGHT ? order.indexOf(others.get(0))
                : order.indexOf(others.get(others.size() - 1)) + 1, item);
        }
        Set<ToolbarOrderPolicy.Item> enabled = copy(layout.enabled());
        enabled.add(item);
        return new Layout(order, layout.pinned(), enabled, layout.side());
    }

    public static Layout toggle(Layout layout, ToolbarOrderPolicy.Item item) {
        return layout.shows(item) ? remove(layout, item) : add(layout, item);
    }

    public static Layout withSide(Layout layout, Side side) {
        return new Layout(layout.order(), layout.pinned(), layout.enabled(), side);
    }

    public static Write diff(Layout before, Layout after) {
        Map<String, Object> local = new LinkedHashMap<>();
        Map<String, Boolean> shared = new LinkedHashMap<>();
        if (!before.order().equals(after.order()))
            local.put(AndroidLocalSettings.TOOLBAR_ORDER, ToolbarOrderPolicy.format(after.order()));
        if (before.pinned() != after.pinned()) local.put(AndroidLocalSettings.TOOLBAR_PINNED, after.pinned().id);
        if (before.side() != after.side()) local.put(AndroidLocalSettings.TOOLBAR_SIDE, after.side().id);
        for (ToolbarOrderPolicy.Item item : ToolbarOrderPolicy.DEFAULT_ORDER) {
            boolean on = after.enabled().contains(item);
            if (before.enabled().contains(item) == on) continue;
            if (local(item)) local.put(item.preferenceKey, on);
            else shared.put(item.preferenceKey, on);
        }
        return new Write(local, shared);
    }

    private static Layout repinned(Layout before, List<ToolbarOrderPolicy.Item> order,
            List<ToolbarOrderPolicy.Item> strip, Set<ToolbarOrderPolicy.Item> enabled) {
        ToolbarOrderPolicy.Item pinned = strip.get(before.side() == Side.RIGHT ? strip.size() - 1 : 0);
        if (pinned != before.pinned() && strip.contains(before.pinned())) enabled.add(before.pinned());
        return new Layout(order, pinned, enabled, before.side());
    }

    private static Set<ToolbarOrderPolicy.Item> copy(Set<ToolbarOrderPolicy.Item> items) {
        Set<ToolbarOrderPolicy.Item> copy = EnumSet.noneOf(ToolbarOrderPolicy.Item.class);
        copy.addAll(items);
        return copy;
    }
}
