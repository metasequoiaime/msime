package app.msime.android.test;

import android.accessibilityservice.AccessibilityServiceInfo;
import android.os.Bundle;
import android.view.accessibility.AccessibilityNodeInfo;
import java.io.File;
import java.nio.file.Files;
import java.util.function.Predicate;
import org.json.JSONArray;
import org.json.JSONObject;

/** 真实应用和输入法进程按测试启动前设定的应用语言展示界面。 */
final class UiLocaleDisplayDeviceChecks {
    private final SettingsDeviceSmoke test;

    UiLocaleDisplayDeviceChecks(SettingsDeviceSmoke test) {
        this.test = test;
    }

    void run(String variant) throws Exception {
        boolean simplified = "hans".equals(variant);
        boolean taiwan = "tw".equals(variant);
        if (!simplified && !taiwan && !"hk".equals(variant)) throw new AssertionError("未知地区");

        test.stage = "设置首页地区用语 " + variant;
        AccessibilityServiceInfo info = test.automation.getServiceInfo();
        info.flags |= AccessibilityServiceInfo.FLAG_REPORT_VIEW_IDS;
        test.automation.setServiceInfo(info);
        test.shellDiscard("am start -W -f 0x10008000 -n app.msime.android/app.msime.android.home.HomeActivity");
        AccessibilityNodeInfo ready = test.await(id("onboarding_skip").or(id("tab_settings"))
            .or(test.key("知道了")));
        if (test.key("知道了").test(ready)) {
            test.tap(test.key("知道了"));
            ready = test.await(id("onboarding_skip").or(id("tab_settings")));
        }
        if (id("onboarding_skip").test(ready)) test.tap(id("onboarding_skip"));
        test.tap(id("tab_settings"));
        test.await(id("keyboard_system_settings").and(node -> DeviceSmoke.equalsText(
            simplified ? "系统输入法设置 ›" : taiwan ? "系統輸入法設定 ›" : "系統輸入法設置 ›",
            node.getText())));

        test.stage = "设置搜索保留原始行标识 " + variant;
        AccessibilityNodeInfo search = test.await(node -> DeviceSmoke.equalsText("android.widget.EditText",
            node.getClassName()) && descendantOf(node, id("keyboard_search")));
        String row = simplified ? "显示页码" : "顯示頁碼";
        Bundle query = new Bundle();
        query.putCharSequence(AccessibilityNodeInfo.ACTION_ARGUMENT_SET_TEXT_CHARSEQUENCE, row);
        if (!search.performAction(AccessibilityNodeInfo.ACTION_SET_TEXT, query))
            throw new AssertionError("设置搜索没有接收查询");
        test.tap(node -> node.isClickable() && descendantOf(node, id("keyboard_search_results"))
            && test.findAny(node, id("row_title").and(text -> DeviceSmoke.equalsText(
                simplified ? "键盘" : "鍵盤", text.getText()))) != null);
        test.await(id("ms_detail_bar_title").or(id("ms_detail_title"))
            .and(node -> DeviceSmoke.equalsText(simplified ? "键盘" : "鍵盤", node.getText())));
        test.await(test.key(row));

        File preferences = test.sharedPreferencesFile();
        byte[] original = preferences.isFile() ? Files.readAllBytes(preferences.toPath()) : null;
        try {
            test.stage = "输入法键面地区与简体候选独立 " + variant;
            test.putSharedPreference("scheme", "quanpin");
            test.putSharedPreference("touch_keyboard_layout", "twenty_six_key");
            test.putSharedPreference("touch_keyboard_schemes", new JSONObject()
                .put("enabled", new JSONArray().put("quanpin")).put("selected", "quanpin"));
            test.putSharedPreference("traditional_chinese_output", false);
            test.putSharedPreference("cloud_candidates", false);
            test.putSharedPreference("learning", false);
            test.restartIme();
            test.shellDiscard("am start -W -f 0x10008000 -n app.msime.android.test/.EditorActivity"
                + " --ez msime_test_multiline true");
            test.tap(test.field("msime-test-plain"));
            test.selectChineseKeyboard();
            AccessibilityNodeInfo enter = test.await(
                test.describedPrefix("换行").or(test.describedPrefix("換行")));
            if (!test.describedPrefix(simplified ? "换行" : "換行").test(enter))
                throw new AssertionError("换行键的读屏文案仍为 " + enter.getContentDescription());
            for (char letter : "jianti".toCharArray()) test.tap(test.key(String.valueOf(letter)));
            test.await(test.key("简体"));
        } finally {
            if (original == null) Files.deleteIfExists(preferences.toPath());
            else test.publish(preferences, original);
            test.restartIme();
        }
    }

    private static Predicate<AccessibilityNodeInfo> id(String id) {
        return node -> DeviceSmoke.equalsText("app.msime.android:id/" + id, node.getViewIdResourceName());
    }

    private static boolean descendantOf(AccessibilityNodeInfo node, Predicate<AccessibilityNodeInfo> match) {
        for (AccessibilityNodeInfo parent = node.getParent(); parent != null; parent = parent.getParent())
            if (match.test(parent)) return true;
        return false;
    }
}
