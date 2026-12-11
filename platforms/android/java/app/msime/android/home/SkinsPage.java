package app.msime.android.home;

import app.msime.android.ThemeColorPolicy;
import app.msime.android.LayoutPolicy;

import app.msime.android.DimensionPolicy;

import android.content.Context;
import android.net.Uri;
import android.os.Bundle;
import android.view.View;
import android.view.ViewGroup;
import android.view.LayoutInflater;
import android.widget.FrameLayout;
import android.widget.LinearLayout;
import android.widget.TextView;
import androidx.activity.result.ActivityResultLauncher;
import androidx.activity.result.contract.ActivityResultContracts;
import androidx.annotation.Nullable;
import androidx.core.view.ViewCompat;
import androidx.core.view.WindowInsetsCompat;
import app.msime.android.CustomKeyboardSkin;
import app.msime.android.CustomSkinLibrary;
import app.msime.android.AppVersionPolicy;
import app.msime.android.DrawablePolicy;
import app.msime.android.KeyboardSkin;
import app.msime.android.KeyboardSkinModeChoice;
import app.msime.android.LocalBackupPolicy;
import app.msime.android.ViewPolicy;
import app.msime.android.WindowInsetsPolicy;
import app.msime.android.R;
import app.msime.android.SyncSignals;
import app.msime.android.SyncSwitch;
import app.msime.android.core.InputViewValuePolicy;
import java.nio.file.Paths;
import java.time.LocalDateTime;
import java.util.ArrayList;
import java.util.List;
import org.json.JSONArray;
import org.json.JSONException;
import org.json.JSONObject;
import app.msime.android.HttpBodyPolicy;
import app.msime.android.TextPolicy;
import com.google.android.material.button.MaterialButton;
import java.io.InputStream;
import java.io.OutputStream;

/**
 * 皮肤页：标题下固定的「内置 / 我的 / 社区」分类，分类内容使用两列预览卡，AI 设计入口放在「我的」。社区 Tab 直接承载完整列表，提供搜索、分类筛选、详情和举报。
 *
 * <p>社区分类复用嵌入模式的 {@link CommunityFragment}，不再展示缓存预览和更多入口；皮肤页仍经 {@link CommunitySkinCatalogue} 刷新键盘皮肤面板用的缓存。
 *
 * <p>浅色和深色键盘各写自己的 `android_keyboard_skin_*` 短引用；缺槽时沿用旧的全局主题。我的设计引用本机设计库。键盘里的候选条、表情和手写面板按自己的明暗读同一份选择（#10749）；`global_theme` 只在缺槽时作为旧值读取，候选皮肤包槽位不变。每次换皮肤都在统计里记一次 `record_skin`，并标记云同步的「皮肤」分类。水杉四季那张卡跟着应用主题当前的季节写成「水杉四季 · 秋杉」。卡片预览用与键盘相同的解析器（{@link HostStore#keyboardSkin(JSONObject, boolean, app.msime.android.AppThemePalette.Seed)}），跟随系统那张按应用主题的种子色画。
 */
public final class SkinsPage extends ReloadingDetailPage {
    /** 本地皮肤卡：`design` 为 null 是全局主题，否则是皮肤库里的设计。 */
    private record Card(String id, String title, KeyboardSkin skin, @Nullable JSONObject design, boolean selected) {}

    private record Model(List<Card> themes, List<Card> designs, JSONArray catalog,
            KeyLayoutStylesPolicy.Preview layout) {}

    private static final String COMMUNITY_TAG = "skin-community";
    private boolean catalogueChecked;
    private int section;
    private boolean editingDark;
    boolean editingDark() { return editingDark; }
    @Nullable private Model model;
    @Nullable private FrameLayout navigation;
    @Nullable private FrameLayout communityContent;
    @Nullable private String pendingExport;

    private final ActivityResultLauncher<String> createDocument =
        registerForActivityResult(new ActivityResultContracts.CreateDocument("application/json"), this::onExportPicked);
    private final ActivityResultLauncher<String[]> openDocument =
        registerForActivityResult(new ActivityResultContracts.OpenDocument(), this::onImportPicked);

    @Override public void onCreate(@Nullable Bundle state) {
        super.onCreate(state);
        if (state != null) {
            section = Math.max(0, Math.min(2, state.getInt("skin-section", 0)));
            editingDark = state.getBoolean("skin-editing-dark", false);
        } else editingDark = AppMode.dark(requireContext());
    }

    @Override public void onSaveInstanceState(Bundle state) {
        super.onSaveInstanceState(state);
        state.putInt("skin-section", section);
        state.putBoolean("skin-editing-dark", editingDark);
    }

    @Override protected View fixedNavigation() {
        Context context = requireContext();
        navigation = new FrameLayout(context);
        ViewPolicy.setSymmetricPaddingDp(context, navigation, Ui.PAGE_PADDING, 4);
        ViewPolicy.setBackgroundColor(navigation, ThemeColorPolicy.page(context));
        SegmentedControl tabs = new SegmentedControl(context);
        tabs.setFillWidth(true);
        tabs.setMinimumHeight(DimensionPolicy.pixels(context, 40));
        ViewPolicy.setBackground(tabs, DrawablePolicy.pill(ThemeColorPolicy.card(context)));
        tabs.setOptions(List.of("内置", "我的", "社区"), section);
        tabs.setOnSelect(index -> {
            section = index;
            if (section == 1) reload();
            renderSection();
            scrollView().scrollTo(0, 0);
        });
        navigation.addView(tabs, LayoutPolicy.frameMatchWidthWrapParams());
        navigation.addOnLayoutChangeListener((view, left, top, right, bottom, oldLeft, oldTop, oldRight, oldBottom) ->
            positionCommunityContent());
        return navigation;
    }

    @Override protected void onContentReady() {
        communityContent = new FrameLayout(requireContext());
        communityContent.setId(R.id.skin_community_content);
        FrameLayout root = (FrameLayout) requireView();
        root.addView(communityContent, LayoutPolicy.frameMatchParentParams());
        ViewCompat.setOnApplyWindowInsetsListener(root, (target, insets) -> {
            if (navigation != null) {
                ViewPolicy.setVisible(navigation,
                    WindowInsetsPolicy.shouldShowFixedPageNavigation(
                        insets.isVisible(WindowInsetsCompat.Type.ime())));
                positionCommunityContent();
            }
            return insets;
        });
        ViewCompat.requestApplyInsets(root);
        positionCommunityContent();
        ViewPolicy.setVisible(communityContent, section == 2);
        if (section == 2) renderSection();
    }

    private void positionCommunityContent() {
        if (communityContent == null || navigation == null) return;
        FrameLayout.LayoutParams params = (FrameLayout.LayoutParams) communityContent.getLayoutParams();
        int navigationHeight = navigation.getVisibility() == View.VISIBLE
            ? (navigation.getHeight() > 0 ? navigation.getHeight() : DimensionPolicy.pixels(requireContext(), 48))
            : 0;
        params.topMargin = DimensionPolicy.pixels(requireContext(), Ui.TOP_BAR_HEIGHT) + navigationHeight;
        communityContent.setLayoutParams(params);
    }

    /** 社区列表独占分类下方空间，保留子 Fragment 的列表与搜索状态。 */
    private void showCommunity(boolean visible) {
        if (communityContent == null) return;
        ViewPolicy.setVisible(communityContent, visible);
        ViewPolicy.setVisible(scrollView(), !visible);
        CommunityFragment community = (CommunityFragment) getChildFragmentManager().findFragmentByTag(COMMUNITY_TAG);
        if (visible) {
            if (community == null && !getChildFragmentManager().isStateSaved()) {
                getChildFragmentManager().beginTransaction()
                    .add(R.id.skin_community_content, CommunityFragment.skinTab(), COMMUNITY_TAG)
                    .commitNow();
            } else if (community != null) community.refreshTakenMarks();
        } else if (community != null) community.closeSearchKeyboard();
    }

    @Override protected void onContentDestroyed() {
        model = null;
        navigation = null;
        communityContent = null;
    }

    @Override protected void reload() {
        boolean dark = AppMode.dark(requireContext());
        String season = KeyboardSheets.seasonTitle(AppThemeController.cachedSeason(requireContext()));
        boolean selectedDark = editingDark;
        HostTask.run(this, context -> read(context, dark, selectedDark, season), this::render);
        // 缓存只服务键盘皮肤面板；社区 Tab 的搜索和分页由完整列表处理。
        if (!catalogueChecked) {
            catalogueChecked = true;
            CommunitySkinCatalogue.refresh(this, false, ignored -> { });
        }
    }

    @Nullable private static Model read(Context context, boolean systemDark, boolean keyboardDark, String season) {
        JSONObject preferences = KeyboardSheets.preferences(context);
        if (preferences == null) return null;
        JSONArray catalog = HostStore.themeCatalog(context);
        String directory = HostStore.directory(context);
        List<CustomSkinLibrary.Item> storedDesigns = List.of();
        if (!directory.isEmpty()) try { storedDesigns = CustomSkinLibrary.read(Paths.get(directory)); }
        catch (java.io.IOException error) {
            android.util.Log.w("MSIMESettings", "Custom skin library unreadable", error);
        }
        KeyboardSkinModeChoice.Selected choice = KeyboardSkinModeChoice.selected(preferences, keyboardDark, storedDesigns);
        String current = KeyboardSkin.effectiveTheme(catalog, choice.theme(), keyboardDark);
        List<Card> themes = new ArrayList<>(catalog.length());
        try {
            for (int index = 0; index < catalog.length(); index++) {
                JSONObject entry = catalog.optJSONObject(index);
                if (entry == null) continue;
                String id = InputViewValuePolicy.textOr(entry, "id", "");
                // 「自定义」由下面的我的设计代替：它画的就是当前选中的那个设计。
                if (id.isEmpty() || "custom".equals(id)) continue;
                if (!KeyboardSkin.fitsMode(KeyboardSkin.themeAppearance(catalog, id), keyboardDark)) continue;
                String title = InputViewValuePolicy.textOr(entry, "title", id);
                if (entry.optBoolean("seasonal", false)) title = title + " · " + season;
                JSONObject probe = new JSONObject(preferences.toString()).put("global_theme", id)
                    .put("screen_keyboard_theme", keyboardDark ? "dark" : "light");
                probe.remove(KeyboardSkinModeChoice.key(keyboardDark));
                KeyboardSkin skin = HostStore.keyboardSkin(context, probe, systemDark, HostStore.seed(context));
                themes.add(new Card(id, title, skin, null, id.equals(current)));
            }
        } catch (JSONException error) {
            return null;
        }

        List<Card> designs = List.of();
        JSONObject stored = choice.design();
        String storedKey = "custom".equals(current) && stored != null ? CustomKeyboardSkin.from(stored).key() : "";
        if (!directory.isEmpty()) {
            designs = new ArrayList<>(storedDesigns.size());
            for (CustomSkinLibrary.Item item : storedDesigns) {
                boolean selected = choice.libraryId() != null ? choice.libraryId().equals(item.id())
                    : !storedKey.isEmpty() && storedKey.equals(CustomKeyboardSkin.from(item.design()).key());
                designs.add(new Card(item.id(), item.name(), KeyboardSkin.custom(item.design(), keyboardDark),
                    item.design(), selected));
            }
        }
        // 卡片上的预览按用户自己的键盘画：键盘类型、所选底行样式、数字行和两种互换。
        return new Model(themes, designs, catalog, KeyboardPreview.layout(context, preferences));
    }

    private void render(@Nullable Model model) {
        this.model = model;
        renderSection();
    }

    private void renderSection() {
        LinearLayout target = contentColumn();
        if (target == null) return;
        target.removeAllViews();
        showCommunity(section == 2);
        if (section == 2) return;
        if (model == null) {
            GroupCard.add(target, null).note("读取设置失败。请先完成首次设置，或稍后返回重试。");
            return;
        }
        Context context = requireContext();
        if (section != 2) {
            SegmentedControl modes = new SegmentedControl(context);
            modes.setOptions(List.of("浅色键盘", "深色键盘"), editingDark ? 1 : 0);
            modes.setOnSelect(index -> { editingDark = index == 1; reload(); });
            target.addView(modes, LayoutPolicy.matchWidthWrapParams());
        }
        if (section == 0) {
            List<View> cards = new ArrayList<>(model.themes().size());
            for (Card card : model.themes()) cards.add(card(context, card, model.catalog()));
            grid(target, cards);
        } else if (section == 1) {
            List<View> cards = new ArrayList<>(model.designs().size() + 1);
            if (!AiSkinPage.hidden(context)) cards.add(aiCard(context));
            for (Card card : model.designs()) cards.add(card(context, card, model.catalog()));
            if (cards.isEmpty()) GroupCard.add(target, null).note("还没有保存的皮肤。可到社区获取喜欢的皮肤。");
            else {
                LinearLayout actions = LayoutPolicy.row(context);
                ViewPolicy.setPaddingDp(context, actions, 10, 4, 10, 0);
                MaterialButton importButton = new MaterialButton(context, null,
                    androidx.appcompat.R.attr.borderlessButtonStyle);
                importButton.setText("导入皮肤");
                importButton.setContentDescription("导入皮肤");
                ViewPolicy.bindClick(importButton, () -> openDocument.launch(
                    new String[] {"application/json", "text/plain", "application/octet-stream"}));
                actions.addView(importButton, LayoutPolicy.wrapParams());
                target.addView(actions, LayoutPolicy.matchWidthWrapParams());
                grid(target, cards);
            }
        }
    }

    /** 两列卡片的边距与社区网格一致：页面缩进 10dp，每张卡片四周留 6dp。 */
    private static void grid(LinearLayout target, List<View> cards) {
        Context context = target.getContext();
        ViewPolicy.setPaddingDp(context, target, 10, 10, 10, 0);
        for (int start = 0; start < cards.size(); start += 2) {
            LinearLayout row = LayoutPolicy.row(context);
            row.setBaselineAligned(false);
            for (int slot = 0; slot < 2; slot++) {
                int index = start + slot;
                View cell = index < cards.size() ? cards.get(index) : new View(context);
                LinearLayout.LayoutParams params = LayoutPolicy.weightedWrapParams(1f);
                int margin = DimensionPolicy.pixels(context, 6);
                params.setMargins(margin, margin, margin, margin);
                row.addView(cell, params);
            }
            target.addView(row, LayoutPolicy.matchWidthWrapParams());
        }
    }

    /** 本地皮肤复用社区卡片布局，只展示自己的名称和选择状态。 */
    private View localCard(Context context) {
        View cell = LayoutInflater.from(context).inflate(R.layout.item_community_skin, null, false);
        for (int id : new int[] {R.id.community_item_badge, R.id.community_item_category,
                R.id.community_item_author, R.id.community_item_rating, R.id.community_item_action}) {
            ViewPolicy.hide(cell.findViewById(id));
        }
        return cell;
    }

    private View card(Context context, Card card, JSONArray catalog) {
        View cell = localCard(context);
        KeyboardPreview preview = cell.findViewById(R.id.community_item_preview);
        preview.setCornerRadiusDp(5f);
        preview.setKeyboard(card.skin(), model != null ? model.layout() : KeyLayoutStylesPolicy.Preview.STANDARD);
        ViewPolicy.show(preview);

        TextView name = cell.findViewById(R.id.community_item_name);
        name.setText(card.selected() ? "✓ " + card.title() : card.title());
        ViewPolicy.setTextColor(name, card.selected() ? ThemeColorPolicy.accent(context) : ThemeColorPolicy.text(context));
        String scope = card.design() != null ? "浅深均可选 · 外观固定"
            : "system".equals(card.id()) ? "跟随明暗"
            : "light".equals(KeyboardSkin.themeAppearance(catalog, card.id()))
                ? "仅适配浅色" : "仅适配深色";
        cell.setContentDescription("皮肤 " + card.title() + "，" + scope);
        TextView scopeLabel = cell.findViewById(R.id.community_item_category);
        scopeLabel.setText(scope);
        ViewPolicy.show(scopeLabel);
        ViewCompat.setStateDescription(cell, card.selected() ? "已选中" : "未选中");
        ViewPolicy.bindClick(cell, () -> {
            if (!card.selected()) select(card);
        });
        if (card.design() != null) {
            cell.setContentDescription("皮肤 " + card.title() + "，" + scope + "，点击使用");
            LinearLayout root = (LinearLayout) ((ViewGroup) cell).getChildAt(0);
            LinearLayout actions = LayoutPolicy.row(context);
            ViewPolicy.setPaddingDp(context, actions, 0, 6, 0, 0);
            MaterialButton export = new MaterialButton(context, null,
                androidx.appcompat.R.attr.borderlessButtonStyle);
            export.setText("导出");
            export.setContentDescription("导出皮肤 " + card.title());
            ViewPolicy.bindClick(export, () -> {
                pendingExport = CustomSkinLibrary.exportDesigns(
                    List.of(new CustomSkinLibrary.Item(card.id(), card.title(), card.design())), Long.MAX_VALUE);
                createDocument.launch(LocalBackupPolicy.skinFileName(
                    context.getString(R.string.app_name), card.title(),
                    AppVersionPolicy.versionName(context, "0"), LocalDateTime.now()));
            });
            actions.addView(export, LayoutPolicy.weightedWrapParams(1));
            MaterialButton remove = new MaterialButton(context, null,
                androidx.appcompat.R.attr.borderlessButtonStyle);
            remove.setText("删除");
            remove.setContentDescription("删除皮肤 " + card.title());
            ViewPolicy.bindClick(remove, () -> confirmDelete(card));
            actions.addView(remove, LayoutPolicy.weightedWrapParams(1));
            root.addView(actions, LayoutPolicy.matchWidthWrapParams());
        }
        return cell;
    }

    private void onExportPicked(@Nullable Uri uri) {
        String json = pendingExport;
        pendingExport = null;
        if (uri == null || json == null || getView() == null) return;
        HostTask.run(this, context -> {
            try (OutputStream output = context.getContentResolver().openOutputStream(uri, "wt")) {
                if (output == null) return "写入文件失败，请重新选择位置。";
                output.write(TextPolicy.utf8Bytes(json + "\n"));
                return "已导出";
        } catch (java.io.IOException | RuntimeException error) {
                return "写入文件失败，请重新选择位置。";
            }
        }, message -> MsToast.show(requireContext(), message));
    }

    private void onImportPicked(@Nullable Uri uri) {
        if (uri == null || getView() == null) return;
        HostTask.run(this, context -> readImport(context, uri), count -> {
            if (count == null || count <= 0) {
                MsToast.show(requireContext(), "读不出皮肤文件，请选择水杉输入法导出的 JSON");
                return;
            }
            MsToast.show(requireContext(), "已导入 " + count + " 款皮肤");
            reload();
        });
    }

    @Nullable private static Integer readImport(Context context, Uri uri) {
        String directory = HostStore.directory(context);
        if (directory.isEmpty()) return null;
        try (InputStream input = context.getContentResolver().openInputStream(uri)) {
            if (input == null) return null;
            byte[] bytes = HttpBodyPolicy.readBounded(input, 9_000_000);
            if (bytes == null) return null;
            return CustomSkinLibrary.importDesigns(Paths.get(directory),
                TextPolicy.utf8(bytes));
        } catch (java.io.IOException | RuntimeException error) {
            return null;
        }
    }

    /** AI 入口与皮肤卡同尺寸，尚未生成设计时用说明替代键盘预览。 */
    private View aiCard(Context context) {
        View cell = localCard(context);
        KeyboardPreview preview = cell.findViewById(R.id.community_item_preview);
        ViewPolicy.setInvisible(preview);
        FrameLayout frame = (FrameLayout) preview.getParent();
        LinearLayout tile = LayoutPolicy.column(context);
        ViewPolicy.setCentered(tile);
        ViewPolicy.setBackground(tile, DrawablePolicy.rounded(ThemeColorPolicy.accentSoft(context),
            DimensionPolicy.pixels(context, 5)));
        tile.addView(ViewPolicy.centeredLabel(context, "✦", 28, 400, ThemeColorPolicy.accent(context)));
        tile.addView(ViewPolicy.centeredLabel(context, "描述一句话生成", 12, 400, ThemeColorPolicy.accent(context)));
        frame.addView(tile, LayoutPolicy.frameMatchParentParams());
        ((TextView) cell.findViewById(R.id.community_item_name)).setText("AI 设计皮肤");
        cell.setAccessibilityDelegate(HomeButtonPolicy.buttonDelegate("AI 设计皮肤，描述一句话生成"));
        ViewPolicy.bindClick(cell, () -> SettingsNavigator.open(requireContext(), PageId.AI_SKIN, null));
        return cell;
    }

    private void select(Card card) {
        boolean dark = editingDark;
        HostTask.run(this, context -> apply(context, card, dark), saved -> {
            if (saved == null) {
                MsToast.show(requireContext(), "切换失败，保留当前皮肤");
            }
            reload();
        });
    }

    private void confirmDelete(Card card) {
        MessageDialog.confirm(requireContext(), "删除「" + card.title() + "」？",
            "这款皮肤会从本机的“我的”皮肤中移除。使用它的浅色或深色键盘会改用原来的主题。", "删除",
            () -> HostTask.run(this, context -> delete(context, card), removed -> {
                if (!Boolean.TRUE.equals(removed)) {
                    MsToast.show(requireContext(), "删除失败，请重试");
                    reload();
                    return;
                }
                MsToast.show(requireContext(), "已删除");
                reload();
            }));
    }

    private static boolean delete(Context context, Card card) {
        String directory = HostStore.directory(context);
        if (directory.isEmpty() || card.design() == null) return false;
        try {
            boolean removed = CustomSkinLibrary.remove(Paths.get(directory), card.id());
            if (removed) {
                String reference = KeyboardSkinModeChoice.design(card.id());
                KeyboardSheets.write(context, preferences -> {
                    for (boolean dark : new boolean[] {false, true}) {
                        String key = KeyboardSkinModeChoice.key(dark);
                        if (reference.equals(preferences.optString(key))) preferences.remove(key);
                    }
                });
                SyncSignals.markDirty(context, SyncSwitch.SKINS);
            }
            return removed;
        } catch (java.io.IOException | RuntimeException error) {
            android.util.Log.w("MSIMESettings", "Custom skin was not deleted", error);
            return false;
        }
    }

    @Nullable private static JSONObject apply(Context context, Card card, boolean dark) {
        JSONObject design = card.design();
        JSONObject saved = KeyboardSheets.write(context, preferences -> {
            preferences.put(KeyboardSkinModeChoice.key(dark), design == null
                ? KeyboardSkinModeChoice.theme(card.id()) : KeyboardSkinModeChoice.design(card.id()));
            if (design != null) KeyboardSheets.applyDesignFeedback(preferences, design);
        });
        if (saved == null) return null;
        if (design != null) KeyboardSheets.applyLocalFeedback(context, design);
        KeyboardSheets.recordSkin(context, card.id());
        return saved;
    }
}
