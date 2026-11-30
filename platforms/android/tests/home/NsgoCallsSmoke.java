import app.msime.android.home.NsgoCalls;
import java.util.ArrayList;
import java.util.List;
import java.util.concurrent.Executor;
import java.util.concurrent.RejectedExecutionException;

/**
 * Every msime.call of the NSGo settings is answered exactly once (NsgoCalls), whatever happens on the way: the Go side otherwise waits out its 120 s deadline holding one of NSGo's 1024 call slots. NsgoHostHandlers' body (JNI into the core, org.json) needs the device; here the body is a stand-in.
 */
public final class NsgoCallsSmoke {
    public static void main(String[] arguments) {
        Recorder ok = new Recorder();
        check("{\"ok\":true}".equals(NsgoCalls.answer("settings.load_preferences", () -> "{\"ok\":true}", ok)), "the envelope is returned");
        check(ok.answers.equals(List.of("resolve {\"ok\":true}")), "an envelope resolves once");

        Recorder refused = new Recorder();
        check(NsgoCalls.answer("host.serve", () -> { throw new NsgoCalls.Refusal(NsgoCalls.CLOSED); }, refused) == null, "a refusal returns nothing");
        check(refused.answers.equals(List.of("reject " + NsgoCalls.CLOSED)) && refused.failures.isEmpty(), "a refusal rejects once with its message and is not a failure");

        Recorder thrown = new Recorder();
        check(NsgoCalls.answer("events.poll", () -> { throw new IllegalStateException("boom"); }, thrown) == null, "a failure returns nothing");
        check(thrown.answers.size() == 1 && thrown.answers.get(0).startsWith("reject msime.call events.poll failed in the host: ")
            && thrown.answers.get(0).contains("boom"), "a Java exception rejects once and says why");
        check(thrown.failures.equals(List.of("events.poll")), "a failure is reported for the log before the rejection");

        Recorder unlinked = new Recorder();
        NsgoCalls.answer("settings.save_preferences", () -> { throw new UnsatisfiedLinkError("callRaw"); }, unlinked);
        check(unlinked.answers.size() == 1 && unlinked.answers.get(0).contains("UnsatisfiedLinkError"), "a missing JNI symbol rejects once");

        Recorder empty = new Recorder();
        NsgoCalls.answer("account.profile", () -> null, empty);
        check(empty.answers.equals(List.of("reject msime.call account.profile ended without an answer")), "no envelope rejects once");

        // An error that is neither a runtime exception nor a linkage error still leaves the call answered before it propagates.
        Recorder fatal = new Recorder();
        try {
            NsgoCalls.answer("dictionary.import", () -> { throw new StackOverflowError(); }, fatal);
            throw new AssertionError("the error must propagate");
        } catch (StackOverflowError expected) {
            check(fatal.answers.equals(List.of("reject msime.call dictionary.import ended without an answer")), "a fatal error still rejects once");
        }

        // The pool: a task it takes answers itself; a submission the closing pool refuses is rejected at once.
        Recorder submitted = new Recorder();
        List<Runnable> queued = new ArrayList<>();
        NsgoCalls.submit(queued::add, () -> NsgoCalls.answer("a", () -> "{}", submitted), submitted);
        check(submitted.answers.isEmpty() && queued.size() == 1, "a taken task answers when it runs");
        queued.get(0).run();
        check(submitted.answers.equals(List.of("resolve {}")), "and then once");

        Recorder closing = new Recorder();
        Executor shutDown = task -> { throw new RejectedExecutionException("shut down"); };
        NsgoCalls.submit(shutDown, () -> closing.resolve("{}"), closing);
        check(closing.answers.equals(List.of("reject " + NsgoCalls.CLOSED)), "a refused submission rejects once");
        System.out.println("NsgoCallsSmoke passed");
    }

    private static final class Recorder implements NsgoCalls.Answer {
        final List<String> answers = new ArrayList<>();
        final List<String> failures = new ArrayList<>();

        @Override public void resolve(String envelope) { answers.add("resolve " + envelope); }

        @Override public void reject(String message) { answers.add("reject " + message); }

        @Override public void failed(String method, Throwable error) { failures.add(method); }
    }

    private static void check(boolean condition, String message) {
        if (!condition) throw new AssertionError(message);
    }
}
