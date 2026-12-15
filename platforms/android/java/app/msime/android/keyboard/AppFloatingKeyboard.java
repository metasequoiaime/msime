package app.msime.android;

import java.nio.charset.StandardCharsets;
import java.security.MessageDigest;
import java.security.NoSuchAlgorithmException;
import java.util.HashSet;
import java.util.Set;
import java.util.regex.Pattern;

/** 手动切换才记一次。同一应用的输入框共用状态，切走或重启不写入应用记录。 */
public final class AppFloatingKeyboard {
    private AppFloatingKeyboard() {}

    private static final int MAX_APPS = 128;
    private static final Pattern ENTRY = Pattern.compile("[0-9a-f]{64}[01]");

    /** 每项是包名摘要和一位浮动状态，最近手动操作的排在前面。 */
    static String normalize(String value) {
        if (value.isEmpty()) return value;
        if (value.length() >= 66 * MAX_APPS) return null;
        Set<String> seen = new HashSet<>();
        for (String item : value.split(",", -1)) {
            if (!ENTRY.matcher(item).matches() || !seen.add(item.substring(0, 64))) return null;
        }
        return value;
    }

    private static String id(String packageName) {
        try {
            return DigestPolicy.hex(MessageDigest.getInstance("SHA-256")
                .digest(packageName.getBytes(StandardCharsets.UTF_8)));
        } catch (NoSuchAlgorithmException impossible) {
            throw new IllegalStateException(impossible);
        }
    }

    static boolean enabled(AndroidLocalSettings.Snapshot settings, String packageName) {
        boolean fallback = settings.bool(AndroidLocalSettings.FLOATING_KEYBOARD);
        if (!settings.bool(AndroidLocalSettings.FLOATING_KEYBOARD_PER_APP)
                || packageName == null || packageName.isEmpty()) return fallback;
        String records = settings.text(AndroidLocalSettings.FLOATING_KEYBOARD_APPS);
        if (records.isEmpty()) return fallback;
        String key = id(packageName);
        for (String item : records.split(",")) {
            if (item.startsWith(key)) return item.endsWith("1");
        }
        return fallback;
    }

    /** 切换时在当前快照里取包名对应的记录，避免后台保存时误用后一个输入框的包名。 */
    static String remember(AndroidLocalSettings.Snapshot settings, String packageName, boolean floating) {
        if (packageName == null || packageName.isEmpty()) return null;
        String key = id(packageName);
        StringBuilder next = new StringBuilder(key).append(floating ? '1' : '0');
        int count = 1;
        for (String item : settings.text(AndroidLocalSettings.FLOATING_KEYBOARD_APPS).split(",")) {
            if (item.isEmpty() || item.startsWith(key)) continue;
            next.append(',').append(item);
            if (++count == MAX_APPS) break;
        }
        return next.toString();
    }
}
