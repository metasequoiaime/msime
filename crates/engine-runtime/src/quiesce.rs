//! 词库静默租约（`<user_data>/.msime-dictionary-quiesce`）的读取：设置窗口和 `msime-mcp` 维护词库时写下这份租约（client-services 的 `dictionary/quiesce.rs`），输入宿主在租约有效期间关掉会话、不开新会话。这里的读法与 C++ 宿主的 `dictionary_quiesced` 和 `dictionary_quiesce_lease_live`（`platforms/common/DictionaryQuiesceLease.h`、`DictionaryQuiesceLeaseFormat.h`）相同，给经 libmsime_engine 读租约的进程用。
//!
//! - 路径必须是绝对路径；租约路径上任何一级是符号链接（受信任的系统别名除外）就当作没有租约，最后一级不跟随符号链接，打开时不阻塞（预先放好的 FIFO 不会卡住宿主的定时器），打开的不是只有一个硬链接的普通文件也当作没有租约。
//! - 最多读 [`MAX_LEASE_BYTES`] 字节，与 C++ 的 `kDictionaryQuiesceLeaseMaxBytes`（Windows TIP 的读法）相同；更大的文件不拒绝，只看开头。Linux 和 macOS 的 C++ 宿主只读前 31 字节：两者只在第一行的数字超过 31 位时可能不同，而那样的值只能以 0 开头，没有写者这样写。
//! - 第一行（读到换行为止）是以 Unix 毫秒表示的过期时间，只能是数字；过期时间晚于现在、又不比现在晚过 [`MAX_LEASE_MS`] 时租约有效。过期了、远得不像真实租约（时钟跳变或者别处放来的文件）、读不出或格式不对，都当作没有租约。
//! - 写者暂存的 `.msime-dictionary-quiesce.<n>` 不是租约，改名到位的那一份才是。

use std::io::{self, Read};
use std::path::Path;
use std::time::{SystemTime, UNIX_EPOCH};

/// 租约的文件名，与 C++ 的 `kDictionaryQuiesceLeaseName` 和 client-services 的 `LEASE_NAME` 相同。
pub const LEASE_NAME: &str = ".msime-dictionary-quiesce";
/// 有效租约的过期时间最多比现在晚这么多毫秒，与 C++ 的 `kDictionaryQuiesceLeaseMaxMs` 相同。
pub const MAX_LEASE_MS: i64 = 30_000;
/// 最多读这么多字节，与 C++ 的 `kDictionaryQuiesceLeaseMaxBytes` 相同。
pub const MAX_LEASE_BYTES: u64 = 256;

/// 租约内容在 `now_ms`（Unix 毫秒）时是否有效，与 C++ 的 `dictionary_quiesce_lease_live` 逐字节相同。
pub fn lease_live(contents: &[u8], now_ms: i64) -> bool {
    let mut expiry: i64 = 0;
    let mut digits = false;
    for &byte in contents {
        if byte == b'\n' {
            break;
        }
        if !byte.is_ascii_digit() || expiry > (i64::MAX - 9) / 10 {
            return false;
        }
        expiry = expiry * 10 + i64::from(byte - b'0');
        digits = true;
    }
    digits && expiry > now_ms && expiry - now_ms <= MAX_LEASE_MS
}

/// `user_data` 现在是否有有效的静默租约。
pub fn quiesce_state(user_data: &Path) -> bool {
    quiesce_state_at(user_data, now_ms())
}

/// `user_data` 在 `now_ms`（Unix 毫秒）时是否有有效的静默租约，与 C++ 的 `dictionary_quiesced` 相同；读不了一律当作没有租约。
pub fn quiesce_state_at(user_data: &Path, now_ms: i64) -> bool {
    if !user_data.is_absolute() {
        return false;
    }
    read_lease(&user_data.join(LEASE_NAME)).is_ok_and(|contents| lease_live(&contents, now_ms))
}

fn read_lease(path: &Path) -> io::Result<Vec<u8>> {
    msime_path_trust::reject_symlinked_components(path)?;
    let mut options = std::fs::OpenOptions::new();
    options.read(true);
    #[cfg(unix)]
    {
        use std::os::unix::fs::OpenOptionsExt;
        // A planted FIFO must not block the caller's timer while it is opened.
        options.custom_flags(libc::O_NOFOLLOW | libc::O_CLOEXEC | libc::O_NONBLOCK);
    }
    #[cfg(windows)]
    {
        use std::os::windows::fs::OpenOptionsExt;
        const FILE_FLAG_OPEN_REPARSE_POINT: u32 = 0x0020_0000;
        options.custom_flags(FILE_FLAG_OPEN_REPARSE_POINT);
    }
    let file = options.open(path)?;
    if !file.metadata()?.is_file() || !crate::support::links::has_single_link(&file)? {
        return Err(io::Error::new(
            io::ErrorKind::InvalidInput,
            "the dictionary quiesce lease is not a single-link regular file",
        ));
    }
    let mut contents = Vec::new();
    file.take(MAX_LEASE_BYTES).read_to_end(&mut contents)?;
    Ok(contents)
}

/// 现在的 Unix 毫秒，与 C++ 的 `dictionary_quiesce_now_ms` 相同。
fn now_ms() -> i64 {
    SystemTime::now()
        .duration_since(UNIX_EPOCH)
        .map_or(0, |elapsed| {
            i64::try_from(elapsed.as_millis()).unwrap_or(i64::MAX)
        })
}
