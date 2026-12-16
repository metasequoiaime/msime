package app.msime.android.home;

import app.msime.android.DimensionPolicy;
import app.msime.android.ImageViewPolicy;
import app.msime.android.KeyboardSkin;

import app.msime.android.ThemeColorPolicy;
import app.msime.android.NumberPolicy;
import app.msime.android.UiText;

import android.content.res.ColorStateList;
import android.os.Bundle;
import android.view.LayoutInflater;
import android.view.View;
import android.view.ViewGroup;
import android.view.inputmethod.InputMethodManager;
import android.widget.ImageView;
import android.widget.LinearLayout;
import android.widget.TextView;
import androidx.annotation.DrawableRes;
import androidx.annotation.NonNull;
import androidx.annotation.Nullable;
import androidx.annotation.StringRes;
import androidx.core.widget.NestedScrollView;
import app.msime.android.AndroidLocalSettings;
import app.msime.android.DrawablePolicy;
import app.msime.android.AppEdition;
import app.msime.android.FirstRunPreparation;
import app.msime.android.HostDeepLink;
import app.msime.android.KeyboardHeightPolicy;
import app.msime.android.KeyboardHeightSettingPolicy;
import app.msime.android.KeyboardScheme;
import app.msime.android.R;
import app.msime.android.SchemePreferences;
import app.msime.android.TextPolicy;
import app.msime.android.TouchKeyStyle;
import app.msime.android.ViewPolicy;
import app.msime.android.core.InputViewValuePolicy;
import app.msime.android.core.InputViewValuePolicy;
import app.msime.android.NativeClient;
import com.google.android.material.button.MaterialButton;
import java.util.ArrayList;
import java.util.List;
import org.json.JSONObject;

/**
 * 设置 tab：键盘有没有设置好、现在是什么样、一个试用入口，以及各组设置的入口。
 *
 * <p>按设计的 Android 设置首页排。状态卡回答决定键盘能不能用的两件事——系统里启用了没有、是不是默认输入法——并把补上缺的那一步的操作放在旁边；卡里还有系统输入法设置的链接和整宽的「试用键盘」。下面的分组按 P11：[皮肤, 键盘] [输入, 表达, 词库, 常用语] [AI 润色与回复, 插件] [语音输入, 手写输入] [开发者选项]，每行的副标题是当前值，点开经 {@link SettingsNavigator#open} 压入详情页。搜索胶囊同时找 {@link PageId} 的标题与关键词和本页各行。
 */
public final class KeyboardFragment extends HomeTabFragment {

    @Nullable private JSONObject snapshot;
    private AndroidLocalSettings.Snapshot local = AndroidLocalSettings.defaults();
    /** The current scheme's title for the status line, or null until the preferences are read. */
    @Nullable private String schemeTitle;
    @Nullable private KeyboardSkin selectedSkin;
    private final android.view.ViewTreeObserver.OnWindowFocusChangeListener focusWatch = focused -> {
        if (focused && isAdded() && !isHidden()) renderStatus();
    };
    private boolean loaded;
    @Nullable private TextView pendingChoices;
    private boolean prepared = true;
    @Nullable private FirstRunPreparation.Listener preparationListener;
    /** 首页的一行和搜索按什么文字匹配它。 */
    private record HomeRow(PageId page, @DrawableRes int icon, String title, HomeNavGroup.Row row) {}
    private final ArrayList<HomeRow> homeRows = new ArrayList<>(9);

    @Override public View onCreateView(@NonNull LayoutInflater inflater, @Nullable ViewGroup parent,
                                       @Nullable Bundle state) {
        return inflater.inflate(R.layout.page_keyboard, parent, false);
    }

    @Override public void onViewCreated(@NonNull View view, @Nullable Bundle state) {
        View card = view.findViewById(R.id.keyboard_status_card);
        ViewPolicy.setBackground(card, DrawablePolicy.rounded(ThemeColorPolicy.card(requireContext()),
            DimensionPolicy.pixels(requireContext(), Ui.NAV_GROUP_RADIUS)));

        MaterialButton trial = view.findViewById(R.id.keyboard_try);
        // 这里和 Apple 一样打开一个输入框而不是系统的输入法选择器：试用键盘就是用它打字，选择器只能把它换走。试用入口打开 AI 对话二级页并弹出键盘。
        ViewPolicy.bindClick(trial, () -> {
            if (getActivity() instanceof HomeActivity home) home.openChat();
        });

        TextView system = view.findViewById(R.id.keyboard_system_settings);
        ViewPolicy.setUiText(system, "系统输入法设置 ›");
        ViewPolicy.bindClick(system, this::openInputMethodSettings);

        pendingChoices = ViewPolicy.label(requireContext(), "", 14, ThemeColorPolicy.accent(requireContext()));
        ViewPolicy.setMinimumHeightDp(requireContext(), pendingChoices, 48);
        ((LinearLayout) card).addView(pendingChoices);
        ViewPolicy.bindClick(pendingChoices, () -> OnboardingChoices.sync(requireContext(), result -> {
            if (!isAdded() || getView() == null) return;
            reload();
        }));
        ViewPolicy.hide(pendingChoices);

        // The system's input method picker is a dialog over this window, so there is no resume when it closes; the returning focus is the only sign the default may have changed.
        view.getViewTreeObserver().addOnWindowFocusChangeListener(focusWatch);

        SearchPill search = view.findViewById(R.id.keyboard_search);
        search.setHint(getString(R.string.keyboard_search_hint));
        ImageView clearSearch = ImageViewPolicy.iconButton(requireContext(),
            android.R.drawable.ic_menu_close_clear_cancel, ThemeColorPolicy.subText(requireContext()),
            UiText.translate(requireContext(), "清除搜索并返回设置首页"), 48, () -> {
                search.field().setText("");
                // 清除后恢复首页并离开输入状态，避免还得再次打开键盘逐字删除。
                view.setFocusableInTouchMode(true);
                view.requestFocus();
                InputMethodManager keyboard = requireContext().getSystemService(InputMethodManager.class);
                if (keyboard != null) keyboard.hideSoftInputFromWindow(search.getWindowToken(), 0);
            });
        ViewPolicy.hide(clearSearch);
        search.addView(clearSearch, new LinearLayout.LayoutParams(
            DimensionPolicy.pixels(requireContext(), 48), DimensionPolicy.pixels(requireContext(), 48)));
        search.setOnQueryChange(query -> {
            ViewPolicy.setVisible(clearSearch, search.field().length() > 0);
            applySearch();
        });

        View bar = view.findViewById(R.id.keyboard_bar);
        int threshold = DimensionPolicy.pixels(requireContext(), Ui.COLLAPSE_THRESHOLD);
        NestedScrollView scroll = view.findViewById(R.id.keyboard_scroll);
        scroll.setOnScrollChangeListener(
            (NestedScrollView.OnScrollChangeListener) (scrolled, x, y, oldX, oldY) -> {
                boolean collapsed = y > threshold;
                if (collapsed == ViewPolicy.isVisible(bar)) return;
                bar.animate().cancel();
                if (collapsed) {
                    ViewPolicy.show(bar);
                    bar.animate().alpha(1f).setDuration(Ui.APP_BAR_FADE_MILLIS).start();
                } else {
                    ViewPolicy.setInvisible(bar);
                    bar.setAlpha(0f);
                }
            });
        // 和 DetailPage 一样：底部留出 tab 栏加系统导航栏的高度，键盘弹出时改留键盘的高度，最后一组和搜索结果才能滚到可见处。
        PageInsetsPolicy.bind(scroll);
        buildRows(view);
        render();
        reload();

        // Preparation is silent while it works out and while it is done; it only takes the screen
        // when the keyboard cannot reach the Engine, which is the one case the user has to know.
        TextView preparation = view.findViewById(R.id.keyboard_preparation);
        ViewPolicy.setBackground(preparation, DrawablePolicy.rounded(ThemeColorPolicy.page(requireContext()), DimensionPolicy.pixels(requireContext(), 12)));
        ViewPolicy.bindClick(preparation, () -> FirstRunPreparation.retry(requireContext()));
        preparationListener = status -> {
            if (!isAdded()) return;
            switch (status) {
                case RUNNING -> {
                    preparation.setText(R.string.preparation_running);
                    ViewPolicy.setClickable(preparation, false);
                    ViewPolicy.show(preparation);
                }
                case FAILED -> {
                    String reason = FirstRunPreparation.failure();
                    // 原因直接写在提示里：出问题的多是别人手里的手机，没法让用户连电脑看 logcat。
                    if (reason.isEmpty()) preparation.setText(R.string.preparation_failed);
                    else preparation.setText(getString(R.string.preparation_failed_reason, reason));
                    ViewPolicy.setClickable(preparation, true);
                    ViewPolicy.show(preparation);
                }
                default -> {
                    ViewPolicy.hide(preparation);
                    // The store only becomes readable once preparation finishes, so the rows have
                    // to be asked again; otherwise they keep saying 尚未准备 until the tab is left.
                    reload();
                }
            }
        };
        FirstRunPreparation.observe(preparationListener);
    }

    @Override public void onDestroyView() {
        if (preparationListener != null) FirstRunPreparation.stopObserving(preparationListener);
        preparationListener = null;
        View view = getView();
        if (view != null) view.getViewTreeObserver().removeOnWindowFocusChangeListener(focusWatch);
        homeRows.clear();
        pendingChoices = null;
        super.onDestroyView();
    }

    // The keyboard's own pickers write the same file, so what this tab shows can go stale while
    // the user is in the keyboard rather than in here.
    // Notices are fetched when the app home comes on screen; the shared store caches the feed for a minute.
    @Override protected void onBecameVisible() {
        OnboardingChoices.sync(requireContext(), result -> { if (getView() != null) reload(); });
        reload();
        View view = getView();
        if (view != null) NoticeBanner.load(this, view.findViewById(R.id.keyboard_notices));
    }

    private void reload() {
        HostTask.run(this, context -> {
            boolean ready = HostStore.prepared(context);
            JSONObject loadedSnapshot = ready ? HostStore.loadPreferences(context) : null;
            // 应用主题要读本地设置文件并调两次 Rust 解析，留在工作线程做；主线程只比较缓存的季节。
            if (loadedSnapshot != null) AppThemeController.follow(context, loadedSnapshot.optJSONObject("preferences"));
            JSONObject preferences = loadedSnapshot == null ? null : loadedSnapshot.optJSONObject("preferences");
            KeyboardSkin skin = preferences == null ? null : HostStore.keyboardSkin(context, preferences,
                AppMode.dark(context), HostStore.seed(context));
            return new Object[] {ready, loadedSnapshot, AndroidLocalSettings.load(context), skin};
        }, result -> {
            if (result != null) {
                prepared = Boolean.TRUE.equals(result[0]);
                snapshot = result[1] instanceof JSONObject value ? value : null;
                if (result[2] instanceof AndroidLocalSettings.Snapshot settings) local = settings;
                selectedSkin = result[3] instanceof KeyboardSkin skin ? skin : null;
                if (result[1] instanceof JSONObject value) {
                    snapshot = value;
                    JSONObject preferences = value.optJSONObject("preferences");
                    // The colour mode may have been changed in the keyboard, the shared settings page or by sync since the host last looked; a change recreates this activity in the new mode.
                    AppMode.follow(requireContext(), preferences);
                    // 应用主题同理：换了主题或换了季节，HomeActivity 用新季节重建。
                    if (getActivity() instanceof HomeActivity home) home.recreateIfSeasonChanged();
                }
            }
            loaded = true;
            render();
        });
    }

    /** P11 的四组行；只建一次，值随偏好原地改写。 */
    private void buildRows(View view) {
        LinearLayout rows = view.findViewById(R.id.keyboard_rows);
        rows.removeAllViews();
        homeRows.clear();
        HomeNavGroup appearance = HomeNavGroup.add(rows);
        row(appearance, PageId.SKINS, R.drawable.ic_ms_palette);
        row(appearance, PageId.KEYBOARD_OPTIONS, R.drawable.ic_ms_keyboard);
        HomeNavGroup typing = HomeNavGroup.add(rows);
        row(typing, PageId.TYPING, R.drawable.ic_ms_text_fields);
        row(typing, PageId.EXPRESSION, R.drawable.ic_ms_translate);
        row(typing, PageId.LEXICON, R.drawable.ic_ms_menu_book);
        row(typing, PageId.PHRASES, R.drawable.ic_ms_chat);
        HomeNavGroup ai = HomeNavGroup.add(rows);
        row(ai, PageId.AI_SETTINGS, R.drawable.ic_ms_star);
        // 插件和 AI 一样是「工具」：共享设置页把它们放在同一组（`settings-page-registry.ts` 的「工具」）。
        row(ai, PageId.PLUGINS, R.drawable.ic_ms_extension);
        HomeNavGroup other = HomeNavGroup.add(rows);
        row(other, PageId.VOICE, R.drawable.ic_ms_mic);
        row(other, PageId.HANDWRITING, R.drawable.ic_ms_edit);
        if (android.os.Build.VERSION.SDK_INT >= 33) {
            other.add(R.drawable.ic_ms_translate, UiText.label("应用语言"), null, () ->
                startActivity(new android.content.Intent(android.provider.Settings.ACTION_APP_LOCALE_SETTINGS,
                    android.net.Uri.fromParts("package", requireContext().getPackageName(), null))));
        }
        HomeNavGroup developer = HomeNavGroup.add(rows);
        row(developer, PageId.DEVELOPER, R.drawable.ic_ms_build);
    }

    private void row(HomeNavGroup group, PageId page, @DrawableRes int icon) {
        HomeNavGroup.Row row = group.add(icon, UiText.label(page.title()), null, () -> open(page));
        homeRows.add(new HomeRow(page, icon, page.title(), row));
    }

    private void open(PageId page) {
        SettingsNavigator.open(requireContext(), page, null);
    }

    /** 打开一条搜索结果：命中了关键词时把它作为目标交给页面（{@link HostDeepLink#ARG_ROW}），页面切到它所在的分类并滚过去；查询命中结果标题时（{@link SettingsSearchAnchorPolicy#target}）和首页那一行一样打开。 */
    private void openResult(PageId page, @Nullable String anchor) {
        if (anchor == null) {
            open(page);
            return;
        }
        Bundle args = new Bundle();
        args.putString(HostDeepLink.ARG_ROW, anchor);
        SettingsNavigator.open(requireContext(), page, args);
    }

    private void render() {
        View view = getView();
        if (view == null) return;
        JSONObject preferences = snapshot == null ? null : snapshot.optJSONObject("preferences");

        // Three states, and they are not the same sentence: still reading, never prepared, and
        // prepared but unreadable. A fresh install is the second one, and calling that a failure
        // sends the user looking for a fault instead of at the one step that is missing.
        String pending = !loaded ? "读取中…" : prepared ? "读取失败" : "尚未准备";
        String scheme = pending;
        String skin = pending;
        if (preferences != null) {
            // The page's own night mode stands in for the system's, as the keyboard's does: with `theme` on 跟随系统 the host follows the system, and with it forced the resolver never asks.
            AppEdition edition = AppEdition.current();
            KeyboardScheme selected = SchemePreferences.storedScheme(preferences, edition);
            skin = selectedSkin == null ? "读取中…" : selectedSkin.title();
            scheme = selected.title(InputViewValuePolicy.textOr(preferences, "wubi_profile", KeyboardScheme.WUBI_86));
        }
        schemeTitle = preferences == null ? null : scheme;
        for (HomeRow entry : homeRows) {
            String value = preferences == null ? pending : value(entry.page(), preferences, skin, scheme);
            boolean externalName = entry.page() == PageId.SKINS && selectedSkin != null && selectedSkin.designed();
            entry.row().setValue(externalName ? value : UiText.label(value));
        }
        renderStatus();
        applySearch();
    }

    /** 每行副标题上的当前值。 */
    private String value(PageId page, JSONObject preferences, String skin, String scheme) {
        switch (page) {
            case SKINS: return skin;
            case KEYBOARD_OPTIONS: return keysSummary(preferences, local,
                requireContext().getResources().getConfiguration().smallestScreenWidthDp);
            case TYPING: return scheme;
            case EXPRESSION:
                return preferences.optBoolean("chinese_punctuation", true) ? "中文标点" : "英文标点";
            case LEXICON:
                return preferences.optBoolean("learning", true) ? "记忆新词已开" : "记忆新词已关";
            case VOICE: return voiceLanguage(preferences);
            case HANDWRITING: return handwritingMode(local);
            case DEVELOPER: return developerSummary(local);
            default: return "";
        }
    }

    // ---- search ----

    /**
     * 按搜索胶囊里的文字过滤。
     *
     * <p>有查询时状态卡、通知和分组让开，下面列出两类结果：本页标题或当前值命中的行，以及标题或关键词命中的其他可搜索页面（{@link PageId#matches}），后者的副标题是命中的那个设置项。什么都没找到时明说，而不是留一页空白。
     */
    private void applySearch() {
        View view = getView();
        if (view == null) return;
        String query = TextPolicy.lowercase(SettingsSearchAnchorPolicy.normalizeQuery(
            ((SearchPill) view.findViewById(R.id.keyboard_search)).query(),
            NativeClient::traditionalToSimplified));
        boolean active = !query.isEmpty();
        ViewPolicy.setVisible(view.findViewById(R.id.keyboard_notices), !active);
        ViewPolicy.setVisible(view.findViewById(R.id.keyboard_status_card), !active);
        ViewPolicy.setVisible(view.findViewById(R.id.keyboard_rows), !active);
        LinearLayout results = view.findViewById(R.id.keyboard_search_results);
        results.removeAllViews();
        ViewPolicy.setVisible(results, active);
        int shown = 0;
        if (active) {
            HomeNavGroup group = null;
            List<PageId> listed = new ArrayList<>(homeRows.size());
            for (HomeRow entry : homeRows) {
                CharSequence value = ViewPolicy.originalText(entry.row().view().findViewById(R.id.row_value));
                String text = TextPolicy.lowercase(entry.title() + " " + value);
                if (!text.contains(query) && !entry.page().matches(query)) continue;
                if (group == null) group = HomeNavGroup.add(results);
                PageId page = entry.page();
                String keyword = SettingsSearchAnchorPolicy.anchor(page.keywords(), query);
                String target = SettingsSearchAnchorPolicy.target(entry.title(), page.keywords(), query);
                group.add(entry.icon(), UiText.label(entry.title()),
                    keyword != null ? UiText.label(keyword) : value, () -> openResult(page, target));
                listed.add(page);
                shown++;
            }
            // 本版本一组底行样式都没有（日语、越南语、藏语版）时键盘页不列「按键布局」入口，搜索同样不列它，免得打开一页空白。
            boolean keyLayoutOffered = TouchKeyStyle.Groups.offeredBy(AppEdition.current()).any();
            for (PageId page : PageId.values()) {
                if (listed.contains(page) || !page.searchable() || !page.matches(query)) continue;
                if (page == PageId.KEY_LAYOUT_STYLES && !keyLayoutOffered) continue;
                if (group == null) group = HomeNavGroup.add(results);
                String target = SettingsSearchAnchorPolicy.target(page.title(), page.keywords(), query);
                String keyword = SettingsSearchAnchorPolicy.anchor(page.keywords(), query);
                group.add(R.drawable.ic_search, UiText.label(page.title()),
                    keyword == null ? null : UiText.label(keyword), () -> openResult(page, target));
                shown++;
            }
        }
        ViewPolicy.setVisible(view.findViewById(R.id.keyboard_search_empty), active && shown == 0);
    }

    // ---- status ----

    /**
     * The status card: the two setup checks, each with the one action that completes it.
     *
     * <p>Enabled and default are separate facts. A keyboard can be enabled and never used because another one stays the default, and the design's single 已启用 line only holds when both are true.
     */
    private void renderStatus() {
        View view = getView();
        if (view == null) return;
        if (pendingChoices != null) {
            boolean pending = OnboardingChoices.hasPending(requireContext());
            ViewPolicy.setUiText(pendingChoices, "引导中的选择尚未保存，点此重试");
            ViewPolicy.setVisible(pendingChoices, pending);
        }
        Boolean enabled = ImeSetup.enabledState(requireContext());
        Boolean current = ImeSetup.currentState(requireContext());
        String state = !loaded ? "检查中…" : !prepared ? "需要准备运行资源"
            : snapshot == null ? "无法读取偏好设置" : OnboardingChoices.hasPending(requireContext())
                ? "引导选择尚未保存" : enabled == null || current == null ? "请在系统设置中确认输入法状态" : null;
        TextView stateTitle = view.findViewById(R.id.keyboard_status_title);
        if (state != null) ViewPolicy.setUiText(stateTitle, state);
        else stateTitle.setText(Boolean.TRUE.equals(current)
            ? R.string.settings_status_ready : R.string.settings_status_incomplete);
        TextView scheme = view.findViewById(R.id.keyboard_status_line);
        ViewPolicy.setUiText(scheme, schemeTitle);
        scheme.setVisibility(schemeTitle == null ? View.GONE : View.VISIBLE);
        check(view, R.id.keyboard_check_enabled, R.id.keyboard_check_enabled_mark,
            R.id.keyboard_check_enabled_action, R.string.settings_check_enabled, enabled,
            this::openInputMethodSettings);
        check(view, R.id.keyboard_check_default, R.id.keyboard_check_default_mark,
            R.id.keyboard_check_default_action, R.string.settings_check_default, current,
            () -> ImeSetup.makeDefault(requireContext()));
    }

    private void check(View view, int rowId, int markId, int actionId, @StringRes int label,
            Boolean done, Runnable action) {
        TextView mark = view.findViewById(markId);
        StatusMarkPolicy.apply(mark, requireContext(), done);
        TextView button = view.findViewById(actionId);
        ViewPolicy.setVisible(button, !Boolean.TRUE.equals(done));
        ViewPolicy.bindOptionalClick(button, Boolean.TRUE.equals(done) ? null : action);
        ViewPolicy.setTextColor(button, ColorStateList.valueOf(ThemeColorPolicy.accent(requireContext())));
        view.findViewById(rowId).setContentDescription(
            getString(label) + (done == null ? "，无法自动确认" : done ? "，已完成" : "，未完成"));
    }

    private void openInputMethodSettings() {
        ImeSetup.openSettings(requireContext());
    }

    // ---- row values ----

    private static String keysSummary(JSONObject preferences, AndroidLocalSettings.Snapshot local,
                                      int smallestScreenWidthDp) {
        // 和键盘页一样按百分比显示：存的是 dp 调整量，MIN_VALUE 表示没有设置（即 100 %），超出范围的旧值先夹紧再换算。
        int percent = KeyboardHeightPolicy.heightAdjustmentToPercent(
            KeyboardHeightSettingPolicy.adjustment(local, smallestScreenWidthDp,
                NumberPolicy.strictInt(preferences, "touch_keyboard_height_adjustment", Integer.MIN_VALUE)));
        String layout = switch (InputViewValuePolicy.textOr(preferences, "touch_keyboard_layout", "twenty_six_key")) {
            case "nine_key" -> "九键";
            case "fourteen_key" -> "14 键";
            case "eighteen_key" -> "18 键";
            case "nine_key_shuangpin" -> "九键双拼";
            default -> "全键盘";
        };
        return percent == KeyboardHeightPolicy.DEFAULT_HEIGHT_PERCENT
            ? layout + " · 标准高度"
            : layout + " · 高度 " + KeyboardHeightPolicy.displayPercent(percent);
    }

    private static String voiceLanguage(JSONObject preferences) {
        JSONObject voice = preferences.optJSONObject("voice_input");
        String language = TextPolicy.lowercase(InputViewValuePolicy.textOr(voice, "language", ""));
        if (language.isEmpty() || language.startsWith("zh") || language.startsWith("cmn")) return "普通话";
        if (language.startsWith("yue")) return "粤语";
        if (language.startsWith("en")) return "英语";
        if (language.startsWith("ja")) return "日语";
        return language;
    }

    private static String handwritingMode(AndroidLocalSettings.Snapshot local) {
        switch (local.choice(AndroidLocalSettings.HANDWRITING_MODE)) {
            case "single": return "单字";
            case "line": return "行写";
            default: return "叠写";
        }
    }

    private static String developerSummary(AndroidLocalSettings.Snapshot local) {
        switch (local.choice(AndroidLocalSettings.DEVELOPER_LOG_LEVEL)) {
            case "error": return "日志级别 错误";
            case "info": return "日志级别 信息";
            case "debug": return "日志级别 调试";
            default: return "日志级别 警告";
        }
    }
}
