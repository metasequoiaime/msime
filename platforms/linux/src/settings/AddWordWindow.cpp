// 固定最低支持的 GTK API，较新发行版不把兼容接口视为弃用错误。
#define GDK_VERSION_MIN_REQUIRED GDK_VERSION_4_8
#define GDK_VERSION_MAX_ALLOWED GDK_VERSION_4_8

#include <gtk/gtk.h>
#include <nlohmann/json.hpp>
#include "../../../crates/host-api/include/msime_client.h"
#include "../core/RuntimeOptionsFile.h"
#include "../core/SurroundingSelection.h"
#include "AddWordLauncher.h"
#include "AddWordModel.h"

#include <algorithm>
#include <array>
#include <chrono>
#include <cstdint>
#include <filesystem>
#include <future>
#include <optional>
#include <string>
#include <string_view>
#include <unistd.h>
#include <utility>

// 选中文字造词（#11949）的添加词条窗口：输入法宿主按下快捷键后带着选中的文字启动它，共享层给出建议的种类和编码，用户确认后经设置页同一条 edit 路径写入个人词库。选中的文字只在内存里流转，不写日志。
namespace {
using Json = nlohmann::json;
using DictionaryCall = char *(*)(const uint8_t *, size_t);

struct Arguments {
  std::filesystem::path state_root;
  std::optional<std::string> text;
  std::string scheme;
};

// 参数成对出现：--state-root <绝对路径> [--scheme <方案>]。选中的文字经 MSIME_ADD_WORD_TEXT 传入（见 AddWordLauncher.h），没有这个变量时窗口读 PRIMARY 选区。
std::optional<Arguments> parse_arguments(int argc, char **argv) {
  Arguments result;
  bool has_root = false;
  for (int index = 1; index < argc; index += 2) {
    if (index + 1 >= argc) return std::nullopt;
    const std::string_view name = argv[index];
    if (name == "--state-root" && !has_root) { result.state_root = argv[index + 1]; has_root = true; }
    else if (name == "--scheme" && result.scheme.empty()) result.scheme = argv[index + 1];
    else return std::nullopt;
  }
  if (!has_root || !result.state_root.is_absolute()) return std::nullopt;
  if (const char *text = g_getenv(msime::linux_host::kAddWordTextVariable)) {
    result.text = text;
    // 读完即从环境里去掉，窗口再启动的进程不会继承选中的文字。
    g_unsetenv(msime::linux_host::kAddWordTextVariable);
  }
  return result;
}

Json failure(const char *code) { return Json{{"ok", false}, {"error", code}}; }

// 阻塞调用，只在工作线程上跑；外来文字可能不是合法 UTF-8，序列化时替换掉坏字节而不是抛出。
Json dictionary_call(DictionaryCall call, const Json &request) {
  const auto bytes = request.dump(-1, ' ', false, Json::error_handler_t::replace);
  char *response = call(reinterpret_cast<const uint8_t *>(bytes.data()), bytes.size());
  if (!response) return failure("dictionary_unavailable");
  struct Owned { char *value; ~Owned() { msime_client_string_free(value); } } owned{response};
  auto parsed = Json::parse(response, nullptr, false);
  return parsed.is_discarded() || !parsed.is_object() ? failure("dictionary_unavailable") : parsed;
}

std::future<Json> start_call(DictionaryCall call, Json request) {
  return std::async(std::launch::async, [call, request = std::move(request)] {
    try { return dictionary_call(call, request); }
    catch (...) { return failure("dictionary_unavailable"); }
  });
}

std::string string_field(const Json &object, const char *name) {
  const auto item = object.find(name);
  return item != object.end() && item->is_string() ? item->get<std::string>() : std::string();
}

struct Window {
  Window(Json runtime_options, Arguments arguments)
      : options(std::move(runtime_options)), args(std::move(arguments)) {}

  Json options;
  Arguments args;
  GtkApplication *app = nullptr;
  GtkWidget *window = nullptr, *form = nullptr, *kind = nullptr, *key = nullptr, *value = nullptr;
  GtkWidget *weight = nullptr, *status = nullptr, *add = nullptr;
  std::future<Json> suggestion, saving;
  bool primary_started = false, primary_pending = false, loaded = false, closing = false;
  std::string saving_kind, request_id, request_content;
  guint timer = 0;

  bool busy() const { return primary_pending || suggestion.valid() || saving.valid(); }

  void show_status(const char *text) {
    gtk_label_set_text(GTK_LABEL(status), text);
    gtk_widget_set_visible(status, *text != '\0');
  }

  void update_actions() {
    gtk_widget_set_sensitive(form, loaded && !saving.valid());
    gtk_widget_set_sensitive(add, loaded && !saving.valid() && !closing);
  }

  void suggest(std::string text) {
    Json action{{"operation", "selection_entry"}, {"text", std::move(text)}};
    if (!args.scheme.empty()) action["scheme"] = args.scheme;
    suggestion = start_call(msime_client_dictionary, Json{{"options", options}, {"action", std::move(action)}});
  }

  // PRIMARY 是应用主动公开的选中文字；Wayland 只在窗口拿到焦点后才给出选区，所以等窗口激活再读，迟迟不激活时也照读一次，读不到按没有选中文字处理。
  void read_primary() {
    if (primary_started || args.text || closing) return;
    primary_started = primary_pending = true;
    auto *clipboard = gdk_display_get_primary_clipboard(gtk_widget_get_display(window));
    gdk_clipboard_read_text_async(clipboard, nullptr, +[](GObject *source, GAsyncResult *result, gpointer data) {
      auto &self = *static_cast<Window *>(data);
      char *text = gdk_clipboard_read_text_finish(GDK_CLIPBOARD(source), result, nullptr);
      self.primary_pending = false;
      self.suggest(msime::linux_host::selection_argument(text ? text : ""));
      g_free(text);
    }, this);
  }

  // selection_entry 总是给出种类，选区不能当成一个词时编码和词条为空；调用本身失败时按拼音、空白打开。
  void fill(const Json &result) {
    std::string kind_id = "pinyin", key_text, value_text;
    const auto item = result.find("value");
    if (result.value("ok", false) && item != result.end() && item->is_object()) {
      kind_id = string_field(*item, "kind");
      key_text = string_field(*item, "key");
      value_text = string_field(*item, "value");
    }
    gtk_drop_down_set_selected(GTK_DROP_DOWN(kind), static_cast<guint>(msime::add_word::kind_index(kind_id)));
    gtk_editable_set_text(GTK_EDITABLE(key), key_text.c_str());
    gtk_editable_set_text(GTK_EDITABLE(value), value_text.c_str());
    loaded = true;
    update_actions();
    gtk_widget_grab_focus(value_text.empty() ? value : key_text.empty() ? key : add);
  }

  std::string selected_kind() const {
    const auto index = std::min<std::size_t>(gtk_drop_down_get_selected(GTK_DROP_DOWN(kind)),
                                             msime::add_word::kKinds.size() - 1);
    return msime::add_word::kKinds[index].id;
  }

  void save() {
    if (!loaded || busy() || closing) return;
    saving_kind = selected_kind();
    const Json replacement{{"kind", saving_kind},
                           {"key", gtk_editable_get_text(GTK_EDITABLE(key))},
                           {"value", gtk_editable_get_text(GTK_EDITABLE(value))},
                           {"weight", static_cast<int64_t>(gtk_spin_button_get_value_as_int(GTK_SPIN_BUTTON(weight)))}};
    // 同一份内容重试沿用同一个请求号，写入结果不明时共享层据此去重；内容变了才换新号。
    const auto content = replacement.dump(-1, ' ', false, Json::error_handler_t::replace);
    if (content != request_content) {
      request_content = content;
      request_id = "ui-add-" + std::to_string(static_cast<unsigned long>(::getpid())) + "-" +
                   std::to_string(std::chrono::steady_clock::now().time_since_epoch().count());
    }
    saving = start_call(msime_client_settings_dictionary,
                        Json{{"options", options},
                             {"action", {{"operation", "edit"}, {"previous", nullptr},
                                         {"replacement", replacement}, {"request_id", request_id}}}});
    show_status("");
    update_actions();
  }

  void poll() {
    if (suggestion.valid() && suggestion.wait_for(std::chrono::milliseconds(0)) == std::future_status::ready)
      fill(suggestion.get());
    if (saving.valid() && saving.wait_for(std::chrono::milliseconds(0)) == std::future_status::ready) {
      const auto result = saving.get();
      if (result.value("ok", false)) closing = true;
      else show_status(msime::add_word::error_message(string_field(result, "error"), saving_kind));
      update_actions();
    }
  }

  void request_close() {
    closing = true;
    update_actions();
    if (!busy()) g_application_quit(G_APPLICATION(app));
  }

  GtkWidget *row_label(const char *text) {
    auto *label = gtk_label_new(text);
    gtk_label_set_xalign(GTK_LABEL(label), 0);
    return label;
  }

  void create() {
    window = gtk_application_window_new(app);
    gtk_window_set_title(GTK_WINDOW(window), "添加词条");
    gtk_window_set_default_size(GTK_WINDOW(window), 380, -1);
    gtk_window_set_resizable(GTK_WINDOW(window), FALSE);
    auto *root = gtk_box_new(GTK_ORIENTATION_VERTICAL, 16);
    for (auto setter : {gtk_widget_set_margin_top, gtk_widget_set_margin_bottom,
                        gtk_widget_set_margin_start, gtk_widget_set_margin_end})
      setter(root, 24);
    gtk_window_set_child(GTK_WINDOW(window), root);

    form = gtk_grid_new();
    gtk_grid_set_row_spacing(GTK_GRID(form), 10);
    gtk_grid_set_column_spacing(GTK_GRID(form), 12);
    gtk_box_append(GTK_BOX(root), form);
    std::array<const char *, msime::add_word::kKinds.size() + 1> titles{};
    for (std::size_t index = 0; index < msime::add_word::kKinds.size(); ++index)
      titles[index] = msime::add_word::kKinds[index].title;
    kind = gtk_drop_down_new_from_strings(titles.data());
    key = gtk_entry_new();
    value = gtk_entry_new();
    weight = gtk_spin_button_new_with_range(msime::add_word::kMinimumWeight, msime::add_word::kMaximumWeight, 1);
    gtk_spin_button_set_value(GTK_SPIN_BUTTON(weight), msime::add_word::kDefaultWeight);
    gtk_spin_button_set_digits(GTK_SPIN_BUTTON(weight), 0);
    gtk_entry_set_activates_default(GTK_ENTRY(key), TRUE);
    gtk_entry_set_activates_default(GTK_ENTRY(value), TRUE);
    const std::pair<const char *, GtkWidget *> rows[] = {{"种类", kind}, {"编码", key}, {"词条", value}, {"权重", weight}};
    int row = 0;
    for (const auto &[title, control] : rows) {
      gtk_widget_set_hexpand(control, TRUE);
      gtk_grid_attach(GTK_GRID(form), row_label(title), 0, row, 1, 1);
      gtk_grid_attach(GTK_GRID(form), control, 1, row, 1, 1);
      ++row;
    }

    status = gtk_label_new("");
    gtk_label_set_xalign(GTK_LABEL(status), 0);
    gtk_label_set_wrap(GTK_LABEL(status), TRUE);
    gtk_label_set_max_width_chars(GTK_LABEL(status), 36);
    gtk_widget_add_css_class(status, "error");
    gtk_widget_set_visible(status, FALSE);
    gtk_box_append(GTK_BOX(root), status);

    auto *buttons = gtk_box_new(GTK_ORIENTATION_HORIZONTAL, 8);
    gtk_widget_set_halign(buttons, GTK_ALIGN_END);
    auto *cancel = gtk_button_new_with_label("取消");
    add = gtk_button_new_with_label("添加");
    gtk_widget_add_css_class(add, "suggested-action");
    gtk_box_append(GTK_BOX(buttons), cancel);
    gtk_box_append(GTK_BOX(buttons), add);
    gtk_box_append(GTK_BOX(root), buttons);
    gtk_window_set_default_widget(GTK_WINDOW(window), add);

    auto *shortcuts = gtk_shortcut_controller_new();
    gtk_shortcut_controller_add_shortcut(GTK_SHORTCUT_CONTROLLER(shortcuts),
        gtk_shortcut_new(gtk_keyval_trigger_new(GDK_KEY_Escape, static_cast<GdkModifierType>(0)),
                         gtk_named_action_new("window.close")));
    gtk_widget_add_controller(window, shortcuts);

    g_signal_connect(cancel, "clicked", G_CALLBACK(+[](GtkButton *, gpointer data) {
      static_cast<Window *>(data)->request_close();
    }), this);
    g_signal_connect(add, "clicked", G_CALLBACK(+[](GtkButton *, gpointer data) {
      static_cast<Window *>(data)->save();
    }), this);
    g_signal_connect(window, "close-request", G_CALLBACK(+[](GtkWindow *, gpointer data) -> gboolean {
      static_cast<Window *>(data)->request_close();
      return TRUE;
    }), this);
    g_signal_connect(window, "notify::is-active", G_CALLBACK(+[](GObject *object, GParamSpec *, gpointer data) {
      if (gtk_window_is_active(GTK_WINDOW(object))) static_cast<Window *>(data)->read_primary();
    }), this);
    timer = g_timeout_add(50, +[](gpointer data) -> gboolean {
      auto &self = *static_cast<Window *>(data);
      self.poll();
      if (self.closing && !self.busy()) {
        self.timer = 0;
        g_application_quit(G_APPLICATION(self.app));
        return G_SOURCE_REMOVE;
      }
      return G_SOURCE_CONTINUE;
    }, this);
    g_timeout_add(500, +[](gpointer data) -> gboolean {
      static_cast<Window *>(data)->read_primary();
      return G_SOURCE_REMOVE;
    }, this);

    update_actions();
    if (args.text) suggest(*args.text);
    gtk_window_present(GTK_WINDOW(window));
  }
};
}  // namespace

int main(int argc, char **argv) {
  auto arguments = parse_arguments(argc, argv);
  if (!arguments) return 2;
  try {
    const auto path = arguments->state_root / "runtime-options.json";
    Window state(Json::parse(msime::linux_host::read_runtime_options(path)), std::move(*arguments));
    state.app = gtk_application_new(nullptr, G_APPLICATION_NON_UNIQUE);
    g_signal_connect(state.app, "activate", G_CALLBACK(+[](GtkApplication *, gpointer data) {
      static_cast<Window *>(data)->create();
    }), &state);
    const int result = g_application_run(G_APPLICATION(state.app), 1, argv);
    if (state.timer) g_source_remove(state.timer);
    if (state.window) gtk_window_destroy(GTK_WINDOW(state.window));
    g_object_unref(state.app);
    return result;
  } catch (...) {
    return 1;
  }
}
