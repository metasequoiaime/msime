package app.msime.android;

import java.util.function.BooleanSupplier;
import java.util.function.Predicate;
import java.util.function.Supplier;

final class VoiceTextOutput {
    @FunctionalInterface
    interface Conversion {
        String convert(String text, boolean traditional, String variant, String language);
    }

    interface Target {
        ImeVoicePreview.Delivery replaceDraft(String recognized, String language);
        boolean canInsert();
        boolean stash(String recognized);
        void committed(String recognized);
    }

    enum Outcome { COMMITTED, REJECTED, STASHED, LOST }

    private final BooleanSupplier traditional;
    private final Supplier<String> variant;
    private final Conversion conversion;
    private final Predicate<String> editor;

    VoiceTextOutput(BooleanSupplier traditional, Supplier<String> variant, Conversion conversion,
                    Predicate<String> editor) {
        this.traditional = traditional;
        this.variant = variant;
        this.conversion = conversion;
        this.editor = editor;
    }

    String shown(String recognized, String language) {
        return conversion.convert(recognized, traditional.getAsBoolean(), variant.get(), language);
    }

    boolean commit(String recognized, String language) {
        return editor.test(shown(recognized, language));
    }

    Outcome deliver(String recognized, String language, Target target) {
        ImeVoicePreview.Delivery draft = target.replaceDraft(recognized, language);
        boolean noDraft = draft == ImeVoicePreview.Delivery.NONE;
        if (draft == ImeVoicePreview.Delivery.POSITION_CHANGED || (noDraft && !target.canInsert()))
            return target.stash(recognized) ? Outcome.STASHED : Outcome.LOST;
        boolean committed = draft == ImeVoicePreview.Delivery.COMMITTED
            || (noDraft && commit(recognized, language));
        if (!committed) return Outcome.REJECTED;
        target.committed(recognized);
        return Outcome.COMMITTED;
    }
}
