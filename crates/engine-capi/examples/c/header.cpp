// 编译整个正式头文件，避免新增声明首次进入引用图时留下 C/C++ 名称冲突。
#include <msime_engine.h>
#include <type_traits>

static_assert(std::is_standard_layout_v<msime_engine_str>);
static_assert(std::is_standard_layout_v<msime_engine_candidate>);
