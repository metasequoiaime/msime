package app.msime.android.test;

import android.content.SharedPreferences;
import android.content.res.Configuration;
import android.graphics.Rect;
import android.os.Bundle;
import android.os.ParcelFileDescriptor;
import android.os.SystemClock;
import android.view.accessibility.AccessibilityNodeInfo;
import java.io.File;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.util.ArrayList;
import java.util.List;
import java.util.function.Predicate;
import java.util.regex.Pattern;
import org.json.JSONArray;
import org.json.JSONObject;

/** 在固定的屏幕坐标实际点按，检查完整中英日轮换的横纵命中范围。 */
final class LanguageCycleGeometryDeviceChecks {
    private static final String PLAIN = "msime-test-plain";
    private static final Profile[] PROFILES = {
        new Profile("portrait", "1080x2400", 420, 0, "off", false, false),
        new Profile("landscape", "1080x2400", 420, 1, "off", false, false),
        new Profile("left", "1080x2400", 420, 0, "left", false, false),
        new Profile("right", "1080x2400", 420, 0, "right", false, false),
        new Profile("split-portrait", "1600x2000", 240, 0, "off", true, false),
        new Profile("split-landscape", "1200x1800", 240, 1, "off", true, false),
        new Profile("phone-split-landscape", "1080x2400", 420, 1, "off", false, true)
    };
    private static final Step[] STEPS = {
        new Step("中", "切换到英文输入", "q"),
        new Step("英", "切换到日语 9 键", "あ"),
        new Step("あ", "切换到全拼 9 键", "ABC")
    };

    private record Profile(String name, String size, int density, int rotation, String hand,
            boolean split, boolean phoneSplit) {}
    private record Step(String face, String action, String landedKey) {}

    private final DeviceSmoke test;

    LanguageCycleGeometryDeviceChecks(DeviceSmoke test) { this.test = test; }

    void run(String mode, boolean screenshots, String side, String layer) throws Exception {
        boolean handwriting = "handwriting".equals(layer);
        boolean borrowed = "borrowed-number".equals(layer);
        boolean numeric = borrowed || "number".equals(layer);
        boolean[] swaps = switch (side == null ? "both" : side) {
            case "left" -> new boolean[] {true};
            case "right" -> new boolean[] {false};
            case "both" -> new boolean[] {false, true};
            default -> throw new IllegalArgumentException("未知的语言键侧 " + side);
        };
        List<Profile> selected = new ArrayList<>();
        for (Profile profile : PROFILES) {
            if (mode.equals("all") || (mode.equals("split") && (profile.split || profile.phoneSplit))
                    || profile.name.equals(mode))
                selected.add(profile);
        }
        if (selected.isEmpty()) throw new IllegalArgumentException("未知的键盘验证模式 " + mode);

        File root = test.getTargetContext().getFilesDir().getCanonicalFile();
        JSONObject options = json(new File(root, "runtime-options.json"));
        File preferences = test.sharedPreferencesFile();
        File local = new File(root, "bootstrap/state/android-settings.json");
        File resources = new File(options.getString("resources")).getCanonicalFile();
        if (!resources.toPath().startsWith(root.toPath())) throw new AssertionError("资源路径越出测试沙箱");
        byte[] beforePreferences = contents(preferences), beforeLocal = contents(local);
        SharedPreferences modes = test.getTargetContext().getSharedPreferences("android-input-modes", 0);
        var beforeModes = modes.getAll();
        long revision = beforePreferences == null ? 0 : json(preferences).getLong("revision");
        String size = override("size", "[0-9]+x[0-9]+"), density = override("density", "[0-9]+");
        String auto = shell("settings get system accelerometer_rotation").trim();
        String rotation = shell("settings get system user_rotation").trim();
        List<File> additions = new ArrayList<>();
        try {
            for (String name : new String[] {"msime-japanese.dat", "msime-mozc_dictionary_oss_README.txt",
                    "msime-mozc_LICENSE.txt"}) {
                File file = new File(resources, name);
                if (file.exists()) continue;
                additions.add(file);
                try (var input = test.getTargetContext().getAssets().open("dictionary/" + name)) {
                    Files.copy(input, file.toPath());
                }
            }
            // 启动可旋转的合成编辑器，避免桌面保持竖屏时等待配置超时。
            test.shellDiscard("am start -W -f 0x10008000 -n app.msime.android.test/.EditorActivity");
            test.shellDiscard("settings put system accelerometer_rotation 0");
            for (Profile profile : selected) {
                test.shellDiscard("wm size " + profile.size);
                test.shellDiscard("wm density " + profile.density);
                test.shellDiscard("settings put system user_rotation " + profile.rotation);
                awaitOrientation(profile.rotation);
                for (boolean swapped : swaps) {
                    JSONObject settings = new JSONObject()
                        .put("platform.android.swap_language_number_keys", swapped)
                        .put("platform.android.language_key_cycle", true)
                        .put("platform.android.floating_keyboard", false)
                        .put("platform.android.one_handed", profile.hand)
                        .put("platform.android.split_keyboard", profile.split)
                        .put("platform.android.split_keyboard_phone_landscape", profile.phoneSplit);
                    test.publish(local, bytes(new JSONObject().put("version", 1).put("settings", settings)));
                    String chinese = handwriting ? "handwriting" : borrowed ? "quanpin" : "nine_key";
                    JSONObject values = new JSONObject(options.getJSONObject("preferences").toString())
                        .put("scheme", "quanpin").put("last_chinese_scheme", "quanpin")
                        .put("touch_keyboard_layout", borrowed ? "twenty_six_key" : chinese)
                        .put("default_ime_mode", "chinese")
                        .put("ime_mode_scope", "global").put("touch_keyboard_split_portrait", true)
                        .put("touch_language_key_side", "right")
                        .put("touch_nine_key_style", "tall_return").put("touch_twenty_six_symbol_first", true)
                        .put("cloud_candidates", false).put("learning", false)
                        .put("touch_keyboard_schemes", new JSONObject()
                            .put("enabled", new JSONArray().put(chinese).put("japanese_nine_key"))
                            .put("selected", chinese));
                    test.publish(preferences, bytes(new JSONObject().put("format_version", 1)
                        .put("revision", ++revision).put("preferences", values)));
                    modes.edit().clear().commit();
                    test.restartIme();
                    test.shellDiscard("am start -W -f 0x10008000 -n app.msime.android.test/.EditorActivity");
                    test.tap(test.field(PLAIN));
                    if (handwriting) test.await(test.key("重写"));
                    if (numeric) {
                        test.tap(test.key("123"));
                        test.await(test.described("返回原键盘"));
                    }
                    measure(profile, swapped, screenshots, layer);
                }
            }
        } finally {
            test.shellDiscard("am start -W -n app.msime.android/app.msime.android.home.HomeActivity");
            restore(preferences, beforePreferences);
            restore(local, beforeLocal);
            SharedPreferences.Editor editor = modes.edit().clear();
            for (var entry : beforeModes.entrySet())
                if (entry.getValue() instanceof String value) editor.putString(entry.getKey(), value);
            editor.commit();
            for (File file : additions) Files.deleteIfExists(file.toPath());
            test.shellDiscard("wm size " + size);
            test.shellDiscard("wm density " + density);
            restoreSetting("user_rotation", rotation);
            restoreSetting("accelerometer_rotation", auto);
            test.restartIme();
        }
    }

    private void measure(Profile profile, boolean swapped, boolean screenshots, String layer) throws Exception {
        String name = (layer == null ? "" : layer + "-") + profile.name
            + (swapped ? "-leftkey" : "-rightkey");
        Rect anchor = null;
        List<Rect> keys = new ArrayList<>();
        Step[] steps = "handwriting".equals(layer) ? new Step[] {STEPS[0], STEPS[1],
            new Step("あ", "切换到手写", "重写")}
            : "borrowed-number".equals(layer) ? new Step[] {STEPS[0], STEPS[1],
                new Step("あ", "切换到全拼 26 键", "q")} : STEPS;
        for (Step step : steps) {
            test.stage = name + " " + step.face + " → " + step.action;
            boolean firstNumber = layer != null && layer.endsWith("number") && step == steps[0];
            if (profile.split && !step.face.equals("英") && !firstNumber && !"handwriting".equals(layer))
                test.await(node -> DeviceSmoke.equalsText("侧边数字键盘", node.getContentDescription()));
            if (profile.phoneSplit && step.face.equals("英")) verifyPhoneSplit(name);
            Rect current = new Rect();
            test.awaitStableBounds(language(step)).getBoundsInScreen(current);
            keys.add(current);
            Rect numbers = new Rect();
            Predicate<AccessibilityNodeInfo> numberKey = firstNumber
                ? test.described("返回原键盘") : test.key("123");
            test.await(numberKey).getBoundsInScreen(numbers);
            if (swapped ? current.centerX() >= numbers.centerX() : current.centerX() <= numbers.centerX())
                throw new AssertionError("语言键和数字键顺序错误 " + current + " / " + numbers);
            if (screenshots)
                test.shellDiscard("screencap -p /data/local/tmp/msime-11851-" + name + "-" + keys.size() + ".png");
            if (anchor == null) anchor = new Rect(current);
            if (!current.contains(anchor.centerX(), anchor.centerY()))
                throw new AssertionError("初始语言键中心超出当前轮换键 " + anchor + " → " + current);
            test.shellDiscard("input tap " + anchor.centerX() + " " + anchor.centerY());
            test.await(test.key(step.landedKey));
        }
        test.awaitStableBounds(language(steps[0]));
        Bundle status = new Bundle();
        status.putString("cycle", name + " " + keys);
        test.sendStatus(2, status);
        for (Rect current : keys) for (Rect original : keys) {
            if (!current.contains(original.centerX(), original.centerY()))
                throw new AssertionError("任意一站起按时要命中每一站 " + keys);
        }
    }

    private void verifyPhoneSplit(String name) throws Exception {
        Rect left = new Rect(), right = new Rect();
        test.awaitStableBounds(test.key("t")).getBoundsInScreen(left);
        test.awaitStableBounds(test.key("y")).getBoundsInScreen(right);
        int gap = right.left - left.right;
        if (gap <= left.width())
            throw new AssertionError("英文键盘没有形成手机横屏分离中缝 " + left + " / " + right);
        int mid = (left.right + right.left) / 2;
        Rect leftSpace = spaceBounds(mid, true);
        Rect rightSpace = spaceBounds(mid, false);
        int minimum = Math.round(36f * test.getTargetContext().getResources().getDisplayMetrics().density);
        if (leftSpace.width() < minimum || rightSpace.width() < minimum)
            throw new AssertionError("分离空格窄于 36 dp " + leftSpace + " / " + rightSpace);
        if (Math.abs(rightSpace.left - leftSpace.right - gap) > 4)
            throw new AssertionError("底行未保留字母行的中缝宽度 " + leftSpace + " / " + rightSpace);
        Bundle status = new Bundle();
        status.putString("phoneSplit", name + " 中缝 " + gap + " px，左右空格 "
            + leftSpace.width() + " / " + rightSpace.width() + " px");
        test.sendStatus(2, status);
    }

    private Rect spaceBounds(int mid, boolean left) {
        Rect result = new Rect();
        Rect bounds = new Rect();
        test.awaitStableBounds(test.key("空格").and(node -> {
            node.getBoundsInScreen(bounds);
            return (bounds.centerX() < mid) == left;
        })).getBoundsInScreen(result);
        return result;
    }

    private static Predicate<AccessibilityNodeInfo> language(Step step) {
        return node -> DeviceSmoke.equalsText("app.msime.android", node.getPackageName())
            && node.isClickable() && DeviceSmoke.equalsText(step.face, node.getText())
            && node.getContentDescription() != null && node.getContentDescription().toString().contains(step.action);
    }

    private void awaitOrientation(int wanted) {
        boolean landscape = wanted == 1;
        long deadline = SystemClock.uptimeMillis() + 15000;
        while ((test.getTargetContext().getResources().getConfiguration().orientation
                == Configuration.ORIENTATION_LANDSCAPE) != landscape) {
            if (SystemClock.uptimeMillis() > deadline) throw new AssertionError("窗口未完成旋转");
            SystemClock.sleep(100);
        }
    }

    private String override(String field, String pattern) throws Exception {
        var match = Pattern.compile("Override " + field + ": (" + pattern + ")").matcher(shell("wm " + field));
        return match.find() ? match.group(1) : "reset";
    }

    private void restoreSetting(String name, String value) throws Exception {
        test.shellDiscard(value.matches("[0-9]+") ? "settings put system " + name + " " + value
            : "settings delete system " + name);
    }

    private String shell(String command) throws Exception {
        try (var input = new ParcelFileDescriptor.AutoCloseInputStream(test.automation.executeShellCommand(command))) {
            return new String(input.readAllBytes(), StandardCharsets.UTF_8);
        }
    }

    private void restore(File path, byte[] snapshot) throws Exception {
        if (snapshot == null) Files.deleteIfExists(path.toPath()); else test.publish(path, snapshot);
    }

    private static JSONObject json(File path) throws Exception {
        return new JSONObject(new String(Files.readAllBytes(path.toPath()), StandardCharsets.UTF_8));
    }

    private static byte[] contents(File path) throws Exception {
        return path.isFile() ? Files.readAllBytes(path.toPath()) : null;
    }

    private static byte[] bytes(JSONObject value) { return value.toString().getBytes(StandardCharsets.UTF_8); }
}
