#include "../../settings/SchemeResourcePackModel.h"
#include <cassert>
#include <set>
#include <string_view>
#include <vector>

namespace sr = msime::settings::scheme_resource;
namespace sp = msime::settings::sentence_pack;

int main() {
  // 瘦包的五笔和语言方案都有安装入口；只依赖核心词库的方案不额外下载。
  assert(sr::for_scheme(L"wubi")->id == L"wubi");
  assert(sr::for_scheme(L"japanese")->id == L"japanese");
  for (auto scheme : {L"cantonese", L"zhuyin", L"stroke"})
    assert(sr::for_scheme(scheme)->id == L"language-dictionaries");
  for (auto scheme : {L"quanpin", L"shuangpin", L"korean", L"vietnamese", L"tibetan", L"future"})
    assert(!sr::for_scheme(scheme));

  std::set<std::wstring_view> files;
  const auto exists = [&files](std::wstring_view name) { return files.count(name) > 0; };
  assert(!sr::bundled(*sr::find(L"wubi"), exists));
  files.insert(L"msime-wubi.db");
  assert(sr::bundled(*sr::find(L"wubi"), exists));
  files.insert(L"msime-japanese.dat");
  assert(!sr::bundled(*sr::find(L"japanese"), exists));
  files.insert(L"msime-mozc_dictionary_oss_README.txt");
  files.insert(L"msime-mozc_LICENSE.txt");
  assert(sr::bundled(*sr::find(L"japanese"), exists));

  // 已读状态决定可用动作；读取失败不能误给下载，内置码表不能删。
  for (auto const &pack : sr::packs) {
    auto view = sr::row_view(pack.id, sp::Knowledge::known, L"missing", false, false, false, false);
    assert(view.install_label == L"下载" && !view.remove);
    assert(view.subtitle.find(L"词库尚未安装") != std::wstring_view::npos);
    view = sr::row_view(pack.id, sp::Knowledge::failed, L"missing", false, false, false, false);
    assert(view.retry && view.install_label.empty());
    view = sr::row_view(pack.id, sp::Knowledge::unknown, L"installed", false, false, false, false);
    assert(view.install_label.empty() && !view.remove);
    view = sr::row_view(pack.id, sp::Knowledge::known, L"bundled", false, false, false, false);
    assert(view.subtitle == L"随安装包提供。" && view.install_label.empty() && !view.remove);
    view = sr::row_view(pack.id, sp::Knowledge::known, L"installed", false, false, false, false);
    assert(view.remove && view.install_label.empty());
    view = sr::row_view(pack.id, sp::Knowledge::known, L"missing", true, false, false, false);
    assert(view.cancel && view.subtitle == L"正在下载和校验词库…");
  }
  assert(sr::row_view(L"settled-model", sp::Knowledge::known, L"missing", false, false, false, false).subtitle ==
         sp::row_view(sp::Knowledge::known, L"missing", false, false, false, false).subtitle);

  // 启动或改方案后自动补齐的词库，与桌面 needed_packs 相同（#12011）。
  assert(sr::available(L"installed") && sr::available(L"bundled"));
  assert(!sr::available(L"missing") && !sr::available(L"outdated"));
  const auto offers_all = [](std::wstring_view) { return true; };
  const auto nothing = [](std::wstring_view) { return std::wstring_view(L"missing"); };
  using Ids = std::vector<std::wstring_view>;
  // 日文方案装日文词典；Full 瘦包没带它，0.5.0 起用户选了日文却打不出汉字。
  assert(sr::packs_to_fill(L"japanese", L"quanpin", offers_all, nothing) == Ids{L"japanese"});
  // 五笔方案、或从五笔切到日文等语言后记住的中文方案是五笔，都装五笔码表。
  assert(sr::packs_to_fill(L"wubi", L"wubi", offers_all, nothing) == Ids{L"wubi"});
  assert(sr::packs_to_fill(L"quanpin", L"wubi", offers_all, nothing) == Ids{L"wubi"});
  assert((sr::packs_to_fill(L"japanese", L"wubi", offers_all, nothing) == Ids{L"japanese", L"wubi"}));
  assert(sr::packs_to_fill(L"korean", L"cantonese", offers_all, nothing) == Ids{L"language-dictionaries"});
  // 全拼、双拼只用核心词库。临时日语（R 模式）和日文混输只改 local_modes、mixed_input，不改 scheme，不下载日文词典。
  assert(sr::packs_to_fill(L"quanpin", L"quanpin", offers_all, nothing).empty());
  assert(sr::packs_to_fill(L"shuangpin", L"", offers_all, nothing).empty());
  assert(sr::packs_to_fill(L"quanpin", L"japanese", offers_all, nothing).empty());
  // 已装好、随包的不再装；过期的照样补。
  const auto states = [](std::wstring_view id) {
    return std::wstring_view(id == L"japanese" ? L"installed" : id == L"wubi" ? L"bundled" : L"outdated");
  };
  assert(sr::packs_to_fill(L"japanese", L"wubi", offers_all, states).empty());
  assert(sr::packs_to_fill(L"zhuyin", L"", offers_all, states) == Ids{L"language-dictionaries"});
  // 本版本不提供的方案（比如文档从别的版本同步过来）不下载。
  const auto pinyin_only = [](std::wstring_view scheme) { return scheme == L"quanpin" || scheme == L"shuangpin"; };
  assert(sr::packs_to_fill(L"japanese", L"wubi", pinyin_only, nothing).empty());

  // 重新读到的设置文档（应用云端设置、导入设置文件、重新激活窗口）换了方案或记住的中文方案时才重新补齐。
  assert(sr::scheme_selection_changed(true, L"quanpin", L"", L"japanese", L"quanpin"));
  assert(sr::scheme_selection_changed(true, L"japanese", L"quanpin", L"japanese", L"wubi"));
  assert(sr::scheme_selection_changed(false, L"quanpin", L"", L"quanpin", L""));
  assert(!sr::scheme_selection_changed(true, L"japanese", L"wubi", L"japanese", L"wubi"));

  // 临时日语缺日文词典时就地说明并给下载（#12010）；没读回、读失败、已装、随包时不提示，正在下载时只说进度。
  auto hint = sr::temporary_japanese_hint(sp::Knowledge::known, L"missing", false);
  assert(hint.download && hint.text.find(L"需要日文词典") != std::wstring_view::npos);
  assert(sr::temporary_japanese_hint(sp::Knowledge::known, L"outdated", false).download);
  for (auto state : {L"installed", L"bundled"})
    assert(sr::temporary_japanese_hint(sp::Knowledge::known, state, false).text.empty());
  for (auto knowledge : {sp::Knowledge::unknown, sp::Knowledge::failed}) {
    hint = sr::temporary_japanese_hint(knowledge, L"missing", false);
    assert(hint.text.empty() && !hint.download);
  }
  hint = sr::temporary_japanese_hint(sp::Knowledge::known, L"missing", true);
  assert(!hint.download && hint.text == L"正在下载和校验日文词典…");
}
