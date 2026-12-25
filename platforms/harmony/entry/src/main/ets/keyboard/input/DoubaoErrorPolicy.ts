/** 豆包错误帧的原因。码表与 Android 的 VoiceFailurePolicy 一致，见《大模型流式语音识别 API》。 */

interface DecodedError {
  error_code?: number;
}

interface DecodeResponse {
  ok?: boolean;
  value?: DecodedError;
}

const EMPTY_AUDIO: number = 45000002;
const PACKET_TIMEOUT: number = 45000081;
const SERVER_ERROR_FIRST: number = 55000000;
const SERVER_ERROR_LAST: number = 55099999;

export class DoubaoErrorPolicy {
  /** `response` 是共享解帧的 JSON 应答；读不出错误码时按无效响应。 */
  static failure(response: string): string {
    const code: number | null = DoubaoErrorPolicy.errorCode(response);
    if (code === null) return "豆包返回了无效响应。";
    // 空音频、等包超时和服务内部错误改配置都没有用，只有其余错误码才提示检查配置。
    if (code === EMPTY_AUDIO) return "没有听到内容。";
    if (code === PACKET_TIMEOUT) return "豆包语音服务请求超时，请稍后重试。";
    if (code >= SERVER_ERROR_FIRST && code <= SERVER_ERROR_LAST) {
      return "豆包语音服务暂时不可用，请稍后重试。";
    }
    return "豆包语音服务拒绝了请求，请检查服务配置。";
  }

  private static errorCode(response: string): number | null {
    try {
      const decoded: DecodeResponse | null = JSON.parse(response) as DecodeResponse | null;
      const code: number | undefined = decoded?.value?.error_code;
      return typeof code === "number" ? code : null;
    } catch (error) {
      return null;
    }
  }
}
