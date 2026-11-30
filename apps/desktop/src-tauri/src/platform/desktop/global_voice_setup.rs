//! 设置进程只管理同一安装配置的后台项；配置工作与剪贴板轮询分开执行。The retrying worker lives in `msime_client_services::desktop_monitor` and the helper call in `msime_host_macos::global_voice`, shared with the settings host of the NSGo settings app; what stays here is the Tauri shell's own rule for when it owns the installed host.

pub(crate) fn owns_installed_host(
    packaged: bool,
    default_options: bool,
    default_state: bool,
    native_directory: bool,
) -> bool {
    packaged && default_options && default_state && native_directory
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn isolated_development_and_locator_overrides_never_manage_installed_service() {
        for bits in 0..16 {
            let values: Vec<bool> = (0..4).map(|i| bits & (1 << i) != 0).collect();
            assert_eq!(
                owns_installed_host(values[0], values[1], values[2], values[3]),
                bits == 15
            );
        }
    }
}
