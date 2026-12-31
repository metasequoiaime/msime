package app.msime.android;

/** 百炼 message 模型的路由、地址换算与空令牌拒绝。 */
public final class QwenAsrPolicySmoke {
    private static void check(boolean value, String message) {
        if (!value) throw new AssertionError(message);
    }

    public static void main(String[] args) {
        check(QwenAsrPolicy.isMessage("bailian", "qwen-audio-3.1-asr-flash-message"),
            "bailian 的这个模型走 message 协议");
        check(!QwenAsrPolicy.isMessage("bailian", "qwen3-asr-flash"),
            "百炼的其他模型仍走整句上传");
        check(!QwenAsrPolicy.isMessage("doubao", "qwen-audio-3.1-asr-flash-message"),
            "其他服务不因模型名而改道");
        check(QwenAsrPolicy.DEFAULT_WEBSOCKET_ENDPOINT.equals(
                QwenAsrPolicy.websocketEndpoint(QwenAsrPolicy.DEFAULT_CHAT_ENDPOINT)),
            "默认 Chat Completions 地址换成公共流式地址");
        check(QwenAsrPolicy.DEFAULT_WEBSOCKET_ENDPOINT.equals(QwenAsrPolicy.websocketEndpoint("")),
            "空地址换成公共流式地址");
        check("wss://ws.example.com/api-ws/v1/inference".equals(
                QwenAsrPolicy.websocketEndpoint("https://ws.example.com/api-ws/v1/inference")),
            "自定义 https 地址换成 wss");
        check("wss://x.example/api".equals(QwenAsrPolicy.websocketEndpoint("wss://x.example/api")),
            "已经是的 wss 地址原样保留");
        check(QwenAsrPolicy.websocketEndpoint("http://x.example/api") == null,
            "明文 http 不接受");
        check(QwenAsrPolicy.usable("bailian", "qwen-audio-3.1-asr-flash-message", "", "sk-test"),
            "有令牌和默认地址即可用");
        check(!QwenAsrPolicy.usable("bailian", "qwen-audio-3.1-asr-flash-message", "", ""),
            "空令牌不可用");
        System.out.println("Qwen ASR policy: routing, endpoint and token checks passed");
    }
}
