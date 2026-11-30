package app.msime.android.home;

import android.content.Context;
import android.content.Intent;
import android.graphics.Color;
import android.net.Uri;
import android.os.Build;
import android.os.Bundle;
import android.util.Log;
import android.view.Window;
import android.view.WindowManager;
import androidx.activity.result.ActivityResult;
import androidx.activity.result.ActivityResultLauncher;
import androidx.activity.result.contract.ActivityResultContracts;
import androidx.annotation.Nullable;
import androidx.fragment.app.FragmentActivity;
import app.msime.android.AndroidLocalSettings;
import app.msime.android.AppEdition;
import app.msime.android.ClipboardModeStore;
import app.msime.android.ScreenCaptureProtection;
import app.msime.android.policy.HostOptionsPolicy;
import dev.oneo.nsgo.NsgoView;
import java.io.File;
import java.util.HashMap;
import java.util.Map;
import java.util.function.Consumer;

/**
 * The NSGo settings (apps/settings-nsgo, design 2026-11-15-nsgo-settings-migration.md section 3): one NsgoView filling the window, which runs the Go settings app as a child process and reaches Rust through the msime.call host channel that {@link NsgoHostHandlers} answers in this, the main process, where the AndroidKeyStore session store is registered.
 *
 * <p>It is an internal experiment behind 开发者选项 › 新版设置, off by default: {@link HomeActivity} sends a settings page here only when the switch is on, the APK carries libnsgo.so (arm64 builds with the NSGo AAR) and the page has an NSGo version ({@link NsgoSettings}, {@link NsgoRoutes}); everything else, and every page the Go app hands back with native.open_legacy, stays with the Java pages. Gradle compiles this class only into an APK built with the NSGo settings, so the Java pages reach it by class name through NsgoSettings.
 *
 * <p>Like NSGo's own NsgoActivity it handles its configuration changes itself, draws edge to edge, and forwards activity results, permission results, back and its end to the view. The Go process ends with the activity; {@link NsgoHostHandlers#detach} then withdraws what the Go client declared to the core, which outlives it in this process.
 */
public final class NsgoSettingsActivity extends FragmentActivity {
    private static final String TAG = "MSIMENsgo";

    private NsgoView view;
    private NsgoHostHandlers handlers;
    /** The app theme the Go app was last told, so a change made elsewhere reaches it as an app_theme event. */
    @Nullable private String appTheme;

    @Nullable private Consumer<ActivityResult> treeResult;
    @Nullable private Consumer<Uri> createResult;
    @Nullable private Consumer<Uri> openResult;
    @Nullable private Consumer<Boolean> permissionResult;
    private final ActivityResultLauncher<Intent> pickTree = registerForActivityResult(
        new ActivityResultContracts.StartActivityForResult(), result -> deliver(take(Slot.TREE), result));
    private final ActivityResultLauncher<String> createDocument = registerForActivityResult(
        new ActivityResultContracts.CreateDocument("application/zip"), uri -> deliver(take(Slot.CREATE), uri));
    private final ActivityResultLauncher<String[]> openDocument = registerForActivityResult(
        new ActivityResultContracts.OpenDocument(), uri -> deliver(take(Slot.OPEN), uri));
    private final ActivityResultLauncher<String> requestPermission = registerForActivityResult(
        new ActivityResultContracts.RequestPermission(), granted -> deliver(take(Slot.PERMISSION), granted));

    @Override protected void onCreate(@Nullable Bundle state) {
        AppMode.restore(this);
        super.onCreate(state);
        // 「防止截屏」（#10098）：窗口显示前按本地设置加上 FLAG_SECURE。
        ScreenCaptureProtection.apply(this);
        Window window = getWindow();
        WindowManager.LayoutParams lp = window.getAttributes();
        lp.layoutInDisplayCutoutMode = WindowManager.LayoutParams.LAYOUT_IN_DISPLAY_CUTOUT_MODE_SHORT_EDGES;
        window.setAttributes(lp);
        // Edge to edge, the keyboard comes in the insets the view lays itself out by rather than resizing it.
        window.setSoftInputMode(WindowManager.LayoutParams.SOFT_INPUT_ADJUST_RESIZE);
        window.setStatusBarColor(Color.TRANSPARENT);
        window.setNavigationBarColor(Color.TRANSPARENT);
        if (Build.VERSION.SDK_INT >= 30) window.setDecorFitsSystemWindows(false);
        view = new NsgoView(this);
        // The Go app's own data (NSGO_DATA_DIR) apart from msime's files: nothing it keeps mixes with the runtime options or the bootstrap state.
        File storage = new File(getFilesDir(), "nsgo");
        view.setStorageDirectory(storage);
        view.setErrorListener(message -> Log.w(TAG, "NSGo settings failure: " + message));
        handlers = new NsgoHostHandlers(this, view);
        handlers.attach();
        String route = NsgoSettings.route(getIntent());
        // The host parameters read files (the runtime options, the local settings), so they are gathered on a worker; the view starts the Go process when it is first laid out, which is after setParams.
        handlers.background(() -> {
            if (!storage.isDirectory() && !storage.mkdirs()) Log.w(TAG, "the NSGo data directory cannot be created");
            Map<String, Object> params = params(this, route);
            runOnUiThread(() -> {
                if (isFinishing() || isDestroyed()) return;
                appTheme = (String) params.get("app_theme");
                view.setParams(params);
                setContentView(view);
            });
        });
    }

    @Override protected void onNewIntent(Intent intent) {
        super.onNewIntent(intent);
        setIntent(intent);
        view.send("route", NsgoSettings.route(intent));
    }

    @Override protected void onResume() {
        super.onResume();
        // 另一个页面改了「防止截屏」后回到这里要跟上。
        ScreenCaptureProtection.apply(this);
        if (appTheme == null) return;
        handlers.background(() -> {
            String theme = AndroidLocalSettings.load(this).choice(AndroidLocalSettings.APP_THEME);
            runOnUiThread(() -> {
                if (isDestroyed() || theme.equals(appTheme)) return;
                appTheme = theme;
                view.send("app_theme", theme);
            });
        });
    }

    /** Back arrives here before API 33, or with predictive back off; from API 33 the view takes it itself. */
    @Override public void onBackPressed() {
        if (!view.back()) super.onBackPressed();
    }

    @Override protected void onActivityResult(int request, int result, @Nullable Intent data) {
        super.onActivityResult(request, result, data);
        view.activityResult(request, result, data);
    }

    @Override public void onRequestPermissionsResult(int request, String[] permissions, int[] results) {
        super.onRequestPermissionsResult(request, permissions, results);
        view.permissionResult(request, permissions, results);
    }

    @Override protected void onDestroy() {
        view.stop();
        handlers.detach();
        for (Slot slot : Slot.values()) deliver(take(slot), null);
        super.onDestroy();
    }

    /** The host parameters hostenv.FromHostParams reads: the route, the platform and edition, the runtime options file (HostOptions) and the directories it names, the clipboard history root of the current clipboard mode and the app theme. The session store is left to native.session_store, which registers it on a worker. */
    private static Map<String, Object> params(Context context, String route) {
        File files = context.getFilesDir();
        Map<String, Object> params = new HashMap<>();
        params.put("route", route);
        params.put("platform", "android");
        params.put("edition", AppEdition.current().id());
        File options = new File(files, "runtime-options.json");
        if (options.isFile()) params.put("host_options", options.getAbsolutePath());
        params.put("preferences_directory", HostStore.directory(context));
        params.put("resources", HostOptionsPolicy.readOption(files, "resources"));
        File clipboard = ClipboardModeStore.directory(context);
        if (clipboard != null) params.put("clipboard_directory", clipboard.getAbsolutePath());
        params.put("app_theme", AndroidLocalSettings.load(context).choice(AndroidLocalSettings.APP_THEME));
        return params;
    }

    // ---- system pickers and prompts for NsgoHostHandlers ----

    private enum Slot { TREE, CREATE, OPEN, PERMISSION }

    /** Opens the folder picker with intent; false while another one is waiting. Call on the UI thread. */
    boolean pickTree(Intent intent, Consumer<ActivityResult> done) {
        if (treeResult != null || isFinishing()) return false;
        treeResult = done;
        if (!launch(() -> pickTree.launch(intent))) {
            treeResult = null;
            return false;
        }
        return true;
    }

    /** Opens the document creator for a zip named name; false while another one is waiting or when the system has none. Call on the UI thread. */
    boolean createDocument(String name, Consumer<Uri> done) {
        if (createResult != null || isFinishing()) return false;
        createResult = done;
        if (!launch(() -> createDocument.launch(name))) {
            createResult = null;
            return false;
        }
        return true;
    }

    /** Opens the document picker for types; false while another one is waiting or when the system has none. Call on the UI thread. */
    boolean openDocument(String[] types, Consumer<Uri> done) {
        if (openResult != null || isFinishing()) return false;
        openResult = done;
        if (!launch(() -> openDocument.launch(types))) {
            openResult = null;
            return false;
        }
        return true;
    }

    /** Asks for permission; false while another request is waiting. Call on the UI thread. */
    boolean requestPermission(String permission, Consumer<Boolean> done) {
        if (permissionResult != null || isFinishing()) return false;
        permissionResult = done;
        requestPermission.launch(permission);
        return true;
    }

    private static boolean launch(Runnable start) {
        try {
            start.run();
            return true;
        } catch (android.content.ActivityNotFoundException unavailable) {
            return false;
        }
    }

    @Nullable private Consumer<?> take(Slot slot) {
        Consumer<?> taken;
        switch (slot) {
            case TREE -> { taken = treeResult; treeResult = null; }
            case CREATE -> { taken = createResult; createResult = null; }
            case OPEN -> { taken = openResult; openResult = null; }
            default -> { taken = permissionResult; permissionResult = null; }
        }
        return taken;
    }

    /** Hands a picker's outcome to whoever waits for it; null for a picker that ends with the activity. */
    @SuppressWarnings("unchecked")
    private static <T> void deliver(@Nullable Consumer<?> waiting, @Nullable T value) {
        if (waiting != null) ((Consumer<T>) waiting).accept(value);
    }
}
