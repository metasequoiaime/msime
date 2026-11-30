//! 脚本插件在沙箱外要碰的一切：授权文件、设置文件、包清单和模块、持久存储、健康文件的写出、系统随机数和本地时钟。engine-runtime 自己不读写这些文件，也不读授权；磁盘模式经宿主交进来的 [`ScriptStore`]，已解析 owner 模式只在命令投递时自行取得系统随机数和本地时间。
//!
//! host-api 在 client-services 之上实现它（`plugins::script_grants`、`script_settings`、`script_commands`、`script_pack`、`script_storage` 和 client-core 的 `file_lock::replace_private_file`）；G5 的 C ABI 用独立的 owner 已解析模式，不把外国回调上下文伪装成这个可跨线程的文件 store。这里的结果类型只带 `ScriptSet` 和进程级部分真正用到的字段。

use crate::scripts::{CapabilitySet, Declaration, LocalTime};
use serde_json::{Map, Value};
use std::collections::BTreeMap;
use std::io;
use std::path::{Path, PathBuf};

pub(super) fn system_random_bytes(out: &mut [u8]) -> bool {
    getrandom::fill(out).is_ok()
}

pub(super) fn system_local_time() -> Option<LocalTime> {
    let now = time::OffsetDateTime::now_local().ok()?;
    let year = u32::try_from(now.year()).ok()?;
    Some(LocalTime {
        date: year * 10_000 + u32::from(u8::from(now.month())) * 100 + u32::from(now.day()),
        minute: u16::from(now.hour()) * 60 + u16::from(now.minute()),
        weekday: now.weekday().number_from_monday(),
        utc_offset_minutes: now.offset().whole_minutes(),
    })
}

/// 宿主对脚本插件文件的实现。进程级的后台线程（编译、写健康文件、写存储）也用它，所以要能跨线程共享。
pub trait ScriptStore: Send + Sync {
    /// 授权文件的路径，只用来取文件戳（client-services 的 `script_grants::document_path`）。
    fn grants_path(&self, root: &Path) -> PathBuf;

    /// 当前的授权，只带会运行的条目（client-services 的 `script_grants::read` 加 `ScriptGrants::enabled`）。
    fn read_grants(&self, root: &Path) -> Grants;

    /// 设置文件的路径，只用来取文件戳（`script_settings::document_path`）。
    fn settings_path(&self, root: &Path) -> PathBuf;

    /// 当前的设置值和存储代次（`script_settings::read`）。
    fn read_settings(&self, root: &Path) -> Settings;

    /// 脚本包 `id` 的清单文件（`pack_directory(root, BuiltinDirs::packs(builtin_packs), PluginKind::Script, id)` 下的 `MANIFEST_FILE`），只用来取文件戳；`id` 解析不出目录时为 `None`。
    fn manifest_path(&self, root: &Path, builtin_packs: Option<&Path>, id: &str)
        -> Option<PathBuf>;

    /// 插件 `id` 交给输入法的 `/` 指令（`script_commands::granted_commands_of`）。
    fn granted_commands_of(
        &self,
        root: &Path,
        builtin_packs: Option<&Path>,
        id: &str,
        granted: CapabilitySet,
    ) -> Vec<Command>;

    /// 用操作系统的 CSPRNG 填满 `out`；取不到时返回 false（`script_commands::random_bytes`）。
    fn random_bytes(&self, out: &mut [u8]) -> bool;

    /// 只读清单的已安装脚本包（`script_pack::declared`）：它申请的能力，和清单里每一项设置按 `stored` 交给插件的值（`script_pack::setting_values`）。清单载入不了时是错误。
    fn declared(
        &self,
        root: &Path,
        builtin_packs: Option<&Path>,
        id: &str,
        stored: &Map<String, Value>,
    ) -> Result<Declared, String>;

    /// 读出脚本包 `id` 的清单、模块和数据文件，不编译（`script_pack::load`）。后台编译线程用它。
    fn load(
        &self,
        root: &Path,
        builtin_packs: Option<&Path>,
        id: &str,
    ) -> Result<LoadedScript, String>;

    /// 插件 `id` 的持久存储现在的内容；没有或读不了时为空（`script_storage::read`）。
    fn read_storage(&self, root: &Path, id: &str) -> Vec<u8>;

    /// 把插件 `id` 的存储整份换成 `bytes`（`script_storage::write`）。授权和存储代次 `epoch` 在插件目录的锁里由实现核对，engine-runtime 从不自己读授权来决定能不能写。
    fn write_storage(&self, root: &Path, id: &str, epoch: u64, bytes: &[u8])
        -> io::Result<Written>;

    /// 原子替换一个私有文件（client-core 的 `file_lock::replace_private_file`）。健康文件经它写出。
    fn replace_private_file(&self, path: &Path, contents: &[u8]) -> io::Result<()>;

    /// 健康文件名，放在 `user_data` 下；授权页按同一个名字读它（`script_grants::HEALTH_FILE`）。
    fn health_file_name(&self) -> &'static str;

    /// `command` 事件的本地时间，到分钟；系统时钟或时区读不出来时为 `None`。
    fn local_time(&self) -> Option<LocalTime>;
}

/// 整份授权里会运行的部分。
#[derive(Debug, Clone, Default, PartialEq, Eq)]
pub struct Grants {
    /// 仅在 revision 回绕时递增。
    pub revision_epoch: u64,
    pub revision: u64,
    /// 会运行的条目：启用的、按执行顺序的前 `limits::MAX_ENABLED_SCRIPTS` 个。
    pub enabled: Vec<Grant>,
}

/// 一个启用的插件的授权。
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct Grant {
    pub id: String,
    /// 授权时包的内容哈希。
    pub hash: String,
    /// 用户授予的能力。
    pub granted: CapabilitySet,
}

/// 整份设置。
#[derive(Debug, Clone, Default, PartialEq)]
pub struct Settings {
    pub plugins: BTreeMap<String, PluginSettings>,
}

/// 一个插件的设置值和存储代次。
#[derive(Debug, Clone, Default, PartialEq)]
pub struct PluginSettings {
    /// 按清单 `key` 存的值，原样。
    pub values: Map<String, Value>,
    /// 清除数据、卸载、撤销 `persist_data` 时加 1。
    pub storage_epoch: u64,
}

impl Settings {
    /// `id` 存下的值；没有时为 `None`。
    pub fn values(&self, id: &str) -> Option<&Map<String, Value>> {
        self.plugins.get(id).map(|plugin| &plugin.values)
    }

    /// `id` 的存储代次；没有条目时为 0。
    pub fn storage_epoch(&self, id: &str) -> u64 {
        self.plugins
            .get(id)
            .map_or(0, |plugin| plugin.storage_epoch)
    }
}

/// 插件在 `/` 指令里声明的一条指令，清单原样。
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct Command {
    pub trigger: String,
    pub title: String,
    /// 清单写了 `arguments = "extended"`：参数另外接受数字和扩展符号。
    pub extended: bool,
}

/// [`ScriptStore::declared`] 的结果。
#[derive(Debug, Clone, PartialEq, Eq)]
pub struct Declared {
    /// 清单申请的能力。
    pub permissions: CapabilitySet,
    /// 每一项设置交给插件的值，按清单顺序，已经按 ABI 写成文本。
    pub setting_values: Vec<String>,
}

/// [`ScriptStore::load`] 的结果：清单、模块和数据文件出自同一次读取。
#[derive(Debug, Clone)]
pub struct LoadedScript {
    /// 包的内容哈希，覆盖清单、模块和数据文件。
    pub content_hash: String,
    /// 交给 `compile` 的声明。
    pub declaration: Declaration,
    /// 模块字节，还没有校验过。
    pub wasm: Vec<u8>,
    /// 数据文件的字节，按清单 `[script].data` 的顺序。
    pub data: Vec<Vec<u8>>,
}

/// [`ScriptStore::write_storage`] 的结果。
#[derive(Debug, Clone, Copy, PartialEq, Eq)]
pub enum Written {
    /// 写好了（内容为空时是删掉了文件）。
    Saved,
    /// 没写：不再授予 `persist_data`、存储被清过、插件目录不在，或者内容超过上限。调用方丢掉手上的缓冲。
    Refused,
}
