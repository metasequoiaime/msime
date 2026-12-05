import app.msime.android.DictionaryCollectionsStore;
import app.msime.android.LexiconEntryPolicy;
import java.util.ArrayDeque;
import java.util.Deque;
import java.util.List;

public final class LexiconEntryPolicySmoke {
    static void check(boolean condition, String what) { if (!condition) throw new AssertionError(what); }

    static final class FakeClock implements LexiconEntryPolicy.Clock {
        long now;
        int sleeps;
        @Override public long now() { return now; }
        @Override public void sleep(long millis) { now += millis; sleeps++; }
    }

    public static void main(String[] args) {
        DictionaryCollectionsStore.Word mine = new DictionaryCollectionsStore.Word("pinyin", "shui'shan", "水杉", 10000, "user");
        DictionaryCollectionsStore.Word shipped = new DictionaryCollectionsStore.Word("pinyin", "ni'hao", "你好", 705916, "bundled");
        DictionaryCollectionsStore.Word cantonese = new DictionaryCollectionsStore.Word("cantonese", "nei hou", "你好", 100000, "user");

        check(LexiconEntryPolicy.editable(mine) && !LexiconEntryPolicy.editable(shipped), "only user rows are editable");
        check(!LexiconEntryPolicy.editable(new DictionaryCollectionsStore.Word("pinyin", "a", "啊", 1, "")), "unknown source is read-only");

        // 权重：范围内的整数，首尾空白可以有。
        check(LexiconEntryPolicy.weight("1") == 1L, "lowest weight");
        check(LexiconEntryPolicy.weight(" 100000000 ") == 100_000_000L, "highest weight");
        check(LexiconEntryPolicy.weight("0") == null, "zero weight");
        check(LexiconEntryPolicy.weight("100000001") == null, "weight above range");
        check(LexiconEntryPolicy.weight("-5") == null, "negative weight");
        check(LexiconEntryPolicy.weight("12a") == null, "not a number");
        check(LexiconEntryPolicy.weight("") == null && LexiconEntryPolicy.weight(null) == null, "empty weight");
        check(LexiconEntryPolicy.weight("99999999999") == null, "too long");

        // 自己的词：词、编码、权重都能改。
        DictionaryCollectionsStore.Word edited = LexiconEntryPolicy.replacement(mine, " 水杉树 ", "shui'shan'shu", "20");
        check(edited != null && edited.value().equals("水杉树") && edited.key().equals("shui'shan'shu")
            && edited.weight() == 20 && edited.source().equals("user"), "user replacement");
        check(LexiconEntryPolicy.changed(mine, edited), "user edit is a change");
        check(LexiconEntryPolicy.replacement(mine, "", "shui'shan", "20") == null, "empty word");
        check(LexiconEntryPolicy.replacement(mine, "水杉", "", "20") == null, "empty code");
        check(LexiconEntryPolicy.replacement(mine, "水杉", "Shui", "20") == null, "invalid pinyin");
        check(LexiconEntryPolicy.replacement(mine, "水杉", "shui'shan", "0") == null, "invalid weight");
        DictionaryCollectionsStore.Word same = LexiconEntryPolicy.replacement(mine, "水杉", "shui'shan", "10000");
        check(same != null && !LexiconEntryPolicy.changed(mine, same), "unchanged edit");
        check(!LexiconEntryPolicy.changed(new DictionaryCollectionsStore.Word("pinyin", "shui’shan", "水杉", 10000, "user"), same),
            "display apostrophe is not a change");

        // 粤拼按粤拼的规则查。
        check(LexiconEntryPolicy.replacement(cantonese, "你好", "nei5 hou2", "100000") != null, "cantonese code");
        check(LexiconEntryPolicy.replacement(cantonese, "你好", "ni'hao", "100000") == null, "pinyin is not cantonese");

        // 随词库安装和学到的词只读：不给替换。
        check(LexiconEntryPolicy.replacement(shipped, "你好", "ni'hao", "5") == null, "bundled row is read-only");

        // 忙时重试：放开就成功；一直忙就在时限内放弃；别的错误不重试。
        FakeClock clock = new FakeClock();
        Deque<String> replies = new ArrayDeque<>(List.of(LexiconEntryPolicy.BUSY, LexiconEntryPolicy.BUSY, ""));
        check(LexiconEntryPolicy.retryWhileBusy(replies::poll, clock).isEmpty(), "succeeds once released");
        check(clock.sleeps == 2, "retried twice");

        FakeClock stuck = new FakeClock();
        int[] attempts = {0};
        String error = LexiconEntryPolicy.retryWhileBusy(() -> { attempts[0]++; return LexiconEntryPolicy.BUSY; }, stuck);
        check(LexiconEntryPolicy.BUSY.equals(error), "gives up busy");
        check(stuck.now >= LexiconEntryPolicy.BUSY_WAIT_MILLIS
            && stuck.now < LexiconEntryPolicy.BUSY_WAIT_MILLIS + LexiconEntryPolicy.BUSY_RETRY_INTERVAL_MILLIS, "waits about the limit");
        check(attempts[0] == stuck.sleeps + 1, "one attempt per wait plus the first");

        FakeClock other = new FakeClock();
        check("word already exists".equals(LexiconEntryPolicy.retryWhileBusy(() -> "word already exists", other))
            && other.sleeps == 0, "other errors return at once");

        // 错误和提示。
        check(LexiconEntryPolicy.failureMessage("word already exists").contains("已经有"), "duplicate message");
        check(LexiconEntryPolicy.failureMessage("invalid dictionary entry: code contains characters").contains("编码"), "invalid message");
        check(LexiconEntryPolicy.failureMessage("something else").equals(DictionaryCollectionsStore.failureMessage("")),
            "unknown error is generic");
        check(LexiconEntryPolicy.deleteMessage(mine, "shui’shan").equals("「水杉」（shui’shan）将被删除，此操作无法撤销。"), "delete message");
        check(LexiconEntryPolicy.doneMessage(LexiconEntryPolicy.Outcome.APPLIED, true).equals("已删除"), "applied delete");
        check(LexiconEntryPolicy.doneMessage(LexiconEntryPolicy.Outcome.QUEUED, false).equals("已修改，键盘下次启动时生效"), "queued edit");
    }
}
