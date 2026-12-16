#include "../../../common/HostApiString.h"
#include <gtk/gtk.h>
#include <nlohmann/json.hpp>
#include <algorithm>
#include <array>
#include <filesystem>
#include <optional>
#include <string_view>

namespace {
using Json = nlohmann::json;
struct Option {
  const char *key;
  const char *title;
  const char *help;
};
constexpr std::array<Option, 4> options{{
    {"autocorrect_neighbor", "邻键误触", "把误按的相邻键替换为正确字母。"},
    {"autocorrect_transposition", "字母换位", "纠正两个相邻字母的顺序，例如 agn → ang。"},
    {"autocorrect_missing", "漏打字母", "补全漏打的字母和未打全的音节，例如 shng → shang。"},
    {"autocorrect_extra", "多打字母", "去掉误打的多余字母，例如 shangg → shang。"},
}};

Json call(char *(*function)(const uint8_t *, size_t), const Json &request) {
  const auto bytes = request.dump();
  const auto result = msime::host_api::own_string(
      function(reinterpret_cast<const uint8_t *>(bytes.data()), bytes.size()));
  return result ? Json::parse(result.get()) : Json::object();
}

struct Edit {
  const char *key;
  bool enabled;
  uint64_t revision;
};

struct Request {
  std::string directory;
  std::optional<Edit> edit;
};

struct Result {
  uint64_t revision = 0;
  std::optional<std::array<bool, options.size()>> values;
  const char *message = "无法读取全拼纠错设置";
};

Result read_settings(const Json &directory) {
  const auto reply = call(msime_client_preferences_load_json, directory);
  if (!reply.value("ok", false)) return {};
  const auto &snapshot = reply.at("value");
  const auto &preferences = snapshot.at("preferences");
  const auto projection = call(msime_client_quanpin_autocorrect,
      {{"quanpin", preferences.value("quanpin", Json::object())}});
  if (!projection.value("ok", false)) return {};
  const auto &effective = projection.at("value").at("effective");
  std::array<bool, options.size()> values{};
  for (size_t index = 0; index < options.size(); ++index)
    values[index] = effective.at(options[index].key).get<bool>();
  return {snapshot.at("revision").get<uint64_t>(), values, ""};
}

Result run_request(const Request &request) {
  const Json directory{{"preferences_directory", request.directory}};
  if (!request.edit) return read_settings(directory);
  const auto &edit = *request.edit;
  auto patch = directory;
  patch["expected_revision"] = edit.revision;
  patch["preserve_quanpin_autocorrect"] = true;
  patch["patch"] = {{"quanpin", {{edit.key, edit.enabled}}}};
  const auto saved = call(msime_client_preferences_patch, patch);
  // 重新读取实际状态，其他进程已写入的值也会跟着刷新。
  auto result = read_settings(directory);
  if (saved.value("error", std::string{}) == "conflict")
    result.message = "设置已在别处更新，请重试";
  else if (!saved.value("ok", false))
    result.message = "无法保存全拼纠错设置";
  return result;
}

class Window {
public:
  explicit Window(std::string directory) : directory_(std::move(directory)) {}

  int run(char **argv) {
    app_ = gtk_application_new(nullptr, G_APPLICATION_NON_UNIQUE);
    g_signal_connect(app_, "activate", G_CALLBACK(+[](GtkApplication *, gpointer data) {
      static_cast<Window *>(data)->create();
    }), this);
    const int result = g_application_run(G_APPLICATION(app_), 1, argv);
    g_object_unref(app_);
    return result;
  }

private:
  void create() {
    window_ = gtk_application_window_new(app_);
    gtk_window_set_title(GTK_WINDOW(window_), "全拼纠错");
    gtk_window_set_default_size(GTK_WINDOW(window_), 360, -1);
    gtk_window_set_resizable(GTK_WINDOW(window_), false);
    g_signal_connect(window_, "destroy", G_CALLBACK(+[](GtkWidget *, gpointer data) {
      static_cast<Window *>(data)->window_ = nullptr;
    }), this);

    auto *root = gtk_box_new(GTK_ORIENTATION_VERTICAL, 12);
    gtk_container_set_border_width(GTK_CONTAINER(root), 20);
    gtk_container_add(GTK_CONTAINER(window_), root);
    for (size_t index = 0; index < options.size(); ++index) add_row(root, index);
    status_ = gtk_label_new("");
    gtk_label_set_xalign(GTK_LABEL(status_), 0);
    gtk_label_set_line_wrap(GTK_LABEL(status_), true);
    gtk_widget_set_no_show_all(status_, true);
    gtk_box_pack_start(GTK_BOX(root), status_, false, false, 0);
    gtk_widget_set_can_focus(root, true);
    gtk_widget_show_all(window_);
    gtk_widget_grab_focus(root);
    update(std::nullopt);
  }

  void add_row(GtkWidget *root, size_t index) {
    const auto &option = options[index];
    auto *row = gtk_box_new(GTK_ORIENTATION_HORIZONTAL, 8);
    gtk_box_pack_start(GTK_BOX(root), row, false, false, 0);
    auto *label = gtk_label_new(option.title);
    gtk_box_pack_start(GTK_BOX(row), label, false, false, 0);

    auto *help = gtk_menu_button_new();
    gtk_button_set_label(GTK_BUTTON(help), "?");
    gtk_button_set_relief(GTK_BUTTON(help), GTK_RELIEF_NONE);
    gtk_widget_set_tooltip_text(help, option.help);
    auto *popover = gtk_popover_new(help);
    auto *description = gtk_label_new(option.help);
    gtk_label_set_line_wrap(GTK_LABEL(description), true);
    gtk_container_set_border_width(GTK_CONTAINER(popover), 12);
    gtk_container_add(GTK_CONTAINER(popover), description);
    gtk_widget_show(description);
    gtk_menu_button_set_popover(GTK_MENU_BUTTON(help), popover);
    g_signal_connect(help, "focus-in-event", G_CALLBACK(+[](GtkWidget *widget, GdkEventFocus *, gpointer) -> gboolean {
      auto *popup = gtk_menu_button_get_popover(GTK_MENU_BUTTON(widget));
      gtk_popover_set_modal(popup, false);
      gtk_popover_popup(popup);
      return FALSE;
    }), nullptr);
    g_signal_connect(help, "focus-out-event", G_CALLBACK(+[](GtkWidget *widget, GdkEventFocus *, gpointer) -> gboolean {
      if (!gtk_toggle_button_get_active(GTK_TOGGLE_BUTTON(widget)))
        gtk_popover_popdown(gtk_menu_button_get_popover(GTK_MENU_BUTTON(widget)));
      return FALSE;
    }), nullptr);
    gtk_box_pack_start(GTK_BOX(row), help, false, false, 0);

    auto *toggle = GTK_SWITCH(gtk_switch_new());
    gtk_widget_set_valign(GTK_WIDGET(toggle), GTK_ALIGN_CENTER);
    atk_object_set_name(gtk_widget_get_accessible(GTK_WIDGET(toggle)), option.title);
    gtk_box_pack_end(GTK_BOX(row), GTK_WIDGET(toggle), false, false, 0);
    switches_[index] = toggle;
    g_signal_connect(toggle, "state-set", G_CALLBACK(+[](GtkSwitch *widget, gboolean on, gpointer data) -> gboolean {
      auto &window = *static_cast<Window *>(data);
      if (window.rendering_) return FALSE;
      const auto entry = std::find(window.switches_.begin(), window.switches_.end(), widget);
      window.update(Edit{options[entry - window.switches_.begin()].key, on != FALSE, window.revision_});
      return TRUE;
    }), this);
  }

  void update(std::optional<Edit> edit) {
    for (auto *toggle : switches_) gtk_widget_set_sensitive(GTK_WIDGET(toggle), false);
    gtk_widget_hide(status_);
    g_application_hold(G_APPLICATION(app_));
    auto *task = g_task_new(G_OBJECT(app_), nullptr, +[](GObject *app, GAsyncResult *async, gpointer data) {
      auto &self = *static_cast<Window *>(data);
      const std::unique_ptr<Result> result(static_cast<Result *>(g_task_propagate_pointer(G_TASK(async), nullptr)));
      if (self.window_) self.render(*result);
      g_application_release(G_APPLICATION(app));
    }, this);
    g_task_set_task_data(task, new Request{directory_, edit}, +[](gpointer data) {
      delete static_cast<Request *>(data);
    });
    g_task_run_in_thread(task, +[](GTask *task, gpointer, gpointer data, GCancellable *) {
      auto result = std::make_unique<Result>();
      try {
        *result = run_request(*static_cast<Request *>(data));
      } catch (const Json::exception &) {
        // 错误信封或偏好文档不合法时，保持开关禁用。
      }
      g_task_return_pointer(task, result.release(), +[](gpointer pointer) {
        delete static_cast<Result *>(pointer);
      });
    });
    g_object_unref(task);
  }

  void render(const Result &result) {
    rendering_ = true;
    if (result.values) {
      revision_ = result.revision;
      for (size_t index = 0; index < options.size(); ++index) {
        gtk_switch_set_active(switches_[index], (*result.values)[index]);
        gtk_widget_set_sensitive(GTK_WIDGET(switches_[index]), true);
      }
    }
    rendering_ = false;
    gtk_label_set_text(GTK_LABEL(status_), result.message);
    gtk_widget_set_visible(status_, *result.message != '\0');
  }

  std::string directory_;
  GtkApplication *app_ = nullptr;
  GtkWidget *window_ = nullptr;
  GtkWidget *status_ = nullptr;
  std::array<GtkSwitch *, options.size()> switches_{};
  uint64_t revision_ = 0;
  bool rendering_ = false;
};
}

int main(int argc, char **argv) {
  if (argc != 3 || std::string_view(argv[1]) != "--state-root" ||
      !std::filesystem::path(argv[2]).is_absolute())
    return 2;
  return Window(argv[2]).run(argv);
}
