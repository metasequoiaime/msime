package app.msime.android;

/**
 * What to tell the user when the shared store refuses a clipboard entry.
 *
 * <p>This used to decide the refusal as well, with its own size arithmetic, and the two answers had
 * drifted apart in three ways. It counted UTF-16 code units where the shared store counts graphemes,
 * so six thousand emoji were refused here and accepted there. It had no control-character check at
 * all, so text the shared store refuses passed this and then failed remotely. And the remote refusal
 * 调用方曾把拒绝原因压成布尔值，导致这两种情况都被显示成「所选容量的记录全部固定」，这同样不准确。
 *
 * <p>So the bounds are gone. {@code crates/client-core/src/clipboard.rs} owns them - trimmed
 * non-blank, one hundred thousand UTF-8 bytes, ten thousand graphemes, no control characters other than
 * newline, carriage return and tab - and the shared entry already names which one failed. What stays
 * here is the wording, which is this host's, and the one question the store cannot answer: whether
 * the system clipboard held any text to offer it in the first place.
 */
public final class ClipboardHistoryPolicy {
    public static final int DEFAULT_LIMIT = 50;
    public static final int[] LIMITS = {50, 100, 200, 500, 1000};
    /** 兼容只需要一个最大值的面板布局代码；实际存储容量来自共享偏好。 */
    public static final int LIMIT = 1000;

    /**
     * Why one save was refused.
     *
     * <p>Apple names each of these to the user, because they ask for different things: shorten the
     * text, or unpin something. A single "could not save" leaves a full history looking broken.
     */
    public enum Rejection { EMPTY, TOO_LONG, FULL }

    /** The shared store's reason for refusing a capture. */
    private static final String REASON_INVALID = "invalid";
    private static final String REASON_FULL = "full";

    private ClipboardHistoryPolicy() {}

    public static boolean isSupportedLimit(int value) {
        for (int limit : LIMITS) if (limit == value) return true;
        return false;
    }

    public static int limit(org.json.JSONObject preferences) {
        int value = NumberPolicy.strictInt(
            preferences == null ? null : preferences.opt("clipboard_history_limit"), DEFAULT_LIMIT);
        return isSupportedLimit(value) ? value : DEFAULT_LIMIT;
    }

    /**
     * Whether there is text here at all to hand the shared store.
     *
     * <p>Deliberately only this. Length and character rules belong to the shared store, and asking
     * them twice is what let the two answers diverge.
     */
    public static boolean hasText(String text) {
        return TextPolicy.hasText(text);
    }

    public static long timestampValue(Object raw) {
        long timestamp = NumberPolicy.strictLong(raw, 0);
        return timestamp < 0 ? 0 : timestamp;
    }

    /** The shared store's `reason` turned into the refusal this host words. */
    public static Rejection rejectionFor(String reason) {
        if (REASON_FULL.equals(reason)) return Rejection.FULL;
        if (REASON_INVALID.equals(reason)) return Rejection.TOO_LONG;
        // A reason this host does not recognise is still a refusal, and the text is the thing the
        // user can act on; naming the pinned-history case for it would be a guess.
        return Rejection.TOO_LONG;
    }

    /**
     * 编辑一条历史的结果（#5971）。
     *
     * <p>{@link #SAVED} 和 {@link #MERGED} 都算存好了，后者是改成了另一条已有的文字、两条合并成了一条，要说出来，否则用户会以为少了一条。
     */
    public enum EditResult { SAVED, MERGED, NOT_FOUND, INVALID }

    /** 共享存储没改时给的 `reason`。 */
    private static final String REASON_NOT_FOUND = "not_found";

    /** 共享存储拒绝编辑的原因换成结果：旧条目不在了是 {@link EditResult#NOT_FOUND}，其余（`invalid` 或不认识的原因）都按新文字不能保存说，那是用户能改的。 */
    public static EditResult editRejection(String reason) {
        return REASON_NOT_FOUND.equals(reason) ? EditResult.NOT_FOUND : EditResult.INVALID;
    }

    /** 编辑之后对用户说的话。 */
    public static String editMessage(EditResult result) {
        if (result == null) throw new IllegalArgumentException("No clipboard edit result");
        return switch (result) {
            case SAVED -> "已保存";
            case MERGED -> "已保存，和已有的相同记录合并成了一条";
            case NOT_FOUND -> "这条记录已经不在剪贴板历史里了，可能已被删除或清空";
            case INVALID -> message(Rejection.TOO_LONG);
        };
    }

    /** 键盘打开应用里的编辑页时用的页面名（`PageId` 的枚举名）；键盘进程不能引用 `home/` 的类，所以写成字符串。 */
    public static final String EDIT_PAGE = "CLIPBOARD_EDIT";
    /** 编辑页参数里那一条的令牌，不是文字本身。 */
    public static final String EDIT_ENTRY_ARG = "entry";
    /**
     * boolean 参数：编辑页、剪贴板历史页（#5973）做完之后回到原来的应用（`moveTaskToBack`）。
     *
     * <p>键盘只在当前输入框属于别的应用时带上它（{@link #returnsToCaller}）。光看深链的外部标记不够：键盘的深链在用户正在水杉自己的输入框里打字时也走同一条路，这时回到「原来的应用」就是把水杉自己送到后台。
     */
    public static final String RETURN_TO_CALLER_ARG = "return_to_caller";

    /** 键盘打开编辑页或剪贴板历史页时要不要带 {@link #RETURN_TO_CALLER_ARG}：当前输入框属于别的应用才带。读不到输入框的包名时照样带，和这个参数出现之前的做法一样。 */
    public static boolean returnsToCaller(String editorPackage, String ownPackage) {
        return editorPackage == null || !editorPackage.equals(ownPackage);
    }

    /** What to tell the user, naming the action that would let the save succeed. */
    public static String message(Rejection rejection) {
        return message(rejection, DEFAULT_LIMIT);
    }

    public static String message(Rejection rejection, int limit) {
        if (rejection == null) throw new IllegalArgumentException("No clipboard rejection");
        return switch (rejection) {
            // Android has no paste permission prompt, so the Apple wording drops that clause.
            case EMPTY -> "剪贴板中没有可保存的文本";
            case TOO_LONG -> "这段文本无法保存，请缩短或去掉其中的控制字符后重试";
            case FULL -> limit + " 条历史均已固定，请先取消固定或删除一条";
        };
    }

    /**
     * 剪贴板历史此刻收不到新内容的原因。
     *
     * <p>这三种情况都读得到系统剪贴板，只是故意不记：面板原来把它们画成一片空，看上去和「复制了却没反应」一样，用户找不到是哪一个开关在拦。按用户能动手的先后命名：键盘上的无痕输入在最前，其次是这个输入框自己的属性。
     */
    public enum Silence { NONE, INCOGNITO, PRIVATE_EDITOR, NO_LEARNING }

    /** 当前键盘与输入框状态下剪贴板历史为什么收不到新内容；只看会让 {@code ImePrivacyGate} 拒绝记录的那三种情况。 */
    public static Silence silence(boolean incognito, int inputType, int imeOptions) {
        if (incognito) return Silence.INCOGNITO;
        if (EditorPolicy.password(inputType)) return Silence.PRIVATE_EDITOR;
        if (!EditorPolicy.allowLearning(imeOptions)) return Silence.NO_LEARNING;
        return Silence.NONE;
    }

    /** 没有内容的剪贴板面板上要说的话：说清是哪一个原因，以及用户关掉它之后会怎样。{@link Silence#NONE} 没有话说。 */
    public static String silenceMessage(Silence silence) {
        if (silence == null) throw new IllegalArgumentException("No clipboard silence to explain");
        return switch (silence) {
            case NONE -> throw new IllegalArgumentException("No clipboard silence to explain");
            case INCOGNITO -> "无痕输入开着，复制的内容不会记进剪贴板历史\n关掉无痕输入后才会记录";
            case PRIVATE_EDITOR -> "密码输入框里不保存剪贴板历史\n换到普通输入框复制就会记下来";
            case NO_LEARNING -> "这个输入框要求不记录输入内容，不保存剪贴板历史\n换到别的输入框复制就会记下来";
        };
    }
}
