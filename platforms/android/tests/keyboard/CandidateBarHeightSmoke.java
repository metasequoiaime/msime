import app.msime.android.PanelGeometry;
import app.msime.android.ToolbarSizePolicy;

public final class CandidateBarHeightSmoke {
    private static void equal(int actual, int expected, String message) {
        if (actual != expected) throw new AssertionError(message + ": expected " + expected + ", got " + actual);
    }

    private static void check(boolean value, String message) {
        if (!value) throw new AssertionError(message);
    }

    private static PanelGeometry.TopBandInputs band(int readingRow, int line, int toolbar, boolean composing) {
        return new PanelGeometry.TopBandInputs(readingRow, readingRow > 0 && composing, line, 32, toolbar,
            !composing, composing);
    }

    private static PanelGeometry.BandFloor floor(int candidateScalePercent) {
        return PanelGeometry.BandFloor.of(candidateScalePercent, 1f, 0);
    }

    private static PanelGeometry.LineRaise raise(int percent) {
        return PanelGeometry.LineRaise.of(percent, 1000, 1f);
    }

    public static void main(String[] args) {
        raisedRow();
        customToolbar();
        sameHeightIdleAndComposing();
        windowCap();
        englishKeepsTheEntryKeyboardHeight();
        lineButtons();
        toolbarPreview();
        System.out.println("CandidateBarHeightSmoke ok");
    }

    private static void raisedRow() {
        PanelGeometry.TopBandInputs idle = band(0, 32, 0, false);
        PanelGeometry.TopBand b = PanelGeometry.topBand(idle, floor(100), raise(150));
        equal(b.candidateLine(), 63, "26-key line raised from the drawn 42");
        equal(b.idleRow(), 63, "toolbar row follows");
        equal(b.iconRow(), 42, "icons keep their size");
        equal(b.designRow(), 42, "design row is not raised");
        equal(PanelGeometry.topBand(idle, floor(100), raise(200)).candidateLine(), 84, "200% doubles the row");
        equal(PanelGeometry.topBand(idle, floor(100), raise(105)).candidateLine(), 44, "5% step rounds");

        b = PanelGeometry.topBand(band(14, 32, 0, true), floor(100), raise(200));
        equal(b.candidateLine(), 64, "14-key candidate line");
        equal(b.readingRow(), 14, "reading row is not raised");
        equal(b.composing(), 78, "14-key band");
        equal(b.idleRow(), 64, "shown reading row is taken out of the idle row");
        equal(b.iconRow(), 32, "14-key icons keep their size");

        equal(PanelGeometry.topBand(idle, floor(200), raise(125)).candidateLine(), 105, "multiplies with bar size");
        b = PanelGeometry.topBand(band(0, 16, 0, false), floor(50), raise(200));
        equal(b.candidateLine(), 42, "small bar raised");
        equal(b.iconRow(), 21, "small bar icons stay small");
        equal(PanelGeometry.topBand(band(0, 100, 0, true), floor(100), raise(105)).candidateLine(), 105,
            "tall glosses grow, never shrink");
    }

    private static void customToolbar() {
        PanelGeometry.TopBandInputs idle = band(0, 32, 56, false);
        PanelGeometry.TopBandInputs composing = band(0, 32, 56, true);
        PanelGeometry.TopBand b = PanelGeometry.topBand(composing, floor(100), raise(120));
        equal(b.candidateLine(), 50, "raised line below the toolbar");
        equal(b.spacer(), 6, "shorter composing side gets the spacer");
        equal(b.idleRow(), 56, "toolbar height stays");
        b = PanelGeometry.topBand(idle, floor(100), raise(200));
        equal(b.candidateLine(), 84, "raised line above the toolbar");
        equal(b.idleRow(), 84, "idle row matches");
        equal(b.spacer(), 0, "no spacer on the taller side");
    }

    private static void sameHeightIdleAndComposing() {
        for (int reading : new int[] {0, 14})
            for (int line : new int[] {16, 32, 56})
                for (int toolbar : new int[] {0, 44, 84})
                    for (int percent = 100; percent <= 200; percent += 5) {
                        PanelGeometry.TopBandInputs idle = new PanelGeometry.TopBandInputs(reading, false, line, 32,
                            toolbar, true, false);
                        PanelGeometry.TopBandInputs composing = new PanelGeometry.TopBandInputs(reading, reading > 0,
                            line, 32, toolbar, false, true);
                        int before = PanelGeometry.topBand(idle, floor(100), raise(percent)).height(idle);
                        int after = PanelGeometry.topBand(composing, floor(100), raise(percent)).height(composing);
                        equal(after, before, "no jump at " + percent + "% " + reading + "/" + line + "/" + toolbar);
                    }
    }

    private static void windowCap() {
        PanelGeometry.TopBandInputs idle = band(0, 64, 0, false);
        equal(PanelGeometry.topBand(idle, floor(200), PanelGeometry.LineRaise.of(200, 360, 1f)).candidateLine(), 145,
            "short window caps the added height at 17%");
        equal(PanelGeometry.topBand(idle, floor(200), PanelGeometry.LineRaise.of(200, 0, 1f)).candidateLine(), 168,
            "unknown window does not cap");
        equal(PanelGeometry.LineRaise.of(200, 400, 2.75f).extra(500), 187, "cap is in pixels");
        equal(PanelGeometry.LineRaise.of(150, 800, 1f).extra(42), 21, "portrait phone is not capped");
        equal(PanelGeometry.LineRaise.NONE.extra(42), 0, "no raise");
    }

    private static void englishKeepsTheEntryKeyboardHeight() {
        for (int entry : new int[] {14, 30})
            for (int line : new int[] {16, 32, 56})
                for (int scale : new int[] {50, 100, 200})
                    for (int toolbar : new int[] {0, 56, 84})
                        for (int percent = 100; percent <= 200; percent += 5) {
                            PanelGeometry.BandFloor chinese = PanelGeometry.BandFloor.of(scale, 1f, 0);
                            PanelGeometry.BandFloor english = PanelGeometry.BandFloor.of(scale, 1f, entry);
                            PanelGeometry.TopBandInputs from = new PanelGeometry.TopBandInputs(entry, true, line, 32,
                                toolbar, false, true);
                            int expected = PanelGeometry.topBand(from, chinese, raise(percent)).height(from);
                            for (PanelGeometry.TopBandInputs in : new PanelGeometry.TopBandInputs[] {
                                    new PanelGeometry.TopBandInputs(0, false, line, 32, toolbar, true, false),
                                    new PanelGeometry.TopBandInputs(0, false, line, 32, toolbar, false, true),
                                    new PanelGeometry.TopBandInputs(entry, true, line, 32, toolbar, true, false),
                                    new PanelGeometry.TopBandInputs(entry, true, line, 32, toolbar, false, true)})
                                equal(PanelGeometry.topBand(in, english, raise(percent)).height(in), expected,
                                    "Chinese/English at " + percent + "% entry " + entry + " label "
                                        + in.readingRow() + " line " + line + " scale " + scale + " toolbar " + toolbar);
                        }
    }

    private static void lineButtons() {
        equal(PanelGeometry.lineButtonPx(100, 32, 40, 42), 32, "default buttons keep the strip height");
        equal(PanelGeometry.lineButtonPx(100, 56, 40, 56), 40, "default buttons stop at their design size");
        equal(PanelGeometry.lineButtonPx(105, 32, 40, 44), 44, "raised buttons fill the row");
        equal(PanelGeometry.lineButtonPx(200, 32, 40, 84), 84, "raised buttons fill the row");
    }

    private static void toolbarPreview() {
        equal(ToolbarSizePolicy.previewRaiseDp(0, 46, 14), 14, "following toolbar grows with the row");
        equal(ToolbarSizePolicy.previewRaiseDp(56, 46, 5), 0, "taller custom toolbar does not move");
        equal(ToolbarSizePolicy.previewRaiseDp(56, 46, 14), 4, "only the part above the custom toolbar");
        equal(ToolbarSizePolicy.previewRaiseDp(44, 46, 0), 0, "default height adds nothing");
        equal(ToolbarSizePolicy.previewRaiseDp(84, 46, 46), 8, "tall custom toolbar");
    }
}
