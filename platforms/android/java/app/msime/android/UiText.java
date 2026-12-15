package app.msime.android;

import android.app.LocaleManager;
import android.content.Context;
import android.content.res.Configuration;
import android.content.res.Resources;
import android.os.Build;
import android.os.LocaleList;
import java.util.LinkedHashMap;
import java.util.Map;

/** 只在显示边界转换宿主文案，原始设置名和输入数据由调用方保留。 */
public final class UiText {
    private static final int CACHE_LIMIT = 1024;
    private static volatile int variantResource;
    private static volatile int imeVariant = -1;
    private static volatile Converter converter;
    private static final Map<CacheKey, String> CACHE =
        new LinkedHashMap<>(128, 0.75f, true) {
            @Override protected boolean removeEldestEntry(Map.Entry<CacheKey, String> entry) {
                return size() > CACHE_LIMIT;
            }
        };

    @FunctionalInterface
    interface Converter {
        String convert(String source, int variant);
    }

    private record CacheKey(int variant, String source) {}

    private record Label(String source) implements CharSequence {
        @Override public int length() { return source.length(); }
        @Override public char charAt(int index) { return source.charAt(index); }
        @Override public CharSequence subSequence(int start, int end) { return source.subSequence(start, end); }
        @Override public String toString() { return source; }
    }

    private UiText() {}

    static void setConverter(Converter value) {
        converter = value;
    }

    /** 为可显示的界面原文加标记；不能传入用户输入、外部名称或格式化后的混合数据。 */
    public static CharSequence label(String source) {
        return source == null ? null : new Label(source);
    }

    public static CharSequence display(Context context, CharSequence text) {
        return text instanceof Label label ? translate(context, label.source()) : text;
    }

    /** 以当前界面上下文的实际资源选择为准，应用语言和系统语言走同一条路径。 */
    public static int variant(Context context) {
        return imeVariant >= 0 ? imeVariant : resourceVariant(context);
    }

    /** 输入法窗口可能使用宿主编辑器的资源配置，改用水杉的应用语言或系统语言解析标记。 */
    static void refreshImeVariant(Context context) {
        LocaleList locales = Resources.getSystem().getConfiguration().getLocales();
        if (Build.VERSION.SDK_INT >= 33) {
            LocaleManager manager = context.getSystemService(LocaleManager.class);
            if (manager != null) {
                LocaleList appLocales = manager.getApplicationLocales();
                locales = appLocales.isEmpty() ? manager.getSystemLocales() : appLocales;
            }
        }
        Configuration override = new Configuration();
        override.setLocales(locales);
        imeVariant = resourceVariant(context.createConfigurationContext(override));
    }

    private static int resourceVariant(Context context) {
        Resources resources = context.getResources();
        int marker = variantResource;
        if (marker == 0) {
            marker = resources.getIdentifier("ui_variant", "string", context.getPackageName());
            variantResource = marker;
        }
        if (marker == 0) return 0;
        return switch (resources.getString(marker)) {
            case "tw" -> 1;
            case "hk" -> 2;
            default -> 0;
        };
    }

    public static String translate(Context context, String source) {
        Converter activeConverter = converter;
        if (activeConverter == null || source == null || source.isEmpty()
                || source.chars().allMatch(character -> character < 128))
            return source;
        int variant = variant(context);
        if (variant == 0) return source;
        CacheKey key = new CacheKey(variant, source);
        synchronized (CACHE) {
            String cached = CACHE.get(key);
            if (cached != null) return cached;
            String translated = activeConverter.convert(source, variant);
            if (translated == null) return source;
            CACHE.put(key, translated);
            return translated;
        }
    }
}
