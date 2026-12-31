package app.msime.android;

/**
 * 阿里云百炼 qwen-audio-3.1-asr-flash-message（WebSocket message 协议）的适用条件与地址换算。
 *
 * <p>共享层把「百炼」解析成 chat_audio 整句上传，默认地址是 Chat Completions 的 https 地址。
 * 这里只做路由：选中这个模型时，默认地址换成公共的流式地址，自定义 https 地址换成 wss；
 * 其余模型仍走整句上传，行为不变。
 */
public final class QwenAsrPolicy {
    public static final String PROVIDER = "bailian";
    public static final String MODEL = "qwen-audio-3.1-asr-flash-message";
    static final String DEFAULT_CHAT_ENDPOINT =
        "https://dashscope.aliyuncs.com/compatible-mode/v1/chat/completions";
    static final String DEFAULT_WEBSOCKET_ENDPOINT =
        "wss://dashscope.aliyuncs.com/api-ws/v1/inference";

    private QwenAsrPolicy() {}

    /** 只有百炼 + 这个模型名才走 message 协议。 */
    public static boolean isMessage(String provider, String model) {
        return PROVIDER.equals(provider) && model != null && MODEL.equals(model.trim());
    }

    /**
     * 共享层给出的 https 地址换算成 wss：默认 Chat Completions 地址换成公共流式地址，
     * 其他 https 地址只换 scheme（业务空间专属域名按官方文档用 https 地址填写）；
     * 已经是 wss 的原样返回，认不出来返回 null。
     */
    public static String websocketEndpoint(String endpoint) {
        String value = endpoint == null ? "" : endpoint.trim();
        if (value.isEmpty() || DEFAULT_CHAT_ENDPOINT.equals(value)) return DEFAULT_WEBSOCKET_ENDPOINT;
        if (value.startsWith("wss://")) return value;
        if (value.startsWith("https://")) return "wss://" + value.substring("https://".length());
        return null;
    }

    public static boolean usable(String provider, String model, String endpoint, String token) {
        return isMessage(provider, model)
            && websocketEndpoint(endpoint) != null
            && token != null && !token.trim().isEmpty() && !TextPolicy.hasControl(token);
    }

    /** 握手头：Bearer 令牌，值里的换行会被 TextPolicy 的检查挡住。 */
    static String[] headers(String token) {
        return new String[] {"Authorization", "Bearer " + token.trim()};
    }
}
