package app.msime.android;

import android.view.View;
import java.io.IOException;
import org.json.JSONException;
import org.json.JSONObject;

final class ImeToolbarEditor {
    private final MSIMEInputService s;
    private ToolbarEditorView view;
    private int generation;

    ImeToolbarEditor(MSIMEInputService s) {
        this.s = s;
    }

    View build() {
        view = new ToolbarEditorView(s, () -> {
            close();
            s.render();
        }, this::save);
        ViewPolicy.setUiDescription(view, "编辑工具栏面板");
        ViewPolicy.hide(view);
        return view;
    }

    void open() {
        if (view == null || s.hardwareKeysCollapsed()) {
            s.openHostPage("TOOLBAR_EDITOR");
            return;
        }
        s.closeToolbarPanels();
        s.closeCandidatePanel();
        load(++generation);
    }

    void close() {
        generation++;
        if (view == null || !ViewPolicy.isVisible(view)) return;
        ViewPolicy.hide(view);
        s.applyKeyboardAdjustAccessibility();
    }

    boolean visible() {
        return view != null && ViewPolicy.isVisible(view);
    }

    private void load(int requested) {
        String directory = s.preferencesDirectory;
        if (directory.isEmpty()) {
            s.notice("工具栏设置尚未就绪");
            return;
        }
        s.preferencesWorker.execute(() -> {
            JSONObject read;
            try {
                read = s.value(NativeClient.loadPreferences(directory)).getJSONObject("preferences");
            } catch (JSONException | RuntimeException | LinkageError error) {
                read = null;
            }
            JSONObject preferences = read;
            AndroidLocalSettings.Snapshot local = AndroidLocalSettings.load(s);
            s.main.post(() -> {
                if (requested != generation) return;
                if (preferences == null) s.notice("工具栏设置读取失败");
                else present(preferences, local);
            });
        });
    }

    private void present(JSONObject preferences, AndroidLocalSettings.Snapshot local) {
        view.show(ToolbarLayoutStore.read(preferences, local));
        view.setSurroundings(local.bool(AndroidLocalSettings.TOOLBAR_SYMBOL) && s.longSpaceLayoutActive(),
            local.bool(AndroidLocalSettings.TOOLBAR_HIDDEN), ToolbarLayoutStore.sizePercent(local), true);
        ViewPolicy.show(view);
        s.imeStyler.applySkin();
        s.render();
    }

    private void save(ToolbarEditPolicy.Layout before, ToolbarEditPolicy.Layout after) {
        ToolbarEditPolicy.Write write = ToolbarEditPolicy.diff(before, after);
        String directory = s.preferencesDirectory;
        s.preferencesWorker.execute(() -> {
            JSONObject saved = null;
            boolean failed = false;
            try {
                if (!write.local().isEmpty()) {
                    AndroidLocalSettings.update(s, write.local());
                    if (write.local().keySet().stream().anyMatch(key -> AndroidLocalSettings.spec(key).synced))
                        SyncSignals.markDirty(s, SyncSwitch.SETTINGS);
                }
                if (!write.shared().isEmpty()) {
                    JSONObject snapshot = s.value(NativeClient.loadPreferences(directory));
                    ToolbarLayoutStore.apply(snapshot.getJSONObject("preferences"), write.shared());
                    saved = s.value(NativeClient.savePreferences(directory,
                        PreferencesRevisionPolicy.read(snapshot.opt("revision"), -1), snapshot.toString()));
                    SyncSignals.markDirty(s, SyncSwitch.SETTINGS);
                }
            } catch (IOException | JSONException | RuntimeException | LinkageError error) {
                failed = true;
            }
            JSONObject result = saved;
            boolean lost = failed;
            s.main.post(() -> {
                s.toolbarEdited(result);
                if (!lost) return;
                s.notice("工具栏未能保存");
                if (visible()) load(generation);
            });
        });
    }
}
