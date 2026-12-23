package app.msime.android;

public final class ToolbarStripGesture {
    public enum Phase { IDLE, PRESSED, SCROLLING, DRAGGING, ABANDONED }

    public enum Release { NONE, REMOVE, DROP }

    private ToolbarEditPolicy.Layout shown;
    private ToolbarOrderPolicy.Item item;
    private Phase phase = Phase.IDLE;
    private boolean downOnBadge;
    private boolean scrolls;
    private boolean overflows;
    private boolean moved;
    private float downX;
    private float downY;

    public ToolbarEditPolicy.Layout layout() {
        return shown == null ? ToolbarEditPolicy.factory() : shown;
    }

    public boolean show(ToolbarEditPolicy.Layout next) {
        if (next.equals(shown)) return false;
        shown = next;
        cancel();
        return true;
    }

    public void down(ToolbarOrderPolicy.Item item, float x, float y, boolean onBadge, boolean scrolls, boolean overflows) {
        this.item = item;
        this.downOnBadge = onBadge;
        this.scrolls = scrolls;
        this.overflows = overflows;
        downX = x;
        downY = y;
        moved = false;
        phase = Phase.PRESSED;
    }

    public boolean hold() {
        if (phase != Phase.PRESSED || item == null) return false;
        phase = Phase.DRAGGING;
        return true;
    }

    public Phase move(float x, float y, float slop) {
        boolean along = Math.abs(x - downX) >= Math.abs(y - downY);
        travel(x, y, slop);
        if (phase != Phase.PRESSED || !moved) return phase;
        if (!along) phase = Phase.ABANDONED;
        else if (item != null && !scrolls) phase = Phase.DRAGGING;
        else phase = overflows ? Phase.SCROLLING : Phase.ABANDONED;
        return phase;
    }

    public Release up(float x, float y, float slop, boolean onBadge) {
        travel(x, y, slop);
        Release release = Release.NONE;
        if (phase == Phase.PRESSED || phase == Phase.DRAGGING) {
            if (!moved && downOnBadge && onBadge) release = Release.REMOVE;
            else if (phase == Phase.DRAGGING) release = Release.DROP;
        }
        cancel();
        return release;
    }

    private void travel(float x, float y, float slop) {
        moved |= Math.abs(x - downX) > slop || Math.abs(y - downY) > slop;
    }

    public void cancel() {
        phase = Phase.IDLE;
        item = null;
    }

    public boolean claims() {
        return phase == Phase.DRAGGING || phase == Phase.SCROLLING;
    }

    public Phase phase() { return phase; }

    public ToolbarOrderPolicy.Item pressed() { return item; }

    public ToolbarOrderPolicy.Item dragged() { return phase == Phase.DRAGGING ? item : null; }
}
