//! 已解析包的正式 owner 模式：复用 ScriptSet 的实例、配额、钩子和熔断，存储缓冲由调用线程持有。

use super::*;
use crate::scripts::host::store::LoadedScript;
use crate::scripts::Storage;

/// 宿主已经按清单和授权解析的一个包。声明、模块和数据必须出自同一次包读取；存储仅在声明和授予都含 `persist_data` 时传入。
#[derive(Clone)]
pub struct ResolvedPack {
    pub id: String,
    /// 缺包或哈希待核对时保留授权位置及声明，不提交空模块编译；只可复用同哈希的既有缓存。
    pub pending: bool,
    pub loaded: LoadedScript,
    pub granted: CapabilitySet,
    pub commands: Vec<Command>,
    pub setting_values: Vec<String>,
    pub storage: Option<Storage>,
}

struct BoundPack {
    id: String,
    pending: bool,
    payload: Arc<process::ResolvedPayload>,
    granted: CapabilitySet,
    commands: Vec<Command>,
    setting_values: Vec<String>,
    storage: Option<Storage>,
    health: Arc<Health>,
    _module_lease: process::ModuleLease,
    // 已解析模式的存储不进入后台 STORAGE；仍按同一进程内存总账计费。
    _storage_reservation: Option<Reservation>,
}

struct Bindings {
    packs: Vec<BoundPack>,
}

/// 可在生命周期尚未选择加入时持有；重复挂接和生命周期实例重建沿用同一份存储及健康状态。Rc 明确禁止把 owner 绑定发给后台线程。
#[derive(Clone)]
pub struct ResolvedScripts(Rc<Bindings>);

impl ResolvedScripts {
    /// 第一次实际运行时由宿主报告旧诊断文件是否存在，不在 Engine 内查文件。
    pub fn adopt_health(&self, domain: &Path, exists: bool) {
        process::adopt_owner_health(domain, exists);
    }

    /// 只在失焦或关闭等安全点发布封闭的停用记录；写失败和回调期间的新变化保留到下次。
    pub fn flush_health(&self, domain: &Path, write: impl FnOnce(&[u8]) -> bool) -> bool {
        process::flush_owner_health(domain, write)
    }

    /// 管理端交来的授权代次只在整份计划成功后生效；更大代次沿用磁盘模式的熔断恢复规则，旧代次和重复绑定不能复位。
    pub fn with_revision(
        domain: &Path,
        packs: Vec<ResolvedPack>,
        revision: Option<(u64, u64)>,
    ) -> Result<Self, &'static str> {
        let scripts = Self::new(domain, packs)?;
        if let Some((epoch, value)) = revision {
            process::observe_revision(domain, epoch, value);
        }
        Ok(scripts)
    }

    /// `domain` 是会话真实的状态目录，无状态目录时用真实用户数据目录；只用于隔离健康状态，不伪造授权文件或目录戳。
    pub fn new(domain: &Path, packs: Vec<ResolvedPack>) -> Result<Self, &'static str> {
        let mut bound = Vec::with_capacity(packs.len());
        for pack in packs {
            let ResolvedPack {
                id,
                pending,
                loaded,
                granted,
                commands,
                setting_values,
                storage,
            } = pack;
            if pending && (!loaded.wasm.is_empty() || !loaded.data.is_empty()) {
                return Err("pending script cannot contain module or data");
            }
            let payload =
                process::ResolvedPayload::new(loaded).ok_or("script memory budget exhausted")?;
            let reservation = if storage.is_some() {
                Some(
                    process::reserve(limits::MAX_STORAGE_BYTES)
                        .ok_or("script memory budget exhausted")?,
                )
            } else {
                None
            };
            bound.push(BoundPack {
                health: process::health(domain, &id, &payload.loaded.content_hash),
                _module_lease: process::pin_resolved(&payload.loaded.content_hash),
                id,
                pending,
                payload,
                granted,
                commands,
                setting_values,
                storage,
                _storage_reservation: reservation,
            });
        }
        let scripts = Self(Rc::new(Bindings { packs: bound }));
        scripts.request_modules();
        Ok(scripts)
    }

    pub(super) fn request_modules(&self) {
        for bound in &self.0.packs {
            if !bound.pending {
                process::request_resolved(&bound.payload);
            }
        }
        process::retain_resolved(
            &self
                .0
                .packs
                .iter()
                .map(|bound| bound.payload.loaded.content_hash.as_str())
                .collect::<Vec<_>>(),
        );
    }
}

impl ScriptSet {
    /// 显式替换为 owner 模式；调用方须在替换之前完成旧绑定的安全点写回。这里不调用宿主存储，也不读取任何包文件。
    pub fn bind_resolved(&mut self, scripts: ResolvedScripts) {
        self.drop_instances();
        self.store = None;
        self.root = None;
        self.builtin_packs = None;
        self.health_file = None;
        self.loaded = true;
        self.plan = scripts
            .0
            .packs
            .iter()
            .map(|bound| {
                let permissions = bound
                    .granted
                    .intersection(bound.payload.loaded.declaration.capabilities);
                Entry {
                    id: bound.id.clone(),
                    hash: bound.payload.loaded.content_hash.clone(),
                    granted: bound.granted,
                    manifest: PackStamp::default(),
                    health: bound.health.clone(),
                    module: None,
                    instance: None,
                    trapped: false,
                    turn: None,
                    commands: if permissions.contains(Capability::ProvideCommands) {
                        bound.commands.clone()
                    } else {
                        Vec::new()
                    },
                    resources: Resources {
                        settings: bound.setting_values.clone().into(),
                        data: Arc::from(Vec::new()),
                        storage: if permissions.contains(Capability::PersistData) {
                            bound.storage.clone()
                        } else {
                            None
                        },
                    },
                }
            })
            .collect();
        self.init_left = limits::FOCUS_INIT_FUEL;
        self.resolved = Some(scripts);
    }

    /// 已经挂上同一绑定时不重建实例；用于生命周期稍后选择加入时的无 I/O 接线。
    pub fn has_resolved(&self, scripts: &ResolvedScripts) -> bool {
        self.resolved
            .as_ref()
            .is_some_and(|current| Rc::ptr_eq(&current.0, &scripts.0))
    }
}

#[cfg(all(test, feature = "scripts-test-support"))]
mod tests {
    use super::*;
    use crate::scripts::{compile_text, Declaration, HookSet};
    use std::sync::atomic::{AtomicU64, Ordering};

    static NEXT_BUDGET: AtomicU64 = AtomicU64::new(0);

    #[test]
    fn waiting_plans_observe_only_successful_newer_grant_revisions() {
        let domain = PathBuf::from(format!(
            "/synthetic-owner-revision-{}",
            NEXT_BUDGET.fetch_add(1, Ordering::Relaxed)
        ));
        let make = || {
            vec![ResolvedPack {
                id: "waiting".into(),
                pending: true,
                loaded: LoadedScript {
                    content_hash: "synthetic-revision".into(),
                    declaration: Declaration {
                        capabilities: CapabilitySet::EMPTY,
                        hooks: HookSet::EMPTY,
                        memory_pages: 1,
                    },
                    wasm: Vec::new(),
                    data: Vec::new(),
                },
                granted: CapabilitySet::EMPTY,
                commands: Vec::new(),
                setting_values: Vec::new(),
                storage: None,
            }]
        };
        let first = ResolvedScripts::with_revision(&domain, make(), Some((2, 5))).unwrap();
        let health = process::health(&domain, "waiting", "synthetic-revision");
        health.disable(Trip::Failed, "trap");
        let repeated = ResolvedScripts::with_revision(&domain, make(), Some((2, 5))).unwrap();
        assert!(health.disabled());
        let newer = ResolvedScripts::with_revision(&domain, make(), Some((2, 6))).unwrap();
        assert!(!health.disabled());
        health.disable(Trip::Failed, "trap");
        let older = ResolvedScripts::with_revision(&domain, make(), Some((2, 5))).unwrap();
        assert!(health.disabled());
        let mut invalid = make();
        invalid[0].loaded.wasm.push(1);
        assert!(ResolvedScripts::with_revision(&domain, invalid, Some((2, 99))).is_err());
        let committed = ResolvedScripts::with_revision(&domain, make(), Some((2, 7))).unwrap();
        assert!(!health.disabled());
        drop((first, repeated, newer, older, committed));
    }

    #[test]
    fn owner_plans_share_payload_budget_with_queued_work_and_return_it_on_last_drop() {
        let id = NEXT_BUDGET.fetch_add(1, Ordering::Relaxed);
        let module = compile_text(
            r#"(module (memory (export "memory") 1)
              (func (export "msime_abi") (result i32) i32.const 1)
              (func (export "msime_on_event") (param i32) (result i32) i32.const 0))"#,
            Declaration {
                capabilities: CapabilitySet::EMPTY,
                hooks: HookSet::EMPTY.with(Hook::Input),
                memory_pages: 1,
            },
        )
        .unwrap();
        let domain = PathBuf::from(format!("/synthetic-owner-budget-{id}"));
        let make_plan = |index: usize| {
            let hash = format!("owner-budget-{id}-{index}");
            // 真实 WAT 模块预编译进缓存，沿用既有 insert_ready 钩子；这里只隔离测原始载荷预算，不把后台编译速度当时序前提。
            process::insert_ready(&domain, &hash, module.clone());
            let mut wasm = Vec::with_capacity(1024 * 1024);
            wasm.extend_from_slice(b"\0asm\x01\0\0\0");
            let pack = ResolvedPack {
                id: format!("owner-{index}"),
                pending: false,
                loaded: LoadedScript {
                    content_hash: hash,
                    declaration: module.declaration(),
                    wasm,
                    data: vec![vec![0; 4 * 1024 * 1024], vec![0; 4 * 1024 * 1024]],
                },
                granted: CapabilitySet::EMPTY,
                commands: Vec::new(),
                setting_values: Vec::new(),
                storage: None,
            };
            ResolvedScripts::new(&domain, vec![pack])
        };
        let mut plans = Vec::new();
        for index in 0..16 {
            match make_plan(index) {
                Ok(plan) => plans.push(plan),
                Err(error) => {
                    assert_eq!(error, "script memory budget exhausted");
                    break;
                }
            }
        }
        // 每计划原始驻留 9 MiB（wasm capacity 而不是其 8 字节 len），64 MiB 固定总额最多放七份。
        assert!(plans.len() >= 2 && plans.len() <= 7, "{}", plans.len());
        assert!(make_plan(20).is_err());
        for plan in &plans {
            for _ in 0..16 {
                plan.request_modules();
            }
        }
        assert!(make_plan(21).is_err());
        // CompileResolved 的字段类型是同一个 Arc<ResolvedPayload>；排队持有时计划先释放也不能提前归还预算，更不能深复制字节。
        let last = plans.pop().unwrap();
        let queued = last.0.packs[0].payload.clone();
        assert!(Arc::ptr_eq(&queued, &last.0.packs[0].payload));
        let weak = Arc::downgrade(&queued);
        drop(last);
        assert!(make_plan(22).is_err());
        drop(queued);
        assert!(weak.upgrade().is_none());
        let replacement = make_plan(23).expect("last payload drop returns its resident budget");
        drop(plans);
        drop(replacement);
        let first = make_plan(24).expect("all plan drops return the resident budget");
        drop(first);
        process::retain_resolved(&[]);
    }
}
