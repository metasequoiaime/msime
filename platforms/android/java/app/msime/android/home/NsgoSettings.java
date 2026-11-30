package app.msime.android.home;

import android.app.Activity;
import android.content.Context;
import android.content.Intent;
import android.content.SharedPreferences;
import android.os.Bundle;
import androidx.annotation.Nullable;
import app.msime.android.HostDeepLink;
import java.io.File;

/**
 * The Java pages' side of the NSGo settings (design 2026-11-15-nsgo-settings-migration.md section 3), an internal experiment behind 开发者选项 › 新版设置, off by default: the switch, whether this APK carries them, and the intents in and out of NsgoSettingsActivity.
 *
 * <p>Only an APK Gradle built with the NSGo settings carries them (platforms/android/gradle-app/app/build.gradle.kts, nsgoEnabled): it compiles NsgoSettingsActivity and NsgoHostHandlers, which need the AAR's classes.jar, enables their manifest entries and packages libnsgo.so, and every other APK leaves libnsgo.so out. So this class names the activity by class name rather than by class, and {@link #available} finding libnsgo.so is what says the activity is there.
 */
public final class NsgoSettings {
    private NsgoSettings() {}

    /** The route to open, `settings` or `settings:<page>`. */
    static final String EXTRA_ROUTE = "app.msime.android.nsgo.ROUTE";
    /** A deep link argument marking a page the NSGo settings handed back: HomeActivity opens it in Java instead of sending it there again. */
    static final String ARG_LEGACY = "nsgo_legacy";
    private static final String ACTIVITY = "app.msime.android.home.NsgoSettingsActivity";
    /** App-private switch store, not synced and not part of the shared preferences. */
    private static final String STORE = "msime_nsgo_v1";
    private static final String SWITCH_KEY = "settings_nsgo";
    /** The Go app's executable, which NsgoView starts from the native library directory. */
    private static final String EXECUTABLE = "libnsgo.so";

    /** Whether this APK carries the NSGo settings: only arm64-v8a builds with the NSGo AAR package libnsgo.so. */
    static boolean available(Context context) {
        String dir = context.getApplicationInfo().nativeLibraryDir;
        return dir != null && new File(dir, EXECUTABLE).isFile();
    }

    /** The 新版设置 switch, and whether this APK can honour it. */
    static boolean enabled(Context context) {
        return switchedOn(context) && available(context);
    }

    static boolean switchedOn(Context context) {
        return store(context).getBoolean(SWITCH_KEY, false);
    }

    static void setEnabled(Context context, boolean on) {
        store(context).edit().putBoolean(SWITCH_KEY, on).apply();
    }

    private static SharedPreferences store(Context context) {
        return context.getApplicationContext().getSharedPreferences(STORE, Context.MODE_PRIVATE);
    }

    /** The NSGo route of a Java page, or null when the page stays Java. */
    @Nullable static String route(PageId page) {
        return NsgoRoutes.route(page.name());
    }

    /** Opens route in the NSGo settings, bringing an open one to it rather than stacking a second. */
    static void start(Activity from, String route) {
        from.startActivity(new Intent().setClassName(from, ACTIVITY)
            .putExtra(EXTRA_ROUTE, route)
            .addFlags(Intent.FLAG_ACTIVITY_SINGLE_TOP));
    }

    /** The route an intent to NsgoSettingsActivity asks for, `settings` when it names none or an invalid one. */
    static String route(@Nullable Intent intent) {
        return NsgoRoutes.orRoot(intent == null ? null : intent.getStringExtra(EXTRA_ROUTE));
    }

    /**
     * The intent that opens what native.open_legacy names in the Java settings ({@link NsgoRoutes#legacy}): a page carries {@link #ARG_LEGACY} so HomeActivity does not send it back, and a tab root opens its tab. HostDeepLink's CLEAR_TOP brings the HomeActivity below NsgoSettingsActivity forward, which finishes it: the Go app then ends with it rather than staying behind the page it handed over.
     *
     * @return null for a route that is not one client-core's syntax allows
     */
    @Nullable static Intent legacyIntent(Context context, String route) {
        NsgoRoutes.Legacy legacy = NsgoRoutes.legacy(route);
        if (legacy == null) return null;
        if (legacy.page() == null) return HostDeepLink.tab(context, legacy.tab());
        Bundle args = new Bundle();
        args.putBoolean(ARG_LEGACY, true);
        return HostDeepLink.page(context, legacy.page(), args);
    }
}
