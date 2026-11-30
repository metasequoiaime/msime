package app.msime.android.home;

import java.util.concurrent.Executor;
import java.util.concurrent.RejectedExecutionException;

/**
 * How {@link NsgoHostHandlers} answers a msime.call: exactly once, whatever happens on the way. The Go side waits for every call until its 120 s deadline and holds one of NSGo's 1024 call slots meanwhile, so a Java exception, a failed JNI load or a submission the closing pool refuses must still send it a rejection.
 *
 * <p>Pure Java, so check-host runs NsgoCallsSmoke on it.
 */
public final class NsgoCalls {
    private NsgoCalls() {}

    /** The message of a call the closing host no longer takes. */
    public static final String CLOSED = "the NSGo settings host has closed";

    /** Where a call's answer goes: NsgoView's HostReply in the app. */
    public interface Answer {
        void resolve(String envelope);

        void reject(String message);

        /** The call failed with error before its rejection is sent, for the log. */
        default void failed(String method, Throwable error) {}
    }

    /** A forwarded call: the core's envelope, or null for no answer. */
    public interface Body {
        String run();
    }

    /** A refusal the host answers with its own message rather than as a failure. */
    public static final class Refusal extends RuntimeException {
        private static final long serialVersionUID = 1L;

        public Refusal(String message) {
            super(message);
        }
    }

    /** Hands task to executor, rejecting the call at once with {@link #CLOSED} when the executor refuses it. */
    public static void submit(Executor executor, Runnable task, Answer answer) {
        try {
            executor.execute(task);
        } catch (RejectedExecutionException closing) {
            answer.reject(CLOSED);
        }
    }

    /**
     * Runs body and answers the call exactly once, from a finally block: with the envelope it returned, with a {@link Refusal}'s message, with the failure of a runtime exception or a linkage error (a missing JNI symbol), or, when body returned null or another error escapes, with a rejection saying the call ended without an answer.
     *
     * @return the envelope the call was resolved with, null when it was rejected
     */
    public static String answer(String method, Body body, Answer answer) {
        String envelope = null;
        String failure = "msime.call " + method + " ended without an answer";
        try {
            envelope = body.run();
        } catch (Refusal refused) {
            failure = refused.getMessage();
        } catch (RuntimeException | LinkageError error) {
            failure = "msime.call " + method + " failed in the host: " + error;
            answer.failed(method, error);
        } finally {
            if (envelope != null) answer.resolve(envelope);
            else answer.reject(failure);
        }
        return envelope;
    }
}
