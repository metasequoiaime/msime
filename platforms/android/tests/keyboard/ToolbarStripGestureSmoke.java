package app.msime.android;

import app.msime.android.ToolbarOrderPolicy.Item;
import app.msime.android.ToolbarStripGesture.Phase;
import app.msime.android.ToolbarStripGesture.Release;

public final class ToolbarStripGestureSmoke {
    private static final float SLOP = 8;

    public static void main(String[] args) {
        removal();
        pageScroll();
        dragging();
        redraw();
        badge();
        System.out.println("ToolbarStripGestureSmoke ok");
    }

    private static void removal() {
        ToolbarStripGesture tap = press(false, false, true);
        check(tap.move(105, 24, SLOP) == Phase.PRESSED, "jitter inside the touch slop is still a tap");
        check(tap.up(105, 24, SLOP, true) == Release.REMOVE, "down and up on the minus removes");
        check(press(false, false, true).up(100, 20, SLOP, false) == Release.NONE, "lifting off the minus removes nothing");
        check(press(false, false, false).up(100, 20, SLOP, true) == Release.NONE, "pressing beside the minus removes nothing");
        ToolbarStripGesture held = press(false, false, true);
        check(held.hold() && held.up(100, 20, SLOP, true) == Release.REMOVE, "a slow tap on the minus still removes");
        ToolbarStripGesture back = press(false, false, true);
        back.move(100, 60, SLOP);
        check(back.up(100, 20, SLOP, true) == Release.NONE, "having moved, returning to the minus removes nothing");
    }

    private static void pageScroll() {
        for (boolean scrolls : new boolean[] {false, true}) {
            ToolbarStripGesture up = press(scrolls, scrolls, true);
            check(up.move(102, -40, SLOP) == Phase.ABANDONED && !up.claims(), "a vertical swipe is left to the page");
            check(!up.hold() && up.up(102, -40, SLOP, true) == Release.NONE, "and ends without any change");
        }
        check(press(false, false, true).up(100, 40, SLOP, true) == Release.NONE, "vertical travel counts even without a move event");
        check(!press(false, false, true).claims(), "a resting finger does not block the page yet");
    }

    private static void dragging() {
        ToolbarStripGesture flat = press(false, false, false);
        check(flat.move(130, 22, SLOP) == Phase.DRAGGING && flat.claims(), "everything fits: sideways movement drags");
        check(flat.move(130, 90, SLOP) == Phase.DRAGGING && flat.up(130, 90, SLOP, false) == Release.DROP,
            "once dragging, vertical movement keeps the drag");

        check(press(false, false, false).up(160, 20, SLOP, false) == Release.NONE,
            "a release never starts a drag that was never shown");
        ToolbarStripGesture swipe = press(true, true, true);
        check(swipe.move(60, 20, SLOP) == Phase.SCROLLING && swipe.claims(), "overflow: a swipe scrolls");
        check(!swipe.hold() && swipe.up(60, 20, SLOP, true) == Release.NONE, "and never removes");

        ToolbarStripGesture held = press(true, true, false);
        check(held.hold() && held.claims() && held.dragged() == Item.EMOJI, "overflow: holding lifts the icon and blocks the page");
        check(held.move(100, 80, SLOP) == Phase.DRAGGING && held.up(100, 80, SLOP, false) == Release.DROP, "then drags anywhere");

        check(press(false, true, false).move(60, 20, SLOP) == Phase.DRAGGING, "the pinned cell drags at once");
        ToolbarStripGesture empty = new ToolbarStripGesture();
        empty.down(null, 100, 20, false, false, true);
        check(!empty.hold() && empty.move(60, 20, SLOP) == Phase.SCROLLING, "empty space scrolls but has nothing to lift");
        ToolbarStripGesture cancelled = press(false, false, true);
        cancelled.cancel();
        check(cancelled.up(100, 20, SLOP, true) == Release.NONE && cancelled.dragged() == null, "cancel forgets the press");
    }

    private static void redraw() {
        ToolbarEditPolicy.Layout factory = ToolbarEditPolicy.factory();
        ToolbarStripGesture gesture = new ToolbarStripGesture();
        check(gesture.show(factory), "first draw");
        gesture.down(Item.EMOJI, 100, 20, true, false, false);
        check(!gesture.show(ToolbarEditPolicy.factory()), "redrawing the same row rebuilds nothing");
        check(gesture.up(100, 20, SLOP, true) == Release.REMOVE, "a redraw during a tap on the minus keeps it");
        gesture.down(Item.EMOJI, 100, 20, false, false, false);
        gesture.move(140, 20, SLOP);
        gesture.show(factory);
        check(gesture.dragged() == Item.EMOJI, "a redraw during a drag keeps it");
        check(gesture.show(ToolbarEditPolicy.remove(factory, Item.SKIN)) && gesture.dragged() == null,
            "a different row ends the gesture");
        check(!gesture.layout().shows(Item.SKIN), "the new row is the one shown");
    }

    private static void badge() {
        check(ToolbarStripPolicy.onBadge(40, 8, 48, 16, 4), "on the drawn minus");
        check(ToolbarStripPolicy.onBadge(29, 19, 48, 16, 4), "with a small margin");
        check(!ToolbarStripPolicy.onBadge(26, 8, 48, 16, 4), "the middle of the icon is not the minus");
        check(!ToolbarStripPolicy.onBadge(40, 24, 48, 16, 4), "nor is the area below it");
        check(!ToolbarStripPolicy.onBadge(50, 8, 48, 16, 4) && !ToolbarStripPolicy.onBadge(40, -30, 48, 16, 4),
            "nor anything outside the cell");
    }

    private static ToolbarStripGesture press(boolean scrolls, boolean overflow, boolean onBadge) {
        ToolbarStripGesture gesture = new ToolbarStripGesture();
        gesture.down(Item.EMOJI, 100, 20, onBadge, scrolls, overflow);
        return gesture;
    }

    private static void check(boolean condition, String message) {
        if (!condition) throw new AssertionError(message);
    }
}
