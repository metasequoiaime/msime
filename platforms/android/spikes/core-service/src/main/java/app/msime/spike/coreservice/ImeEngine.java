package app.msime.spike.coreservice;

import android.content.Context;
import java.nio.charset.StandardCharsets;

/** The keystroke path: libspike_ime.so calls libmsime_engine.so directly, in both variants. */
final class ImeEngine {
    static {
        System.loadLibrary("spike_ime");
    }

    private ImeEngine() {}

    private static native byte[] nativeOpen(String resources, String userData, String cache, String contentId);
    private static native byte[] nativeKey(int character);
    private static native byte[] nativeBackspace();
    private static native byte[] nativeSelectFirst();

    /** Prepares the quanpin runtime and opens the session; returns the generation directory. */
    static String open(Context context) {
        Spike.userData(context).mkdirs();
        Spike.cache(context).mkdirs();
        return checked(nativeOpen(Spike.resources(context).getAbsolutePath(), Spike.userData(context).getAbsolutePath(), Spike.cache(context).getAbsolutePath(), Spike.CONTENT_ID));
    }

    /** Preedit and first candidate, separated by a newline. */
    static String key(char character) {
        return checked(nativeKey(character));
    }

    static String backspace() {
        return checked(nativeBackspace());
    }

    static String selectFirst() {
        return checked(nativeSelectFirst());
    }

    private static String checked(byte[] reply) {
        String text = new String(reply, StandardCharsets.UTF_8);
        if (text.startsWith("!")) {
            throw new IllegalStateException(text.substring(1));
        }
        return text;
    }
}
