package app.msime.android.home;

import android.content.Context;
import android.graphics.Canvas;
import android.util.AttributeSet;
import android.view.View;
import androidx.annotation.Nullable;
import app.msime.android.AndroidLocalSettings;
import app.msime.android.AppEdition;
import app.msime.android.BoundsPolicy;
import app.msime.android.ColorPolicy;
import app.msime.android.DimensionPolicy;
import app.msime.android.DrawablePolicy;
import app.msime.android.FourteenKeyLetterWidths;
import app.msime.android.JsonPolicy;
import app.msime.android.KeyboardMiniature;
import app.msime.android.KeyboardSkin;
import app.msime.android.NineKeySidebarPolicy;
import app.msime.android.SchemePreferences;
import app.msime.android.ThemeColorPolicy;
import app.msime.android.TouchKeyStyle;
import app.msime.android.core.InputViewValuePolicy;
import java.util.LinkedHashMap;
import java.util.Map;
import org.json.JSONObject;

/**
 * A still picture of the keyboard the user actually has: the real keyboard, only smaller.
 *
 * It is a picture and not the input view: the real one belongs to the InputMethodService, bound to an
 * editor and owning an Engine session, and a second instance of it here would be a second owner.
 *
 * <p>画的是 {@link KeyboardMiniature}：键盘按这台设备竖屏时的宽、用户自己的键高、键距、行距和候选行排好（{@link KeyboardMiniatureLayout}），键面、键帽和图标都按键盘那一份规则画，再整体按比例缩小到这个视图的宽；视图的高随之按真实键盘的宽高比。行取自 {@link KeyLayoutStylesPolicy.Preview}（「按键布局」页和键盘本身用的同一张表），设置按键盘读的同几项读出（{@link KeyboardMiniatureSettings}），两样都由调用方在工作线程上读好（{@link #layout}）再传进来。
 *
 * The skin comes from the shared preferences the card above already reads. Drawing fixed colours
 * under a caption that named the user's own layout and their own skin was a card that contradicted
 * itself.
 */
public final class KeyboardPreview extends View {
    /**
     * 要画的那一副：行（{@link KeyLayoutStylesPolicy.Preview}）和画它要的设置（{@link KeyboardMiniatureSettings}）。设置还没读到时为 null，只画皮肤底色。
     */
    public record Keyboard(KeyLayoutStylesPolicy.Preview rows, @Nullable KeyboardMiniatureSettings settings) {
        /** 偏好读回来之前：标准样式，没有设置。 */
        public static final Keyboard STANDARD = new Keyboard(KeyLayoutStylesPolicy.Preview.STANDARD, null);

        /** 只换画哪一类键盘（AI 皮肤页的「26 键 | 9 键」）。 */
        public Keyboard with(KeyLayoutStylesPolicy.Kind kind) {
            return new Keyboard(rows.with(kind), settings);
        }
    }

    /** 建好的缩略图按皮肤、那一副和设置缓存：社区列表里很多卡片画同一副键盘，只是皮肤不同。缓存跨页面留在进程里，所以屏幕、字体缩放和语言列表也进键：键组的画笔记的是建它时的语言（{@code KeyFaceEnvironment#textLocales}），换了系统语言要重建。 */
    private record CacheKey(KeyboardSkin skin, KeyLayoutStylesPolicy.Preview rows, KeyboardMiniatureSettings settings,
            int width, float density, float fontScale, String textLocales) { }

    private static final int CACHE_SIZE = 24;
    private static final Map<CacheKey, KeyboardMiniature> CACHE = new LinkedHashMap<>(CACHE_SIZE * 2, .75f, true) {
        @Override protected boolean removeEldestEntry(Map.Entry<CacheKey, KeyboardMiniature> eldest) {
            return size() > CACHE_SIZE;
        }
    };

    /** 调用方没有设置时（偏好还没读到，或打开的页面本来就不读偏好）用的出厂设置：在后台读一次，之后各个预览共用。 */
    @Nullable private static volatile KeyboardMiniatureSettings defaults;
    private static boolean loadingDefaults;

    @Nullable private KeyboardSkin skin;
    private Keyboard keyboard = Keyboard.STANDARD;
    @Nullable private KeyboardMiniature miniature;
    private float cornerRadiusDp = 16f;

    /** Inflated from a layout, so it takes the two-argument constructor. */
    public KeyboardPreview(Context context, AttributeSet attributes) {
        super(context, attributes);
        applyBackground();
        useLayer();
    }

    /** Built in code, for the community detail sheet, which has no layout of its own. */
    public KeyboardPreview(Context context) {
        super(context);
        applyBackground();
        useLayer();
    }

    /**
     * 一张缩略图有几百个绘制操作（键帽、键面文字和角标、图标路径）。列表滚动时渲染线程每帧都要把每张卡的绘制重放一遍，社区页滚动明显变卡；放进硬件层后只在内容变了时画一次，滚动时贴的是画好的层。
     */
    private void useLayer() {
        setLayerType(LAYER_TYPE_HARDWARE, null);
    }

    /**
     * Draw the user's own keyboard.
     *
     * @param skin the resolved skin, or null to keep the page's own palette
     * @param keyboard which keyboard, which rows and which settings ({@link #layout})
     */
    public void setKeyboard(@Nullable KeyboardSkin skin, Keyboard keyboard) {
        boolean resize = miniature == null;
        this.skin = skin;
        this.keyboard = keyboard;
        Keyboard drawn = keyboard.settings() != null || defaults == null ? keyboard : new Keyboard(keyboard.rows(), defaults);
        if (drawn.settings() == null) loadDefaults();
        miniature = skin == null || drawn.settings() == null ? null : miniature(getContext(), skin, drawn);
        applyBackground();
        if (resize || miniature == null) requestLayout();
        invalidate();
    }

    /** 出厂设置还没读过时在后台读一次，读完让这个预览重画。 */
    private void loadDefaults() {
        synchronized (CACHE) {
            if (loadingDefaults) return;
            loadingDefaults = true;
        }
        Context context = getContext().getApplicationContext();
        Thread loader = new Thread(() -> {
            defaults = KeyboardMiniatureSettings.read(context, null);
            post(() -> setKeyboard(skin, keyboard));
        }, "keyboard-preview-defaults");
        loader.setDaemon(true);
        loader.start();
    }

    private static KeyboardMiniature miniature(Context context, KeyboardSkin skin, Keyboard keyboard) {
        android.util.DisplayMetrics metrics = context.getResources().getDisplayMetrics();
        android.content.res.Configuration configuration = context.getResources().getConfiguration();
        CacheKey key = new CacheKey(skin, keyboard.rows(), keyboard.settings(),
            Math.min(metrics.widthPixels, metrics.heightPixels), metrics.density, configuration.fontScale,
            configuration.getLocales().toLanguageTags());
        synchronized (CACHE) {
            KeyboardMiniature cached = CACHE.get(key);
            if (cached != null) return cached;
        }
        KeyboardMiniature built = keyboard.settings().build(context, skin, keyboard.rows());
        synchronized (CACHE) {
            CACHE.put(key, built);
        }
        return built;
    }

    /**
     * 从共享偏好读出预览要画的那一副：行（{@link KeyLayoutStylesPolicy#preview}）和画它要的设置（{@link KeyboardMiniatureSettings#read}）。会读本机设置文件、调原生库取双拼提示表，要在工作线程上调用。
     *
     * @param preferences 共享偏好（{@code KeyboardSheets.preferences}）；null 时按标准样式和出厂设置画，只保留本机的设置
     */
    static Keyboard layout(Context context, @Nullable JSONObject preferences) {
        return new Keyboard(rows(context, preferences), KeyboardMiniatureSettings.read(context, preferences));
    }

    private static KeyLayoutStylesPolicy.Preview rows(Context context, @Nullable JSONObject preferences) {
        boolean swap = AndroidLocalSettings.load(context).bool(AndroidLocalSettings.SWAP_LANGUAGE_NUMBER_KEYS);
        if (preferences == null) {
            KeyLayoutStylesPolicy.Preview standard = KeyLayoutStylesPolicy.Preview.STANDARD;
            return new KeyLayoutStylesPolicy.Preview(standard.kind(), standard.styles(), false, false, false, swap);
        }
        AppEdition edition = AppEdition.current();
        return KeyLayoutStylesPolicy.preview(TouchKeyStyle.Groups.offeredBy(edition),
            SchemePreferences.storedScheme(preferences, edition),
            InputViewValuePolicy.textOr(preferences, "touch_shuangpin_layout", "twenty_six_key"),
            InputViewValuePolicy.textOr(preferences, "touch_wubi_layout", "twenty_six_key"),
            TouchKeyStyle.Styles.parse(
                JsonPolicy.strictString(preferences.opt(TouchKeyStyle.TWENTY_SIX_KEY_PREFERENCE)),
                JsonPolicy.strictString(preferences.opt(TouchKeyStyle.FOURTEEN_KEY_PREFERENCE)),
                JsonPolicy.strictString(preferences.opt(TouchKeyStyle.NINE_KEY_PREFERENCE))),
            preferences.optBoolean(TouchKeyStyle.NUMBER_ROW_PREFERENCE, false),
            preferences.optBoolean(TouchKeyStyle.SYMBOL_FIRST_PREFERENCE, false),
            swap,
            NineKeySidebarPolicy.fromPreference(preferences.opt(NineKeySidebarPolicy.LETTER_PREFERENCE)),
            TouchKeyStyle.languageLeft(preferences.opt(TouchKeyStyle.LANGUAGE_KEY_SIDE_PREFERENCE)),
            FourteenKeyLetterWidths.Mode.parse(JsonPolicy.strictString(preferences.opt(FourteenKeyLetterWidths.PREFERENCE))));
    }

    /** 圆角半径（dp）；默认 16，社区皮肤卡上的小预览用 6，与外面那圈描边对齐。 */
    public void setCornerRadiusDp(float radius) {
        cornerRadiusDp = BoundsPolicy.nonNegative(radius);
        applyBackground();
        invalidate();
    }

    private void applyBackground() {
        int radius = DimensionPolicy.pixels(getContext(), cornerRadiusDp);
        int base = skin == null ? ThemeColorPolicy.card(getContext()) : ColorPolicy.parse(skin.background(), ThemeColorPolicy.card(getContext()));
        android.graphics.drawable.GradientDrawable surface = DrawablePolicy.rounded(base, radius);
        // 设计皮肤的底是一道渐变，和键盘本身一样画出来；只画纯色时，深色设计上的功能键和回车显得格外跳。
        String end = skin != null && skin.designed() ? skin.gradientEnd() : null;
        if (end != null && !end.isEmpty()) {
            surface.setOrientation(skin.gradientHorizontal()
                ? android.graphics.drawable.GradientDrawable.Orientation.LEFT_RIGHT
                : android.graphics.drawable.GradientDrawable.Orientation.TOP_BOTTOM);
            surface.setColors(new int[] {base, ColorPolicy.parse(end, base)});
        }
        setBackground(surface);
        setClipToOutline(true);
    }

    /** 设置还没读到时的宽高比：键盘默认的四行键加一行候选，约 411 × 290 dp。 */
    private static final float FALLBACK_RATIO = 290f / 411f;

    /** 布局没有给定高度时（wrap_content），按真实键盘的宽高比由宽度推出高度。 */
    @Override protected void onMeasure(int widthMeasureSpec, int heightMeasureSpec) {
        if (MeasureSpec.getMode(heightMeasureSpec) == MeasureSpec.EXACTLY) {
            super.onMeasure(widthMeasureSpec, heightMeasureSpec);
            return;
        }
        int width = MeasureSpec.getSize(widthMeasureSpec);
        float ratio = miniature == null ? FALLBACK_RATIO : (float) miniature.height() / miniature.width();
        int height = Math.round(width * ratio);
        if (MeasureSpec.getMode(heightMeasureSpec) == MeasureSpec.AT_MOST) {
            height = BoundsPolicy.atMost(height, MeasureSpec.getSize(heightMeasureSpec));
        }
        setMeasuredDimension(width, height);
    }

    /** 整副键盘按视图的宽等比缩小；视图比键盘的比例高或矮时上下居中，空出的部分露出皮肤底色。 */
    @Override protected void onDraw(Canvas canvas) {
        if (miniature == null || getWidth() <= 0 || getHeight() <= 0) return;
        float scale = Math.min((float) getWidth() / miniature.width(), (float) getHeight() / miniature.height());
        int saved = canvas.save();
        canvas.translate((getWidth() - miniature.width() * scale) / 2f, (getHeight() - miniature.height() * scale) / 2f);
        miniature.draw(canvas, scale);
        canvas.restoreToCount(saved);
    }
}
