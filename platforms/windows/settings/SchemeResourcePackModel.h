#pragma once

#include "SentencePackModel.h"
#include <array>
#include <string_view>
#include <vector>

namespace msime::settings::scheme_resource {

struct Pack {
  std::wstring_view id;
  std::wstring_view title;
  std::array<std::wstring_view, 3> files;
};

inline constexpr std::array<Pack, 3> packs{{
    {L"wubi", L"五笔码表", {L"msime-wubi.db", L"", L""}},
    {L"japanese", L"日文词典", {L"msime-japanese.dat", L"msime-mozc_dictionary_oss_README.txt", L"msime-mozc_LICENSE.txt"}},
    {L"language-dictionaries", L"语言词库", {L"msime-cantonese.db", L"msime-zhuyin.db", L"msime-stroke.db"}},
}};

constexpr Pack const *find(std::wstring_view id) {
  for (auto const &pack : packs)
    if (pack.id == id) return &pack;
  return nullptr;
}

constexpr Pack const *for_scheme(std::wstring_view scheme) {
  if (scheme == L"wubi" || scheme == L"japanese") return find(scheme);
  if (scheme == L"cantonese" || scheme == L"zhuyin" || scheme == L"stroke")
    return find(L"language-dictionaries");
  return nullptr;
}

// 资源包状态（`msime_client_resource_packs` 读回、`with_bundled_resources` 补上「bundled」后的 `state`）是否已经可用：装好的和随包的都算，"missing"、"outdated" 都不算。
constexpr bool available(std::wstring_view state) {
  return state == L"installed" || state == L"bundled";
}

// 启动设置应用、或在设置里改了方案之后，已保存的方案需要、本版本也提供、但本机还不可用的词库，按这个顺序在后台安装，与桌面 `desktop_resource_packs.rs` 的 `needed_packs` 规则相同：当前方案是日文时要日文词典；当前方案或记住的中文方案（`last_chinese_scheme`）是五笔时要五笔码表，是粤拼、注音、笔画时要语言词库。临时日语（R 模式）和日文混输不改 `scheme`，不会走到这里：它们是没选日文方案的人顺手打几个日文，不该替他们下载 60 多 MiB 的词典。`offers` 判断本版本是否提供某个方案（版本表 `input_schemes`），`state` 给出某个资源包读回的状态。
template <typename Offers, typename State>
std::vector<std::wstring_view> packs_to_fill(std::wstring_view scheme,
                                             std::wstring_view last_chinese_scheme,
                                             Offers offers, State state) {
  std::vector<std::wstring_view> needed;
  const auto add = [&](std::wstring_view wanted) {
    if (!offers(wanted)) return;
    const auto *pack = for_scheme(wanted);
    if (!pack || available(state(pack->id))) return;
    for (auto const id : needed)
      if (id == pack->id) return;
    needed.push_back(pack->id);
  };
  add(scheme);
  // 记住的中文方案只用来补五笔码表和语言词库；它按理不会是日文，读到坏值时也不据此下载日文词典。
  if (last_chinese_scheme != L"japanese") add(last_chinese_scheme);
  return needed;
}

// 设置窗口换上一份重新读到的设置文档（窗口重新激活、账号页应用云端设置、导入设置文件）后，是否要重新补齐方案词库：`packs_to_fill` 只看 `scheme` 和 `last_chinese_scheme`，两项都没变就不用再读一次资源包状态。之前没读到过文档（`was_loaded` 为假）时一律要补，窗口打开时那次补齐还没有文档可依据。
constexpr bool scheme_selection_changed(bool was_loaded,
                                        std::wstring_view old_scheme,
                                        std::wstring_view old_last_chinese_scheme,
                                        std::wstring_view new_scheme,
                                        std::wstring_view new_last_chinese_scheme) {
  return !was_loaded || old_scheme != new_scheme ||
         old_last_chinese_scheme != new_last_chinese_scheme;
}

// 只把完整随包的一组视为内置；不把一个旧文件当成整组可用。
template <typename Exists>
bool bundled(Pack const &pack, Exists exists) {
  for (auto const name : pack.files)
    if (!name.empty() && !exists(name)) return false;
  return true;
}

constexpr sentence_pack::RowView row_view(
    std::wstring_view pack, sentence_pack::Knowledge knowledge, std::wstring_view state,
    bool installing, bool importing, bool removing, bool update_available) {
  auto view = sentence_pack::row_view(knowledge, state, installing, importing, removing, update_available);
  if (!find(pack)) return view;
  if (installing) view.subtitle = importing ? L"正在导入和校验词库…" : L"正在下载和校验词库…";
  else if (removing) view.subtitle = L"正在删除词库…";
  else if (knowledge == sentence_pack::Knowledge::unknown) view.subtitle = L"正在读取词库状态…";
  else if (knowledge == sentence_pack::Knowledge::failed) view.subtitle = L"无法读取词库状态，请重试。";
  else if (state == L"bundled") {
    view = {};
    view.subtitle = L"随安装包提供。";
  } else if (state == L"missing") view.subtitle = L"词库尚未安装，下载后切换一次输入框生效。";
  return view;
}

} // namespace msime::settings::scheme_resource
