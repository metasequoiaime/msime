import app.msime.android.policy.DoubleSpacePeriodPolicy;

public final class DoubleSpacePeriodPolicySmoke {
    public static void main(String[] args) {
        long now = 10_000L;
        check(!DoubleSpacePeriodPolicy.matches(false, now, now - 1), "disabled setting does not arm");
        check(!DoubleSpacePeriodPolicy.matches(true, now, 0), "first space does not arm");
        check(DoubleSpacePeriodPolicy.replacement(true, now, now - 100, true, false).equals("。"),
            "Chinese double space becomes a full stop");
        check(DoubleSpacePeriodPolicy.replacement(true, now, now - 100, true, true).equals(". "),
            "English double space becomes period and space");
        check(DoubleSpacePeriodPolicy.replacement(true, now, now - 100, false, false) == null,
            "a moved cursor or non-space predecessor does not delete text");
        check(DoubleSpacePeriodPolicy.replacement(true, now, now - 100, false, true) == null,
            "a full-width space is not treated as the first tap");
        check(DoubleSpacePeriodPolicy.matches(true, now, now - 500), "boundary is included");
        check(!DoubleSpacePeriodPolicy.matches(true, now, now - 501), "late second tap does not arm");
        check(!DoubleSpacePeriodPolicy.matches(true, now - 1, now), "clock rollback does not arm");
        System.out.println("double space period policy smoke passed");
    }

    private static void check(boolean value, String message) {
        if (!value) throw new AssertionError(message);
    }
}
