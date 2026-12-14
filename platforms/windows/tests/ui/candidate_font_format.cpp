#include "../../src/candidate/CandidateFontFormat.h"
#include <cassert>

int main() {
  using Microsoft::WRL::ComPtr;
  using msime::windows::set_candidate_font_fallback;
  ComPtr<IDWriteFactory2> factory;
  assert(SUCCEEDED(DWriteCreateFactory(
      DWRITE_FACTORY_TYPE_SHARED, __uuidof(IDWriteFactory2),
      reinterpret_cast<IUnknown **>(factory.GetAddressOf()))));
  ComPtr<IDWriteTextFormat> format;
  assert(SUCCEEDED(factory->CreateTextFormat(
      L"Segoe UI", nullptr, DWRITE_FONT_WEIGHT_NORMAL, DWRITE_FONT_STYLE_NORMAL,
      DWRITE_FONT_STRETCH_NORMAL, 18.0f, L"en-us", &format)));
  ComPtr<IDWriteTextFormat1> typed;
  assert(SUCCEEDED(format.As(&typed)));
  ComPtr<IDWriteFontFallbackBuilder> builder;
  assert(SUCCEEDED(factory->CreateFontFallbackBuilder(&builder)));
  ComPtr<IDWriteFontFallback> fallback;
  assert(SUCCEEDED(builder->CreateFontFallback(&fallback)));
  set_candidate_font_fallback(nullptr, fallback.Get());
  set_candidate_font_fallback(format.Get(), fallback.Get());
  ComPtr<IDWriteFontFallback> actual;
  assert(SUCCEEDED(typed->GetFontFallback(&actual)));
  assert(actual.Get() == fallback.Get());
  // Layout must inherit the chain even before any drawing has occurred.
  ComPtr<IDWriteTextLayout> layout;
  assert(SUCCEEDED(factory->CreateTextLayout(L"Sample", 6, format.Get(), 500,
                                             100, &layout)));
  ComPtr<IDWriteTextLayout2> layout2;
  assert(SUCCEEDED(layout.As(&layout2)));
  actual.Reset();
  assert(SUCCEEDED(layout2->GetFontFallback(&actual)));
  assert(actual.Get() == fallback.Get());
  // A reused cached format must not keep an earlier custom chain.
  set_candidate_font_fallback(format.Get(), nullptr);
  actual.Reset();
  assert(SUCCEEDED(typed->GetFontFallback(&actual)));
  assert(!actual);

  // 两个 UTF-16 码元的扩展汉字必须整字设字体，英文与表情保留原格式。
  const std::wstring mixed = L"A\u5b57\U00020000\U0001f600" L"B";
  constexpr wchar_t english[] = L"Microsoft YaHei";
  constexpr wchar_t han[] = L"SimSun";
  assert(SUCCEEDED(factory->CreateTextFormat(
      english, nullptr, DWRITE_FONT_WEIGHT_NORMAL, DWRITE_FONT_STYLE_NORMAL,
      DWRITE_FONT_STRETCH_NORMAL, 18.0f, L"en-us", format.ReleaseAndGetAddressOf())));
  assert(SUCCEEDED(msime::windows::create_candidate_text_layout(
      factory.Get(), mixed.c_str(), static_cast<UINT32>(mixed.size()), format.Get(),
      500, 100, han, layout.ReleaseAndGetAddressOf())));
  const auto family = [&](UINT32 offset) {
    UINT32 length = 0;
    assert(SUCCEEDED(layout->GetFontFamilyNameLength(offset, &length)));
    std::wstring value(length + 1, L'\0');
    assert(SUCCEEDED(layout->GetFontFamilyName(offset, value.data(), length + 1)));
    value.resize(length);
    return value;
  };
  assert(family(0) == english && family(1) == han && family(2) == han && family(3) == han);
  assert(family(4) == english && family(5) == english && family(6) == english);
  assert(SUCCEEDED(msime::windows::create_candidate_text_layout(
      factory.Get(), mixed.c_str(), static_cast<UINT32>(mixed.size()), format.Get(),
      500, 100, nullptr, layout.ReleaseAndGetAddressOf())));
  assert(family(1) == english && family(3) == english);
}
