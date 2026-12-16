package app.msime.android.test;

import android.graphics.Rect;
import android.view.accessibility.AccessibilityNodeInfo;
import android.view.accessibility.AccessibilityWindowInfo;
import java.io.File;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.util.function.Predicate;
import org.json.JSONArray;
import org.json.JSONObject;

/** Device acceptance for the Microsoft double-pinyin ing key and Engine routing. `-e shuangpin-touch true` 改跑 26 键双拼按下点的验收（{@link ShuangpinTouchDeviceChecks}），复用这个入口。 */
public final class MicrosoftShuangpinDeviceSmoke extends DeviceSmoke {
    private boolean shuangpinTouch;
    private boolean cantoneseGlide;

    @Override public void onCreate(android.os.Bundle arguments) {
        shuangpinTouch = arguments != null && "true".equals(arguments.getString("shuangpin-touch"));
        cantoneseGlide = arguments != null && "true".equals(arguments.getString("cantonese-glide"));
        super.onCreate(arguments);
    }

    @Override protected String successDescription() {
        if (cantoneseGlide) return "粤语双拼和微软双拼滑行：字母、分号韵母与取消触摸";
        if (shuangpinTouch) return "26 键双拼按下点：纠错、微软 Shift 韵母和搜狗独立分号";
        return "微软双拼空闲 Shift、中英文第二排、组字分号和韵母输入";
    }

    @Override protected void runChecks() throws Exception {
        if (cantoneseGlide) {
            CantoneseGlideDeviceChecks.run(this);
            return;
        }
        if (shuangpinTouch) {
            ShuangpinTouchDeviceChecks.run(this);
            return;
        }
        File root = getTargetContext().getFilesDir();
        JSONObject options = new JSONObject(new String(Files.readAllBytes(
            new File(root, "runtime-options.json").toPath()), StandardCharsets.UTF_8));
        File directory = new File(options.getString("preferences_directory")).getCanonicalFile();
        File preferences = new File(directory, "preferences.json");
        byte[] original = preferences.exists() ? Files.readAllBytes(preferences.toPath()) : null;
        long revision = original == null ? 0
            : new JSONObject(new String(original, StandardCharsets.UTF_8)).getLong("revision");
        JSONObject configured = new JSONObject(options.getJSONObject("preferences").toString())
            .put("scheme", "shuangpin")
            .put("shuangpin_profile", "microsoft")
            .put("touch_keyboard_layout", "twenty_six_key")
            .put("touch_keyboard_schemes", new JSONObject()
                .put("enabled", new JSONArray().put("microsoft"))
                .put("selected", "microsoft"));
        try {
            stage = "enable Microsoft double-pinyin preferences";
            publish(preferences, new JSONObject().put("format_version", 1)
                .put("revision", revision + 1).put("preferences", configured).toString()
                .getBytes(StandardCharsets.UTF_8));
            restartIme();
            openEditor();
            tap(field("msime-test-plain"));

            stage = "空闲时显示原来的 Shift";
            Rect shift = bounds(idleShift(this));
            assertNoIngKey();
            Rect chineseA = bounds(key("a"));
            Rect chineseL = bounds(key("l"));

            stage = "点空闲 Shift 切到英文大写，第二排与中文一致";
            tap(idleShift(this));
            await(key("英").and(AccessibilityNodeInfo::isClickable));
            await(node -> key("a").test(node) && equalsText("A", node.getText()));
            Rect englishA = bounds(key("a"));
            Rect englishL = bounds(key("l"));
            if (chineseA.left != englishA.left || chineseA.right != englishA.right
                    || chineseL.left != englishL.left || chineseL.right != englishL.right) {
                throw new AssertionError("中文和英文第二排两端的键位不一致");
            }
            tap(key("英"));
            await(idleShift(this));

            stage = "组字时在 Shift 的位置输入 ing 韵母";
            Rect firstKey = bounds(key("b"));
            ShuangpinTouchDeviceChecks.touch(this, firstKey.exactCenterX(), firstKey.exactCenterY());
            Rect ing = bounds(microsoftIngKey(this));
            if (!shift.equals(ing)) {
                throw new AssertionError("组字分号应占用空闲 Shift 的位置");
            }
            ShuangpinTouchDeviceChecks.touch(this, ing.exactCenterX(), ing.exactCenterY());
            await(field("msime-test-plain").and(node -> equalsText("b;", node.getText())));
            tap(key("⌫"));
            tap(key("⌫"));
            await(idleShift(this));
            assertNoIngKey();

            stage = "另外开启双拼提示后仍显示提示";
            putSharedPreference("touch_shuangpin_key_hints", true);
            restartIme();
            openEditor();
            tap(field("msime-test-plain"));
            await(node -> node.getContentDescription() != null
                && node.getContentDescription().toString().contains("；双拼提示"));
        } finally {
            shellDiscard("am start -W -n app.msime.android/app.msime.android.home.HomeActivity");
            if (original == null) Files.deleteIfExists(preferences.toPath());
            else publish(preferences, original);
        }
    }

    static Predicate<AccessibilityNodeInfo> idleShift(DeviceSmoke test) {
        return test.describedPrefix("切换到英文大写").and(AccessibilityNodeInfo::isClickable);
    }

    static Predicate<AccessibilityNodeInfo> microsoftIngKey(DeviceSmoke test) {
        return test.describedPrefix("分号，微软双拼 ing").and(AccessibilityNodeInfo::isClickable);
    }

    private Rect bounds(Predicate<AccessibilityNodeInfo> key) throws Exception {
        Rect bounds = new Rect();
        awaitStableBounds(key).getBoundsInScreen(bounds);
        return bounds;
    }

    private void assertNoIngKey() {
        dropStaleNodes();
        for (AccessibilityWindowInfo window : automation.getWindows()) {
            if (find(window.getRoot(), microsoftIngKey(this)) != null) {
                throw new AssertionError("空闲时不应显示独立的微软双拼分号");
            }
        }
    }

    private void openEditor() throws Exception {
        shellDiscard("am start -W -f 0x10008000 -n app.msime.android.test/app.msime.android.test.EditorActivity");
    }


}
