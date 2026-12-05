package app.msime.android.home;

/**
 * 表达页「整句候选」下面那一行逐键重排模型（资源包 {@code ResourcePacks.RERANK_MODEL}）显示成什么。
 *
 * <p>切回「标准」或「关闭」不卸模型（#11774）：再选「增强」时不用重新下载，空间由用户在这一行点「删除」腾出。模型过期（应用更新后锁里换了模型，host-api 不再用旧的）时照样留着，但要说出来，不能让人以为「增强」还在用它。这里是其中不碰 Android 的判断，check-host 直接编译并在 JVM 里测它。
 */
public final class RerankModelRowPolicy {
    private RerankModelRowPolicy() {}

    public enum Row {
        /** 不显示：没有这个资源包、版本用不上，或「增强」开着且模型已装好。 */
        NONE,
        /** 「增强」开着、模型缺或过期：下载状态和下载、取消、重试。 */
        DOWNLOAD,
        /** 「增强」没开、留着装好的模型：已下载多大，可以删除。 */
        KEPT,
        /** 「增强」没开、留着过期的模型：说明增强不再用它，可以删除。 */
        KEPT_OUTDATED,
    }

    /**
     * @param enhanced 整句候选是不是「增强」
     * @param offersPinyin 本版本有没有拼音方案（只有带拼音的版本下载这个模型）
     * @param state 资源包状态 "missing"、"installed"、"outdated"；共享层没列出它时为 null
     */
    public static Row row(boolean enhanced, boolean offersPinyin, String state) {
        if (state == null) return Row.NONE;
        if (enhanced) return offersPinyin && !"installed".equals(state) ? Row.DOWNLOAD : Row.NONE;
        if ("installed".equals(state)) return Row.KEPT;
        if ("outdated".equals(state)) return Row.KEPT_OUTDATED;
        return Row.NONE;
    }
}
