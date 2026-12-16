package app.msime.android.test;

import java.io.File;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import org.json.JSONObject;

/** 签名夹具只作用于预览产品 UID，不暴露写偏好的接口。 */
public final class PreferencesDeviceSmoke extends DeviceSmoke {
    private boolean backupLayout;
    private boolean quanpinAutocorrect;
    @Override public void onCreate(android.os.Bundle arguments) {
        backupLayout = arguments != null && "true".equals(arguments.getString("backup-layout"));
        quanpinAutocorrect = arguments != null && "true".equals(arguments.getString("quanpin-autocorrect"));
        super.onCreate(arguments);
    }
    @Override protected String successDescription() {
        if (quanpinAutocorrect) return "全拼四类纠错独立保存、旧偏好兼容与页面重建读回";
        return backupLayout ? "synthetic layout backup restore and undo" : "live preferences deferral, page size, punctuation, malformed-file preservation and recovery";
    }
    @Override protected void runChecks() throws Exception {
        if (quanpinAutocorrect) {
            new QuanpinAutocorrectDeviceChecks(this).run();
            return;
        }
        if (backupLayout) {
            stage = "synthetic layout backup restore and undo";
            KeyLayoutBackupDeviceChecks.run(getTargetContext());
            return;
        }
        livePreferences(false);
        livePreferences(true);
        new QuanpinAutocorrectDeviceChecks(this).run();
    }

    /** 默认行内拼写仍跑完整热更新；页数只在确实显示读音行的设置下验收。 */
    private void livePreferences(boolean keyboardSpelling) throws Exception {
        File root = getTargetContext().getFilesDir();
        JSONObject options = new JSONObject(new String(Files.readAllBytes(new File(root, "runtime-options.json").toPath()), StandardCharsets.UTF_8));
        File directory = new File(options.getString("preferences_directory")).getCanonicalFile();
        if (!directory.toPath().startsWith(root.getCanonicalFile().toPath())) throw new AssertionError("Preferences escaped the preview sandbox");
        File preferences = new File(directory, "preferences.json");
        byte[] original = preferences.exists() ? Files.readAllBytes(preferences.toPath()) : null;
        long revision = original == null ? 0 : new JSONObject(new String(original, StandardCharsets.UTF_8)).getLong("revision");
        JSONObject snapshot = new JSONObject().put("format_version", 1).put("revision", revision + 1)
            .put("preferences", new JSONObject(options.getJSONObject("preferences").toString())
                .put("candidate_page_size", 5).put("chinese_punctuation", true).put("learning", false));
        if (keyboardSpelling)
            snapshot.getJSONObject("preferences").put("touch_spelling_position", "candidate_bar");
        try {
            stage = "baseline preferences";
            publish(preferences, snapshot.toString().getBytes(StandardCharsets.UTF_8));
            // 先清除上个编辑器的焦点，避免延迟的隐藏请求收起新键盘。
            shellDiscard("am start -W -n app.msime.android/app.msime.android.home.HomeActivity");
            // 等实际选中被测输入法，避免系统的异步回退覆盖选择。
            restartIme();
            shellDiscard("am start -W -f 0x10008000 -n app.msime.android.test/app.msime.android.test.EditorActivity");
            stage = "baseline editor focus";
            tap(field("msime-test-plain"));
            stage = "baseline typing";
            typePhrase();
            stage = "baseline five candidates";
            // 横向候选条连续列出全部候选；移除空铅笔行后，页码只随可见读音行出现。
            awaitAny(candidateAt(5));
            stage = keyboardSpelling ? "visible reading row baseline page count" : "inline baseline candidates";
            int fivePerPage = keyboardSpelling ? pageCount() : 0;
            stage = "active composition defers preferences";
            snapshot.put("revision", revision + 2);
            snapshot.getJSONObject("preferences").put("candidate_page_size", 2).put("chinese_punctuation", false);
            publish(preferences, snapshot.toString().getBytes(StandardCharsets.UTF_8));
            await(imeTextContains("设置将在组词结束后应用"));
            // 行内拼写必须保留原组字；候选栏拼写则不能把拼音写进编辑器。
            await(field("msime-test-plain").and(node -> keyboardSpelling
                ? node.isShowingHintText() || node.getText() == null || node.getText().length() == 0
                : equalsText("ni'hao", node.getText())));
            stage = "commit preserves composition";
            tap(key("空格"));
            await(field("msime-test-plain").and(node -> equalsText("你好", node.getText())));
            stage = "updated punctuation";
            tapSymbol(",");
            try {
                await(field("msime-test-plain").and(node -> equalsText("你好,", node.getText())));
            } catch (AssertionError error) {
                android.view.accessibility.AccessibilityNodeInfo editor = await(field("msime-test-plain"));
                throw new AssertionError("Editor held " + editor.getText());
            }
            stage = "updated page size";
            typePhrase();
            awaitAny(candidateAt(2));
            // 同一组字的候选总数 n 不变：每页 5 个时页数是 ⌈n/5⌉，换成每页 2 个后应是 ⌈n/2⌉；页数仍按 5 个或按默认的 6 个计都落不进这个范围。
            if (keyboardSpelling) {
                int twoPerPage = pageCount();
                if (twoPerPage < (5 * fivePerPage - 3) / 2 || twoPerPage > (5 * fivePerPage + 1) / 2)
                    throw new AssertionError("Page count " + twoPerPage + " does not follow page size 2 after " + fivePerPage + " pages of 5");
            }
            stage = "updated second candidate selection";
            tap(candidateAt(2));
            await(field("msime-test-plain").and(node -> node.getText() != null && !node.getText().toString().contains("ni'hao")));
            stage = "malformed preferences preserve working input";
            byte[] broken = "broken".getBytes(StandardCharsets.UTF_8);
            publish(preferences, broken);
            // 失败提示显示在键盘的诊断行（MSIMEInputService.notice），不用 Toast：安卓 13 起没有通知权限时 Toast 会被系统吞掉。
            await(key("设置读取或应用失败，保留当前设置"));
            typePhrase();
            tap(key("空格"));
            await(field("msime-test-plain").and(node -> node.getText() != null && node.getText().toString().endsWith("你好")));
            if (!java.util.Arrays.equals(broken, Files.readAllBytes(preferences.toPath()))) throw new AssertionError("Malformed file overwritten");
            stage = "valid preferences recover after read failure";
            snapshot.put("revision", revision + 3);
            snapshot.getJSONObject("preferences").put("chinese_punctuation", true);
            publish(preferences, snapshot.toString().getBytes(StandardCharsets.UTF_8));
            // 键盘每秒轮询一次设置文件，读到新设置后会按「中文标点」重建 123 层，第三排的逗号键面随之从 `,` 换成 `，`。写入后立刻去点，重建可能落在点逗号之后（插进去的还是旧设置的半角逗号），也可能落在点 123 和点逗号之间（拿到的逗号键已被替换，点击返回 false）；API 35 模拟器慢，两种都出现过。所以先等到全角键面：它出现说明新设置已生效、这一层已重建，之后不会再换。
            tap(key("123"));
            tap(key("#+="));
            await(key("，").and(node -> node.isClickable()));
            tap(key("，"));
            tap(described("返回原键盘"));
            await(field("msime-test-plain").and(node -> node.getText() != null && node.getText().toString().endsWith("你好，")));
        } catch (Exception | AssertionError error) {
            shellDiscard("screencap -p /data/local/tmp/msime-preferences-failure.png");
            throw error;
        } finally {
            // 先离开编辑器，下个会话使用还原后的配置。
            shellDiscard("am start -W -n app.msime.android/app.msime.android.home.HomeActivity");
            if (original == null) Files.deleteIfExists(preferences.toPath()); else publish(preferences, original);
        }
    }
    private void typePhrase() throws Exception {
        String prefix = stage;
        for (String key : new String[] {"n", "i", "h", "a", "o"}) { stage = prefix + ": " + key; tap(key(key)); }
    }

    private java.util.function.Predicate<android.view.accessibility.AccessibilityNodeInfo> candidateAt(
            int index) {
        return node -> equalsText("app.msime.android", node.getPackageName())
            && node.getContentDescription() != null
            && node.getContentDescription().toString().startsWith("候选 " + index + "：")
            && node.isClickable();
    }

    /** 候选条旁的引擎页码「1/页数」里的页数。 */
    private int pageCount() {
        android.view.accessibility.AccessibilityNodeInfo page = await(node -> equalsText("app.msime.android", node.getPackageName())
            && node.getText() != null && node.getText().toString().matches("1/[0-9]+"));
        return Integer.parseInt(page.getText().toString().substring(2));
    }
}
