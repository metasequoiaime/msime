//! 桌面脚本插件的沙箱运行时（`scripts` 特性），由 crates/script-runtime 并入。
//!
//! 解释器只在打开 `scripts` 特性、并且是桌面目标（macOS、Windows、非 ohos 的 Linux）时编译：下面每一项都带同一个 cfg，iOS、Android 和 wasm32 上即使打开特性也没有解释器。[`host`] 不带这个 cfg，桌面的 `ScriptSet` 和其余情况下的空实现都放在那里。
//!
//! - [`abi`]：ABI v1 的契约：能力、钩子、字段编号、import 白名单和返回码。
//! - [`compile`]/[`validate`]：写死的 wasmi `Config`（Eager 编译、关闭不允许的提案、fuel 计量、栈限制）和模块校验（导出、import 白名单、双向的静态最小权限）。导入时和加载时用同一份。
//! - [`ScriptInstance`]：每会话每插件一个实例，按轮和按钩子的固定 fuel 配额、`StoreLimits` 卡死的线性内存、`before_commit` 和 `command` 的快照复位、观察类 import，以及修改类 import 暂存、校验过的动作（[`Actions`]，含 `command` 给出的行和 `candidates_insert` 插的行）。
//! - [`Resources`]：宿主交进来的设置项的值、随包数据和持久存储缓冲（[`Storage`]）。运行时不读写任何文件。
//!
//! 接口不带泛型：宿主（host-api）、client-services 和 pack-tool 都只看到这里的具体类型，wasmi 不出现在它们的签名里。
//!
//! fuel 是确定的：一个钩子烧掉多少 fuel 只取决于 wasmi 的版本和特性、`module` 里写死的 `Config`、import 的计费（`instance` 的 `charge`）和 [`limits`] 的常量。改动其中任何一项都会改变已发布插件的通过或陷入结果，`tests.rs` 里的 `fuel_contract_*` 测试把几段固定模块在每个钩子上的 fuel 和这些常量钉住。

#[cfg(all(
    feature = "scripts",
    any(
        target_os = "macos",
        target_os = "windows",
        all(target_os = "linux", not(target_env = "ohos"))
    )
))]
pub mod abi;
#[cfg(all(
    feature = "scripts",
    any(
        target_os = "macos",
        target_os = "windows",
        all(target_os = "linux", not(target_env = "ohos"))
    )
))]
mod instance;
#[cfg(all(
    feature = "scripts",
    any(
        target_os = "macos",
        target_os = "windows",
        all(target_os = "linux", not(target_env = "ohos"))
    )
))]
pub mod limits;
#[cfg(all(
    feature = "scripts",
    any(
        target_os = "macos",
        target_os = "windows",
        all(target_os = "linux", not(target_env = "ohos"))
    )
))]
mod module;

pub mod host;

// 测试的模块用 WAT 写，要 wasmi 的 `wat` 特性，所以只在 `scripts-test-support` 下编译。
#[cfg(all(
    test,
    feature = "scripts-test-support",
    any(
        target_os = "macos",
        target_os = "windows",
        all(target_os = "linux", not(target_env = "ohos"))
    )
))]
mod tests;

#[cfg(all(
    feature = "scripts",
    any(
        target_os = "macos",
        target_os = "windows",
        all(target_os = "linux", not(target_env = "ohos"))
    )
))]
pub use abi::{Capability, CapabilityRuleError, CapabilitySet, Hook, HookSet};
#[cfg(all(
    feature = "scripts",
    any(
        target_os = "macos",
        target_os = "windows",
        all(target_os = "linux", not(target_env = "ohos"))
    )
))]
pub use instance::{
    ActionSink, Actions, CandidateRow, Candidates, CommandEvent, CommitTexts, Composition,
    DebugSinks, Event, Failure, InitFailure, LocalTime, LogSink, Outcome, Resources, Scalars,
    ScriptInstance, Storage,
};
#[cfg(all(
    feature = "scripts-test-support",
    any(
        target_os = "macos",
        target_os = "windows",
        all(target_os = "linux", not(target_env = "ohos"))
    )
))]
#[doc(hidden)]
pub use module::compile_text;
#[cfg(all(
    feature = "scripts",
    any(
        target_os = "macos",
        target_os = "windows",
        all(target_os = "linux", not(target_env = "ohos"))
    )
))]
pub use module::{compile, validate, Declaration, ModuleError, ScriptModule};

// 模块缓存是进程级的，由后台编译线程填充、各会话线程读取，所以 `Module` 必须能跨线程共享。wasmi 2.0.0 的 `Module` 是 `Arc<ModuleInner>`，这条断言在编译期确认它确实是 Send + Sync；不成立时退回在会话线程的 focus 路径上编译。
#[cfg(all(
    feature = "scripts",
    any(
        target_os = "macos",
        target_os = "windows",
        all(target_os = "linux", not(target_env = "ohos"))
    )
))]
const _: fn() = || {
    fn shared_across_threads<T: Send + Sync>() {}
    shared_across_threads::<wasmi::Module>();
    shared_across_threads::<ScriptModule>();
};
