package app.msime.android.home;

import app.msime.android.DimensionPolicy;

import app.msime.android.DrawablePolicy;
import app.msime.android.ThemeColorPolicy;
import app.msime.android.LayoutPolicy;

import android.app.Activity;
import android.content.Context;
import android.view.Gravity;
import android.view.View;
import android.view.ViewGroup;
import android.widget.FrameLayout;
import android.widget.TextView;
import app.msime.android.ContextPolicy;
import app.msime.android.UiLocaleText;
import app.msime.android.ViewPolicy;
import app.msime.android.KeyboardGeometry;
import androidx.core.view.ViewCompat;
import androidx.core.view.WindowInsetsCompat;

/**
 * 设计里的 toast：底部导航栏上方一枚深色胶囊（浅色模式 `#1C1C1E` 底白字，深色模式 `#F2F2F2` 底 `#111` 字，取 `colorSurfaceInverse` / `colorOnSurfaceInverse`），停 1.6 秒后淡出。
 *
 * <p>画在当前 Activity 的内容层里而不是用系统 Toast：系统 Toast 的样子由系统决定，从 Android 12 起还会给它加上应用图标。同一时间只有一枚，新的直接替换旧的。拿不到 Activity 时（例如从 Application 的 Context 调用）退回系统 Toast，消息不会丢。读屏通过 live region 读出内容。
 */
public final class MsToast {
    private static final Object TAG = new Object();

    private MsToast() {}

    public static void show(Context context, CharSequence text) {
        CharSequence shown = UiLocaleText.localize(context, text);
        Activity activity = ContextPolicy.activity(context);
        ViewGroup content = activity == null ? null : activity.findViewById(android.R.id.content);
        if (!(content instanceof FrameLayout frame)) {
            android.widget.Toast.makeText(context.getApplicationContext(), shown,
                android.widget.Toast.LENGTH_SHORT).show();
            return;
        }
        View previous = frame.findViewWithTag(TAG);
        if (previous != null) {
            previous.animate().cancel();
            frame.removeView(previous);
        }

        TextView toast = ViewPolicy.centeredLabel(activity, shown, Ui.TEXT_TOAST, 400,
            ThemeColorPolicy.color(activity, com.google.android.material.R.attr.colorOnSurfaceInverse));
        toast.setTag(TAG);
        ViewPolicy.setMaxLines(toast, 3);
        ViewPolicy.setBackground(toast, DrawablePolicy.pill(ThemeColorPolicy.color(activity, com.google.android.material.R.attr.colorSurfaceInverse)));
        ViewPolicy.setSymmetricPaddingDp(activity, toast, 20, 10);
        ViewPolicy.setElevation(toast, DimensionPolicy.pixels(activity, 6));
        ViewPolicy.setPoliteLiveRegion(toast);

        FrameLayout.LayoutParams params = LayoutPolicy.frameParamsPx(
            ViewGroup.LayoutParams.WRAP_CONTENT, ViewGroup.LayoutParams.WRAP_CONTENT,
            Gravity.BOTTOM | Gravity.CENTER_HORIZONTAL);
        int side = DimensionPolicy.pixels(activity, 32);
        params.leftMargin = side;
        params.rightMargin = side;
        params.bottomMargin = DimensionPolicy.pixels(activity, Ui.TOAST_BOTTOM) + navigationInset(frame);
        toast.setAlpha(0f);
        frame.addView(toast, params);
        toast.animate().alpha(1f).setDuration(Ui.FADE_MILLIS).start();
        // 停留时间按真实时间计，不能用动画的 startDelay：它和动画时长一样乘系统的动画缩放，关掉动画（无障碍「移除动画」、开发者选项）时缩成 0，提示只显示一帧。被新提示替换后它已不在内容层里，就不再处理。
        toast.postDelayed(() -> {
            if (toast.getParent() != frame) return;
            toast.animate().alpha(0f).setDuration(Ui.FADE_MILLIS)
                .withEndAction(() -> frame.removeView(toast)).start();
        }, Ui.FADE_MILLIS + Ui.TOAST_MILLIS);
    }

    /** 手势区或三键导航栏的高度：内容层在边到边模式下伸到它下面，toast 要留在它上方。 */
    private static int navigationInset(View view) {
        WindowInsetsCompat insets = ViewCompat.getRootWindowInsets(view);
        return insets == null ? 0 : insets.getInsets(WindowInsetsCompat.Type.navigationBars()).bottom;
    }
}
