#include "Private.h"
#include "Globals.h"
#include "MetasequoiaIME.h"
#include "EditSession.h"
#include "FanyUtils.h"
#include "Ipc.h"
#include "../HostConfiguration.h"
#include "../../common/InputSchemeTraits.h"
#include "../../common/SelectionWordRequest.h"
#include "SelectionWordShortcutPolicy.h"

#include <string>

// 选中文字造词（#11949）：没有组字时按下 `keybindings.add_selected_word`，读应用的选区，经 Aux 管道交给 Server，由 Server 打开设置窗口的「新增词条」。
namespace {
// 解码过的快捷键按偏好修订号缓存：TSF 每个线程一个 STA，按键都在本线程上，不必加锁。
const msime::host_api::ToggleHotkeyChord &SelectionWordChord()
{
    struct Cache
    {
        const msime::tsf::HostConfiguration *configuration = nullptr;
        std::uint64_t revision = 0;
        msime::host_api::ToggleHotkeyChord chord;
    };
    static thread_local Cache cache;
    static const msime::host_api::ToggleHotkeyChord unbound;
    const auto configuration = msime::tsf::cached_host_configuration();
    if (!configuration || !configuration->preferences.is_object())
    {
        return unbound;
    }
    if (cache.configuration != configuration.get() || cache.revision != configuration->revision)
    {
        cache.configuration = configuration.get();
        cache.revision = configuration->revision;
        cache.chord = msime::host_api::decode_toggle_hotkey(configuration->preferences, "add_selected_word");
    }
    return cache.chord;
}

bool Pressed(int key)
{
    return (GetKeyState(key) & 0x8000) != 0;
}

HRESULT ReadRangeText(ITfRange *range, TfEditCookie ec, WCHAR *text, ULONG length, ULONG *fetched)
{
#ifdef __MINGW32__
    return range->GetText(ec, 0, text, length, fetched);
#else
    // 与 Composition.cpp 的 SafeRangeGetText 相同：个别宿主的文本存储读选区时会抛结构化异常，读不到就当没选中。
    __try
    {
        return range->GetText(ec, 0, text, length, fetched);
    }
    __except (EXCEPTION_EXECUTE_HANDLER)
    {
        *fetched = 0;
        return E_FAIL;
    }
#endif
}

class CSelectionWordEditSession final : public CEditSessionBase
{
  public:
    CSelectionWordEditSession(_In_ CMetasequoiaIME *service, _In_ ITfContext *context, std::wstring scheme)
        : CEditSessionBase(service, context), _scheme(std::move(scheme))
    {
    }

    STDMETHODIMP DoEditSession(TfEditCookie ec) override
    {
        // 多读一个单元：读满说明选区比能交出去的长，不送截断的半个词。
        WCHAR buffer[msime::windows::selection_word::max_text_units + 1] = {};
        ULONG fetched = 0;
        TF_SELECTION selection = {};
        ULONG count = 0;
        if (SUCCEEDED(_pContext->GetSelection(ec, TF_DEFAULT_SELECTION, 1, &selection, &count)) && count == 1 &&
            selection.range != nullptr)
        {
            BOOL empty = TRUE;
            if (SUCCEEDED(selection.range->IsEmpty(ec, &empty)) && !empty &&
                FAILED(ReadRangeText(selection.range, ec, buffer, ARRAYSIZE(buffer), &fetched)))
            {
                fetched = 0;
            }
            selection.range->Release();
        }
        std::wstring text;
        if (fetched <= msime::windows::selection_word::max_text_units)
        {
            text.assign(buffer, fetched);
        }
        // 读不到选区（终端、只暴露光标的文本存储）时照样发空文字，设置窗口打开空白的新增词条，按下快捷键总有回应。不读剪贴板，也不替应用按 Ctrl+C。
        SendToAuxNamedpipe(msime::windows::selection_word::aux_message(_scheme, text), false);
        return S_OK;
    }

  private:
    std::wstring _scheme;
};
} // namespace

bool CMetasequoiaIME::_MatchSelectionWordShortcut(WPARAM wParam)
{
    msime::tsf::selection_word::KeyState state;
    state.ctrl = Pressed(VK_CONTROL);
    state.alt = Pressed(VK_MENU);
    state.shift = Pressed(VK_SHIFT);
    state.win = Pressed(VK_LWIN) || Pressed(VK_RWIN);
    if (!msime::tsf::selection_word::may_match(state))
    {
        return false;
    }
    state.composing = _IsComposing() != FALSE || _candidateMode != CANDIDATE_NONE || _HasDeferredKeyBarrier();
    state.keyboard_disabled = _IsKeyboardDisabled() != FALSE;
    const auto &chord = SelectionWordChord();
    const auto virtualKey = static_cast<unsigned>(LOWORD(wParam));
    if (!msime::tsf::selection_word::matches(chord, virtualKey, state))
    {
        return false;
    }
    // AltGr 读作 Ctrl+Alt：这个组合在当前布局上按出字符时是打字，交给按键分类照常处理，不认成快捷键。
    if (msime::tsf::selection_word::needs_layout_character(state))
    {
        state.layout_character = ConvertVKey(virtualKey);
        return msime::tsf::selection_word::matches(chord, virtualKey, state);
    }
    return true;
}

void CMetasequoiaIME::_RequestSelectionWord(_In_ ITfContext *pContext)
{
    if (pContext == nullptr)
    {
        return;
    }
    const auto scheme = std::string(msime::windows::scheme::scheme_name(FanyUtils::ReadConfiguredRunningScheme()));
    auto *session = new (std::nothrow)
        CSelectionWordEditSession(this, pContext, std::wstring(scheme.begin(), scheme.end()));
    if (session == nullptr)
    {
        return;
    }
    HRESULT sessionHr = E_FAIL;
    pContext->RequestEditSession(_tfClientId, session, TF_ES_ASYNCDONTCARE | TF_ES_READ, &sessionHr);
    session->Release();
}
