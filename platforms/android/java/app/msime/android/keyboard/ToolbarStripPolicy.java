package app.msime.android;

import app.msime.android.home.ReorderPolicy;

public final class ToolbarStripPolicy {
    public enum Motion { KEEP, SNAP, SLIDE }

    private ToolbarStripPolicy() {}

    public static Motion motion(boolean placed, float slidingTo, float x, float destination, boolean animate) {
        if (slidingTo == destination) return Motion.KEEP;
        return placed && animate && x != destination ? Motion.SLIDE : Motion.SNAP;
    }

    public static int pinnedSlot(int count, ToolbarEditPolicy.Side side) {
        return side == ToolbarEditPolicy.Side.RIGHT ? count - 1 : 0;
    }

    public static boolean onBadge(float x, float y, float cell, float badge, float margin) {
        return x >= cell - badge - margin && x <= cell && y >= 0 && y <= badge + margin;
    }

    public static boolean hiddenByPin(int index, int from, int target, int count, float width, float cell,
            ToolbarEditPolicy.Side side, float scroll) {
        int slot = from < 0 ? index : ReorderPolicy.dragSlot(index, from, target);
        if (slot == pinnedSlot(count, side)) return false;
        float centre = slotX(slot, count, width, cell, side, scroll) + cell / 2;
        return side == ToolbarEditPolicy.Side.RIGHT ? centre > width - cell : centre < cell;
    }

    public static float scrollRange(int count, float width, float cell) {
        return Math.max(0, (count - 1) * cell - (width - cell));
    }

    public static float slotX(int slot, int count, float width, float cell, ToolbarEditPolicy.Side side, float scroll) {
        if (slot == pinnedSlot(count, side)) return side == ToolbarEditPolicy.Side.RIGHT ? width - cell : 0;
        if (side == ToolbarEditPolicy.Side.LEFT) return slot * cell - scroll;
        return Math.max(0, width - count * cell) + slot * cell - scroll;
    }
}
