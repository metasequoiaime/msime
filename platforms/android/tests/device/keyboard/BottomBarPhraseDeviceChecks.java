package app.msime.android.test;

import android.graphics.Rect;
import android.view.accessibility.AccessibilityNodeInfo;
import java.io.File;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.util.function.Predicate;
import org.json.JSONObject;

/** 真实点按底栏两端。只在专用模拟器的合成编辑器中运行。 */
final class BottomBarPhraseDeviceChecks {
    private final DeviceSmoke t;

    BottomBarPhraseDeviceChecks(DeviceSmoke test) { t = test; }

    void run() throws Exception {
        File local = new File(t.getTargetContext().getFilesDir(), "bootstrap/state/android-settings.json");
        byte[] saved = local.exists() ? Files.readAllBytes(local.toPath()) : null;
        try {
            t.stage = "保留默认底栏";
            show(local, false);
            t.shellDiscard("screencap -p /data/local/tmp/msime-12040-before.png");
            t.stage = "常用语和剪贴板分别位于底栏两端";
            show(local, true);
            Rect bar = bounds(t.described("键盘底栏"));
            Rect left = bounds(t.described("底栏常用语"));
            Rect right = bounds(t.described("剪贴板").and(node -> bar.contains(rect(node))));
            Rect track = bounds(t.described("左右滑动移动光标"));
            if (!bar.contains(left) || left.right > track.left || track.right > right.left
                    || !track.contains(bar.centerX(), bar.centerY()))
                throw new AssertionError("按钮与滑动区位置不符：" + left + " / " + track + " / " + right);
            t.shellDiscard("screencap -p /data/local/tmp/msime-12040-after.png");
            t.stage = "左端打开常用语";
            tap(left);
            t.await(t.described("常用语面板"));
            t.stage = "右端切换到剪贴板";
            tap(right);
            t.await(t.described("剪贴板历史"));
            t.stage = "再次点按右端恢复键区";
            tap(right);
            t.await(t.described("键盘功能行"));
        } finally {
            t.shellDiscard("am start -W -n app.msime.android/app.msime.android.home.HomeActivity");
            if (saved == null) Files.deleteIfExists(local.toPath()); else t.publish(local, saved);
            t.restartIme();
        }
    }

    private void show(File local, boolean enabled) throws Exception {
        JSONObject settings = new JSONObject().put("platform.android.bottom_bar", true)
            .put("platform.android.bottom_bar_phrase", enabled);
        t.publish(local, new JSONObject().put("version", 1).put("settings", settings)
            .toString().getBytes(StandardCharsets.UTF_8));
        t.restartIme();
        t.shellDiscard("am start -W -f 0x10008000 -n app.msime.android.test/.EditorActivity");
        t.tap(t.field("msime-test-plain"));
        t.awaitStableBounds(t.described("键盘功能行"));
    }

    private void tap(Rect target) throws Exception {
        t.shellDiscard("input tap " + target.centerX() + " " + target.centerY());
        t.automation.waitForIdle(400, 4000);
        t.dropStaleNodes();
    }

    private Rect bounds(Predicate<AccessibilityNodeInfo> match) {
        return rect(t.awaitStableBounds(match));
    }

    private static Rect rect(AccessibilityNodeInfo node) {
        Rect result = new Rect();
        node.getBoundsInScreen(result);
        return result;
    }
}
