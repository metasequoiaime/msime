#pragma once
#include "ShellSurfaces.h"

namespace msime::windows {
// 启动原生设置或面板进程。返回值表示进程是否创建成功。
bool launch_shell_surface(const std::filesystem::path &executable,
                          const ShellSurfaceRequest &request);
bool launch_shell_surface(const std::filesystem::path &executable,
                          const ShellSurfaceRequest &request,
                          const ShellLaunchContext &context);
} // namespace msime::windows
