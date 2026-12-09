package app.msime.android.core;

/** Android 各 edition 的 abstract socket 名称隔离和长度边界。 */
public final class CoreSocketNameSmoke {
    public static void main(String[] args) {
        check("msime-core-app-msime-android".equals(CoreSocketName.forPackage("app.msime.android")),
            "full package socket name changed");
        check(!CoreSocketName.forPackage("app.msime.android.pinyin").equals(
            CoreSocketName.forPackage("app.msime.android.wubi")), "edition sockets collided");
        try {
            CoreSocketName.forPackage("x".repeat(120));
            throw new AssertionError("oversized package socket name accepted");
        } catch (IllegalArgumentException expected) {
            // 预期拒绝
        }
        System.out.println("Android CoreSocketName smoke passed");
    }

    private static void check(boolean condition, String message) {
        if (!condition) throw new AssertionError(message);
    }
}
