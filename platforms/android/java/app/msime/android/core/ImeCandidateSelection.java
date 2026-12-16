package app.msime.android;

import app.msime.android.core.InputViewValuePolicy;

import org.json.JSONException;
import org.json.JSONObject;

/** 用候选原始文字和来源执行共享层的点选校验。 */
final class ImeCandidateSelection {
    private ImeCandidateSelection() {}

    /** 候选失配时返回 null，调用方可以重画并保留正在编辑的组字。 */
    static JSONObject select(MSIMEInputService service, JSONObject candidate, boolean currentPageOnly)
            throws JSONException {
        JSONObject id = candidate.optJSONObject("id");
        String text = JsonPolicy.strictStringOrEmpty(candidate.opt("text"));
        int source = InputViewValuePolicy.integer(candidate, "source", -1);
        if (id == null || service.session == 0 || text.isEmpty() || source < 0 || source > 255
                || MSIMEInputService.strictCandidateLong(id, "session") != service.session)
            return null;

        long index = MSIMEInputService.strictCandidateLong(id, "index");
        if (index < 0) return null;
        String raw = NativeClient.selectChecked(service.session,
            MSIMEInputService.strictCandidateLong(id, "generation"), index, text, source, currentPageOnly);
        JSONObject envelope = new JSONObject(raw);
        if (Boolean.FALSE.equals(envelope.opt("ok")) && rejectedIdentity(envelope.opt("error"))) return null;
        return MSIMEInputService.runtimeValue(envelope);
    }

    private static boolean rejectedIdentity(Object error) {
        return "candidate belongs to an expired view or another session".equals(error)
            || "candidate text does not match the current view".equals(error)
            || "candidate source does not match the current view".equals(error)
            || "candidate is a placeholder".equals(error);
    }
}
