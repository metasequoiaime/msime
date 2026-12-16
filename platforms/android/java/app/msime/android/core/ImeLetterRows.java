package app.msime.android;

import app.msime.android.LayoutPolicy;
import app.msime.android.core.InputViewValuePolicy;


import android.graphics.Color;
import android.util.TypedValue;
import android.view.MotionEvent;
import android.view.View;
import android.view.ViewConfiguration;
import android.widget.Button;
import android.widget.FrameLayout;
import android.widget.LinearLayout;
import app.msime.android.KeyboardGeometry;

/**
 * 字母键区（26 键、新设计的 123 层与 #+= 层）的行、删除键连删、按键气泡与下滑输入提示符。
 *
 * <p>⇧ 与 ⌫ 换成画描边图标的 {@link KeyboardIconKey}（节点 text 仍是 ⇧ / ⌫）：SVC 建的原按钮留作点击的执行者，新键点一下就让它 performClick，所以 Shift 的切换逻辑和删除动作留在 SVC 原处。
 */
final class ImeLetterRows {
    private final MSIMEInputService s;

    ImeLetterRows(MSIMEInputService s) {
        this.s = s;
    }

    /** 按键反馈的覆盖层：onCreateInputView 建好后盖在整个键盘上，初始为空。滑行轨迹和按下的抬起效果画在这里，气泡的位置也按它算。 */
    FrameLayout keyPreviewLayer;
    private KeyboardKeyPreview keyPreview;
    private KeyboardSkin keyPreviewSkin;
    private int keyPreviewBackground;
    private int keyPreviewForeground;
    private final int[] keyPreviewKeyLocation = new int[2];
    private final int[] keyPreviewLayerLocation = new int[2];
    private final int[] keyPreviewHostLocation = new int[2];
    /** 气泡当前跟随的键；多指交替时只有它的松手才收起气泡。 */
    private Button keyPreviewOwner;
    /** 符号层里正在显示 #+= 页（否则是 123 页）。 */
    private boolean moreSymbols;
    private boolean builtJapaneseRomaji;

    /** 标准字母层进出日语或本地模式时，长音键的可见性需要随会话刷新。 */
    boolean japaneseRomajiStale() {
        return s.keyRows != null && s.keyboardLayer == KeyboardLayout.Layer.LETTERS
            && s.displayedTouchLayout(s.view) == KeyboardLayout.STANDARD_TOUCH_LAYOUT
            && builtJapaneseRomaji != japaneseRomaji();
    }

    private boolean japaneseRomaji() {
        String localMode = s.view == null ? "none"
            : JsonPolicy.strictStringOrEmpty(s.view.opt("local_mode"));
        return JapaneseRomajiLayout.active(s.japaneseSchemeActive(), s.dedicatedEnglish,
            localMode.isEmpty() ? "none" : localMode);
    }

    /** 数字层画数字九宫格（{@link KeyboardLayout#drawsNumberPad}）：每种方案和触屏键面都一样，数字和电话框直接进入，文字密码框从字母首页点 123 进入；#+= 扩展符号页不算。不改变 Engine 里的方案和组码布局。 */
    boolean numberPadDrawn() {
        return !moreSymbols && KeyboardLayout.drawsNumberPad(s.keyboardLayer);
    }

    /** 键行是否按另一种数字页状态建成：编辑器换了初始键层等不改变触屏布局的变化，也要按当前状态换键面。 */
    boolean numberPadStale() {
        return s.keyRows != null && builtNumberPad != numberPadDrawn();
    }

    /** 数字页的扩展符号入口，返回 123 后仍回到数字九宫格。 */
    void showMoreSymbols() {
        moreSymbols = true;
        rebuildKeyRows();
        s.render();
    }

    /** 当前的 #+= 页是注音的共享符号行（{@link KeyboardLayout#drawsSharedSymbolRows}）：用共享底行，底行的 123 回到数字九宫格。 */
    boolean sharedSymbolRowsDrawn() {
        return KeyboardLayout.drawsSharedSymbolRows(s.keyboardLayer, moreSymbols, drawnTouchLayout);
    }

    /** 从注音的共享符号行回到数字九宫格：仍在数字层，只是不再显示 #+= 页。 */
    void showNumberPad() {
        moreSymbols = false;
        rebuildKeyRows();
        s.render();
    }

    void returnToLetters() {
        s.keyboardLayer = KeyboardLayout.Layer.LETTERS;
        rebuildKeyRows();
        s.render();
    }
    /** 标准 26 键第二行的半键缩进；微软双拼第十个键出现时收起。点在缩进里算这一排最外侧的键（A、L），不是死区。 */
    private KeyboardSpacer secondRowLeadingIndent;
    private KeyboardSpacer secondRowTrailingIndent;
    /** 当前键行是不是按分离式键盘建的；与 {@link MSIMEInputService#splitKeyboardDrawn} 不一致时要重建（{@link #splitStale}）。 */
    private boolean builtSplit;
    private int builtSplitWidthDp;
    /** 当前键行建的时候用的中缝比例，以及当时是不是用户显式设过；分离时设置页改了「中间空隙」，窗口宽度没变也要重建（{@link #splitStale}）。 */
    private int builtSplitGapPercent;
    private boolean builtSplitGapExplicit;
    /** 当前键行有没有画数字行；与 {@link MSIMEInputService#numberRowDrawn} 不一致时要重建（{@link #numberRowStale}）。 */
    private boolean builtNumberRow;
    /** 当前 14/18 键三排按哪种字母键宽度建的；没建 14/18 键时为 null。与 {@link MSIMEInputService#fourteenKeyLetterWidths} 不一致时要重建（{@link #letterWidthsStale}）。 */
    private FourteenKeyLetterWidths.Mode builtLetterWidths;
    private boolean builtSymbolExtraRow;
    /** 123 / #+= 层建的时候用的标点：全角中文或半角英文。中文标点开关变了要重建，否则键面和上屏的还是旧的。 */
    private Boolean builtLayerPunctuation;
    /** 数字页建行时顶部是否提供表情入口，变更后重建底行。 */
    private Boolean builtLayerToolbarEmoji;
    /** 123 / #+= 层建的时候是不是 26 键长空格样式（底行原表情或符号位换成逗号）；样式变了要重建。 */
    private Boolean builtLayerLongSpace;
    /** 123 / #+= 层建的时候底行有没有按「符」与「123」互换把返回键排到第二格（{@link #layerSymbolFirst}）；变了要重建。 */
    private Boolean builtLayerSymbolFirst;
    /** 当前键行若是 {@link #rebuildKeyRows} 的通用分支在字母层建的，记下按哪个布局建；其他分支建的为 -1。只有这种键行能就地换大小写（{@link #refreshLetterCase}）。 */
    private int builtLetterLayout = -1;
    /** 分离式键盘建行时第二行有没有算上微软双拼的 `;` 键（{@link #microsoftTenKeys}）；它决定两半的切分位置和内侧 G 是否重复，变了只能重建，不能就地换大小写。 */
    private boolean builtMicrosoftTenKeys;
    /** 最近一次建键或就地改键面时使用的中文 26 键键帽大小写偏好；设置变化后由 {@link #syncChineseKeyCase} 就地刷新。 */
    private String builtChineseKeyCase;
    /** 通用分支建的韩文键帽和它们的 QWERTY 字母，Shift 换的是双辅音键面，就地改它们（{@link #refreshLetterCase}）。 */
    private final java.util.List<Button> koreanKeyButtons = new java.util.ArrayList<>();
    private final java.util.List<String> koreanKeyInputs = new java.util.ArrayList<>();

    /** 14 键第 3 行左端的分词键；键面随组字状态在「符」和「分词」之间换（{@link #updateFourteenKeySeparator}）。不在 14 键字母层时为 null。 */
    private Button fourteenSeparatorKey;
    private Button fourteenLKey;
    /** 14 键、18 键的字母键和它们的键，下标一一对应；角标按 {@link #gridLettersEighteen} 查表。不在 14/18 键字母层时为空。 */
    private final java.util.List<KeyHintButton> gridLetterButtons = new java.util.ArrayList<>();
    private final java.util.List<FourteenKeyLayout.Key> gridLetterKeys = new java.util.ArrayList<>();
    private boolean gridLettersEighteen;
    private Button shiftSource;

    /** 偏好里的一个布尔触控开关。 */
    private boolean touchPreference(String key) {
        return s.imeBottomRow.touchPreference(key);
    }

    /** 把 SVC 建的 ⇧ ⌫ 换成画图标的键（每次 onCreateInputView 新建控件后各换一次）。 */
    void ensureIconKeys() {
        if (s.shiftButton != null && !(s.shiftButton instanceof KeyboardIconKey)) {
            Button original = s.shiftButton;
            shiftSource = original;
            KeyboardIconKey key = iconKey(original, KeyboardIconKey.Kind.SHIFT,
                original.getText(), original.getContentDescription(), "ShiftLeft");
            s.shiftButton = key;
        }
        if (s.deleteButton != null && !(s.deleteButton instanceof KeyboardIconKey)) {
            Button original = s.deleteButton;
            KeyboardIconKey key = iconKey(original, KeyboardIconKey.Kind.BACKSPACE,
                "⌫", "删除", "Backspace");
            bindBackspaceRepeat(key, s::deleteFromHandwriting);
            s.deleteButton = key;
        }
    }

    /** 原按钮执行点击并计数，替身负责绘制；两个身份必须随分词状态一起恢复。 */
    void updateShiftKeyIdentity(boolean separator) {
        String id = s.microsoftShiftActsAsFinal() ? "Semicolon" : separator ? "Quote" : "ShiftLeft";
        if (shiftSource != null) s.keyId(shiftSource, id);
        if (s.shiftButton != null) s.keyId(s.shiftButton, id);
        if (s.shiftButton instanceof KeyboardIconKey key) {
            // 画图标还是「分词」由 ⇧ 的键面规格定（ImeKeyFaces#show、KeyFaceSpecs.SHIFT）。
            KeyboardTypographyPolicy.setKeyTextSize(key,
                separator ? 14 : KeyboardTypographyPolicy.DEFAULT_KEY_TEXT_SP);
        }
    }

    private KeyboardIconKey iconKey(Button original, KeyboardIconKey.Kind kind,
            CharSequence text, CharSequence description, String keyId) {
        KeyboardIconKey key = new KeyboardIconKey(s, kind);
        key.setText(text);
        key.setContentDescription(description);
        ViewPolicy.bindClick(key, original::performClick);
        s.keyId(key, keyId);
        s.imeKeyFeedback.stageFace(original, key);
        return key;
    }

    /** 按键气泡；第一次用时加进面板之上的 KEY_PREVIEW 层，顶排键的气泡伸出面板上沿也不被截掉。 */
    private KeyboardKeyPreview keyPreview() {
        if (keyPreviewLayer == null) return null;
        FrameLayout host = s.imeOverlayHost.layer(OverlayLayer.KEY_PREVIEW);
        if (host == null) return null;
        if (keyPreview == null || keyPreview.getParent() != host) {
            keyPreview = new KeyboardKeyPreview(s);
            host.addView(keyPreview, LayoutPolicy.frameWrapParams());
        }
        return keyPreview;
    }

    private void showKeyPreview(Button key, String label) {
        // 密码框不放大显示按下的字符，避免旁观者看到输入。
        if (EditorPolicy.password(s.editorInputType)) return;
        KeyboardKeyPreview preview = keyPreview();
        if (preview == null || !key.isAttachedToWindow()) return;
        KeyboardSkin skin = s.imeStyler.themed(s.skin);
        if (skin != keyPreviewSkin) {
            keyPreviewSkin = skin;
            keyPreviewBackground = Color.parseColor(skin.keyBackground());
            keyPreviewForeground = Color.parseColor(skin.keyForeground());
        }
        preview.setColors(keyPreviewBackground, keyPreviewForeground,
            ColorPolicy.withAlpha(Color.BLACK, 20));
        key.getLocationInWindow(keyPreviewKeyLocation);
        keyPreviewLayer.getLocationInWindow(keyPreviewLayerLocation);
        float weight = key.getLayoutParams() instanceof LinearLayout.LayoutParams params
            ? params.weight : 1f;
        // 位置和左右夹边照旧按面板里的覆盖层算（气泡不伸出面板左右两侧），再平移到 KEY_PREVIEW 层的坐标里。
        preview.show(label, keyPreviewKeyLocation[0] - keyPreviewLayerLocation[0],
            keyPreviewKeyLocation[1] - keyPreviewLayerLocation[1], key.getWidth(), weight,
            keyPreviewLayer.getWidth());
        ((View) preview.getParent()).getLocationInWindow(keyPreviewHostLocation);
        preview.setTranslationX(preview.getTranslationX() + keyPreviewLayerLocation[0] - keyPreviewHostLocation[0]);
        preview.setTranslationY(preview.getTranslationY() + keyPreviewLayerLocation[1] - keyPreviewHostLocation[1]);
        keyPreviewOwner = key;
    }

    /** 无条件收起气泡（整体复位用）。 */
    void hideKeyPreview() {
        if (keyPreview != null) keyPreview.hide();
        keyPreviewOwner = null;
    }

    /** 只在气泡仍属于这个键时收起，避免先松开的手指收掉另一根仍按着的键的气泡。 */
    private void hideKeyPreview(Button key) {
        if (keyPreviewOwner == key) hideKeyPreview();
    }

    /** 九键复用字母键的预览；数字滑动另行更新键面，松手与取消只收起本键的气泡。 */
    void updateKeyPreview(Button key, MotionEvent event) {
        switch (event.getActionMasked()) {
            case MotionEvent.ACTION_DOWN -> {
                if (touchPreference(AndroidLocalSettings.KEY_POPUP))
                    showKeyPreview(key, key.getText().toString());
            }
            case MotionEvent.ACTION_UP, MotionEvent.ACTION_CANCEL -> hideKeyPreview(key);
            default -> { }
        }
    }

    /** 已显示的预览随滑动换成数字，不让关闭预览的设置被手势重新打开。 */
    void updateKeyPreviewLabel(Button key, String label) {
        if (keyPreviewOwner == key && keyPreview != null) keyPreview.setLabel(label);
    }

    /**
     * 符号滑动的气泡（#11822，{@link SymbolSwipe}）：滑出符号时显示符号，滑回取消时把字画淡。不看「按键弹出」：关掉时按下不画，滑出符号后才画，这是滑动已触发、还能滑回取消的唯一提示，与长按相同。这个键已有气泡就只换字。
     *
     * @param dimmed 已滑回取消，松手不输入
     */
    void showSwipePreview(Button key, String label, boolean dimmed) {
        if (label == null) {
            hideKeyPreview(key);
            return;
        }
        if (keyPreviewOwner == key && keyPreview != null) keyPreview.setLabel(label);
        else showKeyPreview(key, label);
        if (keyPreviewOwner == key && keyPreview != null) keyPreview.setDimmed(dimmed);
    }

    /** 收起 `key` 的气泡（符号滑动松手或取消）；气泡已属于别的键时不动。 */
    void hideSwipePreview(Button key) {
        hideKeyPreview(key);
    }

    /** 这次触摸的长按和滑动是否按普通点按处理，见 {@link SwipeHintPolicy#tapsOnly}：组字中候选栏可见时是，上屏后联想时不是。 */
    private boolean candidateTapsOnly() {
        return SwipeHintPolicy.tapsOnly(!s.dedicatedEnglish && !s.letterCaseSchemeActive()
            && ViewPolicy.isVisible(s.candidateViewport), s.view != null && s.view.optBoolean("prediction", false));
    }

    /**
     * 26 键字母键的手势，判定与 14/18 键共用 {@link GridKeyGesturePolicy}（#11822）：沿「滑动输入符号」的方向纵滑过「滑动距离」、且纵向位移大于横向时松手输入角标，滑回「滑动距离」的一半以内取消、松手什么都不输入（{@link SymbolSwipe}），再滑出去又输入角标，气泡跟着显示符号或把它画淡；中文反方向同样的纵滑打开选项并可继续拖选，英文和按大小写写字的方案反方向只是一次点按。长按英文键提供大小写、上下标和声调，中文键提供小写、大写与角标，按大小写写字的方案长按直接输入角标；长按不受滑动开关影响。关闭开关停用两种滑动。没触发手势时交给按钮点击；纵移超过 14 dp 却没触发手势（关闭滑动、没滑到「滑动距离」或英文反方向）时，即使位移让按钮取消了点击，松手仍补一次点按。按压按「按键弹出」显示气泡。
     *
     * <p>候选栏可见（组字中，不含上屏后联想，见 {@link SwipeHintPolicy#tapsOnly}）时长按和滑动都等价于一次点按，按压中途出现候选栏也一样。只跟按下的那根手指：键距外落下的第二根手指会被框架并进这个键，不能因此取消这次按键。
     *
     * <p>中文标点生效时（{@link MSIMEInputService#sendsChinesePunctuation}），Engine 会转写的那几个提示（( ) " ? !，见 {@link LetterHintTable#routesThroughEngine}）气泡显示中文键面，松手交给 {@link MSIMEInputService#punctuation}：组字中先按首选结束再接中文标点，智能标点、成对补全和引号交替都照常生效（#7069）。这里不走 `type()`，一次性 Shift 不会被一个标点用掉，与按字面上屏的其他提示一致。中文标点状态在手势触发时读，不在建键时记下，切换中文标点不必为此重建键行。
     *
     * @param input 键的字母，提示字符按它查 {@link LetterHintTable}；null 时这个键没有角标、长按和滑动，只有补点按
     */
    private void bindLetterGestures(Button key, String input) {
        final String hint = LetterHintTable.hint(input);
        final GridKeyGesturePolicy.Gesture[] gesture = {new GridKeyGesturePolicy.Gesture(null, hint != null, false)};
        Runnable hold = () -> {
            GridKeyGesturePolicy.Gesture current = gesture[0];
            if (current.consumed() || !key.isPressed()) return;
            // 组字中候选栏出现时，长按也交给普通按键点击，避免误打开字母选项；上屏后联想不算组字。
            if (candidateTapsOnly()) {
                current.composing();
                return;
            }
            // 长按不看「按键弹出」：这是手势已触发的唯一提示。
            if (s.dedicatedEnglish || !s.letterCaseSchemeActive()) {
                if (!current.hold()) return;
                hideKeyPreview(key);
                if (s.dedicatedEnglish) s.imeLayoutRows.showEnglishLetterOptions(key, input);
                else s.imeLayoutRows.showLetterOptions(key, input);
            } else if (current.holdSymbol()) {
                showKeyPreview(key, letterHintFace(input));
            }
        };
        key.setOnTouchListener((view, event) -> {
            GridKeyGesturePolicy.Gesture current = gesture[0];
            switch (event.getActionMasked()) {
                case MotionEvent.ACTION_DOWN -> {
                    // 反方向打开选项只在中文；每次按下按当前状态重建。
                    boolean chinese = !s.dedicatedEnglish && !s.letterCaseSchemeActive();
                    current = new GridKeyGesturePolicy.Gesture(null, hint != null, chinese && hint != null);
                    gesture[0] = current;
                    String direction = touchPreference(AndroidLocalSettings.SWIPE_DOWN_SYMBOLS)
                        ? s.localSettings.choice(AndroidLocalSettings.SWIPE_SYMBOLS_DIRECTION) : null;
                    current.start(event.getPointerId(0), DimensionPolicy.fromPixels(s, event.getX()),
                        DimensionPolicy.fromPixels(s, event.getY()), direction,
                        s.localSettings.integer(AndroidLocalSettings.SWIPE_SYMBOLS_DISTANCE), candidateTapsOnly());
                    s.imeLayoutRows.dismissNineKeyHoldOptions();
                    // 气泡读按下这一刻的键面：大小写变化是就地改键面（refreshLetterCase），建键时的键面可能已经过时。
                    if (touchPreference(AndroidLocalSettings.KEY_POPUP)) showKeyPreview(key, key.getText().toString());
                    if (hint != null) {
                        key.removeCallbacks(hold);
                        key.postDelayed(hold, ViewConfiguration.getLongPressTimeout());
                    }
                    return false;
                }
                case MotionEvent.ACTION_MOVE -> {
                    if (current.mode() == GridKeyGesturePolicy.Mode.OPTIONS) {
                        s.imeLayoutRows.moveLetterOptions(key, event);
                        return true;
                    }
                    if (candidateTapsOnly()) current.composing();
                    // 报的总是按下的那根手指、一根手指：见方法说明。
                    if (current.move(event.getPointerId(0), 1, DimensionPolicy.fromPixels(s, event.getX()),
                            DimensionPolicy.fromPixels(s, event.getY())))
                        letterGestureChanged(key, input, current, hold);
                    return current.consumed();
                }
                case MotionEvent.ACTION_UP -> {
                    key.removeCallbacks(hold);
                    hideKeyPreview(key);
                    if (candidateTapsOnly()) current.composing();
                    GridKeyGesturePolicy.Mode mode = current.mode();
                    if (mode == GridKeyGesturePolicy.Mode.PENDING) {
                        if (!current.forcesTap()) return false;
                        // 候选态的长按或滑动、关掉滑动或没滑到「滑动距离」的纵移都等价于一次普通点按，即使位移让 Button 自己取消了点击。
                        // 抬起时离键太远、Button 自己不会点击，这里补的那次点击不带按下点。
                        if (!TouchPointPolicy.releasedOnKey(event.getX(), event.getY(), key.getWidth(),
                                key.getHeight(), ViewConfiguration.get(s).getScaledTouchSlop()))
                            s.imeTouchPoints.pending.forget(key);
                        key.performClick();
                        key.setPressed(false);
                        return true;
                    }
                    MotionEvent cancel = MotionEvent.obtain(event);
                    cancel.setAction(MotionEvent.ACTION_CANCEL);
                    key.onTouchEvent(cancel);
                    cancel.recycle();
                    key.setPressed(false);
                    // 滑出符号或长按选项吞掉了这一下，它的按下点不再属于任何一次点击。
                    s.imeTouchPoints.pending.forget(key);
                    // 多指、换指，或滑出符号后又滑回取消：什么都不输入。
                    if (mode == GridKeyGesturePolicy.Mode.CANCELLED || mode == GridKeyGesturePolicy.Mode.DISARMED)
                        return true;
                    if (mode == GridKeyGesturePolicy.Mode.OPTIONS && s.imeLayoutRows.finishLetterOptions(key, event))
                        return true;
                    s.imeKeyFeedback.playFeedback(key);
                    s.countKey(key);
                    if (mode == GridKeyGesturePolicy.Mode.SYMBOL) s.imeLayoutRows.commitLetterHint(input);
                    return true;
                }
                case MotionEvent.ACTION_CANCEL -> {
                    current.cancel();
                    key.removeCallbacks(hold);
                    hideKeyPreview(key);
                    s.imeTouchPoints.pending.forget(key);
                    s.imeLayoutRows.cancelLetterOptions(key);
                    return false;
                }
                default -> { return false; }
            }
        });
    }

    /** 一次移动改变了 26 键字母键的手势：触发时停掉长按计时，气泡换成角标（滑回取消时画淡）或让位给选项。 */
    private void letterGestureChanged(Button key, String input, GridKeyGesturePolicy.Gesture gesture, Runnable hold) {
        if (gesture.consumed()) key.removeCallbacks(hold);
        switch (gesture.mode()) {
            case SYMBOL -> showSwipePreview(key, letterHintFace(input), false);
            case DISARMED -> showSwipePreview(key, letterHintFace(input), true);
            case OPTIONS -> {
                hideKeyPreview(key);
                s.imeLayoutRows.showLetterOptions(key, input);
            }
            case CANCELLED -> hideKeyPreview(key);
            default -> { }
        }
    }

    boolean alternatePinyinHints() {
        if (!s.alternatePinyinHints) return false;
        int scheme = s.view == null ? -1 : InputViewValuePolicy.scheme(s.view, -1);
        String mode = s.view == null ? "none" : InputViewValuePolicy.textOr(s.view, "local_mode", "none");
        return PinyinSymbolLayout.active(true, s.dedicatedEnglish, s.displayedTouchLayout(s.view), scheme, mode);
    }

    /** 26 键角标此刻的键面：中文标点状态在手势触发时读。 */
    String letterHintFace(String input) {
        if (alternatePinyinHints())
            return PinyinSymbolLayout.face(input, s.sendsChinesePunctuation(), s.punctuationMarks());
        return LetterHintTable.face(input, s.dedicatedEnglish, s.japaneseKeyfaces(),
            s.sendsChinesePunctuation(), s.punctuationMarks(), s.englishSwipeSymbols);
    }

    /** 第二行的缩进只在 9 键行出现；微软双拼分号或日语长音键占第十格时收起。 */
    void updateSecondRowIndent() {
        if (secondRowLeadingIndent == null) return;
        int visibility = microsoftTenKeys() || builtJapaneseRomaji ? View.GONE : View.VISIBLE;
        if (secondRowLeadingIndent.getVisibility() != visibility) {
            if (visibility == View.VISIBLE) {
                ViewPolicy.show(secondRowLeadingIndent);
                ViewPolicy.show(secondRowTrailingIndent);
            } else {
                ViewPolicy.hide(secondRowLeadingIndent);
                ViewPolicy.hide(secondRowTrailingIndent);
            }
        }
    }

    /** 第二行此刻是否带着微软双拼的第十个键（`;`）；与 SVC 每次渲染时设置那个键可见性的判断相同。 */
    private boolean microsoftTenKeys() {
        String localMode = s.view == null ? "none"
            : JsonPolicy.strictStringOrEmpty(s.view.opt("local_mode"));
        if (localMode.isEmpty()) localMode = "none";
        return s.microsoftFinalKey != null && MicrosoftShuangpinKeyPolicy.visible(
            s.dedicatedEnglish, s.selectedScheme, localMode, s.customShuangpinSemicolon());
    }

    /** 键行是否需要按分离式键盘的新状态重建：旋转、开关变化、改了中间空隙，或换到另一种布局之后。 */
    boolean splitStale() {
        return s.keyRows != null && (builtSplit != s.splitKeyboardDrawn()
            || builtSplit && (builtSplitWidthDp != splitWidthDp()
                || builtSplitGapPercent != s.splitKeyboardGapPercent()
                || builtSplitGapExplicit != s.splitKeyboardGapExplicit()));
    }

    /** 键行是否需要按「数字行」的新状态重建：设置页改了开关、或旋转让窗口高度跨过了 {@link KeyboardLayout#NUMBER_ROW_MIN_WINDOW_HEIGHT_DP} 之后。 */
    boolean numberRowStale() {
        return s.keyRows != null && (builtNumberRow != s.numberRowDrawn()
            || builtSymbolExtraRow != s.symbolExtraRowDrawn());
    }

    /** 正显示着 123 / #+= 层，而标点或顶部表情入口和建层时不一样了。 */
    boolean layerPunctuationStale() {
        return s.keyRows != null && builtLayerPunctuation != null
            && s.keyboardLayer == KeyboardLayout.Layer.SYMBOLS
            && (builtLayerPunctuation != s.sendsChinesePunctuation()
                || (builtLayerToolbarEmoji != null && builtLayerToolbarEmoji != (!s.toolbarHidden && s.toolbarEmoji))
                || (builtLayerLongSpace != null && builtLayerLongSpace != s.longSpaceLayoutActive(drawnTouchLayout))
                || (builtLayerSymbolFirst != null && builtLayerSymbolFirst != layerSymbolFirst()));
    }

    /** 123 / #+= 层的底行是否把返回键排到第二格：打开「符」与「123」互换、并且这块键面的字母层底行确实换成了以 符 打头（{@link KeyboardActionRow#symbolFirstMoves}），返回键留在字母层 123 那一格（#10061 的规则）。 */
    private boolean layerSymbolFirst() {
        return s.twentySixSymbolFirst
            && KeyboardActionRow.symbolFirstMoves(drawnTouchLayout, s.bottomRowStyle(drawnTouchLayout));
    }

    /** 分离式键盘中间的空隙：普通的 View，不是键、不可点击，也不带键距外边距，所以 {@link KeyboardKeyArea} 不会把落在这里的按下交给旁边的键，点它什么也不发生。 */
    private View splitGap() {
        View gap = new View(s);
        ViewPolicy.hideFromAccessibility(gap);
        return gap;
    }

    /** 使用当前应用窗口宽度，旋转和多窗口缩放后重新计算，不能沿用上次的键行份额。 */
    int splitWidthDp() {
        return s.getResources().getConfiguration().screenWidthDp;
    }

    /** 一个子视图在分离计算里的份额：按渲染后的最终可见状态计，隐藏的记 0；微软双拼的 `;` 键在建行时还没被渲染校正，按 {@link #microsoftTenKeys} 计。 */
    private float splitWeight(View child) {
        if (child == s.microsoftFinalKey) return microsoftTenKeys() ? 1f : 0f;
        if (ViewPolicy.isGone(child)) return 0f;
        return child.getLayoutParams() instanceof LinearLayout.LayoutParams params ? params.weight : 0f;
    }

    private float[] splitWeights(LinearLayout row) {
        float[] weights = new float[row.getChildCount()];
        for (int index = 0; index < weights.length; index++) weights[index] = splitWeight(row.getChildAt(index));
        return weights;
    }

    private static float sum(float[] weights) {
        float total = 0f;
        for (float weight : weights) total += weight;
        return total;
    }

    /** 在键边界上把一行分成左右两半，中间插入随窗口宽度扩展的空隙（断点规则见 {@link SplitKeyboardPolicy#cutIndex}）。 */
    void splitRow(LinearLayout row) {
        splitRow(row, 0f);
    }

    /** 同 {@link #splitRow(LinearLayout)}，空隙里要再放一个份额为 {@code duplicateWeight} 的重复键（{@link SplitKeyboardPolicy#gapWeight(float, float)}）。 */
    private void splitRow(LinearLayout row, float duplicateWeight) {
        float[] weights = splitWeights(row);
        row.addView(splitGap(), SplitKeyboardPolicy.cutIndex(weights), LayoutPolicy.weightedMatchParentParams(
            SplitKeyboardPolicy.gapWeight(sum(weights), duplicateWeight, splitWidthDp(), s.splitKeyboardGapPercent(),
                s.splitKeyboardGapExplicit())));
    }

    /**
     * 底行（字母层的功能行、123 / #+= 层自带的底行）不在键边界上断，而是把空格键拆成两个：原来的空格键留在左半边的内侧，{@link ImeBottomRow#splitSpaceButton} 放在右半边的内侧，两者都是空格，长按语音和拖动移光标也都在。左边那一半的宽度让空隙落在整行正中（{@link SplitKeyboardPolicy#leftSpaceWeight}）。行里没有空格键时按普通行处理。
     */
    void splitSpaceRow(LinearLayout row) {
        Button space = s.spaceButton;
        int spaceIndex = space == null ? -1 : row.indexOfChild(space);
        if (spaceIndex < 0) {
            splitRow(row);
            return;
        }
        float[] weights = splitWeights(row);
        float total = sum(weights);
        float left = SplitKeyboardPolicy.leftSpaceWeight(weights, spaceIndex);
        float right = weights[spaceIndex] - left;
        space.setLayoutParams(LayoutPolicy.weightedMatchParentParams(left));
        row.addView(splitGap(), spaceIndex + 1,
            LayoutPolicy.weightedMatchParentParams(SplitKeyboardPolicy.gapWeight(total, 0f, splitWidthDp(),
                s.splitKeyboardGapPercent(), s.splitKeyboardGapExplicit())));
        Button second = s.imeBottomRow.splitSpaceButton();
        if (second.getParent() instanceof android.view.ViewGroup parent) parent.removeView(second);
        ViewPolicy.show(second);
        row.addView(second, spaceIndex + 2, LayoutPolicy.weightedMatchParentParams(right));
    }

    /**
     * 分离式数字九宫格的底行：按 {@link SplitKeyboardPolicy#numberPadActionRowSplit} 缩放左右两段各键份额并在 0 / 空格前插入中缝，使左段、中缝与右段和上方数字九宫格前三行垂直对齐，且 0 始终留在右侧 1–9 下方。
     */
    void splitNumberPadActionRow(LinearLayout row, java.util.List<KeyboardActionRow.DesignEntry> entries,
            LanguageCyclePosition cycle, NineKeySplitPolicy.Columns cycleColumns, boolean symbolFirst) {
        if (entries == null || entries.isEmpty() || row.getChildCount() != entries.size()) {
            splitRow(row);
            return;
        }
        SplitKeyboardPolicy.NumberPadActionRowSplit plan = SplitKeyboardPolicy.numberPadActionRowSplit(
            entries, splitWidthDp(), s.splitKeyboardGapPercent(), s.splitKeyboardGapExplicit());
        float[] weights = plan.keyWeights();
        cycle.alignBorrowedSplitNumberPad(entries, weights, plan.gapWeight(), cycleColumns, symbolFirst);
        for (int index = 0; index < weights.length; index++) {
            row.getChildAt(index).setLayoutParams(LayoutPolicy.weightedMatchParentParams(weights[index]));
        }
        row.addView(splitGap(), plan.cutIndex(), LayoutPolicy.weightedMatchParentParams(plan.gapWeight()));
    }

    /** 26 键第二排两端的半键缩进：和 14/18 键「宽窄」第二排的占位格一样，建完这一排后指定所属的键（{@link KeyboardSpacer#setOwner}），点在里面不丢。 */
    private KeyboardSpacer indent() {
        return new KeyboardSpacer(s);
    }

    /** 这一次删除键按压的滑动阶段，见 {@link BackspaceSwipePolicy}。 */
    private BackspaceSwipePolicy.Phase backspaceSwipePhase = BackspaceSwipePolicy.Phase.IDLE;
    private boolean backspaceUndo;
    private boolean backspaceUndoHeld;
    private boolean backspaceTouchedComposition;
    private BackspaceScrub backspaceScrub;
    private float backspaceDownX;
    private float backspaceDownY;
    private float backspaceTravel;
    private float backspaceActivation;
    private int backspaceInitialDeleted;
    private boolean backspaceHorizontal;

    void recordBackspaceScrubDelete(CharSequence before) {
        if (backspaceScrub != null) backspaceScrub.ordinaryDelete(before);
    }

    boolean hasBackspaceScrub() {
        return backspaceScrub != null && backspaceScrub.available();
    }

    void invalidateBackspaceScrub() {
        if (backspaceScrub != null) backspaceScrub.invalidate();
    }

    /**
     * 短按删一次，按住连删并逐级加速；左滑锁定水平删除，未松手时右滑恢复（#9324）。上下滑仍提供快速删除（#5585）与撤回（#8325），方向一旦锁定就不切换。
     */
    void bindBackspaceRepeat(Button button, Runnable action) {
        button.setOnTouchListener((view, event) -> {
            switch (event.getActionMasked()) {
                case MotionEvent.ACTION_DOWN -> {
                    cancelBackspaceRepeat();
                    s.backspaceRepeatButton = button;
                    s.backspaceRepeated = false;
                    s.backspaceClearedComposition = false;
                    backspaceTouchedComposition = s.hasEngineComposition();
                    backspaceUndo = s.canUndoQuickDelete();
                    backspaceDownX = event.getRawX();
                    backspaceDownY = event.getRawY();
                    int[] keyLocation = new int[2];
                    int[] rootLocation = new int[2];
                    button.getLocationOnScreen(keyLocation);
                    if (s.keyboardRoot != null) s.keyboardRoot.getLocationOnScreen(rootLocation);
                    backspaceTravel = Math.max(32f * DimensionPolicy.density(s),
                        keyLocation[0] + event.getX() - rootLocation[0] - 8f * DimensionPolicy.density(s));
                    if (!backspaceUndo) backspaceScrub = s.beginBackspaceScrub();
                    button.setPressed(true);
                    // 没有备份时按下即删并计数；有备份先等到松手，免得下滑撤回之前又破坏恢复位置。
                    if (!backspaceUndo) button.performClick();
                    s.backspaceRepeatTask = new Runnable() {
                        private int repeats;

                        @Override public void run() {
                            if (s.backspaceRepeatButton != button || !button.isPressed()) return;
                            if (backspaceUndo) {
                                backspaceUndoHeld = true;
                                backspaceSwipePhase = BackspaceSwipePolicy.Phase.REVEALED;
                                if (s.quickDeleteOverlay != null) s.quickDeleteOverlay.show(button, false, true);
                                return;
                            }
                            // 连删无论重复几次都算一次按压，按下时已经计数。
                            s.backspaceRepeated = true;
                            if (backspaceTouchedComposition || s.hasEngineComposition()) {
                                if (s.hasEngineComposition()) {
                                    backspaceTouchedComposition = true;
                                    s.imeKeyFeedback.playFeedback(button);
                                    // 长按删除整个音节，汉字列表打开时也一样。
                                    s.discardComposition();
                                }
                                s.backspaceClearedComposition = true;
                                s.main.removeCallbacks(this);
                                s.backspaceRepeatTask = null;
                                return;
                            }
                            if (repeats == 0 && s.quickDeleteOverlay != null
                                    && button.getWindowToken() != null
                                    && BackspaceSwipePolicy.available(s.quickDeleteOverlay.keyTop(button),
                                        DimensionPolicy.density(s))) {
                                // 长按先提示可上滑清空；手指仍在键内时保持连删，松手不能直接清空。
                                s.quickDeleteOverlay.show(button, false);
                            }
                            s.imeKeyFeedback.playFeedback(button);
                            action.run();
                            repeats++;
                            s.main.postDelayed(this, BackspaceRepeatPolicy.repeatInterval(repeats));
                        }
                    };
                    s.main.postDelayed(s.backspaceRepeatTask, BackspaceRepeatPolicy.INITIAL_DELAY_MS);
                    return true;
                }
                case MotionEvent.ACTION_MOVE -> {
                    if (s.backspaceRepeatButton != button) return true;
                    float dx = backspaceDownX - event.getRawX();
                    if (!backspaceHorizontal && backspaceScrub != null && backspaceScrub.available()
                            && backspaceSwipePhase == BackspaceSwipePolicy.Phase.IDLE
                            && BackspaceScrub.starts(dx, event.getRawY() - backspaceDownY, DimensionPolicy.density(s))) {
                        backspaceHorizontal = true;
                        backspaceActivation = 8f * DimensionPolicy.density(s);
                        backspaceInitialDeleted = Math.max(1, backspaceScrub.deleted());
                        stopBackspaceRepeatTask();
                        button.setPressed(false);
                        if (s.quickDeleteOverlay != null) s.quickDeleteOverlay.hide();
                        s.imeKeyFeedback.playFeedback(button);
                    }
                    if (backspaceHorizontal) {
                        int deleted = BackspaceScrub.deletionCount(dx, backspaceTravel, backspaceScrub.count(),
                            backspaceActivation, backspaceInitialDeleted);
                        s.moveBackspaceScrub(backspaceScrub, deleted);
                        return true;
                    }
                    if (backspaceUndo) {
                        if (backspaceUndoHeld) {
                            BackspaceSwipePolicy.Phase next = BackspaceSwipePolicy.undoPhase(
                                fingerYInKey(button, event.getRawY()), button.getHeight(), DimensionPolicy.density(s));
                            if (next != backspaceSwipePhase && next == BackspaceSwipePolicy.Phase.ARMED)
                                s.imeKeyFeedback.playFeedback(button);
                            backspaceSwipePhase = next;
                            if (s.quickDeleteOverlay != null)
                                s.quickDeleteOverlay.show(button, next == BackspaceSwipePolicy.Phase.ARMED, true);
                        } else if (event.getX() < 0 || event.getX() >= button.getWidth()
                                || fingerYInKey(button, event.getRawY()) < 0
                                || fingerYInKey(button, event.getRawY()) >= button.getHeight()) {
                            // 未到长按时离开键，取消这次点击；不能顺便删掉备份的位置。
                            stopBackspaceRepeatTask();
                            button.setPressed(false);
                        }
                        return true;
                    }
                    if (trackBackspaceSwipe(button, event.getRawY())) return true;
                    if (event.getX() < 0 || fingerYInKey(button, event.getRawY()) < 0
                            || event.getX() >= button.getWidth()
                            || fingerYInKey(button, event.getRawY()) >= button.getHeight()) {
                        // 手指离开键就停止连删，但仍跟踪这次按压：接着往上滑还能弹出快速删除框。
                        stopBackspaceRepeatTask();
                        button.setPressed(false);
                    }
                    return true;
                }
                case MotionEvent.ACTION_UP -> {
                    BackspaceSwipePolicy.ClearTarget target = s.backspaceRepeatButton == button
                        ? BackspaceSwipePolicy.clearTarget(backspaceSwipePhase,
                            backspaceTouchedComposition, s.hasEngineComposition())
                        : BackspaceSwipePolicy.ClearTarget.NONE;
                    boolean undo = backspaceUndo;
                    boolean click = undo && !backspaceUndoHeld && button.isPressed();
                    cancelBackspaceRepeat();
                    button.setPressed(false);
                    if (target != BackspaceSwipePolicy.ClearTarget.NONE) {
                        // 松手清空是确认，不是这次按键的删除：按下时的反馈不顶替它。
                        s.imeKeyFeedback.confirm(button);
                        if (undo) s.undoQuickDelete();
                        else if (target == BackspaceSwipePolicy.ClearTarget.COMPOSITION) {
                            if (s.hasEngineComposition()) s.discardComposition();
                        } else if ("all".equals(s.localSettings.choice(AndroidLocalSettings.QUICK_DELETE_SCOPE)))
                            s.deleteAllInput();
                        else s.deleteAllBeforeCursor();
                    }
                    if (click) button.performClick();
                    return true;
                }
                case MotionEvent.ACTION_CANCEL, MotionEvent.ACTION_OUTSIDE -> {
                    cancelBackspaceRepeat();
                    button.setPressed(false);
                    return true;
                }
                default -> { return true; }
            }
        });
    }

    /** 指尖在删除键布局坐标系里的位置（键上沿为 0，向下增大）；键盘在手势中途变高变矮时按此刻的布局换算（{@link QuickDeleteOverlay#fingerY}），并按{@link BackspaceSwipePolicy#fingerYInKey}撤掉按住时键自己的缩小。 */
    private float fingerYInKey(Button button, float rawY) {
        QuickDeleteOverlay overlay = s.quickDeleteOverlay;
        return overlay == null ? 0f : BackspaceSwipePolicy.fingerYInKey(
            overlay.fingerY(rawY), overlay.keyTop(button), button.getScaleY());
    }

    /**
     * 按 {@link BackspaceSwipePolicy} 更新上滑阶段并画框；返回 true 表示这次移动已经属于上滑手势（框弹出过）。第一次弹出时停掉连删，进入待命时给一次按键反馈。
     *
     * <p>`rawY` 是手指在屏幕上的位置，换算到键盘外框此刻的布局再和删除键比较：手势中途键盘变高变矮时（例如按下即删让英文单词的建议行收起），系统还在按旧的窗口位置换算坐标，直接用它会把指尖判低这一段高度，滑到待命线上方也可能只算弹出、不算待命。
     */
    private boolean trackBackspaceSwipe(Button button, float rawY) {
        QuickDeleteOverlay overlay = s.quickDeleteOverlay;
        if (overlay == null || button.getWindowToken() == null) return false;
        float keyTop = overlay.keyTop(button);
        BackspaceSwipePolicy.Phase next = BackspaceSwipePolicy.next(backspaceSwipePhase,
            overlay.fingerY(rawY), keyTop, DimensionPolicy.density(s));
        if (next == BackspaceSwipePolicy.Phase.IDLE) return false;
        BackspaceSwipePolicy.Phase previous = backspaceSwipePhase;
        backspaceSwipePhase = next;
        if (previous == BackspaceSwipePolicy.Phase.IDLE) {
            backspaceScrub = null;
            stopBackspaceRepeatTask();
            button.setPressed(false);
        }
        if (next != previous) {
            if (next == BackspaceSwipePolicy.Phase.ARMED) s.imeKeyFeedback.playFeedback(button);
            overlay.show(button, next == BackspaceSwipePolicy.Phase.ARMED);
        }
        return true;
    }

    private void stopBackspaceRepeatTask() {
        if (s.backspaceRepeatTask != null) s.main.removeCallbacks(s.backspaceRepeatTask);
        s.backspaceRepeatTask = null;
    }

    void cancelBackspaceRepeat() {
        stopBackspaceRepeatTask();
        if (s.backspaceRepeatButton != null) s.backspaceRepeatButton.setPressed(false);
        s.backspaceRepeatButton = null;
        s.backspaceRepeated = false;
        s.backspaceClearedComposition = false;
        backspaceSwipePhase = BackspaceSwipePolicy.Phase.IDLE;
        backspaceUndo = false;
        backspaceUndoHeld = false;
        backspaceTouchedComposition = false;
        backspaceScrub = null;
        backspaceHorizontal = false;
        if (s.quickDeleteOverlay != null) s.quickDeleteOverlay.hide();
    }

    /**
     * 大小写变了（Shift、一次性大写用掉、自动大写，或 Shift 顺带从中文切到英文）之后更新字母键。键行是通用分支在字母层建的，且布局、分离式键盘、数字行都和建的时候一样时，就地改每个字母键的键面和无障碍描述；否则整组重建。
     *
     * <p>不重建是 #6997 第 5 项的修法：重建会先 `removeAllViews` 再建新键，新键在下一次布局之前宽高都是 0，这段时间里落下的按压找不到键被整个丢掉；按在旧键上的手指也会因为旧键被摘下而收不到抬起。大小写只改键面，不改键的个数和位置，所以原来的键可以留着。
     */
    void refreshLetterCase() {
        if (!relabelLetterCase()) rebuildKeyRows();
    }

    /** 设置页修改中文 26 键键帽大小写后，未重建键行时就地刷新字母键面。 */
    void syncChineseKeyCase() {
        if (builtLetterLayout < 0 || s.keyboardLayer != KeyboardLayout.Layer.LETTERS) return;
        String current = s.localSettings.choice(AndroidLocalSettings.CHINESE_KEY_CASE);
        if (!current.equals(builtChineseKeyCase)) refreshLetterCase();
    }

    private boolean relabelLetterCase() {
        if (s.keyRows == null || builtLetterLayout < 0
                || s.keyboardLayer != KeyboardLayout.Layer.LETTERS
                || s.displayedTouchLayout(s.view) != builtLetterLayout
                || builtJapaneseRomaji != japaneseRomaji()
                || splitStale() || numberRowStale() || letterWidthsStale()
                || builtSplit && microsoftTenKeys() != builtMicrosoftTenKeys) return false;
        // 与 rebuildKeyRows 通用分支里算键面的四项相同；中英和本地模式变了也只影响键面。
        boolean chineseMode = !s.dedicatedEnglish && !s.letterCaseSchemeActive();
        boolean japanese = s.japaneseSchemeActive();
        boolean localMode = s.view != null
            && !"none".equals(JsonPolicy.strictStringOrEmpty(s.view.opt("local_mode")));
        boolean shifted = s.letterCase.usesUppercase();
        String keyCase = s.localSettings.choice(AndroidLocalSettings.CHINESE_KEY_CASE);
        for (int index = 0; index < s.shuangpinKeyButtons.size(); index++) {
            String input = s.shuangpinKeyInputs.get(index);
            if (";".equals(input)) continue;
            Button key = s.shuangpinKeyButtons.get(index);
            key.setText(LetterKeyFacePolicy.face(input, chineseMode, japanese, localMode, shifted, keyCase));
            key.setContentDescription(LetterKeyFacePolicy.accessibilityLabel(
                input, chineseMode, localMode, shifted));
        }
        for (int index = 0; index < koreanKeyButtons.size(); index++) {
            String input = koreanKeyInputs.get(index);
            Button key = koreanKeyButtons.get(index);
            key.setText(KoreanKeyboardLayout.face(input, shifted));
            key.setContentDescription(KoreanKeyboardLayout.accessibilityLabel(input, shifted));
        }
        builtChineseKeyCase = keyCase;
        return true;
    }

    private int drawnTouchLayout = -1;

    /** 底行跟随已经构建的主键区，不提前采用尚未重建键区的会话快照。 */
    int drawnTouchLayout() {
        return drawnTouchLayout < 0 ? s.displayedTouchLayout(s.view) : drawnTouchLayout;
    }

    private LanguageCyclePosition builtCyclePosition = LanguageCyclePosition.ORIGINAL;
    private boolean builtCycleLanguageInSidePad;

    LanguageCyclePosition cyclePosition() {
        return LanguageCyclePosition.of(s.localSettings.bool(AndroidLocalSettings.LANGUAGE_KEY_CYCLE),
            s.localSettings.bool(AndroidLocalSettings.SWAP_LANGUAGE_NUMBER_KEYS), s.languageKeyLeft);
    }

    private boolean builtLanguageNumberSwap;
    private boolean builtNumberPad;

    boolean languageNumberSwapStale() {
        return builtLanguageNumberSwap != s.localSettings.bool(AndroidLocalSettings.SWAP_LANGUAGE_NUMBER_KEYS)
            || builtCyclePosition != cyclePosition()
            || builtCycleLanguageInSidePad != s.imeFrame.splitCycleLanguageInSidePad();
    }

    /** 最近一次 {@link #rebuildKeyRows} 建在哪个容器上；onCreateInputView 换了新容器后旧的记录不能再拿来判断键行是否可留。 */
    private LinearLayout builtKeyRows;

    /**
     * 换输入框时更新键行。原来每次 onStartInput 都整组重建，低端机上每换一个输入框（连同切到桌面、设置页这类不打字的窗口）都要摘掉再新建几十个键和它们的底图。只有通用分支在字母层建的键行（26 键、韩文、大千注音）能留：布局、分离式键盘、数字行、中英/数字键互换和数字页状态都和建的时候一样时，键的个数和位置不变，只做重建时顺带做的逐框复位，键面经 {@link #relabelLetterCase} 就地换。其余布局（九键、14 键、笔画、手写、符号层）键行里带着各自的状态，照旧整组重建。
     */
    void refreshKeyRowsForEditor() {
        if (!letterRowsReusable()) {
            rebuildKeyRows();
            return;
        }
        ensureIconKeys();
        s.imeBottomRow.ensureFaces();
        hideKeyPreview();
        // 与 rebuildKeyRows 相同：字母层上不留上一个输入框的 #+= 页。
        moreSymbols = false;
        s.imeLayoutRows.hideJapaneseFlickPreview();
        s.deactivateHandwriting();
        if (!relabelLetterCase()) {
            rebuildKeyRows();
            return;
        }
        s.imeStyler.applyKeyboardGeometry();
        s.imeTouchPoints.registerAfterLayout();
    }

    private boolean letterRowsReusable() {
        return s.keyRows != null && s.keyRows == builtKeyRows && s.keyRows.getChildCount() > 0
            && builtLetterLayout >= 0
            && s.keyboardLayer == KeyboardLayout.Layer.LETTERS
            && s.displayedTouchLayout(s.view) == builtLetterLayout
            && !splitStale() && !numberRowStale() && !languageNumberSwapStale() && !numberPadStale()
            && !letterWidthsStale()
            && !(builtSplit && microsoftTenKeys() != builtMicrosoftTenKeys);
    }

    void rebuildKeyRows() {
        if (s.keyRows == null) return;
        // 长按语音覆盖共同父容器，键行重建也必须结束旧面板与录音。
        if (s.imeVoiceEntry != null && s.imeVoiceEntry.coversActionRow()) s.imeVoiceEntry.cancel();
        builtKeyRows = s.keyRows;
        drawnTouchLayout = s.displayedTouchLayout(s.view);
        builtCyclePosition = cyclePosition();
        builtCycleLanguageInSidePad = s.imeFrame.splitCycleLanguageInSidePad();
        builtLanguageNumberSwap = s.localSettings.bool(AndroidLocalSettings.SWAP_LANGUAGE_NUMBER_KEYS);
        builtLayerPunctuation = null;
        builtLayerToolbarEmoji = null;
        builtLayerLongSpace = null;
        builtLayerSymbolFirst = null;
        builtLetterLayout = -1;
        builtChineseKeyCase = null;
        builtJapaneseRomaji = japaneseRomaji();
        koreanKeyButtons.clear();
        koreanKeyInputs.clear();
        // 字母数字行在下方构建时记上；符号补充行独立记录，避免提前返回的网格分支丢失第五排。
        builtNumberRow = false;
        builtLetterWidths = null;
        builtSymbolExtraRow = s.symbolExtraRowDrawn();
        boolean split = s.splitKeyboardDrawn();
        builtSplitWidthDp = splitWidthDp();
        builtSplitGapPercent = s.splitKeyboardGapPercent();
        builtSplitGapExplicit = s.splitKeyboardGapExplicit();
        if (split != builtSplit) {
            builtSplit = split;
            // 分离式键盘铺满宽度，其余情况回到大屏的限宽外框；单手模式在分离时让位，换回来时恢复。
            s.imeStyler.applyKeyboardSurfaceGeometry();
            s.imeFrame.applyOneHanded();
        }
        ensureIconKeys();
        s.imeBottomRow.ensureFaces();
        hideKeyPreview();
        secondRowLeadingIndent = null;
        secondRowTrailingIndent = null;
        // 数字输入框沿用同一个输入法服务实例时，不能继承上一个文本框停留的 #+= 页。
        if (s.keyboardLayer == KeyboardLayout.Layer.LETTERS || s.directNumberPad()) moreSymbols = false;
        builtNumberPad = numberPadDrawn();
        s.imeLayoutRows.hideJapaneseFlickPreview();
        s.deactivateHandwriting();
        s.symbolKeyButtons.clear();
        s.symbolKeyInputs.clear();
        s.shuangpinKeyButtons.clear();
        s.shuangpinKeyInputs.clear();
        s.imeTouchPoints.forgetKeys();
        s.microsoftFinalKey = null;
        s.nineKeySidebar = null;
        s.nineKeySymbolKey = null;
        s.imeLayoutRows.forgetNineKeyGrid();
        s.strokeWildcardKey = null;
        s.japaneseSpaceKey = null;
        s.japaneseReturnKey = null;
        s.japaneseSymbolsKey = null;
        s.japaneseLanguageKey = null;
        s.japaneseVariantsButton = null;
        fourteenSeparatorKey = null;
        fourteenLKey = null;
        gridLetterButtons.clear();
        gridLetterKeys.clear();
        s.imeKeyFaces.reset();
        s.keyRows.removeAllViews();
        if (builtSymbolExtraRow) addSymbolExtraRow();
        // 每种键面的数字层都借数字九宫格（日文假名网格也一样），所以排在各键面自己的分支之前；拼音九键的字母层也由这里建。
        if (numberPadDrawn() || (s.keyboardLayer == KeyboardLayout.Layer.LETTERS
                && s.displayedTouchLayout(s.view) == MSIMEInputService.QUANPIN_NINE_KEY_LAYOUT)) {
            s.imeLayoutRows.rebuildNineKeyRows();
            s.imeStyler.applyKeyboardGeometry();
            s.imeTouchPoints.registerAfterLayout();
            return;
        }
        if (s.keyboardLayer == KeyboardLayout.Layer.LETTERS
                && s.displayedTouchLayout(s.view) == MSIMEInputService.JAPANESE_NINE_KEY_LAYOUT) {
            s.imeLayoutRows.rebuildJapaneseNineKeyRows();
            s.imeStyler.applyKeyboardGeometry();
            s.imeTouchPoints.registerAfterLayout();
            return;
        }
        if (s.keyboardLayer == KeyboardLayout.Layer.LETTERS
            && s.displayedTouchLayout(s.view) == MSIMEInputService.HANDWRITING_LAYOUT) {
            s.imeLayoutRows.rebuildHandwritingRows();
            s.imeStyler.applyKeyboardGeometry();
            s.imeTouchPoints.registerAfterLayout();
            return;
        }
        // 笔画字母层画笔画网格，数字层已由前面的数字九宫格接管。
        if (s.keyboardLayer == KeyboardLayout.Layer.LETTERS
            && s.displayedTouchLayout(s.view) == KeyboardLayout.STROKE_LAYOUT) {
            s.imeLayoutRows.rebuildStrokeRows();
            s.imeStyler.applyKeyboardGeometry();
            s.imeTouchPoints.registerAfterLayout();
            return;
        }
        // 注音 9 键只在字母层画音键，数字层直接上屏数字，不交给引擎组音。
        if (s.keyboardLayer == KeyboardLayout.Layer.LETTERS
            && s.displayedTouchLayout(s.view) == KeyboardLayout.ZHUYIN_NINE_KEY_LAYOUT) {
            s.imeLayoutRows.rebuildZhuyinNineKeyRows();
            s.imeStyler.applyKeyboardGeometry();
            s.imeTouchPoints.registerAfterLayout();
            return;
        }
        // 字母组网格只在字母层画三行，数字层与二十六键复用同一个九宫格。
        if (s.keyboardLayer == KeyboardLayout.Layer.LETTERS
            && KeyboardLayout.drawsLetterGrid(s.displayedTouchLayout(s.view))) {
            rebuildFourteenKeyRows();
            s.imeStyler.applyKeyboardGeometry();
            s.imeTouchPoints.registerAfterLayout();
            return;
        }
        // 数字层不是数字九宫格时就是 #+= 扩展符号页：除注音外每种键面都画同一张设计稿的符号页，字符原样上屏、不经 Engine，日文假名网格也用它。注音（大千和注音九键）的 #+= 是共享符号行，落到下面的通用分支（KeyboardLayout.drawsSharedSymbolRows）。
        if (s.keyboardLayer == KeyboardLayout.Layer.SYMBOLS && !sharedSymbolRowsDrawn()) {
            rebuildDesignLayer();
            s.imeBottomRow.updateActionRow();
            s.imeStyler.applyKeyboardGeometry();
            s.imeTouchPoints.registerAfterLayout();
            return;
        }
        // 越南语字母和藏文的威利转写字母按敲下的大小写写入，所以键面像英文键一样显示大小写，而不是中文键盘的大写键面；日语罗马字也不画大写键面，见 LetterKeyFacePolicy.displaysUppercase。
        boolean chineseMode = !s.dedicatedEnglish && !s.letterCaseSchemeActive();
        boolean japanese = s.japaneseSchemeActive();
        boolean localMode = s.view != null
            && !"none".equals(JsonPolicy.strictStringOrEmpty(s.view.opt("local_mode")));
        boolean shifted = s.letterCase.usesUppercase();
        String keyCase = s.localSettings.choice(AndroidLocalSettings.CHINESE_KEY_CASE);
        boolean koreanKeycaps = s.keyboardLayer == KeyboardLayout.Layer.LETTERS
            && s.displayedTouchLayout(s.view) == KeyboardLayout.KOREAN_LAYOUT;
        boolean zhuyinLayout = s.displayedTouchLayout(s.view) == KeyboardLayout.ZHUYIN_LAYOUT;
        boolean zhuyinKeycaps = zhuyinLayout && s.keyboardLayer == KeyboardLayout.Layer.LETTERS;
        // 注音的 #+= 页（大千和注音九键共用的共享符号行）：大千会读成音键的数字和标点按字面上屏。
        boolean zhuyinSymbols = sharedSymbolRowsDrawn();
        // 新设计的字母键：22 sp 键面，26 键（不含韩文与注音键面）右上角画提示符。长按总能输入它，所以关掉「滑动输入符号」也照画。
        boolean standardLetters = s.keyboardLayer == KeyboardLayout.Layer.LETTERS
            && !koreanKeycaps && !zhuyinKeycaps;
        // The face is the policy's job; the key itself always sends its canonical lowercase form.
        java.util.List<java.util.List<String>> rows = JapaneseRomajiLayout.rows(
            KeyboardLayout.rows(s.keyboardLayer, s.displayedTouchLayout(s.view)),
            standardLetters && builtJapaneseRomaji);
        // 大千注音四行各占完整键高，避免压成三行后按键过矮；其他多行布局沿用三行高的整块。
        LinearLayout block = null;
        if (rows.size() > 3) {
            int blockRows = zhuyinKeycaps ? rows.size() : 3;
            block = LayoutPolicy.column(s);
            s.imeStyler.adjustRowBlockHeight(block, blockRows);
            s.keyRows.addView(block, LayoutPolicy.matchWidthHeightPx(
                s.pixels(KeyboardGeometry.KEY_ROW_HEIGHT_DP * blockRows)));
        }
        boolean tibetanSymbols = s.keyboardLayer == KeyboardLayout.Layer.SYMBOLS
            && s.tibetanSchemeActive();
        // 一行里的一个字符键。分离式键盘在右半边重复的 G、V（#6022）也从这里建，和左半边那个是同一种键。
        java.util.function.Function<String, Button> characterKey = rowKey -> {
            // 藏文的符号页把 `=` 换成叠写用的 `+`。
            final String key = KeyboardLayout.symbolRowKey(rowKey, tibetanSymbols);
            final String input = key;
            String face = s.keyboardLayer == KeyboardLayout.Layer.SYMBOLS
                ? s.symbolFace(key)
                : koreanKeycaps ? KoreanKeyboardLayout.face(key, shifted)
                : zhuyinKeycaps ? ZhuyinKeyboardLayout.face(key)
                : LetterKeyFacePolicy.face(key, chineseMode, japanese, localMode, shifted, keyCase);
            Button keyButton;
            if (standardLetters && builtJapaneseRomaji
                    && JapaneseRomajiLayout.LONG_VOWEL_INPUT.equals(input)) {
                keyButton = s.keyboardKey(JapaneseRomajiLayout.LONG_VOWEL_FACE, "长音符 ー",
                    () -> s.character(JapaneseRomajiLayout.LONG_VOWEL_INPUT.charAt(0), false));
                if (keyButton instanceof KeyboardPressButton press)
                    press.setKeyboardRole(KeyboardKeyRole.KEY);
                s.imeKeyFaces.attach(keyButton, KeyFaceRole.LONG_VOWEL);
                return s.keyId(keyButton, KeyPressIds.forCharacter(input.charAt(0)));
            }
            if (zhuyinKeycaps) {
                // 键面只显示注音符号；type() 仍发送大千 ASCII 键，由引擎组音与转换。
                keyButton = s.keyboardKey(face, face, () -> s.type(input.charAt(0)));
                keyButton.setContentDescription(ZhuyinKeyboardLayout.accessibilityLabel(key));
                if (keyButton instanceof KeyboardPressButton press)
                    press.setKeyboardRole(KeyboardKeyRole.KEY);
                // 字号由大千的键组定；声调键按自己的墨迹居中、放大画（字形表 KeyGlyphs）。
                s.imeKeyFaces.attach(keyButton, KeyFaceRole.DACHEN);
            } else if (zhuyinSymbols && ZhuyinKeyboardLayout.claimsSymbol(key)) {
                // Dachen reads these digits and marks as bopomofo and tone keys, so the symbol page writes what its key shows instead of handing the key to the Engine. Zhuyin nine-key shares the same Engine scheme, so its #+= page does the same.
                keyButton = s.keyboardKey(face, face, () -> s.imeLayoutRows.commitNineKeyLiteral(
                    ChineseSymbolFaces.face(input, s.sendsChinesePunctuation(), s.punctuationMarks())));
            } else if (koreanKeycaps) {
                // Jamo keycaps over the same QWERTY letters: type() sends the letter, and the Engine composes the syllable.
                keyButton = s.keyboardKey(face, face, () -> s.type(input.charAt(0)));
                keyButton.setContentDescription(
                    KoreanKeyboardLayout.accessibilityLabel(key, shifted));
                if (keyButton instanceof KeyboardPressButton press)
                    press.setKeyboardRole(KeyboardKeyRole.KEY);
                koreanKeyButtons.add(keyButton);
                koreanKeyInputs.add(input);
                // 和字母键同字号（KeyFaceTemplates.KOREAN）；按双辅音换键面只重画。
                s.imeKeyFaces.attach(keyButton, KeyFaceRole.KOREAN);
            } else if (s.keyboardLayer == KeyboardLayout.Layer.LETTERS) {
                ShuangpinHintButton hintButton = s.shuangpinLetterKey(face, face, input.charAt(0));
                s.imeKeyFaces.attach(hintButton, KeyFaceRole.LETTERS);
                keyButton = hintButton;
                s.shuangpinKeyButtons.add(hintButton);
                s.shuangpinKeyInputs.add(input);
                // 键面随中文标点切换，之后由 render() 里的 updateLetterCornerHints 就地更新。「显示字母键角标」关掉时不画；手势按 input 查 LetterHintTable，不读键面，长按和滑动不受影响（#10587）。
                hintButton.setCornerHint(standardLetters && touchPreference(AndroidLocalSettings.LETTER_CORNER_HINTS)
                    ? letterHintFace(input) : null);
                KeyboardTypographyPolicy.setKeyTextSize(hintButton, 22);
                bindLetterGestures(hintButton, standardLetters ? input : null);
            } else {
                keyButton = s.keyboardKey(face, face, () -> s.type(input.charAt(0)));
            }
            s.keyId(keyButton, KeyPressIds.forCharacter(input.charAt(0)));
            if (s.keyboardLayer == KeyboardLayout.Layer.LETTERS && !koreanKeycaps && !zhuyinKeycaps) {
                keyButton.setContentDescription(LetterKeyFacePolicy.accessibilityLabel(
                    input, chineseMode, localMode, shifted));
                // 字母键读作「字母 Q」而不是「按键 Q」，所以描述推导一直把它判成 action 面，
                // 26 键的字母因此是实心深绿的。角色说了算之后就不必靠描述去猜。
                if (keyButton instanceof KeyboardPressButton press)
                    press.setKeyboardRole(KeyboardKeyRole.KEY);
            }
            if (s.keyboardLayer == KeyboardLayout.Layer.SYMBOLS) {
                s.symbolKeyButtons.add(keyButton);
                s.symbolKeyInputs.add(input);
                // 注音（大千、注音九键）的 #+= 共享符号行，与其他键面的 #+= 层同一个字号（KeyFaceTemplates.LAYER_CHARACTERS）。
                s.imeKeyFaces.attach(keyButton, KeyFaceRole.LAYER_CHARACTERS);
            }
            return keyButton;
        };
        // 数字行（#6022）：设置打开时在 26 键和韩文键盘的字母上方加一行 1–0，键盘整体高出一行。
        // 只在三行字母的 26 键和韩文键盘上画（KeyboardLayout.drawsNumberRow），这时没有四行挤三行的 block。
        builtNumberRow = s.numberRowDrawn();
        if (builtNumberRow) addNumberRow(rows.size());
        for (int rowIndex = 0; rowIndex < rows.size(); rowIndex++) {
            java.util.List<String> keys = rows.get(rowIndex);
            LinearLayout row = LayoutPolicy.keyRow(s);
            if (block != null) {
                block.addView(row, LayoutPolicy.weightedWidthParams(1));
            } else {
                row.setTag(new KeyboardHeightRole(KeyboardGeometry.KEY_ROW_HEIGHT_DP,
                    rows.size(), rowIndex, true));
                s.keyRows.addView(row, LayoutPolicy.matchWidthWrapParams());
            }
            // 标准 26 键第二行左右各留半键宽，与首行单键等宽；分离式键盘沿用这两个占位切分键行。
            if (standardLetters && rowIndex == 1) {
                secondRowLeadingIndent = indent();
                row.addView(secondRowLeadingIndent, LayoutPolicy.weightedMatchParentParams(.5f));
            }
            java.util.List<View> rowKeys = new java.util.ArrayList<>(keys.size());
            for (String rowKey : keys) {
                Button keyButton = characterKey.apply(rowKey);
                rowKeys.add(keyButton);
                row.addView(keyButton, LayoutPolicy.weightedMatchParentParams(1));
            }
            // The Dachen rows carry their own ; key (ㄤ), and no double-pinyin final.
            if (s.keyboardLayer == KeyboardLayout.Layer.LETTERS && rowIndex == 1 && !zhuyinKeycaps) {
                s.microsoftFinalKey = s.keyId(s.shuangpinLetterKey(";", "微软双拼 ing", ';'), "Semicolon");
                s.shuangpinKeyButtons.add((ShuangpinHintButton) s.microsoftFinalKey);
                s.shuangpinKeyInputs.add(";");
                s.imeKeyFaces.attach((ShuangpinHintButton) s.microsoftFinalKey, KeyFaceRole.LETTERS);
                row.addView(s.microsoftFinalKey, LayoutPolicy.weightedMatchParentParams(1));
            }
            if (standardLetters && rowIndex == 1) {
                secondRowTrailingIndent = indent();
                row.addView(secondRowTrailingIndent, LayoutPolicy.weightedMatchParentParams(.5f));
                // 缩进不是死区：点在左边的算 A，右边的算 L（KeyboardKeyArea）。微软双拼的 `;` 占第十格时缩进收起，不用改归属。
                if (!rowKeys.isEmpty()) {
                    secondRowLeadingIndent.setOwner(rowKeys.get(0));
                    secondRowTrailingIndent.setOwner(rowKeys.get(rowKeys.size() - 1));
                }
                updateSecondRowIndent();
            }
            // 大小写和删除属于最后一行的两端，不属于底部功能行。Leaving them in a strip below the keys
            // is what pushed every other control out of reach of a thumb.
            if (rowIndex == rows.size() - 1) {
                int layout = s.displayedTouchLayout(s.view);
                boolean symbols = s.keyboardLayer == KeyboardLayout.Layer.SYMBOLS;
                // 大千注音的末行本来就有 10 个键、也没有大小写键，⌫ 只占一个键的份额（KeyboardActionRow.letterRowEdgeWeight），不再挤窄 ㄈ…ㄥ。
                float edge = symbols || layout == KeyboardLayout.ZHUYIN_LAYOUT
                    ? KeyboardActionRow.letterRowEdgeWeight(layout, symbols)
                    : KeyboardActionRow.DESIGN_LETTER_EDGE_WEIGHT;
                if (KeyboardActionRow.rowsCarryCase(layout, symbols))
                    addLetterRowEdgeKey(row, s.shiftButton, 0, edge);
                if (KeyboardActionRow.rowsCarryDelete(layout, symbols))
                    addLetterRowEdgeKey(row, s.deleteButton, row.getChildCount(), edge);
            }
            if (builtSplit && block == null) {
                // 字母层的第二、三行在右半边内侧重复左半边最内侧的那个字母（G、V，#6022），重复的键占掉空隙的一个键宽，三行的键宽不变；重复后两半不等宽时（微软双拼显示 ; 的第二行）不重复。
                float[] weights = splitWeights(row);
                boolean duplicate = s.keyboardLayer == KeyboardLayout.Layer.LETTERS
                    && SplitKeyboardPolicy.duplicatesInnerKey(rowIndex, rows.size(), weights);
                int cut = SplitKeyboardPolicy.cutIndex(weights);
                int inner = duplicate && cut > 0 ? rowKeys.indexOf(row.getChildAt(cut - 1)) : -1;
                splitRow(row, inner >= 0 ? 1f : 0f);
                if (inner >= 0) row.addView(characterKey.apply(keys.get(inner)), cut + 1,
                    LayoutPolicy.weightedMatchParentParams(1));
            }
        }
        if (s.keyboardLayer == KeyboardLayout.Layer.LETTERS) {
            builtLetterLayout = s.displayedTouchLayout(s.view);
            builtMicrosoftTenKeys = microsoftTenKeys();
            builtChineseKeyCase = keyCase;
        }
        s.imeStyler.applyKeyboardGeometry();
        s.imeTouchPoints.registerAfterLayout();
    }

    /**
     * 全拼、双拼和五笔 14 键的字母层：{@link FourteenKeyLayout} 的三行，和 26 键字母行同样三行等高、按同样的方式分摊键盘高度调整，底行仍是 26 键的功能行，所以键盘总高与 26 键相同。
     *
     * <p>点按经 {@link MSIMEInputService#gridKey} 送这一组的首字母，不走 {@link MSIMEInputService#type}（辅助码、微软双拼 `;`、英文直出都按单个确定的字母处理）。每一格的份额取自 {@link FourteenKeyLetterWidths#plan}（共享偏好 `touch_fourteen_key_letter_widths`，#11051）：等宽时第 2 行不缩进；宽窄时单字母键窄一些，第 2 行两端是归 A、L（14 键是 AS、L）的占位格（{@link KeyboardSpacer}），点在里面不丢。双拼的分号并入 L 键；第 3 行左端是分词键（组字时送 `'`，空闲时打开符号面板，照搬九键 1 键；五笔不分音节，组字中也是「符」，见 {@link FourteenKeyLayout#separatesSyllables}），右端是 ⌫，两端宽度沿用 26 键 ⇧ ⌫ 的份额。中文 14 键没有 Shift。字母键右上角画这一键的符号，滑动和长按按 26 键的规则输入符号或打开选项，组字中都是点按（{@link #bindGridLetterGestures}，#11063）。14/18 键的拼音选择都在读音行、读音右边（不叠在候选行上，组字时候选照常可点），都不画左侧符号栏（#11040）。
     */
    private void rebuildFourteenKeyRows() {
        s.imeLayoutRows.dismissNineKeyHoldOptions();
        boolean composing = separatesSyllables();
        boolean eighteen = s.displayedTouchLayout(s.view) == KeyboardLayout.EIGHTEEN_KEY_LAYOUT;
        java.util.List<java.util.List<FourteenKeyLayout.Key>> rows = eighteen
            ? EighteenKeyLayout.rows() : FourteenKeyLayout.rows();
        float letterWeight = eighteen ? 1f : FourteenKeyLayout.LETTER_WEIGHT;
        float edgeWeight = eighteen ? 1f : KeyboardActionRow.DESIGN_LETTER_EDGE_WEIGHT;
        // 顶部数字行与 26 键相同：整行铺满键区宽度，画在三行字母块上方，键盘整体高出一行。
        builtNumberRow = s.numberRowDrawn();
        if (builtNumberRow) addNumberRow(rows.size());
        LinearLayout container = LayoutPolicy.keyRow(s);
        s.imeStyler.adjustThreeRowBlockHeight(container);
        s.keyRows.addView(container, LayoutPolicy.matchWidthHeightPx(
            s.pixels(KeyboardGeometry.KEY_ROW_HEIGHT_DP * 3)));
        // 14/18 键都不在字母区左侧画符号栏；拼音选择挂到读音行，字母三行从同一左边界铺满（#11040）。
        s.imeLayoutRows.attachGridSpellingsToReadingRow();
        LinearLayout letterColumn = LayoutPolicy.column(s);
        container.addView(letterColumn, LayoutPolicy.weightedMatchParentParams(1f));
        // 每一格的份额取自字母键宽度的分法（#11051）：等宽逐格等于原来的份额；宽窄时第二排两端多出占位格，第三排两端是分词和 ⌫。
        FourteenKeyLetterWidths.Mode widths = s.fourteenKeyLetterWidths;
        java.util.List<java.util.List<FourteenKeyLetterWidths.Cell>> plan =
            FourteenKeyLetterWidths.plan(rows, letterWeight, edgeWeight, widths.geometry());
        builtLetterWidths = widths;
        for (int rowIndex = 0; rowIndex < plan.size(); rowIndex++) {
            LinearLayout row = LayoutPolicy.keyRow(s);
            row.setTag(new KeyboardHeightRole(KeyboardGeometry.KEY_ROW_HEIGHT_DP,
                plan.size(), rowIndex, true));
            letterColumn.addView(row, LayoutPolicy.matchWidthWrapParams());
            KeyboardSpacer leadingPad = null;
            Button previousKey = null;
            for (FourteenKeyLetterWidths.Cell cell : plan.get(rowIndex)) {
                LinearLayout.LayoutParams params = LayoutPolicy.weightedMatchParentParams(cell.weight());
                switch (cell.kind()) {
                    case EDGE -> {
                        if (previousKey == null) row.addView(fourteenSeparator(composing), params);
                        else addLetterRowEdgeKey(row, s.deleteButton, row.getChildCount(), cell.weight());
                    }
                    case PAD -> {
                        // 占位格不是死区：点在里面算同一排最外侧的键（KeyboardKeyArea）。
                        KeyboardSpacer pad = new KeyboardSpacer(s);
                        if (previousKey == null) leadingPad = pad;
                        else pad.setOwner(previousKey);
                        row.addView(pad, params);
                    }
                    case KEY -> {
                        Button keyButton = fourteenLetterKey(cell.key(), eighteen);
                        if (leadingPad != null && previousKey == null) leadingPad.setOwner(keyButton);
                        row.addView(keyButton, params);
                        previousKey = keyButton;
                    }
                }
            }
        }
        gridLettersEighteen = eighteen;
        updateGridLetterCornerHints();
    }

    /** 14/18 键第三排左端的分词键；能画角标：网格辅助码可用时右上角画「辅」，上滑放下分隔符（ImeGridHelpcodeEntry）。 */
    private Button fourteenSeparator(boolean composing) {
        Button separator = s.keyId(s.keyboardKey(new KeyHintButton(s),
            FourteenKeyLayout.separatorFace(composing),
            FourteenKeyLayout.separatorDescription(composing), this::fourteenKeySeparator),
            "SoftSymbol");
        KeyboardTypographyPolicy.setKeyTextSize(separator, 15);
        if (separator instanceof KeyboardPressButton press) press.setKeyboardRole(KeyboardKeyRole.ACCENT);
        ImeGridHelpcodeEntry.bind(s, separator);
        s.imeKeyFaces.attachFunction(separator, KeyFaceSpecs.FOURTEEN_SEPARATOR);
        fourteenSeparatorKey = separator;
        return separator;
    }

    /** 14/18 键的一个字母键：点按送这一组的首字母；能画角标：右上角是这一键的符号（{@link GridLetterHintTable}，#11063），由 {@link #updateGridLetterCornerHints} 跟着中文标点和「显示字母键角标」更新；滑动和长按见 {@link #bindGridLetterGestures}。 */
    private Button fourteenLetterKey(FourteenKeyLayout.Key key, boolean eighteen) {
        KeyHintButton keyButton = s.keyboardKey(new KeyHintButton(s), FourteenKeyLayout.face(key),
            FourteenKeyLayout.description(key), () -> s.gridKey(key.input()));
        s.keyId(keyButton, eighteen ? EighteenKeyLayout.keyId(key) : FourteenKeyLayout.keyId(key));
        String face = FourteenKeyLayout.face(key, fourteenShuangpin());
        keyButton.setText(face);
        // 双字母键面两个字母之间留一点字距（#11051）；字号按带字距的宽度收，窄屏上照样单行。
        keyButton.setLetterSpacing(FourteenKeyLayout.faceLetterSpacing(face));
        keyButton.setContentDescription(FourteenKeyLayout.accessibilityLabel(key, fourteenShuangpin()));
        if ("l".equals(key.letters())) fourteenLKey = keyButton;
        // 画出来的字号由键组定（KeyFaceTemplates.GRID_LETTERS）；TextView 的字号只在父视图按内容量键宽时用到，与字母组的设计字号相同。
        KeyboardTypographyPolicy.setKeyTextSize(keyButton, 22);
        s.imeKeyFaces.attach(keyButton, eighteen ? KeyFaceRole.EIGHTEEN_LETTERS : KeyFaceRole.FOURTEEN_LETTERS);
        keyButton.setKeyboardRole(KeyboardKeyRole.KEY);
        gridLetterButtons.add(keyButton);
        gridLetterKeys.add(key);
        bindGridLetterGestures(keyButton, key, eighteen);
        return keyButton;
    }

    /** 键行是否需要按新的 14/18 键字母键宽度重建：设置页或同步改了 `touch_fourteen_key_letter_widths` 之后。没建 14/18 键时不算。 */
    boolean letterWidthsStale() {
        return s.keyRows != null && builtLetterWidths != null && builtLetterWidths != s.fourteenKeyLetterWidths;
    }

    /** 14 键、18 键字母键右上角的符号跟中文标点和「显示字母键角标」走，render 时调用；手势按键查 {@link GridLetterHintTable}，不读键面，关掉角标不影响滑动和长按。键面相同时 setCornerHint 直接返回。 */
    void updateGridLetterCornerHints() {
        boolean shown = touchPreference(AndroidLocalSettings.LETTER_CORNER_HINTS);
        boolean chinese = s.sendsChinesePunctuation();
        for (int index = 0; index < gridLetterButtons.size(); index++) {
            gridLetterButtons.get(index).setCornerHint(shown ? GridLetterHintTable.face(gridLetterKeys.get(index),
                gridLettersEighteen, chinese, s.punctuationMarks()) : null);
        }
        s.imeKeyFaces.refresh();
    }

    /**
     * 14 键、18 键字母键的手势（#11063，判定见 {@link GridKeyGesturePolicy}），规则跟 26 键的 {@link #bindLetterGestures} 走：沿「滑动输入符号」的方向滑出角标符号，反方向滑动（18 键可单独关闭）或空闲长按打开这一键的字母和符号选项（{@link ImeLayoutRows#showGridLetterOptions}），可继续拖选；14/18 键全拼和双拼的两字母键横滑限定字母（{@link EighteenKeySwipePolicy#exactLetters}，#11040），五笔 14 键只点按。
     *
     * <p>「组字中」按 Engine 的 `editing_text` 判断（{@link MSIMEInputService#hasEngineComposition}），不看候选栏：上屏后联想也显示候选栏，但那时滑动和长按照常出符号和选项。组字中纵滑和长按都是一次普通点按，长按不再先结束组字。点按始终交给按钮（{@link MSIMEInputService#gridKey}）；组字中位移让按钮自己取消了点击时，这里补一次。长按经按钮的长按回调触发，读屏的长按动作也走这一条；主线程卡住、抬起先于长按回调送达时，松手按事件时间补判（{@link GridKeyGesturePolicy.Gesture#holdAtRelease}）。
     */
    private void bindGridLetterGestures(Button key, FourteenKeyLayout.Key gridKey, boolean eighteen) {
        final String hint = GridLetterHintTable.hint(gridKey, eighteen);
        final GridKeyGesturePolicy.Gesture[] gesture = {new GridKeyGesturePolicy.Gesture(null, hint != null)};
        final boolean[] touching = new boolean[1];
        final String[] face = {key.getText().toString()};
        key.setOnLongClickListener(ignored -> {
            // 组字中长按不打开选项：返回 false，按钮松手时照常点按这一组。
            if (s.hasEngineComposition()) return false;
            if (touching[0] && !gesture[0].hold()) return false;
            hideKeyPreview(key);
            s.imeLayoutRows.showGridLetterOptions(key, gridKey.letters(), hint, symbolFace(gridKey, eighteen));
            return true;
        });
        key.setOnTouchListener((view, event) -> {
            GridKeyGesturePolicy.Gesture current = gesture[0];
            if (event.getActionMasked() != MotionEvent.ACTION_DOWN && s.hasEngineComposition()) current.composing();
            switch (event.getActionMasked()) {
                case MotionEvent.ACTION_DOWN -> {
                    s.imeLayoutRows.dismissNineKeyHoldOptions();
                    face[0] = key.getText().toString();
                    // 全拼和双拼的两字母键横滑限定字母，五笔 14 键只点按。每次按下按当前方案重建。
                    String exactLetters = EighteenKeySwipePolicy.exactLetters(gridKey.letters(),
                        InputViewValuePolicy.scheme(s.view, -1));
                    org.json.JSONObject preferences = s.preferencesSnapshot == null ? null
                        : s.preferencesSnapshot.optJSONObject("preferences");
                    current = new GridKeyGesturePolicy.Gesture(exactLetters, hint != null,
                        GridKeyGesturePolicy.oppositeOptions(eighteen, preferences == null ? null
                            : preferences.opt(GridKeyGesturePolicy.EIGHTEEN_SWIPE_OPTIONS)));
                    gesture[0] = current;
                    String direction = touchPreference(AndroidLocalSettings.SWIPE_DOWN_SYMBOLS)
                        ? s.localSettings.choice(AndroidLocalSettings.SWIPE_SYMBOLS_DIRECTION) : null;
                    current.start(event.getPointerId(0), DimensionPolicy.fromPixels(s, event.getX()),
                        DimensionPolicy.fromPixels(s, event.getY()), direction,
                        s.localSettings.integer(AndroidLocalSettings.SWIPE_SYMBOLS_DISTANCE), s.hasEngineComposition());
                    touching[0] = true;
                    // 每个 14/18 键字母键按下都按「按键弹出」画气泡，与 26 键、九键相同；滑出符号时气泡换成符号、滑回取消时画淡（showSwipePreview，关掉「按键弹出」时也画），横滑选中字母时换成字母（gridGesturePreview）。
                    updateKeyPreview(key, event);
                    return false;
                }
                case MotionEvent.ACTION_MOVE -> {
                    if (current.mode() == GridKeyGesturePolicy.Mode.OPTIONS) {
                        s.imeLayoutRows.moveLetterOptions(key, event);
                        return true;
                    }
                    GridKeyGesturePolicy.Mode before = current.mode();
                    if (current.move(event.getPointerId(0), event.getPointerCount(),
                            DimensionPolicy.fromPixels(s, event.getX()), DimensionPolicy.fromPixels(s, event.getY()),
                            allowGridSlash(hint)))
                        gridGestureChanged(key, gridKey, eighteen, current, before, face[0], event);
                    return current.consumed();
                }
                case MotionEvent.ACTION_UP -> {
                    touching[0] = false;
                    hideKeyPreview(key);
                    // 只按移动判定，抬起那一点不算（与 26 键相同）：抬指时触点常会一跳，单凭它不能触发符号或改选字母。
                    key.setText(face[0]);
                    switch (current.mode()) {
                        case PENDING -> {
                            // 按满长按时限、长按回调还排在后面（主线程卡住时抬起先送达）：照长按打开选项，弹窗留着等点选；取消按钮触摸，排着的长按回调和点击都不再触发。手指已离开键帽时按钮自己也撤了长按，不补。
                            if (TouchPointPolicy.releasedOnKey(event.getX(), event.getY(), key.getWidth(),
                                    key.getHeight(), ViewConfiguration.get(s).getScaledTouchSlop())
                                    && current.holdAtRelease(event.getEventTime() - event.getDownTime(),
                                        ViewConfiguration.getLongPressTimeout())) {
                                cancelKeyTouch(key, event);
                                s.imeLayoutRows.showGridLetterOptions(key, gridKey.letters(), hint,
                                    symbolFace(gridKey, eighteen));
                                s.imeKeyFeedback.playFeedback(key);
                                s.countKey(key);
                                return true;
                            }
                            if (!current.forcesTap()) return false;
                            // 组字中的按压、关闭符号滑动后或没滑到「滑动距离」的纵滑都等价于一次点按，即使位移让按钮取消点击。先取消按钮触摸，避免再补一次点击或长按。
                            cancelKeyTouch(key, event);
                            key.performClick();
                            return true;
                        }
                        case SYMBOL -> {
                            cancelKeyTouch(key, event);
                            if ("/".equals(hint) && s.hasEngineComposition()) {
                                if (allowGridSlash(hint) && s.character('/', false)) {
                                    s.imeKeyFeedback.playFeedback(key);
                                    s.countKey(key);
                                } else {
                                    key.performClick();
                                }
                                return true;
                            }
                            s.imeKeyFeedback.playFeedback(key);
                            s.countKey(key);
                            s.imeLayoutRows.commitGridLetterHint(hint);
                        }
                        // 滑出符号后又滑回取消：什么都不输入。
                        case DISARMED -> cancelKeyTouch(key, event);
                        case LETTER -> {
                            key.setPressed(false);
                            char selected = current.selected();
                            if (selected != 0) {
                                s.imeKeyFeedback.playFeedback(key);
                                s.countKey(key);
                                s.gridKey(selected);
                            }
                        }
                        case OPTIONS -> {
                            cancelKeyTouch(key, event);
                            if (s.imeLayoutRows.finishLetterOptions(key, event)) return true;
                            // 没拖进选项：弹窗留着等点选，这一下算这个键的一次按压。
                            s.imeKeyFeedback.playFeedback(key);
                            s.countKey(key);
                        }
                        case CANCELLED -> key.setPressed(false);
                    }
                    return true;
                }
                case MotionEvent.ACTION_POINTER_DOWN, MotionEvent.ACTION_POINTER_UP,
                        MotionEvent.ACTION_CANCEL, MotionEvent.ACTION_OUTSIDE -> {
                    touching[0] = false;
                    current.cancel();
                    cancelKeyTouch(key, event);
                    key.setText(face[0]);
                    hideKeyPreview(key);
                    s.imeLayoutRows.cancelLetterOptions(key);
                    return true;
                }
                default -> { return current.consumed(); }
            }
        });
    }

    private boolean allowGridSlash(String hint) {
        return "/".equals(hint) && s.hasEngineComposition()
            && InputViewValuePolicy.textOr(s.view, "spelling_symbols", "").indexOf('/') >= 0;
    }

    /** 一次移动改变了手势：接管时取消按钮自己的点按和长按，并让键面和气泡跟上。 */
    private void gridGestureChanged(Button key, FourteenKeyLayout.Key gridKey, boolean eighteen,
            GridKeyGesturePolicy.Gesture gesture, GridKeyGesturePolicy.Mode before, String face, MotionEvent event) {
        if (before == GridKeyGesturePolicy.Mode.PENDING && gesture.consumed()) cancelKeyTouch(key, event);
        switch (gesture.mode()) {
            case SYMBOL -> showSwipePreview(key, symbolFace(gridKey, eighteen), false);
            case DISARMED -> showSwipePreview(key, symbolFace(gridKey, eighteen), true);
            case LETTER -> {
                char selected = gesture.selected();
                String label = selected == 0 ? face : String.valueOf(selected);
                key.setText(label);
                gridGesturePreview(key, label);
            }
            case OPTIONS -> {
                hideKeyPreview(key);
                s.imeLayoutRows.showGridLetterOptions(key, gridKey.letters(),
                    GridLetterHintTable.hint(gridKey, eighteen), symbolFace(gridKey, eighteen));
            }
            case CANCELLED -> {
                key.setText(face);
                hideKeyPreview(key);
            }
            default -> { }
        }
    }

    /** 横滑选中字母后气泡显示这个字母：已有气泡就换字，没有时按「按键弹出」画一个，关掉「按键弹出」时不画。滑出的符号见 {@link #showSwipePreview}。 */
    private void gridGesturePreview(Button key, String label) {
        if (keyPreviewOwner == key && keyPreview != null) keyPreview.setLabel(label);
        else if (touchPreference(AndroidLocalSettings.KEY_POPUP)) showKeyPreview(key, label);
    }

    /** 角标符号此刻的键面：中文标点状态在手势触发时读，切换中文标点不必为此重建键行。 */
    private String symbolFace(FourteenKeyLayout.Key gridKey, boolean eighteen) {
        return GridLetterHintTable.face(gridKey, eighteen, s.sendsChinesePunctuation(), s.punctuationMarks());
    }

    private void cancelKeyTouch(Button key, MotionEvent event) {
        MotionEvent cancel = MotionEvent.obtain(event);
        cancel.setAction(MotionEvent.ACTION_CANCEL);
        key.onTouchEvent(cancel);
        cancel.recycle();
        key.setPressed(false);
    }

    /** 分词键：拼音组字时送 `'`，在已打的组码末尾定一个音节分界；空闲时和五笔组字中打开符号面板（面板先按高亮行结束组字）。 */
    private void fourteenKeySeparator() {
        if (ImeGridHelpcodeEntry.tryTap(s)) return;
        if (separatesSyllables()) s.character('\'', false);
        else s.imePanels.showSymbolPanel();
    }

    /** 左端键此刻是「分词」：正在组字，并且不是五笔（五笔没有音节切分，引擎也不收 `'`）。 */
    private boolean separatesSyllables() {
        return FourteenKeyLayout.separatesSyllables(s.hasEngineComposition(), InputViewValuePolicy.scheme(s.view, -1));
    }

    private boolean fourteenShuangpin() {
        return InputViewValuePolicy.scheme(s.view, -1) == InputSchemeTraits.SHUANGPIN;
    }

    /** 14 键的分词键和分号入口跟着组字状态及方案更新，render 时调用。 */
    void updateFourteenKeySeparator() {
        if (fourteenLKey != null) {
            FourteenKeyLayout.Key key = new FourteenKeyLayout.Key("l");
            String face = FourteenKeyLayout.face(key, fourteenShuangpin());
            if (!face.contentEquals(fourteenLKey.getText())) {
                fourteenLKey.setText(face);
                fourteenLKey.setLetterSpacing(FourteenKeyLayout.faceLetterSpacing(face));
                fourteenLKey.setContentDescription(FourteenKeyLayout.accessibilityLabel(key, fourteenShuangpin()));
            }
        }
        if (fourteenSeparatorKey == null) return;
        s.imeKeyFaces.show(fourteenSeparatorKey, KeyFaceSpecs.FOURTEEN_SEPARATOR);
        String description = "按键 " + GridHelpcodePolicy.separatorDescription(
            FourteenKeyLayout.separatorDescription(separatesSyllables()),
            ImeGridHelpcodeEntry.available(s), gridLettersEighteen);
        if (!description.equals(String.valueOf(fourteenSeparatorKey.getContentDescription())))
            fourteenSeparatorKey.setContentDescription(description);
    }

    /**
     * 数字行（#6022）：共享偏好 `touch_number_row` 打开时画在 26 键、14 键和 18 键字母上方的 1–0（{@link KeyboardLayout#NUMBER_ROW}）。按第一行字母分摊键盘高度调整，键高再按字母行的比例缩小（{@link KeyboardHeightRole#numberRow}），键盘整体高出这一行。数字键和字母一样经 {@link MSIMEInputService#type} 交给 Engine：没有组字时 Engine 不收、由宿主上屏这个数字；组字中当前页有对应候选的 1–9 由 runtime 选词，Engine 不收的 `0` 和没有候选时的 1–9 先按首选结束组合再上屏（{@link DeclinedKeyPolicy}）。分离式键盘时同样从中间分开。
     *
     * @param letterRows 字母行数，数字行按其中第一行的份额分摊高度调整
     */
    private void addNumberRow(int letterRows) {
        LinearLayout row = LayoutPolicy.keyRow(s);
        row.setTag(KeyboardHeightRole.numberRow(letterRows));
        s.keyRows.addView(row, LayoutPolicy.matchWidthWrapParams());
        for (String digit : KeyboardLayout.NUMBER_ROW) {
            char input = digit.charAt(0);
            Button key = s.keyboardKey(digit, digit, () -> s.type(input));
            KeyboardTypographyPolicy.setKeyTextSize(key, 20);
            if (key instanceof KeyboardPressButton press) press.setKeyboardRole(KeyboardKeyRole.KEY);
            s.keyId(key, KeyPressIds.forCharacter(input));
            s.imeKeyFaces.attach(key, KeyFaceRole.NUMBER_ROW);
            row.addView(key, LayoutPolicy.weightedMatchParentParams(1));
        }
        if (builtSplit) splitRow(row);
    }

    /** 第五排与字母数字行使用同一高度角色，切层时保留行高及高度调整。 */
    private void addSymbolExtraRow() {
        builtLayerPunctuation = s.sendsChinesePunctuation();
        LinearLayout row = LayoutPolicy.keyRow(s);
        row.setTag(KeyboardHeightRole.numberRow(3));
        s.keyRows.addView(row, LayoutPolicy.matchWidthWrapParams());
        // 数字九宫格那一页的括号随九宫格的标点写法：日文没有中文标点开关，也写全角括号。
        boolean numberPad = numberPadDrawn();
        for (String face : KeyboardLayout.symbolExtraRow(moreSymbols, numberPad,
                NumberPadPunctuation.fullWidthBrackets(s.numberPadPunctuation()))) {
            KeyboardLayout.LayerKey spec = new KeyboardLayout.LayerKey(face, face,
                KeyboardLayout.LayerKeyKind.CHARACTER, 1f);
            row.addView(designLayerKey(spec, false, numberPad), LayoutPolicy.weightedMatchParentParams(1));
        }
        if (builtSplit) splitRow(row);
    }

    /** Re-parent a long-lived control into one end of the last letter row. */
    void addLetterRowEdgeKey(LinearLayout row, Button key, int index, float weight) {
        if (key == null) return;
        if (key.getParent() instanceof android.view.ViewGroup parent) parent.removeView(key);
        // ⇧ and ⌫ are function keys: the design tints them like 123 and 中.
        if (key instanceof KeyboardPressButton press)
            press.setKeyboardRole(KeyboardKeyRole.ACCENT);
        s.imeStyler.styleButton(key, KeyboardKeyRole.ACCENT, s.skin);
        ViewPolicy.show(key);
        row.addView(key, index, LayoutPolicy.weightedMatchParentParams(weight));
        if (key == s.shiftButton) s.imeKeyFaces.attachFunction(key, KeyFaceSpecs.SHIFT);
        else s.imeKeyFaces.attachFunction(key);
    }

    /**
     * 新设计的 123 层（moreSymbols 为假）或 #+= 层：四行键自带底行（返回 | 表情或符号 | 空格 | ↵），功能行这时整行不显示。字符键原样上屏，⌫ / 空格 / 回车用常驻的那几个键。标点用全角中文还是半角英文跟「中文标点」走（{@link MSIMEInputService#sendsChinesePunctuation}），不是跟中英文模式：0.2.0 起这里只看中英文模式，关掉中文标点后这一层照样上屏「，」「。」。
     */
    private void rebuildDesignLayer() {
        boolean chinese = !s.dedicatedEnglish;
        boolean chinesePunctuation = s.sendsChinesePunctuation();
        builtLayerPunctuation = chinesePunctuation;
        builtLayerToolbarEmoji = !s.toolbarHidden && s.toolbarEmoji;
        builtLayerLongSpace = s.longSpaceLayoutActive(drawnTouchLayout);
        builtLayerSymbolFirst = layerSymbolFirst();
        java.util.List<java.util.List<KeyboardLayout.LayerKey>> rows = moreSymbols
            ? KeyboardLayout.moreSymbolLayer(chinese, chinesePunctuation, builtLayerLongSpace, builtLayerSymbolFirst)
            : KeyboardLayout.numberLayer(chinese, chinesePunctuation, s.punctuationMarks().cornerQuotes(),
                builtLayerToolbarEmoji, builtLayerLongSpace, builtLayerSymbolFirst);
        for (int rowIndex = 0; rowIndex < rows.size(); rowIndex++) {
            LinearLayout row = LayoutPolicy.keyRow(s);
            // 最后一行是这一层自带的底行，和功能行一样挂底行角色：和一行键同高，分到四行均分后底行的那一份调整；前三行和字母键一样分摊其余部分，整层与字母层同高。底行原先挂的是 rowCount 为 1 的普通角色，整份调整量在三行之外又加了一遍：调高时这一层比字母层高出一截，调到 75% 时底行被压成 0 高。
            boolean bottomRow = rowIndex == rows.size() - 1;
            row.setTag(bottomRow ? KeyboardHeightRole.bottomRow()
                : new KeyboardHeightRole(KeyboardGeometry.KEY_ROW_HEIGHT_DP,
                    rows.size() - 1, rowIndex, true));
            s.keyRows.addView(row, bottomRow
                ? LayoutPolicy.matchWidthHeightPx(s.pixels(KeyboardGeometry.KEY_ROW_HEIGHT_DP))
                : LayoutPolicy.matchWidthWrapParams());
            for (KeyboardLayout.LayerKey layerKey : rows.get(rowIndex)) {
                Button key = designLayerKey(layerKey, rowIndex == 0);
                if (key == null) continue;
                if (key.getParent() instanceof android.view.ViewGroup parent) parent.removeView(key);
                ViewPolicy.show(key);
                row.addView(key, LayoutPolicy.weightedMatchParentParams(layerKey.weight()));
            }
            if (builtSplit) {
                if (rowIndex == rows.size() - 1) splitSpaceRow(row);
                else splitRow(row);
            }
        }
    }

    private Button designLayerKey(KeyboardLayout.LayerKey layerKey, boolean firstRow) {
        return designLayerKey(layerKey, firstRow, false);
    }

    /** 同上；{@code numberPad} 为真（数字九宫格那一页的第五排补充行）时字符键走数字九宫格的上屏路径（{@link ImeLayoutRows#commitNumberPadText}），否则按字面上屏。 */
    private Button designLayerKey(KeyboardLayout.LayerKey layerKey, boolean firstRow, boolean numberPad) {
        String text = layerKey.text();
        Button key;
        switch (layerKey.kind()) {
            case CHARACTER -> {
                key = s.keyboardKey(text, text, numberPad ? () -> s.imeLayoutRows.commitNumberPadText(text)
                    : () -> s.imeLayoutRows.commitNineKeyLiteral(text));
                if (key instanceof KeyboardPressButton press) press.setKeyboardRole(KeyboardKeyRole.KEY);
                // 第一排 20 sp、其余 18 sp 的字号由键组定（KeyFaceTemplates.LAYER_TOP_ROW、LAYER_CHARACTERS）。
                s.imeKeyFaces.attach(key, firstRow ? KeyFaceRole.LAYER_TOP : KeyFaceRole.LAYER_CHARACTERS);
                if (text.length() == 1) s.keyId(key, KeyPressIds.forCharacter(text.charAt(0)));
                bindSuperscriptShortcut(key, text);
                return key;
            }
            case LAYER_TOGGLE -> {
                key = s.keyboardKey(text, layerKey.description(), () -> {
                    moreSymbols = !moreSymbols;
                    rebuildKeyRows();
                    s.render();
                });
                s.keyId(key, "SoftLayer");
            }
            case LETTERS -> {
                key = s.keyboardKey(text, layerKey.description(), this::returnToLetters);
                s.keyId(key, "SoftLayer");
            }
            case EMOJI -> {
                KeyboardIconKey icon = new KeyboardIconKey(s, KeyboardIconKey.Kind.EMOJI);
                icon.setText(text);
                s.bindCountedAction(icon, () -> {
                    s.imePanels.showEmojiPicker();
                    // 底行入口也刷新工具栏的返回动作；隐藏工具栏时，面板需要临时显示它。
                    s.render();
                });
                key = icon;
            }
            case PUNCTUATION_TOGGLE -> {
                key = s.keyboardKey(text, layerKey.description(), s::toggleChinesePunctuation);
                s.keyId(key, "SoftPunctuation");
            }
            case SYMBOL_PANEL -> {
                key = s.keyboardKey(text, layerKey.description(), () -> {
                    s.imePanels.showSymbolPanel();
                    s.render();
                });
                s.keyId(key, "SoftSymbol");
            }
            case COMMA -> {
                key = s.keyboardKey(text, layerKey.description(), () -> s.type(','));
                s.keyId(key, "Comma");
                s.imeBottomRow.bindCommaSwipe(key);
            }
            case DELETE -> {
                key = s.deleteButton;
                if (key instanceof KeyboardPressButton press) press.setKeyboardRole(KeyboardKeyRole.ACCENT);
                if (key != null) s.imeStyler.styleButton(key, KeyboardKeyRole.ACCENT, s.skin);
                // 与字母层的 ⌫ 同一个常驻键：建键行时已拿出上一副键盘的组，这里放回功能键组，否则它照旧式自己画。
                s.imeKeyFaces.attachFunction(key);
                return key;
            }
            case SPACE -> {
                key = s.spaceButton;
                if (key instanceof KeyboardPressButton press) press.setKeyboardRole(KeyboardKeyRole.KEY);
                if (key != null) s.imeStyler.styleButton(key, KeyboardKeyRole.KEY, s.skin);
                // 与功能行同一个空格键、同一个组（字号和麦克风尺寸由组定）。
                if (key != null) s.imeKeyFaces.attachBottomRow(key, KeyboardActionRow.DesignSlot.SPACE);
                return key;
            }
            case RETURN -> {
                key = s.enterButton;
                if (key instanceof KeyboardPressButton press) press.setKeyboardRole(KeyboardKeyRole.RETURN);
                if (key != null) s.imeStyler.styleButton(key, KeyboardKeyRole.RETURN, s.skin);
                if (key != null) s.imeKeyFaces.attachBottomRow(key, KeyboardActionRow.DesignSlot.RETURN);
                return key;
            }
            default -> { return null; }
        }
        // 功能键（层切换、返回字母、表情、符号）：功能键底色，字号由功能键组定（同 ⌫，设计 15 sp、键窄时缩小），描述按 §2.8。
        key.setContentDescription(layerKey.description());
        if (key instanceof KeyboardPressButton press) press.setKeyboardRole(KeyboardKeyRole.ACCENT);
        s.imeStyler.styleButton(key, KeyboardKeyRole.ACCENT, s.skin);
        s.imeKeyFaces.attachFunction(key);
        return key;
    }

    /** 拼音九键字母层的叹号（右列的 ！，右侧大回车时是接到符号栏末尾的 ！）：与 123 / #+= 层相同，固定上滑 14 dp 输入 0。原先滑出 0 的方向和距离跟「九键滑动输入数字」走（#10441）；九键改成三向 flick 后那一项不再有设置入口，旧的下滑选择和本机距离不能留在 ！ 上关不掉。 */
    void bindNineKeySuperscriptShortcut(Button key, String text) {
        bindSuperscriptShortcut(key, text);
    }

    /** 123 / #+= 层的叹号：上滑 14 dp 输入 0，长按选择上标或下标 0；轻点仍输入叹号。滑出后可滑回 7 dp 以内取消、松手什么都不输入（#11822，{@link SymbolSwipe}），气泡跟着显示 0 或把它画淡。 */
    void bindSuperscriptShortcut(Button key, String text) {
        if (!SuperscriptShortcutPolicy.applies(text)) return;
        final String direction = SwipeHintPolicy.UP;
        key.setContentDescription(SuperscriptShortcutPolicy.description(text, direction));
        key.setOnLongClickListener(ignored -> {
            s.imeLayoutRows.showSuperscriptOptions(key);
            return true;
        });
        final SymbolSwipe swipe = new SymbolSwipe();
        key.setOnTouchListener((view, event) -> {
            switch (event.getActionMasked()) {
                case android.view.MotionEvent.ACTION_DOWN -> {
                    // 与原来相同：只看纵向位移，不要求纵向为主。
                    swipe.start(DimensionPolicy.fromPixels(s, event.getX()), DimensionPolicy.fromPixels(s, event.getY()),
                        direction, SwipeHintPolicy.THRESHOLD_DP, false);
                    return false;
                }
                case android.view.MotionEvent.ACTION_MOVE -> {
                    boolean engaged = swipe.engaged();
                    if (swipe.move(DimensionPolicy.fromPixels(s, event.getX()), DimensionPolicy.fromPixels(s, event.getY()))) {
                        if (!engaged) {
                            key.cancelLongPress();
                            android.view.MotionEvent cancel = android.view.MotionEvent.obtain(event);
                            cancel.setAction(android.view.MotionEvent.ACTION_CANCEL);
                            key.onTouchEvent(cancel);
                            cancel.recycle();
                        }
                        showSwipePreview(key, SuperscriptShortcutPolicy.ZERO, !swipe.commits());
                    }
                    return swipe.engaged();
                }
                case android.view.MotionEvent.ACTION_UP -> {
                    if (!swipe.engaged()) return false;
                    boolean commits = swipe.commits();
                    swipe.reset();
                    hideSwipePreview(key);
                    key.setPressed(false);
                    if (!commits) return true;
                    s.imeKeyFeedback.playFeedback(key);
                    s.countKey(key);
                    s.imeLayoutRows.commitNineKeyLiteral(SuperscriptShortcutPolicy.ZERO);
                    return true;
                }
                case android.view.MotionEvent.ACTION_CANCEL -> {
                    swipe.reset();
                    hideSwipePreview(key);
                    key.setPressed(false);
                    return false;
                }
                default -> { return swipe.engaged(); }
            }
        });
    }
}
