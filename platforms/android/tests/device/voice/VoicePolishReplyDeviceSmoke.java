package app.msime.android.test;

import android.app.Activity;
import android.app.Instrumentation;
import android.os.Bundle;
import app.msime.android.VoicePolisher;
import app.msime.android.HttpAsrResponsePolicy;
import java.lang.reflect.Method;
import java.util.ArrayList;
import java.util.List;
import org.json.JSONArray;
import org.json.JSONObject;

/** 在 Android 上核对语音回复与自动上屏。转写上传只访问回环测试服务。 */
public final class VoicePolishReplyDeviceSmoke extends Instrumentation {
    private static final String POLISHED = "synthetic polished text";

    @Override public void onCreate(Bundle arguments) { super.onCreate(arguments); start(); }

    @Override public void onStart() {
        Bundle result = new Bundle();
        try {
            VoiceAutoInsertDeviceCases.run(this);
            HttpAsrUploadDeviceCases.run();
            // 直接调用产品的私有解析入口，不为测试扩大生产 API。
            Method parser = VoicePolisher.class.getDeclaredMethod("content", String.class);
            Method asrStatus = HttpAsrResponsePolicy.class.getDeclaredMethod("responseAllowed", String.class);
            asrStatus.setAccessible(true);
            parser.setAccessible(true);
            Object[][] cases = {
                {"length", "length", null, ""},
                {"filter", "content_filter", null, ""},
                {"error", null, new JSONObject().put("message", "synthetic failure"), ""},
                {"empty-error", null, new JSONObject(), ""},
                {"false-error", null, false, ""},
                {"zero-error", null, 0, ""},
                {"empty-string-error", null, "", ""},
                {"stop", "stop", null, POLISHED},
                {"legacy", null, null, POLISHED},
                {"null-finish", JSONObject.NULL, null, POLISHED},
                {"null-error", "stop", JSONObject.NULL, POLISHED},
            };
            List<String> failures = new ArrayList<>();
            for (Object[] item : cases) {
                JSONObject choice = new JSONObject().put("message",
                    new JSONObject().put("content", POLISHED));
                if (item[1] != null) choice.put("finish_reason", item[1]);
                JSONObject document = new JSONObject().put("choices", new JSONArray().put(choice));
                if (item[2] != null) document.put("error", item[2]);
                check(parser, document.toString(), (String) item[3], (String) item[0], failures);
            }
            check(parser, "{\"choices\":[]}", "", "empty-choices", failures);
            checkStatus(asrStatus, "{\"text\":\"synthetic transcript\",\"error\":null}", true,
                "asr-null-error", failures);
            checkStatus(asrStatus, "{\"text\":\"partial\",\"error\":{\"message\":\"denied\"}}", false,
                "asr-error-object", failures);
            checkStatus(asrStatus, asrChat("length", "partial"), false, "asr-length", failures);
            checkStatus(asrStatus, asrChat("content_filter", "filtered"), false,
                "asr-content-filter", failures);
            checkStatus(asrStatus, asrChat("stop", "complete"), true, "asr-stop", failures);
            checkStatus(asrStatus, asrChat(null, "legacy complete"), true, "asr-missing-finish", failures);
            checkStatus(asrStatus, asrChat(JSONObject.NULL, "null complete"), true,
                "asr-null-finish", failures);
            if (!failures.isEmpty()) {
                result.putString("stream", "MSIME_DEVICE_SMOKE_FAILED: voice polish replies: "
                    + String.join(", ", failures) + "\n");
                finish(Activity.RESULT_CANCELED, result);
                return;
            }
            result.putString("stream", "MSIME_DEVICE_SMOKE_PASSED: voice replies and automatic voice insertion\n");
            finish(Activity.RESULT_OK, result);
        } catch (Exception | AssertionError error) {
            // 其他异常只输出类别，不输出服务正文或请求数据；AssertionError 只来自测试自己的检查，消息是固定的测试文字和出错位置，照常输出，否则 CI 上分不出是哪一条检查失败。
            String detail = error instanceof AssertionError && error.getMessage() != null
                ? ": " + error.getMessage() : "";
            result.putString("stream", "MSIME_DEVICE_SMOKE_FAILED: voice polish replies ("
                + error.getClass().getSimpleName() + detail + ")\n");
            finish(Activity.RESULT_CANCELED, result);
        }
    }

    private static String asrChat(Object finishReason, String content) throws Exception {
        JSONObject choice = new JSONObject().put("message", new JSONObject().put("content", content));
        if (finishReason != null) choice.put("finish_reason", finishReason);
        return new JSONObject().put("choices", new JSONArray().put(choice)).toString();
    }

    private static void checkStatus(Method parser, String document, boolean expected, String name,
                                    List<String> failures) throws Exception {
        if (expected != (Boolean) parser.invoke(null, document)) failures.add(name);
    }

    private static void check(Method parser, String document, String expected, String name,
                              List<String> failures) throws Exception {
        if (!expected.equals(parser.invoke(null, document))) failures.add(name);
    }
}
