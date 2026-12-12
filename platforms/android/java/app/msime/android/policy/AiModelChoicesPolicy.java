package app.msime.android.policy;

import java.util.LinkedHashSet;
import java.util.List;

/** AI 模型选择器的来源规则：成功获取目录后只展示当前服务返回的模型。 */
public final class AiModelChoicesPolicy {
    private AiModelChoicesPolicy() {}

    /**
     * 生成选择器里的模型。
     *
     * <p>获取目录成功时，{@code fetched} 是当前端点的唯一来源。获取尚未完成或失败时，
     * 保留当前值和服务商预设，避免网络问题清空用户已有配置。
     */
    public static List<String> choices(String current, List<String> presets, List<String> fetched,
                                       boolean fetchedReady) {
        LinkedHashSet<String> result = new LinkedHashSet<>();
        if (fetchedReady) {
            addAll(result, fetched);
        } else {
            add(result, current);
            addAll(result, presets);
            addAll(result, fetched);
        }
        return List.copyOf(result);
    }

    private static void add(LinkedHashSet<String> values, String value) {
        if (value != null && !value.isEmpty()) values.add(value);
    }

    private static void addAll(LinkedHashSet<String> values, List<String> entries) {
        if (entries == null) return;
        for (String entry : entries) add(values, entry);
    }
}
