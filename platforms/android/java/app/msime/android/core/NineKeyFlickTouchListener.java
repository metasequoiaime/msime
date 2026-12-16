package app.msime.android;

import android.view.MotionEvent;
import android.view.View;
import app.msime.android.core.InputViewValuePolicy;
import org.json.JSONObject;

/** 九键 flick 先接管超过阈值的触摸，再按方向决定字母；未开启精确拼音时，组字中超过阈值按点按这一键处理（#11915）；长按弹窗保留原有拖选。 */
final class NineKeyFlickTouchListener implements View.OnTouchListener {
    private final MSIMEInputService service;
    private final ImeLayoutRows rows;
    private final NineKeyDigitButton button;
    private final String letters;
    private float downX;
    private float downY;
    private boolean consumed;
    private boolean tap;
    private boolean pinyin;
    private NineKeyFlickPolicy.Letter letter = NineKeyFlickPolicy.Letter.NONE;

    NineKeyFlickTouchListener(MSIMEInputService service, ImeLayoutRows rows,
            NineKeyDigitButton button, NineKeyLayout.Key key) {
        this.service = service;
        this.rows = rows;
        this.button = button;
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
                letter = NineKeyFlickPolicy.Letter.NONE;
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
                if (Math.max(Math.abs(x - downX), Math.abs(y - downY)) <= service.nineKeyFlickThreshold)
                    return false;
                consumed = true;
                JSONObject preferences = chineseNineKeyPreferences();
                pinyin = preferences != null
                    && preferences.optBoolean(NineKeyFlickPolicy.PINYIN_PREFERENCE);
                NineKeyFlickPolicy.Layout layout = preferences == null
                    ? NineKeyFlickPolicy.Layout.STANDARD
                    : NineKeyFlickPolicy.Layout.from(preferences.optString(NineKeyFlickPolicy.LAYOUT_PREFERENCE));
                // 记录第一次越过阈值时的方向与路由，松手时使用同一次判定。
                tap = NineKeyFlickPolicy.asTap(!pinyin && service.hasEngineComposition(),
                    service.localSettings.bool(AndroidLocalSettings.NINE_KEY_FLICK_LETTERS), letters);
                letter = tap ? NineKeyFlickPolicy.Letter.NONE
                    : NineKeyFlickPolicy.letter(downX, downY, x, y, letters, service.nineKeyFlickThreshold, layout);
                cancelButton(event);
                button.setPressed(tap || letter != NineKeyFlickPolicy.Letter.NONE);
                String character = NineKeyFlickPolicy.character(letters, letter);
                if (!character.isEmpty()) service.imeLetterRows.updateKeyPreviewLabel(button, character);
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
                String character = NineKeyFlickPolicy.character(letters, letter);
                letter = NineKeyFlickPolicy.Letter.NONE;
                if (!character.isEmpty()) {
                    service.imeKeyFeedback.playFeedback(button);
                    service.countKey(button);
                    if (pinyin) {
                        service.gridKey(Character.toUpperCase(character.charAt(0)));
                    } else {
                        rows.commitNineKeyHoldOption(character);
                    }
                }
                return true;
            }
            case MotionEvent.ACTION_CANCEL -> {
                rows.cancelLetterOptions(button);
                consumed = false;
                tap = false;
                letter = NineKeyFlickPolicy.Letter.NONE;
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
