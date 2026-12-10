package app.msime.android.core;

import android.content.Context;
import java.io.IOException;

/** Android 输入会话的 Core IPC 适配器，持有一条连接以复用握手和并发请求。 */
public final class CoreInputClient implements AutoCloseable {
    private final CoreClient client;

    private CoreInputClient(CoreClient client) {
        this.client = client;
    }

    public static CoreInputClient connect(Context context) throws IOException {
        return new CoreInputClient(CoreClient.connect(CoreSocketName.forPackage(context.getPackageName())));
    }

    static CoreInputClient openForTest(java.io.InputStream input, java.io.OutputStream output) throws IOException {
        return new CoreInputClient(CoreClient.openForTest(input, output));
    }

    public long open(String hostJson, String tablesJson) throws IOException {
        String host = hostJson == null ? "null" : hostJson;
        String params = "{\"host_json\":" + host;
        if (tablesJson != null) params += ",\"tables_json\":" + tablesJson;
        params += "}";
        CoreJson.ObjectValue value = value(client.call("input_session_open", params));
        Long session = CoreJson.strictLong(value.fields.get("session"));
        if (session == null || session <= 0) throw new CoreClient.ProtocolException("core input: invalid session id");
        return session;
    }

    public String key(long session, String event) throws IOException {
        return client.call("input_session_key", "{\"session\":" + session + ",\"event\":" + event + "}");
    }

    public String character(long session, int ascii, boolean shifted) throws IOException {
        return key(session, "{\"kind\":0,\"codepoint\":" + ascii
            + ",\"modifiers\":" + (shifted ? 1 : 0) + "}");
    }

    public String touchCharacter(long session, int ascii, int geometryId, float x, float y)
            throws IOException {
        return key(session, "{\"kind\":4,\"codepoint\":" + ascii
            + ",\"geometry_id\":" + geometryId + ",\"x\":" + x + ",\"y\":" + y + "}");
    }

    public String punctuationWithContext(long session, int ascii, int preceding)
            throws IOException {
        return key(session, "{\"kind\":2,\"codepoint\":" + ascii
            + ",\"context_before\":" + preceding + "}");
    }

    public String setTables(long session, String tables) throws IOException {
        return client.call("input_session_set_tables", "{\"session\":" + session
            + ",\"tables\":" + requiredJson(tables, "tables") + "}");
    }

    public String reload(long session, String preferences) throws IOException {
        return client.call("input_session_reload", "{\"session\":" + session
            + ",\"preferences\":" + requiredJson(preferences, "preferences") + "}");
    }

    public String command(long session, int command) throws IOException {
        return client.call("input_session_command", "{\"session\":" + session
            + ",\"command\":" + command + "}");
    }

    public String select(long session, long generation, long index, int operation) throws IOException {
        return select(session, generation, index, operation, 0);
    }

    public String select(long session, long generation, long index, int operation, int position)
            throws IOException {
        String method = position == 0 ? "input_session_select" : "input_session_select_position";
        String params = position == 0
            ? "{\"session\":" + session + ",\"generation\":" + generation
                + ",\"index\":" + index + ",\"op\":" + operation + "}"
            : "{\"session\":" + session + ",\"generation\":" + generation
                + ",\"index\":" + index + ",\"op\":" + operation
                + ",\"position\":" + position + "}";
        return client.call(method, params);
    }

    public String selectEdge(long session, long generation, long index, int edge) throws IOException {
        return client.call("input_session_select_edge", "{\"session\":" + session
            + ",\"generation\":" + generation + ",\"index\":" + index
            + ",\"edge\":" + edge + "}");
    }

    public String selectAny(long session, long generation, long index) throws IOException {
        return select(session, generation, index, 1);
    }

    public String pin(long session, long generation, long index) throws IOException {
        return select(session, generation, index, 2);
    }

    public String remove(long session, long generation, long index) throws IOException {
        return select(session, generation, index, 3);
    }

    public String fixPosition(long session, long generation, long index, int position)
            throws IOException {
        return select(session, generation, index, 4, position);
    }

    public String clearPosition(long session, long generation, long index) throws IOException {
        return select(session, generation, index, 5);
    }

    public String candidate(long session, long generation, int row) throws IOException {
        return client.call("input_session_candidate", "{\"session\":" + session
            + ",\"generation\":" + generation + ",\"row\":" + row + "}");
    }

    public String candidates(long session, int start, int count) throws IOException {
        return client.call("input_session_candidates", "{\"session\":" + session
            + ",\"start\":" + start + ",\"count\":" + count + "}");
    }

    public String allCandidates(long session) throws IOException {
        return candidates(session, 0, 0);
    }

    public String setMode(long session, int mode, long value) throws IOException {
        return client.call("input_session_set_mode", "{\"session\":" + session
            + ",\"mode\":" + mode + ",\"value\":" + value + "}");
    }

    public String setChinesePunctuation(long session, boolean enabled) throws IOException {
        return setMode(session, 1, enabled ? 1 : 0);
    }

    public String setEnglishMode(long session, boolean enabled) throws IOException {
        return setMode(session, 4, enabled ? 1 : 0);
    }

    public String setCharacterWidth(long session, boolean fullwidth) throws IOException {
        return setMode(session, 5, fullwidth ? 1 : 0);
    }

    public String setNineKeyMode(long session, boolean enabled) throws IOException {
        return setMode(session, 7, enabled ? 1 : 0);
    }

    public String setKeyGrid(long session, int grid) throws IOException {
        return setMode(session, 8, grid);
    }

    public String setPrivateSession(long session, boolean enabled) throws IOException {
        return setMode(session, 11, enabled ? 1 : 0);
    }

    public String pendingQuery(long session, int kind) throws IOException {
        return client.call("input_session_pending_query", "{\"session\":" + session
            + ",\"kind\":" + kind + "}");
    }

    public String aiRequestForQuery(long session, String query) throws IOException {
        return client.call("input_session_ai_request", "{\"session\":" + session
            + ",\"query\":" + requiredJson(query, "AI query") + "}");
    }

    public String pronunciation(String request, String resources) throws IOException {
        return client.call("pronunciation_request", "{\"request\":"
            + requiredJson(request, "pronunciation request") + ",\"resources\":"
            + CoreJson.quote(resources == null ? "" : resources) + "}");
    }

    public String englishCompletions(String request, String resources) throws IOException {
        return client.call("english_completions_request", "{\"request\":"
            + requiredJson(request, "English completion request") + ",\"resources\":"
            + CoreJson.quote(resources == null ? "" : resources) + "}");
    }

    public String englishCorrections(String request, String resources) throws IOException {
        return client.call("english_completions_request", "{\"request\":"
            + requiredJson(request, "English correction request") + ",\"resources\":"
            + CoreJson.quote(resources == null ? "" : resources) + "}");
    }

    public String emojiCatalog(String query, String resources) throws IOException {
        return client.call("emoji_catalog_request", "{\"query\":"
            + requiredJson(query, "emoji catalog query") + ",\"resources\":"
            + CoreJson.quote(resources == null ? "" : resources) + "}");
    }

    public String candidateGloss(String request, String resources) throws IOException {
        return client.call("candidate_gloss_request", "{\"request\":"
            + requiredJson(request, "candidate gloss request") + ",\"resources\":"
            + CoreJson.quote(resources == null ? "" : resources) + "}");
    }

    public String convertToTraditional(String text, int variant) throws IOException {
        return client.call("convert_to_traditional", "{\"text\":"
            + CoreJson.quote(text == null ? "" : text) + ",\"variant\":" + variant + "}");
    }

    public String smartPunctuationArm(long session, String request) throws IOException {
        return client.call("input_session_smart_punctuation_arm", "{\"session\":" + session
            + ",\"request\":" + requiredJson(request, "smart punctuation request") + "}");
    }

    public String glide(long session, String request) throws IOException {
        return client.call("input_session_glide", "{\"session\":" + session
            + ",\"request\":" + requiredJson(request, "glide request") + "}");
    }

    public String smartPunctuationDecide(long session, String request) throws IOException {
        return client.call("input_session_smart_punctuation_decide", "{\"session\":" + session
            + ",\"request\":" + requiredJson(request, "smart punctuation request") + "}");
    }

    public String applyOnline(long session, long generation, int kind, String document)
            throws IOException {
        return client.call("input_session_apply_online", "{\"session\":" + session
            + ",\"generation\":" + generation + ",\"kind\":" + kind
            + ",\"document\":" + requiredJson(document, "online document") + "}");
    }

    public String clearOnline(long session, int kind) throws IOException {
        return client.call("input_session_clear_online", "{\"session\":" + session
            + ",\"kind\":" + kind + "}");
    }

    public String setAICredential(long session, String token) throws IOException {
        return client.call("input_session_set_ai_credential", "{\"session\":" + session
            + ",\"token\":" + CoreJson.quote(token == null ? "" : token) + "}");
    }

    public String startSettled(long session) throws IOException {
        return client.call("input_session_settled_start", "{\"session\":" + session + "}");
    }

    public String pollSettled(long session, long token, boolean accept) throws IOException {
        return client.call("input_session_settled_poll", "{\"session\":" + session
            + ",\"token\":" + token + ",\"accept\":" + accept + "}");
    }

    public String rerankSettled(long session) throws IOException {
        return client.call("input_session_settled_rerank", "{\"session\":" + session + "}");
    }

    public String focus(long session, int operation, int traits) throws IOException {
        return client.call("input_session_focus", "{\"session\":" + session
            + ",\"op\":" + operation + ",\"traits\":" + traits + "}");
    }

    public String view(long session) throws IOException {
        return client.call("input_session_view", "{\"session\":" + session + "}");
    }

    public String resetCache(long session) throws IOException {
        return client.call("input_session_reset_cache", "{\"session\":" + session + "}");
    }

    public String events(long session) throws IOException {
        return client.call("input_session_events", "{\"session\":" + session + "}");
    }

    public String setKeyGeometry(long session, String geometry) throws IOException {
        return client.call("input_session_set_key_geometry", "{\"session\":" + session
            + ",\"geometry\":" + requiredJson(geometry, "geometry") + "}");
    }

    public String gridKey(long session, int key, int operation) throws IOException {
        return client.call("input_session_grid_key", "{\"session\":" + session
            + ",\"key\":" + key + ",\"op\":" + operation + "}");
    }

    public String balancePaired(long session, String opening) throws IOException {
        return client.call("input_session_balance_paired", "{\"session\":" + session
            + ",\"opening\":" + CoreJson.quote(opening == null ? "" : opening) + "}");
    }

    public String nineKey(long session, int operation, long generation, long index, String argument)
            throws IOException {
        return client.call("input_session_nine_key", "{\"session\":" + session
            + ",\"op\":" + operation + ",\"generation\":" + generation
            + ",\"index\":" + index + ",\"arg\":"
            + (argument == null ? "null" : argument) + "}");
    }

    public String chooseNineKeySpelling(long session, long generation, long index) throws IOException {
        return nineKey(session, 0, generation, index, null);
    }

    public String setNineKeyFilter(long session, boolean singleCharacter, String strokes)
            throws IOException {
        String argument = "{\"single_character\":" + singleCharacter
            + ",\"strokes\":" + CoreJson.quote(strokes == null ? "" : strokes) + "}";
        return nineKey(session, 1, 0, 0, argument);
    }

    public String typingEffect(long session, int event) throws IOException {
        return client.call("input_session_typing_effect", "{\"session\":" + session
            + ",\"event\":" + event + "}");
    }

    public String closeSession(long session) throws IOException {
        return client.call("input_session_close", "{\"session\":" + session + "}");
    }

    @Override public void close() {
        client.close();
    }

    private static CoreJson.ObjectValue value(String envelope) throws IOException {
        CoreJson.ObjectValue root = CoreJson.object(envelope, false);
        if (!CoreJson.isTrue(root.fields.get("ok"))) {
            throw new CoreClient.ProtocolException("core input: session open failed");
        }
        return CoreJson.object(root.fields.get("value"), false);
    }

    private static String requiredJson(String value, String name) {
        if (value == null) throw new IllegalArgumentException("missing core input " + name);
        return value;
    }
}
