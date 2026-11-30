package app.msime.android.home;

import java.util.ArrayList;
import java.util.Collection;
import java.util.HashMap;
import java.util.LinkedHashSet;
import java.util.List;
import java.util.Map;
import java.util.Set;

/**
 * What one NSGo settings client declared to the Rust core through the calls {@link NsgoHostHandlers} forwards: the host ops it serves (host.serve) and the preference watches it started (events.watch). The core lives as long as the process and keeps both, while the Go process ends with its activity and may be killed before its own withdrawal leaves, so {@link #close} hands back what the host withdraws for it.
 *
 * <p>An op is a name in the core, not a client's: two open NSGo settings activities serve the same ops, and the core forgets an op at its first host.unserve. So the ops are counted across every ledger of a process in one {@link Served}, and only the last ledger holding an op withdraws it. Watches are ids the core handed this client and are never shared.
 *
 * <p>Pure Java, so check-host runs NsgoHostLedgerSmoke on it. Thread safe: the calls finish on a pool.
 */
public final class NsgoHostLedger {
    /** The host ops the ledgers of one process hold, by how many ledgers hold each. */
    public static final class Served {
        private final Map<String, Integer> holders = new HashMap<>();

        /** How many ledgers hold op. */
        public synchronized int holders(String op) {
            return holders.getOrDefault(op, 0);
        }

        synchronized void hold(String op) {
            holders.merge(op, 1, Integer::sum);
        }

        synchronized boolean held(String op) {
            return holders.containsKey(op);
        }

        /** Releases one hold on each op and returns the ops no ledger holds any more. */
        synchronized List<String> release(Collection<String> ops) {
            List<String> free = new ArrayList<>();
            for (String op : ops) {
                Integer count = holders.get(op);
                if (count == null) continue;
                if (count <= 1) {
                    holders.remove(op);
                    free.add(op);
                } else {
                    holders.put(op, count - 1);
                }
            }
            return free;
        }
    }

    /** The ops of this process's NSGo settings. */
    public static final Served PROCESS = new Served();

    /** What the host withdraws for a closed client: the ops no other ledger holds, for host.unserve, and the watches, for events.unwatch. */
    public record Teardown(List<String> unserve, List<Long> unwatch) {}

    private final Served served;
    private boolean closed;
    private final Set<String> ops = new LinkedHashSet<>();
    private final Set<Long> watches = new LinkedHashSet<>();

    public NsgoHostLedger(Served served) {
        this.served = served;
    }

    public synchronized boolean closed() {
        return closed;
    }

    /**
     * host.serve declared ops and the core accepted them. While the client is open, each op this ledger did not hold yet takes a hold; after {@link #close} (a call that was already running as the activity ended) nothing is kept.
     *
     * @return the ops to withdraw at once: those declared after close that no ledger holds
     */
    public synchronized List<String> served(List<String> declared) {
        List<String> late = new ArrayList<>();
        for (String op : declared) {
            if (!closed) {
                if (ops.add(op)) served.hold(op);
            } else if (!served.held(op)) {
                late.add(op);
            }
        }
        return late;
    }

    /**
     * events.watch started watch. While the client is open the ledger keeps it; after {@link #close} it is not kept.
     *
     * @return whether to withdraw it at once, because it landed after close
     */
    public synchronized boolean watched(long watch) {
        if (watch <= 0) return false;
        if (closed) return true;
        watches.add(watch);
        return false;
    }

    /** The client withdrew watch with events.unwatch. */
    public synchronized void unwatched(long watch) {
        watches.remove(watch);
    }

    /**
     * The client's own host.unserve asked to withdraw ops. The ops this ledger held are released, and only those no other ledger still holds reach the core; an op this ledger never held passes through unless another ledger holds it, so the client's withdrawal means what it says without taking an op from another open client.
     *
     * @return the ops to forward to the core, empty when the core need not be asked
     */
    public synchronized List<String> unserve(List<String> asked) {
        List<String> withdraw = new ArrayList<>();
        List<String> mine = new ArrayList<>();
        for (String op : asked) {
            if (ops.remove(op)) mine.add(op);
            else if (!served.held(op)) withdraw.add(op);
        }
        withdraw.addAll(served.release(mine));
        return withdraw;
    }

    /**
     * Ends the client: no further declaration is kept, and the ops only this ledger still held and every watch it kept go to the caller to withdraw.
     *
     * @return what to withdraw, or null when the ledger was already closed
     */
    public synchronized Teardown close() {
        if (closed) return null;
        closed = true;
        List<String> unserve = served.release(ops);
        ops.clear();
        List<Long> unwatch = new ArrayList<>(watches);
        watches.clear();
        return new Teardown(unserve, unwatch);
    }
}
