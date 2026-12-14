package app.msime.android.test;

import android.os.SystemClock;
import android.view.MotionEvent;
import android.view.View;
import android.widget.Button;
import android.widget.LinearLayout;
import java.util.ArrayList;
import java.util.List;

/** 用真实候选条与按钮收事件，检查按下和取消仍送给同一按钮，原始坐标仍可供外层滚动使用。 */
final class CandidateTouchRowDeviceChecks {
    private CandidateTouchRowDeviceChecks() {}

    static void run(LinearLayout row, Button first, Button second) {
        if (row.getChildCount() != 0) throw new AssertionError("测试前候选条应为空");
        List<String> received = new ArrayList<>();
        try {
            for (Button button : new Button[] {first, second}) {
                String key = button == first ? "A" : "B";
                button.setClickable(true);
                button.setOnTouchListener((view, event) -> {
                    received.add(key + event.getActionMasked());
                    return true;
                });
                LinearLayout.LayoutParams params = new LinearLayout.LayoutParams(40, 24);
                params.rightMargin = 6;
                row.addView(button, params);
            }
            row.measure(View.MeasureSpec.makeMeasureSpec(92, View.MeasureSpec.EXACTLY),
                View.MeasureSpec.makeMeasureSpec(48, View.MeasureSpec.EXACTLY));
            row.layout(0, 0, 92, 48);
            gesture(row, 20, 1, MotionEvent.ACTION_UP);
            gesture(row, 41, 47, MotionEvent.ACTION_CANCEL);
            gesture(row, 45, 25, MotionEvent.ACTION_UP);
            gesture(row, 90, 25, MotionEvent.ACTION_UP);
            second.setEnabled(false);
            gesture(row, 45, 25, MotionEvent.ACTION_UP);
            if (!received.equals(List.of("A0", "A1", "A0", "A3", "B0", "B1")))
                throw new AssertionError("候选间隙或取消分派错误：" + received);
        } finally {
            row.removeAllViews();
        }
    }

    private static void gesture(LinearLayout row, int x, int y, int end) {
        long start = SystemClock.uptimeMillis();
        for (int action : new int[] {MotionEvent.ACTION_DOWN, end}) {
            MotionEvent event = MotionEvent.obtain(start, SystemClock.uptimeMillis(), action, x, y, 0);
            try {
                row.dispatchTouchEvent(event);
                if (event.getX() != x || event.getY() != y) throw new AssertionError("外层事件坐标被改写");
            } finally {
                event.recycle();
            }
        }
    }
}
