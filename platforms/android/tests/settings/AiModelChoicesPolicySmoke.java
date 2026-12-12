import app.msime.android.policy.AiModelChoicesPolicy;
import java.util.List;

/** AI 模型目录成功后不混入已下线预设，失败时仍保留已有模型配置。 */
public final class AiModelChoicesPolicySmoke {
    public static void main(String[] arguments) {
        check(AiModelChoicesPolicy.choices("synthetic-current", List.of("legacy-model"), List.of(), false)
            .equals(List.of("synthetic-current", "legacy-model")), "未获取时保留当前值和预设");
        check(AiModelChoicesPolicy.choices("legacy-model", List.of("legacy-model"),
            List.of("synthetic-catalog-a", "synthetic-catalog-b", "synthetic-catalog-a"), true)
            .equals(List.of("synthetic-catalog-a", "synthetic-catalog-b")), "成功目录不混入过期预设并去重");
        check(AiModelChoicesPolicy.choices("synthetic-catalog-a", List.of("legacy-model"),
            List.of("synthetic-catalog-a", "synthetic-catalog-b"), true)
            .equals(List.of("synthetic-catalog-a", "synthetic-catalog-b")), "当前值已在目录时保持服务顺序");
        check(AiModelChoicesPolicy.choices("synthetic-current", List.of("legacy-model"), List.of(), false)
            .contains("synthetic-current"), "获取失败时不清空当前模型");
        System.out.println("AiModelChoicesPolicySmoke ok");
    }

    private static void check(boolean condition, String message) {
        if (!condition) throw new AssertionError(message);
    }
}
