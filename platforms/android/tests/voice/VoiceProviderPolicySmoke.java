import app.msime.android.VoiceProviderPolicy;
import java.lang.reflect.Method;

/** 设置页的凭据校验与状态提示；接口校验、换服务补丁由 Go Core 和设备冒烟覆盖。 */
public final class VoiceProviderPolicySmoke {
    static void check(boolean condition, String message) {
        if (!condition) throw new AssertionError(message);
    }

    public static void main(String[] args) {
        check("system".equals(VoiceProviderPolicy.SYSTEM)
                && "local".equals(VoiceProviderPolicy.LOCAL)
                && "legacy".equals(VoiceProviderPolicy.AUTH_LEGACY),
            "voice policy constants remain stable");

        try {
            Method endpointIssue = VoiceProviderPolicy.class.getDeclaredMethod("endpointIssue", String.class);
            endpointIssue.setAccessible(true);
            check(endpointIssue.invoke(null, "{\"ok\":true,\"value\":{\"accepted\":true,\"issue\":null}}") == null
                    && endpointIssue.invoke(null, "{\"ok\":true,\"value\":{\"accepted\":false,\"issue\":\"合成错误\"}}") != null,
                "严格解析共享接口地址响应；地址规则由 Go Core 和设备套件验证");
        } catch (ReflectiveOperationException error) {
            throw new AssertionError("接口地址响应解析入口缺失", error);
        }

        System.out.println("Android voice provider settings: strict response parsing passed");
    }
}
