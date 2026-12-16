use msime_client_core::clipboard::MAX_TEXT_BYTES;

/// 将选中的本地历史文本粘贴到调用方已核对的前台编辑器。
///
/// # Safety
/// 非空的 `text` 指针必须可读 `length` 字节。
#[no_mangle]
pub unsafe extern "C" fn msime_client_windows_paste_clipboard_text(
    editor: isize,
    text: *const u8,
    length: usize,
) -> bool {
    if editor == 0 || text.is_null() || length == 0 || length > MAX_TEXT_BYTES {
        return false;
    }
    // 安全性由调用契约保证，长度已核对。
    let bytes = unsafe { std::slice::from_raw_parts(text, length) };
    std::str::from_utf8(bytes)
        .is_ok_and(|text| msime_host_windows::paste_foreground_text(editor, text))
}
