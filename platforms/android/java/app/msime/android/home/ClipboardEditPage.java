package app.msime.android.home;

import app.msime.android.UiText;
import app.msime.android.DimensionPolicy;

import app.msime.android.DrawablePolicy;
import app.msime.android.ThemeColorPolicy;
import app.msime.android.LayoutPolicy;

import android.content.Context;
import android.os.Bundle;
import android.text.InputType;
import android.widget.EditText;
import android.widget.LinearLayout;
import android.widget.TextView;
import androidx.annotation.Nullable;
import androidx.core.view.WindowCompat;
import androidx.core.view.WindowInsetsCompat;
import androidx.fragment.app.FragmentActivity;
import androidx.lifecycle.MutableLiveData;
import androidx.lifecycle.ViewModel;
import androidx.lifecycle.ViewModelProvider;
import app.msime.android.ClipboardHistory;
import app.msime.android.ClipboardEditKey;
import app.msime.android.ClipboardHistoryPolicy;
import app.msime.android.ClipboardHistoryStore;
import app.msime.android.HostDeepLink;
import app.msime.android.KeyboardGeometry;
import app.msime.android.ViewPolicy;

/**
 * 编辑一条剪贴板历史（#5971）：键盘剪贴板面板里长按一条、点「编辑」打开这一页，应用里的剪贴板历史页（{@link ClipboardSearchPage}，#5973）也从行尾「编辑」打开它。上面是预填原文的多行输入框，可以用系统的选择手柄精确地删掉多余的字；下面是「取消」「保存」。
 *
 * <p>键盘里没有可输入的文本框，增删改放在应用里，和常用语（#5673）一样。键盘只传来认出这一条的安装级令牌（{@link ClipboardHistoryPolicy#EDIT_ENTRY_ARG}，由 {@link ClipboardEditKey} 生成），这一页在共享存储里找到那一条再显示；文字本身不经过 Intent。深链参数都带外部标记，写回要用户自己点「保存」。
 *
 * <p>保存经 {@link ClipboardHistoryStore#replace}：条目留在原位，时间戳和固定状态不变；改成已有的文字时两条合并成一条；那一条已经被删掉或清空时说出来，不悄悄失败。保存或取消后，从键盘打开的回到原来的应用，接着就能在键盘里插入改好的那条；从剪贴板历史页打开的弹回那一页。
 */
public final class ClipboardEditPage extends ColumnDetailPage {
    private enum State { LOADING, READY, MISSING, FAILED }

    /** 输入框里的草稿，见 {@link Draft}；{@link #onCreate} 里取到。 */
    private Draft draft;
    @Nullable private TextView save;

    /**
     * 输入框里的文字。放在 ViewModel 里而不是 Fragment 的字段上：旋转、换深浅模式、分屏改尺寸会重建 Activity，Fragment 换成新实例，字段回到初始值，用户改到一半的文字会被原文盖掉。ViewModel 跨这类重建保留，原文和保存状态也一起保留，避免重读已经被保存替换掉的旧条目键。
     *
     * <p>不放进 `onSaveInstanceState` 的 Bundle：输入框不限长，一大段文字可能超出 Binder 事务的上限。代价是进程被系统杀掉后草稿不保留，回来时显示原文。
     */
    public static final class Draft extends ViewModel {
        /** 还没读到原文时为 null。 */
        @Nullable String text;
        @Nullable String original;
        State state = State.LOADING;
        boolean saving;
        final MutableLiveData<SaveCompletion> completed = new MutableLiveData<>();
    }

    /** 非空对象表示有待交付结果；其 result 为 null 时表示保存失败。 */
    private static final class SaveCompletion {
        @Nullable final ClipboardHistoryPolicy.EditResult result;

        SaveCompletion(@Nullable ClipboardHistoryPolicy.EditResult result) {
            this.result = result;
        }
    }

    @Override public void onCreate(@Nullable Bundle saved) {
        super.onCreate(saved);
        draft = new ViewModelProvider(this).get(Draft.class);
    }

    @Override protected void onColumnReady(Bundle args) {
        if (draft.state == State.LOADING) load(args.getString(ClipboardHistoryPolicy.EDIT_ENTRY_ARG));
        render();
        draft.completed.observe(getViewLifecycleOwner(), this::saved);
    }

    @Override protected void onContentDestroyed() {
        save = null;
    }

    private void load(@Nullable String key) {
        if (key == null || key.isEmpty()) {
            draft.state = State.MISSING;
            return;
        }
        HostTask.run(this, context -> find(context, key), found -> {
            if (found == null) {
                draft.state = State.FAILED;
            } else if (found.isEmpty()) {
                draft.state = State.MISSING;
            } else {
                draft.original = found;
                if (draft.text == null) draft.text = found;
                draft.state = State.READY;
            }
            render();
        });
    }

    /** 在共享存储里按键找那一条；找不到时为空串。读不出来时抛异常，由 {@link HostTask} 交回 null。 */
    private static String find(Context context, String key) {
        for (ClipboardHistory.Item item : ClipboardHistoryStore.forContext(context).load()) {
            String current = ClipboardEditKey.editKey(context, item.timestamp(), item.text());
            if (current != null && key.equals(current)) return item.text();
        }
        return "";
    }

    private void render() {
        LinearLayout target = contentColumn();
        if (target == null) return;
        Context context = requireContext();
        target.removeAllViews();
        save = null;
        GroupCard card = GroupCard.add(target, UiText.label("剪贴板记录"));
        switch (draft.state) {
            case LOADING -> card.note(UiText.label("正在读取…"));
            case MISSING -> card.note(ClipboardHistoryPolicy.editMessage(ClipboardHistoryPolicy.EditResult.NOT_FOUND));
            case FAILED -> card.note(UiText.label("剪贴板历史读取失败，请稍后重试"));
            case READY -> {
                EditText input = ViewPolicy.styledInput(context, Ui.TEXT_ROW_TITLE, 400, ThemeColorPolicy.text(context));
                input.setHint("剪贴板记录的文字");
                input.setInputType(InputType.TYPE_CLASS_TEXT | InputType.TYPE_TEXT_FLAG_MULTI_LINE);
                ViewPolicy.setTopStart(input);
                ViewPolicy.setMinLines(input, 4);
                ViewPolicy.clearBackground(input);
                input.setHintTextColor(ThemeColorPolicy.subText(context));
                ViewPolicy.setSymmetricPaddingDp(context, input, 16, 14);
                input.setText(draft.text);
                input.setContentDescription("剪贴板记录的文字");
                card.card().addView(input, LayoutPolicy.matchWidthWrapParams());
                ViewPolicy.afterTextChanged(input, text -> {
                    draft.text = text.toString();
                    refresh();
                });
                card.footer(UiText.label("保存后替换原来那一条，位置和固定状态不变；改成已有的文字时两条合并成一条。"));
                // 只 requestFocus 不会弹键盘：从剪贴板历史页点「编辑」是在同一个窗口里压页，系统不会替新输入框弹键盘，SettingsNavigator.push 还会先收起历史页搜索框的键盘（#10074），所以这里自己弹，进页就能改。
                input.requestFocus();
                input.setSelection(input.length());
                WindowCompat.getInsetsController(requireActivity().getWindow(), input).show(WindowInsetsCompat.Type.ime());
            }
        }

        LinearLayout buttons = LayoutPolicy.row(context);
        LinearLayout.LayoutParams buttonsParams = LayoutPolicy.matchWidthWrapParams();
        buttonsParams.topMargin = DimensionPolicy.pixels(context, Ui.GROUP_GAP);
        target.addView(buttons, buttonsParams);
        boolean editing = draft.state == State.READY;
        TextView cancel = ViewPolicy.textButton(context, editing ? "取消" : "返回", 16, 600, ThemeColorPolicy.accent(context),
            ViewPolicy.ripple(context, ThemeColorPolicy.rowBackground(context), DimensionPolicy.pixels(context, Ui.GROUP_RADIUS)),
            Ui.ACTION_BUTTON_MIN_HEIGHT, this::leave);
        buttons.addView(cancel, LayoutPolicy.weightedHeightPxParams(DimensionPolicy.pixels(context, Ui.ACTION_BUTTON_MIN_HEIGHT), 1f));
        if (editing) {
            TextView primary = ViewPolicy.textButton(context, "保存", 16, 600, ThemeColorPolicy.onAccent(context), null,
                Ui.ACTION_BUTTON_MIN_HEIGHT, this::submit);
            LinearLayout.LayoutParams primaryParams = LayoutPolicy.weightedHeightPxParams(DimensionPolicy.pixels(context, Ui.ACTION_BUTTON_MIN_HEIGHT), 1f);
            primaryParams.setMarginStart(DimensionPolicy.pixels(context, 12));
            buttons.addView(primary, primaryParams);
            save = primary;
        }
        refresh();
    }

    /** 「保存」只在文字有内容、和原文不同、没有正在保存时可点。 */
    private void refresh() {
        TextView button = save;
        Context context = getContext();
        if (button == null || context == null) return;
        boolean ready = !draft.saving && draft.original != null && ClipboardHistoryPolicy.hasText(draft.text)
            && !draft.original.equals(draft.text);
        button.setText(draft.saving ? "正在保存…" : "保存");
        ViewPolicy.setEnabled(button, ready);
        ViewPolicy.setTextColor(button, ready ? ThemeColorPolicy.onAccent(context) : ThemeColorPolicy.subText(context));
        int fill = ready ? ThemeColorPolicy.accent(context)
            : ThemeColorPolicy.color(context, com.google.android.material.R.attr.colorSurfaceContainerHighest);
        ViewPolicy.setBackground(button, ViewPolicy.ripple(context, fill, DimensionPolicy.pixels(context, Ui.GROUP_RADIUS)));
    }

    private void submit() {
        String from = draft.original;
        String to = draft.text;
        if (draft.saving || from == null || to == null || !ClipboardHistoryPolicy.hasText(to) || from.equals(to)) return;
        draft.saving = true;
        refresh();
        Draft pending = draft;
        // 后台写入不能随视图销毁撤销；只发布数据，由当前视图消费结果。
        HostTask.run(this, context -> {
            ClipboardHistoryPolicy.EditResult result;
            try {
                result = ClipboardHistoryStore.forContext(context).replace(from, to);
            } catch (RuntimeException | LinkageError error) {
                result = null;
            }
            pending.completed.postValue(new SaveCompletion(result));
            return Boolean.TRUE;
        }, ignored -> { });
    }

    private void saved(@Nullable SaveCompletion completion) {
        if (completion == null) return;
        draft.completed.setValue(null);
        draft.saving = false;
        ClipboardHistoryPolicy.EditResult result = completion.result;
        if (result == null) {
            MsToast.show(requireContext(), "保存失败，请稍后重试");
            refresh();
            return;
        }
        MsToast.show(requireContext(), ClipboardHistoryPolicy.editMessage(result));
        switch (result) {
            case SAVED, MERGED -> leave();
            case NOT_FOUND -> {
                draft.state = State.MISSING;
                render();
            }
            case INVALID -> refresh();
        }
    }

    /**
     * 关掉这一页。键盘在别的应用的输入框里打开时（{@link #returnsToCaller}）还要回到那个应用，用户要回去接着输入；从应用里的剪贴板历史页（#5973）打开、或键盘在水杉自己的输入框里打开时只弹回上一页。
     */
    private void leave() {
        FragmentActivity activity = getActivity();
        if (activity == null) return;
        activity.getOnBackPressedDispatcher().onBackPressed();
        if (returnsToCaller(getArguments())) activity.moveTaskToBack(true);
    }

    /**
     * 编辑页、剪贴板历史页做完之后要不要回到原来的应用：参数是深链读进来的（带 {@link HostDeepLink#ARG_EXTERNAL}），并且键盘说明当前输入框属于别的应用（{@link ClipboardHistoryPolicy#RETURN_TO_CALLER_ARG}）。
     *
     * <p>只看外部标记不够：用户在水杉自己的输入框里打字时，键盘的深链也带着它，`moveTaskToBack` 会把水杉自己送到后台。别的应用伪造这个参数也只会让这一页在用户操作之后退到后台，属于导航。
     */
    static boolean returnsToCaller(@Nullable Bundle args) {
        return args != null && args.getBoolean(HostDeepLink.ARG_EXTERNAL, false)
            && args.getBoolean(ClipboardHistoryPolicy.RETURN_TO_CALLER_ARG, false);
    }
}
