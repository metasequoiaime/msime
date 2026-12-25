package app.msime.android;

import android.text.Spanned;
import android.view.inputmethod.ExtractedText;
import android.view.inputmethod.ExtractedTextRequest;
import android.view.inputmethod.InputConnection;

/** 将临时识别文字限定在语音会话起点及输入法自己写下的区间。 */
final class ImeVoicePreview {
    enum Delivery { NONE, COMMITTED, POSITION_CHANGED, REJECTED }

    private static final int CONTEXT = 64;
    private static final int MAX_DRAFT = 4096;
    private final MSIMEInputService service;
    private InputConnection target;
    private Region region;
    private boolean invalidated;

    ImeVoicePreview(MSIMEInputService service) {
        this.service = service;
    }

    void begin() {
        discard();
        if (!EditorPolicy.password(service.editorInputType)) target = service.connection;
    }

    void update(String partial) {
        if (target == null || target != service.connection || !service.voiceInsertionReady()
                || partial.length() > MAX_DRAFT || (region != null && region.draft.equals(partial))) return;
        ExtractedText current = read();
        Region previous = region;
        if (previous == null) {
            previous = service.voiceTargetMatches() ? Region.atCaret(current) : null;
            if (previous == null) {
                target = null;
                return;
            }
        }
        if (!previous.atEnd(current) || !write(current, previous, partial)) {
            if (region == null) target = null;
            else editorMoved();
            return;
        }
        region = previous.withDraft(partial);
        ExtractedText applied = read();
        if (!region.atEnd(applied)) {
            // 过滤器可能只写入了识别稿的前缀。只清理由上下文和光标共同证实的文字。
            region = region.acceptedPrefix(applied);
            discard();
            invalidated = !previous.draft.isEmpty() || !previous.atEnd(applied);
        }
    }

    /** 光标是用户挪动的，先移除还能核对的草稿，之后的回调留在键盘面板。 */
    void editorMoved() {
        if (region == null) return;
        discard();
        invalidated = true;
    }

    Delivery deliver(String recognized, String language) {
        if (invalidated) return Delivery.POSITION_CHANGED;
        if (region == null) return Delivery.NONE;
        ExtractedText current = read();
        if (!region.atEnd(current) || !service.voiceInsertionReady()) {
            discard();
            return Delivery.POSITION_CHANGED;
        }
        boolean committed = false;
        try {
            if (target.setComposingRegion(region.start, region.end())) {
                service.selectionEcho.positionAfterCommit(region.start);
                service.selectionEcho.compose(region.draft.length());
                committed = service.voiceText.commit(recognized, language);
            }
        } catch (RuntimeException disconnected) {
            // 连接已经失效，交给调用方原有的拒绝写入提示。
        }
        if (committed) {
            target = null;
            region = null;
            return Delivery.COMMITTED;
        }
        discard();
        return Delivery.REJECTED;
    }

    void discard() {
        invalidated = false;
        try {
            if (region == null) return;
            ExtractedText current = read();
            if (region.matches(current)) write(current, region, "");
        } finally {
            target = null;
            region = null;
        }
    }

    private ExtractedText read() {
        if (target == null || target != service.connection) return null;
        try {
            ExtractedTextRequest request = new ExtractedTextRequest();
            request.flags = InputConnection.GET_TEXT_WITH_STYLES;
            request.hintMaxChars = 2 * CONTEXT + (region == null ? 0 : region.draft.length());
            ExtractedText text = target.getExtractedText(request, 0);
            return text != null && text.text != null && text.partialStartOffset == -1
                && text.startOffset >= 0 && text.startOffset <= Integer.MAX_VALUE - text.text.length()
                && text.selectionStart >= 0 && text.selectionStart <= text.text.length()
                && text.selectionEnd >= 0 && text.selectionEnd <= text.text.length() ? text : null;
        } catch (RuntimeException disconnected) {
            return null;
        }
    }

    private boolean write(ExtractedText current, Region owned, String text) {
        if (!InputConnectionGuard.beginBatchEdit(target)) return false;
        try {
            // 编辑器即使已经移除了组字标记，也只能替换刚核对过的同一段。
            if (!owned.draft.isEmpty() && !target.setComposingRegion(owned.start, owned.end())) return false;
            if (!target.setComposingText(text, 1)) return false;
            service.voicePreviewTextChanged();
            if (text.isEmpty()) {
                target.finishComposingText();
                restoreSelection(current, owned);
            } else {
                service.selectionEcho.positionAfterCommit(owned.start);
                service.selectionEcho.compose(text.length());
            }
            return true;
        } catch (RuntimeException disconnected) {
            service.selectionEcho.invalidate();
            return false;
        } finally {
            InputConnectionGuard.endBatchEdit(target);
            service.selectionEcho.expect();
        }
    }

    private void restoreSelection(ExtractedText current, Region owned) {
        int start = EditorBridge.resettled(current.startOffset + current.selectionStart, owned.start, owned.end(), 0);
        int end = EditorBridge.resettled(current.startOffset + current.selectionEnd, owned.start, owned.end(), 0);
        if ((start != owned.start || end != owned.start) && !target.setSelection(start, end)) {
            service.selectionEcho.invalidate();
        } else if (start == end) {
            service.selectionEcho.positionAfterCommit(start);
        } else {
            service.selectionEcho.invalidate();
        }
    }

    private record Region(int start, String left, String draft, String right) {
        static Region atCaret(ExtractedText current) {
            if (current == null || current.selectionStart != current.selectionEnd
                    || (current.flags & ExtractedText.FLAG_SELECTING) != 0) return null;
            CharSequence body = current.text;
            if (body instanceof Spanned styled) {
                for (Object span : styled.getSpans(0, styled.length(), Object.class)) {
                    if ((styled.getSpanFlags(span) & Spanned.SPAN_COMPOSING) != 0) return null;
                }
            }
            int caret = current.selectionStart;
            if (current.startOffset > Integer.MAX_VALUE - caret - MAX_DRAFT) return null;
            return new Region(current.startOffset + caret,
                body.subSequence(Math.max(0, caret - CONTEXT), caret).toString(), "",
                body.subSequence(caret, caret + Math.min(CONTEXT, body.length() - caret)).toString());
        }

        int end() { return start + draft.length(); }

        Region withDraft(String replacement) { return new Region(start, left, replacement, right); }

        boolean matches(ExtractedText current) {
            if (current == null) return false;
            int localStart = start - current.startOffset;
            int localEnd = end() - current.startOffset;
            CharSequence body = current.text;
            return localStart >= left.length() && localEnd <= body.length() - right.length()
                && left.contentEquals(body.subSequence(localStart - left.length(), localStart))
                && draft.contentEquals(body.subSequence(localStart, localEnd))
                && right.contentEquals(body.subSequence(localEnd, localEnd + right.length()));
        }

        Region acceptedPrefix(ExtractedText current) {
            if (current == null) return null;
            int accepted = current.startOffset + current.selectionEnd - start;
            if (accepted <= 0 || accepted >= draft.length()) return null;
            Region shortened = withDraft(draft.substring(0, accepted));
            return shortened.atEnd(current) ? shortened : null;
        }

        boolean atEnd(ExtractedText current) {
            return matches(current) && current.selectionStart == current.selectionEnd
                && current.startOffset + current.selectionEnd == end();
        }
    }
}
