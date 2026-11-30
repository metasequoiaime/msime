//! 跨边界的值类型和几条共用的规则：借用字符串、按 `struct_size` 收发结构体、线程局部的错误说明、把 panic 挡在边界内。

use std::borrow::Cow;
use std::cell::RefCell;
use std::ffi::{c_char, c_void, CString};
use std::mem::{size_of, MaybeUninit};

use msime_engine::EngineError;

use crate::{
    MSIME_ENGINE_INVALID_ARGUMENT, MSIME_ENGINE_NULL, MSIME_ENGINE_OK, MSIME_ENGINE_PANIC,
};

/// 库借给调用方的一段 UTF-8 文本：`len` 个字节，不以 NUL 结尾，按长度读。空串时 `ptr` 也不是 NULL。指向会话里缓存的数据，有效期见各个函数：热路径上的都到同一会话下一次改变状态的调用为止。
#[repr(C)]
#[derive(Debug, Clone, Copy)]
pub struct msime_engine_str {
    pub ptr: *const c_char,
    pub len: usize,
}

impl msime_engine_str {
    pub(crate) const EMPTY: Self = Self {
        ptr: c"".as_ptr(),
        len: 0,
    };

    pub(crate) fn borrow(text: &str) -> Self {
        if text.is_empty() {
            return Self::EMPTY;
        }
        Self {
            ptr: text.as_ptr().cast(),
            len: text.len(),
        }
    }
}

/// 一次按键、命令或选择的结果（ABI 1.0）。调用前把 `struct_size` 设为 `sizeof(msime_engine_result)`；库写入 min(调用方大小, 库内大小) 个字节，把 `struct_size` 改成写入的大小，多出的部分清零。`commit` 和 `diagnostic` 借自会话，到同一会话下一次改变状态的调用为止有效。
#[repr(C)]
#[derive(Debug, Clone, Copy)]
pub struct msime_engine_result {
    pub struct_size: u32,
    /// 引擎接管了这一键（非零）。为零时宿主按自己的规则处理，例如把字符原样交给应用。
    pub handled: u32,
    /// 有上屏文字（非零），文字在 `commit`；上屏的也可能是空串。
    pub has_commit: u32,
    /// 诊断的稳定数字码（引擎的 `DiagnosticCode`）；0 是没有诊断，0xFFFF 是表外的文字。诊断不是失败：键照样处理了，只是学习没能存下之类。
    pub diagnostic_code: u32,
    /// 调用之后的候选修订号，与 `msime_engine_state::revision` 相同。
    pub revision: u64,
    pub commit: msime_engine_str,
    /// 诊断的说明文字（英文），没有时为空串。
    pub diagnostic: msime_engine_str,
}

/// 组字状态（ABI 1.0），`msime_engine_state_get` 填写，收发规则同 `msime_engine_result`。字符串借自会话按修订号缓存的快照，`msime_engine_state_get`、`msime_engine_candidate_get` 这类只读调用不让它们失效。
#[repr(C)]
#[derive(Debug, Clone, Copy)]
pub struct msime_engine_state {
    pub struct_size: u32,
    /// 当前方案，`MSIME_ENGINE_SCHEME_*`。
    pub scheme: u32,
    /// 候选修订号：每次可能改变候选的调用都让它变，从 0 起只增不减。按下标选择和取候选时原样交回。
    pub revision: u64,
    pub candidate_count: u32,
    /// `MSIME_ENGINE_STATE_*` 的组合。
    pub flags: u32,
    /// `MSIME_ENGINE_LOCAL_MODE_*`。
    pub local_mode: u32,
    /// 组字光标在 `editing_text` 里的字节偏移。
    pub caret_byte: u32,
    /// 整句改字的光标，按 `conversion` 的字（Unicode 标量）计：光标在第 `conversion_focus_start_scalar` 个字之前，`[start, end)` 是候选替换的那一段；不在改字时两者都是 0。
    pub conversion_focus_start_scalar: u32,
    pub conversion_focus_end_scalar: u32,
    /// 给用户看的组字：全拼按音节分开（`ni'hao`），双拼默认是按键原文，本地模式与专用英文是按键原文。
    pub preedit: msime_engine_str,
    /// 按键原文（ASCII），`caret_byte` 指向它；为空就是没有在组字。
    pub editing_text: msime_engine_str,
    /// 整句改字时改好的整句，宿主在它非空时把它画在行内代替拼音。
    pub conversion: msime_engine_str,
    /// 此刻要按字符（`msime_engine_key_char`）而不是按标点交来的非字母键，见 README 的按键路由。
    pub spelling_symbols: msime_engine_str,
}

/// 一行候选（ABI 1.0），`msime_engine_candidate_get` 填写，收发规则同 `msime_engine_result`，字符串的有效期同 `msime_engine_state`。
#[repr(C)]
#[derive(Debug, Clone, Copy)]
pub struct msime_engine_candidate {
    pub struct_size: u32,
    /// 这一行的下标（就是传进来的那个）。
    pub index: u32,
    /// `MSIME_ENGINE_SOURCE_*`。
    pub source: u32,
    /// 给出这一行的方案，`MSIME_ENGINE_SCHEME_*`（五笔混拼里的拼音行是全拼）。
    pub scheme: u32,
    /// `MSIME_ENGINE_CANDIDATE_*` 的组合。
    pub flags: u32,
    /// 用户固定的位置 1..=5，没固定时 0。
    pub fixed_position: i32,
    pub word: msime_engine_str,
    /// 这一行匹配的编码，按输入的写法（全拼是带 `'` 的音节）。
    pub code: msime_engine_str,
    /// 注释：辅助码或纠错提示，没有时为空串。
    pub annotation: msime_engine_str,
    /// 纠错读出的行：用户实际打的字母；其余为空串。
    pub corrected_from: msime_engine_str,
}

/// 运行时的四个根目录（ABI 1.0），都要是绝对路径，UTF-8。库只读 min(调用方大小, 库内大小) 个字节，读不到的字段按全零处理。
#[repr(C)]
#[derive(Debug, Clone, Copy)]
pub struct msime_engine_paths {
    pub struct_size: u32,
    /// 只读的随包资源：词库、辅助码表、模型。
    pub resources: msime_engine_str,
    /// 用户数据：学习日志 `msime_user.db` 和代次目录 `dictionaries/`。
    pub user_data: msime_engine_str,
    /// 可以随时清空的缓存。
    pub cache: msime_engine_str,
    /// 代次目录，`msime_engine_prepare_runtime` 准备并交回；`msime_engine_prepare_runtime` 不读这一项，调用方可以不填。
    pub dictionaries: msime_engine_str,
}

// ---- ABI 1.2 ----
//
// 下面的类型 1.2 才有，收发规则同上（`struct_size` 打头，库按 min(调用方大小, 库内大小) 读写）；它们最初的布局就是各自的底线，`struct_size` 比它小时是 `MSIME_ENGINE_INVALID_ARGUMENT`。函数清单见 README 的「ABI 1.2」一节。

/// 一个输入句柄（ABI 1.2），`msime_engine_input_new` 建、`msime_engine_input_free` 放。不透明，只经指针使用。句柄绑定创建它的线程：从别的线程调用它的任何函数都返回 `MSIME_ENGINE_WRONG_THREAD`，同一线程上的重入调用返回 `MSIME_ENGINE_BUSY`。
pub struct msime_engine_input {
    _opaque: [u8; 0],
}

/// 一份词库访问租约（ABI 1.2），`msime_engine_lease_acquire` 取、`msime_engine_lease_release` 还。不透明，只经指针使用。租约是进程级对象，不绑定线程。
pub struct msime_engine_lease {
    _opaque: [u8; 0],
}

/// ABI 1.21：独占词库维护窗口，由 open 创建、close 释放。
#[repr(C)]
pub struct msime_engine_dictionary_writer {
    _opaque: [u8; 0],
}

/// 一次按键（ABI 1.2），交给 `msime_engine_input_key`。各字段用到哪些由 `kind`（`MSIME_ENGINE_INPUT_KEY_*`）决定，用不到的填 0。
#[repr(C)]
#[derive(Debug, Clone, Copy)]
pub struct msime_engine_key_event {
    pub struct_size: u32,
    /// `MSIME_ENGINE_INPUT_KEY_*`。
    pub kind: u32,
    /// 字符或标点的 Unicode 标量（UTF-32）。
    pub codepoint: u32,
    /// `MSIME_ENGINE_INPUT_KEY_SHIFT` 等修饰键位。
    pub modifiers: u32,
    /// `PRESS` 的按键字：`MSIME_ENGINE_KEY_CLASS_*` 与 `MSIME_ENGINE_PRESS_*` 的组合，同 `msime_client_key` 的 `key`。
    pub press: u32,
    /// 非零：这一键时大写锁定开着。库在处理这一键之前按它设好会话的大写锁定状态，同 `MSIME_ENGINE_INPUT_MODE_CAPS_LOCK`。
    pub caps_lock: u32,
    /// `PUNCT`：光标前的那个 Unicode 标量，0 表示拿不到。
    pub context_before: u32,
    /// `TOUCH`：落点所在的那份按键几何的 id。
    pub geometry_id: u32,
    /// `TOUCH`：按下点，与注册的几何同一个坐标系。
    pub x: f32,
    pub y: f32,
}

/// 一次按键、命令、选择或焦点调用的结果（ABI 1.2），对应 `msime_client_*` 派发类调用回复的 transition JSON。字符串借自句柄，到同一句柄的下一次调用为止有效。视图本身不在这里：`status` 带 `MSIME_ENGINE_INPUT_VIEW_CHANGED` 时用 `msime_engine_input_view` 读。
#[repr(C)]
#[derive(Debug, Clone, Copy)]
pub struct msime_engine_input_result {
    pub struct_size: u32,
    /// `MSIME_ENGINE_INPUT_HANDLED`、`_ALLOWS_FALLBACK`、`_VIEW_CHANGED`、`_HAS_COMMIT`、`_HAS_CURSOR_SUFFIX`、`_COUNTS_AS_TYPING`、`_COMMIT_SCRIPT_CONVERSION`、`_HAS_DIAGNOSTIC` 的组合。
    pub status: u32,
    /// 调用之后的候选代次（View.generation），选择类调用原样交回。
    pub generation: u64,
    /// 组字光标在 `preedit` 里的位置，按 Unicode 标量计（View.preedit_caret）。
    pub caret: u32,
    /// 这次选中的候选在整代候选里的位置，从 1 数；没有选择时 0。
    pub selected_position: u32,
    /// 上屏效率记下的那一行的排位，从 1 数；不计效率时 0。
    pub efficiency_rank: u32,
    /// 上屏文本末尾有几个字符（Unicode 标量）是接在选中文本后面的尾巴：结束组字的标点、顶字时打出的那个键。
    pub tail_chars: u32,
    /// FEEDBACK 下该出的声音：位 0-7 是 `MSIME_ENGINE_SOUND_CUE_*`，`KEY` 时位 8-15 是按键类别。
    pub sound_cue: u32,
    /// FEEDBACK 下这次调用的打字特效，位布局同 `msime_engine_input_typing_effect` 的回答（transition JSON 的 `feedback.typing_effect`）；没有时 0。
    pub typing_effect: u32,
    /// `MSIME_ENGINE_COMMIT_SOURCE_*`，只在 `HAS_COMMIT` 时有意义。
    pub commit_source: u32,
    /// 上屏时的方案，`MSIME_ENGINE_SCHEME_*`（`commit_context.scheme`），只在 `HAS_COMMIT` 时有意义。
    pub commit_scheme: u32,
    /// 上屏时的本地模式，`MSIME_ENGINE_LOCAL_MODE_*`（`commit_context.local_mode`），只在 `HAS_COMMIT` 时有意义。
    pub commit_local_mode: u32,
    /// 不回 transition 的那几个调用的回答：`TRAITS` 是现在生效的属性，`ACTIVATE`/`DEACTIVATE` 是 1 表示会话已选择加入生命周期；G3 的 apply/clear 是 applied 的 0/1；其余为 0。
    pub answer: u32,
    pub commit: msime_engine_str,
    /// 快捷短语指定的光标后文本，只在 `HAS_CURSOR_SUFFIX` 时有意义。
    pub commit_cursor_suffix: msime_engine_str,
    /// 调用之后给用户看的组字（View.preedit）。
    pub preedit: msime_engine_str,
    /// 诊断文字，只在 `HAS_DIAGNOSTIC` 时有意义。
    pub diagnostic: msime_engine_str,
}

/// 句柄当前的视图（ABI 1.2），`msime_engine_input_view` 填写；字符串借自句柄，到同一句柄的下一次调用为止有效。这里只有画组字区和候选窗的热路径字段，完整的 View（候选的译文、`nine_key_spellings`、标点样式等）用 `msime_engine_input_view_json` 取，它与 `msime_client_view` 逐字节相同。
#[repr(C)]
#[derive(Debug, Clone, Copy)]
pub struct msime_engine_input_view_data {
    pub struct_size: u32,
    /// `MSIME_ENGINE_VIEW_*` 的组合。
    pub flags: u32,
    /// 候选代次，选择和取候选时原样交回。
    pub generation: u64,
    /// `MSIME_ENGINE_SCHEME_*`。
    pub scheme: u32,
    /// `MSIME_ENGINE_LOCAL_MODE_*`。
    pub local_mode: u32,
    /// `MSIME_ENGINE_KEY_GRID_*`（View.key_grid）。
    pub key_grid: u32,
    /// 组字光标在 `editing_text` 里的字节偏移（View.caret_position）。
    pub caret_byte: u32,
    /// 组字光标在 `preedit` 里的位置，按 Unicode 标量计（View.preedit_caret）。
    pub preedit_caret: u32,
    /// 整句改字的光标与那一段的结尾，按 `conversion` 的 Unicode 标量计。
    pub conversion_focus_start: u32,
    pub conversion_focus_end: u32,
    /// 当前页、每页行数、总页数（View.page、page_size、page_count）。
    pub page: u32,
    pub page_size: u32,
    pub page_count: u32,
    /// 这一页的行数，`msime_engine_input_candidate` 的 `row` 小于它。
    pub candidate_count: u32,
    /// 高亮行在这一页里的行号，没有时 `MSIME_ENGINE_NO_ROW`。
    pub highlighted: u32,
    pub preedit: msime_engine_str,
    /// 按键原文（ASCII），`caret_byte` 指向它。
    pub editing_text: msime_engine_str,
    pub phrase_prefix: msime_engine_str,
    pub reading: msime_engine_str,
    pub display_reading: msime_engine_str,
    pub conversion: msime_engine_str,
    pub caret_edit_prefix: msime_engine_str,
    pub spelling_symbols: msime_engine_str,
    pub nine_key_reading: msime_engine_str,
    pub nine_key_strokes: msime_engine_str,
    pub grid_helpcode_display: msime_engine_str,
}

/// 当前页的一行候选（ABI 1.2），`msime_engine_input_candidate` 填写，字符串的有效期同 `msime_engine_input_view_data`。
#[repr(C)]
#[derive(Debug, Clone, Copy)]
pub struct msime_engine_input_candidate_data {
    pub struct_size: u32,
    /// `MSIME_ENGINE_INPUT_CANDIDATE_*` 的组合。
    pub flags: u32,
    /// 这一行所属的代次（Candidate.id.generation）。
    pub generation: u64,
    /// 这一行在页里的行号（就是传进来的那个）。
    pub row: u32,
    /// 这一行在整代候选里的座位（Candidate.id.index），交给 `msime_engine_input_select` 的 `index`。
    pub seat: u32,
    /// `MSIME_ENGINE_SOURCE_*`。
    pub source: u32,
    /// 用户固定的位置 1..=5，没固定时 0。
    pub fixed_position: u32,
    pub text: msime_engine_str,
    pub code: msime_engine_str,
    pub annotation: msime_engine_str,
    /// 候选译文，没有时为空串。
    pub translation: msime_engine_str,
    /// 脚本插件给这一行加的注释，没有时为空串。
    pub script_annotation: msime_engine_str,
}

/// 一次焦点类调用（ABI 1.2），交给 `msime_engine_input_focus`。
#[repr(C)]
#[derive(Debug, Clone, Copy)]
pub struct msime_engine_field {
    pub struct_size: u32,
    /// `MSIME_ENGINE_FOCUS`、`_BLUR`、`_ACTIVATE`、`_DEACTIVATE` 或 `_TRAITS`。
    pub op: u32,
    /// `TRAITS` 时的字段属性，`MSIME_ENGINE_TRAIT_*` 的组合；其余 op 不读。
    pub traits: u32,
}

/// 停顿重排的一步（ABI 1.2），`msime_engine_input_settled_start`、`_settled_poll`、`_settled_rerank` 填写，对应 `msime_client_*_settled_rerank` 回复的 JSON（msime_client.h:985-999）。
#[repr(C)]
#[derive(Debug, Clone, Copy)]
pub struct msime_engine_settled_result {
    pub struct_size: u32,
    /// `MSIME_ENGINE_SETTLED_*`。
    pub status: u32,
    /// `PENDING` 时轮询用的令牌；其余为 0。
    pub token: u64,
    /// 候选顺序变了（非零）。
    pub moved: u32,
    /// 当前组字和配置已经评过分（非零）。
    pub current: u32,
    /// 这一步交回了新的视图（回复 JSON 里有 `view`），用 `msime_engine_input_view` 读。
    pub view_changed: u32,
    /// 把结构体补齐到 8 字节的倍数，库写 0。
    pub padding: u32,
}

/// 读回一个插件的持久存储（`persist_data`）：把内容写进 `buffer`（容量 `capacity`，库给足存储上限），长度写进 `*len`，存储代次写进 `*epoch`。返回 `MSIME_ENGINE_STORAGE_SAVED` 表示读到了（没有存储时长度为 0），`MSIME_ENGINE_STORAGE_FAILED` 时按空的处理。只在句柄的线程上调用。
pub type msime_engine_storage_read = Option<
    unsafe extern "C" fn(
        context: *mut c_void,
        plugin_id: *const c_char,
        plugin_id_len: usize,
        buffer: *mut u8,
        capacity: usize,
        len: *mut usize,
        epoch: *mut u64,
    ) -> i32,
>;

/// 把一个插件的持久存储整份换成 `bytes`（`len` 为 0 时删掉）。`epoch` 是成功读回时拿到的代次，宿主在插件目录的锁里核对授权和代次再写。返回 `MSIME_ENGINE_STORAGE_SAVED`、`_REFUSED` 或 `_FAILED`。只在句柄的 owner 线程、显式 flush、失焦、替换或释放的安全点调用，不在按键路径或后台线程调用；异线程的 flush 只登记统计刷新。`REFUSED` 清空插件缓冲，`FAILED` 保留脏缓冲供重试，不把输入内容写进诊断。
pub type msime_engine_storage_write = Option<
    unsafe extern "C" fn(
        context: *mut c_void,
        plugin_id: *const c_char,
        plugin_id_len: usize,
        epoch: u64,
        bytes: *const u8,
        len: usize,
    ) -> i32,
>;

/// 脚本插件持久存储的回调（ABI 1.2），交给 `msime_engine_input_scripts_set`。授权和存储代次由宿主（Go）管，库不读授权文件（设计 10.3 节 G5）。库在 `msime_engine_input_scripts_set` 期间复制这个结构体；`context` 和两个回调要一直有效，直到成功释放句柄或成功 `scripts_set` 替换。`STORAGE` 失败后句柄和旧上下文仍有效，宿主必须保留 worker 和旧上下文以重试；只有返回 `OK` 才能销毁旧上下文。回调内重入 free、set 或 flush 返回 `BUSY`，回调不得 panic 或跨语言展开。
#[repr(C)]
#[derive(Debug, Clone, Copy)]
pub struct msime_engine_script_storage {
    pub struct_size: u32,
    /// 原样交给两个回调，库不碰它。
    pub context: *mut c_void,
    pub read: msime_engine_storage_read,
    pub write: msime_engine_storage_write,
}

/// 按 `struct_size` 收发的结构体。
pub(crate) trait Sized1: Copy {
    /// ABI 1.0 布局的大小；调用方给的 `struct_size` 不能比它小。在 1.0 之后追加字段时把它固定成 1.0 最后一个字段的结束偏移，不要跟着 `size_of` 变。
    const V1_SIZE: usize;
}

macro_rules! sized1 {
    ($($name:ident),*) => {$(
        impl Sized1 for $name {
            const V1_SIZE: usize = size_of::<$name>();
        }
    )*};
}
sized1!(
    msime_engine_result,
    msime_engine_state,
    msime_engine_candidate,
    msime_engine_paths,
    msime_engine_key_event,
    msime_engine_input_result,
    msime_engine_input_view_data,
    msime_engine_input_candidate_data,
    msime_engine_field,
    msime_engine_settled_result,
    msime_engine_script_storage
);

// 输出结构体按字节整块复制，所以不能有填充：填充字节的值是未定义的。每个断言都是字段大小之和。
const _: () = {
    let word = size_of::<msime_engine_str>();
    assert!(size_of::<msime_engine_result>() == 4 * 4 + 8 + 2 * word);
    assert!(size_of::<msime_engine_state>() == 4 * 2 + 8 + 4 * 6 + 4 * word);
    assert!(size_of::<msime_engine_candidate>() == 4 * 6 + 4 * word);
    assert!(size_of::<msime_engine_input_result>() == 4 * 2 + 8 + 4 * 10 + 4 * word);
    assert!(size_of::<msime_engine_input_view_data>() == 4 * 2 + 8 + 4 * 12 + 11 * word);
    assert!(size_of::<msime_engine_input_candidate_data>() == 4 * 2 + 8 + 4 * 4 + 5 * word);
    assert!(size_of::<msime_engine_settled_result>() == 4 * 2 + 8 + 4 * 4);
};

/// 失败的状态码和说明文字。
#[derive(Debug)]
pub(crate) struct Failure {
    pub code: i32,
    pub message: Cow<'static, str>,
}

impl Failure {
    pub(crate) fn new(code: i32, message: impl Into<Cow<'static, str>>) -> Self {
        Self {
            code,
            message: message.into(),
        }
    }

    pub(crate) fn invalid(message: impl Into<Cow<'static, str>>) -> Self {
        Self::new(MSIME_ENGINE_INVALID_ARGUMENT, message)
    }

    pub(crate) fn null(what: &'static str) -> Self {
        Self::new(MSIME_ENGINE_NULL, what)
    }
}

impl From<EngineError> for Failure {
    fn from(error: EngineError) -> Self {
        Self::new(error.code().value() as i32, error.to_string())
    }
}

pub(crate) type Outcome<T = ()> = Result<T, Failure>;

thread_local! {
    /// 本线程上一次失败的说明；成功的调用把它清掉。`None` 时 `msime_engine_last_error` 给空串，按键路径上因此不分配。
    static LAST_ERROR: RefCell<Option<CString>> = const { RefCell::new(None) };
}

/// 本线程的说明文字；有效到本线程下一次调用这个库（`msime_engine_last_error` 本身除外）。
pub(crate) fn last_error() -> *const c_char {
    LAST_ERROR.with(|slot| {
        slot.borrow()
            .as_ref()
            .map_or(c"".as_ptr(), |message| message.as_ptr())
    })
}

fn set_last_error(message: Option<&str>) {
    let message = message.map(|text| {
        // 说明文字里不会有 NUL；万一有，换掉而不是丢掉整条。
        CString::new(text.replace('\0', "\u{fffd}")).unwrap_or_default()
    });
    LAST_ERROR.with(|slot| *slot.borrow_mut() = message);
}

/// 进入库的每个入口都经这里：清掉上一条说明，把 panic 挡在边界内，失败时记下说明并交回状态码。会话级的 panic 另由 `session::with_session` 作废会话。
pub(crate) fn guard(body: impl FnOnce() -> Outcome) -> i32 {
    set_last_error(None);
    let outcome = match std::panic::catch_unwind(std::panic::AssertUnwindSafe(body)) {
        Ok(outcome) => outcome,
        Err(payload) => Err(Failure::new(
            MSIME_ENGINE_PANIC,
            panic_message(payload.as_ref()),
        )),
    };
    match outcome {
        Ok(()) => MSIME_ENGINE_OK,
        Err(failure) => {
            set_last_error(Some(&failure.message));
            failure.code
        }
    }
}

pub(crate) fn panic_message(payload: &(dyn std::any::Any + Send)) -> String {
    let detail = payload
        .downcast_ref::<&str>()
        .copied()
        .or_else(|| payload.downcast_ref::<String>().map(String::as_str))
        .unwrap_or("non-string payload");
    format!("internal panic: {detail}")
}

/// 借用的输入文本：`(ptr, len)`，UTF-8，不要求 NUL 结尾。`ptr` 为 NULL 时只接受 `len == 0`，当作空串。
///
/// # Safety
/// `ptr` 非空时指向至少 `len` 个可读字节，调用期间不变。
pub(crate) unsafe fn input_str<'a>(
    ptr: *const c_char,
    len: usize,
    what: &'static str,
) -> Outcome<&'a str> {
    if ptr.is_null() {
        return if len == 0 {
            Ok("")
        } else {
            Err(Failure::null(what))
        };
    }
    // SAFETY: 调用方保证 `ptr` 指向 `len` 个可读字节。
    let bytes = unsafe { std::slice::from_raw_parts(ptr.cast::<u8>(), len) };
    std::str::from_utf8(bytes).map_err(|_| Failure::invalid(format!("{what} is not UTF-8")))
}

/// 结构体里的一个输入字符串字段。
///
/// # Safety
/// 同 [`input_str`]。
pub(crate) unsafe fn field_str<'a>(
    value: msime_engine_str,
    what: &'static str,
) -> Outcome<&'a str> {
    // SAFETY: 转交给 `input_str`，前提相同。
    unsafe { input_str(value.ptr, value.len, what) }
}

/// 读调用方交来的输入结构体：只读它声称的大小与库内大小中较小的那部分，其余按全零。
///
/// # Safety
/// `input` 非空时按 `T` 对齐，至少可读它开头的 `struct_size` 指出的字节数。
pub(crate) unsafe fn read_sized<T: Sized1>(input: *const T, what: &'static str) -> Outcome<T> {
    if input.is_null() {
        return Err(Failure::null(what));
    }
    // SAFETY: 非空且对齐，开头四个字节是 `struct_size`。
    let caller = unsafe { input.cast::<u32>().read() } as usize;
    if caller < T::V1_SIZE {
        return Err(Failure::invalid(format!(
            "{what}: struct_size is smaller than the ABI 1.0 layout"
        )));
    }
    let mut value = MaybeUninit::<T>::zeroed();
    // SAFETY: 两边都至少有 `min(caller, size_of::<T>())` 个字节；全零对这些 `repr(C)` 类型（整数和裸指针）是合法值。
    unsafe {
        std::ptr::copy_nonoverlapping(
            input.cast::<u8>(),
            value.as_mut_ptr().cast::<u8>(),
            caller.min(size_of::<T>()),
        );
        Ok(value.assume_init())
    }
}

/// 调用方给的输出结构体声明的大小；比 1.0 的布局还小时失败。
///
/// # Safety
/// `output` 非空，按 `T` 对齐，开头四个字节可读。
unsafe fn output_size<T: Sized1>(output: *const T, what: &'static str) -> Outcome<usize> {
    // SAFETY: 调用方的前提，开头四个字节是调用方填的 `struct_size`。
    let caller = unsafe { output.cast::<u32>().read() } as usize;
    if caller < T::V1_SIZE {
        return Err(Failure::invalid(format!(
            "{what}: struct_size is smaller than the ABI 1.0 layout"
        )));
    }
    Ok(caller)
}

/// 改变会话之前核对可选的输出结构体（NULL 表示调用方不要结果）：`struct_size` 太小的调用在这里就被拒绝，会话原样不动，不会出现键已经处理、上屏文字却交不回去的情况。
///
/// # Safety
/// `output` 是 NULL，或按 `T` 对齐、开头四个字节可读。
pub(crate) unsafe fn check_output<T: Sized1>(output: *const T, what: &'static str) -> Outcome {
    if output.is_null() {
        return Ok(());
    }
    // SAFETY: 调用方的前提。
    unsafe { output_size(output, what) }.map(|_| ())
}

/// 把输出结构体写给调用方：写 min(调用方大小, 库内大小) 个字节，`struct_size` 改成写入的大小，调用方多出的部分清零。
///
/// # Safety
/// `output` 非空时按 `T` 对齐，开头的 `struct_size` 是调用方这块内存的真实大小，整块可写。
pub(crate) unsafe fn write_sized<T: Sized1>(
    output: *mut T,
    mut value: T,
    what: &'static str,
) -> Outcome {
    if output.is_null() {
        return Err(Failure::null(what));
    }
    // SAFETY: 非空且对齐，调用方的前提。
    let caller = unsafe { output_size(output, what) }?;
    let written = caller.min(size_of::<T>());
    // SAFETY: 每个输出类型都以 `u32 struct_size` 开头（`repr(C)`），这里改写的就是它。
    unsafe {
        std::ptr::addr_of_mut!(value)
            .cast::<u32>()
            .write(written as u32)
    };
    // SAFETY: 输出类型没有填充（见上面的断言），按字节读 `value` 不会读到未初始化的内存；调用方保证 `caller` 个字节可写。
    unsafe {
        std::ptr::copy_nonoverlapping(
            std::ptr::addr_of!(value).cast::<u8>(),
            output.cast::<u8>(),
            written,
        );
        if caller > written {
            std::ptr::write_bytes(output.cast::<u8>().add(written), 0, caller - written);
        }
    }
    Ok(())
}

/// 交给调用方、由 `msime_engine_string_free` 释放的字符串。
pub(crate) fn owned_string(text: String) -> *mut c_char {
    CString::new(text.replace('\0', "\u{fffd}"))
        .unwrap_or_default()
        .into_raw()
}

/// 写给调用方的 `char**` 输出参数。
///
/// # Safety
/// `output` 非空时可写一个指针。
pub(crate) unsafe fn write_owned(output: *mut *mut c_char, text: String) {
    if !output.is_null() {
        // SAFETY: 调用方保证可写。
        unsafe { output.write(owned_string(text)) };
    }
}
