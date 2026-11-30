//! 外国存储上下文只留在绑定 owner 的 InputState；后台只接收不含回调的 LoadedScript。

use crate::abi::{input_str, read_sized, Failure, Outcome};
use crate::input::with_input;
use crate::tables::Object;
use crate::*;
use msime_engine_runtime::scripts::host::store::{Command, LoadedScript};
use msime_engine_runtime::scripts::host::{ResolvedPack, ResolvedScripts};
use msime_engine_runtime::scripts::{
    limits, Capability, CapabilitySet, Declaration, Hook, HookSet, Storage,
};
use msime_engine_runtime::session::standalone::StandaloneSession;
use serde::Deserialize;
use std::collections::HashSet;
use std::ffi::c_char;

#[derive(Deserialize)]
#[serde(deny_unknown_fields)]
struct Packs {
    packs: Vec<Object<Pack>>,
    #[serde(default)]
    grants_revision: Option<Object<GrantsRevision>>,
}
#[derive(Deserialize)]
#[serde(deny_unknown_fields)]
struct GrantsRevision {
    epoch: u64,
    value: u64,
}
#[derive(Deserialize)]
#[serde(deny_unknown_fields)]
struct Pack {
    id: String,
    #[serde(default)]
    pending: bool,
    hash: String,
    module: Vec<u8>,
    declaration: Object<Declared>,
    granted: Vec<String>,
    #[serde(default)]
    commands: Vec<Object<DeclaredCommand>>,
    #[serde(default)]
    settings: Vec<String>,
    #[serde(default)]
    data: Vec<Vec<u8>>,
}
#[derive(Deserialize)]
#[serde(deny_unknown_fields)]
struct Declared {
    permissions: Vec<String>,
    hooks: Vec<String>,
    #[serde(default = "default_memory_pages")]
    memory_pages: u32,
}
fn default_memory_pages() -> u32 {
    limits::DEFAULT_MEMORY_PAGES
}
#[derive(Deserialize)]
#[serde(deny_unknown_fields)]
struct DeclaredCommand {
    trigger: String,
    title: String,
    #[serde(default)]
    extended: bool,
}

struct Stored {
    id: String,
    epoch: u64,
    bytes: Storage,
}

/// 非 Send 的绑定和缓冲由 InputState 持有，直到成功替换或成功释放；写失败不会丢失旧上下文。
pub(crate) struct Bindings {
    scripts: ResolvedScripts,
    callbacks: Option<msime_engine_script_storage>,
    stored: Vec<Stored>,
}

impl Bindings {
    pub(crate) fn adopt_health(&self, session: &StandaloneSession, exists: bool) {
        if session.input().lifecycle.is_some() {
            self.scripts.adopt_health(session.script_domain(), exists);
        }
    }

    pub(crate) fn flush_health(
        &self,
        session: &StandaloneSession,
        write: impl FnOnce(&[u8]) -> bool,
    ) -> bool {
        session.input().lifecycle.is_none()
            || self.scripts.flush_health(session.script_domain(), write)
    }

    pub(crate) fn attach(&self, session: &mut StandaloneSession) {
        let mut changed = false;
        if let Some(lifecycle) = &session.input().lifecycle {
            lifecycle.with_scripts(|scripts| {
                if !scripts.has_resolved(&self.scripts) {
                    scripts.bind_resolved(self.scripts.clone());
                    changed = true;
                }
            });
        }
        if changed {
            session.input_mut().refresh_plugin_commands();
        }
    }

    pub(crate) fn flush(&self) -> Outcome {
        let mut failed = false;
        for stored in &self.stored {
            let Some(bytes) = stored.bytes.take_dirty() else {
                continue;
            };
            let Some(callbacks) = self.callbacks else {
                unreachable!("validated storage callbacks");
            };
            let write = callbacks.write.expect("validated storage write callback");
            // SAFETY: 宿主保证旧绑定直到成功替换或释放前有效；调用时持有 owner 可变借用，重入会返回 BUSY。
            let result = unsafe {
                write(
                    callbacks.context,
                    stored.id.as_ptr().cast(),
                    stored.id.len(),
                    stored.epoch,
                    bytes.as_ptr(),
                    bytes.len(),
                )
            };
            match result {
                MSIME_ENGINE_STORAGE_SAVED => {}
                MSIME_ENGINE_STORAGE_REFUSED => stored.bytes.clear(),
                _ => {
                    stored.bytes.mark_dirty();
                    failed = true;
                }
            }
        }
        if failed {
            Err(Failure::new(
                MSIME_ENGINE_STORAGE,
                "script storage write failed; retry an owner flush or free",
            ))
        } else {
            Ok(())
        }
    }
}

fn capabilities(names: Vec<String>) -> Outcome<CapabilitySet> {
    let mut result = CapabilitySet::EMPTY;
    for name in names {
        let capability = Capability::parse(&name)
            .ok_or_else(|| Failure::invalid("unknown script capability"))?;
        if result.contains(capability) {
            return Err(Failure::invalid("duplicate script capability"));
        }
        result.insert(capability);
    }
    result
        .check_rules()
        .map_err(|_| Failure::invalid("invalid script capability rules"))?;
    Ok(result)
}

fn resolved(packs: Packs) -> Outcome<Vec<ResolvedPack>> {
    if packs.packs.len() > limits::MAX_ENABLED_SCRIPTS {
        return Err(Failure::invalid("too many script packs"));
    }
    let mut ids = HashSet::new();
    packs
        .packs
        .into_iter()
        .map(|Object(pack)| {
            if pack.id.is_empty() || !ids.insert(pack.id.clone()) {
                return Err(Failure::invalid("empty or duplicate script id"));
            }
            if pack.hash.len() != 64
                || !pack
                    .hash
                    .bytes()
                    .all(|byte| byte.is_ascii_digit() || (b'a'..=b'f').contains(&byte))
            {
                return Err(Failure::invalid("invalid script content hash"));
            }
            if pack.module.len() > limits::MAX_MODULE_BYTES
                || pack.data.len() > limits::MAX_DATA_FILES
                || pack
                    .data
                    .iter()
                    .any(|bytes| bytes.len() > limits::MAX_DATA_FILE_BYTES)
                || pack.data.iter().map(Vec::len).sum::<usize>() > limits::MAX_DATA_TOTAL_BYTES
                || pack.settings.len() > limits::MAX_SETTINGS
            {
                return Err(Failure::invalid("script pack exceeds a resource limit"));
            }
            if pack.pending && (!pack.module.is_empty() || !pack.data.is_empty()) {
                return Err(Failure::invalid(
                    "pending script cannot contain module or data",
                ));
            }
            let Object(declared) = pack.declaration;
            let permissions = capabilities(declared.permissions)?;
            let granted = capabilities(pack.granted)?;
            let mut hooks = HookSet::EMPTY;
            for name in declared.hooks {
                let hook =
                    Hook::parse(&name).ok_or_else(|| Failure::invalid("unknown script hook"))?;
                if hooks.contains(hook) {
                    return Err(Failure::invalid("duplicate script hook"));
                }
                hooks.insert(hook);
            }
            Ok(ResolvedPack {
                id: pack.id,
                pending: pack.pending,
                loaded: LoadedScript {
                    content_hash: pack.hash,
                    declaration: Declaration {
                        capabilities: permissions,
                        hooks,
                        memory_pages: declared.memory_pages,
                    },
                    wasm: pack.module,
                    data: pack.data,
                },
                granted,
                commands: pack
                    .commands
                    .into_iter()
                    .map(|Object(command)| Command {
                        trigger: command.trigger,
                        title: command.title,
                        extended: command.extended,
                    })
                    .collect(),
                setting_values: pack.settings,
                storage: None,
            })
        })
        .collect()
}

// 唯一 C 导出在父模块；此处只实现 owner 绑定，不另声明一个带 cfg 的同名导出。
pub(super) unsafe fn set(
    input: *mut msime_engine_input,
    packs_json: *const c_char,
    len: usize,
    storage: *const msime_engine_script_storage,
) -> i32 {
    with_input(input, |state| {
        // SAFETY: 调用方保证输入字节有效。
        let text = unsafe { input_str(packs_json, len, "script packs") }?;
        let Object(packs): Object<Packs> = serde_json::from_str(text)
            .map_err(|_| Failure::invalid("invalid script packs JSON object"))?;
        let revision = packs
            .grants_revision
            .as_ref()
            .map(|Object(revision)| (revision.epoch, revision.value));
        if revision.is_some_and(|(epoch, value)| epoch >= 1 << 53 || value >= 1 << 53) {
            return Err(Failure::invalid("invalid script grant revision"));
        }
        let mut packs = resolved(packs)?;
        let persists = packs.iter().any(|pack| {
            pack.granted
                .intersection(pack.loaded.declaration.capabilities)
                .contains(Capability::PersistData)
        });
        let callbacks = if storage.is_null() {
            if persists {
                return Err(Failure::null("storage"));
            }
            None
        } else {
            // SAFETY: 调用方保证结构体可读。
            let callbacks = unsafe { read_sized(storage, "storage") }?;
            if persists && (callbacks.read.is_none() || callbacks.write.is_none()) {
                return Err(Failure::invalid("script storage requires both callbacks"));
            }
            Some(callbacks)
        };
        if let Some(lifecycle) = &state.session.input().lifecycle {
            lifecycle.with_scripts(msime_engine_runtime::scripts::host::ScriptSet::release);
        }
        state.flush_scripts()?;
        let mut stored = Vec::new();
        for pack in &mut packs {
            if !pack
                .granted
                .intersection(pack.loaded.declaration.capabilities)
                .contains(Capability::PersistData)
            {
                continue;
            }
            let callbacks = callbacks.expect("validated storage callbacks");
            let mut buffer = vec![0; limits::MAX_STORAGE_BYTES];
            let mut len = 0;
            let mut epoch = 0;
            // SAFETY: 固定容量缓冲和输出字段有效；上下文由宿主保证，回调仅在 owner 的借用范围内执行。
            let result = state.script_callbacks(|| unsafe {
                callbacks.read.expect("validated storage read callback")(
                    callbacks.context,
                    pack.id.as_ptr().cast(),
                    pack.id.len(),
                    buffer.as_mut_ptr(),
                    buffer.len(),
                    &mut len,
                    &mut epoch,
                )
            });
            if result == MSIME_ENGINE_STORAGE_SAVED && len <= buffer.len() {
                buffer.truncate(len);
            } else {
                buffer.clear();
                epoch = 0;
            }
            let bytes = Storage::new(buffer);
            pack.storage = Some(bytes.clone());
            stored.push(Stored {
                id: pack.id.clone(),
                epoch,
                bytes,
            });
        }
        let scripts =
            ResolvedScripts::with_revision(state.session.script_domain(), packs, revision)
                .map_err(|_| Failure::new(MSIME_ENGINE_FAILED, "script memory budget exhausted"))?;
        let bindings = Bindings {
            scripts,
            callbacks,
            stored,
        };
        bindings.attach(&mut state.session);
        state.scripts = Some(bindings);
        Ok(())
    })
}
