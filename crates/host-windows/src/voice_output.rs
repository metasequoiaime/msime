//! Native output only; voice policy and recognition belong to the caller.

use super::{InputTarget, MAX_TEXT_BYTES};
mod paste_policy;
use windows_sys::Win32::Foundation::GlobalFree;
use windows_sys::Win32::System::DataExchange::{
    CloseClipboard, EmptyClipboard, GetClipboardOwner, GetClipboardSequenceNumber, OpenClipboard,
    RegisterClipboardFormatW, SetClipboardData,
};
use windows_sys::Win32::System::Memory::{GlobalAlloc, GlobalLock, GlobalUnlock, GMEM_MOVEABLE};
use windows_sys::Win32::System::Threading::GetCurrentProcessId;
use windows_sys::Win32::UI::WindowsAndMessaging::{
    CreateWindowExW, DestroyWindow, GetForegroundWindow, GetWindowThreadProcessId, HWND_MESSAGE,
};

fn is_external(target: InputTarget) -> bool {
    let mut process = 0;
    // SAFETY: the API validates the HWND and writes to a live local variable.
    unsafe {
        GetWindowThreadProcessId(target.0 as _, &mut process);
        process != 0 && process != GetCurrentProcessId()
    }
}

fn is_foreground(target: InputTarget) -> bool {
    // 安全性：读取前台窗口没有调用前置条件。
    unsafe { GetForegroundWindow() == target.0 as _ }
}

/// Restore an external editor, never a window owned by this panel process.
pub fn focus_external(target: InputTarget) -> bool {
    is_external(target) && super::focus(target) && is_foreground(target)
}

/// Copy bounded text and paste it into the remembered external editor.
/// Clipboard failure never sends Ctrl+V with unrelated existing contents.
/// History uses its shared UTF-8 byte budget, not the smaller SendInput budget.
pub fn paste_text(target: InputTarget, text: &str) -> bool {
    paste_text_with_limit(
        target,
        text,
        msime_client_core::clipboard::MAX_TEXT_BYTES,
        ClipboardPrivacy::Ordinary,
        focus_external,
    )
}

/// 原生剪贴板面板已恢复编辑器。收到焦点变更时拒绝向新窗口投递。
pub fn paste_foreground_text(editor: isize, text: &str) -> bool {
    paste_text_with_limit(
        InputTarget(editor),
        text,
        msime_client_core::clipboard::MAX_TEXT_BYTES,
        ClipboardPrivacy::Ordinary,
        |target| is_external(target) && is_foreground(target),
    )
}

fn paste_text_with_limit(
    target: InputTarget,
    text: &str,
    max_bytes: usize,
    privacy: ClipboardPrivacy,
    accept_target: impl Fn(InputTarget) -> bool,
) -> bool {
    if !paste_policy::valid_paste_text(text, max_bytes) {
        return false;
    }
    if !accept_target(target) {
        return false;
    }
    let Some(transfer) = write_clipboard(text, privacy) else {
        return false;
    };
    std::thread::sleep(std::time::Duration::from_millis(30));
    // 其他窗口覆盖剪贴板后，保留面板中的原文，只核对不重发。
    if !accept_target(target) || !transfer.is_current() {
        return false;
    }
    super::send_key(
        b'V' as u16,
        super::Modifiers {
            ctrl: true,
            ..Default::default()
        },
    )
}

/// Paste voice output through the same guarded external-editor path.
/// Keep the voice limit independent of the larger clipboard-history budget.
/// 识别文本不能留在任何剪贴板历史里（包括水杉自己的），所以和 Server 原生 ctrl_v 一样带上隐私标记；标记放不上就不粘贴，文字留在面板里。
pub fn paste_voice_text(target: InputTarget, text: &str) -> bool {
    paste_text_with_limit(
        target,
        text,
        MAX_TEXT_BYTES,
        ClipboardPrivacy::Voice,
        focus_external,
    )
}

/// 写剪贴板时要不要带上不进历史、不上云的标记。
#[derive(Clone, Copy, Debug, Eq, PartialEq)]
enum ClipboardPrivacy {
    /// 用户自己要复制或粘贴的内容（剪贴板历史、复制按钮），照常进系统历史。
    Ordinary,
    /// 语音识别文本：写入 `VOICE_CLIPBOARD_MARKERS`，每个值都是 DWORD 0。
    Voice,
}

/// Replace the clipboard with `text`, returning the clipboard sequence number
/// (which Windows may report as 0) once the data has been handed over.
/// The caller validates `text`; this only owns the Win32 transfer.
pub(crate) fn write_unicode_clipboard(text: &str) -> Option<u32> {
    write_clipboard(text, ClipboardPrivacy::Ordinary).map(|transfer| transfer.sequence)
}

/// 在已打开、已清空的剪贴板上放一个值为 0 的 DWORD 注册格式。失败时在这里释放分配的内存，返回 false。
///
/// # Safety
///
/// 调用线程必须正持有剪贴板（OpenClipboard 成功、EmptyClipboard 之后）。
unsafe fn set_zero_dword_format(name: &str) -> bool {
    let wide = super::wide(name);
    // SAFETY: 调用方持有剪贴板；GMEM_MOVEABLE 内存只有 SetClipboardData 成功后才交给系统，失败时在这里释放。
    unsafe {
        let format = RegisterClipboardFormatW(wide.as_ptr());
        if format == 0 {
            return false;
        }
        let memory = GlobalAlloc(GMEM_MOVEABLE, size_of::<u32>());
        if memory.is_null() {
            return false;
        }
        let value = GlobalLock(memory).cast::<u32>();
        if value.is_null() {
            GlobalFree(memory);
            return false;
        }
        value.write_unaligned(0);
        GlobalUnlock(memory);
        if SetClipboardData(format, memory).is_null() {
            GlobalFree(memory);
            return false;
        }
        true
    }
}

struct ClipboardWrite {
    owner: windows_sys::Win32::Foundation::HWND,
    sequence: u32,
}

impl ClipboardWrite {
    fn is_current(&self) -> bool {
        // 安全性：查询剪贴板所有者和序号没有调用前置条件。
        self.sequence != 0
            && unsafe {
                GetClipboardOwner() == self.owner && GetClipboardSequenceNumber() == self.sequence
            }
    }
}

impl Drop for ClipboardWrite {
    fn drop(&mut self) {
        // 安全性：这个窗口由本次操作在当前线程创建。
        unsafe { DestroyWindow(self.owner) };
    }
}

fn write_clipboard(text: &str, privacy: ClipboardPrivacy) -> Option<ClipboardWrite> {
    let units: Vec<u16> = text.encode_utf16().chain(std::iter::once(0)).collect();
    // SAFETY: STATIC is a system-provided window class. This non-visible owner
    // is created and destroyed on the current thread. A NULL clipboard owner
    // is unsuitable for EmptyClipboard followed by SetClipboardData.
    unsafe {
        let class: Vec<u16> = "STATIC\0".encode_utf16().collect();
        let owner = CreateWindowExW(
            0,
            class.as_ptr(),
            std::ptr::null(),
            0,
            0,
            0,
            0,
            0,
            HWND_MESSAGE,
            std::ptr::null_mut(),
            std::ptr::null_mut(),
            std::ptr::null(),
        );
        if owner.is_null() {
            return None;
        }
        let mut transfer = ClipboardWrite { owner, sequence: 0 };
        let memory = GlobalAlloc(GMEM_MOVEABLE, units.len() * size_of::<u16>());
        if memory.is_null() {
            return None;
        }
        let destination = GlobalLock(memory).cast::<u16>();
        if destination.is_null() {
            GlobalFree(memory);
            return None;
        }
        std::ptr::copy_nonoverlapping(units.as_ptr(), destination, units.len());
        GlobalUnlock(memory);
        let mut opened = false;
        for _ in 0..5 {
            if OpenClipboard(owner) != 0 {
                opened = true;
                break;
            }
            std::thread::sleep(std::time::Duration::from_millis(10));
        }
        // 与 Server 原生 ctrl_v 同一顺序：清空后先放标记再放正文；任何一个标记放不上就清空剪贴板、不写正文，调用方因此不会发出 Ctrl+V。
        let emptied = opened && EmptyClipboard() != 0;
        let marked = emptied
            && (privacy == ClipboardPrivacy::Ordinary
                || crate::clipboard_privacy::VOICE_CLIPBOARD_MARKERS
                    .iter()
                    .all(|name| set_zero_dword_format(name)));
        // CF_UNICODETEXT is 13; ownership of GMEM_MOVEABLE memory transfers to
        // Windows only on successful SetClipboardData. Never free it afterward.
        let transferred = marked && !SetClipboardData(13, memory).is_null();
        if emptied && !transferred {
            // 不留下只有标记、没有正文的半份写入。
            EmptyClipboard();
        }
        let closed = opened && CloseClipboard() != 0;
        if !transferred {
            GlobalFree(memory);
            return None;
        }
        if !closed {
            return None;
        }
        // 关闭之后才观察最终序号。保持所有者存活，便可识别关闭后其他窗口的写入。
        transfer.sequence = GetClipboardSequenceNumber();
        (GetClipboardOwner() == owner).then_some(transfer)
    }
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn invalid_transcripts_do_not_touch_the_clipboard() {
        let invalid_target = InputTarget(0);
        assert!(!paste_voice_text(invalid_target, ""));
        assert!(!paste_voice_text(invalid_target, "x\0y"));
        assert!(!paste_voice_text(
            invalid_target,
            &"x".repeat(MAX_TEXT_BYTES + 1)
        ));
        assert!(!focus_external(invalid_target));
    }
}
