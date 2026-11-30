//! 本库编译到的宿主平台，以及打字偏好按平台区分的那几个答案。
//!
//! [`Platform`] 与 client-core 的 `host_surface::HostPlatform` 一一对应（变体和 serde 名字相同，client-core 提供两个方向的 `From`）：按键路径和 typing-fields.json 的 `by_platform` 只用这里的枚举，不依赖 client-core。

use serde::{Deserialize, Serialize};

/// 宿主平台。serde 名字（`windows`、`macos`、`linux`、`android`、`ios`、`harmony`）也是 typing-fields.json 里 `by_platform` 的键。
#[derive(Clone, Copy, Debug, Eq, PartialEq, Serialize, Deserialize)]
#[serde(rename_all = "kebab-case")]
pub enum Platform {
    Windows,
    Macos,
    Linux,
    Android,
    Ios,
    /// HarmonyOS 手机宿主，与触屏宿主同组。
    Harmony,
}

impl Platform {
    /// Every platform, in the order of the variants.
    pub const ALL: [Self; 6] = [
        Self::Windows,
        Self::Macos,
        Self::Linux,
        Self::Android,
        Self::Ios,
        Self::Harmony,
    ];

    /// 这个宿主每页最多排几个候选：macOS、Linux 和 Android 排得下 [`crate::prefs::types::MAX_CANDIDATE_PAGE_SIZE`]（十个），Windows、iOS 和 HarmonyOS 排九个。
    pub fn max_candidate_page_size(self) -> u8 {
        match self {
            Self::Macos | Self::Linux | Self::Android => {
                crate::prefs::types::MAX_CANDIDATE_PAGE_SIZE
            }
            Self::Windows | Self::Ios | Self::Harmony => 9,
        }
    }

    /// 这个宿主是否显示上屏后联想（偏好 `next_word_prediction`）：宿主要能在没有预编辑时显示候选，并像普通候选一样选中联想。今天每个宿主都接好了。
    pub fn shows_next_word_prediction(self) -> bool {
        matches!(
            self,
            Self::Android | Self::Linux | Self::Macos | Self::Windows | Self::Ios | Self::Harmony
        )
    }

    /// The serde name, which is also the `by_platform` key in typing-fields.json.
    pub fn as_str(self) -> &'static str {
        match self {
            Self::Windows => "windows",
            Self::Macos => "macos",
            Self::Linux => "linux",
            Self::Android => "android",
            Self::Ios => "ios",
            Self::Harmony => "harmony",
        }
    }
}

/// 本库编译到的宿主平台：每个原生宿主链接的都是为自己的平台编出的库，所以按编译目标判断。OpenHarmony 报告 `target_os = "linux"`，要在 Linux 之前按 `target_env = "ohos"` 认出来。
pub fn compiled_platform() -> Platform {
    if cfg!(target_os = "ios") {
        Platform::Ios
    } else if cfg!(target_os = "android") {
        Platform::Android
    } else if cfg!(target_env = "ohos") {
        Platform::Harmony
    } else if cfg!(target_os = "macos") {
        Platform::Macos
    } else if cfg!(windows) {
        Platform::Windows
    } else {
        Platform::Linux
    }
}
