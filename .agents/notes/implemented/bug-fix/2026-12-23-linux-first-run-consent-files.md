# Agent Note: Linux 首次配置接受安装流程写下的首份偏好

Status: implemented

## Problem

#12590：Linux 0.19.0 的 deb 全新安装后，第一次打开设置就报「`~/.config/msime-client` 已存在但缺少 runtime-options.json」，页面不给继续的按钮。

安装包的 postinst 用 `msime-linux-online-provider --ensure-anonymous-account` 为每个登录用户注册匿名账号。这个进程先启动崩溃采集，采集线程每几百毫秒读一次上报授权（`PreferencesStore::usage_reporting_consent_reusing`）。注册要联网，这段时间里状态目录已经建好，授权读取就在里面建 `preferences.lock`，并因为上报默认开启而写下带授权历史的首份 `preferences.json`。首次配置的三处判断（设置应用 `only_anonymous_account`、`msime-linux-setup` 的 `anonymous_account_state`、`msime-linux-prepare` 的 `installer_account_state`）只认三份匿名账号文件，于是把目录当成用户已有的状态。

## Decision

三处清单都加上 `preferences.json` 和 `preferences.lock`，属主、权限、普通文件的检查不变，出现其他文件照旧拒绝。

接受它们不会丢数据：`msime_client_prepare_host` 用 `write_first_document` 建首份偏好，文件已存在时读出并沿用；`msime-linux-prepare` 自己在建好目录之后也会启动同样的崩溃采集，一直在处理先有偏好、后准备代次的顺序。`runtime-options.json` 仍以硬链接发布，不替换已有文件。

`linux_setup.rs` 的旧测试拿 `preferences.json` 当「用户已有状态」的例子，这个前提不再成立，改用 `clipboard-history.json`。

`installer_account_state` 从 `prepare_host_main.cpp` 移到 `src/core/PrepareState.h`，让 `linux-prepare-paths-test` 能直接测它。

## Alternatives considered

- **注册匿名账号时不启动崩溃采集，或者授权读取在没有偏好文件时不落盘**：最强的理由是从源头上不产生这两个文件。没有采用，因为已经装上 0.19.0 的用户目录里已有这两个文件，升级后仍会被挡住；授权历史必须从首次使用开始落盘，不能只为首次配置改语义。

## Consequences

已经卡在这一步的用户升级后重新打开设置即可继续，不用手动移走目录。用户若在首次配置前自己放了一份 `preferences.json`，它会被沿用，不再拒绝。

## Verification

- `platforms/linux/tests/core/setup_resolution.py`、`linux-prepare-paths-test` 和 `linux_setup.rs` 的 `status_lets_setup_continue_over_the_installer_anonymous_account` 各自覆盖五份文件齐全时放行、混进其他文件时拒绝。
- 没有在 UOS 或 Deepin 真机上重装验收。
