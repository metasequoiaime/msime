import app.msime.android.home.RerankModelRowPolicy;
import app.msime.android.home.RerankModelRowPolicy.Row;

/**
 * 表达页整句候选下面的重排模型行：「增强」开着时只为缺或过期的模型显示下载；切回标准或关闭后留着的模型（含过期的）显示出来，可以删除（#11774）。
 */
public final class RerankModelRowPolicySmoke {
    public static void main(String[] arguments) {
        // 增强开着：缺或过期时下载，装好了不占一行；没有拼音方案的版本不下载。
        check(RerankModelRowPolicy.row(true, true, "missing") == Row.DOWNLOAD, "enhanced, missing");
        check(RerankModelRowPolicy.row(true, true, "outdated") == Row.DOWNLOAD, "enhanced, outdated asks for the update");
        check(RerankModelRowPolicy.row(true, true, "installed") == Row.NONE, "enhanced, installed");
        check(RerankModelRowPolicy.row(true, false, "missing") == Row.NONE, "an edition without pinyin never downloads");

        // 增强没开：装好的模型留着并显示，过期的也留着并说明，缺的什么都不显示。
        check(RerankModelRowPolicy.row(false, true, "installed") == Row.KEPT, "standard keeps an installed model");
        check(RerankModelRowPolicy.row(false, true, "outdated") == Row.KEPT_OUTDATED, "an outdated model is shown, not hidden");
        check(RerankModelRowPolicy.row(false, true, "missing") == Row.NONE, "nothing to delete");
        check(RerankModelRowPolicy.row(false, false, "installed") == Row.KEPT, "a stray model can still be deleted");

        // 共享层没列出资源包时不显示。
        check(RerankModelRowPolicy.row(true, true, null) == Row.NONE, "unlisted, enhanced");
        check(RerankModelRowPolicy.row(false, true, null) == Row.NONE, "unlisted, standard");

        System.out.println("Android rerank model row policy passed");
    }

    private static void check(boolean condition, String message) {
        if (!condition) throw new AssertionError(message);
    }
}
