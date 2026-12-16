use msime_host_windows::{send_grouped_key, GroupedKeyError};

/// 供 Win32 屏幕键盘使用，与共享面板走同一条焦点与租约校验路径。
#[no_mangle]
pub extern "C" fn msime_client_windows_grouped_panel_key(letter: u8) -> i32 {
    match send_grouped_key(char::from(letter)) {
        Ok(()) => 1,
        Err(GroupedKeyError::Unavailable) => 0,
        Err(GroupedKeyError::Unconfirmed) => -1,
    }
}
