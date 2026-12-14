#pragma once
#include "EngineCandidateIdentity.h"
#include "../../../shared/contracts/uiless_selection.h"
#include <variant>

namespace msime::tsf {
using UiLessCandidateSelection = std::variant<EngineCandidateIdentity, FanyImeUiLessSelection::Request>;
}
