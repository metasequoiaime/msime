#pragma once
#include "EngineSessionAdapter.h"
#include "../common/CandidateContinuation.h"
#include "../../../shared/contracts/candidate_continuation_pipe.h"
#include <string_view>

namespace msime::tsf {
// 在 TIP 的编辑会话里执行；候选必须在本地当前列表中唯一匹配，不能套用 Server 的身份。
template<class Host>
bool ContinueHostCandidate(Host &host, const std::string &payload) {
    using namespace msime::windows;
    try {
        if (!host.valid() || payload.size() > FanyImeCandidateContinuationPipe::MaxPayloadChars) return false;
        const auto request = nlohmann::json::parse(payload);
        if (request.at("version") != 1) return false;
        const auto target = request.at("candidate").get<std::string>();
        if (target.empty() || target.find('\0') != std::string::npos) return false;
        const auto source = request.find("source");
        if (source != request.end() && (!source->is_number_unsigned() || source->get<uint64_t>() > UINT8_MAX))
            return false;
        // 旧 Server 的续接载荷没有来源，继续要求原文在本地唯一。
        const auto matches = [&](std::string_view text, unsigned candidate_source) {
            return text == target && (source == request.end() || candidate_source == *source);
        };
        std::string raw, error;
        if (!host.view(&raw, &error)) return false;
        const auto current = nlohmann::json::parse(raw).at("value");
        if (candidate_continuation_state(current) != request.at("before")) return false;
        EngineResult parsed;
        if (!EngineSessionAdapter::parse_result(raw, &parsed, &error)) return false;
        const EngineCandidate *found = nullptr;
        for (const auto &candidate : parsed.view.candidates) {
            if (!matches(candidate.text, candidate.source)) continue;
            if (found) return false;
            found = &candidate;
        }
        if (found) {
            if (!host.select(parsed.view.generation, found->index, &raw, &error)) return false;
        } else {
            // 当前页没有时到完整候选列表里找。完整列表可能放出暂扣候选并推进代次，选词使用列表自己的代次。
            if (!host.all_candidates(&raw, &error)) return false;
            const auto all = nlohmann::json::parse(raw).at("value");
            bool matched = false;
            std::size_t index = 0;
            for (const auto &candidate : all.at("candidates")) {
                if (!matches(candidate.at("text").get_ref<const std::string &>(),
                             candidate.value("source", 0u))) continue;
                if (matched) return false;
                matched = true;
                index = candidate.at("id").at("index").get<std::size_t>();
            }
            if (!matched || !host.select_any(all.at("generation").get<uint64_t>(), index, &raw, &error))
                return false;
        }
        const auto selected = nlohmann::json::parse(raw).at("value");
        return selected.at("handled").get<bool>() && selected.at("commit").is_null() &&
               candidate_continuation_state(selected.at("view")) == request.at("after");
    } catch (...) { return false; }
}
} // namespace msime::tsf
