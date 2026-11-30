//! 云候选查询的 sans-IO 函数，由 P1C-26 从 input-runtime 的 providers.rs 搬入：兼容 GET 宿主的请求地址、一份查询能否交给云服务，以及按查询解析宿主取回的响应。input-runtime 的本机 socket 传输和 host-api 的 C 入口都从这里调用。

use crate::codec::cloud_candidates::{
    build_google_url, parse_google_response, parse_response, CloudHttpMethod,
};
use crate::{OnlineCandidate, OnlineQuery};
use msime_engine::SchemeType;

/// 兼容只读取 GET 地址的宿主；完整 HTTP 请求由在线查询中的描述符提供。
pub fn cloud_request_url(query: &OnlineQuery) -> Option<String> {
    if !cloud_query_allowed(query) {
        return None;
    }
    if let Some(request) = &query.cloud_request {
        return (request.validate() && request.method == CloudHttpMethod::Get)
            .then(|| request.url.clone());
    }
    build_google_url(
        &query.query_text,
        SchemeType::from_u8(query.scheme) == Some(SchemeType::JapaneseRomaji),
    )
}

/// Whether a cloud provider may answer `query`: the query asks for cloud candidates and its scheme is one a cloud provider converts. Korean syllables, for one, are already the text, so a query claiming eligibility for them is refused, as is one naming a scheme the Engine does not have.
pub fn cloud_query_allowed(query: &OnlineQuery) -> bool {
    query.cloud_eligible
        && query.cloud_candidates
        && if query.mode == msime_engine::OnlineInputMode::English {
            query
                .cloud_request
                .as_ref()
                .is_some_and(|request| request.validate())
        } else {
            SchemeType::from_u8(query.scheme).is_some_and(SchemeType::cloud_eligible)
        }
}

/// 按共享描述符解析宿主取得的响应，旧查询仍按 Google 格式处理。
pub fn cloud_candidate_from_response(
    query: OnlineQuery,
    response: &[u8],
) -> Option<OnlineCandidate> {
    if !cloud_query_allowed(&query) {
        return None;
    }
    let text = if let Some(request) = &query.cloud_request {
        parse_response(request, response)?
    } else {
        parse_google_response(response)?
    };
    Some(OnlineCandidate {
        query,
        text,
        source: 0,
    })
}
