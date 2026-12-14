import app.msime.android.CandidateHitArea;

/** 用合成像素边界验证滚动前后都能命中相同的按钮，宽间距中央保留空白。 */
public final class CandidateHitAreaSmoke {
    public static void main(String[] args) {
        for (int start : new int[] {0, 600}) {
            int leftEnd = start + 30;
            int rightStart = leftEnd + 6;
            for (int i = 0; i < 6; i++) {
                float x = leftEnd + i + 0.5f;
                float mapped = x + CandidateHitArea.gapOffset(x, leftEnd, rightStart, 9);
                check(mapped == (i < 3 ? leftEnd - 1 : rightStart), "水平间隙按中线平分");
            }
            check(CandidateHitArea.gapOffset(leftEnd - 1, leftEnd, rightStart, 9) == 0, "原按钮内不平移");
            check(CandidateHitArea.gapOffset(rightStart, leftEnd, rightStart, 9) == 0, "右键起点不平移");
        }
        check(CandidateHitArea.gapOffset(45, 30, 60, 9) == 0, "大间隔的中心不代点");
        check(CandidateHitArea.gapOffset(30, 30, 30, 9) == 0, "没有间隙时不平移");
        for (int y = 0; y < 48; y++) {
            float mapped = y + CandidateHitArea.verticalOffset(y, 11, 37);
            check(mapped >= 11 && mapped < 37, "整行高度都能触发");
            if (y >= 11 && y < 37) check(mapped == y, "文字上的点按不变");
        }
    }

    private static void check(boolean condition, String message) {
        if (!condition) throw new AssertionError(message);
    }
}
