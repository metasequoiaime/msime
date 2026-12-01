#pragma once

#include <array>
#include <cstddef>
#include <string_view>

namespace msime::add_word {

// 添加词条窗口的「种类」下拉项，顺序即下拉框里的顺序；id 是个人词库 edit 动作的 kind。
struct Kind {
  const char *id;
  const char *title;
};
inline constexpr std::array<Kind, 6> kKinds{{{"pinyin", "拼音"},
                                             {"wubi", "五笔86"},
                                             {"wubi98", "五笔98"},
                                             {"wubixsj", "新世纪五笔"},
                                             {"english", "英文"},
                                             {"cantonese", "粤拼"}}};

// 共享层建议的种类在下拉框里的位置；不认识的种类落到拼音。
inline std::size_t kind_index(std::string_view id) {
  for (std::size_t index = 0; index < kKinds.size(); ++index)
    if (id == kKinds[index].id) return index;
  return 0;
}

// 与 Windows 词库页的新增对话框相同的默认权重和共享层接受的权重范围。
inline constexpr double kDefaultWeight = 10;
inline constexpr double kMinimumWeight = 1;
inline constexpr double kMaximumWeight = 100000000;

// msime_client_settings_dictionary 的失败码换成窗口里的一句话；编码不合规按种类说明格式，用语与共享设置页一致。
inline const char *error_message(std::string_view code, std::string_view kind) {
  if (code == "dictionary_busy") return "词库正在被输入法占用，请稍后重试。";
  if (code == "dictionary_invalid_entry") {
    if (kind == "pinyin") return "拼音必须由完整音节组成，音节数需与汉字数一致，例如“你好”填 nihao 或 ni'hao。";
    if (kind == "wubi" || kind == "wubi98" || kind == "wubixsj") return "五笔编码须为 1 到 4 个字母。";
    if (kind == "english") return "英文编码只能包含字母、连字符和撇号。";
    if (kind == "cantonese") return "粤语编码要写成不带声调的粤拼，每个字一个音节、用空格分开，音节数需与字数一致，例如“你好”填 nei hou。";
    return "编码格式不正确。";
  }
  if (code == "dictionary_invalid_word") return "词条为空、过长或含控制字符，或权重超出 1 到 100000000 的范围。";
  if (code == "dictionary_pinyin_unavailable") return "拼音表不可用，无法校验这条词的读音。";
  if (code == "dictionary_bundled_readonly") return "内置词条只能调整权重或删除，不能修改编码和词。";
  if (code == "dictionary_unavailable") return "无法打开用户词库，请检查输入法是否正在运行。";
  return "添加失败，请重试。";
}

}  // namespace msime::add_word
