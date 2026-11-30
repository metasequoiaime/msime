package app.msime.spike.coreservice;

import android.graphics.Color;
import android.inputmethodservice.InputMethodService;
import android.os.SystemClock;
import android.view.Gravity;
import android.view.KeyEvent;
import android.view.MotionEvent;
import android.view.View;
import android.view.ViewGroup;
import android.view.inputmethod.EditorInfo;
import android.view.inputmethod.InputConnection;
import android.widget.Button;
import android.widget.LinearLayout;
import android.widget.TextView;
import org.json.JSONArray;
import org.json.JSONObject;

/** The spike keyboard shared by both variants: a QWERTY grid drawn with plain Buttons, quanpin through ImeEngine (libmsime_engine.so), space selects the first candidate. Subclasses decide where Go runs; they hear about every commit, which is when they ping Go. */
abstract class SpikeImeBase extends InputMethodService {
    private static final String[] ROWS = {"qwertyuiop", "asdfghjkl", "zxcvbnm<"};

    private volatile boolean engineReady;
    private TextView candidate;
    private View keyboard;
    private long keys;
    private long keyNanos;
    private long commits;
    private boolean keysLogged;
    private boolean calibrated;

    /** The variant's name in the log. */
    abstract String variant();

    /** Called on the main thread after a word was committed. */
    abstract void onCommitted();

    /** Called on the main thread each time the keyboard is shown. */
    abstract void onShown();

    @Override
    public void onCreate() {
        super.onCreate();
        Spike.log(Spike.put(Spike.event("ime_create"), "variant", variant()));
        long began = SystemClock.elapsedRealtime();
        new Thread(() -> {
            String generation = ImeEngine.open(this);
            engineReady = true;
            JSONObject event = Spike.event("ime_engine_ready");
            Spike.put(event, "variant", variant());
            Spike.put(event, "open_ms", SystemClock.elapsedRealtime() - began);
            Spike.put(event, "generation", generation);
            Spike.log(event);
        }, "ime-engine-open").start();
    }

    @Override
    public View onCreateInputView() {
        float density = getResources().getDisplayMetrics().density;
        LinearLayout root = new LinearLayout(this);
        root.setOrientation(LinearLayout.VERTICAL);
        root.setBackgroundColor(Color.rgb(0xec, 0xef, 0xf1));
        candidate = new TextView(this);
        candidate.setTextSize(18);
        candidate.setTextColor(Color.BLACK);
        candidate.setGravity(Gravity.CENTER_VERTICAL);
        candidate.setPadding((int) (12 * density), 0, 0, 0);
        candidate.setOnTouchListener(this::calibrate);
        root.addView(candidate, new LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, (int) (40 * density)));
        for (String row : ROWS) {
            LinearLayout line = new LinearLayout(this);
            for (char key : row.toCharArray()) {
                line.addView(button(key == '<' ? "⌫" : String.valueOf(key), key), new LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.MATCH_PARENT, 1));
            }
            root.addView(line, new LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, (int) (52 * density)));
        }
        LinearLayout bottom = new LinearLayout(this);
        bottom.addView(button("space", ' '), new LinearLayout.LayoutParams(0, ViewGroup.LayoutParams.MATCH_PARENT, 1));
        root.addView(bottom, new LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, (int) (52 * density)));
        // The IME window reaches under the navigation bar on the emulators (API 28 and 35), so a key in the last row sat under the home button; this empty strip keeps every key above it.
        View spacer = new View(this);
        spacer.setOnTouchListener(this::calibrate);
        root.addView(spacer, new LinearLayout.LayoutParams(ViewGroup.LayoutParams.MATCH_PARENT, (int) (56 * density)));
        keyboard = root;
        keysLogged = false;
        calibrated = false;
        return root;
    }

    private Button button(String label, char key) {
        Button button = new Button(this);
        button.setText(label);
        button.setAllCaps(false);
        button.setTag(key);
        button.setOnClickListener(view -> press(key));
        button.setOnTouchListener(this::calibrate);
        return button;
    }

    @Override
    public void onStartInputView(EditorInfo info, boolean restarting) {
        super.onStartInputView(info, restarting);
        Spike.log(Spike.put(Spike.event("ime_show"), "variant", variant()));
        if (!keysLogged && keyboard != null) {
            keyboard.post(this::logKeyPositions);
        }
        onShown();
    }

    @Override
    public void onFinishInputView(boolean finishingInput) {
        Spike.log(Spike.put(Spike.event("ime_hide"), "variant", variant()));
        super.onFinishInputView(finishingInput);
    }

    /** Key centers as getLocationOnScreen reports them. On the API 28 emulator that is 125 px below where the keys are drawn (the IME window is reported as reaching under the navigation bar), so the typing script first taps once and uses the positions calibrate logs. */
    private void logKeyPositions() {
        JSONObject positions = new JSONObject();
        collect(keyboard, positions, 0, 0);
        if (positions.length() == 0) {
            keyboard.postDelayed(this::logKeyPositions, 200);
            return;
        }
        keysLogged = true;
        Spike.log(Spike.put(Spike.put(Spike.event("ime_keys"), "calibrated", false), "keys", positions));
    }

    /** The first touch on the keyboard compares the event's raw (screen) coordinates with the view's reported location and logs the corrected key centers, which the typing script then taps. Never consumes the touch. */
    private boolean calibrate(View view, MotionEvent event) {
        if (!calibrated && event.getActionMasked() == MotionEvent.ACTION_DOWN) {
            calibrated = true;
            int[] location = new int[2];
            view.getLocationOnScreen(location);
            int dx = Math.round(event.getRawX() - (location[0] + event.getX()));
            int dy = Math.round(event.getRawY() - (location[1] + event.getY()));
            JSONObject positions = new JSONObject();
            collect(keyboard, positions, dx, dy);
            JSONObject logged = Spike.event("ime_keys");
            Spike.put(logged, "calibrated", true);
            Spike.put(logged, "dx", dx);
            Spike.put(logged, "dy", dy);
            Spike.put(logged, "keys", positions);
            Spike.log(logged);
        }
        return false;
    }

    private static void collect(View view, JSONObject positions, int dx, int dy) {
        if (view instanceof Button && view.getWidth() > 0) {
            int[] location = new int[2];
            view.getLocationOnScreen(location);
            JSONArray center = new JSONArray();
            center.put(location[0] + dx + view.getWidth() / 2);
            center.put(location[1] + dy + view.getHeight() / 2);
            char key = (Character) view.getTag();
            Spike.put(positions, key == ' ' ? "space" : key == '<' ? "backspace" : String.valueOf(key), center);
        } else if (view instanceof ViewGroup group) {
            for (int i = 0; i < group.getChildCount(); i++) {
                collect(group.getChildAt(i), positions, dx, dy);
            }
        }
    }

    private void press(char key) {
        InputConnection connection = getCurrentInputConnection();
        if (connection == null) {
            return;
        }
        if (!engineReady) {
            if (key == '<') {
                sendDownUpKeyEvents(KeyEvent.KEYCODE_DEL);
            } else {
                connection.commitText(String.valueOf(key), 1);
            }
            return;
        }
        long began = System.nanoTime();
        if (key == ' ') {
            String committed = ImeEngine.selectFirst();
            connection.commitText(committed.isEmpty() ? " " : committed, 1);
            candidate.setText("");
            commits++;
            onCommitted();
        } else if (key == '<') {
            String composition = ImeEngine.backspace();
            int newline = composition.indexOf('\n');
            String preedit = composition.substring(0, newline);
            if (preedit.isEmpty()) {
                connection.finishComposingText();
                sendDownUpKeyEvents(KeyEvent.KEYCODE_DEL);
            } else {
                connection.setComposingText(preedit, 1);
            }
            candidate.setText(composition.substring(newline + 1));
        } else {
            String composition = ImeEngine.key(key);
            int newline = composition.indexOf('\n');
            connection.setComposingText(composition.substring(0, newline), 1);
            candidate.setText(composition.substring(newline + 1));
        }
        keyNanos += System.nanoTime() - began;
        keys++;
        if (keys % 200 == 0) {
            JSONObject event = Spike.event("ime_typing");
            Spike.put(event, "variant", variant());
            Spike.put(event, "keys", keys);
            Spike.put(event, "commits", commits);
            Spike.put(event, "mean_key_us", keyNanos / keys / 1000);
            Spike.log(event);
        }
    }

    @Override
    public void onTrimMemory(int level) {
        super.onTrimMemory(level);
        Spike.log(Spike.put(Spike.put(Spike.event("ime_trim"), "variant", variant()), "level", level));
    }

    @Override
    public void onDestroy() {
        Spike.log(Spike.put(Spike.event("ime_destroy"), "variant", variant()));
        super.onDestroy();
    }
}
