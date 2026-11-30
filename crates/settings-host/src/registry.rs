//! Registration of the settings host's own methods. Everything here registers at `Origin::SettingsHost`, so it overrides a built-in or host-api extension method of the same name.

use msime_host_api::dispatch::{self, Method, Origin};
use std::sync::{Once, OnceLock};

/// Register `method` as a settings host method, whatever origin it was built with.
pub(crate) fn register_desktop(mut method: Method) {
    method.origin = Origin::SettingsHost;
    dispatch::register(method);
}

/// What the platform knows about the input method in the system's input source list: whether it is enabled, and whether it is the current one. `None` where the platform cannot tell.
#[derive(Clone, Copy, Debug, Default, PartialEq, Eq)]
pub(crate) struct SystemInputStatus {
    pub(crate) enabled: Option<bool>,
    pub(crate) current: Option<bool>,
}

static SYSTEM_INPUT_PROBE: OnceLock<fn() -> SystemInputStatus> = OnceLock::new();

/// Installed by the platform module that can read the system input source list (`macos_input` on macOS, `linux_setup` on Linux, from their `register`); `settings.oobe_status` reports what it answers. The first installation wins. A target whose platform module installs no probe leaves the function unused, hence the allow.
#[allow(dead_code)]
pub(crate) fn set_system_input_probe(probe: fn() -> SystemInputStatus) {
    let _ = SYSTEM_INPUT_PROBE.set(probe);
}

/// The system input source status, or unknown when no platform module installed a probe.
pub(crate) fn system_input_status() -> SystemInputStatus {
    SYSTEM_INPUT_PROBE
        .get()
        .map(|probe| probe())
        .unwrap_or_default()
}

/// Answers `settings.host_paths` for the params init recorded, or says why it cannot.
pub(crate) type HostPathsResolver =
    fn(&crate::HostParams) -> Result<crate::settings::HostPaths, &'static str>;

static HOST_PATHS_RESOLVER: OnceLock<HostPathsResolver> = OnceLock::new();

/// Installed by a platform module that knows its directories better than the desktop default derived from the HostOptions document (`settings::default_host_paths`), from its `register`; `settings.host_paths` then answers what it resolves. The first installation wins. Until a platform module installs one the function is unused, hence the allow.
#[allow(dead_code)]
pub(crate) fn set_host_paths_resolver(resolver: HostPathsResolver) {
    let _ = HOST_PATHS_RESOLVER.set(resolver);
}

/// The platform's `settings.host_paths` resolver, when a platform module installed one.
pub(crate) fn host_paths_resolver() -> Option<HostPathsResolver> {
    HOST_PATHS_RESOLVER.get().copied()
}

/// Register every settings host method, once per process.
pub(crate) fn register_all() {
    static REGISTERED: Once = Once::new();
    REGISTERED.call_once(|| {
        crate::settings::register();
        #[cfg(target_os = "macos")]
        {
            crate::macos_shell::register();
            crate::macos_input::register();
            crate::macos_apps::register();
            crate::macos_translation::register();
            crate::macos_quiesce::register();
            crate::macos_typing_statistics::register();
        }
        #[cfg(windows)]
        crate::windows_shell::register();
        #[cfg(all(target_os = "linux", not(target_env = "ohos")))]
        {
            crate::linux_shell::register();
            crate::linux_runtime::register();
            crate::linux_credentials::register();
            crate::linux_dictionary::register();
            crate::linux_setup::register();
            crate::linux_data_directory::register();
        }
        crate::desktop_voice::register();
        crate::desktop_monitor::register();
    });
}
