package app.msime.android;

import android.content.Context;
import app.msime.android.core.CoreInputClient;
import app.msime.android.policy.HostOptionsPolicy;
import java.io.IOException;
import org.json.JSONArray;
import org.json.JSONException;
import org.json.JSONObject;

/** Android 输入会话的统一传输，Core 可用时使用 Go IPC，连接失败时保留 JNI 会话。 */
final class InputSessionTransport implements AutoCloseable {
    private final CoreInputClient core;
    private final long session;
    private final String created;

    private InputSessionTransport(CoreInputClient core, long session, String created) {
        this.core = core;
        this.session = session;
        this.created = created;
    }

    static InputSessionTransport open(Context context, String options) throws JSONException {
        try {
            CoreInputClient client = CoreInputClient.connect(context);
            try {
                long session = client.open(HostOptionsPolicy.coreInputHostJson(options), null);
                return new InputSessionTransport(client, session,
                    "{\"ok\":true,\"value\":{\"session\":" + session + "}}");
            } catch (IOException | RuntimeException error) {
                client.close();
            }
        } catch (IOException | RuntimeException ignored) {
            // Core 尚未启动或握手失败时使用现有进程内 Engine。
        }
        String created = NativeClient.create(options);
        JSONObject envelope = new JSONObject(created);
        JSONObject value = envelope.optJSONObject("value");
        long session = Boolean.TRUE.equals(envelope.opt("ok")) && value != null
            ? value.optLong("session", 0) : 0;
        return new InputSessionTransport(null, session, created);
    }

    boolean usesCore() { return core != null; }

    String createdEnvelope() { return created; }

    String focus(boolean focused) {
        if (core == null) return NativeClient.focus(session, focused);
        return call(() -> core.focus(session, focused ? 0 : 1, 0));
    }

    String character(int ascii, boolean shifted) {
        if (core == null) return NativeClient.character(session, ascii, shifted);
        return call(() -> core.character(session, ascii, shifted));
    }

    String touchCharacter(int ascii, int geometryId, float x, float y) {
        if (core == null) return NativeClient.touchCharacter(session, ascii, false, geometryId, x, y);
        return call(() -> core.touchCharacter(session, ascii, geometryId, x, y));
    }

    String punctuationWithContext(int ascii, int preceding) {
        if (core == null) return NativeClient.punctuationWithContext(session, ascii, preceding);
        return call(() -> core.punctuationWithContext(session, ascii, preceding));
    }

    String command(int command) {
        if (core == null) return NativeClient.command(session, command);
        return call(() -> core.command(session, command));
    }

    String view() {
        if (core == null) return NativeClient.view(session);
        return call(() -> core.view(session));
    }

    String updatePreferences(String snapshot) {
        if (core == null) return NativeClient.updatePreferences(session, snapshot);
        return call(() -> core.reload(session, snapshot));
    }

    String resetCache() {
        if (core == null) return NativeClient.resetCache(session);
        return call(() -> core.resetCache(session));
    }

    String setEnglishMode(boolean enabled) {
        if (core == null) return NativeClient.setEnglishMode(session, enabled);
        return call(() -> core.setEnglishMode(session, enabled));
    }

    String setCharacterWidth(boolean fullwidth) {
        if (core == null) return NativeClient.setCharacterWidth(session, fullwidth);
        return call(() -> core.setCharacterWidth(session, fullwidth));
    }

    String setChinesePunctuation(boolean enabled) {
        if (core == null) return NativeClient.setChinesePunctuation(session, enabled);
        return call(() -> core.setChinesePunctuation(session, enabled));
    }

    String setPrivateSession(boolean enabled) {
        if (core == null) return NativeClient.setPrivateSession(session, enabled);
        return call(() -> core.setPrivateSession(session, enabled));
    }

    String applyCloudResponse(String query, String body) {
        if (core == null) return NativeClient.applyCloudResponse(session, query, body);
        return applyOnlineAnswer(query, 0, answer -> answer.put("op", "cloud_response").put("body", body));
    }

    String applyOnlineCandidates(String query, String candidates, int source) {
        if (core == null) return NativeClient.applyOnlineCandidates(session, query, candidates, source);
        return applyOnlineAnswer(query, source, answer -> answer.put("op", "candidates")
            .put("candidates", new JSONArray(candidates)));
    }

    String resolveOnlineCandidates(String query, int source) {
        if (core == null) return NativeClient.resolveOnlineCandidates(session, query, source);
        return applyOnlineAnswer(query, source, answer -> answer.put("op", "resolve"));
    }

    String aiRequestForQuery(String query) {
        if (core == null) return NativeClient.aiRequestForQuery(session, query);
        return call(() -> core.aiRequestForQuery(session, query));
    }

    String pronunciation(String request, String resources, String supplementaryResources) {
        if (core == null) return NativeClient.candidatePronunciations(request, resources, supplementaryResources);
        if (supplementaryResources != null && !supplementaryResources.isEmpty()) {
            try {
                request = new JSONObject(request).put("supplementary_resources", supplementaryResources).toString();
            } catch (JSONException error) {
                return unsupported();
            }
        }
        String query = request;
        return call(() -> core.pronunciation(query, resources));
    }

    String englishCompletions(String prefix, String resources) {
        if (core == null) return NativeClient.englishSuggestions(prefix, resources);
        try {
            String request = new JSONObject().put("prefix", prefix)
                .put("limit", 12).put("correction", true).put("completions", true).toString();
            return call(() -> core.englishCompletions(request, resources));
        } catch (JSONException error) {
            return unsupported();
        }
    }

    String englishCorrections(String prefix, String resources) {
        if (core == null) return NativeClient.englishCorrections(prefix, resources);
        try {
            String request = new JSONObject().put("prefix", prefix)
                .put("limit", 2).put("correction", true).put("completions", false).toString();
            String result = call(() -> core.englishCorrections(request, resources));
            return result.startsWith("{\"ok\":false")
                ? NativeClient.englishCorrections(prefix, resources) : result;
        } catch (JSONException | RuntimeException error) {
            return NativeClient.englishCorrections(prefix, resources);
        }
    }

    String emojiCatalog(String query, String resources) {
        if (core == null) return NativeClient.emojiCatalog(query, resources);
        String result = call(() -> core.emojiCatalog(query, resources));
        return result.startsWith("{\"ok\":false") ? NativeClient.emojiCatalog(query, resources) : result;
    }

    String convertToTraditional(String text, int variant) {
        if (core == null) return NativeClient.convertToTraditional(text, variant);
        String result = call(() -> core.convertToTraditional(text, variant));
        try {
            JSONObject envelope = new JSONObject(result);
            return envelope.optBoolean("ok") ? envelope.optString("value", text)
                : NativeClient.convertToTraditional(text, variant);
        } catch (JSONException | RuntimeException error) {
            return NativeClient.convertToTraditional(text, variant);
        }
    }

    String candidateGlosses(String request, String resources, String stateRoot) {
        if (core == null) return NativeClient.candidateGlosses(request, resources, stateRoot);
        try {
            if (stateRoot != null && !stateRoot.isEmpty()) {
                request = new JSONObject(request).put("state_root", stateRoot).toString();
            }
            String query = request;
            String result = call(() -> core.candidateGloss(query, resources));
            return result.startsWith("{\"ok\":false")
                ? NativeClient.candidateGlosses(query, resources) : result;
        } catch (JSONException | RuntimeException error) {
            return unsupported();
        }
    }

    String applyTranslations(long generation, String translations) {
        if (core == null) return NativeClient.applyTranslations(session, generation, translations);
        return call(() -> core.applyOnline(session, generation, 2, translations));
    }

    String glide(String request) {
        if (core == null) return NativeClient.glide(session, request);
        String result = call(() -> core.glide(session, request));
        return result.startsWith("{\"ok\":false") ? NativeClient.glide(session, request) : result;
    }

    String smartPunctuationArm(String request) {
        if (core == null) return NativeClient.smartPunctuationArm(session, request);
        return call(() -> core.smartPunctuationArm(session, request));
    }

    String smartPunctuationDecide(String request) {
        if (core == null) return NativeClient.smartPunctuationDecide(session, request);
        return call(() -> core.smartPunctuationDecide(session, request));
    }

    String setKeyGeometry(String geometry) {
        if (core == null) return NativeClient.setKeyGeometry(session, geometry);
        return call(() -> core.setKeyGeometry(session, geometry));
    }

    String gridKey(char letter, int operation) {
        if (core == null) {
            return operation == 0
                ? NativeClient.gridKey(session, letter)
                : NativeClient.gridHelpcode(session, operation - 1, Character.toLowerCase(letter));
        }
        return call(() -> core.gridKey(session, letter, operation == 0 ? 0 : operation + 1));
    }

    String balancePaired(String opening) {
        if (core == null) return NativeClient.balancePairedPunctuationAfterAutoClose(session, opening.charAt(0));
        return call(() -> core.balancePaired(session, opening));
    }

    String nineKey(int operation, long generation, int index, String argument) {
        if (core == null) {
            if (operation == 0) return NativeClient.chooseNineKeySpelling(session, generation, index);
            if (argument == null) return unsupported();
            try {
                JSONObject filter = new JSONObject(argument);
                return NativeClient.setNineKeyFilter(session,
                    filter.optBoolean("single_character", false), filter.optString("strokes", ""));
            } catch (JSONException error) {
                return unsupported();
            }
        }
        return call(() -> core.nineKey(session, operation, generation, index, argument));
    }

    String candidates(int start, int count) {
        if (core == null) return count == 0 ? NativeClient.allCandidates(session) : NativeClient.candidateRange(session, start, count);
        return call(() -> core.candidates(session, start, count));
    }

    String select(long generation, long index, int operation, int position) {
        if (core == null) {
            return switch (operation) {
                case 1 -> NativeClient.selectAnyCandidate(session, generation, index);
                case 2 -> NativeClient.pinCandidate(session, generation, index);
                case 3 -> NativeClient.removeCandidate(session, generation, index);
                case 4 -> NativeClient.fixCandidatePosition(session, generation, index, position);
                case 5 -> NativeClient.clearCandidatePosition(session, generation, index);
                default -> NativeClient.select(session, generation, index);
            };
        }
        return call(() -> core.select(session, generation, index, operation, position));
    }

    String selectEdge(long generation, long index, int edge) {
        if (core == null) return NativeClient.selectEdge(session, generation, index, edge);
        return call(() -> core.selectEdge(session, generation, index, edge));
    }

    String onlineQuery(int kind) {
        if (core == null) return NativeClient.onlineQuery(session);
        return call(() -> core.pendingQuery(session, kind));
    }

    String clearOnline(int kind) {
        if (core == null) return NativeClient.clearOnlineCandidates(session, kind);
        return call(() -> core.clearOnline(session, kind));
    }

    String startSettled() {
        if (core == null) return NativeClient.startSettledRerank(session);
        return call(() -> core.startSettled(session));
    }

    String pollSettled(long token, boolean accept) {
        if (core == null) return NativeClient.pollSettledRerank(session, token, accept);
        return call(() -> core.pollSettled(session, token, accept));
    }

    @Override public void close() {
        if (session == 0) {
            if (core != null) core.close();
            return;
        }
        if (core == null) {
            try { NativeClient.destroy(session); } catch (LinkageError ignored) { }
            return;
        }
        try { core.closeSession(session); } catch (IOException ignored) { }
        core.close();
    }

    private String call(CheckedCall operation) {
        try {
            return operation.call();
        } catch (IOException | RuntimeException error) {
            return unsupported();
        }
    }

    private String applyOnlineAnswer(String query, int kind, AnswerBuilder builder) {
        try {
            JSONObject queryObject = new JSONObject(query);
            long generation = queryObject.getLong("generation");
            JSONObject answer = new JSONObject().put("query", queryObject);
            builder.build(answer);
            return call(() -> core.applyOnline(session, generation, kind, answer.toString()));
        } catch (JSONException | RuntimeException error) {
            return unsupported();
        }
    }

    private static String unsupported() {
        return "{\"ok\":false,\"error\":\"core input capability unavailable\"}";
    }

    @FunctionalInterface
    private interface CheckedCall { String call() throws IOException; }

    @FunctionalInterface
    private interface AnswerBuilder { void build(JSONObject answer) throws JSONException; }
}
