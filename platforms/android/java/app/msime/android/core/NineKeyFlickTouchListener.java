package app.msime.android;

import android.view.MotionEvent;
import android.view.View;
import app.msime.android.core.InputViewValuePolicy;
import org.json.JSONObject;

/** 九键滑动在首次超过阈值时确定动作；未开启精确拼音时，组字中超过阈值按点按这一键处理（#11915）；长按弹窗保留原有拖选。 */
final class NineKeyFlickTouchListener implements View.OnTouchListener {
    private final MSIMEInputService service;
    private final ImeLayoutRows rows;
    private final NineKeyDigitButton button;
    private final String letters;
    private final String digit;
    private float downX;
    private float downY;
    private boolean consumed;
    private boolean tap;
    private boolean digitFlick;
    private boolean pinyin;
    private String flickText = "";

    NineKeyFlickTouchListener(MSIMEInputService service, ImeLayoutRows rows,
            NineKeyDigitButton button, NineKeyLayout.Key key) {
        this.service = service;
        this.rows = rows;
        this.button = button;
        digit = NineKeyLayout.digitInput(key);
        letters = key.digit() == 1 ? "" : key.label().toLowerCase(java.util.Locale.ROOT);
    }

    @Override public boolean onTouch(View view, MotionEvent event) {
        service.imeLetterRows.updateKeyPreview(button, event);
        switch (event.getActionMasked()) {
            case MotionEvent.ACTION_DOWN -> {
                if (rows.tracksLetterOptions(button)) rows.dismissNineKeyHoldOptions();
                downX = DimensionPolicy.fromPixels(service, event.getX());
                downY = DimensionPolicy.fromPixels(service, event.getY());
                consumed = false;
                tap = false;
                digitFlick = false;
                flickText = "";
                return false;
            }
            case MotionEvent.ACTION_MOVE -> {
                if (rows.tracksLetterOptions(button)) {
                    rows.moveLetterOptions(button, event);
                    return true;
                }
                if (consumed) return true;
                if (service.nineKeyHoldPopup != null) return false;
                float x = DimensionPolicy.fromPixels(service, event.getX());
                float y = DimensionPolicy.fromPixels(service, event.getY());
                float dx = x - downX;
                float dy = y - downY;
                if (Math.max(Math.abs(dx), Math.abs(dy)) <= service.nineKeyFlickThreshold) return false;
                consumed = true;
                JSONObject preferences = chineseNineKeyPreferences();
                pinyin = preferences != null
                    && preferences.optBoolean(NineKeyFlickPolicy.PINYIN_PREFERENCE);
                digitFlick = dy < 0 && -dy >= Math.abs(dx)
                    && preferences != null && preferences.optBoolean(NineKeyFlickPolicy.UP_DIGIT_PREFERENCE);
                NineKeyFlickPolicy.Layout layout = preferences == null
                    ? NineKeyFlickPolicy.Layout.STANDARD
                    : NineKeyFlickPolicy.Layout.from(preferences.optString(NineKeyFlickPolicy.LAYOUT_PREFERENCE));
                // 记录第一次越过阈值时的方向与路由，松手时使用同一次判定。
                tap = !digitFlick && NineKeyFlickPolicy.asTap(!pinyin && service.hasEngineComposition(),
                    service.localSettings.bool(AndroidLocalSettings.NINE_KEY_FLICK_LETTERS), letters);
                if (digitFlick) {
                    flickText = digit;
                } else if (!tap) {
                    flickText = NineKeyFlickPolicy.character(letters,
                        NineKeyFlickPolicy.letter(downX, downY, x, y, letters, service.nineKeyFlickThreshold, layout));
                }
                cancelButton(event);
                button.setPressed(tap || !flickText.isEmpty());
                if (!flickText.isEmpty()) service.imeLetterRows.updateKeyPreviewLabel(button, flickText);
                return true;
            }
            case MotionEvent.ACTION_UP -> {
                if (rows.tracksLetterOptions(button) && rows.finishLetterOptions(button, event)) {
                    cancelButton(event);
                    return true;
                }
                if (!consumed) return false;
                consumed = false;
                button.setPressed(false);
                if (tap) {
                    tap = false;
                    button.performClick();
                    return true;
                }
                if (!flickText.isEmpty()) {
                    service.imeKeyFeedback.playFeedback(button);
                    service.countKey(button);
                    if (digitFlick) {
                        rows.commitNineKeyLiteral(flickText);
                    } else if (pinyin) {
                        service.gridKey(Character.toUpperCase(flickText.charAt(0)));
                    } else {
                        rows.commitNineKeyHoldOption(flickText);
                    }
                    flickText = "";
                }
                return true;
            }
            case MotionEvent.ACTION_CANCEL -> {
                rows.cancelLetterOptions(button);
                consumed = false;
                tap = false;
                digitFlick = false;
                flickText = "";
                button.setPressed(false);
                return false;
            }
            default -> { return consumed; }
        }
    }

    private JSONObject chineseNineKeyPreferences() {
        if (service.preferencesSnapshot == null
                || !InputSchemeTraits.active(InputViewValuePolicy.scheme(service.view, -1),
                    InputSchemeTraits.QUANPIN, service.dedicatedEnglish)
                || !InputViewValuePolicy.booleanValue(service.view, "nine_key", false)
                || !"none".equals(InputViewValuePolicy.textOr(service.view, "local_mode", "none"))) {
            return null;
        }
        return service.preferencesSnapshot.optJSONObject("preferences");
    }

    private void cancelButton(MotionEvent event) {
        MotionEvent cancel = MotionEvent.obtain(event);
        cancel.setAction(MotionEvent.ACTION_CANCEL);
        try { button.onTouchEvent(cancel); } finally { cancel.recycle(); }
    }
}
