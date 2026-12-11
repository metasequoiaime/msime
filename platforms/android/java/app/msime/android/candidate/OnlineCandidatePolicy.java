package app.msime.android;

import android.content.Context;
import java.util.ArrayList;
import java.util.List;
import java.net.URL;

/**
 * Bounds and identifies asynchronous cloud and AI results before they return to Engine.
 *
 * <p>Both providers answer a query Engine has usually moved past by the time the network replies.
 * The signature is what stops a second request for a state already asked about, and the byte and
 * shape limits are what stop a service reply from reaching Engine as anything other than a short
 * list of plain candidate strings.
 *
 * <p>The rules live here without any JSON or Android dependency so the host test suite can run
 * them; reading the service envelopes stays in the input service, where JSON already lives.
 */
public final class OnlineCandidatePolicy {
    /** How long a composition has to hold still before either provider is asked. */
    public static final long QUIET_INTERVAL_MILLIS = 350;
    /** 云候选的连接时限和整体时限，与 client-core 的 `CONNECT_TIMEOUT_MS` / `REQUEST_TIMEOUT_MS` 相同，由 scripts/test-cloud-request-budget.py 核对。 */
    public static final int CLOUD_TIMEOUT_MILLIS = 2_000;
    public static final int MAX_CLOUD_RESPONSE_BYTES = 256 * 1024;
    public static final int MAX_AI_RESPONSE_BYTES = 1024 * 1024;
    public static final int MAX_AI_CONTENT_BYTES = 64 * 1024;
    private static final int MAX_CANDIDATE_BYTES = 4096;
    private static final int MAX_CANDIDATE_LIMIT = 10;

    private OnlineCandidatePolicy() {}

    /** 云候选的地址：只接受 https。 */
    public static boolean validURL(URL target) {
        return target != null && "https".equalsIgnoreCase(target.getProtocol())
            && target.getHost() != null && !target.getHost().isEmpty()
            && target.getUserInfo() == null && target.getRef() == null;
    }

    /** AI 候选的地址：https 不限主机，http 只能指向本机或局域网，规则见 {@link AiEndpointPolicy}。 */
    public static boolean validAiURL(String target) {
        return target != null && AiEndpointPolicy.allowed(target);
    }

    public static boolean validAiURL(Context context, String target) {
        return target != null && (context == null ? AiEndpointPolicy.allowed(target)
            : AiEndpointPolicy.allowed(context, target));
    }

    /** Read the positive host session id without JSONObject's lossy numeric conversions. */
    public static long sessionId(Object raw, long fallback) {
        long value = NumberPolicy.strictLong(raw, fallback);
        return value > 0 ? value : fallback;
    }

    /**
     * Identity of one online request.
     *
     * <p>The eligibility flags are part of the identity too: when one provider becomes eligible
     * or ineligible while the other remains available, the host must invalidate an in-flight
     * request and schedule the new provider state. {@code assistant} is the AI configuration
     * document when the assistant is enabled and empty otherwise: changing model or prompt has to
     * ask again for the same composition, while a
     * query that only advanced its generation without changing the cache key must not, and a
     * disabled assistant's settings are not going to be consulted either way.
     */
    public static String signature(long sessionId, String cacheKey, String identity,
            boolean cloudCandidates, boolean cloudEligible, boolean aiEligible, String assistant) {
        return "session=" + sessionId + "|cache=" + field(cacheKey)
            + "|identity=" + field(identity) + "|cloud=" + cloudCandidates
            + "|cloud_eligible=" + cloudEligible + "|ai_eligible=" + aiEligible
            + "|assistant=" + field(assistant);
    }

    /** 判断失败请求是否仍可释放当前签名，让同一输入在下一次渲染时重试。 */
    public static boolean shouldReleaseAfterFailure(String requestSignature,
            String currentSignature, long requestEpoch, long currentEpoch,
            long targetSession, long currentSession) {
        return requestEpoch == currentEpoch && targetSession == currentSession
            && requestSignature != null && requestSignature.equals(currentSignature);
    }

    /** Whether the cloud provider should be asked for this query. */
    public static boolean requestsCloud(boolean cloudCandidates, boolean cloudEligible) {
        return cloudCandidates && cloudEligible;
    }

    /** Whether the AI provider should be asked for this query. */
    public static boolean requestsAi(boolean aiEligible, boolean assistantEnabled) {
        return aiEligible && assistantEnabled;
    }

    /** The configured candidate limit, or zero when it is outside what the shared host accepts. */
    public static int aiCandidateLimit(int limit) {
        return limit >= 1 && limit <= MAX_CANDIDATE_LIMIT ? limit : 0;
    }

    /** Whether a cloud body is small enough to hand to the shared parser. */
    public static boolean acceptsCloudBody(String body) {
        return body != null && !body.isEmpty() && TextPolicy.utf8Length(body) <= MAX_CLOUD_RESPONSE_BYTES;
    }

    /** Whether an AI reply is small enough to parse. */
    public static boolean acceptsAiBody(String body) {
        return body != null && !body.isEmpty() && TextPolicy.utf8Length(body) <= MAX_AI_RESPONSE_BYTES;
    }

    /** Whether the JSON-mode content inside an AI reply is small enough to parse. */
    public static boolean acceptsAiContent(String content) {
        return content != null && !content.isEmpty() && TextPolicy.utf8Length(content) <= MAX_AI_CONTENT_BYTES;
    }

    /** 去掉包在正文外面的 Markdown 代码块，与 client-providers 的 `strip_code_fence` 一致：不支持 `response_format` 的模型（如经网关调用的 Claude）会把 JSON 写成 ```json ... ```。 */
    public static String stripCodeFence(String content) {
        String trimmed = content.trim();
        if (trimmed.length() < 6 || !trimmed.startsWith("```") || !trimmed.endsWith("```")) return trimmed;
        String fenced = trimmed.substring(3, trimmed.length() - 3);
        // 第一行是信息串（如 `json`），只有一行时没有信息串。
        int newline = fenced.indexOf('\n');
        return newline < 0 ? fenced : fenced.substring(newline + 1);
    }

    /**
     * The candidates a reply may contribute: provider order, no duplicates, capped at the limit.
     *
     * <p>Blank, control-bearing and over-long entries are skipped rather than failing the batch,
     * matching the shared parser: one unusable entry does not discard the usable ones beside it.
     */
    public static List<String> aiCandidates(List<String> texts, int limit) {
        int boundedLimit = aiCandidateLimit(limit);
        if (texts == null || boundedLimit == 0) return List.of();
        List<String> result = new ArrayList<>(BoundsPolicy.bounded(texts.size(), 0, boundedLimit));
        for (String text : texts) {
            if (result.size() == boundedLimit) break;
            if (!TextPolicy.boundedNonBlank(text, MAX_CANDIDATE_BYTES) || result.contains(text)) {
                continue;
            }
            result.add(text);
        }
        return result;
    }

    private static String field(String value) {
        value = TextPolicy.emptyIfNull(value);
        return value.length() + ":" + value;
    }

}
