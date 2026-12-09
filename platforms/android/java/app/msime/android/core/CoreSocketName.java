package app.msime.android.core;

import app.msime.android.TextPolicy;

/** Android abstract socket 名称，按应用包名隔离多个版本和 edition。 */
public final class CoreSocketName {
    private static final int MAX_BYTES = 106;

    private CoreSocketName() {}

    public static String forPackage(String packageName) {
        if (packageName == null || packageName.isEmpty() || !TextPolicy.validUnicode(packageName)) {
            throw new IllegalArgumentException("invalid Android core package name");
        }
        String name = "msime-core-" + packageName.replace('.', '-');
        if (TextPolicy.utf8Length(name) > MAX_BYTES) {
            throw new IllegalArgumentException("Android core socket name is too long");
        }
        return name;
    }
}
