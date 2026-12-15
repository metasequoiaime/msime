#pragma once
#include "CandidateHanFont.h"
#include "../../common/Windows7EmojiFont.h"
#include <dwrite_2.h>
#include <wrl/client.h>

namespace msime::windows {
// DeviceResources caches formats independently of fallback. Set it explicitly
// for both measurement and drawing, including null to restore system fallback.
inline void set_candidate_font_fallback(IDWriteTextFormat *format,
                                        IDWriteFontFallback *fallback) {
  if (!format)
    return;
  Microsoft::WRL::ComPtr<IDWriteTextFormat1> typed;
  if (SUCCEEDED(format->QueryInterface(IID_PPV_ARGS(&typed))) && typed)
    typed->SetFontFallback(fallback);
}

inline HRESULT create_candidate_text_layout(
    IDWriteFactory *factory, const wchar_t *text, UINT32 length, IDWriteTextFormat *format,
    float width, float height, const wchar_t *han_family, IDWriteTextLayout **layout) {
  auto status = compat::CreateTextLayoutWithWindows7Emoji(
      factory, text, length, format, width, height, layout);
  if (SUCCEEDED(status) && han_family) {
    for_each_candidate_han_run(std::wstring_view{text, length}, [&](size_t start, size_t count) {
      if (SUCCEEDED(status))
        status = (*layout)->SetFontFamilyName(
            han_family, {static_cast<UINT32>(start), static_cast<UINT32>(count)});
    });
  }
  return status;
}

inline void draw_candidate_text(
    IDWriteFactory *factory, ID2D1RenderTarget *target, const wchar_t *text, UINT32 length,
    IDWriteTextFormat *format, const D2D1_RECT_F &box, ID2D1Brush *brush,
    const wchar_t *han_family, D2D1_DRAW_TEXT_OPTIONS options = D2D1_DRAW_TEXT_OPTIONS_NONE) {
  if (han_family && candidate_text_has_han(std::wstring_view{text, length})) {
    Microsoft::WRL::ComPtr<IDWriteTextLayout> layout;
    if (SUCCEEDED(create_candidate_text_layout(
            factory, text, length, format, box.right - box.left, box.bottom - box.top,
            han_family, layout.GetAddressOf()))) {
      target->DrawTextLayout(D2D1_POINT_2F{box.left, box.top}, layout.Get(), brush,
                             compat::enable_color_font(options));
      return;
    }
  }
  compat::DrawTextWithWindows7Emoji(factory, target, text, length, format, box, brush, options);
}
} // namespace msime::windows
