//! 脚本插件在输入法进程里的一侧（进程开关、每个会话的脚本集合、模块缓存、熔断和健康文件）在 `msime_engine_runtime::scripts::host`，这里原样 re-export，并留下 engine-runtime 碰不到的那部分：在 client-services 之上实现它的 `ScriptStore`（授权文件 `plugins::script_grants`、设置 `script_settings`、`/` 指令 `script_commands`、包 `script_pack`、持久存储 `script_storage`，健康文件经 client-core 的 `file_lock::replace_private_file` 写出，本地时钟）。运行条件、投递哪些事件和熔断规则见 engine-runtime 那边的模块说明。
//!
//! 持久存储的写盘仍由 client-services 的 `script_storage::write` 在插件目录的锁里核对授权和存储代次（10.3 节 G5）；engine-runtime 从不自己读授权文件。

// The scripts are attached to the runtime by engine-runtime's `SessionLifecycle::attach_scripts` since P1C-24.
pub(crate) use msime_engine_runtime::scripts::host::{enable, ScriptSet};

#[cfg(all(
    test,
    any(
        target_os = "macos",
        target_os = "windows",
        all(target_os = "linux", not(target_env = "ohos"))
    )
))]
pub(crate) use msime_engine_runtime::scripts::host::{
    health_snapshot, insert_ready, insert_ready_with_data, CallTexts, TEST_COMPILE_PANIC_ID,
    TEST_LOCAL_TIME, TEST_PANIC, TEST_PANICKED, TEST_SCRIPT_LOG, TEST_SLOW, TEST_SWITCH,
};

/// 会话选择加入生命周期时记下脚本插件的位置，交进本库在 client-services 之上的 `ScriptStore`。移动端什么都不记。
#[cfg(any(
    target_os = "macos",
    target_os = "windows",
    all(target_os = "linux", not(target_env = "ohos"))
))]
pub(crate) fn bind(
    scripts: &mut ScriptSet,
    root: Option<std::path::PathBuf>,
    builtin_packs: Option<std::path::PathBuf>,
    user_data: &str,
) {
    scripts.bind(store::shared(), root, builtin_packs, user_data);
}

#[cfg(not(any(
    target_os = "macos",
    target_os = "windows",
    all(target_os = "linux", not(target_env = "ohos"))
)))]
pub(crate) fn bind(
    scripts: &mut ScriptSet,
    root: Option<std::path::PathBuf>,
    builtin_packs: Option<std::path::PathBuf>,
    user_data: &str,
) {
    scripts.bind(root, builtin_packs, user_data);
}

/// 测试用的屏障：后台线程按顺序处理，`file` 写出来时，之前交过去的写入都已经完成。
#[cfg(all(
    test,
    any(
        target_os = "macos",
        target_os = "windows",
        all(target_os = "linux", not(target_env = "ohos"))
    )
))]
pub(crate) fn health_barrier(file: &std::path::Path) {
    msime_engine_runtime::scripts::host::health_barrier(&store::shared(), file);
}

/// `msime_engine_runtime::scripts::host::ScriptStore` 在 client-services 之上的实现。
#[cfg(any(
    target_os = "macos",
    target_os = "windows",
    all(target_os = "linux", not(target_env = "ohos"))
))]
mod store {
    use msime_client_core::file_lock;
    use msime_client_services::plugins::{
        pack_directory, script_commands, script_grants, script_pack, script_settings,
        script_storage, BuiltinDirs, PluginKind, MANIFEST_FILE,
    };
    use msime_engine_runtime::scripts::host::store::{
        Command, Declared, Grant, Grants, LoadedScript, PluginSettings, ScriptStore, Settings,
        Written,
    };
    use msime_engine_runtime::scripts::{CapabilitySet, LocalTime};
    use serde_json::{Map, Value};
    use std::io;
    use std::path::{Path, PathBuf};
    use std::sync::Arc;

    /// 无状态：每个操作都直接落到 client-services。
    pub(crate) struct ClientServicesStore;

    /// 交给脚本集合和测试屏障的那一份。
    pub(super) fn shared() -> Arc<dyn ScriptStore> {
        Arc::new(ClientServicesStore)
    }

    impl ScriptStore for ClientServicesStore {
        fn grants_path(&self, root: &Path) -> PathBuf {
            script_grants::document_path(root)
        }

        fn read_grants(&self, root: &Path) -> Grants {
            let grants = script_grants::read(root);
            Grants {
                revision_epoch: grants.revision_epoch,
                revision: grants.revision,
                enabled: grants
                    .enabled()
                    .map(|grant| Grant {
                        id: grant.id.clone(),
                        hash: grant.hash.clone(),
                        granted: grant.granted,
                    })
                    .collect(),
            }
        }

        fn settings_path(&self, root: &Path) -> PathBuf {
            script_settings::document_path(root)
        }

        fn read_settings(&self, root: &Path) -> Settings {
            Settings {
                plugins: script_settings::read(root)
                    .plugins
                    .into_iter()
                    .map(|(id, plugin)| {
                        (
                            id,
                            PluginSettings {
                                values: plugin.values,
                                storage_epoch: plugin.storage_epoch,
                            },
                        )
                    })
                    .collect(),
            }
        }

        fn manifest_path(
            &self,
            root: &Path,
            builtin_packs: Option<&Path>,
            id: &str,
        ) -> Option<PathBuf> {
            pack_directory(
                root,
                BuiltinDirs::packs(builtin_packs),
                PluginKind::Script,
                id,
            )
            .map(|directory| directory.join(MANIFEST_FILE))
        }

        fn granted_commands_of(
            &self,
            root: &Path,
            builtin_packs: Option<&Path>,
            id: &str,
            granted: CapabilitySet,
        ) -> Vec<Command> {
            script_commands::granted_commands_of(root, builtin_packs, id, granted)
                .into_iter()
                .map(|command| Command {
                    extended: command.arguments.is_extended(),
                    trigger: command.trigger,
                    title: command.title,
                })
                .collect()
        }

        fn random_bytes(&self, out: &mut [u8]) -> bool {
            script_commands::random_bytes(out)
        }

        fn declared(
            &self,
            root: &Path,
            builtin_packs: Option<&Path>,
            id: &str,
            stored: &Map<String, Value>,
        ) -> Result<Declared, String> {
            let pack = script_pack::declared(root, builtin_packs, id)?;
            Ok(Declared {
                permissions: pack.permissions,
                setting_values: script_pack::setting_values(&pack.settings, stored),
            })
        }

        fn load(
            &self,
            root: &Path,
            builtin_packs: Option<&Path>,
            id: &str,
        ) -> Result<LoadedScript, String> {
            let loaded = script_pack::load(root, builtin_packs, id)?;
            Ok(LoadedScript {
                declaration: loaded.pack.declaration(),
                content_hash: loaded.pack.content_hash,
                wasm: loaded.wasm,
                data: loaded.data,
            })
        }

        fn read_storage(&self, root: &Path, id: &str) -> Vec<u8> {
            script_storage::read(root, id)
        }

        fn write_storage(
            &self,
            root: &Path,
            id: &str,
            epoch: u64,
            bytes: &[u8],
        ) -> io::Result<Written> {
            Ok(match script_storage::write(root, id, epoch, bytes)? {
                script_storage::Written::Saved => Written::Saved,
                script_storage::Written::Refused => Written::Refused,
            })
        }

        fn replace_private_file(&self, path: &Path, contents: &[u8]) -> io::Result<()> {
            file_lock::replace_private_file(path, contents)
        }

        fn health_file_name(&self) -> &'static str {
            script_grants::HEALTH_FILE
        }

        fn local_time(&self) -> Option<LocalTime> {
            let now = time::OffsetDateTime::now_local().ok()?;
            let year = u32::try_from(now.year()).ok()?;
            Some(LocalTime {
                date: year * 10_000 + u32::from(u8::from(now.month())) * 100 + u32::from(now.day()),
                minute: u16::from(now.hour()) * 60 + u16::from(now.minute()),
                weekday: now.weekday().number_from_monday(),
                utc_offset_minutes: now.offset().whole_minutes(),
            })
        }
    }
}
