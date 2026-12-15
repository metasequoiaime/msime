package app.msime.android;

/** 候选条和展开网格将间隙里的触摸平移到相邻候选的边缘。 */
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

    /** 将一条轴上的触点挪到最近的格内像素，格内不偏移。 */
    public static float edgeOffset(float point, int start, int end) {
        if (point < start) return start - point;
        if (point >= end) return end - 1 - point;
        return 0;
    }
}
