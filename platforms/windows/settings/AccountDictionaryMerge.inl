// 账号页的词库合并入口。确认对话框返回后再核对页面和账号，实际读写由共享库在工作线程执行。
fire_and_forget MainWindow::merge_user_dictionary() {
  auto strong = get_strong();
  if (!account_user_ || account_busy_)
    co_return;
  const auto user = account_user_->id;
  const auto generation = account_generation_;
  if (!co_await confirm(L"合并用户词库", am::dictionary_confirmation, L"合并") ||
      generation != account_generation_ || !account_user_ || user != account_user_->id ||
      !account_begin())
    co_return;
  const auto options = runtime_options_document();
  if (!options) {
    account_finish(L"dictionary_storage");
    co_return;
  }
  auto action = account_action(L"merge_user_dictionary");
  action.SetNamedValue(L"user_id", JsonValue::CreateStringValue(hstring(user)));
  action.SetNamedValue(L"options", JsonValue::Parse(text(*options)));
  account_request(action, [this](Response const &response) {
    const auto value = account_value(response);
    if (!response.ok || value.ValueType() != JsonValueType::Object) {
      const auto error = account_failure(response);
      account_finish(am::cancelled(error) ? L"dictionary_account_changed" : error);
      return;
    }
    const auto result = value.GetObject();
    account_finish({}, am::dictionary_result(std::llround(result.GetNamedNumber(L"added", 0)),
        std::llround(result.GetNamedNumber(L"sent", 0)), std::llround(result.GetNamedNumber(L"skipped", 0)),
        result.GetNamedBoolean(L"more", false)));
  });
}
