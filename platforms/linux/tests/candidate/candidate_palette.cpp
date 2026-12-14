#include "../src/candidates/CandidateColors.h"
#include "../src/candidates/CandidatePalette.h"
#include "../src/candidates/EmptyCandidatePreedit.h"

#include <algorithm>
#include <cassert>
#include <cmath>

int main() {
  using Json = nlohmann::json;
  namespace host = msime::linux_host;

  // The native tokens are the design's Adwaita ones (tok('linux')): the translucent ink is composited over the surface because both frontends paint opaque colours.
  const auto light = host::candidate_native_palette(false);
  assert(light.surface == 0xFFFFFFu && light.text == 0x2E2E2Eu && light.number == 0x737373u);
  assert(light.accent == 0x1C71D8u && light.border == 0xE5E5E5u);
  assert(light.selected == 0x1A5FB4u && light.selected_text == 0xFFFFFFu && light.selected_number == 0xDDE7F4u);
  const auto dark = host::candidate_native_palette(true);
  assert(dark.surface == 0x303030u && dark.text == 0xFFFFFFu && dark.number == 0xA2A2A2u);
  assert(dark.accent == 0x78AEEDu && dark.border == 0x404040u);
  assert(dark.selected == 0x1A5FB4u && dark.selected_text == 0xFFFFFFu && dark.selected_number == 0xDDE7F4u);
  // 默认选中行的候选文字和序号对选中底色都到 WCAG AA 的 4.5:1；选中行没有皮肤释义色时释义画序号色，读音和释义同色，所以它们也到 4.5:1。GNOME 强调色 #3584E4 上的白字只有约 3.8:1，所以选中底不用它。
  const auto luminance = [](std::uint32_t rgb) {
    const auto linear = [](double channel) {
      return channel <= 0.04045 ? channel / 12.92 : std::pow((channel + 0.055) / 1.055, 2.4);
    };
    return 0.2126 * linear(((rgb >> 16) & 255) / 255.0) + 0.7152 * linear(((rgb >> 8) & 255) / 255.0) +
           0.0722 * linear((rgb & 255) / 255.0);
  };
  const auto contrast = [&](std::uint32_t a, std::uint32_t b) {
    const double x = luminance(a), y = luminance(b);
    return (std::max(x, y) + 0.05) / (std::min(x, y) + 0.05);
  };
  assert(contrast(0xFFFFFFu, host::kLinuxAccent) < 4.5);
  for (const auto &native : {light, dark}) {
    assert(native.selected == host::kLinuxSelection);
    assert(contrast(native.selected_text, native.selected) >= 4.5);
    assert(contrast(native.selected_number, native.selected) >= 4.5);
  }

  // "follow" takes the mode preference, as Windows resolves theme_cand against theme_mode: only "system" consults the desktop appearance, and an explicit candidate mode wins over both.
  using host::candidate_dark_theme;
  assert(!candidate_dark_theme(Json{{"candidate_theme", "follow"}}, false));
  assert(candidate_dark_theme(Json::object(), true));
  assert(!candidate_dark_theme(Json{{"theme", "light"}, {"candidate_theme", "follow"}}, true));
  assert(candidate_dark_theme(Json{{"theme", "dark"}, {"candidate_theme", "follow"}}, false));
  assert(candidate_dark_theme(Json{{"theme", "light"}, {"candidate_theme", "dark"}}, false));
  assert(!candidate_dark_theme(Json{{"theme", "dark"}, {"candidate_theme", "light"}}, true));

  // 浮动界面（模式角标）一律跟随颜色模式：存下的 toolbar_theme 被忽略，只看全局的 `theme`，它的默认值 "system" 跟随桌面；候选窗的明暗不参与。
  using host::surface_dark_theme;
  assert(!surface_dark_theme(Json{{"toolbar_theme", "dark"}, {"candidate_theme", "dark"}, {"theme", "light"}}, true));
  assert(surface_dark_theme(Json{{"toolbar_theme", "light"}, {"theme", "dark"}}, false));
  assert(surface_dark_theme(Json{{"toolbar_theme", "light"}, {"theme", "system"}}, true));
  assert(!surface_dark_theme(Json{{"toolbar_theme", "dark"}, {"theme", "system"}}, false));
  assert(!surface_dark_theme(Json{{"candidate_theme", "dark"}}, false));
  assert(surface_dark_theme(Json::object(), true));

  // 运行时选项里的 preferences 可能是 null、数组或数字（runtime-options.json 被手工改过，或写入被截断）。
  // 两个宿主共用的入口必须照一份空文档处理：跟随系统明暗、默认纵向布局、解析成 system，而不是抛 nlohmann 的 type_error。
  for (const auto &document : {Json(nullptr), Json::array({Json("paper")}), Json(7)}) {
    assert(candidate_dark_theme(document, true) && !candidate_dark_theme(document, false));
    assert(surface_dark_theme(document, true));
    assert(!surface_dark_theme(document, false));
    assert(host::candidate_layout_id(document) == "vertical");
    assert(host::candidate_theme_request(document, false, Json::object()) ==
           Json::parse(R"({"dark":false,"global_theme":"system","layout":"vertical"})"));
  }
  // A document can still be an object while individual mode/layout fields have the wrong type.
  // Treat those fields as absent so a damaged runtime option cannot interrupt candidate rendering.
  assert(candidate_dark_theme(Json{{"candidate_theme", 7}, {"theme", "dark"}}, false));
  assert(candidate_dark_theme(Json{{"theme", Json::array()}}, true));
  assert(!surface_dark_theme(Json{{"toolbar_theme", 7}, {"theme", "light"}}, true));
  assert(surface_dark_theme(Json{{"theme", nullptr}}, true));
  assert(host::candidate_layout_id(Json{{"candidate_layout", 7}}) == "vertical");
  assert(host::candidate_layout_id(Json{{"candidate_layout", "horizontal"}}) == "horizontal");

  // Its palette is the resolved card: surface, text and accent, and the outline only when the theme draws one.
  const auto native_floating = host::floating_surface_colors(host::candidate_theme_colors(Json::object(), true));
  assert(native_floating.surface == dark.surface && native_floating.text == dark.text);
  assert(native_floating.accent == dark.accent && native_floating.border == dark.border);
  const auto borderless = host::floating_surface_colors(host::candidate_theme_colors(
      Json{{"candidate", {{"surface", "#102030"}, {"text", "#F0F0F0"}, {"accent", "#FF8800"}, {"border", "#00000000"}}}},
      false));
  assert(borderless.surface == 0x102030u && borderless.text == 0xF0F0F0u && borderless.accent == 0xFF8800u);
  assert(!borderless.border);

  // Slot colours: the shared layer writes #RRGGBB or #RRGGBBAA and nothing else.
  assert(host::theme_color(Json("#FF000080"))->alpha == 0x80);
  assert(host::theme_color(Json("#ABCDEF"))->rgb == 0xABCDEFu && host::theme_color(Json("#ABCDEF"))->alpha == 0xFF);
  assert(!host::theme_color(Json("transparent")));
  assert(!host::theme_color(Json("rgba(0,0,0,0.1)")));
  assert(!host::theme_color(Json("#12345")));
  assert(!host::theme_color(Json("#1234567g")));
  assert(!host::theme_color(Json(nullptr)));

  // `system` 解析出的调色板是 null：按宿主明暗画原生 token，实心 #1A5FB4 选中底配白字，一像素描边，没有皮肤装饰。
  const Json system = Json::parse(R"({"id":"system","source":"system","appearance":null,"candidate":null,"keyboard":null,"candidate_skin":null})");
  const auto native_light = host::candidate_theme_colors(system, false);
  assert(!native_light.dark && native_light.candidate_skin.empty());
  assert(native_light.colors.background == 0xFFFFFFu && native_light.colors.text == 0x2E2E2Eu);
  assert(native_light.colors.number == 0x737373u && native_light.colors.accent == 0x1C71D8u);
  assert(native_light.colors.selected == 0x1A5FB4u && native_light.colors.selected_text == 0xFFFFFFu);
  assert(native_light.colors.selected_number == 0xDDE7F4u);
  assert(native_light.colors.border == 0xE5E5E5u && native_light.colors.border_width == 1);
  const auto native_dark = host::candidate_theme_colors(system, true);
  assert(native_dark.dark && native_dark.colors.background == 0x303030u && native_dark.colors.border == 0x404040u);
  // A failed call draws exactly the same.
  assert(host::candidate_theme_colors(Json::object(), true).colors.background == 0x303030u);

  // A built-in theme fixes its appearance whatever the host's mode, and its translucent slots are composited over its surface. 浅色 (light) as msime_client_resolve_theme answers it:
  const Json builtin_light = Json::parse(
      R"({"id":"light","source":"builtin","appearance":"light","candidate":{"surface":"#FFFFFF","border":"#0000001F",)"
      R"("text":"#1A1A1A","number":"#6A6F76","secondary":"#6A6F76","accent":"#005FB8","selected":"#005FB824",)"
      R"("selected_text":"#005FB8","selected_number":"#6A6F76","hover":"#1A1A1A0F","show_selected_bar":null},)"
      R"("keyboard":null,"candidate_skin":null})");
  const auto fixed = host::candidate_theme_colors(builtin_light, true);
  assert(!fixed.dark);
  // 有效系统主题使用原生配色绘制水杉样式；无覆盖自定义与解析失败不能借原生配色接管。
  assert(fixed.covers_candidates && native_light.covers_candidates && native_dark.covers_candidates);
  assert(!host::candidate_theme_colors(Json::object(), true).covers_candidates);
  assert(fixed.colors.background == 0xFFFFFFu && fixed.colors.text == 0x1A1A1Au && fixed.colors.number == 0x6A6F76u);
  assert(fixed.colors.accent == 0x005FB8u);
  assert(fixed.colors.selected == host::composite_color(0x005FB8u, 0x24, 0xFFFFFFu));
  assert(fixed.colors.selected_text == 0x005FB8u && fixed.colors.selected_number == 0x6A6F76u);
  assert(fixed.colors.border == host::composite_color(0x000000u, 0x1F, 0xFFFFFFu) && fixed.colors.border_width == 1);
  // 水杉 is dark on a light desktop.
  const Json shuishan = Json::parse(
      R"({"id":"shuishan","source":"builtin","appearance":"dark","candidate":{"surface":"#2A2B27","border":"#0000001F",)"
      R"("text":"#FFFFFF","number":"#9FB5A3","secondary":"#9FB5A3","accent":"#7FE08E","selected":"#7FE08E24",)"
      R"("selected_text":"#7FE08E","selected_number":"#9FB5A3","hover":"#FFFFFF0F","show_selected_bar":null},)"
      R"("keyboard":null,"candidate_skin":null})");
  const auto shuishan_colors = host::candidate_theme_colors(shuishan, false);
  assert(shuishan_colors.dark && shuishan_colors.colors.background == 0x2A2B27u);
  assert(shuishan_colors.colors.selected_text == 0x7FE08Eu);

  // A custom theme over `system` sets only some slots; the rest are native. An accent without a selected fill is drawn as the design's solid selection, with readable text.
  const Json custom = Json::parse(
      R"({"id":"custom","source":"custom","appearance":null,"candidate":{"surface":null,"border":null,"text":"#123456",)"
      R"("number":"#1234569D","secondary":"#1234569D","accent":"#FFD400","selected":null,"selected_text":null,)"
      R"("selected_number":null,"hover":null,"show_selected_bar":null},"keyboard":null,"candidate_skin":null})");
  const auto picked = host::candidate_theme_colors(custom, true);
  assert(picked.dark && picked.colors.background == 0x303030u && picked.colors.text == 0x123456u);
  assert(picked.colors.number == host::composite_color(0x123456u, 0x9D, 0x303030u));
  assert(picked.colors.selected == 0xFFD400u && picked.colors.selected_text == 0x000000u);
  assert(picked.colors.selected_number == 0x000000u && picked.colors.border == 0x404040u);
  // #10740：`system` 底上只设了选中文字取色器时，选中底仍是原生的实心 #1A5FB4，文字和序号换成取色器的颜色（序号的 9D 透明度合成在选中底上）。
  const Json text_only = Json::parse(
      R"({"id":"custom","source":"custom","appearance":null,"candidate":{"surface":null,"border":null,"text":null,)"
      R"("number":null,"secondary":null,"accent":null,"selected":null,"selected_text":"#7B3FBF",)"
      R"("selected_number":"#7B3FBF9D","hover":null,"show_selected_bar":null},"keyboard":null,"candidate_skin":null})");
  const auto text_only_colors = host::candidate_theme_colors(text_only, true);
  assert(text_only_colors.colors.selected == host::kLinuxSelection);
  assert(text_only_colors.colors.selected_text == 0x7B3FBFu);
  assert(text_only_colors.colors.selected_number == host::composite_color(0x7B3FBFu, 0x9D, host::kLinuxSelection));
  // A selected fill without its own foreground takes the theme's text when the theme sets one.
  auto filled = custom;
  filled["candidate"]["selected"] = "#654321";
  const auto filled_colors = host::candidate_theme_colors(filled, false);
  assert(filled_colors.colors.selected == 0x654321u && filled_colors.colors.selected_text == 0x123456u);
  // The contract's secondary equals number unless a skin gives the translation its own colour, which is then drawn over the surface.
  assert(!filled_colors.colors.translation && !picked.colors.translation);
  auto glossed = custom;
  glossed["candidate"]["secondary"] = "#9FB4E0";
  assert(host::candidate_theme_colors(glossed, true).colors.translation == 0x9FB4E0u);
  glossed["candidate"]["secondary"] = "#9FB4E080";
  assert(host::candidate_theme_colors(glossed, true).colors.translation ==
         host::composite_color(0x9FB4E0u, 0x80, 0x303030u));
  // A package draws its decoration only when the shared layer names it, and a transparent border means no outline.
  filled["candidate_skin"] = "sakura";
  filled["candidate"]["border"] = "#00000000";
  const auto package = host::candidate_theme_colors(filled, false);
  assert(package.candidate_skin == "sakura" && !package.colors.border && package.colors.border_width == 0);
  assert(package.covers_candidates);
  // 皮肤被画出来但清单没给它颜色槽位（candidate 是空对象）时仍然算覆盖：装饰图要画。
  assert(host::candidate_theme_colors(
             Json::parse(R"({"id":"custom","source":"custom","appearance":null,"candidate":null,)"
                         R"("keyboard":null,"candidate_skin":"sakura"})"),
             true)
             .covers_candidates);
  // 退役的皮肤 id、未知主题和解析失败都落到空文档上，同样没有覆盖。
  assert(!host::candidate_theme_colors(Json::object(), false).covers_candidates);

  // The request: the stored theme, the mode and the layout being drawn, and the package entry only when a custom theme names a listed one.
  const Json catalog = Json::parse(
      R"({"packages":[{"id":"sakura","title":"樱花","base":"light","layouts":["vertical"],"candidate":{"light":{}}}]})");
  const auto plain = host::candidate_theme_request(Json::object(), true, catalog);
  assert(plain == Json::parse(R"({"global_theme":"system","dark":true,"layout":"vertical"})"));
  const auto horizontal = host::candidate_theme_request(Json{{"global_theme", "paper"}, {"candidate_layout", "horizontal"}}, false, catalog);
  assert(horizontal.at("global_theme") == "paper" && horizontal.at("layout") == "horizontal" && !horizontal.contains("package"));
  const Json with_package = {{"global_theme", "custom"}, {"custom_theme", {{"candidate_skin", "sakura"}, {"base", "light"}}}};
  const auto request = host::candidate_theme_request(with_package, false, catalog);
  assert(request.at("custom_theme") == with_package.at("custom_theme"));
  assert(request.at("package") == catalog.at("packages").at(0));
  // 编号色和边框色跟随主题：请求里的自定义主题去掉这两个槽位，其余颜色原样带上；选择指纹仍看存下的整个 custom_theme。
  const Json stored_colors = {{"global_theme", "custom"},
                              {"custom_theme",
                               {{"base", "system"},
                                {"candidate_colors", {{"text", "#102030"}, {"hover", "#405060"}, {"number", "#123456"}, {"border", "#654321"}}}}}};
  const auto trimmed_request = host::candidate_theme_request(stored_colors, false, catalog);
  assert(trimmed_request.at("custom_theme").at("candidate_colors") ==
         Json::parse(R"({"text":"#102030","hover":"#405060"})"));
  assert(trimmed_request.at("custom_theme").at("base") == "system");
  assert(host::candidate_theme_selection(stored_colors).at("custom_theme") == stored_colors.at("custom_theme"));
  // Not while another theme is selected, and not for a package the catalogue does not list.
  auto elsewhere = with_package;
  elsewhere["global_theme"] = "ink";
  assert(!host::candidate_theme_request(elsewhere, false, catalog).contains("package"));
  assert(host::candidate_theme_request(elsewhere, false, catalog).contains("custom_theme"));
  auto unlisted = with_package;
  unlisted["custom_theme"]["candidate_skin"] = "absent";
  assert(!host::candidate_theme_request(unlisted, false, catalog).contains("package"));
  // 两个槽位：请求带的是这个明暗下槽位指名的那一项。深色取 candidate_skin_dark，没设时取 candidate_skin；浅色只取 candidate_skin。
  const Json slotted_catalog = Json::parse(
      R"({"packages":[{"id":"sakura","title":"樱花","base":"light","layouts":["vertical"],"candidate":{"light":{}}},)"
      R"({"id":"dusk","title":"黄昏","base":"night","layouts":["vertical"],"candidate":{"dark":{}}}]})");
  const Json both_slots = {{"global_theme", "custom"},
                           {"custom_theme", {{"candidate_skin", "sakura"}, {"candidate_skin_dark", "dusk"}}}};
  assert(host::candidate_theme_request(both_slots, true, slotted_catalog).at("package") ==
         slotted_catalog.at("packages").at(1));
  assert(host::candidate_theme_request(both_slots, false, slotted_catalog).at("package") ==
         slotted_catalog.at("packages").at(0));
  assert(host::candidate_theme_request(with_package, true, slotted_catalog).at("package") ==
         slotted_catalog.at("packages").at(0));
  const Json dark_only = {{"global_theme", "custom"}, {"custom_theme", {{"candidate_skin_dark", "dusk"}}}};
  assert(!host::candidate_theme_request(dark_only, false, slotted_catalog).contains("package"));
  assert(host::candidate_theme_request(dark_only, true, slotted_catalog).at("package") ==
         slotted_catalog.at("packages").at(1));
  // 深色槽位指名的包不在目录里时不退回浅色槽位：共享层只认当前模式槽位指名的那一项。
  auto dark_absent = both_slots;
  dark_absent["custom_theme"]["candidate_skin_dark"] = "absent";
  assert(!host::candidate_theme_request(dark_absent, true, slotted_catalog).contains("package"));

  // 主题选择：只有 global_theme 与 custom_theme 参与比较；缺失或非字符串的 global_theme 与 system 等价，其他偏好字段的变化不算选主题。
  using host::candidate_theme_selection;
  assert(candidate_theme_selection(Json::object()) == candidate_theme_selection(Json{{"global_theme", "system"}}));
  assert(candidate_theme_selection(Json{{"global_theme", 7}}) == candidate_theme_selection(Json::object()));
  assert(candidate_theme_selection(Json{{"global_theme", "paper"}}) !=
         candidate_theme_selection(Json{{"global_theme", "ink"}}));
  assert(candidate_theme_selection(Json{{"global_theme", "custom"}, {"custom_theme", {{"candidate_skin", "sakura"}}}}) !=
         candidate_theme_selection(Json{{"global_theme", "custom"}, {"custom_theme", {{"candidate_skin", "kite"}}}}));
  assert(candidate_theme_selection(Json{{"global_theme", "paper"}, {"candidate_layout", "horizontal"}}) ==
         candidate_theme_selection(Json{{"global_theme", "paper"}, {"candidate_layout", "vertical"}}));
  assert(candidate_theme_selection(Json(nullptr)) == candidate_theme_selection(Json::array({Json(1)})));

  // 空页只显示正在输入的全拼，不沿用上一页，也不替用户打开已关闭的拼音行。
  {
    Json view{{"scheme", 0}, {"preedit", ""}};
    const auto defaults = Json::object();
    assert(host::empty_candidate_preedit(view, defaults).empty());
    for (const std::string raw : {"u", "i", "v", "uuu"}) {
      view["editing_text"] = raw;
      assert(host::empty_candidate_preedit(view, defaults) == raw + "|");
    }
    view["caret_position"] = 1;
    assert(host::empty_candidate_preedit(view, defaults) == "u|uu");
    assert(host::empty_candidate_preedit(view, Json{{"candidate_preedit_style", "empty"}}).empty());
    view["local_mode"] = "command";
    assert(host::empty_candidate_preedit(view, defaults).empty());
    view["local_mode"] = "none";
    view["dedicated_english"] = true;
    assert(host::empty_candidate_preedit(view, defaults).empty());
    view["dedicated_english"] = false;
    view["scheme"] = 4;
    assert(host::empty_candidate_preedit(view, defaults).empty());
  }

  // 显示的就是按键原文时按 caret_position（字节）放，preedit_caret 不参与。
  assert(msime::linux_host::candidate_preedit_with_caret("nihao", "nihao", 0, std::nullopt) ==
         "|nihao");
  assert(msime::linux_host::candidate_preedit_with_caret("nihao", "nihao", 2, 4) ==
         "ni|hao");
  assert(msime::linux_host::candidate_preedit_with_caret("nihao", "nihao", 5, std::nullopt) ==
         "nihao|");
  assert(msime::linux_host::candidate_preedit_with_caret("nihao", "nihao", 9, 2) ==
         "nihao");
  // 分词显示的全拼按引擎的 preedit_caret（标量）放：音节边界上落在隔音符前面。没有它时不猜。
  assert(msime::linux_host::candidate_preedit_with_caret("ni'hao", "nihao", 2, 2) ==
         "ni|'hao");
  assert(msime::linux_host::candidate_preedit_with_caret("ni'hao", "nihao", 2, std::nullopt) ==
         "ni'hao");
  assert(msime::linux_host::candidate_preedit_with_caret("ni'hao", "nihao", 0, 0) ==
         "|ni'hao");
  // 双拼拼音分词：按键 uiui 展开成 shi'shi，按键偏移数不进展开的拼写。
  assert(msime::linux_host::candidate_preedit_with_caret("shi'shi", "uiui", 2, 3) ==
         "shi|'shi");
  // 末尾（假名、韩文等没有可靠对应时引擎也放在这里）和越界都不画。
  assert(msime::linux_host::candidate_preedit_with_caret("ni'hao", "nihao", 5, 6) ==
         "ni'hao");
  assert(msime::linux_host::candidate_preedit_with_caret("かな", "kana", 4, 2) ==
         "かな");
  assert(msime::linux_host::candidate_preedit_with_caret("ni'hao", "nihao", 5, 9) ==
         "ni'hao");
  // 标量换成字节：光标在第一个假名后面。
  assert(msime::linux_host::candidate_preedit_with_caret("かな", "kana", 2, 1) ==
         "か|な");
  assert(msime::linux_host::candidate_preedit_caret_bytes("かな", "kana", 2, 1) == 3u);
  assert(!msime::linux_host::candidate_preedit_caret_bytes("", "", 0, 0));

  // 皮肤包 [toolbar] 的配色按菜单槽位读：background、icon、hover、border、divider；只取所画明暗的那一组，读不出的颜色留空。
  {
    const Json catalog{{"packages", Json::array({Json{{"id", "bigfish"},
                                                      {"toolbar", {{"dark", {{"background", "#141B33"},
                                                                             {"icon", "#E3EAFF"},
                                                                             {"divider", "#5B9BFF47"},
                                                                             {"handle", "#5B9BFF"},
                                                                             {"hover", "not a colour"}}},
                                                                   {"light", {{"background", "#F4F8FF"}}}}}}})}};
    const auto dark_toolbar = host::candidate_skin_toolbar_menu(catalog, "bigfish", true);
    assert(dark_toolbar.surface && dark_toolbar.surface->rgb == 0x141B33u && dark_toolbar.text->rgb == 0xE3EAFFu);
    assert(dark_toolbar.divider && dark_toolbar.divider->rgb == 0x5B9BFFu && dark_toolbar.divider->alpha == 0x47);
    assert(!dark_toolbar.hover && !dark_toolbar.border);
    const auto light_toolbar = host::candidate_skin_toolbar_menu(catalog, "bigfish", false);
    assert(light_toolbar.surface->rgb == 0xF4F8FFu && !light_toolbar.text && !light_toolbar.divider);
    assert(!host::candidate_skin_toolbar_menu(catalog, "absent", true).surface);
    // 工具栏写了的槽位盖过候选配色推出的槽位，没写的照旧。
    host::CandidateMenuSlots candidate;
    candidate.surface = host::ThemeColor{0x000000u, 0xFF};
    candidate.hover = host::ThemeColor{0x111111u, 0xFF};
    const auto merged = host::overlay_menu_slots(candidate, dark_toolbar);
    assert(merged.surface->rgb == 0x141B33u && merged.hover->rgb == 0x111111u && merged.text->rgb == 0xE3EAFFu);
  }
}
