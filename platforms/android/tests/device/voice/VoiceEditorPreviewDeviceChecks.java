package app.msime.android.test;

import android.graphics.Bitmap;
import android.os.Bundle;
import android.os.SystemClock;
import android.view.accessibility.AccessibilityNodeInfo;
import java.io.File;
import java.io.FileOutputStream;
import java.nio.file.Files;
import java.util.function.Predicate;
import org.json.JSONArray;
import org.json.JSONObject;

/** 系统语音服务只传回测试文本，在另一个应用的真实输入框检查临时组字和最终正文。 */
final class VoiceEditorPreviewDeviceChecks {
    private static final String FIELD = "msime-test-plain";
    private static final String OTHER = "msime-test-number";
    private final DeviceSmoke test;

    VoiceEditorPreviewDeviceChecks(DeviceSmoke test) { this.test = test; }

    void run(String mode) throws Exception {
        File preferences = test.sharedPreferencesFile();
        byte[] original = preferences.isFile() ? Files.readAllBytes(preferences.toPath()) : null;
        try {
            test.putSharedPreference("scheme", "quanpin");
            test.putSharedPreference("touch_keyboard_layout", "twenty_six_key");
            test.putSharedPreference("touch_keyboard_schemes", new JSONObject()
                .put("enabled", new JSONArray().put("quanpin")).put("selected", "quanpin"));
            test.putSharedPreference("touch_voice_shortcut", true);
            JSONObject voice = new JSONObject(new String(Files.readAllBytes(preferences.toPath()),
                java.nio.charset.StandardCharsets.UTF_8))
                .getJSONObject("preferences").getJSONObject("voice_input");
            voice.put("asr_provider", "system").put("asr_model_path", "").put("polish_enabled", false);
            test.putSharedPreference("voice_input", voice);
            test.restartIme();
            test.shellDiscard("am start -W -f 0x10008000 -n app.msime.android.test/.EditorActivity"
                + " --ez msime_test_multiline true --ez msime_test_composition_spans true");
            test.tap(test.field(FIELD));

            test.stage = "合成语音临时稿显示和原始组字区";
            begin();
            if ("baseline".equals(mode)) {
                expect("前后", -1, -1);
                capture();
                test.tap(test.key("取消"));
                return;
            }
            expect("前合成初稿后", 1, 5);
            capture();

            test.stage = "后继识别替换原稿";
            broadcast("CORRECT_SPEECH");
            test.await(test.described("正在聆听：合成更正"));
            expect("前合成更正后", 1, 5);

            test.stage = "最终识别只上屏一次";
            test.tap(test.key("说完了"));
            expect("前合成语音后", -1, -1);
            test.await(test.described("语音输入"));
            expect("前合成语音后", -1, -1);

            test.stage = "取消识别清除临时稿";
            begin();
            expect("前合成初稿后", 1, 5);
            test.tap(test.key("取消"));
            expect("前后", -1, -1);

            test.stage = "识别失败清除临时稿";
            begin();
            expect("前合成初稿后", 1, 5);
            broadcast("FAIL_SPEECH");
            expect("前后", -1, -1);

            test.stage = "移动光标不改动已有文字";
            begin();
            expect("前合成初稿后", 1, 5);
            select(0);
            expect("前后", -1, -1);
            test.tap(test.key("取消"));
            expect("前后", -1, -1);

            test.stage = "切换输入框隔离迟到的识别结果";
            begin();
            expect("前合成初稿后", 1, 5);
            broadcast("FINISH_SPEECH");
            test.tap(test.field(OTHER));
            test.await(test.field(OTHER).and(node -> node.isFocused() && node.isShowingHintText()));
            SystemClock.sleep(1300);
            test.await(test.field(OTHER).and(node -> node.isFocused() && node.isShowingHintText()));
            // 原连接已被系统撤销时，宿主的 EditText 可以保留最后一次可见的草稿。
            test.await(test.field(FIELD).and(node -> composed(node, -1, -1)
                && (DeviceSmoke.equalsText("前后", node.getText())
                    || DeviceSmoke.equalsText("前合成初稿后", node.getText()))));
        } finally {
            test.shellDiscard("am start -W -n app.msime.android/app.msime.android.home.HomeActivity");
            if (original == null) Files.deleteIfExists(preferences.toPath()); else test.publish(preferences, original);
            test.restartIme();
        }
    }

    private void begin() {
        Bundle args = new Bundle();
        args.putCharSequence(AccessibilityNodeInfo.ACTION_ARGUMENT_SET_TEXT_CHARSEQUENCE, "前后");
        if (!test.await(test.field(FIELD)).performAction(AccessibilityNodeInfo.ACTION_SET_TEXT, args))
            throw new AssertionError("测试编辑器拒绝写入初始文字");
        expect("前后", -1, -1);
        select(1);
        if (!test.await(test.described("语音输入")).performAction(AccessibilityNodeInfo.ACTION_CLICK))
            throw new AssertionError("工具栏语音入口拒绝点击");
        test.await(test.described("正在聆听：合成初稿"));
    }

    private void select(int position) {
        Bundle args = new Bundle();
        args.putInt(AccessibilityNodeInfo.ACTION_ARGUMENT_SELECTION_START_INT, position);
        args.putInt(AccessibilityNodeInfo.ACTION_ARGUMENT_SELECTION_END_INT, position);
        if (!test.await(test.field(FIELD)).performAction(AccessibilityNodeInfo.ACTION_SET_SELECTION, args))
            throw new AssertionError("测试编辑器拒绝定位光标");
        test.await(test.field(FIELD).and(node -> node.getTextSelectionStart() == position));
        SystemClock.sleep(200);
    }

    private void expect(String text, int start, int end) {
        Predicate<AccessibilityNodeInfo> match = node -> DeviceSmoke.equalsText(text, node.getText())
            && composed(node, start, end);
        try {
            test.await(test.field(FIELD).and(match));
        } catch (AssertionError failure) {
            AccessibilityNodeInfo observed = test.await(test.field(FIELD));
            throw new AssertionError("合成编辑器状态 " + observed.getText() + "，选区 "
                + observed.getTextSelectionStart() + "–" + observed.getTextSelectionEnd()
                + "，组字 " + observed.getExtras().getInt("msime-test-composing-start", -2)
                + "–" + observed.getExtras().getInt("msime-test-composing-end", -2), failure);
        }
    }

    private static boolean composed(AccessibilityNodeInfo node, int start, int end) {
        return node.getExtras().getInt("msime-test-composing-start", -2) == start
            && node.getExtras().getInt("msime-test-composing-end", -2) == end;
    }

    private void broadcast(String action) throws Exception {
        test.shellDiscard("am broadcast -a app.msime.android.test." + action + " -p app.msime.android.test");
    }

    private void capture() throws Exception {
        Bitmap shot = test.automation.takeScreenshot();
        if (shot == null) throw new AssertionError("没有取得编辑器截图");
        try (FileOutputStream output = new FileOutputStream(
                new File(test.getTargetContext().getExternalFilesDir(null), "voice-editor-preview.png"))) {
            if (!shot.compress(Bitmap.CompressFormat.PNG, 100, output)) throw new AssertionError("截图保存失败");
        } finally { shot.recycle(); }
    }
}
