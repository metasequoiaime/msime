package app.msime.android;

import java.io.IOException;
import java.nio.charset.StandardCharsets;
import java.nio.file.Files;
import java.nio.file.Path;
import java.nio.file.Paths;
import java.util.ArrayList;
import java.util.Arrays;
import java.util.LinkedHashMap;
import java.util.List;
import java.util.Map;
import java.util.TreeMap;
import java.util.regex.Matcher;
import java.util.regex.Pattern;
import java.util.stream.Stream;

/**
 * AndroidLocalSettings 不碰 org.json 的部分：默认值、取值校验、写入前的拒绝、读不到时回到默认值、原子写，以及参与同步的键与 client-services 的 `ANDROID_LOCAL_SETTINGS` 逐项一致（键名、类型、可选值、整数范围）。check-host 的 android.jar 里 org.json 只是抛 `Stub!` 的桩，编码与解码留给设备上的设置页与同步。
 */
public final class AndroidLocalSettingsSmoke {
    private static final String SYNC_SOURCE = "crates/client-services/src/account/settings_sync.rs";

    private static void check(boolean condition, String message) {
        if (!condition) throw new AssertionError(message);
    }

    private static Path repoRoot() {
        Path dir = Paths.get(System.getProperty("user.dir")).toAbsolutePath();
        while (dir != null) {
            if (Files.isRegularFile(dir.resolve(SYNC_SOURCE))) return dir;
            dir = dir.getParent();
        }
        throw new AssertionError("run this smoke from inside the repository; " + SYNC_SOURCE + " not found above user.dir");
    }

    public static void main(String[] args) throws IOException {
        defaults();
        validation();
        rejectedWritesTouchNothing();
        unreadableFilesReadAsDefaults();
        atomicWrite();
        splitKeyboardRoundTrip();
        bottomHeightSlider();
        keyboardAdjustEdits();
        capitalizationSetting();
        chineseKeyCaseSetting();
        diagnosticDirectorySetting();
        syncedKeysMatchClientCore();
        System.out.println("AndroidLocalSettingsSmoke ok");
    }

    private static void defaults() {
        AndroidLocalSettings.Snapshot settings = AndroidLocalSettings.defaults();
        check(!settings.bool(AndroidLocalSettings.AUTO_CAPITALIZATION), "English defaults to lowercase");
        check("siji".equals(settings.choice(AndroidLocalSettings.APP_THEME)), "app theme default");
        check("off".equals(settings.choice(AndroidLocalSettings.ONE_HANDED)), "one-handed default");
        check(!settings.bool(AndroidLocalSettings.SPLIT_KEYBOARD), "split keyboard is off by default");
        check(!settings.bool(AndroidLocalSettings.SPLIT_KEYBOARD_PHONE_LANDSCAPE), "phone landscape split is off by default");
        check(settings.bool(AndroidLocalSettings.KEY_POPUP), "key popup default");
        check(settings.bool(AndroidLocalSettings.SWIPE_DOWN_SYMBOLS), "swipe default");
        check("up".equals(settings.choice(AndroidLocalSettings.SWIPE_SYMBOLS_DIRECTION)), "swipe direction default");
        check(settings.bool(AndroidLocalSettings.LETTER_CORNER_HINTS), "letter corner hints are drawn by default");
        check(AndroidLocalSettings.spec(AndroidLocalSettings.LETTER_CORNER_HINTS).synced,
            "letter corner hints sync like the swipe switch beside them");
        AndroidLocalSettings.Snapshot explicitDown = new AndroidLocalSettings.Snapshot(
            AndroidLocalSettings.accepted(Map.of(AndroidLocalSettings.SWIPE_SYMBOLS_DIRECTION, "down")));
        check("down".equals(explicitDown.choice(AndroidLocalSettings.SWIPE_SYMBOLS_DIRECTION)),
            "saved downward direction survives the new default");
        check(settings.integer(AndroidLocalSettings.SWIPE_SYMBOLS_DISTANCE) == 14,
            "swipe distance keeps the old fixed 14 dp by default");
        check(new AndroidLocalSettings.Snapshot(AndroidLocalSettings.accepted(
                Map.of(AndroidLocalSettings.SWIPE_SYMBOLS_DISTANCE, 30))).integer(AndroidLocalSettings.SWIPE_SYMBOLS_DISTANCE) == 30,
            "a saved swipe distance survives a snapshot");
        for (int invalid : new int[] {12, 15, 50}) {
            check(!AndroidLocalSettings.accepted(Map.of(AndroidLocalSettings.SWIPE_SYMBOLS_DISTANCE, invalid))
                    .containsKey(AndroidLocalSettings.SWIPE_SYMBOLS_DISTANCE),
                "swipe distance outside 14..48 or off the 2 dp step is dropped: " + invalid);
        }
        check(!AndroidLocalSettings.spec(AndroidLocalSettings.SWIPE_SYMBOLS_DISTANCE).synced,
            "swipe distance stays local until the server field table lists it");
        check(settings.bool(AndroidLocalSettings.SPACE_CURSOR), "space cursor default");
        check(settings.bool(AndroidLocalSettings.SPACE_VOICE), "space voice default");
        check("none".equals(settings.choice(AndroidLocalSettings.KEY_ANIMATION)), "animation default");
        check(settings.bool(AndroidLocalSettings.PRESS_FEEDBACK), "press feedback default");
        check(!AndroidLocalSettings.spec(AndroidLocalSettings.PRESS_FEEDBACK).synced,
            "press feedback stays on this device");
        check(settings.bool(AndroidLocalSettings.TOOLBAR_PHRASE), "toolbar phrase default");
        check(settings.bool(AndroidLocalSettings.TOOLBAR_SCHEME), "toolbar scheme default");
        for (String control : new String[] {AndroidLocalSettings.CLIPBOARD_UNDO_ENABLED,
                AndroidLocalSettings.CLIPBOARD_CATEGORIES_VISIBLE}) {
            check(settings.bool(control), "clipboard control default");
            AndroidLocalSettings.Snapshot hiddenControl = new AndroidLocalSettings.Snapshot(
                AndroidLocalSettings.accepted(Map.of(control, false)));
            check(!hiddenControl.bool(control) && !hiddenControl.synced().containsKey(control),
                "clipboard control stays on device");
        }
        String symbolKey = AndroidLocalSettings.TOOLBAR_SYMBOL;
        String mascots = AndroidLocalSettings.SYMBOL_RETURN_MASCOTS;
        check(settings.bool(symbolKey) && settings.bool(mascots), "existing symbol defaults");
        AndroidLocalSettings.Snapshot invalidSymbols = new AndroidLocalSettings.Snapshot(
            AndroidLocalSettings.accepted(Map.of(symbolKey, "false", mascots, 0)));
        check(invalidSymbols.bool(symbolKey) && invalidSymbols.bool(mascots), "invalid symbol values fall back");
        for (boolean key : new boolean[] {true, false}) {
            for (boolean art : new boolean[] {true, false}) {
                AndroidLocalSettings.Snapshot choices = new AndroidLocalSettings.Snapshot(
                    AndroidLocalSettings.accepted(Map.of(symbolKey, key, mascots, art)));
                check(choices.bool(symbolKey) == key && choices.bool(mascots) == art, "independent symbol options");
                check(!choices.synced().containsKey(symbolKey) && !choices.synced().containsKey(mascots),
                    "symbol options stay local");
            }
        }
        check(!settings.bool(AndroidLocalSettings.TOOLBAR_HIDDEN), "toolbar hidden default");
        check(!settings.has(AndroidLocalSettings.TOOLBAR_SIZE_PERCENT), "toolbar size follows candidates by default");
        check(settings.integer(AndroidLocalSettings.TOOLBAR_SIZE_PERCENT) == 100, "toolbar size fallback");
        check(!AndroidLocalSettings.spec(AndroidLocalSettings.TOOLBAR_SIZE_PERCENT).synced, "toolbar size stays local");
        check(AndroidLocalSettings.spec(AndroidLocalSettings.TOOLBAR_SIZE_PERCENT).accept(90).equals(90), "small toolbar size accepted");
        check(AndroidLocalSettings.spec(AndroidLocalSettings.TOOLBAR_SIZE_PERCENT).accept(150).equals(150), "large toolbar size accepted");
        check(AndroidLocalSettings.spec(AndroidLocalSettings.TOOLBAR_SIZE_PERCENT).accept(95) == null, "toolbar size step enforced");
        AndroidLocalSettings.Snapshot sizedToolbar = new AndroidLocalSettings.Snapshot(
            AndroidLocalSettings.accepted(Map.of(AndroidLocalSettings.TOOLBAR_SIZE_PERCENT, 130)));
        check(sizedToolbar.has(AndroidLocalSettings.TOOLBAR_SIZE_PERCENT)
            && sizedToolbar.integer(AndroidLocalSettings.TOOLBAR_SIZE_PERCENT) == 130, "explicit toolbar size survives a snapshot");
        check(!sizedToolbar.synced().containsKey(AndroidLocalSettings.TOOLBAR_SIZE_PERCENT), "toolbar size is not sent to sync");
        String barHeight = AndroidLocalSettings.CANDIDATE_BAR_HEIGHT_PERCENT;
        check(AndroidLocalSettings.defaults().integer(barHeight) == 100, "candidate bar height fallback");
        check(!AndroidLocalSettings.spec(barHeight).synced, "candidate bar height stays local");
        check(AndroidLocalSettings.spec(barHeight).accept(100).equals(100), "default bar height accepted");
        check(AndroidLocalSettings.spec(barHeight).accept(200).equals(200), "tallest bar accepted");
        for (Object invalid : new Object[] {95, 205, 102, "150"})
            check(AndroidLocalSettings.spec(barHeight).accept(invalid) == null, "bad bar height dropped: " + invalid);
        check(LocalBackupPolicy.backsUpLocalSetting(barHeight), "candidate bar height is backed up");
        check("overlap".equals(settings.choice(AndroidLocalSettings.HANDWRITING_MODE)), "handwriting mode default matches HandwritingPreferences");
        check(settings.integer(AndroidLocalSettings.HANDWRITING_DELAY_MS) == HandwritingPreferences.DELAY_DEFAULT, "handwriting delay default");
        check(settings.integer(AndroidLocalSettings.HANDWRITING_STROKE_WIDTH) == HandwritingPreferences.WIDTH_DEFAULT, "stroke width matches HandwritingPreferences");
        check(settings.bool(AndroidLocalSettings.HANDWRITING_SHOW_PINYIN), "show pinyin default");
        check("follow_skin".equals(settings.choice(AndroidLocalSettings.HANDWRITING_STROKE_COLOR)), "stroke colour default");
        check(settings.integer(AndroidLocalSettings.HANDWRITING_STROKE_WIDTH) == 3, "stroke width default");
        check(settings.bool(AndroidLocalSettings.VOICE_OFFLINE_FALLBACK), "offline fallback default");
        check(settings.integer(AndroidLocalSettings.VOICE_PAUSE_MILLIS) == 1500, "voice pause retains its default");
        check(settings.integer(AndroidLocalSettings.VOICE_VAD_SENSITIVITY) == 50, "voice sensitivity retains its default");
        AndroidLocalSettings.Spec pause = AndroidLocalSettings.spec(AndroidLocalSettings.VOICE_PAUSE_MILLIS);
        AndroidLocalSettings.Spec sensitivity = AndroidLocalSettings.spec(AndroidLocalSettings.VOICE_VAD_SENSITIVITY);
        check(pause.accept(500).equals(500) && pause.accept(5000).equals(5000), "voice pause limits accepted");
        check(pause.accept(499) == null && pause.accept(5001) == null && pause.accept(1550) == null,
            "voice pause rejects invalid duration and step");
        check(sensitivity.accept(10).equals(10) && sensitivity.accept(90).equals(90), "voice sensitivity limits accepted");
        check(sensitivity.accept(9) == null && sensitivity.accept(91) == null, "voice sensitivity rejects invalid limits");
        AndroidLocalSettings.Snapshot voice = new AndroidLocalSettings.Snapshot(AndroidLocalSettings.accepted(Map.of(
            AndroidLocalSettings.VOICE_PAUSE_MILLIS, 2500, AndroidLocalSettings.VOICE_VAD_SENSITIVITY, 70)));
        check(voice.integer(AndroidLocalSettings.VOICE_PAUSE_MILLIS) == 2500
            && voice.integer(AndroidLocalSettings.VOICE_VAD_SENSITIVITY) == 70, "voice controls survive snapshot validation");
        check(!pause.synced && !sensitivity.synced
            && !voice.synced().containsKey(AndroidLocalSettings.VOICE_PAUSE_MILLIS)
            && !voice.synced().containsKey(AndroidLocalSettings.VOICE_VAD_SENSITIVITY), "microphone timing and sensitivity stay local");
        check(!settings.bool(AndroidLocalSettings.INCOGNITO), "incognito default");
        check("before".equals(settings.choice(AndroidLocalSettings.QUICK_DELETE_SCOPE)), "quick delete keeps the cursor-before default");
        check(NineKeyCompositionActionPolicy.SEPARATE.equals(
            settings.choice(AndroidLocalSettings.NINE_KEY_COMPOSITION_ACTION)), "nine-key composition action defaults to separate");
        check(settings.bool(AndroidLocalSettings.NINE_KEY_FLICK_LETTERS)
            && !settings.synced().containsKey(AndroidLocalSettings.NINE_KEY_FLICK_LETTERS)
            && !settings.withEdits(Map.of(AndroidLocalSettings.NINE_KEY_FLICK_LETTERS, false))
                .bool(AndroidLocalSettings.NINE_KEY_FLICK_LETTERS), "九键字母滑动默认开启，本机可以独立关闭");
        check(!AndroidLocalSettings.spec(AndroidLocalSettings.NINE_KEY_COMPOSITION_ACTION).synced,
            "nine-key composition action stays local");
        check(AndroidLocalSettings.spec(AndroidLocalSettings.NINE_KEY_COMPOSITION_ACTION)
            .accept(NineKeyCompositionActionPolicy.REWRITE).equals(NineKeyCompositionActionPolicy.REWRITE),
            "rewrite action is accepted");
        check(!settings.bool(AndroidLocalSettings.VOICE_CONTRIBUTE_AUDIO), "contribute audio default");
        check(settings.integer(AndroidLocalSettings.KEYBOARD_HEIGHT_ADJUSTMENT) == 0, "height default");
        check(!settings.has(AndroidLocalSettings.KEYBOARD_HEIGHT_ADJUSTMENT), "height is not explicit by default");
        check(settings.integer(AndroidLocalSettings.KEYBOARD_HEIGHT_ADJUSTMENT_LARGE) == 0, "expanded height default");
        check(!settings.has(AndroidLocalSettings.KEYBOARD_HEIGHT_ADJUSTMENT_LARGE), "expanded height is not explicit by default");
        check(!settings.bool(AndroidLocalSettings.DEVELOPER_DEBUG_OVERLAY), "overlay default");
        check(settings.bool(AndroidLocalSettings.DEVELOPER_LOGGING_ENABLED), "logging enabled default");
        check("debug".equals(settings.choice(AndroidLocalSettings.DEVELOPER_LOG_LEVEL)), "log level default");
        check(!settings.bool(AndroidLocalSettings.SWAP_LANGUAGE_NUMBER_KEYS), "language/number swap defaults off");
        check(!AndroidLocalSettings.spec(AndroidLocalSettings.SWAP_LANGUAGE_NUMBER_KEYS).synced, "key swap stays local");
        check(!settings.bool(AndroidLocalSettings.NUMBER_ROW), "number row is off by default");
        check(!AndroidLocalSettings.spec(AndroidLocalSettings.NUMBER_ROW).synced, "number row stays on this device");
        check(!settings.bool(AndroidLocalSettings.CLIPBOARD_DELETE_AUTHENTICATION),
            "clipboard delete authentication is opt-in");
        check(!AndroidLocalSettings.spec(AndroidLocalSettings.CLIPBOARD_DELETE_AUTHENTICATION).synced,
            "clipboard delete authentication stays on this device");
        check(!settings.bool(AndroidLocalSettings.DEVELOPER_INPUT_LOG), "input log default");
        check("one_day".equals(settings.choice(AndroidLocalSettings.MCP_RETENTION)), "retention default");
        check(settings.bool(AndroidLocalSettings.MCP_CRASH_LOGS), "crash logs default");
        check(settings.bool(AndroidLocalSettings.MCP_PERFORMANCE_LOGS), "perf logs default");
        check(!settings.bool(AndroidLocalSettings.MCP_INPUT_EVENTS), "input events default off");
        check(settings.bool(AndroidLocalSettings.MCP_CONFIG_SNAPSHOT), "config snapshot default");
        check(settings.explicit().isEmpty(), "defaults carry no explicit values");
        // 每一项的默认值本身必须合规。
        for (AndroidLocalSettings.Spec spec : AndroidLocalSettings.specs().values()) {
            check(spec.defaultValue.equals(spec.accept(spec.defaultValue)), "default of " + spec.key + " is valid");
        }
        boolean threw = false;
        try { settings.bool(AndroidLocalSettings.APP_THEME); } catch (IllegalArgumentException expected) { threw = true; }
        check(threw, "reading a choice as a boolean is a programming error");
        threw = false;
        try { settings.bool("touch_incognito"); } catch (IllegalArgumentException expected) { threw = true; }
        check(threw, "the retired shared key is not a local setting");
    }

    private static void chineseKeyCaseSetting() {
        String key = AndroidLocalSettings.CHINESE_KEY_CASE;
        check("upper".equals(AndroidLocalSettings.defaults().choice(key)), "default uppercase");
        check(!AndroidLocalSettings.spec(key).synced, "key case stays local");
        for (String value : List.of("upper", "lower", "shift", "unknown")) {
            AndroidLocalSettings.Snapshot snapshot = new AndroidLocalSettings.Snapshot(
                AndroidLocalSettings.accepted(Map.of(key, value)));
            check(("unknown".equals(value) ? "upper" : value).equals(snapshot.choice(key)), "case option");
        }
    }

    private static void capitalizationSetting() {
        AndroidLocalSettings.Spec spec = AndroidLocalSettings.spec(AndroidLocalSettings.AUTO_CAPITALIZATION);
        check(!spec.synced, "capitalization stays on this device");
        check(spec.accept("true") == null, "capitalization rejects non-booleans");
        AndroidLocalSettings.Snapshot enabled = new AndroidLocalSettings.Snapshot(
            AndroidLocalSettings.accepted(Map.of(AndroidLocalSettings.AUTO_CAPITALIZATION, true)));
        check(enabled.bool(AndroidLocalSettings.AUTO_CAPITALIZATION), "explicit opt-in is respected");
        check(!enabled.synced().containsKey(AndroidLocalSettings.AUTO_CAPITALIZATION), "opt-in is not synced");
    }

    private static void diagnosticDirectorySetting() {
        for (String key : new String[] {AndroidLocalSettings.DIAGNOSTICS_EXPORT_TREE,
                AndroidLocalSettings.CLIPBOARD_EXPORT_TREE, AndroidLocalSettings.BACKUP_EXPORT_TREE}) {
        AndroidLocalSettings.Spec spec = AndroidLocalSettings.spec(key);
        check("".equals(AndroidLocalSettings.defaults().text(key)), "export directory has no default grant");
        check(!spec.synced && !LocalBackupPolicy.backsUpLocalSetting(key), "directory stays on this device");
        String uri = "content://synthetic.documents/tree/export";
        check(uri.equals(spec.accept(uri)), "document tree setting accepts bounded content URI");
        check(spec.accept("/storage/emulated/0/exports") == null, "raw path is not authorization");
        check(spec.accept("file:///synthetic/export") == null, "file URI is not authorization");
        check(spec.accept("content://" + "x".repeat(8192)) == null, "directory setting is bounded");
        check(spec.accept(123) == null, "directory setting rejects other types");
        AndroidLocalSettings.Snapshot selected = new AndroidLocalSettings.Snapshot(
            AndroidLocalSettings.accepted(Map.of(key, uri)));
        check(uri.equals(selected.text(key)) && !selected.synced().containsKey(key), "selection remains local");
        }
    }

    private static void validation() {
        AndroidLocalSettings.Spec bool = AndroidLocalSettings.spec(AndroidLocalSettings.INCOGNITO);
        check(Boolean.TRUE.equals(bool.accept(true)), "boolean accepts true");
        check(bool.accept("true") == null, "boolean rejects text");
        check(bool.accept(1) == null, "boolean rejects numbers");

        AndroidLocalSettings.Spec choice = AndroidLocalSettings.spec(AndroidLocalSettings.ONE_HANDED);
        check("left".equals(choice.accept("left")), "choice accepts a listed value");
        check(choice.accept("Left") == null, "choice is exact");
        check(choice.accept("middle") == null, "choice rejects an unlisted value");

        AndroidLocalSettings.Spec delay = AndroidLocalSettings.spec(AndroidLocalSettings.HANDWRITING_DELAY_MS);
        check(Integer.valueOf(200).equals(delay.accept(200)), "delay lower bound");
        check(Integer.valueOf(1500).equals(delay.accept(1500L)), "delay upper bound as a long");
        check(Integer.valueOf(700).equals(delay.accept(700.0)), "a whole double is an integer");
        check(delay.accept(650) == null, "delay must be a multiple of 100 from 200");
        check(delay.accept(100) == null, "delay below range");
        check(delay.accept(1600) == null, "delay above range");
        check(delay.accept(700.5) == null, "fractions are rejected");
        check(delay.accept(Double.NaN) == null, "NaN is rejected");

        AndroidLocalSettings.Spec height = AndroidLocalSettings.spec(AndroidLocalSettings.KEYBOARD_HEIGHT_ADJUSTMENT);
        check(Integer.valueOf(-46).equals(height.accept(-46)), "height 75%");
        check(Integer.valueOf(55).equals(height.accept(55)), "height 130%");
        check(Integer.valueOf(129).equals(height.accept(129)), "height 170% (#8779)");
        check(Integer.valueOf(-92).equals(height.accept(-92)), "height 50% (#11425)");
        check(Integer.valueOf(-74).equals(height.accept(-74)), "height 60% persists");
        check(height.accept(-93) == null && height.accept(130) == null, "height outside the design range");

        // 浮动键盘（#5621）：默认关，位置默认水平居中、贴底，千分比 0–1000，工具栏按钮默认不显示。
        AndroidLocalSettings.Snapshot fresh = AndroidLocalSettings.defaults();
        check(!fresh.bool(AndroidLocalSettings.FLOATING_KEYBOARD), "floating keyboard off by default");
        check(!fresh.bool(AndroidLocalSettings.FLOATING_KEYBOARD_AUTO_LANDSCAPE), "automatic landscape floating off by default");
        check(!fresh.bool(AndroidLocalSettings.TOOLBAR_FLOATING), "floating toolbar button hidden by default");
        // 工具栏的文本编辑按钮（#6351）和本地输入按钮（#12275）：默认不显示，只在本机。
        check(!fresh.bool(AndroidLocalSettings.TOOLBAR_TEXT_EDIT), "text edit toolbar button hidden by default");
        check(!fresh.bool(AndroidLocalSettings.TOOLBAR_LOCAL_INPUT), "本地输入工具栏入口默认关闭");
        check(fresh.integer(AndroidLocalSettings.FLOATING_KEYBOARD_X) == 500
            && fresh.integer(AndroidLocalSettings.FLOATING_KEYBOARD_Y) == 1000, "floating position default");
        // 物理键盘时候选栏跟随光标（#6792）：默认关，只在本机。
        check(!fresh.bool(AndroidLocalSettings.HARDWARE_CARET_CANDIDATES), "caret candidates off by default");
        // 键盘底栏：默认开，只在本机。
        check(fresh.bool(AndroidLocalSettings.BOTTOM_BAR), "bottom bar on by default");
        check(!fresh.bool(AndroidLocalSettings.BOTTOM_BAR_PHRASE), "底栏默认仍为切换输入法");
        // 底部留白（#6392）：默认关，老用户的键盘高度不变；只在本机。
        check(!fresh.bool(AndroidLocalSettings.BOTTOM_PADDING), "bottom padding off by default");
        check(fresh.integer(AndroidLocalSettings.BOTTOM_PADDING_HEIGHT) == 40,
            "legacy enabled padding retains forty dp");
        AndroidLocalSettings.Spec paddingHeight = AndroidLocalSettings.spec(AndroidLocalSettings.BOTTOM_PADDING_HEIGHT);
        check(Integer.valueOf(0).equals(paddingHeight.accept(0))
            && Integer.valueOf(160).equals(paddingHeight.accept(160))
            && paddingHeight.accept(-1) == null && paddingHeight.accept(161) == null,
            "padding target is bounded independently of key height");
        // 「键盘调整」的宽度与水平位置：缺省占满、居中，只在本机。
        check(fresh.integer(AndroidLocalSettings.KEYBOARD_WIDTH_PERCENT) == 100
            && fresh.integer(AndroidLocalSettings.KEYBOARD_POSITION_X) == 500, "keyboard width and position default");
        AndroidLocalSettings.Spec width = AndroidLocalSettings.spec(AndroidLocalSettings.KEYBOARD_WIDTH_PERCENT);
        check(Integer.valueOf(60).equals(width.accept(60)) && Integer.valueOf(100).equals(width.accept(100))
            && width.accept(59) == null && width.accept(101) == null, "keyboard width is 60-100 percent");
        AndroidLocalSettings.Spec position = AndroidLocalSettings.spec(AndroidLocalSettings.KEYBOARD_POSITION_X);
        check(Integer.valueOf(0).equals(position.accept(0)) && Integer.valueOf(1000).equals(position.accept(1000))
            && position.accept(-1) == null && position.accept(1001) == null, "keyboard position is 0-1000");
        // 「加高底行」（#6354）已移除，底行默认就和键行同高：不再是一个设置项，存着的旧值读取时丢掉。
        check(!AndroidLocalSettings.specs().containsKey("platform.android.tall_bottom_row"), "tall bottom row is no longer a setting");
        AndroidLocalSettings.Spec floatingX = AndroidLocalSettings.spec(AndroidLocalSettings.FLOATING_KEYBOARD_X);
        check(Integer.valueOf(0).equals(floatingX.accept(0)) && Integer.valueOf(1000).equals(floatingX.accept(1000))
            && floatingX.accept(-1) == null && floatingX.accept(1001) == null, "floating position range");

        Map<String, Object> raw = new LinkedHashMap<>();
        raw.put(AndroidLocalSettings.APP_THEME, "dongxue");
        raw.put(AndroidLocalSettings.ONE_HANDED, "middle");
        raw.put(AndroidLocalSettings.HANDWRITING_STROKE_WIDTH, 5L);
        raw.put("platform.android.future_setting", true);
        // 本机或备份里留着的已移除设置（#6354 的「加高底行」）和不认识的键一样丢掉，不让整份读取失败。
        raw.put("platform.android.tall_bottom_row", true);
        Map<String, Object> accepted = AndroidLocalSettings.accepted(raw);
        check(accepted.size() == 2, "unknown and invalid keys are dropped: " + accepted);
        check("dongxue".equals(accepted.get(AndroidLocalSettings.APP_THEME)), "valid choice kept");
        check(Integer.valueOf(5).equals(accepted.get(AndroidLocalSettings.HANDWRITING_STROKE_WIDTH)), "long normalised to integer");

        AndroidLocalSettings.Snapshot snapshot = new AndroidLocalSettings.Snapshot(accepted);
        check("dongxue".equals(snapshot.choice(AndroidLocalSettings.APP_THEME)), "explicit value wins");
        check("off".equals(snapshot.choice(AndroidLocalSettings.ONE_HANDED)), "dropped value reads its default");
        check(snapshot.has(AndroidLocalSettings.APP_THEME) && !snapshot.has(AndroidLocalSettings.ONE_HANDED), "has()");
        Map<String, Object> synced = snapshot.synced();
        check(synced.size() == 19, "nineteen synced keys, got " + synced.size());
        check(Boolean.FALSE.equals(synced.get(AndroidLocalSettings.SPLIT_KEYBOARD)), "split keyboard syncs its default");
        check("dongxue".equals(synced.get(AndroidLocalSettings.APP_THEME)), "synced carries explicit values");
        check(Boolean.TRUE.equals(synced.get(AndroidLocalSettings.KEY_POPUP)), "synced carries defaults");
        for (String local : new String[] {AndroidLocalSettings.INCOGNITO, AndroidLocalSettings.VOICE_CONTRIBUTE_AUDIO,
                AndroidLocalSettings.KEYBOARD_HEIGHT_ADJUSTMENT, AndroidLocalSettings.KEYBOARD_HEIGHT_ADJUSTMENT_LARGE,
                AndroidLocalSettings.FLOATING_KEYBOARD,
                AndroidLocalSettings.FLOATING_KEYBOARD_AUTO_LANDSCAPE,
                AndroidLocalSettings.FLOATING_KEYBOARD_X, AndroidLocalSettings.FLOATING_KEYBOARD_Y,
                AndroidLocalSettings.HARDWARE_CARET_CANDIDATES, AndroidLocalSettings.SPLIT_KEYBOARD_PHONE_LANDSCAPE,
                AndroidLocalSettings.TOOLBAR_FLOATING, AndroidLocalSettings.TOOLBAR_TEXT_EDIT,
                AndroidLocalSettings.TOOLBAR_LOCAL_INPUT, AndroidLocalSettings.BOTTOM_BAR,
                AndroidLocalSettings.BOTTOM_BAR_PHRASE, AndroidLocalSettings.BOTTOM_PADDING,
                AndroidLocalSettings.BOTTOM_PADDING_HEIGHT, AndroidLocalSettings.KEYBOARD_WIDTH_PERCENT,
                AndroidLocalSettings.KEYBOARD_POSITION_X, AndroidLocalSettings.DEVELOPER_DEBUG_OVERLAY,
                AndroidLocalSettings.DEVELOPER_LOGGING_ENABLED,
                AndroidLocalSettings.DEVELOPER_LOG_LEVEL, AndroidLocalSettings.DEVELOPER_INPUT_LOG,
                AndroidLocalSettings.MCP_RETENTION, AndroidLocalSettings.MCP_INPUT_EVENTS}) {
            check(!synced.containsKey(local), local + " never syncs");
        }
        check(snapshot.equals(new AndroidLocalSettings.Snapshot(new TreeMap<>(accepted))), "snapshots compare by value");
    }

    private static void rejectedWritesTouchNothing() throws IOException {
        Path directory = Files.createTempDirectory("android-local-settings");
        try {
            Path file = directory.resolve("state").resolve(AndroidLocalSettings.FILE_NAME);
            Map<String, Object> edits = new LinkedHashMap<>();
            edits.put(AndroidLocalSettings.INCOGNITO, "yes");
            boolean threw = false;
            try { AndroidLocalSettings.update(file, edits); } catch (IllegalArgumentException expected) { threw = true; }
            check(threw, "an invalid value is refused");
            edits.clear();
            edits.put("touch_one_handed", "left");
            threw = false;
            try { AndroidLocalSettings.update(file, edits); } catch (IllegalArgumentException expected) { threw = true; }
            check(threw, "an unknown key is refused");
            check(!Files.exists(file.getParent()), "a refused write creates nothing");

            Map<String, Object> cloud = new LinkedHashMap<>();
            cloud.put(AndroidLocalSettings.INCOGNITO, true);
            cloud.put(AndroidLocalSettings.ONE_HANDED, "middle");
            cloud.put("platform.android.key_sound_pack", "typewriter");
            check(AndroidLocalSettings.applySynced(file, cloud).explicit().isEmpty(),
                "local-only, invalid and foreign keys from the cloud are ignored");
            check(!Files.exists(file), "nothing to apply leaves the file alone");
        } finally {
            deleteTree(directory);
        }
    }

    private static void unreadableFilesReadAsDefaults() throws IOException {
        Path directory = Files.createTempDirectory("android-local-settings");
        try {
            Path file = directory.resolve(AndroidLocalSettings.FILE_NAME);
            check(AndroidLocalSettings.load(file).equals(AndroidLocalSettings.defaults()), "missing file reads as defaults");
            byte[] large = new byte[AndroidLocalSettings.MAX_BYTES + 1];
            Arrays.fill(large, (byte) ' ');
            Files.write(file, large);
            check(AndroidLocalSettings.load(file).equals(AndroidLocalSettings.defaults()), "oversized file reads as defaults");
            check(Files.size(file) == large.length, "reading never rewrites the file");
            Files.delete(file);
            Files.createDirectory(file);
            check(AndroidLocalSettings.load(file).equals(AndroidLocalSettings.defaults()), "a directory reads as defaults");
            Files.delete(file);
            Path outside = directory.resolve("outside-settings.json");
            Files.writeString(outside, "synthetic");
            Files.createLink(file, outside);
            check(!AndroidLocalSettings.privateFile(file), "a hard-linked settings file is refused");
        } finally {
            deleteTree(directory);
        }
    }

    private static void atomicWrite() throws IOException {
        Path directory = Files.createTempDirectory("android-local-settings");
        try {
            Path file = directory.resolve(AndroidLocalSettings.FILE_NAME);
            Files.write(file, "old".getBytes(StandardCharsets.UTF_8));
            AndroidLocalSettings.writeAtomically(file, "new".getBytes(StandardCharsets.UTF_8));
            check("new".equals(new String(Files.readAllBytes(file), StandardCharsets.UTF_8)), "content replaced");
            try (Stream<Path> entries = Files.list(directory)) {
                check(entries.count() == 1, "no temporary file is left behind");
            }
            boolean threw = false;
            try {
                AndroidLocalSettings.writeAtomically(file, new byte[AndroidLocalSettings.MAX_BYTES + 1]);
            } catch (IOException expected) {
                threw = true;
            }
            check(threw, "an oversized document is never written");
            check("new".equals(new String(Files.readAllBytes(file), StandardCharsets.UTF_8)), "refused write keeps the old file");
        } finally {
            deleteTree(directory);
        }
    }

    /** 分离式键盘开关：只收布尔值，写进去的值读得回来，删掉后回到默认的关；云端同步来的值照常写回。 */
    private static void splitKeyboardRoundTrip() throws IOException {
        AndroidLocalSettings.Spec spec = AndroidLocalSettings.spec(AndroidLocalSettings.SPLIT_KEYBOARD);
        check(spec.kind == AndroidLocalSettings.Spec.Kind.BOOLEAN && spec.synced, "split keyboard is a synced boolean");
        check(spec.accept("true") == null && spec.accept(1) == null, "split keyboard only accepts booleans");
        Path directory = Files.createTempDirectory("android-local-settings");
        try {
            Path file = directory.resolve("state").resolve(AndroidLocalSettings.FILE_NAME);
            Map<String, Object> edits = new LinkedHashMap<>();
            edits.put(AndroidLocalSettings.SPLIT_KEYBOARD, "on");
            boolean threw = false;
            try { AndroidLocalSettings.update(file, edits); } catch (IllegalArgumentException expected) { threw = true; }
            check(threw, "a non-boolean split keyboard value is refused");
            Map<String, Object> cloud = new LinkedHashMap<>();
            cloud.put(AndroidLocalSettings.SPLIT_KEYBOARD, "yes");
            check(AndroidLocalSettings.applySynced(file, cloud).explicit().isEmpty(), "an invalid synced value is ignored");
            check(!Files.exists(file), "ignoring it leaves the file alone");
            // 写入走 org.json 编码，check-host 的 android.jar 里只有桩，所以这里只核对写入前的校验和快照；真正落盘的往返由设备上的设置页覆盖。
            AndroidLocalSettings.Snapshot on = new AndroidLocalSettings.Snapshot(
                AndroidLocalSettings.accepted(Map.of(AndroidLocalSettings.SPLIT_KEYBOARD, true)));
            check(on.bool(AndroidLocalSettings.SPLIT_KEYBOARD) && on.has(AndroidLocalSettings.SPLIT_KEYBOARD), "an explicit on reads back");
            check(Boolean.TRUE.equals(on.synced().get(AndroidLocalSettings.SPLIT_KEYBOARD)), "an explicit on syncs");
            AndroidLocalSettings.Snapshot cleared = new AndroidLocalSettings.Snapshot(
                AndroidLocalSettings.accepted(Map.of(AndroidLocalSettings.SPLIT_KEYBOARD, "true")));
            check(!cleared.bool(AndroidLocalSettings.SPLIT_KEYBOARD) && !cleared.has(AndroidLocalSettings.SPLIT_KEYBOARD), "a stored non-boolean reads as off");
        } finally {
            deleteTree(directory);
        }
    }

    /** 设置页「键盘底部高度」滑块与两个旧字段之间的读写映射（#10447）。 */
    private static void bottomHeightSlider() {
        check(AndroidLocalSettings.bottomHeightDp(AndroidLocalSettings.defaults()) == 0,
            "a new user sees 0 dp, the same layout as before");
        AndroidLocalSettings.Snapshot legacy = new AndroidLocalSettings.Snapshot(AndroidLocalSettings.accepted(Map.of(
            AndroidLocalSettings.BOTTOM_PADDING, true, AndroidLocalSettings.BOTTOM_PADDING_HEIGHT, 96)));
        check(AndroidLocalSettings.bottomHeightDp(legacy) == 96, "an old user who turned bottom padding on sees the stored height");
        AndroidLocalSettings.Snapshot off = new AndroidLocalSettings.Snapshot(AndroidLocalSettings.accepted(Map.of(
            AndroidLocalSettings.BOTTOM_PADDING, false, AndroidLocalSettings.BOTTOM_PADDING_HEIGHT, 96)));
        check(AndroidLocalSettings.bottomHeightDp(off) == 0, "a stored height with the switch off shows 0");

        Map<String, Object> raise = AndroidLocalSettings.bottomHeightEdits(64);
        check(raise.size() == 2 && Boolean.TRUE.equals(raise.get(AndroidLocalSettings.BOTTOM_PADDING))
            && Integer.valueOf(64).equals(raise.get(AndroidLocalSettings.BOTTOM_PADDING_HEIGHT)),
            "a positive value turns the switch on and stores the height");
        Map<String, Object> zero = AndroidLocalSettings.bottomHeightEdits(0);
        check(zero.size() == 1 && Boolean.FALSE.equals(zero.get(AndroidLocalSettings.BOTTOM_PADDING))
            && !zero.containsKey(AndroidLocalSettings.BOTTOM_PADDING_HEIGHT),
            "zero turns the switch off and keeps the stored height");
        for (Map.Entry<String, Object> edit : raise.entrySet()) {
            check(AndroidLocalSettings.spec(edit.getKey()).accept(edit.getValue()) != null, "slider edits pass validation: " + edit.getKey());
            check(!AndroidLocalSettings.spec(edit.getKey()).synced, "the bottom height stays on this device: " + edit.getKey());
        }
        for (int value = KeyboardBottomBarPolicy.MIN_PADDING_DP; value <= KeyboardBottomBarPolicy.MAX_PADDING_DP;
                value += KeyboardBottomBarPolicy.PADDING_STEP_DP) {
            Map<String, Object> edits = AndroidLocalSettings.bottomHeightEdits(value);
            Map<String, Object> merged = new LinkedHashMap<>();
            merged.put(AndroidLocalSettings.BOTTOM_PADDING_HEIGHT, 96);
            merged.putAll(edits);
            AndroidLocalSettings.Snapshot saved = new AndroidLocalSettings.Snapshot(AndroidLocalSettings.accepted(merged));
            check(AndroidLocalSettings.bottomHeightDp(saved) == value, "slider round trip at " + value + " dp");
            if (value == 0) check(saved.integer(AndroidLocalSettings.BOTTOM_PADDING_HEIGHT) == 96, "zero keeps the previous height");
        }
    }

    /** 「键盘调整」确认时写哪些本地设置：只写生效且变了的项，抬高按「键盘底部高度」的口径存，内存里的快照与写盘取值规则相同。 */
    private static void keyboardAdjustEdits() {
        KeyboardAdjustPolicy.Availability all = KeyboardAdjustPolicy.Availability.of(false, false, false, false, false);
        KeyboardAdjustPolicy.Horizontal full = KeyboardAdjustPolicy.Horizontal.DEFAULT;
        check(AndroidLocalSettings.keyboardAdjustEdits(all, false, 24, 24, full, full).isEmpty(),
            "nothing changed writes nothing");
        Map<String, Object> raised = AndroidLocalSettings.keyboardAdjustEdits(all, false, 0, 48, full, full);
        check(raised.equals(Map.of(AndroidLocalSettings.BOTTOM_PADDING, true, AndroidLocalSettings.BOTTOM_PADDING_HEIGHT, 48)),
            "without the bottom bar the lift is the stored height: " + raised);
        Map<String, Object> withBar = AndroidLocalSettings.keyboardAdjustEdits(all, true, 0, 48, full, full);
        check(Integer.valueOf(88).equals(withBar.get(AndroidLocalSettings.BOTTOM_PADDING_HEIGHT)),
            "with the bottom bar shown the stored target includes its 40 dp: " + withBar);
        Map<String, Object> lowered = AndroidLocalSettings.keyboardAdjustEdits(all, true, 48, 0, full, full);
        check(lowered.equals(Map.of(AndroidLocalSettings.BOTTOM_PADDING, false)),
            "dragging the lift to 0 only turns the switch off and keeps the height: " + lowered);
        KeyboardAdjustPolicy.Horizontal narrow = new KeyboardAdjustPolicy.Horizontal(80, 0);
        Map<String, Object> resized = AndroidLocalSettings.keyboardAdjustEdits(all, false, 0, 0, full, narrow);
        check(resized.equals(Map.of(AndroidLocalSettings.KEYBOARD_WIDTH_PERCENT, 80, AndroidLocalSettings.KEYBOARD_POSITION_X, 0)),
            "width and position are written when they change: " + resized);
        check(AndroidLocalSettings.keyboardAdjustEdits(all, false, 0, 0, full,
            new KeyboardAdjustPolicy.Horizontal(100, 0)).equals(Map.of(AndroidLocalSettings.KEYBOARD_POSITION_X, 0)),
            "only the value that changed is written");
        KeyboardAdjustPolicy.Availability oneHanded = KeyboardAdjustPolicy.Availability.of(false, false, false, true, false);
        check(AndroidLocalSettings.keyboardAdjustEdits(oneHanded, false, 0, 16, full, narrow)
            .equals(Map.of(AndroidLocalSettings.BOTTOM_PADDING, true, AndroidLocalSettings.BOTTOM_PADDING_HEIGHT, 16)),
            "one-handed mode saves the lift but not the width it cannot show");
        KeyboardAdjustPolicy.Availability floating = KeyboardAdjustPolicy.Availability.of(true, false, false, false, false);
        check(AndroidLocalSettings.keyboardAdjustEdits(floating, false, 0, 16, full, narrow).isEmpty(),
            "a floating keyboard saves none of the docked-only values");
        for (Map.Entry<String, Object> edit : resized.entrySet())
            check(!AndroidLocalSettings.spec(edit.getKey()).synced, "keyboard adjustments stay on this device: " + edit.getKey());

        AndroidLocalSettings.Snapshot base = new AndroidLocalSettings.Snapshot(AndroidLocalSettings.accepted(Map.of(
            AndroidLocalSettings.BOTTOM_PADDING, true, AndroidLocalSettings.BOTTOM_PADDING_HEIGHT, 96)));
        AndroidLocalSettings.Snapshot applied = base.withEdits(lowered);
        check(!applied.bool(AndroidLocalSettings.BOTTOM_PADDING) && applied.integer(AndroidLocalSettings.BOTTOM_PADDING_HEIGHT) == 96,
            "the in-memory snapshot applies the edits like the file would");
        check(base.bool(AndroidLocalSettings.BOTTOM_PADDING), "withEdits leaves the original snapshot alone");
        check(base.withEdits(resized).integer(AndroidLocalSettings.KEYBOARD_WIDTH_PERCENT) == 80, "width applied in memory");
        boolean rejected = false;
        try {
            base.withEdits(Map.of(AndroidLocalSettings.KEYBOARD_WIDTH_PERCENT, 59));
        } catch (IllegalArgumentException expected) {
            rejected = true;
        }
        check(rejected, "withEdits rejects a value the file write would reject");
    }

    /** client-services 校验 `android_local` 用的表与这里的同步键逐项一致。 */
    private static void syncedKeysMatchClientCore() throws IOException {
        String source = new String(Files.readAllBytes(repoRoot().resolve(SYNC_SOURCE)), StandardCharsets.UTF_8);
        int start = source.indexOf("const ANDROID_LOCAL_SETTINGS");
        check(start >= 0, "ANDROID_LOCAL_SETTINGS not found in " + SYNC_SOURCE);
        int end = source.indexOf("\n];", start);
        String table = source.substring(start, end);
        Matcher ids = Pattern.compile("const APP_THEME_IDS: \\[&str; \\d+\\] = \\[([^\\]]*)\\];").matcher(source);
        check(ids.find(), "APP_THEME_IDS not found");
        table = table.replace("&APP_THEME_IDS", "&[" + ids.group(1) + "]");
        Matcher entry = Pattern.compile(
            "\"([a-z_.]+)\",\\s*LocalSetting::(Boolean|Choice\\(&\\[([^\\]]*)\\]\\)|Integer \\{([^}]*)\\})",
            Pattern.DOTALL).matcher(table);
        List<String> rustKeys = new ArrayList<>();
        while (entry.find()) {
            String key = entry.group(1);
            rustKeys.add(key);
            AndroidLocalSettings.Spec spec = AndroidLocalSettings.spec(key);
            check(spec.synced, key + " syncs on the Rust side but not here");
            if (entry.group(2).equals("Boolean")) {
                check(spec.kind == AndroidLocalSettings.Spec.Kind.BOOLEAN, key + " kind");
            } else if (entry.group(3) != null) {
                check(spec.kind == AndroidLocalSettings.Spec.Kind.CHOICE, key + " kind");
                List<String> choices = new ArrayList<>();
                Matcher quoted = Pattern.compile("\"([a-z_0-9]+)\"").matcher(entry.group(3));
                while (quoted.find()) choices.add(quoted.group(1));
                check(choices.equals(Arrays.asList(spec.choices())), key + " choices " + choices + " vs " + Arrays.asList(spec.choices()));
            } else {
                check(spec.kind == AndroidLocalSettings.Spec.Kind.INTEGER, key + " kind");
                String body = entry.group(4);
                check(number(body, "min") == spec.min && number(body, "max") == spec.max
                    && number(body, "step") == spec.step, key + " range");
            }
        }
        List<String> javaKeys = new ArrayList<>();
        for (AndroidLocalSettings.Spec spec : AndroidLocalSettings.specs().values()) if (spec.synced) javaKeys.add(spec.key);
        check(rustKeys.equals(javaKeys), "synced keys differ: Rust " + rustKeys + " vs Java " + javaKeys);
    }

    private static int number(String body, String name) {
        Matcher matcher = Pattern.compile(name + ":\\s*(-?\\d+)").matcher(body);
        check(matcher.find(), name + " missing in " + body);
        return Integer.parseInt(matcher.group(1));
    }

    private static void deleteTree(Path root) throws IOException {
        if (!Files.exists(root)) return;
        try (Stream<Path> paths = Files.walk(root)) {
            for (Path path : paths.sorted((a, b) -> b.getNameCount() - a.getNameCount()).toList()) Files.deleteIfExists(path);
        }
    }
}
