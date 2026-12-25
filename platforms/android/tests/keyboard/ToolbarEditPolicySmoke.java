package app.msime.android;

import app.msime.android.ToolbarEditPolicy.Layout;
import app.msime.android.ToolbarEditPolicy.Side;
import app.msime.android.ToolbarEditPolicy.Write;
import app.msime.android.ToolbarOrderPolicy.Item;
import java.util.HashMap;
import java.util.HashSet;
import java.util.List;
import java.util.Map;
import java.util.Random;

public final class ToolbarEditPolicySmoke {
    public static void main(String[] args) {
        factory();
        reading();
        moving();
        removing();
        adding();
        sides();
        reset();
        persistence();
        rowHidden();
        System.out.println("ToolbarEditPolicySmoke ok");
    }

    private static void factory() {
        Layout layout = ToolbarEditPolicy.factory();
        check(layout.strip().equals(List.of(Item.EMOJI, Item.PHRASE, Item.SKIN, Item.SCHEME, Item.DISMISS)),
            "factory toolbar matches what a fresh install draws (shared touch_toolbar.clipboard is off)");
        check(layout.pinned() == Item.DISMISS && layout.side() == Side.RIGHT, "factory pin and side");
        check(!layout.enabled().contains(Item.DISMISS), "the dismiss switch itself is off by factory");
        check(!AndroidLocalSettings.spec(AndroidLocalSettings.TOOLBAR_SIDE).synced, "side stays on this device");
        check("right".equals(AndroidLocalSettings.defaults().choice(AndroidLocalSettings.TOOLBAR_SIDE)), "side defaults right");
        check(Side.of(null) == Side.RIGHT && Side.of("x") == Side.RIGHT && Side.of("left") == Side.LEFT, "side parsing");
        check(ToolbarEditPolicy.diff(layout, layout).isEmpty(), "opening the panel writes nothing");
    }

    private static void reading() {
        Layout layout = ToolbarEditPolicy.read("undo,emoji,skin", "skin", null,
            item -> item == Item.UNDO || item == Item.EMOJI);
        check(layout.strip().equals(List.of(Item.UNDO, Item.EMOJI, Item.SKIN)), "pinned is shown although its switch is off, at the edge");
        check(ToolbarEditPolicy.read(null, "unknown", "left", item -> false).strip().equals(List.of(Item.DISMISS)),
            "missing order and unknown pin fall back");
    }

    private static void moving() {
        Layout start = layout(Side.RIGHT, Item.DISMISS, Item.EMOJI, Item.SKIN, Item.SCHEME);
        Layout swapped = ToolbarEditPolicy.place(start, Item.SCHEME, 0);
        check(swapped.strip().equals(List.of(Item.SCHEME, Item.EMOJI, Item.SKIN, Item.DISMISS)), "drag within the row");
        Write write = ToolbarEditPolicy.diff(start, swapped);
        check(write.shared().isEmpty() && write.local().keySet().equals(java.util.Set.of(AndroidLocalSettings.TOOLBAR_ORDER)),
            "reordering writes only the order");
        check(hidden(swapped).equals(hidden(start)), "hidden buttons keep their slots");

        Layout repinned = ToolbarEditPolicy.place(start, Item.EMOJI, 3);
        check(repinned.pinned() == Item.EMOJI, "the button dragged to the edge becomes the pinned one");
        check(repinned.strip().equals(List.of(Item.SKIN, Item.SCHEME, Item.DISMISS, Item.EMOJI)), "the old pin stays on the row");
        check(Boolean.TRUE.equals(ToolbarEditPolicy.diff(start, repinned).local().get(AndroidLocalSettings.TOOLBAR_DISMISS)),
            "the unpinned dismiss key gets its switch turned on so it does not vanish");
        check("emoji".equals(ToolbarEditPolicy.diff(start, repinned).local().get(AndroidLocalSettings.TOOLBAR_PINNED)), "pin written");

        Layout inward = ToolbarEditPolicy.place(start, Item.DISMISS, 0);
        check(inward.pinned() == Item.SCHEME && inward.strip().get(0) == Item.DISMISS, "dragging the pin away repins the new edge");

        check(ToolbarEditPolicy.shift(start, Item.SCHEME, 1).pinned() == Item.SCHEME, "后移 into the edge pins");
        check(ToolbarEditPolicy.shift(start, Item.EMOJI, -1).equals(start), "前移 past the start does nothing");
        check(ToolbarEditPolicy.shift(start, Item.DISMISS, 1).equals(start), "后移 past the end does nothing");
        check(ToolbarEditPolicy.place(start, Item.UNDO, 0).equals(start), "a hidden button cannot be dragged");

        Layout left = ToolbarEditPolicy.withSide(start, Side.LEFT);
        Layout pinLeft = ToolbarEditPolicy.shift(left, Item.EMOJI, -1);
        check(pinLeft.pinned() == Item.EMOJI && pinLeft.strip().get(1) == Item.DISMISS, "on the left the first button is pinned");
    }

    private static void removing() {
        Layout start = layout(Side.RIGHT, Item.DISMISS, Item.EMOJI, Item.SKIN);
        Layout less = ToolbarEditPolicy.remove(start, Item.EMOJI);
        check(less.strip().equals(List.of(Item.SKIN, Item.DISMISS)) && less.pinned() == Item.DISMISS, "remove");
        check(ToolbarEditPolicy.diff(start, less).shared().equals(Map.of("emoji", false))
            && ToolbarEditPolicy.diff(start, less).local().isEmpty(), "removing writes only that switch");

        Layout noPin = ToolbarEditPolicy.remove(start, Item.DISMISS);
        check(noPin.pinned() == Item.SKIN && noPin.strip().equals(List.of(Item.EMOJI, Item.SKIN)), "removing the pin pins the neighbour");

        Layout one = ToolbarEditPolicy.remove(noPin, Item.EMOJI);
        check(ToolbarEditPolicy.removable(one, Item.SKIN), "the last other button can go");
        Layout emptied = ToolbarEditPolicy.remove(one, Item.SKIN);
        check(emptied.strip().equals(List.of(Item.DISMISS)), "the edge never empties: dismiss comes back");
        check(!ToolbarEditPolicy.removable(emptied, Item.DISMISS) && ToolbarEditPolicy.remove(emptied, Item.DISMISS).equals(emptied),
            "a lone dismiss key cannot be removed");
        check(!ToolbarEditPolicy.removable(start, Item.UNDO), "nothing to remove for a hidden button");
    }

    private static void adding() {
        Layout start = layout(Side.RIGHT, Item.DISMISS, Item.EMOJI, Item.SKIN);
        Layout added = ToolbarEditPolicy.toggle(start, Item.VOICE);
        check(added.strip().equals(List.of(Item.VOICE, Item.EMOJI, Item.SKIN, Item.DISMISS)), "added away from the edge");
        check(ToolbarEditPolicy.diff(start, added).shared().equals(Map.of("touch_voice_shortcut", true)), "voice switch is shared");
        check(ToolbarEditPolicy.toggle(added, Item.VOICE).strip().equals(start.strip()), "tapping again removes");
        check(ToolbarEditPolicy.add(start, Item.SKIN).equals(start), "adding a shown button does nothing");
        Layout left = ToolbarEditPolicy.withSide(start, Side.LEFT);
        check(ToolbarEditPolicy.add(left, Item.VOICE).strip().equals(List.of(Item.DISMISS, Item.EMOJI, Item.SKIN, Item.VOICE)),
            "left side appends at the far end");
        Layout lone = layout(Side.RIGHT, Item.DISMISS);
        check(ToolbarEditPolicy.add(lone, Item.PASTE).strip().equals(List.of(Item.PASTE, Item.DISMISS)), "adding beside a lone pin");
    }

    private static void sides() {
        Layout start = layout(Side.RIGHT, Item.DISMISS, Item.EMOJI, Item.SKIN);
        Layout left = ToolbarEditPolicy.withSide(start, Side.LEFT);
        check(left.strip().equals(List.of(Item.DISMISS, Item.EMOJI, Item.SKIN)) && left.pinned() == Item.DISMISS,
            "the pin follows the edge, the rest keep their order");
        check(ToolbarEditPolicy.diff(start, left).local().equals(Map.of(AndroidLocalSettings.TOOLBAR_SIDE, "left"))
            && ToolbarEditPolicy.diff(start, left).shared().isEmpty(), "only the side is written");
    }

    private static void reset() {
        Layout factory = ToolbarEditPolicy.factory();
        Layout edited = ToolbarEditPolicy.withSide(ToolbarEditPolicy.place(
            ToolbarEditPolicy.add(factory, Item.UNDO), Item.EMOJI, 5), Side.LEFT);
        Store store = new Store();
        store.apply(ToolbarEditPolicy.diff(factory, edited));
        store.apply(ToolbarEditPolicy.diff(edited, ToolbarEditPolicy.factory()));
        check(store.read().equals(factory), "恢复默认 restores order, pin, side and every switch");
        check(AndroidLocalSettings.defaults().text(AndroidLocalSettings.TOOLBAR_ORDER).equals(store.text(AndroidLocalSettings.TOOLBAR_ORDER)),
            "factory order string");
    }

    private static void persistence() {
        Random random = new Random(7);
        Item[] items = Item.values();
        for (int round = 0; round < 300; round++) {
            Store store = new Store();
            Layout layout = store.read();
            for (int step = 0; step < 30; step++) {
                Item item = items[random.nextInt(items.length)];
                Layout next = switch (random.nextInt(4)) {
                    case 0 -> ToolbarEditPolicy.toggle(layout, item);
                    case 1 -> ToolbarEditPolicy.place(layout, item, random.nextInt(20) - 1);
                    case 2 -> ToolbarEditPolicy.shift(layout, item, random.nextBoolean() ? 1 : -1);
                    default -> ToolbarEditPolicy.withSide(layout, random.nextBoolean() ? Side.LEFT : Side.RIGHT);
                };
                store.apply(ToolbarEditPolicy.diff(layout, next));
                check(store.read().equals(next), "stored keys read back as the edited layout, round " + round);
                List<Item> strip = next.strip();
                check(!strip.isEmpty() && new HashSet<>(strip).size() == strip.size(), "no duplicates, never empty");
                check(strip.get(next.side() == Side.RIGHT ? strip.size() - 1 : 0) == next.pinned(), "the pin is at the edge");
                check(next.order().size() == items.length && new HashSet<>(next.order()).size() == items.length, "order keeps every button");
                layout = next;
            }
        }
    }

    private static final class Store {
        private final Map<String, Object> local = new HashMap<>();
        private final Map<String, Boolean> shared = new HashMap<>(Map.of("emoji", true, "clipboard", false, "skin", true,
            "undo", false, "redo", false, "touch_voice_shortcut", false));

        void apply(Write write) {
            local.putAll(write.local());
            shared.putAll(write.shared());
        }

        String text(String key) {
            Object value = local.get(key);
            return value != null ? (String) value : key.equals(AndroidLocalSettings.TOOLBAR_ORDER)
                ? AndroidLocalSettings.defaults().text(key) : AndroidLocalSettings.defaults().choice(key);
        }

        Layout read() {
            return ToolbarEditPolicy.read(text(AndroidLocalSettings.TOOLBAR_ORDER), text(AndroidLocalSettings.TOOLBAR_PINNED),
                text(AndroidLocalSettings.TOOLBAR_SIDE), item -> AndroidLocalSettings.specs().containsKey(item.preferenceKey)
                    ? (Boolean) local.getOrDefault(item.preferenceKey, AndroidLocalSettings.defaults().bool(item.preferenceKey))
                    : shared.get(item.preferenceKey));
        }
    }

    private static void rowHidden() {
        Layout alone = layout(Side.RIGHT, Item.DISMISS);
        check(ToolbarEditPolicy.rowHidden(alone, false), "a lone pinned dismiss key with its switch off hides the row");
        check(!ToolbarEditPolicy.rowHidden(alone, true), "the long-space symbol key keeps the row");
        check(!ToolbarEditPolicy.rowHidden(layout(Side.RIGHT, Item.DISMISS, Item.DISMISS), false),
            "with its switch on the dismiss key keeps the row");
        check(!ToolbarEditPolicy.rowHidden(layout(Side.RIGHT, Item.SKIN), false), "another pinned button keeps the row");
        check(!ToolbarEditPolicy.rowHidden(layout(Side.RIGHT, Item.DISMISS, Item.EMOJI), false), "any tool keeps the row");
        Layout dragged = ToolbarEditPolicy.shift(layout(Side.RIGHT, Item.DISMISS, Item.EMOJI), Item.EMOJI, 1);
        check(!ToolbarEditPolicy.rowHidden(ToolbarEditPolicy.remove(dragged, Item.EMOJI), false),
            "after another button was pinned the dismiss switch stays on, and so does the row");
    }

    private static List<Item> hidden(Layout layout) {
        return layout.order().stream().map(item -> layout.shows(item) ? null : item).collect(java.util.stream.Collectors.toList());
    }

    private static Layout layout(Side side, Item pinned, Item... shown) {
        java.util.Set<Item> enabled = new HashSet<>(List.of(shown));
        return ToolbarEditPolicy.read(null, pinned.id, side.id, enabled::contains);
    }

    private static void check(boolean condition, String message) {
        if (!condition) throw new AssertionError(message);
    }
}
