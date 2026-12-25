package app.msime.android;

import app.msime.android.ToolbarEditPolicy.Side;
import app.msime.android.ToolbarStripPolicy.Motion;

public final class ToolbarStripPolicySmoke {
    public static void main(String[] args) {
        check(at(2, 3, 300, Side.RIGHT, 0) == 260, "right: pin at the right edge");
        check(at(0, 3, 300, Side.RIGHT, 0) == 180 && at(1, 3, 300, Side.RIGHT, 0) == 220, "right: others cluster against the pin");
        check(at(0, 3, 300, Side.LEFT, 0) == 0, "left: pin at the left edge");
        check(at(1, 3, 300, Side.LEFT, 0) == 40 && at(2, 3, 300, Side.LEFT, 0) == 80, "left: others follow the pin");
        check(ToolbarStripPolicy.scrollRange(3, 300, 40) == 0, "fits, no scrolling");
        check(ToolbarStripPolicy.scrollRange(10, 300, 40) == 100, "nine others in 260 overflow by 100");
        check(at(0, 10, 300, Side.RIGHT, 0) == 0 && at(9, 10, 300, Side.RIGHT, 100) == 260, "overflow starts at the first; pin does not scroll");
        check(at(8, 10, 300, Side.RIGHT, 100) == 220, "scrolled to the end the last one touches the pin");
        check(at(1, 10, 300, Side.LEFT, 100) == -60, "left overflow scrolls the others only");
        motion();
        covered();
        System.out.println("ToolbarStripPolicySmoke ok");
    }

    private static void covered() {
        check(!hidden(8, 9, 3, 0), "dragging the pin inward: the button moving into the pinned slot stays visible");
        check(hidden(9, 2, 9, 60), "dragging onto the edge: the old pin scrolled under the new one is hidden");
        check(!hidden(9, 2, 9, 100), "and shows once there is room beside it");
        check(!hidden(9, -1, -1, 0), "at rest the pin always shows");
        check(hidden(8, -1, -1, 0) && !hidden(0, -1, -1, 0), "at rest overflow hides only what is past the pin");
        check(hiddenOnLeft(1) && !hiddenOnLeft(0), "on the left the button scrolled under the pin is hidden, the pin is not");
    }

    private static boolean hiddenOnLeft(int index) {
        return ToolbarStripPolicy.hiddenByPin(index, -1, -1, 10, 300, 40, Side.LEFT, 60);
    }

    private static boolean hidden(int index, int from, int target, float scroll) {
        return ToolbarStripPolicy.hiddenByPin(index, from, target, 10, 300, 40, Side.RIGHT, scroll);
    }

    private static void motion() {
        float none = Float.NaN;
        check(ToolbarStripPolicy.motion(true, none, 40, 88, true) == Motion.SLIDE, "a neighbour giving way slides");
        check(ToolbarStripPolicy.motion(true, 88, 60, 88, true) == Motion.KEEP, "redraws keep a slide heading there");
        check(ToolbarStripPolicy.motion(true, 88, 60, 88, false) == Motion.KEEP, "layout passes do not cut it short");
        check(ToolbarStripPolicy.motion(true, 88, 60, 40, true) == Motion.SLIDE, "a changed target turns it around");
        check(ToolbarStripPolicy.motion(true, 88, 60, 40, false) == Motion.SNAP, "scrolling and rotation move at once");
        check(ToolbarStripPolicy.motion(false, none, 0, 88, true) == Motion.SNAP, "a cell drawn first does not fly in");
        check(ToolbarStripPolicy.motion(true, none, 88, 88, true) == Motion.SNAP, "already there");
    }

    private static float at(int slot, int count, float width, Side side, float scroll) {
        return ToolbarStripPolicy.slotX(slot, count, width, 40, side, scroll);
    }

    private static void check(boolean condition, String message) {
        if (!condition) throw new AssertionError(message);
    }
}
