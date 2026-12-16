package app.msime.android.home;

import android.content.Context;
import android.text.InputType;
import android.widget.EditText;
import android.widget.LinearLayout;
import android.widget.TextView;
import androidx.fragment.app.Fragment;
import app.msime.android.EnglishSwipeSymbols;
import app.msime.android.LayoutPolicy;
import app.msime.android.LetterHintTable;
import app.msime.android.ThemeColorPolicy;
import app.msime.android.ViewPolicy;
import java.util.HashMap;
import java.util.Locale;
import java.util.Map;
import org.json.JSONObject;

/** 每排字母分成左右两行，窄屏也能点中每个键。关闭面板放弃草稿，保存时只写改过的键。 */
final class EnglishSwipeSymbolsSheet {
    private final Fragment owner;
    private final SettingsSheet sheet;
    private final Runnable saved;
    private final Map<String, String> draft;
    private final Map<String, TextView> keys = new HashMap<>();
    private final TextView reset;
    private final TextView save;
    private final TextView cancel;

    EnglishSwipeSymbolsSheet(Fragment owner, JSONObject preferences, Runnable saved) {
        this.owner = owner;
        this.saved = saved;
        draft = new HashMap<>(EnglishSwipeSymbols.read(preferences));
        Context context = owner.requireContext();
        sheet = new SettingsSheet(context, "英文键盘滑动符号", null);
        for (String row : new String[] {"qwert", "yuiop", "asdfg", "hjkl", "zxcv", "bnm"}) {
            LinearLayout line = LayoutPolicy.row(context);
            for (int index = 0; index < row.length(); index++) {
                String letter = row.substring(index, index + 1);
                TextView key = ViewPolicy.textButton(context, "", Ui.TEXT_ROW_TITLE, 500,
                    ThemeColorPolicy.text(context), ViewPolicy.ripple(context), 56, () -> edit(letter));
                keys.put(letter, key);
                line.addView(key, LayoutPolicy.weightedWrapParams(1f));
            }
            sheet.add(line);
        }
        refresh();
        LinearLayout actions = LayoutPolicy.row(context);
        reset = action(actions, "恢复默认", () -> { draft.clear(); refresh(); });
        cancel = action(actions, "取消", sheet::dismiss);
        save = action(actions, "保存", this::save);
        sheet.add(actions);
    }

    void show() { sheet.show(); }

    private TextView action(LinearLayout row, String title, Runnable clicked) {
        Context context = row.getContext();
        TextView button = ViewPolicy.textButton(context, title, Ui.TEXT_ROW_TITLE, 500,
            ThemeColorPolicy.accent(context), ViewPolicy.ripple(context), 48, clicked);
        row.addView(button, LayoutPolicy.weightedWrapParams(1f));
        return button;
    }

    private void refresh() {
        keys.forEach((letter, key) -> {
            String symbol = LetterHintTable.hint(letter, true, draft);
            String title = letter.toUpperCase(Locale.ROOT);
            key.setText(title + "\n" + (symbol == null ? "空" : symbol));
            key.setContentDescription(title + " 键，" + (symbol == null ? "不输入" : symbol));
            ViewPolicy.setTextColor(key, draft.containsKey(letter)
                ? ThemeColorPolicy.accent(key.getContext()) : ThemeColorPolicy.text(key.getContext()));
        });
    }

    private void edit(String letter) {
        InputDialog dialog = new InputDialog(owner.requireContext(), letter.toUpperCase(Locale.ROOT) + " 键角标", null);
        EditText field = dialog.addField("留空不输入", LetterHintTable.hint(letter, true, draft),
            InputType.TYPE_CLASS_TEXT | InputType.TYPE_TEXT_FLAG_NO_SUGGESTIONS);
        dialog.preserveWhitespace().setValidator(values -> {
            boolean valid = EnglishSwipeSymbols.valid(values.get(0));
            dialog.showStatus(valid ? null : "请输入一个非空白字符，⮕ 保留给切换拼音", true);
            return valid;
        }).setPrimary("确定", values -> {
            String symbol = values.get(0);
            if (symbol.equals(LetterHintTable.hint(letter, true))) draft.remove(letter);
            else draft.put(letter, symbol);
            refresh();
        });
        dialog.show();
        field.selectAll();
    }

    private void setEnabled(boolean enabled) {
        for (TextView key : keys.values()) ViewPolicy.setEnabled(key, enabled);
        ViewPolicy.setEnabled(reset, enabled);
        ViewPolicy.setEnabled(cancel, enabled);
        ViewPolicy.setEnabled(save, enabled);
    }

    private void save() {
        setEnabled(false);
        KeyboardSheets.save(owner, preferences -> {
            if (draft.isEmpty()) preferences.remove(EnglishSwipeSymbols.PREFERENCE);
            else preferences.put(EnglishSwipeSymbols.PREFERENCE, new JSONObject(draft));
        }, () -> { sheet.dismiss(); saved.run(); }, () -> setEnabled(true));
    }
}
