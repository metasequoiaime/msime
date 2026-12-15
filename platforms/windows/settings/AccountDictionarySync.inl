// 原生账号页只展示共享状态和转发用户选择，联网与词库维护在工作线程。
Response MainWindow::call_account_dictionary_sync(std::string const &body) {
  return take_response(msime_client_cloud_sync(
      reinterpret_cast<const uint8_t *>(body.data()), body.size()));
}

std::string MainWindow::account_dictionary_sync_body(
    JsonObject const &action, std::optional<std::string> const &options) {
  auto request = JsonObject::Parse(text(account_body(action)));
  request.Remove(L"client_agent");
  request.SetNamedValue(L"state_directory", request.GetNamedValue(L"directory"));
  if (options) {
    const auto document = JsonObject::Parse(text(*options));
    request.SetNamedValue(L"options", document);
    request.SetNamedValue(L"preferences_directory",
                          document.GetNamedValue(L"preferences_directory"));
  }
  return utf8(request.Stringify());
}

void MainWindow::read_account_dictionary_sync() {
  if (!account_user_ || account_dictionary_sync_requested_)
    return;
  account_dictionary_sync_requested_ = true;
  const auto generation = account_generation_;
  const auto user = account_user_->id;
  run_host([body = account_dictionary_sync_body(account_action(L"status"))] {
    return call_account_dictionary_sync(body);
  }, [this, generation, user](Response const &response) {
    if (generation != account_generation_ || !account_user_ || account_user_->id != user)
      return;
    if (!apply_account_dictionary_sync_status(account_value(response)))
      account_dictionary_sync_line_ = L"无法读取词库同步状态";
    redraw_account();
  });
}

bool MainWindow::apply_account_dictionary_sync_status(JsonValue const &value) {
  if (value.ValueType() != JsonValueType::Object)
    return false;
  const auto status = value.GetObject();
  account_dictionary_sync_enabled_ = status.GetNamedBoolean(L"enabled", false);
  account_dictionary_sync_line_ = *account_dictionary_sync_enabled_ ||
      status.GetNamedBoolean(L"disabled_on_cloud_cleared", false)
      ? named_string(status, L"status_line") : std::wstring{};
  return true;
}

void MainWindow::set_account_dictionary_sync(bool enabled) {
  if (!account_user_ || !account_begin())
    return;
  const auto user = account_user_->id;
  const auto generation = account_generation_;
  auto action = account_action(L"windows_dictionary_set_enabled");
  action.SetNamedValue(L"account_id", JsonValue::CreateStringValue(hstring(user)));
  action.SetNamedValue(L"enabled", JsonValue::CreateBooleanValue(enabled));
  run_host([body = account_dictionary_sync_body(action)] {
    return call_account_dictionary_sync(body);
  }, [this, enabled, generation, user](Response const &response) {
    if (generation != account_generation_ || !account_user_ || account_user_->id != user)
      return;
    if (!apply_account_dictionary_sync_status(account_value(response))) {
      account_finish(L"dictionary_storage");
      return;
    }
    account_finish();
    if (enabled)
      run_account_dictionary_sync(L"enable");
  });
}

void MainWindow::run_account_dictionary_sync(std::wstring const &trigger,
                                             std::wstring const &choice) {
  const auto options = runtime_options_document();
  if (!account_user_ || !account_begin())
    return;
  if (!options) {
    account_finish(L"dictionary_storage");
    return;
  }
  const auto user = account_user_->id;
  const auto generation = account_generation_;
  auto action = account_action(L"windows_dictionary_round");
  action.SetNamedValue(L"account_id", JsonValue::CreateStringValue(hstring(user)));
  action.SetNamedValue(L"trigger", JsonValue::CreateStringValue(hstring(trigger)));
  if (!choice.empty())
    action.SetNamedValue(L"choice", JsonValue::CreateStringValue(hstring(choice)));
  run_host([body = account_dictionary_sync_body(action, options)] {
    return call_account_dictionary_sync(body);
  }, [this, generation, user](Response const &response) {
    if (generation != account_generation_ || !account_user_ || account_user_->id != user)
      return;
    const auto value = account_value(response);
    if (!response.ok || value.ValueType() != JsonValueType::Object) {
      account_finish(L"dictionary_storage");
      return;
    }
    const auto round = value.GetObject();
    apply_account_dictionary_sync_status(round.GetNamedValue(L"status", JsonValue::CreateNullValue()));
    account_finish();
    if (named_string(round, L"outcome") == L"needs_choice")
      choose_account_dictionary_sync(named_string(round, L"reason") == L"cloud_cleared");
  });
}

fire_and_forget MainWindow::choose_account_dictionary_sync(bool cleared) {
  auto strong = get_strong();
  if (!account_user_)
    co_return;
  const auto generation = account_generation_;
  const auto user = account_user_->id;
  ContentDialog dialog;
  dialog.XamlRoot(root_.XamlRoot());
  dialog.RequestedTheme(palette_.dark ? ElementTheme::Dark : ElementTheme::Light);
  dialog.Title(box_value(cleared ? L"云端词库已清空" : L"云端已有词库"));
  dialog.Content(box_value(cleared
      ? L"合并会将本机用户词重新上传。使用云端时，空词库不会清除本机已有词。"
      : L"合并保留两端的用户词。使用云端会以云端用户词库为准。"));
  dialog.PrimaryButtonText(L"合并");
  dialog.SecondaryButtonText(L"使用云端");
  dialog.CloseButtonText(L"取消");
  const auto result = co_await dialog.ShowAsync();
  if (generation != account_generation_ || !account_user_ || account_user_->id != user)
    co_return;
  if (result != ContentDialogResult::None)
    run_account_dictionary_sync(L"choice",
        result == ContentDialogResult::Primary ? L"merge" : L"use_cloud");
}

void MainWindow::build_account_dictionary_sync(StackPanel const &group) {
  read_account_dictionary_sync();
  const bool known = account_dictionary_sync_enabled_.has_value();
  const bool enabled = account_dictionary_sync_enabled_.value_or(false);
  add_row(group, 0xE895, L"自动同步用户词库", L"同步用户词和编码快捷短语，包括两端的删除。",
          toggle_control(L"自动同步用户词库", enabled,
              [this](bool value) { set_account_dictionary_sync(value); },
              known && !account_busy_, false));
  if (enabled) {
    add_row(group, 0xE72C, account_dictionary_sync_line_, L"",
        button_control(L"立即同步", [this] { run_account_dictionary_sync(L"manual"); },
                       !account_busy_));
  } else if (!account_dictionary_sync_line_.empty()) {
    group.Children().Append(group_note(account_dictionary_sync_line_));
  }
}
