#pragma once

#include "QuanpinAutocorrectModel.h"
#include <optional>
#include <winrt/Windows.Data.Json.h>
#include <winrt/Windows.Foundation.Collections.h>

namespace msime::settings::quanpin_autocorrect {

using winrt::Windows::Data::Json::IJsonValue;
using winrt::Windows::Data::Json::JsonObject;
using winrt::Windows::Data::Json::JsonValue;
using winrt::Windows::Data::Json::JsonValueType;

inline JsonObject query(IJsonValue const& current, const char* edit_key = nullptr, bool enabled = false) {
  try {
    JsonObject input;
    input.SetNamedValue(L"quanpin", current && current.ValueType() == JsonValueType::Object
        ? current : JsonObject{}.as<IJsonValue>());
    if (edit_key) {
      JsonObject edit;
      edit.SetNamedValue(L"key", JsonValue::CreateStringValue(winrt::to_hstring(edit_key)));
      edit.SetNamedValue(L"enabled", JsonValue::CreateBooleanValue(enabled));
      input.SetNamedValue(L"edit", edit);
    }
    auto raw = request(winrt::to_string(input.Stringify()));
    if (!raw) return nullptr;
    auto response = JsonObject::Parse(winrt::to_hstring(raw.get()));
    if (response.GetNamedBoolean(L"ok", false))
      return response.GetNamedObject(L"value");
  } catch (winrt::hresult_error const&) {
  }
  return nullptr;
}

inline std::optional<bool> effective_value(JsonObject const& values, const char* key) {
  const auto name = winrt::to_hstring(key);
  if (!values || !values.HasKey(name)) return std::nullopt;
  auto value = values.Lookup(name);
  return value.ValueType() == JsonValueType::Boolean ? std::optional<bool>(value.GetBoolean()) : std::nullopt;
}

} // namespace msime::settings::quanpin_autocorrect
