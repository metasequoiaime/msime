package app.msime.android;

import android.content.Context;
import android.content.res.Configuration;
import android.content.res.Resources;
import android.os.LocaleList;
import android.text.SpannableStringBuilder;
import android.text.Spanned;
import java.util.Locale;

/**
 * 介面外殼（UI Chrome）的台灣繁體中文（zh-TW）在地化邊界層。
 *
 * <p>系統語系為台灣／繁體中文（{@code zh-TW}、{@code zh-Hant-TW}、{@code zh-Hant}）時，將介面標籤、
 * 標題、按鈕、說明與無障礙讀屏文字即時轉為道地台灣繁體中文；簡體中文（{@code zh-CN}、{@code zh-Hans}）
 * 與其他語系一律原樣直通（zero-allocation no-op），不影響既有語意與測試斷言。
 *
 * <p>本類別只應套用於介面外殼文案，嚴禁套用於使用者輸入文字、候選詞、組字列、剪貼簿正文、
 * 常用語正文、詞庫內容或對話訊息正文。
 */
public final class UiLocaleText {
    /** 標記使用者自訂內容（如剪貼簿正文、常用語正文、詞條、暱稱），經過在地化邊界時原樣保留。 */
    private static final class RawText implements CharSequence {
        final CharSequence value;

        RawText(CharSequence value) {
            this.value = value;
        }

        @Override public int length() { return value.length(); }
        @Override public char charAt(int index) { return value.charAt(index); }
        @Override public CharSequence subSequence(int start, int end) { return value.subSequence(start, end); }
        @Override public String toString() { return value.toString(); }
    }

    private UiLocaleText() {}

    /** 包裝使用者原始內容，避免在介面外殼邊界被在地化轉換。 */
    public static CharSequence raw(CharSequence text) {
        if (text == null || text instanceof RawText) return text;
        return new RawText(text);
    }

    /** 判斷指定 {@link Locale} 是否應呈現台灣繁體中文介面。 */
    public static boolean isTraditionalTaiwan(Locale locale) {
        if (locale == null) return false;
        String language = locale.getLanguage();
        if (!"zh".equalsIgnoreCase(language)) return false;
        String script = locale.getScript();
        if ("Hant".equalsIgnoreCase(script)) return true;
        if ("Hans".equalsIgnoreCase(script)) return false;
        String country = locale.getCountry();
        return "TW".equalsIgnoreCase(country);
    }

    /** 判斷目前 {@link Context} 的系統語系是否為台灣繁體中文；在無資源環境安全回傳 {@code false}。 */
    public static boolean isTraditionalTaiwan(Context context) {
        Locale locale = resolveLocale(context);
        return isTraditionalTaiwan(locale);
    }

    /** 依 {@link Context} 語系在地化介面字串；非台灣繁體語系直接回傳原字串。 */
    public static String localize(Context context, String text) {
        if (text == null || text.isEmpty() || !isTraditionalTaiwan(context)) return text;
        return toTaiwan(text);
    }

    /** 依 {@link Context} 語系在地化介面文字（含 {@link Spanned} 樣式區間）；經 {@link #raw} 包裝者原樣直通。 */
    public static CharSequence localize(Context context, CharSequence text) {
        if (text == null) return null;
        if (text instanceof RawText raw) return raw.value;
        if (text.length() == 0 || !isTraditionalTaiwan(context)) return text;
        if (text instanceof Spanned) {
            return localizeSpanned((Spanned) text);
        }
        return toTaiwan(text.toString());
    }

    /** 依指定 {@link Locale} 在地化介面字串，供無 {@link Context} 的單元與冒煙測試使用。 */
    public static String localizeForLocale(Locale locale, String text) {
        if (text == null || text.isEmpty() || !isTraditionalTaiwan(locale)) return text;
        return toTaiwan(text);
    }

    /**
     * 將介面簡體中文轉為台灣繁體中文。
     *
     * <p>依序套用：整句精準覆寫 → URL 區段原樣保留 → 台灣詞彙／歧義詞組最長比對 → 單字正體映射。
     * 若輸入不含任何漢字，直接原樣回傳。
     */
    public static String toTaiwan(String text) {
        if (text == null || text.isEmpty() || !containsHan(text)) return text;
        String exact = ZhTwTextCatalog.EXACT_OVERRIDES.get(text);
        if (exact != null) return exact;
        return convertCore(text, null);
    }

    private static Locale resolveLocale(Context context) {
        if (context != null) {
            try {
                Resources resources = context.getResources();
                if (resources != null) {
                    Configuration config = resources.getConfiguration();
                    if (config != null) {
                        LocaleList locales = config.getLocales();
                        if (locales != null && !locales.isEmpty()) {
                            return locales.get(0);
                        }
                    }
                }
            } catch (RuntimeException ignored) {
                // 在純 JVM 宿主環境中 android.jar 存根可能拋出例外，回退至預設語系。
            }
        }
        return Locale.getDefault();
    }

    private static CharSequence localizeSpanned(Spanned spanned) {
        String raw = spanned.toString();
        if (!containsHan(raw)) return spanned;
        int len = raw.length();
        int[] offsetMap = new int[len + 1];
        String converted;
        String exact = ZhTwTextCatalog.EXACT_OVERRIDES.get(raw);
        if (exact != null) {
            converted = exact;
            for (int i = 0; i < len; i++) {
                offsetMap[i] = Math.min(i, exact.length());
            }
            offsetMap[len] = exact.length();
        } else {
            converted = convertCore(raw, offsetMap);
        }
        if (converted.equals(raw)) return spanned;
        SpannableStringBuilder out = new SpannableStringBuilder(converted);
        Object[] spans = spanned.getSpans(0, len, Object.class);
        if (spans != null) {
            for (Object span : spans) {
                int start = spanned.getSpanStart(span);
                int end = spanned.getSpanEnd(span);
                int flags = spanned.getSpanFlags(span);
                if (start < 0 || end < start || end > len) continue;
                int mappedStart = offsetMap[start];
                int mappedEnd = offsetMap[end];
                if (mappedStart <= mappedEnd && mappedEnd <= out.length()) {
                    out.setSpan(span, mappedStart, mappedEnd, flags);
                }
            }
        }
        return out;
    }

    private static String convertCore(String text, int[] offsetMap) {
        int len = text.length();
        StringBuilder out = new StringBuilder(len + 8);
        boolean changed = false;
        int i = 0;
        while (i < len) {
            int urlEnd = matchUrlEnd(text, i);
            if (urlEnd > i) {
                for (int k = i; k < urlEnd; k++) {
                    if (offsetMap != null) offsetMap[k] = out.length();
                    out.append(text.charAt(k));
                }
                i = urlEnd;
                continue;
            }
            char ch = text.charAt(i);
            ZhTwTextCatalog.PhraseRule[] rules = ZhTwTextCatalog.PHRASES_BY_FIRST_CHAR.get(ch);
            if (rules != null) {
                ZhTwTextCatalog.PhraseRule matched = null;
                for (ZhTwTextCatalog.PhraseRule rule : rules) {
                    if (text.startsWith(rule.source, i)) {
                        matched = rule;
                        break;
                    }
                }
                if (matched != null) {
                    int outStart = out.length();
                    out.append(matched.target);
                    int srcLen = matched.source.length();
                    if (!matched.source.equals(matched.target)) {
                        changed = true;
                    }
                    if (offsetMap != null) {
                        offsetMap[i] = outStart;
                        for (int k = 1; k < srcLen; k++) {
                            offsetMap[i + k] = out.length();
                        }
                    }
                    i += srcLen;
                    continue;
                }
            }
            if (offsetMap != null) offsetMap[i] = out.length();
            Character mapped = ZhTwTextCatalog.CHAR_MAP.get(ch);
            if (mapped != null) {
                out.append(mapped.charValue());
                if (mapped.charValue() != ch) {
                    changed = true;
                }
            } else {
                out.append(ch);
            }
            i++;
        }
        if (offsetMap != null) offsetMap[len] = out.length();
        return changed ? out.toString() : text;
    }

    private static int matchUrlEnd(String text, int index) {
        if (!text.startsWith("https://", index)
            && !text.startsWith("http://", index)
            && !text.startsWith("t.me/", index)) {
            return index;
        }
        int end = index;
        int len = text.length();
        while (end < len) {
            char c = text.charAt(end);
            if (c <= ' ' || c == '，' || c == '。' || c == '、' || c == '）' || c == '」' || c == '》') {
                break;
            }
            end++;
        }
        return end;
    }

    private static boolean containsHan(String text) {
        int len = text.length();
        for (int i = 0; i < len; i++) {
            char c = text.charAt(i);
            if (c >= '\u4E00' && c <= '\u9FFF') return true;
        }
        return false;
    }
}
