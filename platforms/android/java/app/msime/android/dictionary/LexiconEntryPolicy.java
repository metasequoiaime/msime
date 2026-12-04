package app.msime.android;

import java.util.function.Supplier;

/**
 * 拼音词库、粤语词库里单个词条的修改和删除：哪些行能改、输入怎样变成要写的词条、词库忙时等多久、错误怎么说。
 *
 * <p>列表里每一行都带来源（{@link DictionaryCollectionsStore.Word#source}）。只有自己加的词（`user`）能改词、编码和权重，也能删；随词库安装的和输入时学到的词（`bundled`）在界面上只读，和 Windows、macOS 的词库页一样（host-api 仍接受它们改权重或删除，界面不开放）。
 *
 * <p>写入先直接编辑（`msime_client_dictionary` 的 `edit`），这样列表马上就是改后的样子。本机键盘开着会话时词库被占住：会话要等 `onFinishInput`（换到别的输入框或离开设置应用）才销毁，关掉修改框并不会；会话刚结束时键盘还会短暂同步一次队列。所以忙时只等一小会儿（{@link #retryWhileBusy}），躲开那次短暂同步；还忙就排进个人词库队列，键盘会话结束后的空闲同步或下次建会话前应用。
 */
public final class LexiconEntryPolicy {
    private LexiconEntryPolicy() {}

    /** host-api 接受的权重范围（`validate_entry_within`）。 */
    public static final long MIN_WEIGHT = 1;
    public static final long MAX_WEIGHT = 100_000_000;
    /** 词库被键盘会话占着时，Rust 的回答。 */
    public static final String BUSY = "dictionary maintenance busy";
    /** 只够等过会话结束后那次短暂的队列同步；会话本身还开着时等多久都没用，不让用户白等。 */
    public static final long BUSY_WAIT_MILLIS = 1000;
    public static final long BUSY_RETRY_INTERVAL_MILLIS = 150;

    /** 一次写入的结果：已经写进词库，或排进了个人词库队列、等键盘下次启动时应用。 */
    public enum Outcome { APPLIED, QUEUED }

    /** 等待用的时钟，测试里换成假的。 */
    public interface Clock {
        long now();
        void sleep(long millis) throws InterruptedException;
    }

    /** 这一行能不能在词库页修改和删除：只有自己加的词可以。 */
    public static boolean editable(DictionaryCollectionsStore.Word word) {
        return "user".equals(word.source());
    }

    /** 权重输入框的内容换成权重；不是范围内的整数时为 null。 */
    public static Long weight(String text) {
        if (text == null) return null;
        String trimmed = text.trim();
        if (trimmed.isEmpty() || trimmed.length() > 10) return null;
        for (int index = 0; index < trimmed.length(); index++) {
            char c = trimmed.charAt(index);
            if (c < '0' || c > '9') return null;
        }
        long value = Long.parseLong(trimmed);
        return value < MIN_WEIGHT || value > MAX_WEIGHT ? null : value;
    }

    /**
     * 修改框的输入变成要写的词条；原来那行不能改或输入不合规时为 null。
     *
     * @param code 已经规范化的编码（拼音带撇号分隔，粤拼空格分隔）
     */
    public static DictionaryCollectionsStore.Word replacement(DictionaryCollectionsStore.Word previous,
            String value, String code, String weightText) {
        if (!editable(previous)) return null;
        Long weight = weight(weightText);
        if (weight == null) return null;
        String word = value == null ? "" : value.trim();
        if (word.isEmpty() || code == null || code.isEmpty()) return null;
        boolean cantonese = "cantonese".equals(previous.kind());
        if (cantonese ? !DictionaryCollectionsStore.validCantonese(code) : !DictionaryCollectionsStore.validPinyin(code)) return null;
        return new DictionaryCollectionsStore.Word(previous.kind(), code, word, weight, "user");
    }

    /** 和原来的比有没有改动；编码按 Engine 的写法比较（忽略大小写和显示用的撇号）。 */
    public static boolean changed(DictionaryCollectionsStore.Word previous, DictionaryCollectionsStore.Word replacement) {
        return previous.weight() != replacement.weight()
            || !previous.value().equals(replacement.value())
            || !comparableCode(previous.key()).equals(comparableCode(replacement.key()));
    }

    private static String comparableCode(String code) {
        return code.toLowerCase(java.util.Locale.ROOT).replace('’', '\'');
    }

    /**
     * 跑一次写入，词库忙时每隔 {@link #BUSY_RETRY_INTERVAL_MILLIS} 再试，最多等 {@link #BUSY_WAIT_MILLIS}。
     *
     * @param attempt 写一次，成功返回空串，失败返回 Rust 的错误
     * @return 最后一次的错误；成功为空串，等到时间仍忙为 {@link #BUSY}
     */
    public static String retryWhileBusy(Supplier<String> attempt, Clock clock) {
        long deadline = clock.now() + BUSY_WAIT_MILLIS;
        while (true) {
            String error = attempt.get();
            if (!BUSY.equals(error) || clock.now() >= deadline) return error;
            try {
                clock.sleep(BUSY_RETRY_INTERVAL_MILLIS);
            } catch (InterruptedException interrupted) {
                Thread.currentThread().interrupt();
                return error;
            }
        }
    }

    /** 写入失败时给用户看的话。 */
    public static String failureMessage(String error) {
        if (error == null) error = "";
        if ("word already exists".equals(error)) return "词库里已经有这个词了。";
        if (error.startsWith("invalid dictionary entry")) return "词条不符合要求，请检查编码和权重。";
        return DictionaryCollectionsStore.failureMessage(error);
    }

    /** 删除确认框的正文。 */
    public static String deleteMessage(DictionaryCollectionsStore.Word word, String displayCode) {
        return "「" + word.value() + "」（" + displayCode + "）将被删除，此操作无法撤销。";
    }

    /** 写完后的提示。 */
    public static String doneMessage(Outcome outcome, boolean deleted) {
        String done = deleted ? "已删除" : "已修改";
        return outcome == Outcome.QUEUED ? done + "，键盘下次启动时生效" : done;
    }
}
