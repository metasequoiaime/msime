package app.msime.android;

/** 候选条只在两个相邻按钮的间隙内扩展，左右平分；两端和皮肤刻意留出的大片空白不代点。 */
public final class CandidateHitArea {
    private CandidateHitArea() { }

    /** 返回命中位置相对原按下点的水平偏移，0 表示保留原始分发。 */
    public static float gapOffset(float x, int leftEnd, int rightStart, int limit) {
        if (x < leftEnd || x >= rightStart) return 0;
        float left = x - leftEnd;
        float right = rightStart - x;
        if (Math.min(left, right) > limit) return 0;
        return left < right ? leftEnd - 1 - x : rightStart - x;
    }

    /** 按在文字上、下的空白时挪到最近的按钮边缘，按钮内不偏移。 */
    public static float verticalOffset(float y, int top, int bottom) {
        if (y < top) return top - y;
        if (y >= bottom) return bottom - 1 - y;
        return 0;
    }
}
