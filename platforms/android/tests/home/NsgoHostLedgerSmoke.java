import app.msime.android.home.NsgoHostLedger;
import app.msime.android.home.NsgoHostLedger.Served;
import app.msime.android.home.NsgoHostLedger.Teardown;
import java.util.List;

/**
 * What an NSGo settings client declared to the core and who withdraws it (NsgoHostLedger): the host ops counted across every open client of the process, so closing one activity never withdraws an op another still serves, and the watches each client started. The JSON around it and the calls into the core are NsgoHostHandlers' and need the device.
 */
public final class NsgoHostLedgerSmoke {
    public static void main(String[] arguments) {
        closingOneClientKeepsTheOpsAnotherServes();
        theClientsOwnWithdrawalReachesTheCoreOnlyForTheLastHolder();
        declarationsAfterCloseAreWithdrawnAtOnce();
        watchesAreTheClientsOwn();
        System.out.println("NsgoHostLedgerSmoke passed");
    }

    /** Two open activities serve the same op; the first to end leaves it, the last withdraws it. */
    private static void closingOneClientKeepsTheOpsAnotherServes() {
        Served served = new Served();
        NsgoHostLedger first = new NsgoHostLedger(served);
        NsgoHostLedger second = new NsgoHostLedger(served);
        check(first.served(List.of("open_url", "pick_files")).isEmpty(), "an open client keeps what it serves");
        check(second.served(List.of("open_url")).isEmpty(), "a second client serves the same op");
        check(first.served(List.of("open_url")).isEmpty() && served.holders("open_url") == 2, "serving an op again takes no second hold");

        Teardown firstEnds = first.close();
        check(firstEnds != null && firstEnds.unserve().equals(List.of("pick_files")), "the op only the first held is withdrawn, the shared one is not");
        check(served.holders("open_url") == 1 && served.holders("pick_files") == 0, "the first client's holds are released");
        check(first.close() == null, "closing twice withdraws nothing");

        Teardown secondEnds = second.close();
        check(secondEnds != null && secondEnds.unserve().equals(List.of("open_url")), "the last holder withdraws the shared op");
        check(served.holders("open_url") == 0, "no hold is left");
    }

    /** The Go client's own host.unserve: its ops pass through unless another client holds them; ops it never held pass through when nobody holds them. */
    private static void theClientsOwnWithdrawalReachesTheCoreOnlyForTheLastHolder() {
        Served served = new Served();
        NsgoHostLedger mine = new NsgoHostLedger(served);
        NsgoHostLedger other = new NsgoHostLedger(served);
        mine.served(List.of("open_url", "pick_files"));
        other.served(List.of("open_url"));
        check(mine.unserve(List.of("open_url", "pick_files", "never_served")).equals(List.of("never_served", "pick_files")),
            "only the ops no other client holds reach the core");
        check(served.holders("open_url") == 1, "the other client still holds the shared op");
        check(!other.unserve(List.of("pick_files")).isEmpty(), "an op nobody holds any more passes through");
        check(mine.close().unserve().isEmpty(), "a client that withdrew everything leaves nothing to withdraw");
        check(other.close().unserve().equals(List.of("open_url")), "the remaining holder withdraws on close");
    }

    /** A host.serve or events.watch still running as the activity ends lands after close and is withdrawn at once, unless another client holds the op. */
    private static void declarationsAfterCloseAreWithdrawnAtOnce() {
        Served served = new Served();
        NsgoHostLedger closing = new NsgoHostLedger(served);
        NsgoHostLedger open = new NsgoHostLedger(served);
        open.served(List.of("open_url"));
        check(closing.close() != null && closing.closed(), "closed");
        check(closing.served(List.of("open_url", "pick_files")).equals(List.of("pick_files")),
            "a late declaration is withdrawn, except an op another client serves");
        check(served.holders("pick_files") == 0 && served.holders("open_url") == 1, "a closed client takes no hold");
        check(closing.watched(7), "a watch that lands after close is withdrawn at once");
    }

    private static void watchesAreTheClientsOwn() {
        NsgoHostLedger ledger = new NsgoHostLedger(new Served());
        check(!ledger.watched(3) && !ledger.watched(4) && !ledger.watched(5), "an open client keeps its watches");
        check(!ledger.watched(0) && !ledger.watched(-1), "no watch id is not a watch");
        ledger.unwatched(4);
        ledger.unwatched(99);
        check(ledger.close().unwatch().equals(List.of(3L, 5L)), "close withdraws the watches the client did not withdraw itself");
    }

    private static void check(boolean condition, String message) {
        if (!condition) throw new AssertionError(message);
    }
}
