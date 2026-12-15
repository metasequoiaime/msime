package app.msime.android;

import android.app.Activity;
import android.app.Instrumentation;
import android.content.Context;
import android.content.Intent;
import android.graphics.Bitmap;
import android.net.ConnectivityManager;
import android.os.SystemClock;
import android.widget.TextView;
import java.io.FileOutputStream;
import java.util.Objects;
import java.util.concurrent.atomic.AtomicReference;
import org.json.JSONObject;

/** 在断网的专用模拟器里打开原生「我的」页，用合成会话区分已登录、未登录和读取失败。 */
final class AccountPageDeviceChecks {
    private AccountPageDeviceChecks() {}

    static void run(Instrumentation test, String mode) throws Exception {
        Context context = test.getTargetContext();
        ConnectivityManager connectivity = context.getSystemService(ConnectivityManager.class);
        if (connectivity == null || connectivity.getActiveNetwork() != null)
            throw new AssertionError("先断开专用模拟器的网络");
        AndroidAccountSessionStorage storage = new AndroidAccountSessionStorage(context, AccountStore.ACCOUNT_SESSION);
        if (storage.load() != null) throw new AssertionError("要求无现有会话的专用模拟器");

        String document = switch (mode) {
            case "expired" -> expiredSession();
            case "signed-out" -> null;
            case "unreadable" -> "{synthetic malformed session";
            default -> throw new IllegalArgumentException("未知账号页测试场景");
        };
        String expected = switch (mode) {
            case "expired" -> "已登录";
            case "signed-out" -> "未登录";
            default -> "账号状态暂不可用";
        };

        Activity activity = null;
        try {
            if (document != null) storage.save(document);
            activity = test.startActivitySync(new Intent().setClassName(context, "app.msime.android.home.HomeActivity")
                .addFlags(Intent.FLAG_ACTIVITY_NEW_TASK | Intent.FLAG_ACTIVITY_MULTIPLE_TASK)
                .putExtra(HostDeepLink.EXTRA_TAB, HostDeepLink.TAB_ACCOUNT));
            String title = awaitTitle(test, activity, expected);
            Bitmap screenshot = test.getUiAutomation().takeScreenshot();
            if (screenshot == null) throw new AssertionError("没有账号页截图");
            try (FileOutputStream output = context.openFileOutput("account-page-" + mode + ".png", Context.MODE_PRIVATE)) {
                if (!screenshot.compress(Bitmap.CompressFormat.PNG, 100, output))
                    throw new AssertionError("账号页截图写入失败");
            } finally {
                screenshot.recycle();
            }
            if (!expected.equals(title)) throw new AssertionError("等待「" + expected + "」，实际「" + title + "」");
            if (!Objects.equals(document, storage.load())) throw new AssertionError("浏览账号页修改了本机会话");
        } finally {
            if (activity != null) test.runOnMainSync(activity::finish);
            if (document != null) storage.clear();
        }
    }

    private static String awaitTitle(Instrumentation test, Activity activity, String expected) {
        int titleId = activity.getResources().getIdentifier("account_title", "id", activity.getPackageName());
        AtomicReference<String> title = new AtomicReference<>("");
        long deadline = SystemClock.uptimeMillis() + 12_000;
        do {
            test.runOnMainSync(() -> {
                TextView view = activity.findViewById(titleId);
                if (view != null && view.isShown()) title.set(view.getText().toString());
            });
            if (expected.equals(title.get())) break;
            SystemClock.sleep(150);
        } while (SystemClock.uptimeMillis() < deadline);
        return title.get();
    }

    private static String expiredSession() throws org.json.JSONException {
        JSONObject user = new JSONObject().put("id", "synthetic-account-page").put("display_name", "合成用户")
            .put("created_at", "2026-01-01T00:00:00Z");
        JSONObject tokens = new JSONObject().put("access_token", "a".repeat(64)).put("refresh_token", "b".repeat(64))
            .put("token_type", "Bearer").put("expires_in", 900).put("user", user);
        return new JSONObject().put("tokens", tokens).put("expires_at_unix_ms", 1780000000000L)
            .put("session_id", "0f8fad5b-d9cb-469f-a165-70867728950e").toString();
    }
}
