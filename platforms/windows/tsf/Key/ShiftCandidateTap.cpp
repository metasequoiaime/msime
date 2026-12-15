#include "Private.h"
#include "MetasequoiaIME.h"
#include "CandidateListUIPresenter.h"
#include "CompositionProcessorEngine.h"
#include "FanyUtils.h"
#include "../HostPrediction.h"
#include "../../common/CandidateSources.h"
#include "../../common/ShiftCandidatePolicy.h"

bool CMetasequoiaIME::_QueueBareShiftTap(_In_ ITfContext *pContext, UINT virtualKey, UINT scanCode,
                                         bool singleSide)
{
    const auto hotkeys = FanyUtils::ReadConfiguredSwitchLanguageHotkeys();
    const auto slot = singleSide ? msime::windows::shift_candidate_slot(virtualKey, scanCode) : std::nullopt;
    if (!hotkeys.shift_select_candidates || !slot || !SupportsShiftCandidateSelection())
    {
        BOOL eaten = FALSE;
        return hotkeys.shift && _QueueInputHotkey(pContext, Global::MetasequoiaIMEGuidImeModePreserveKey, &eaten);
    }
    if (!pContext || !_DeferredKeyQueueHasCapacity())
        return false;

    DeferredKeyDown key;
    key.kind = DeferredKeyDown::Kind::ShiftTap;
    key.context = pContext;
    key.wParam = *slot == 1 ? FanyImeProtocol::ShiftSelectSecondCandidate
                            : FanyImeProtocol::ShiftSelectThirdCandidate;
    key.focusGeneration = _deferredKeyFocusGeneration;
    key.queuedAtMs = GetTickCount64();
    key.foregroundWindow = GetForegroundWindow();
    pContext->AddRef();
    _deferredKeyDowns.push_back(key);
    // 前序键可能先上屏或产生候选，后续键也必须等这次选择或切换完成再分类。
    _EnsureDeferredKeyProjection();
    _deferredKeyClassificationPending = true;
    _ScheduleDeferredKeyDownDrain();
    if (_localSessionResetPending.load(std::memory_order_acquire))
        _RequestLocalSessionReset(pContext, _localSessionResetToken.load(std::memory_order_acquire));
    return true;
}

bool CMetasequoiaIME::_ResolveDeferredShiftTap(uint64_t replayToken)
{
    const DeferredKeyDown captured = _deferredKeyInFlight;
    ITfContext *context = captured.context;
    context->AddRef();
    const auto hotkeys = FanyUtils::ReadConfiguredSwitchLanguageHotkeys();
    const bool enabled = _pCompositionProcessorEngine && _pThreadMgr;
    // 键盘停用、空上下文或安全模式只禁止候选选词，仍保留单按 Shift 切换中英文。
    const bool selectionAllowed = enabled && hotkeys.shift_select_candidates &&
                                  !_IsKeyboardDisabled() && !_IsSecureMode();
    const bool ownerCurrent = _IsDeferredKeyOwnerCurrent(context, captured.focusGeneration,
                                                         captured.foregroundWindow, true);
    context->Release();
    if (!_IsDeferredKeyReplayCurrent(replayToken, captured.focusGeneration, captured.context))
        return false;
    if (!ownerCurrent || !enabled)
    {
        _CompleteDeferredKeyReplay(replayToken);
        return false;
    }
    if (_localSessionResetPending.load(std::memory_order_acquire))
    {
        _RetryDeferredKeyReplay(replayToken);
        return false;
    }

    const auto slot = msime::windows::shift_candidate_request_slot(static_cast<UINT>(captured.wParam));
    if (!slot)
    {
        _CompleteDeferredKeyReplay(replayToken);
        return false;
    }
    const bool canSelect = selectionAllowed && !_serverUnavailableFallbackActive &&
                           SupportsShiftCandidateSelection() &&
                           _pCompositionProcessorEngine->GetIMEMode(_pThreadMgr, _tfClientId) != FALSE;
    if (!_IsDeferredKeyReplayCurrent(replayToken, captured.focusGeneration, captured.context))
        return false;
    std::size_t count = _PredictionRows();
    if (canSelect && count == 0 && _candidateMode != CANDIDATE_NONE)
    {
        std::string view, error;
        msime::tsf::EngineResult state;
        auto *host = _pCompositionProcessorEngine->GetHostEngineAdapter();
        if (host && host->valid())
        {
            if (!host->view(&view, &error) ||
                !msime::tsf::EngineSessionAdapter::parse_result(view, &state, &error))
            {
                _CompleteDeferredKeyReplay(replayToken);
                return false;
            }
            for (const auto &candidate : state.view.candidates)
                count += msime::windows::candidate_source_is_visible(candidate.source) ? 1u : 0u;
        }
        else if (_pCandidateListUIPresenter && Global::IsUiLessMode())
        {
            count += _pCandidateListUIPresenter->_GetCount();
        }
        else
        {
            // 没有本地候选页时，最小镜像只说明有组字，实际位置交给 Server 校验。
            count = *slot + 1;
        }
    }
    auto &key = _deferredKeyInFlight;
    switch (msime::windows::shift_tap_action(canSelect, hotkeys.shift, count, *slot))
    {
    case msime::windows::ShiftTapAction::SelectCandidate:
        key.kind = DeferredKeyDown::Kind::KeyDown;
        key.keyState.Category = CATEGORY_CANDIDATE;
        key.keyState.Function = _IsPredictionVisible() ? FUNCTION_PREDICTION_SELECT : FUNCTION_SELECT_BY_NUMBER;
        break;
    case msime::windows::ShiftTapAction::ToggleLanguage:
        key.kind = DeferredKeyDown::Kind::PreservedKey;
        key.preservedKey = Global::MetasequoiaIMEGuidImeModePreserveKey;
        break;
    case msime::windows::ShiftTapAction::Ignore:
        _CompleteDeferredKeyReplay(replayToken);
        return false;
    }
    return true;
}
