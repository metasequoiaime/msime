//! 每个会话的脚本集合：按授权顺序的插件、各自延迟创建的实例、轮次和初始化预算，把一个生命周期事件变成脚本看到的 `Event`，两个修改类钩子（`candidates`、`before_commit`），以及只投递给触发词主人的 `command`。
//!
//! 每个插件交给实例的资源（`Resources`）在这里备好：设置值按 `script-settings.json` 和清单算（[`ScriptStore::declared`]），随包数据随模块一起从进程缓存拿，授予了 `persist_data` 的插件拿进程里共用的那份存储缓冲。授权文件、设置文件和包清单的戳变了才重算；值的变化在下一次聚焦重建实例时生效（实例在每次聚焦时整个丢弃）。

use super::process::{self, Health, Lookup, Reservation, Trip};
use super::store::{self, Command, ScriptStore};
use super::{CallTexts, RewriteRequest};
use crate::lifecycle::{Context, InputClass, LifecycleEvent, LocalModeClass};
use crate::scripts::{
    abi, limits, Actions, CandidateRow, Candidates, Capability, CapabilitySet, CommandEvent,
    CommitTexts, Composition, DebugSinks, Event, Failure, Hook, InitFailure, LocalTime, Outcome,
    Resources, ScriptInstance, ScriptModule,
};
use crate::support::stamp::{stamp, PackStamp};
use crate::{
    CandidateOps, CandidateTransform, CommandOutcome, CommandProvider, InsertedRow, PluginCommand,
    TransformRow, View, MAX_ANNOTATION_UTF16, MAX_INSERTED_ROWS, MAX_TRANSFORM_ROWS,
};
use std::cell::RefCell;
use std::panic::{catch_unwind, AssertUnwindSafe};
use std::path::{Path, PathBuf};
use std::rc::Rc;
use std::sync::Arc;
use std::time::Instant;

#[path = "resolved.rs"]
mod resolved;
pub use resolved::{ResolvedPack, ResolvedScripts};

// runtime 交来的窗口整个交给插件，两边的行数上限必须一致。
const _: () = assert!(MAX_TRANSFORM_ROWS == limits::MAX_CANDIDATE_ROWS);
// 插入的行：runtime 按合计上限截断，注释格的上限两边相同。
const _: () = assert!(MAX_INSERTED_ROWS == limits::MAX_INSERTED_ROWS);
const _: () = assert!(MAX_ANNOTATION_UTF16 == limits::MAX_ANNOTATION_UTF16);

#[cfg(any(test, feature = "test-support"))]
thread_local! {
    /// 测试线程上脚本经 `log` 写出的 (级别, 文本)。产品里不设调试输出，`log` 是空操作。
    pub static TEST_SCRIPT_LOG: std::cell::RefCell<Vec<(i32, String)>> = const { std::cell::RefCell::new(Vec::new()) };
    /// 设为 true 时下一次投递在宿主一侧 panic，测试 panic 总开关。
    pub static TEST_PANIC: std::cell::Cell<bool> = const { std::cell::Cell::new(false) };
    /// 设了就用它当 `command` 事件的本地时间，不读时钟。
    pub static TEST_LOCAL_TIME: std::cell::Cell<Option<Option<LocalTime>>> = const { std::cell::Cell::new(None) };
}

/// 授权里启用的一个插件。
struct Entry {
    id: String,
    hash: String,
    /// 用户授予的能力。实例化时再和清单申请的取交集。
    granted: CapabilitySet,
    /// 包清单的戳。它变了之后重算这个插件的指令（`commands`），模块还没拿到时重新登记编译（`Retry` 的模块等的就是它）。
    manifest: PackStamp,
    health: Arc<Health>,
    /// 从进程缓存拿到的模块，拿到之后不再查缓存。
    module: Option<ScriptModule>,
    instance: Option<Live>,
    /// 这次聚焦里 trap 过（包括运行到一半被本轮配额截断）：实例已经丢弃，到下一次聚焦之前不再重建。否则一个每 50 次故意失败 2 次的插件永远不熔断，每次失败后都在按键路径上重跑一遍初始化。
    trapped: bool,
    /// 这个插件最近一次投递所在的轮次，和那一轮其余钩子、`before_commit`、`command` 各还剩的 fuel。轮配额按插件算：同一轮里重建的实例（换了字段、属性变过）接着用剩下的，而不是重新给满。
    turn: Option<(u64, u64, u64, u64)>,
    /// 它在 `/` 指令里声明的指令（清单原样）：用户授予了 `provide_commands`、清单也申请了它时才有，否则为空。读授权时、以及授权没变而清单的戳变了时从清单取（[`ScriptStore::granted_commands_of`]），不等模块编译好。
    commands: Vec<Command>,
    /// 交给实例的设置值、数据文件和存储缓冲。设置值和存储在读授权、设置文件或清单的戳变了时重算（[`plugin_resources`]）；数据文件在从进程缓存拿到模块时放进来。
    resources: Resources,
}

/// 一个活着的实例和它在内存总账里占的那份。
struct Live {
    instance: ScriptInstance,
    _reservation: Reservation,
}

/// 一个会话的脚本插件，挂在它的 `LifecycleState` 上，只在会话所在线程上使用。
#[derive(Default)]
pub struct ScriptSet {
    /// owner 线程交进来的已解析包；不含磁盘 store，也不进入后台存储表。
    resolved: Option<ResolvedScripts>,
    /// 宿主对插件文件的实现，`bind` 时交进来。没有时脚本不运行。
    store: Option<Arc<dyn ScriptStore>>,
    /// `<state root>/plugins`。宿主没给状态根目录时为 `None`，脚本不运行。
    root: Option<PathBuf>,
    /// 桌面安装包随带的官方插件包目录（`PluginRoots::builtin_packs`）：官方脚本插件的清单和模块从这里读，授权仍在 `root` 下。
    builtin_packs: Option<PathBuf>,
    /// `<user_data>/script-health.json`。
    health_file: Option<PathBuf>,
    /// 授权读过没有。第一次需要投递时、以及每次聚焦时按戳重读。
    loaded: bool,
    grants: PackStamp,
    /// `script-settings.json` 的戳：变了就重算各插件的设置值和存储（存储代次可能变了）。
    settings: PackStamp,
    plan: Vec<Entry>,
    /// 轮次：每个不带 PASSTHROUGH 的 `msime_client_key` 加一，fuel 按轮给。
    turn: u64,
    /// 本轮（或这次聚焦以来）还能花在初始化上的 fuel，所有插件合计。用完的插件推迟到下一轮再实例化，不算失败。
    init_left: u64,
    /// 字段属性确认过：宿主报告过属性（`msime_client_set_field_traits`），或者按过不带 PASSTHROUGH 的键（契约是每个键之前比较一次属性）。每次聚焦都重新要求确认，否则新字段在第一个键之前沿用上一个字段的属性，聚焦进密码框时插件照样会被实例化、收到 `focus_in`。
    traits_confirmed: bool,
    /// 上一个键或上一次聚焦变化之后宿主报告过属性：聚焦前报告的属性属于新字段，可以直接确认。
    traits_since_key: bool,
    /// 宿主最近一次报告的字段属性。候选变换由 runtime 调用，手上没有生命周期的状态，运行条件看这里。
    context: Context,
}

impl ScriptSet {
    /// 会话选择加入生命周期时记下宿主对插件文件的实现、插件根目录、官方插件包目录和健康文件的位置。
    pub fn bind(
        &mut self,
        store: Arc<dyn ScriptStore>,
        root: Option<PathBuf>,
        builtin_packs: Option<PathBuf>,
        user_data: &str,
    ) {
        self.resolved = None;
        self.root = root;
        self.builtin_packs = builtin_packs;
        self.health_file =
            (!user_data.is_empty()).then(|| Path::new(user_data).join(store.health_file_name()));
        self.store = Some(store);
        self.init_left = limits::FOCUS_INIT_FUEL;
    }

    /// 新的一轮：每个插件的轮配额和初始化预算都给满。
    pub fn next_turn(&mut self) {
        self.turn = self.turn.wrapping_add(1);
        self.init_left = limits::FOCUS_INIT_FUEL;
    }

    /// 宿主报告了字段属性（不论变没变）：属性确认过了。变得不能运行脚本（SECURE、PRIVATE、ELEVATED 或未知）时，正在跑的实例当场丢弃。
    pub fn traits_reported(&mut self, context: Context) {
        self.context = context;
        self.traits_confirmed = true;
        self.traits_since_key = true;
        if !context.ordinary_field() {
            self.drop_instances();
        }
    }

    /// 宿主按了一个不带 PASSTHROUGH 的键：按契约它在这之前已经比较过属性，现在的属性就是这个字段的。交给应用的键不算：Windows 的这类键走 Aux 管道，和 Main 管道上的属性帧没有先后保证。
    pub fn key_reported(&mut self) {
        self.traits_confirmed = true;
        self.traits_since_key = false;
    }

    /// `msime_client_focus(true)` 开始时，在任何事件之前：丢弃上一个字段留下的实例，清掉 trap 的记号，初始化预算给满，按戳重读授权。属性要重新确认，聚焦之前刚报告过的除外。
    pub fn focus_in(&mut self) {
        self.drop_instances();
        for entry in &mut self.plan {
            entry.trapped = false;
        }
        self.traits_confirmed = self.traits_since_key;
        self.traits_since_key = false;
        self.init_left = limits::FOCUS_INIT_FUEL;
        if let Some(resolved) = &self.resolved {
            resolved.request_modules();
        }
        if self.root.is_some() && process::running() {
            self.refresh();
        }
    }

    /// 失焦（`focus_out` 送达之后）和 destroy：丢弃全部实例，有插件停用或恢复过时把健康文件交给后台线程写出，有改动的存储缓冲交给后台线程写盘。之后报告的属性属于下一个字段。
    pub fn release(&mut self) {
        self.traits_since_key = false;
        self.drop_instances();
        if let (Some(root), Some(store)) = (self.root.as_deref(), self.store.as_ref()) {
            if let Some(file) = self.health_file.as_deref() {
                process::flush_health(store, root, file);
            }
            process::flush_storage(root);
        }
    }

    fn drop_instances(&mut self) {
        for entry in &mut self.plan {
            entry.instance = None;
        }
    }

    /// 授权文件的戳变了就整份重读，计划换掉、实例丢弃。没变时逐个看包清单的戳：变了的插件重算指令，模块还没拿到的重新登记编译。
    ///
    /// 指令必须跟着清单的戳重算：同哈希重新导入一个包时授权文件先写、包目录后换，中间有一瞬包目录不在；这时聚焦整份重读，清单载不入，指令为空，之后授权文件不再变，只看授权戳的话触发词在这个进程里再也不交给引擎，模块却照样恢复。
    fn refresh(&mut self) {
        let (Some(root), Some(store)) = (self.root.clone(), self.store.clone()) else {
            return;
        };
        let store = &store;
        let builtin_packs = self.builtin_packs.clone();
        let builtin_packs = builtin_packs.as_deref();
        let grants_stamp = stamp(Some(store.grants_path(&root)));
        let settings_stamp = stamp(Some(store.settings_path(&root)));
        // 官方插件的清单在内置目录里。
        let manifest = |id: &str| stamp(store.manifest_path(&root, builtin_packs, id));
        if self.loaded && grants_stamp == self.grants {
            let settings_changed = settings_stamp != self.settings;
            let settings = settings_changed.then(|| store.read_settings(&root));
            self.settings = settings_stamp;
            let mut stored: Option<store::Settings> = settings;
            for entry in &mut self.plan {
                let current = manifest(&entry.id);
                let manifest_changed = current != entry.manifest;
                if manifest_changed {
                    entry.manifest = current;
                    entry.commands =
                        store.granted_commands_of(&root, builtin_packs, &entry.id, entry.granted);
                    if entry.module.is_none() {
                        process::request(store, &root, builtin_packs, &entry.id, &entry.hash);
                    }
                }
                if manifest_changed || settings_changed {
                    let settings = stored.get_or_insert_with(|| store.read_settings(&root));
                    let data = entry.resources.data.clone();
                    entry.resources = plugin_resources(
                        store,
                        &root,
                        builtin_packs,
                        &entry.id,
                        entry.granted,
                        settings,
                    );
                    entry.resources.data = data;
                }
            }
            return;
        }
        let grants = store.read_grants(&root);
        let settings = store.read_settings(&root);
        process::adopt_health(&root, self.health_file.as_deref());
        process::observe_revision(&root, grants.revision_epoch, grants.revision);
        let previous: Vec<String> = self
            .plan
            .iter()
            .filter(|entry| entry.resources.storage.is_some())
            .map(|entry| entry.id.clone())
            .collect();
        self.plan = grants
            .enabled
            .iter()
            .map(|grant| Entry {
                id: grant.id.clone(),
                hash: grant.hash.clone(),
                granted: grant.granted,
                manifest: manifest(&grant.id),
                health: process::health(&root, &grant.id, &grant.hash),
                module: None,
                instance: None,
                trapped: false,
                turn: None,
                commands: store.granted_commands_of(&root, builtin_packs, &grant.id, grant.granted),
                resources: plugin_resources(
                    store,
                    &root,
                    builtin_packs,
                    &grant.id,
                    grant.granted,
                    &settings,
                ),
            })
            .collect();
        // 不再用存储的插件（不再启用、撤销了 `persist_data`、卸载了）：有改动的先写盘（撤销了的在后台线程的锁里被拒），然后从进程里拿掉。
        for id in previous {
            if !self
                .plan
                .iter()
                .any(|entry| entry.id == id && entry.resources.storage.is_some())
            {
                process::retire_storage(&root, &id);
            }
        }
        for entry in &self.plan {
            process::request(store, &root, builtin_packs, &entry.id, &entry.hash);
        }
        let hashes: Vec<&str> = self.plan.iter().map(|entry| entry.hash.as_str()).collect();
        process::retain(&root, &hashes);
        self.grants = grants_stamp;
        self.settings = settings_stamp;
        self.loaded = true;
    }

    /// 交给引擎的插件指令：计划里各插件声明的指令按执行顺序原样排开，由引擎按「用户指令表赢、插件先到先得、相等或互为前缀算冲突」过滤（`usable_plugin_commands`，用户指令表变了引擎当场重新过滤），和授权页的 client-services `script_commands::resolve` 是同一套规则。授权按戳重读。进程开关关着、没有插件根目录时为空：这个会话不会投递，`/uuid` 只是一段普通的输入。
    ///
    /// 引擎在同一个触发词重复时只留第一条（标题都经过清单校验），所以它问到的触发词的主人就是计划里第一个声明它的插件，见 [`Self::command`]。
    pub fn plugin_commands(&mut self) -> Vec<PluginCommand> {
        if (self.root.is_none() && self.resolved.is_none()) || !process::running() {
            return Vec::new();
        }
        self.refresh();
        self.plan
            .iter()
            .flat_map(|entry| &entry.commands)
            .map(|command| PluginCommand {
                trigger: command.trigger.clone(),
                title: command.title.clone(),
                extended: command.extended,
            })
            .collect()
    }

    /// `/` 指令（`command` 钩子）：引擎问到触发词 `trigger` 时，只投递给计划里第一个声明它的插件，别的插件一律不投递。运行条件同其余钩子（普通字段、属性已确认、进程开关开着）；事件只带本地模式（`command`）、触发词、参数、这一次的 64 字节随机数和到分钟的本地时间，在快照上运行，同一轮里用自己的一份配额。参数必须是这条指令收的字符（清单里没有写 `arguments = "extended"` 的只收小写字母），引擎本来就只交来这样的参数，这里是第二道。
    ///
    /// 插件运行了（正常返回、trap、fuel 耗尽、返回负数）是 `Ran`：正常返回时行放进 `out`，其余情况这一次没有行，引擎照样缓存成空表，同一份预编辑串不再问，免得一个出错的插件在每次派发里重跑、很快熔断。没有运行（运行条件不满足、没有主人、模块还在编译、已经熔断、推迟实例化、本轮配额用完、取不到随机数）是 `NotRun`，引擎不写缓存，下一次派发再问。
    pub fn command(
        &mut self,
        trigger: &str,
        argument: &str,
        out: &mut Vec<(String, String)>,
    ) -> CommandOutcome {
        let context = self.context;
        if !self.prepare(context) {
            return CommandOutcome::NotRun;
        }
        let Some((owner, declared)) = self.plan.iter().enumerate().find_map(|(index, entry)| {
            entry
                .commands
                .iter()
                .find(|command| command.trigger == trigger)
                .map(|command| (index, command))
        }) else {
            return CommandOutcome::NotRun;
        };
        if argument.len() > limits::MAX_COMMAND_ARGUMENT_BYTES
            || !abi::valid_command_argument(argument, declared.extended)
        {
            return CommandOutcome::NotRun;
        }
        let store = self.store.clone();
        let mut random = [0; limits::RANDOM_BYTES_PER_EVENT];
        let random_ready = match store.as_deref() {
            Some(store) => store.random_bytes(&mut random),
            None if self.resolved.is_some() => store::system_random_bytes(&mut random),
            None => false,
        };
        if !random_ready {
            return CommandOutcome::NotRun;
        }
        let mut event = Event::new(Hook::Command);
        event.scalars.local_mode = Some(LocalModeClass::Command as u8);
        event.command = Some(CommandEvent {
            trigger,
            argument,
            random,
            local_time: local_time(store.as_deref()),
        });
        let turn = self.turn;
        let entry = &mut self.plan[owner];
        let init_left = &mut self.init_left;
        let outcome = catch_unwind(AssertUnwindSafe(|| {
            match deliver_one(entry, turn, init_left, &event) {
                Outcome::Delivered { .. } => {
                    if let Some(live) = entry.instance.as_ref() {
                        out.extend(live.instance.actions().rows.iter().cloned());
                    }
                    CommandOutcome::Ran
                }
                Outcome::Failed { .. } => CommandOutcome::Ran,
                Outcome::NotSubscribed | Outcome::TurnExhausted { .. } => CommandOutcome::NotRun,
            }
        }));
        match outcome {
            Ok(outcome) => outcome,
            Err(_) => {
                out.clear();
                process::panic_caught();
                self.drop_instances();
                CommandOutcome::NotRun
            }
        }
    }

    /// 这次能不能投递：五项运行条件（选择加入已经由调用方保证），属性确认过，授权在第一次需要时读。
    fn prepare(&mut self, context: Context) -> bool {
        if (self.root.is_none() && self.resolved.is_none())
            || !self.traits_confirmed
            || !context.ordinary_field()
            || !process::running()
        {
            return false;
        }
        if !self.loaded {
            self.refresh();
        }
        !self.plan.is_empty()
    }

    /// 打字前，排在本次派发的 runtime 调用之前。这次打的字符（`read_composition`）随事件给出。
    pub fn input(
        &mut self,
        context: Context,
        class: InputClass,
        local_mode: LocalModeClass,
        input_char: Option<char>,
    ) {
        if !self.prepare(context) {
            return;
        }
        let mut buffer = [0; 4];
        let mut event = Event::new(Hook::Input);
        event.scalars.input_class = Some(class as u8);
        event.scalars.local_mode = Some(local_mode as u8);
        event.composition.input_char = match input_char {
            Some(c) => Some(&*c.encode_utf8(&mut buffer)),
            None => None,
        };
        self.deliver_all(&event, |_| {});
    }

    /// 把生命周期核心推导出的一个事件交给各插件。不投递给脚本的事件（按键、字段属性、激活、会话结束、`before_commit`）在这里就返回。
    pub fn deliver(&mut self, event: &LifecycleEvent, context: Context, texts: &CallTexts<'_>) {
        let Some(hook) = hook(event) else {
            return;
        };
        if !self.prepare(context) {
            return;
        }
        let view_mode = texts.view.map(|view| mode(&view.local_mode));
        let commit_mode = texts.commit_local_mode.map(mode).or(view_mode);
        let mut rows = [CandidateRow::default(); limits::MAX_CANDIDATE_ROWS];
        let mut delivered = Event::new(hook);
        let scalars = &mut delivered.scalars;
        scalars.local_mode = view_mode;
        match *event {
            LifecycleEvent::SelectionRetracted(retraction) => {
                scalars.retraction = Some(retraction as u8);
            }
            LifecycleEvent::CandidateSelected(selection) => {
                scalars.how = Some(selection.how as u8);
                scalars.outcome = Some(selection.outcome as u8);
                scalars.local_mode = commit_mode;
                delivered.commit = CommitTexts {
                    selected: texts.selected,
                    seat: Some(selection.seat),
                    ..CommitTexts::default()
                };
            }
            LifecycleEvent::Commit {
                origin,
                continues,
                generated,
                ..
            } => {
                scalars.origin = Some(origin as u8);
                scalars.continues = Some(continues);
                scalars.generated = Some(generated);
                scalars.local_mode = commit_mode;
                delivered.commit = CommitTexts {
                    commit: texts.commit,
                    body: texts
                        .commit
                        .map(|commit| texts.facts.split_commit(commit).0),
                    ..CommitTexts::default()
                };
            }
            LifecycleEvent::CompositionEnd(reason) | LifecycleEvent::CandidatesHidden(reason) => {
                scalars.reason = Some(reason as u8);
            }
            LifecycleEvent::CompositionStart | LifecycleEvent::CompositionUpdate => {
                if let Some(view) = texts.view {
                    delivered.composition = composition(view);
                }
            }
            LifecycleEvent::CandidatesShown {
                page, highlighted, ..
            } => {
                if let Some(view) = texts.view {
                    let shown = view.candidates.len().min(rows.len());
                    for (row, candidate) in rows.iter_mut().zip(&view.candidates) {
                        *row = CandidateRow {
                            text: &candidate.text,
                            code: &candidate.code,
                            annotation: &candidate.annotation,
                            source: candidate.source,
                        };
                    }
                    delivered.candidates = Some(Candidates {
                        rows: &rows[..shown],
                        page: Some(u32::from(page)),
                        highlighted: highlighted.map(u32::from),
                    });
                }
            }
            _ => {}
        }
        self.deliver_all(&delivered, |_| {});
    }

    /// 候选变换（`candidates` 钩子）：窗口是 runtime 内置排序之后、任何插件变换之前的前 20 行。每个插件都看这同一份窗口，正常返回的插件把暂存的操作（重排、隐藏、注释和 `candidates_insert` 插的行）依次放进 `out`，失败的插件这一次的操作全部作废。本地模式不在白名单里时一个插件都不运行；插行只在本地模式 `none` 里有效，由解释器的 `candidates_insert` 判断，runtime 再按合计上限截断。
    pub fn candidates(
        &mut self,
        window: &[TransformRow<'_>],
        local_mode: &str,
        out: &mut Vec<CandidateOps>,
    ) {
        let context = self.context;
        if !self.prepare(context) {
            return;
        }
        let local_mode = LocalModeClass::of(local_mode) as u8;
        if !abi::local_mode_allows_text(local_mode) {
            return;
        }
        let mut rows = [CandidateRow::default(); limits::MAX_CANDIDATE_ROWS];
        let count = window.len().min(rows.len());
        for (row, source) in rows.iter_mut().zip(window) {
            *row = CandidateRow {
                text: source.text,
                code: source.code,
                annotation: source.annotation,
                source: source.source,
            };
        }
        let mut event = Event::new(Hook::Candidates);
        event.scalars.local_mode = Some(local_mode);
        event.candidates = Some(Candidates {
            rows: &rows[..count],
            page: None,
            highlighted: None,
        });
        self.deliver_all(&event, |actions| {
            if actions.order.is_empty()
                && actions.hidden.is_empty()
                && actions.annotations.is_empty()
                && actions.inserts.is_empty()
            {
                return;
            }
            out.push(CandidateOps {
                order: actions.order.clone(),
                hidden: actions.hidden.clone(),
                annotations: actions.annotations.clone(),
                inserts: actions
                    .inserts
                    .iter()
                    .map(|(position, text, note)| InsertedRow {
                        position: *position,
                        text: text.clone(),
                        note: note.clone(),
                    })
                    .collect(),
            });
        });
    }

    /// 上屏前（`before_commit`）：按授权顺序交给每个声明了它的插件，每次都在复位到快照的新实例上运行。可改写时，后面的插件读到的 body 是前面改写过的，最后的 body 返回给调用方；改写结果的长度上限按原文算，事件里带着原文的长度，`rewrite_commit` 照它返回 `LIMIT`；这里再查一遍，超出的那一次不采用。不可改写时照样投递，插件只能看，返回 `None`。
    pub fn before_commit(
        &mut self,
        context: Context,
        request: &RewriteRequest<'_>,
    ) -> Option<String> {
        if !self.prepare(context) {
            return None;
        }
        let local_mode = request.local_mode.map(mode);
        let original_utf16 = request.body.encode_utf16().count();
        let limit = limits::rewrite_utf16_limit(original_utf16);
        let mut rewritten: Option<String> = None;
        let mut full = String::new();
        let turn = self.turn;
        let mut panicked = false;
        for entry in &mut self.plan {
            let body = rewritten.as_deref().unwrap_or(request.body);
            full.clear();
            full.push_str(body);
            full.push_str(request.tail);
            let mut event = Event::new(Hook::BeforeCommit);
            event.scalars.origin = Some(request.origin);
            event.scalars.rewritable = Some(request.rewritable);
            event.scalars.local_mode = local_mode;
            event.commit = CommitTexts {
                selected: request.selected,
                commit: Some(&full),
                body: Some(body),
                seat: None,
                original_body_utf16: Some(original_utf16),
            };
            let init_left = &mut self.init_left;
            let outcome = catch_unwind(AssertUnwindSafe(|| {
                match deliver_one(entry, turn, init_left, &event) {
                    Outcome::Delivered { .. } => entry
                        .instance
                        .as_ref()
                        .and_then(|live| live.instance.actions().rewrite.clone()),
                    Outcome::NotSubscribed
                    | Outcome::TurnExhausted { .. }
                    | Outcome::Failed { .. } => None,
                }
            }));
            match outcome {
                Ok(Some(body))
                    if request.rewritable
                        && body.len() <= limits::MAX_REWRITE_BYTES
                        && body.encode_utf16().count() <= limit =>
                {
                    rewritten = Some(body);
                }
                Ok(_) => {}
                Err(_) => {
                    panicked = true;
                    break;
                }
            }
        }
        if panicked {
            process::panic_caught();
            self.drop_instances();
            return None;
        }
        rewritten
    }

    /// 按授权顺序交给每个插件，正常返回的插件把它这一次暂存的动作交给 `delivered`。一个插件的失败只算它自己的；宿主一侧任何 panic 都关掉本进程的全部脚本，调用照常返回。
    fn deliver_all(&mut self, event: &Event<'_>, mut delivered: impl FnMut(&Actions)) {
        let turn = self.turn;
        let mut panicked = false;
        for entry in &mut self.plan {
            let init_left = &mut self.init_left;
            if catch_unwind(AssertUnwindSafe(|| {
                if let Outcome::Delivered { .. } = deliver_one(entry, turn, init_left, event) {
                    if let Some(live) = entry.instance.as_ref() {
                        delivered(live.instance.actions());
                    }
                }
            }))
            .is_err()
            {
                panicked = true;
                break;
            }
        }
        if panicked {
            process::panic_caught();
            self.drop_instances();
        }
    }
}

/// 挂在 runtime 上的候选变换和插件指令的提供者：和生命周期共用同一个脚本集合。runtime 只在派发类调用里调用它们，这时生命周期没有借着集合；万一借着就跳过（插件指令按没运行处理），不 panic。
pub struct ScriptTransform(Rc<RefCell<ScriptSet>>);

impl ScriptTransform {
    pub fn new(scripts: Rc<RefCell<ScriptSet>>) -> Self {
        Self(scripts)
    }
}

impl CandidateTransform for ScriptTransform {
    fn transform(
        &mut self,
        window: &[TransformRow<'_>],
        local_mode: &str,
        out: &mut Vec<CandidateOps>,
    ) {
        if let Ok(mut scripts) = self.0.try_borrow_mut() {
            scripts.candidates(window, local_mode, out);
        }
    }
}

impl CommandProvider for ScriptTransform {
    fn provide(
        &mut self,
        trigger: &str,
        argument: &str,
        out: &mut Vec<(String, String)>,
    ) -> CommandOutcome {
        match self.0.try_borrow_mut() {
            Ok(mut scripts) => scripts.command(trigger, argument, out),
            Err(_) => CommandOutcome::NotRun,
        }
    }
}

/// 一个插件收一个事件：查缓存拿模块、需要时实例化、投递、记账。没有运行（停用、还没编译好、没声明这个钩子、推迟实例化、`command` 事件不合规）时返回 `NotSubscribed`。
fn deliver_one(entry: &mut Entry, turn: u64, init_left: &mut u64, event: &Event<'_>) -> Outcome {
    #[cfg(any(test, feature = "test-support"))]
    if TEST_PANIC.with(|panic| panic.replace(false)) {
        panic!("injected host-side panic");
    }
    if entry.health.disabled() {
        entry.instance = None;
        return Outcome::NotSubscribed;
    }
    if entry.module.is_none() {
        match process::lookup(&entry.hash) {
            Lookup::Ready(module, data) => {
                entry.module = Some(module);
                entry.resources.data = data;
            }
            Lookup::Waiting => return Outcome::NotSubscribed,
            Lookup::Invalid(reason) => {
                entry.health.disable(Trip::Invalid, reason);
                return Outcome::NotSubscribed;
            }
        }
    }
    let Some(module) = entry.module.as_ref() else {
        return Outcome::NotSubscribed;
    };
    // 只在声明过的钩子上实例化和投递。
    if !module.declaration().hooks.contains(event.hook) {
        return Outcome::NotSubscribed;
    }
    // 这个插件本轮里这个钩子所用的那份配额（`before_commit`、`command` 各自一份，其余钩子合用一份）已经用完：跳过到下一轮，也不为它在按键路径上重新初始化。
    if let Some((last, left, before_commit_left, command_left)) = entry.turn {
        let left = match event.hook {
            Hook::BeforeCommit => before_commit_left,
            Hook::Command => command_left,
            _ => left,
        };
        if last == turn && left == 0 {
            return Outcome::TurnExhausted { fuel: 0 };
        }
    }
    if entry.instance.is_none() {
        let budget = *init_left;
        if budget == 0 || entry.trapped {
            return Outcome::NotSubscribed;
        }
        let Some(reservation) = process::reserve(module.reserved_memory_bytes()) else {
            return Outcome::NotSubscribed;
        };
        match ScriptInstance::with_resources(
            module,
            entry.granted,
            budget,
            entry.resources.clone(),
            DebugSinks::default(),
        ) {
            Ok(mut instance) => {
                *init_left = budget.saturating_sub(instance.init_fuel());
                if let Some((last, left, before_commit_left, command_left)) =
                    entry.turn.filter(|(last, ..)| *last == turn)
                {
                    instance.resume_turn(last, left, before_commit_left, command_left);
                }
                #[cfg(any(test, feature = "test-support"))]
                let instance = {
                    let mut instance = instance;
                    instance.set_log_sink(Some(Box::new(|level, text: &str| {
                        TEST_SCRIPT_LOG.with(|log| log.borrow_mut().push((level, text.to_owned())));
                    })));
                    instance
                };
                entry.instance = Some(Live {
                    instance,
                    _reservation: reservation,
                });
            }
            Err(InitFailure { failure, fuel }) => {
                *init_left = budget.saturating_sub(fuel);
                // 被本轮剩下的初始化预算卡住，而不是插件自己的上限：推迟到下一轮，不算失败。
                if failure == Failure::OutOfFuel && budget < limits::INIT_FUEL {
                    return Outcome::NotSubscribed;
                }
                entry.health.disable(Trip::Init, failure.as_str());
                return Outcome::NotSubscribed;
            }
        }
    }
    let Some(live) = entry.instance.as_mut() else {
        return Outcome::NotSubscribed;
    };
    let started = Instant::now();
    let outcome = live.instance.deliver(turn, event);
    let slow = process::slow(started);
    if !matches!(outcome, Outcome::NotSubscribed) {
        entry.turn = Some((
            turn,
            live.instance.turn_fuel_left(),
            live.instance.before_commit_fuel_left(),
            live.instance.command_fuel_left(),
        ));
    }
    match outcome {
        Outcome::NotSubscribed => {}
        Outcome::Delivered { .. } => entry.health.record(None, slow),
        // 本轮配额用完不算失败（宿主不在每次派发前都开一轮）；运行过的照样按墙钟记一次。被截断时已经用掉本钩子上限一半的，runtime 报的是 `Failed`，走下面的失败分支。
        Outcome::TurnExhausted { fuel } => {
            if fuel > 0 {
                entry.health.record(None, slow);
            }
            // 运行到一半被截断：wasm 的状态可能停在一半，丢掉；这次聚焦里不再重建，否则一个每轮都花光配额的插件会在每一轮的按键路径上重跑一遍初始化。
            if !live.instance.is_usable() {
                entry.trapped = true;
                entry.instance = None;
            }
        }
        Outcome::Failed { failure, .. } => {
            entry.health.record(Some(failure), slow);
            // trap 之后 wasm 的状态可能停在一半，丢掉；这次聚焦里不再重建。
            if !live.instance.is_usable() {
                entry.trapped = true;
                entry.instance = None;
            } else if entry.health.disabled() {
                entry.instance = None;
            }
        }
    }
    outcome
}

/// 交给插件 `id` 的实例的设置值和存储缓冲（数据文件由调用方放进来）。设置值按已安装包的清单和 `settings` 算，清单载入不了时没有设置项（模块也编译不出来，不会运行）。授予了 `persist_data`、清单也申请了它时拿进程里共用的存储缓冲，按设置文件里的存储代次。
fn plugin_resources(
    store: &Arc<dyn ScriptStore>,
    root: &Path,
    builtin_packs: Option<&Path>,
    id: &str,
    granted: CapabilitySet,
    settings: &store::Settings,
) -> Resources {
    let empty = serde_json::Map::new();
    let Ok(pack) = store.declared(
        root,
        builtin_packs,
        id,
        settings.values(id).unwrap_or(&empty),
    ) else {
        return Resources::default();
    };
    let persists = granted
        .intersection(pack.permissions)
        .contains(Capability::PersistData);
    Resources {
        settings: pack.setting_values.into(),
        data: Arc::from(Vec::new()),
        storage: persists.then(|| process::storage(store, root, id, settings.storage_epoch(id))),
    }
}

/// `command` 事件的分钟级本地时间：磁盘模式沿用宿主时钟，已解析 owner 模式用系统时钟；时钟或时区不可用时四个字段仍为 `ABSENT`。
fn local_time(store: Option<&dyn ScriptStore>) -> Option<LocalTime> {
    #[cfg(any(test, feature = "test-support"))]
    if let Some(time) = TEST_LOCAL_TIME.with(std::cell::Cell::get) {
        return time;
    }
    store.map_or_else(store::system_local_time, ScriptStore::local_time)
}

/// 生命周期事件对应的钩子；不投递给脚本的事件为 `None`。
fn hook(event: &LifecycleEvent) -> Option<Hook> {
    Some(match event {
        LifecycleEvent::FocusIn => Hook::FocusIn,
        LifecycleEvent::FocusOut => Hook::FocusOut,
        LifecycleEvent::Input { .. } => Hook::Input,
        LifecycleEvent::SelectionRetracted(_) => Hook::SelectionRetracted,
        LifecycleEvent::CandidateSelected(_) => Hook::CandidateSelected,
        LifecycleEvent::Commit { .. } => Hook::Commit,
        LifecycleEvent::CompositionEnd(_) => Hook::CompositionEnd,
        LifecycleEvent::CompositionStart => Hook::CompositionStart,
        LifecycleEvent::CompositionUpdate => Hook::CompositionUpdate,
        LifecycleEvent::CandidatesShown { .. } => Hook::CandidatesShown,
        LifecycleEvent::CandidatesHidden(_) => Hook::CandidatesHidden,
        // `before_commit` 要改写上屏，走 `ScriptSet::before_commit`；其余只给核心。
        LifecycleEvent::BeforeCommit { .. }
        | LifecycleEvent::TraitsChanged { .. }
        | LifecycleEvent::Activated
        | LifecycleEvent::Deactivated
        | LifecycleEvent::KeyDown(_)
        | LifecycleEvent::SessionEnd => return None,
    })
}

fn mode(name: &str) -> u8 {
    LocalModeClass::of(name) as u8
}

/// 组字类事件的文本：预编辑串、读音和光标（编辑串里光标前的字符数）。
fn composition(view: &View) -> Composition<'_> {
    Composition {
        preedit: Some(&view.preedit),
        reading: Some(&view.reading),
        input_char: None,
        caret: view
            .editing_text
            .get(..view.caret_position)
            .map(|typed| u32::try_from(typed.chars().count()).unwrap_or(u32::MAX)),
    }
}
