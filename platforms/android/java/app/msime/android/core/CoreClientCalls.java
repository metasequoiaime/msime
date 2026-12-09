package app.msime.android.core;

import android.content.Context;
import java.io.IOException;

/** 主进程把已迁移的无状态方法交给 Go Core，连接失败时由调用方决定旧路径回退。 */
public final class CoreClientCalls {
    private CoreClientCalls() {}

    public static String call(Context context, String method, String params) throws IOException {
        try (CoreClient client = CoreClient.connect(CoreSocketName.forPackage(context.getPackageName()))) {
            return client.call(method, params);
        }
    }

    /** 判断响应是否是 Core 已校验过的成功或失败 envelope，失败 envelope 也不能回退到旧宿主。 */
    public static boolean isEnvelope(String response) {
        try {
            CoreJson.ObjectValue value = CoreJson.object(response, true);
            String ok = value.fields.get("ok");
            return CoreJson.isTrue(ok) || CoreJson.isFalse(ok);
        } catch (RuntimeException | CoreClient.ProtocolException error) {
            return false;
        }
    }

    public static String hostCapabilities(Context context) throws IOException {
        return call(context, "host_capabilities", "\"android\"");
    }

    public static String translationEndpointIssue(Context context, String endpoint) throws IOException {
        return call(context, "translation_endpoint_issue", CoreJson.quote(endpoint == null ? "" : endpoint));
    }

    public static String loadPreferences(Context context, String directory) throws IOException {
        return call(context, "load_preferences", CoreJson.quote(directory == null ? "" : directory));
    }

    public static String savePreferences(Context context, String directory, long revision, String snapshot)
            throws IOException {
        String document = snapshot == null ? "null" : snapshot;
        return call(context, "save_preferences", "{\"directory\":"
            + CoreJson.quote(directory == null ? "" : directory)
            + ",\"expected_revision\":" + revision + ",\"snapshot\":" + document + "}");
    }

    public static String worldClock(Context context, String request) throws IOException {
        return call(context, "world_clock", request == null ? "null" : request);
    }

    public static String voiceProviderCatalog(Context context) throws IOException {
        return call(context, "voice_provider_catalog", null);
    }
}
