//! 脚本插件（只在桌面）：清单的版本与权限规则、`[script]` 表、模块校验、内容哈希、导入，以及 `script-grants.json` 的读写。
//!
//! 模块用手写的 wasm 二进制：client-services 不依赖 wat，测试也不提交 `.wasm`。

use super::script_grants::{self, ScriptGrantError, ScriptGrants};
use super::script_pack::{self, ScriptPack};
use super::*;
use msime_engine_runtime::scripts::{limits, Capability, CapabilitySet, Hook, HookSet};
use tempfile::tempdir;

const I32: u8 = 0x7f;
const I64: u8 = 0x7e;

/// 一个 import：名字、参数类型、结果类型。
type Import = (&'static str, &'static [u8], &'static [u8]);

/// `msime` 白名单里几个 import 的签名。
const COMMIT_SCALAR: Import = ("commit_scalar", &[I32], &[I64]);
const COMMIT_TEXT: Import = ("commit_text", &[I32, I32, I32], &[I32]);
const REWRITE_COMMIT: Import = ("rewrite_commit", &[I32, I32], &[I32]);
const COMPOSITION_SCALAR: Import = ("composition_scalar", &[I32], &[I64]);
const COMMAND_ROW: Import = ("command_row", &[I32, I32, I32, I32], &[I32]);

fn leb(mut value: usize, out: &mut Vec<u8>) {
    loop {
        let byte = (value & 0x7f) as u8;
        value >>= 7;
        if value == 0 {
            out.push(byte);
            return;
        }
        out.push(byte | 0x80);
    }
}

fn name(text: &str, out: &mut Vec<u8>) {
    leb(text.len(), out);
    out.extend_from_slice(text.as_bytes());
}

fn section(id: u8, content: &[u8], out: &mut Vec<u8>) {
    out.push(id);
    leb(content.len(), out);
    out.extend_from_slice(content);
}

/// 最小的 ABI v1 模块：一页内存导出为 `memory`，`msime_abi` 返回 1，`msime_on_event` 返回 0，按 `imports` 从 `msime` 导入函数。
fn module(imports: &[Import]) -> Vec<u8> {
    let mut out = b"\0asm\x01\0\0\0".to_vec();
    let signatures: Vec<(&[u8], &[u8])> = imports
        .iter()
        .map(|(_, params, results)| (*params, *results))
        .chain([(&[][..], &[I32][..]), (&[I32][..], &[I32][..])])
        .collect();
    let mut types = Vec::new();
    leb(signatures.len(), &mut types);
    for (params, results) in &signatures {
        types.push(0x60);
        leb(params.len(), &mut types);
        types.extend_from_slice(params);
        leb(results.len(), &mut types);
        types.extend_from_slice(results);
    }
    section(1, &types, &mut out);
    if !imports.is_empty() {
        let mut content = Vec::new();
        leb(imports.len(), &mut content);
        for (index, (import, _, _)) in imports.iter().enumerate() {
            name("msime", &mut content);
            name(import, &mut content);
            content.push(0x00);
            leb(index, &mut content);
        }
        section(2, &content, &mut out);
    }
    let mut functions = vec![2];
    leb(imports.len(), &mut functions);
    leb(imports.len() + 1, &mut functions);
    section(3, &functions, &mut out);
    section(5, &[1, 0x00, 1], &mut out);
    let mut exports = vec![3];
    name("memory", &mut exports);
    exports.extend_from_slice(&[0x02, 0]);
    name("msime_abi", &mut exports);
    exports.push(0x00);
    leb(imports.len(), &mut exports);
    name("msime_on_event", &mut exports);
    exports.push(0x00);
    leb(imports.len() + 1, &mut exports);
    section(7, &exports, &mut out);
    section(10, &[2, 4, 0, 0x41, 1, 0x0b, 4, 0, 0x41, 0, 0x0b], &mut out);
    out
}

/// 在模块末尾加一个自定义段，把整个文件补到恰好 `total` 字节。
fn padded(mut wasm: Vec<u8>, total: usize) -> Vec<u8> {
    // 段长用 3 字节的 LEB128 写（足够 1 MiB），名字 `pad` 占 4 字节。
    let payload = total - wasm.len() - 1 - 3 - 4;
    let length = 4 + payload;
    wasm.push(0);
    wasm.extend_from_slice(&[
        (length & 0x7f) as u8 | 0x80,
        ((length >> 7) & 0x7f) as u8 | 0x80,
        (length >> 14) as u8,
    ]);
    name("pad", &mut wasm);
    wasm.resize(total, 0);
    wasm
}

fn manifest(id: &str, permissions: &str, script: &str) -> String {
    format!("schema_version = 2\nkind = 'script'\nid = '{id}'\nname = '盘古之白'\nversion = '1.0.0'\nlicense = 'MIT'\npermissions = [{permissions}]\n[script]\n{script}")
}

const SCRIPT: &str = "abi = 1\nmodule = 'main.wasm'\nhooks = ['commit']\n";

/// 只读上屏文本的包：申请 `read_commit`，导入 `commit_scalar`。
fn reader(id: &str) -> (String, Vec<u8>) {
    (
        manifest(id, "'read_commit'", SCRIPT),
        module(&[COMMIT_SCALAR]),
    )
}

/// 在 `parent/<id>` 写一个脚本包，返回包目录。
fn write_pack(parent: &Path, id: &str, manifest: &str, wasm: &[u8]) -> PathBuf {
    let directory = parent.join(id);
    fs::create_dir_all(&directory).unwrap();
    fs::write(directory.join(MANIFEST_FILE), manifest).unwrap();
    fs::write(directory.join("main.wasm"), wasm).unwrap();
    directory
}

fn refusal(directory: &Path) -> String {
    match validate(directory) {
        Err(PluginError::Invalid(reason)) => reason,
        other => panic!("not refused as invalid: {other:?}"),
    }
}

fn script_content(summary: &PluginSummary) -> &ScriptPack {
    match &summary.content {
        PluginContent::Script(pack) => pack,
        other => panic!("not a script pack: {other:?}"),
    }
}

/// 导入 `parent/<id>` 的包，返回它的内容哈希。
fn import_pack(parent: &Path, root: &Path, id: &str, manifest: &str, wasm: &[u8]) -> String {
    let source = write_pack(parent, id, manifest, wasm);
    let summary = import(&source, root).unwrap();
    script_content(&summary).content_hash.clone()
}

#[test]
fn schema_version_and_permissions_are_checked_by_kind() {
    let files = tempdir().unwrap();
    let (script, wasm) = reader("pangu");
    let command_table = "schema_version = 1\nkind = 'command_table'\nid = 'sig'\nname = '签名'\nversion = '1'\nlicense = 'CC0-1.0'\n[[commands]]\ntrigger = 'sig'\ntitle = '签名'\ntemplate = '测试'\n";

    // script 只认 2，其他类型只认 1；1 和 2 以外的版本对哪种类型都先报版本。
    let directory = write_pack(files.path(), "pangu", &script, &wasm);
    assert_eq!(validate(&directory).unwrap().kind(), PluginKind::Script);
    for (from, to, expected) in [
        (
            "schema_version = 2",
            "schema_version = 1",
            "script 插件必须写 schema_version = 2",
        ),
        (
            "schema_version = 2",
            "schema_version = 3",
            "不支持这个 schema_version",
        ),
        ("schema_version = 2\n", "", "不支持这个 schema_version"),
        ("kind = 'script'", "kind = 'scripts'", "不是已知的插件类型"),
    ] {
        fs::write(directory.join(MANIFEST_FILE), script.replacen(from, to, 1)).unwrap();
        assert!(refusal(&directory).contains(expected), "{to}");
    }

    let directory = files.path().join("sig");
    fs::create_dir_all(&directory).unwrap();
    for (version, accepted) in [(1, true), (2, false), (3, false)] {
        fs::write(
            directory.join(MANIFEST_FILE),
            command_table.replacen(
                "schema_version = 1",
                &format!("schema_version = {version}"),
                1,
            ),
        )
        .unwrap();
        if accepted {
            assert_eq!(
                validate(&directory).unwrap().kind(),
                PluginKind::CommandTable
            );
        } else {
            assert!(refusal(&directory).contains("不支持这个 schema_version"));
        }
    }
    // 数据类插件照旧不能申请任何权限，白名单里的也不行。
    fs::write(
        directory.join(MANIFEST_FILE),
        format!("permissions = ['read_commit']\n{command_table}"),
    )
    .unwrap();
    assert!(refusal(&directory).contains("插件不能申请权限，permissions 必须为空"));
}

#[test]
fn script_permissions_are_a_whitelist_with_dependencies_and_one_exclusion() {
    let files = tempdir().unwrap();
    let cases: &[(&str, &[Import], &str)] = &[
        ("'network'", &[], "permissions 里有未知的权限 network"),
        (
            "'read_commit', 'read_commit'",
            &[COMMIT_SCALAR],
            "read_commit 重复了",
        ),
        ("1", &[], "每一项都必须是字符串"),
        (
            "'rewrite_commit'",
            &[REWRITE_COMMIT],
            "申请 rewrite_commit 必须同时申请 read_commit",
        ),
        (
            "'rerank_candidates'",
            &[],
            "申请 rerank_candidates 必须同时申请 read_candidates",
        ),
        (
            "'read_commit', 'rewrite_commit', 'read_composition'",
            &[COMMIT_SCALAR, REWRITE_COMMIT, COMPOSITION_SCALAR],
            "rewrite_commit 不能和 read_composition 同时申请",
        ),
    ];
    for (permissions, imports, expected) in cases {
        let directory = write_pack(
            files.path(),
            "pangu",
            &manifest("pangu", permissions, SCRIPT),
            &module(imports),
        );
        let reason = refusal(&directory);
        assert!(reason.contains(expected), "{permissions}: {reason}");
    }
    let directory = write_pack(
        files.path(),
        "pangu",
        &manifest("pangu", "", SCRIPT).replace("permissions = []", "permissions = 'all'"),
        &module(&[]),
    );
    assert!(refusal(&directory).contains("permissions 必须是数组"));

    // 读和改写上屏一起申请是 pangu 示例的组合，可以。
    let directory = write_pack(
        files.path(),
        "pangu",
        &manifest("pangu", "'read_commit', 'rewrite_commit'", SCRIPT),
        &module(&[COMMIT_TEXT, REWRITE_COMMIT]),
    );
    let summary = validate(&directory).unwrap();
    assert_eq!(
        script_content(&summary).permissions,
        CapabilitySet::EMPTY
            .with(Capability::ReadCommit)
            .with(Capability::RewriteCommit)
    );
    // 不写 permissions 等于不申请：只用不需要能力的 import 也是合法的脚本。
    let directory = write_pack(
        files.path(),
        "pangu",
        &manifest("pangu", "", SCRIPT).replace("permissions = []\n", ""),
        &module(&[]),
    );
    assert!(script_content(&validate(&directory).unwrap())
        .permissions
        .is_empty());
}

#[test]
fn the_script_table_and_its_module_are_checked_without_running_anything() {
    let files = tempdir().unwrap();
    let (script, wasm) = reader("pangu");
    let cases: &[(&str, &str, &str)] = &[
        ("[script]\n", "[scripts]\n", "未知的键 scripts"),
        (
            "abi = 1\n",
            "abi = 1\nentry = 'main'\n",
            "script 里有未知的键 entry",
        ),
        ("abi = 1", "abi = 2", "script.abi 只能是 1"),
        ("abi = 1\n", "", "script.abi 只能是 1"),
        (
            "module = 'main.wasm'",
            "module = '../main.wasm'",
            "文件名 ../main.wasm 无效",
        ),
        (
            "module = 'main.wasm'",
            "module = 'missing.wasm'",
            "缺少数据文件 missing.wasm",
        ),
        (
            "module = 'main.wasm'",
            "module = 'main.txt'",
            "main.txt 的扩展名必须是 .wasm",
        ),
        ("hooks = ['commit']", "hooks = []", "至少要有一个钩子"),
        (
            "hooks = ['commit']",
            "hooks = 'commit'",
            "script.hooks 必须是数组",
        ),
        (
            "hooks = ['commit']",
            "hooks = ['key_down']",
            "未知的钩子 key_down",
        ),
        (
            "hooks = ['commit']",
            "hooks = ['commit', 'commit']",
            "commit 重复了",
        ),
        (
            "hooks = ['commit']\n",
            "hooks = ['commit']\nmemory_pages = 0\n",
            "memory_pages 必须是 1 到 64",
        ),
        (
            "hooks = ['commit']\n",
            "hooks = ['commit']\nmemory_pages = 65\n",
            "memory_pages 必须是 1 到 64",
        ),
        (
            "hooks = ['commit']\n",
            "hooks = ['commit']\nmemory_pages = '16'\n",
            "memory_pages 必须是 1 到 64",
        ),
    ];
    for (from, to, expected) in cases {
        let changed = script.replacen(from, to, 1);
        assert_ne!(changed, script, "{from}");
        let directory = write_pack(files.path(), "pangu", &changed, &wasm);
        let reason = refusal(&directory);
        assert!(reason.contains(expected), "{to}: {reason}");
    }
    let without_table = format!("{}\n", script.split("[script]").next().unwrap().trim_end());
    let directory = write_pack(files.path(), "pangu", &without_table, &wasm);
    assert!(refusal(&directory).contains("脚本插件缺少 script 表"));

    // 模块本身：不是 wasm、导入了没申请的能力、申请了却没用到、超过 256 KiB。
    let modules: &[(&str, Vec<u8>, &str)] = &[
        (
            "'read_commit'",
            b"(module)".to_vec(),
            "main.wasm 不是有效的脚本模块",
        ),
        (
            "",
            module(&[COMMIT_SCALAR]),
            "needs permission `read_commit`",
        ),
        ("'read_commit'", module(&[]), "no import that uses it"),
        (
            "'read_commit'",
            padded(
                module(&[COMMIT_SCALAR]),
                script_pack::MAX_MODULE_BYTES as usize + 1,
            ),
            "main.wasm 为空或太大",
        ),
        ("'read_commit'", Vec::new(), "main.wasm 为空或太大"),
    ];
    for (permissions, wasm, expected) in modules {
        let directory = write_pack(
            files.path(),
            "pangu",
            &manifest("pangu", permissions, SCRIPT),
            wasm,
        );
        let reason = refusal(&directory);
        assert!(reason.contains(expected), "{expected}: {reason}");
    }
    // 恰好 256 KiB 的模块可以。
    let directory = write_pack(
        files.path(),
        "pangu",
        &script,
        &padded(
            module(&[COMMIT_SCALAR]),
            script_pack::MAX_MODULE_BYTES as usize,
        ),
    );
    validate(&directory).unwrap();
}

#[test]
fn a_script_pack_is_summarized_with_its_declaration_and_content_hash() {
    let files = tempdir().unwrap();
    let script = manifest(
        "pangu",
        "'read_commit', 'rewrite_commit'",
        "abi = 1\nmodule = 'main.wasm'\nhooks = ['before_commit', 'commit']\nmemory_pages = 4\n",
    );
    let wasm = module(&[COMMIT_TEXT, REWRITE_COMMIT]);
    let directory = write_pack(files.path(), "pangu", &script, &wasm);
    fs::write(directory.join("README.md"), "说明").unwrap();
    let summary = validate(&directory).unwrap();
    let pack = script_content(&summary);
    assert_eq!(pack.module, "main.wasm");
    assert_eq!(
        pack.hooks,
        HookSet::EMPTY.with(Hook::BeforeCommit).with(Hook::Commit)
    );
    assert_eq!(pack.memory_pages, 4);
    assert_eq!(
        pack.content_hash,
        script_pack::content_hash(script.as_bytes(), &wasm)
    );
    assert_eq!(pack.declaration().memory_pages, 4);
    let json = serde_json::to_value(&summary).unwrap();
    assert_eq!(json["kind"], "script");
    assert_eq!(
        json["hooks"],
        serde_json::json!(["before_commit", "commit"])
    );
    assert_eq!(
        json["permissions"],
        serde_json::json!(["read_commit", "rewrite_commit"])
    );
    assert_eq!(json["content_hash"], pack.content_hash.as_str());
    assert!(json.get("module_bytes").is_none());

    // 默认 16 页。
    let (script, wasm) = reader("pangu");
    let directory = write_pack(files.path(), "pangu", &script, &wasm);
    let summary = validate(&directory).unwrap();
    assert_eq!(
        script_content(&summary).memory_pages,
        limits::DEFAULT_MEMORY_PAGES
    );
}

#[test]
fn the_content_hash_covers_the_manifest_and_the_module_but_not_notices() {
    let files = tempdir().unwrap();
    let (script, wasm) = reader("pangu");
    let directory = write_pack(files.path(), "pangu", &script, &wasm);
    let hash = |directory: &Path| {
        script_content(&validate(directory).unwrap())
            .content_hash
            .clone()
    };
    let original = hash(&directory);
    assert_eq!(original.len(), 64);
    fs::write(directory.join("NOTICE.txt"), "另一份说明").unwrap();
    assert_eq!(hash(&directory), original);
    fs::write(
        directory.join(MANIFEST_FILE),
        script.replace("version = '1.0.0'", "version = '1.0.1'"),
    )
    .unwrap();
    assert_ne!(hash(&directory), original);
    fs::write(directory.join(MANIFEST_FILE), &script).unwrap();
    assert_eq!(hash(&directory), original);
    fs::write(
        directory.join("main.wasm"),
        padded(wasm.clone(), wasm.len() + 16),
    )
    .unwrap();
    assert_ne!(hash(&directory), original);
    // 两段之间有长度分隔：字节挪到另一段里，哈希也不同。
    assert_ne!(
        script_pack::content_hash(b"ab", b"c"),
        script_pack::content_hash(b"a", b"bc")
    );
}

/// `msime-pack run` 读包的入口：规则同 `validate`，交出的字节就是哈希的那一份；不是脚本包、或者包本身不合规时报和 `validate` 同样的错误。
#[test]
fn load_script_source_hands_over_what_validate_accepted() {
    let files = tempdir().unwrap();
    let (script, wasm) = reader("pangu");
    let directory = write_pack(files.path(), "pangu", &script, &wasm);
    let loaded = load_script_source(&directory, ReservedIds::Refuse).unwrap();
    assert_eq!(loaded.id, "pangu");
    assert_eq!(loaded.wasm, wasm);
    assert_eq!(
        loaded.pack.content_hash,
        script_pack::content_hash(script.as_bytes(), &wasm)
    );
    assert_eq!(loaded.pack.module_bytes, None);

    let phrases = Path::new(env!("CARGO_MANIFEST_DIR"))
        .join("tests/fixtures/plugin-packs/valid/phrase_table-basic");
    assert!(validate(&phrases).is_ok());
    assert!(matches!(
        load_script_source(&phrases, ReservedIds::Refuse),
        Err(PluginError::Invalid(reason)) if reason.contains("只有脚本插件")
    ));

    fs::write(directory.join("main.wasm"), b"not wasm").unwrap();
    assert_eq!(
        load_script_source(&directory, ReservedIds::Refuse)
            .unwrap_err()
            .to_string(),
        validate(&directory).unwrap_err().to_string()
    );
    assert!(matches!(
        load_script_source(&files.path().join("missing"), ReservedIds::Refuse),
        Err(PluginError::UnsupportedSource)
    ));
}

#[test]
fn load_hands_over_the_module_it_hashed_and_scan_lists_scripts_that_pages_leave_out() {
    let files = tempdir().unwrap();
    let state = tempdir().unwrap();
    let root = state.path().join("plugins");
    let (script, wasm) = reader("pangu");
    let hash = import_pack(files.path(), &root, "pangu", &script, &wasm);
    assert!(root.join("script/pangu/main.wasm").is_file());

    let loaded = script_pack::load(&root, None, "pangu").unwrap();
    assert_eq!(loaded.id, "pangu");
    assert_eq!(loaded.wasm, wasm);
    assert_eq!(loaded.pack.content_hash, hash);
    assert_eq!(loaded.pack.module_bytes, None);
    assert!(script_pack::load(&root, None, "missing").is_err());
    assert!(script_pack::load(&root, None, "../pangu").is_err());

    // 目录里列得出脚本包和坏掉的脚本文件夹，设置页的目录命令把它们都去掉。
    fs::create_dir_all(root.join("script/broken")).unwrap();
    let catalog = scan(&root, BuiltinDirs::default());
    assert_eq!(catalog.packages.len(), 1);
    assert_eq!(catalog.packages[0].kind(), PluginKind::Script);
    assert_eq!(catalog.issues.len(), 1);
    assert_eq!(catalog.issues[0].kind, PluginKind::Script);
    let listed = catalog.without_scripts();
    assert!(listed.packages.is_empty());
    assert!(listed.issues.is_empty());

    // 桌面上脚本插件可以发布到社区：打包用的是和安装同一份校验器。
    assert!(community::PUBLISHABLE_KINDS.contains(&PluginKind::Script));
    let packed = community::pack(&root, PluginKind::Script, "pangu").unwrap();
    assert_eq!(packed.kind, PluginKind::Script);
    assert_eq!(packed.plugin_id, "pangu");
}

#[test]
fn a_community_script_pack_installs_without_any_grant() {
    let files = tempdir().unwrap();
    let author = tempdir().unwrap();
    let reader_state = tempdir().unwrap();
    let author_root = author.path().join("plugins");
    let root = reader_state.path().join("plugins");
    let (script, wasm) = reader("pangu");
    let hash = import_pack(files.path(), &author_root, "pangu", &script, &wasm);
    let packed = community::pack(&author_root, PluginKind::Script, "pangu").unwrap();

    // 官方脚本包不能发布，和其他类型的内置包一样。
    assert!(community::pack(&author_root, PluginKind::Script, "uuid").is_err());

    use base64::Engine as _;
    let download = community::CommunityPluginDownload {
        id: uuid::Uuid::from_u128(7),
        kind: PluginKind::Script,
        plugin_id: "pangu".into(),
        version: packed.version.clone(),
        size: packed.archive.len() as u64,
        sha256: packed.sha256.clone(),
        archive: base64::engine::general_purpose::STANDARD.encode(&packed.archive),
    };
    let installed = community::install(&root, &download, PluginKind::Script, "pangu").unwrap();
    assert_eq!(installed.kind(), PluginKind::Script);
    assert_eq!(script_content(&installed).content_hash, hash);
    // 安装不授予任何能力：授权文件没有这一项，要在脚本插件页里启用并勾选。
    assert_eq!(script_grants::read(&root), ScriptGrants::default());
}

#[test]
fn the_settings_import_refuses_script_packs_in_release_builds_before_installing_anything() {
    let files = tempdir().unwrap();
    let state = tempdir().unwrap();
    let root = state.path().join("plugins");
    let (script, wasm) = reader("pangu");
    let source = write_pack(files.path(), "pangu", &script, &wasm);

    // release 构建里设置页的导入走的就是这条路：和移动端遇到 `script` 一样报未知类型，不留包目录，也不写授权。
    match super::import::import_inner(&source, &root, false) {
        Err(PluginError::Invalid(reason)) => assert_eq!(reason, UNKNOWN_KIND),
        other => panic!("not refused as an unknown kind: {other:?}"),
    }
    assert!(!root.join("script/pangu").exists());
    assert!(!root.join(script_grants::GRANTS_FILE).exists());
    assert!(script_grants::read(&root).plugins.is_empty());

    // 没有授权页的设置宿主只在开发构建里接受脚本包。
    assert_eq!(
        super::import::import_without_script_page(&source, &root).is_ok(),
        cfg!(debug_assertions)
    );
    assert_eq!(root.join("script/pangu").is_dir(), cfg!(debug_assertions));

    // 有授权页的设置宿主（桌面外壳的设置页、Windows 的原生设置应用）在三个桌面平台的开发构建和 release 构建里都接受脚本包。
    let other = tempdir().unwrap();
    let other_root = other.path().join("plugins");
    assert!(import_from_settings(&source, &other_root).is_ok());
    assert!(other_root.join("script/pangu").is_dir());
}

fn read_commit() -> CapabilitySet {
    CapabilitySet::EMPTY.with(Capability::ReadCommit)
}

#[test]
fn grants_are_bound_to_the_content_hash() {
    let files = tempdir().unwrap();
    let state = tempdir().unwrap();
    let root = state.path().join("plugins");
    let (script, wasm) = reader("pangu");
    let hash = import_pack(files.path(), &root, "pangu", &script, &wasm);
    assert_eq!(script_grants::read(&root), ScriptGrants::default());

    let grants = script_grants::set(&root, None, "pangu", &hash, true, read_commit()).unwrap();
    // 每次写入 revision 都变大，不小于当前时间的微秒数。
    let mut revision = grants.revision;
    assert!(revision > 1 << 50 && revision < script_grants::MAX_REVISION);
    let mut advanced = |grants: &ScriptGrants| {
        assert!(
            grants.revision > revision,
            "{} <= {revision}",
            grants.revision
        );
        revision = grants.revision;
    };
    assert_eq!(script_grants::read(&root), grants);
    let enabled: Vec<_> = grants.enabled().map(|grant| grant.id.as_str()).collect();
    assert_eq!(enabled, ["pangu"]);
    assert!(script_grants::document_path(&root).is_file());

    // 授权页展示之后包被换过：哈希对不上就不写。
    assert!(matches!(
        script_grants::set(&root, None, "pangu", &"0".repeat(64), true, read_commit()),
        Err(ScriptGrantError::Changed)
    ));
    assert!(matches!(
        script_grants::set(&root, None, "other", &hash, true, read_commit()),
        Err(ScriptGrantError::Missing(_))
    ));

    // 原样重新导入：授权保留，revision 变大。
    assert_eq!(
        import_pack(files.path(), &root, "pangu", &script, &wasm),
        hash
    );
    let grants = script_grants::read(&root);
    advanced(&grants);
    assert!(grants.get("pangu").unwrap().enabled);
    assert_eq!(grants.get("pangu").unwrap().granted, read_commit());

    // 导入了不同的内容：停用并清空授予项，保留旧哈希。
    let updated = script.replace("version = '1.0.0'", "version = '1.1.0'");
    let new_hash = import_pack(files.path(), &root, "pangu", &updated, &wasm);
    assert_ne!(new_hash, hash);
    let grants = script_grants::read(&root);
    advanced(&grants);
    let entry = grants.get("pangu").unwrap();
    assert!(!entry.enabled);
    assert!(entry.granted.is_empty());
    assert_eq!(entry.hash, hash);
    assert_eq!(grants.enabled().count(), 0);

    // 用新哈希重新授权。
    let grants = script_grants::set(&root, None, "pangu", &new_hash, true, read_commit()).unwrap();
    advanced(&grants);
    assert_eq!(grants.get("pangu").unwrap().hash, new_hash);
    // 撤销：条目还在，停用。
    let grants =
        script_grants::set(&root, None, "pangu", &new_hash, false, CapabilitySet::EMPTY).unwrap();
    advanced(&grants);
    assert!(!grants.get("pangu").unwrap().enabled);
}

#[test]
fn removing_a_script_pack_drops_its_grant_so_a_reimport_starts_ungranted() {
    let files = tempdir().unwrap();
    let state = tempdir().unwrap();
    let root = state.path().join("plugins");
    let (script, wasm) = reader("pangu");
    let hash = import_pack(files.path(), &root, "pangu", &script, &wasm);
    let granted = script_grants::set(&root, None, "pangu", &hash, true, read_commit()).unwrap();

    remove_named(&root, "script", "pangu").unwrap();
    assert!(!root.join("script/pangu").exists());
    let grants = script_grants::read(&root);
    assert!(grants.revision > granted.revision);
    assert!(grants.plugins.is_empty());

    import_pack(files.path(), &root, "pangu", &script, &wasm);
    assert!(script_grants::read(&root).plugins.is_empty());

    // 包目录被手工删掉之后再导入同样的内容，留下的条目也不会复活。
    script_grants::set(&root, None, "pangu", &hash, true, read_commit()).unwrap();
    fs::remove_dir_all(root.join("script/pangu")).unwrap();
    import_pack(files.path(), &root, "pangu", &script, &wasm);
    let grants = script_grants::read(&root);
    assert!(!grants.get("pangu").unwrap().enabled);
}

#[test]
fn granted_capabilities_are_a_subset_of_the_manifest_and_follow_the_rules() {
    let files = tempdir().unwrap();
    let state = tempdir().unwrap();
    let root = state.path().join("plugins");
    let hash = import_pack(
        files.path(),
        &root,
        "pangu",
        &manifest("pangu", "'read_commit', 'rewrite_commit'", SCRIPT),
        &module(&[COMMIT_TEXT, REWRITE_COMMIT]),
    );
    let refused = |granted: CapabilitySet| match script_grants::set(
        &root, None, "pangu", &hash, true, granted,
    ) {
        Err(ScriptGrantError::Invalid(reason)) => reason,
        other => panic!("{granted:?}: {other:?}"),
    };
    assert!(refused(read_commit().with(Capability::ReadComposition))
        .contains("清单没有申请 read_composition"));
    assert!(
        refused(CapabilitySet::EMPTY.with(Capability::RewriteCommit))
            .contains("申请 rewrite_commit 必须同时申请 read_commit")
    );
    // 少授几项可以：实际生效的是交集。
    script_grants::set(&root, None, "pangu", &hash, true, read_commit()).unwrap();
    script_grants::set(
        &root,
        None,
        "pangu",
        &hash,
        true,
        read_commit().with(Capability::RewriteCommit),
    )
    .unwrap();
    assert!(matches!(
        script_grants::set(&root, None, "../pangu", &hash, true, read_commit()),
        Err(ScriptGrantError::Invalid(_))
    ));
    // 设置页传来的能力名：认识的换成集合，不认识的整个拒绝，而不是悄悄丢掉一项。
    assert_eq!(
        script_grants::capabilities(&["rewrite_commit".into(), "read_commit".into()]).unwrap(),
        read_commit().with(Capability::RewriteCommit)
    );
    assert!(matches!(
        script_grants::capabilities(&["read_commit".into(), "teleport".into()]),
        Err(ScriptGrantError::Invalid(reason)) if reason == "未知的能力 teleport"
    ));
}

#[test]
fn unreadable_or_unknown_grant_files_enable_nothing() {
    let files = tempdir().unwrap();
    let state = tempdir().unwrap();
    let root = state.path().join("plugins");
    let (script, wasm) = reader("pangu");
    let hash = import_pack(files.path(), &root, "pangu", &script, &wasm);
    let document = script_grants::document_path(&root);
    let entry = |id: &str, hash: &str, granted: &str| {
        format!("{{\"id\":\"{id}\",\"hash\":\"{hash}\",\"enabled\":true,\"granted\":[{granted}]}}")
    };

    // 不认识的格式版本：什么都不启用，也不覆盖它。
    fs::write(
        &document,
        format!(
            "{{\"format_version\":2,\"revision\":7,\"plugins\":[{}]}}",
            entry("pangu", &hash, "\"read_commit\"")
        ),
    )
    .unwrap();
    assert_eq!(script_grants::read(&root), ScriptGrants::default());
    assert!(matches!(
        script_grants::set(&root, None, "pangu", &hash, true, read_commit()),
        Err(ScriptGrantError::Format)
    ));
    // 不是合法 JSON：什么都不启用，写入时整份重写。
    fs::write(&document, b"{\"format_version\":1,").unwrap();
    assert_eq!(script_grants::read(&root), ScriptGrants::default());
    script_grants::set(&root, None, "pangu", &hash, true, read_commit()).unwrap();
    assert_eq!(script_grants::read(&root).enabled().count(), 1);

    // 未知字段照常读；不合规的条目只跳过它自己；同一个 id 只认第一条；不认识的能力名丢掉。
    fs::write(
        &document,
        format!(
            "{{\"format_version\":1,\"revision\":9,\"future\":true,\"plugins\":[{},{},{},{},{}]}}",
            entry("bad id", &hash, "\"read_commit\""),
            entry("short", "abc", "\"read_commit\""),
            entry(
                "exclusive",
                &hash,
                "\"read_commit\",\"rewrite_commit\",\"read_composition\""
            ),
            entry("pangu", &hash, "\"read_commit\",\"teleport\"").replace('}', ",\"note\":\"x\"}"),
            entry("pangu", &hash, "").replace("true", "false"),
        ),
    )
    .unwrap();
    let grants = script_grants::read(&root);
    assert_eq!(grants.revision, 9);
    assert_eq!(grants.plugins.len(), 1);
    let pangu = grants.get("pangu").unwrap();
    assert!(pangu.enabled);
    assert_eq!(pangu.granted, read_commit());

    // 符号链接不跟随。
    #[cfg(unix)]
    {
        let elsewhere = files.path().join("grants.json");
        fs::rename(&document, &elsewhere).unwrap();
        std::os::unix::fs::symlink(&elsewhere, &document).unwrap();
        assert_eq!(script_grants::read(&root), ScriptGrants::default());
    }
}

#[test]
fn enabling_is_bounded_by_the_script_count_and_the_memory_budget() {
    let files = tempdir().unwrap();
    let state = tempdir().unwrap();
    let root = state.path().join("plugins");
    let mut hashes = Vec::new();
    for index in 0..=limits::MAX_ENABLED_SCRIPTS {
        let id = format!("small{index}");
        let (script, wasm) = reader(&id);
        hashes.push((
            id.clone(),
            import_pack(files.path(), &root, &id, &script, &wasm),
        ));
    }
    let (last, rest) = hashes.split_last().unwrap();
    for (id, hash) in rest {
        script_grants::set(&root, None, id, hash, true, read_commit()).unwrap();
    }
    assert!(matches!(
        script_grants::set(&root, None, &last.0, &last.1, true, read_commit()),
        Err(ScriptGrantError::Limit)
    ));
    // 停用一个就腾出位置；停用不受上限约束。
    script_grants::set(&root, None, &rest[0].0, &rest[0].1, false, read_commit()).unwrap();
    script_grants::set(&root, None, &last.0, &last.1, true, read_commit()).unwrap();
    let grants = script_grants::read(&root);
    assert_eq!(grants.enabled().count(), limits::MAX_ENABLED_SCRIPTS);
    // 新条目排在最后执行。
    assert_eq!(grants.plugins.last().unwrap().id, last.0);

    // 256 KiB、64 页的模块：线性内存 4 MiB，编译结果按上界估算 32 MiB，一个就占掉总账的一半多，第二个放不下。
    let state = tempdir().unwrap();
    let root = state.path().join("plugins");
    let big = padded(
        module(&[COMMIT_SCALAR]),
        script_pack::MAX_MODULE_BYTES as usize,
    );
    let fitting = limits::PROCESS_MEMORY_BYTES
        / limits::script_memory_bytes(big.len(), limits::MAX_MEMORY_PAGES);
    assert!(fitting < limits::MAX_ENABLED_SCRIPTS);
    let mut hashes = Vec::new();
    for index in 0..=fitting {
        let id = format!("big{index}");
        let script = manifest(
            &id,
            "'read_commit'",
            &format!("{SCRIPT}memory_pages = {}\n", limits::MAX_MEMORY_PAGES),
        );
        hashes.push((
            id.clone(),
            import_pack(files.path(), &root, &id, &script, &big),
        ));
    }
    let (last, rest) = hashes.split_last().unwrap();
    for (id, hash) in rest {
        script_grants::set(&root, None, id, hash, true, read_commit()).unwrap();
    }
    assert!(matches!(
        script_grants::set(&root, None, &last.0, &last.1, true, read_commit()),
        Err(ScriptGrantError::Memory)
    ));
    script_grants::set(&root, None, &last.0, &last.1, false, read_commit()).unwrap();
}

#[test]
fn grant_failures_carry_their_own_codes() {
    for (error, code) in [
        (
            ScriptGrantError::Missing("x".into()),
            "plugin_script_missing",
        ),
        (ScriptGrantError::Changed, "plugin_script_changed"),
        (
            ScriptGrantError::Invalid("x".into()),
            "plugin_script_grant_invalid",
        ),
        (ScriptGrantError::Limit, "plugin_script_limit"),
        (ScriptGrantError::Memory, "plugin_script_memory"),
        (ScriptGrantError::Format, "plugin_script_grants_format"),
        (ScriptGrantError::Storage, "plugin_storage"),
    ] {
        assert_eq!(PluginFailure::from(error).code, code);
    }
}

#[test]
fn a_leftover_mac_field_from_earlier_builds_still_loads_and_runs() {
    let files = tempdir().unwrap();
    let state = tempdir().unwrap();
    let root = state.path().join("plugins");
    let (script, wasm) = reader("pangu");
    let hash = import_pack(files.path(), &root, "pangu", &script, &wasm);
    let (other_script, other_wasm) = reader("other");
    let other_hash = import_pack(files.path(), &root, "other", &other_script, &other_wasm);
    // 早期开发构建在 macOS 上给条目写过 `mac`，有的条目没有它。授权不再签名，这个字段当作未知字段忽略，没有它也不拒绝任何条目。
    let document = script_grants::document_path(&root);
    fs::write(
        &document,
        serde_json::to_vec(&serde_json::json!({
            "format_version": 1,
            "revision": 7,
            "plugins": [
                {"id": "pangu", "hash": hash, "enabled": true, "granted": ["read_commit"], "mac": "0".repeat(64)},
                {"id": "other", "hash": other_hash, "enabled": true, "granted": ["read_commit"]},
            ],
        }))
        .unwrap(),
    )
    .unwrap();
    let grants = script_grants::read(&root);
    assert_eq!(grants.revision, 7);
    assert_eq!(
        grants
            .enabled()
            .map(|grant| (grant.id.as_str(), grant.hash.as_str(), grant.granted))
            .collect::<Vec<_>>(),
        [
            ("pangu", hash.as_str(), read_commit()),
            ("other", other_hash.as_str(), read_commit())
        ]
    );
    // 下一次写入照常，写出的文件里不再有 `mac`。
    let grants = script_grants::reorder(&root, &["other".into()]).unwrap();
    assert!(grants.revision > 7);
    assert_eq!(script_grants::read(&root), grants);
    assert!(!String::from_utf8(fs::read(&document).unwrap())
        .unwrap()
        .contains("\"mac\""));
}

#[test]
fn reordering_changes_the_execution_order() {
    let files = tempdir().unwrap();
    let state = tempdir().unwrap();
    let root = state.path().join("plugins");
    let mut ids = Vec::new();
    for id in ["first", "second", "third"] {
        let (script, wasm) = reader(id);
        let hash = import_pack(files.path(), &root, id, &script, &wasm);
        script_grants::set(&root, None, id, &hash, true, read_commit()).unwrap();
        ids.push(id.to_owned());
    }
    let order = |grants: &ScriptGrants| -> Vec<String> {
        grants.enabled().map(|grant| grant.id.clone()).collect()
    };
    let before = script_grants::read(&root);
    assert_eq!(order(&before), ["first", "second", "third"]);

    let grants = script_grants::reorder(&root, &["third".into(), "first".into()]).unwrap();
    assert!(grants.revision > before.revision);
    // 列出的排在最前，没列出的按原来的相对顺序排在后面，照常运行。
    assert_eq!(order(&grants), ["third", "first", "second"]);
    assert_eq!(script_grants::read(&root), grants);

    for (bad, reason) in [
        (vec!["missing".to_owned()], "没有 missing 的授权"),
        (vec!["first".to_owned(), "first".to_owned()], "first 重复了"),
    ] {
        match script_grants::reorder(&root, &bad) {
            Err(ScriptGrantError::Invalid(message)) => assert_eq!(message, reason),
            other => panic!("{bad:?}: {other:?}"),
        }
    }
    assert_eq!(script_grants::read(&root), grants);
}

#[test]
fn a_new_content_hash_voids_the_grant_even_when_the_file_still_names_the_old_one() {
    let files = tempdir().unwrap();
    let state = tempdir().unwrap();
    let root = state.path().join("plugins");
    let (script, wasm) = reader("pangu");
    let hash = import_pack(files.path(), &root, "pangu", &script, &wasm);
    script_grants::set(&root, None, "pangu", &hash, true, read_commit()).unwrap();
    // 包被换了内容（不经导入，直接改文件）：条目仍写着旧哈希，读出来和已安装的包对不上（宿主据此不运行它，见 host-api 的 `a_grant_whose_hash_no_longer_matches_the_pack_never_runs`）。授权页拿旧哈希写入被拒绝，拿现在的哈希重新授权才生效。
    fs::write(
        root.join("script/pangu/plugin.toml"),
        script.replace("version = '1.0.0'", "version = '1.0.1'"),
    )
    .unwrap();
    let installed = script_pack::load(&root, None, "pangu").unwrap();
    assert_ne!(installed.pack.content_hash, hash);
    let grants = script_grants::read(&root);
    let entry = grants.get("pangu").unwrap();
    assert_eq!(entry.hash, hash);
    assert_ne!(entry.hash, installed.pack.content_hash);
    assert!(matches!(
        script_grants::set(&root, None, "pangu", &hash, true, read_commit()),
        Err(ScriptGrantError::Changed)
    ));
    let grants = script_grants::set(
        &root,
        None,
        "pangu",
        &installed.pack.content_hash,
        true,
        read_commit(),
    )
    .unwrap();
    assert_eq!(
        grants.get("pangu").unwrap().hash,
        installed.pack.content_hash
    );
}

#[test]
fn a_forged_revision_neither_freezes_nor_rewinds_the_writer() {
    let files = tempdir().unwrap();
    let state = tempdir().unwrap();
    let root = state.path().join("plugins");
    let (script, wasm) = reader("pangu");
    let hash = import_pack(files.path(), &root, "pangu", &script, &wasm);
    let document = script_grants::document_path(&root);

    // 一份伪造的文件把 revision 写成 `u64::MAX`：之后的写入不接着它加，每次写入的 revision 仍然各不相同、一次比一次大。
    fs::write(
        &document,
        format!(
            "{{\"format_version\":1,\"revision\":{},\"plugins\":[]}}",
            u64::MAX
        ),
    )
    .unwrap();
    // 输入法进程不能先记住这个极大 revision：设置页随后写出的正常值比它小，
    // 熔断状态就永远不会因授权变化而恢复。
    assert_eq!(
        script_grants::read(&root),
        script_grants::ScriptGrants::default()
    );
    let first = script_grants::set(&root, None, "pangu", &hash, true, read_commit()).unwrap();
    let second = script_grants::set(&root, None, "pangu", &hash, false, read_commit()).unwrap();
    assert!(first.revision < script_grants::MAX_REVISION);
    assert!(second.revision > first.revision);
    assert!(second.revision < script_grants::MAX_REVISION);

    // 把 revision 改小（或者放回一份旧文件）之后，下一次写入的 revision 仍然比以前写出的都大，宿主的熔断照样随它复位。
    let written = script_grants::set(&root, None, "pangu", &hash, true, read_commit()).unwrap();
    fs::write(
        &document,
        "{\"format_version\":1,\"revision\":1,\"plugins\":[]}",
    )
    .unwrap();
    let after = script_grants::set(&root, None, "pangu", &hash, true, read_commit()).unwrap();
    assert!(after.revision > written.revision);

    // 合法范围内的最后一个 revision 触发回绕：写入方推进纪元，之后
    // 继续在新纪元内单调增加，宿主可据此忽略旧文件的回放。
    fs::write(
        &document,
        format!(
            "{{\"format_version\":1,\"revision\":{},\"plugins\":[]}}",
            script_grants::MAX_REVISION - 1
        ),
    )
    .unwrap();
    let wrapped = script_grants::set(&root, None, "pangu", &hash, true, read_commit()).unwrap();
    assert_eq!(wrapped.revision_epoch, 1);
    assert!(wrapped.revision < script_grants::MAX_REVISION - 1);
    let next = script_grants::set(&root, None, "pangu", &hash, false, read_commit()).unwrap();
    assert_eq!(next.revision_epoch, 1);
    assert!(next.revision > wrapped.revision);
}

#[test]
fn admission_counts_every_place_the_input_method_fills() {
    let files = tempdir().unwrap();
    let state = tempdir().unwrap();
    let root = state.path().join("plugins");
    let mut packs = Vec::new();
    for index in 0..=limits::MAX_ENABLED_SCRIPTS {
        let id = format!("small{index}");
        let (script, wasm) = reader(&id);
        let hash = import_pack(files.path(), &root, &id, &script, &wasm);
        packs.push((id, hash, script));
    }
    let (last, rest) = packs.split_last().unwrap();
    for (id, hash, _) in rest {
        script_grants::set(&root, None, id, hash, true, read_commit()).unwrap();
    }
    // 一个包被直接改了内容：它的条目哈希对不上、不会运行，但输入法取前 8 个启用条目时它占着一个位置，新启用的插件会排在第 9 位、永远不运行，所以照样拒绝。
    let (stale, _, script) = &rest[0];
    fs::write(
        root.join("script").join(stale).join(MANIFEST_FILE),
        script.replace("version = '1.0.0'", "version = '1.0.1'"),
    )
    .unwrap();
    assert!(matches!(
        script_grants::set(&root, None, &last.0, &last.1, true, read_commit()),
        Err(ScriptGrantError::Limit)
    ));
    // 一个包目录被直接删掉：写入时顺带去掉它的条目，腾出的位置给新启用的插件。
    let (gone, _, _) = &rest[1];
    fs::remove_dir_all(root.join("script").join(gone)).unwrap();
    let grants = script_grants::set(&root, None, &last.0, &last.1, true, read_commit()).unwrap();
    assert!(grants.get(gone).is_none());
    assert!(grants.get(stale).is_some());
    assert!(grants.enabled().any(|grant| grant.id == last.0));
    assert_eq!(grants.enabled().count(), limits::MAX_ENABLED_SCRIPTS);
}

#[test]
fn the_health_file_lists_only_the_four_disabled_categories() {
    let user_data = tempdir().unwrap();
    assert!(script_grants::health(Some(user_data.path())).is_empty());
    assert!(script_grants::health(Some(Path::new("relative"))).is_empty());
    assert!(script_grants::health(None).is_empty());
    let file = user_data.path().join(script_grants::HEALTH_FILE);
    std::fs::write(
        &file,
        r#"{"format_version":1,"plugins":[{"id":"a","hash":"h1","disabled":"failed"},{"id":"b","hash":"h2","disabled":"unreachable"},{"id":"c"},{"id":"d","hash":"h4","disabled":"slow"}]}"#,
    )
    .unwrap();
    assert_eq!(
        script_grants::health(Some(user_data.path())),
        [
            script_grants::ScriptHealthView {
                id: "a".into(),
                hash: "h1".into(),
                disabled: "failed".into(),
            },
            script_grants::ScriptHealthView {
                id: "d".into(),
                hash: "h4".into(),
                disabled: "slow".into(),
            },
        ]
    );
    // 不认识的格式或读不懂的文件当作没有停用记录。
    std::fs::write(
        &file,
        r#"{"format_version":2,"plugins":[{"id":"a","hash":"h1","disabled":"failed"}]}"#,
    )
    .unwrap();
    assert!(script_grants::health(Some(user_data.path())).is_empty());
    std::fs::write(&file, "not json").unwrap();
    assert!(script_grants::health(Some(user_data.path())).is_empty());
}

#[test]
fn the_grants_view_keeps_the_order_and_the_capability_names() {
    let capabilities = |names: &[&str]| {
        script_grants::capabilities(
            &names
                .iter()
                .map(|name| (*name).to_owned())
                .collect::<Vec<_>>(),
        )
        .unwrap()
    };
    let grant = |id: &str, enabled: bool, granted| script_grants::ScriptGrant {
        id: id.into(),
        hash: id.repeat(64 / id.len()),
        enabled,
        granted,
    };
    let rewriting = capabilities(&["rewrite_commit", "read_commit"]);
    let root = tempdir().unwrap();
    let view = script_grants::view(
        root.path(),
        None,
        ScriptGrants {
            revision_epoch: 0,
            revision: 4,
            plugins: vec![
                grant("b", true, rewriting),
                grant("a", false, capabilities(&[])),
            ],
        },
        None,
        &[],
    );
    assert_eq!(view.revision, 4);
    // 文件里的顺序就是执行顺序，原样交给页面；能力名按 `Capability::ALL` 的顺序。
    assert_eq!(
        view.plugins,
        [
            script_grants::ScriptGrantView {
                id: "b".into(),
                hash: "b".repeat(64),
                enabled: true,
                granted: vec!["read_commit", "rewrite_commit"],
            },
            script_grants::ScriptGrantView {
                id: "a".into(),
                hash: "a".repeat(64),
                enabled: false,
                granted: Vec::new(),
            },
        ]
    );
    assert!(view.health.is_empty());
    assert!(view.commands.is_empty());
}

/// 在 `/` 指令里给出候选的包：申请 `provide_commands`、声明 `command` 钩子，`commands` 是接在 `[script]` 后面的 `[[script.commands]]`。
fn commander(commands: &str) -> String {
    manifest(
        "generator",
        "'provide_commands'",
        &format!("abi = 1\nmodule = 'main.wasm'\nhooks = ['command']\n{commands}"),
    )
}

fn command(trigger: &str, title: &str) -> String {
    format!("[[script.commands]]\ntrigger = '{trigger}'\ntitle = '{title}'\n")
}

#[test]
fn a_script_pack_declares_its_slash_commands() {
    let files = tempdir().unwrap();
    let script = commander(&format!(
        "{}{}",
        command("uuid", "UUID"),
        command("guid", "GUID")
    ));
    let directory = write_pack(files.path(), "uuid", &script, &module(&[COMMAND_ROW]));
    let summary = validate(&directory).unwrap();
    let pack = script_content(&summary);
    assert_eq!(
        pack.commands,
        [
            script_pack::ScriptCommand {
                trigger: "uuid".into(),
                title: "UUID".into(),
                arguments: script_pack::CommandArguments::Letters,
            },
            script_pack::ScriptCommand {
                trigger: "guid".into(),
                title: "GUID".into(),
                arguments: script_pack::CommandArguments::Letters,
            },
        ]
    );
    assert_eq!(
        pack.permissions,
        CapabilitySet::EMPTY.with(Capability::ProvideCommands)
    );
    let json = serde_json::to_value(&summary).unwrap();
    assert_eq!(json["permissions"], serde_json::json!(["provide_commands"]));
    assert_eq!(json["hooks"], serde_json::json!(["command"]));
    assert_eq!(
        json["commands"],
        serde_json::json!([
            {"trigger": "uuid", "title": "UUID"},
            {"trigger": "guid", "title": "GUID"},
        ])
    );
    // 内容哈希的算法不变：清单字节本来就计入。
    assert_eq!(
        pack.content_hash,
        script_pack::content_hash(script.as_bytes(), &module(&[COMMAND_ROW]))
    );

    // 不声明指令的旧包：摘要里没有 `commands`。
    let (reader, wasm) = reader("pangu");
    let directory = write_pack(files.path(), "pangu", &reader, &wasm);
    let json = serde_json::to_value(validate(&directory).unwrap()).unwrap();
    assert!(json.get("commands").is_none());
}

#[test]
fn slash_commands_that_could_not_work_are_refused_with_the_reason() {
    let files = tempdir().unwrap();
    let wasm = module(&[COMMAND_ROW]);
    let five: String = ["aa", "bb", "cc", "dd", "ee"]
        .iter()
        .map(|trigger| command(trigger, "五"))
        .collect();
    let cases: Vec<(String, &str)> = vec![
        // 内置触发词：相等、插件触发词是它的前缀、它是插件触发词的前缀。
        (
            commander(&command("rq", "日")),
            "和内置指令 /rq 相同或互为前缀",
        ),
        (
            commander(&command("fan", "翻")),
            "和内置指令 /fanyi 相同或互为前缀",
        ),
        (
            commander(&command("riqix", "日")),
            "和内置指令 /riqi 相同或互为前缀",
        ),
        (
            commander(&command("dates", "日")),
            "和内置指令 /date 相同或互为前缀",
        ),
        // 同一清单里重复、互为前缀。
        (
            commander(&format!(
                "{}{}",
                command("uuid", "甲"),
                command("uuid", "乙")
            )),
            "指令触发词 uuid 重复了",
        ),
        (
            commander(&format!("{}{}", command("uu", "甲"), command("uuid", "乙"))),
            "指令触发词 uuid 和 uu 互为前缀",
        ),
        // 单字母、17 个字母、大写、不是字母。
        (commander(&command("u", "U")), "必须是 2 到 16 个小写字母"),
        (
            commander(&command(&"u".repeat(17), "U")),
            "必须是 2 到 16 个小写字母",
        ),
        (
            commander(&command("UUID", "U")),
            "必须是 2 到 16 个小写字母",
        ),
        (commander(&command("uu1", "U")), "必须是 2 到 16 个小写字母"),
        // 标题：9 个字、空、内置标题、首尾空白、不可见字符。
        (
            commander(&command("uuid", "一二三四五六七八九")),
            "标题必须是 1 到 8 个字符",
        ),
        (commander(&command("uuid", "")), "标题必须是 1 到 8 个字符"),
        (
            commander(&command("uuid", "翻译")),
            "不能和内置指令的标题「翻译」相同",
        ),
        (commander(&command("uuid", " U")), "标题首尾不能是空白"),
        (
            commander("[[script.commands]]\ntrigger = 'uuid'\ntitle = \"U\\u200BU\"\n"),
            "标题含有不允许的字符",
        ),
        // 结构：多出来的键、缺标题、空表、超过 4 条、不是表的数组。
        (
            commander("[[script.commands]]\ntrigger = 'uuid'\ntitle = 'U'\ntemplate = 'x'\n"),
            "script.commands 里有未知的键 template",
        ),
        (
            commander("[[script.commands]]\ntrigger = 'uuid'\n"),
            "需要字符串 title",
        ),
        (commander("commands = []\n"), "要有 1 到 4 条指令"),
        (commander(&five), "要有 1 到 4 条指令"),
        (commander("commands = 'uuid'\n"), "必须是表的数组"),
        // 指令、能力和钩子三者缺一不可。
        (
            commander(&command("uuid", "U")).replace("'provide_commands'", ""),
            "声明了 script.commands 就必须申请 provide_commands",
        ),
        (
            commander(&command("uuid", "U")).replace("['command']", "['commit']"),
            "声明了 script.commands 就必须声明 command 钩子",
        ),
        (
            commander(""),
            "申请了 provide_commands 就必须在 script.commands 里声明指令",
        ),
        (
            commander("").replace("'provide_commands'", ""),
            "声明了 command 钩子就必须在 script.commands 里声明指令",
        ),
    ];
    for (script, expected) in &cases {
        let directory = write_pack(files.path(), "uuid", script, &wasm);
        let reason = refusal(&directory);
        assert!(reason.contains(expected), "{expected}: {reason}");
    }
    // 四条、各不相关、标题用到 8 个字，可以。
    let four: String = [
        ("uuid", "八个字的标题也行"),
        ("guid", "G"),
        ("lorem", "L"),
        ("ipsum", "I"),
    ]
    .iter()
    .map(|(trigger, title)| command(trigger, title))
    .collect();
    let directory = write_pack(files.path(), "uuid", &commander(&four), &wasm);
    assert_eq!(
        script_content(&validate(&directory).unwrap())
            .commands
            .len(),
        4
    );
}

/// 没有 `commands` 的旧包：清单键和能力都加了一项，内容哈希一个字节都不变，已有的授权继续有效。固定值是这份夹具按现在的哈希公式（`commands` 没有让公式多出任何一段）算出的，以后谁改了公式或夹具，这里就会变红。
#[test]
fn the_content_hash_of_a_pack_without_commands_is_unchanged() {
    let (script, wasm) = reader("pangu");
    assert_eq!(
        script_pack::content_hash(script.as_bytes(), &wasm),
        "b49377d0055743c345a30b9fed4890f404557d8def290cb7430563755c6f3315"
    );
}

/// client-services 复制的内置指令规则在清单里生效：每个内置触发词本身、以及在它后面加一个字母，都不能声明。
#[test]
fn every_builtin_trigger_is_reserved() {
    let files = tempdir().unwrap();
    let wasm = module(&[COMMAND_ROW]);
    for builtin in script_pack::BUILTIN_COMMAND_TRIGGERS {
        for trigger in [builtin.to_owned(), format!("{builtin}x")] {
            let directory = write_pack(
                files.path(),
                "uuid",
                &commander(&command(&trigger, "U")),
                &wasm,
            );
            let reason = refusal(&directory);
            assert!(reason.contains("和内置指令"), "{trigger}: {reason}");
        }
    }
    for title in script_pack::BUILTIN_COMMAND_TITLES {
        let directory = write_pack(
            files.path(),
            "uuid",
            &commander(&command("uuid", title)),
            &wasm,
        );
        assert!(
            refusal(&directory).contains("不能和内置指令的标题"),
            "{title}"
        );
    }
}

/// `id` 的指令插件清单，`commands` 是接在 `[script]` 后面的 `[[script.commands]]`。
fn commander_named(id: &str, commands: &str) -> String {
    manifest(
        id,
        "'provide_commands'",
        &format!("abi = 1\nmodule = 'main.wasm'\nhooks = ['command']\n{commands}"),
    )
}

/// 授权页和输入法算进来的是启用、授予了 `provide_commands`、清单能载入的插件，按执行顺序；状态按「用户指令表赢、插件先到先得」。
#[test]
fn granted_commands_and_their_states_follow_the_grants_and_the_user_table() {
    let files = tempdir().unwrap();
    let root = tempdir().unwrap();
    let wasm = module(&[COMMAND_ROW]);
    let provide = CapabilitySet::EMPTY.with(Capability::ProvideCommands);
    let mut hashes = Vec::new();
    for (id, commands) in [
        ("first", command("uuid", "UUID")),
        (
            "second",
            format!("{}{}", command("uuidx", "长"), command("sig", "签")),
        ),
        ("ungranted", command("abc", "甲")),
        ("disabled", command("def", "乙")),
        ("broken", command("ghi", "丙")),
    ] {
        hashes.push(import_pack(
            files.path(),
            root.path(),
            id,
            &commander_named(id, &commands),
            &wasm,
        ));
    }
    for (index, (id, enabled, granted)) in [
        ("first", true, provide),
        ("second", true, provide),
        ("ungranted", true, CapabilitySet::EMPTY),
        ("disabled", false, provide),
        ("broken", true, provide),
    ]
    .into_iter()
    .enumerate()
    {
        script_grants::set(root.path(), None, id, &hashes[index], enabled, granted).unwrap();
    }
    // 授权之后模块文件没了：清单载入不了，不算进来。
    fs::remove_file(kind_directory(root.path(), PluginKind::Script).join("broken/main.wasm"))
        .unwrap();
    let grants = script_grants::read(root.path());
    let granted = super::script_commands::granted_commands(root.path(), None, &grants);
    let ids: Vec<&str> = granted.iter().map(|(id, _)| id.as_str()).collect();
    assert_eq!(ids, ["first", "second"]);
    assert_eq!(granted[1].1.len(), 2);

    // 用户的指令表包：`sig` 归用户。
    let table = files.path().join("mine");
    fs::create_dir_all(&table).unwrap();
    fs::write(
        table.join(MANIFEST_FILE),
        "schema_version = 1\nkind = 'command_table'\nid = 'mine'\nname = '我的'\nversion = '1.0.0'\nlicense = 'MIT'\n[[commands]]\ntrigger = 'si'\ntitle = '我的'\ntemplate = '张三'\n",
    )
    .unwrap();
    import(&table, root.path()).unwrap();
    let user = super::script_commands::user_triggers(root.path(), &["mine".to_owned()]);
    assert_eq!(user, ["si"]);
    let view = script_grants::view(root.path(), None, grants, None, &user);
    assert_eq!(
        serde_json::to_value(&view.commands).unwrap(),
        serde_json::json!([
            {"id": "first", "trigger": "uuid", "title": "UUID", "status": "active"},
            {"id": "second", "trigger": "uuidx", "title": "长", "status": "shadowed_by_plugin", "conflict_id": "first", "conflict": "uuid"},
            {"id": "second", "trigger": "sig", "title": "签", "status": "shadowed_by_user_table", "conflict": "si"},
        ])
    );
    // 没启用指令表时 `sig` 生效。
    let view = script_grants::view(
        root.path(),
        None,
        script_grants::read(root.path()),
        None,
        &super::script_commands::user_triggers(root.path(), &[]),
    );
    assert_eq!(
        view.commands[2].status,
        super::script_commands::CommandStatus::Active
    );
}

/// 只算执行顺序上会运行的前 `MAX_ENABLED_SCRIPTS` 个：排在后面的插件声明的指令不进来。
#[test]
fn only_the_scripts_the_input_method_runs_count() {
    let files = tempdir().unwrap();
    let root = tempdir().unwrap();
    let wasm = module(&[COMMAND_ROW]);
    let provide = CapabilitySet::EMPTY.with(Capability::ProvideCommands);
    let ids: Vec<String> = (0..=limits::MAX_ENABLED_SCRIPTS)
        .map(|index| format!("p{}", char::from(b'a' + index as u8)))
        .collect();
    for id in &ids {
        let trigger = format!("{id}{id}");
        let hash = import_pack(
            files.path(),
            root.path(),
            id,
            &commander_named(id, &command(&trigger, "T")),
            &wasm,
        );
        // 准入按个数拒绝第 9 个；授权文件照样可以列着它（同一用户的程序能写），输入法只取前 8 个。
        if script_grants::set(root.path(), None, id, &hash, true, provide).is_err() {
            let mut grants = script_grants::read(root.path());
            assert_eq!(grants.plugins.len(), limits::MAX_ENABLED_SCRIPTS);
            grants.plugins.push(script_grants::ScriptGrant {
                id: id.clone(),
                hash,
                enabled: true,
                granted: provide,
            });
            let document = serde_json::json!({
                "format_version": 1,
                "revision": grants.revision + 1,
                "plugins": grants.plugins.iter().map(|grant| serde_json::json!({
                    "id": grant.id, "hash": grant.hash, "enabled": grant.enabled,
                    "granted": grant.granted.iter().map(Capability::as_str).collect::<Vec<_>>(),
                })).collect::<Vec<_>>(),
            });
            fs::write(
                script_grants::document_path(root.path()),
                serde_json::to_vec(&document).unwrap(),
            )
            .unwrap();
        }
    }
    let granted = super::script_commands::granted_commands(
        root.path(),
        None,
        &script_grants::read(root.path()),
    );
    assert_eq!(granted.len(), limits::MAX_ENABLED_SCRIPTS);
    assert!(granted.iter().all(|(id, _)| id != ids.last().unwrap()));
}

/// 官方脚本插件（`BUILTIN_SCRIPT_PACKS`）：从内置目录读，授权照样写在插件目录里、绑定内置那一份的哈希；影子副本不被使用，删它不动授权；宿主不知道内置目录时，授权条目不当作「包已不在」清掉。
#[test]
fn official_script_packs_are_granted_from_the_packs_directory() {
    let root = tempdir().unwrap();
    let bundle = tempdir().unwrap();
    let packs = bundle.path().join("plugin-packs");
    let builtin = Some(packs.as_path());
    let wasm = module(&[COMMAND_ROW]);
    let official = commander(&command("uuid", "UUID")).replace("id = 'generator'", "id = 'uuid'");
    let directory = write_pack(&packs.join("script"), "uuid", &official, &wasm);
    let hash = script_pack::content_hash(official.as_bytes(), &wasm);

    let loaded = script_pack::load(root.path(), builtin, "uuid").unwrap();
    assert_eq!(loaded.pack.content_hash, hash);
    assert!(script_pack::load(root.path(), None, "uuid").is_err());
    let catalog = scan(root.path(), BuiltinDirs::packs(builtin));
    assert_eq!(catalog.packages.len(), 1);
    assert!(catalog.packages[0].builtin);
    assert_eq!(script_content(&catalog.packages[0]).content_hash, hash);

    // 默认停用：没有授权条目就不算进指令。
    let provide = CapabilitySet::EMPTY.with(Capability::ProvideCommands);
    assert!(super::script_commands::granted_commands(
        root.path(),
        builtin,
        &script_grants::read(root.path())
    )
    .is_empty());
    let grants = script_grants::set(root.path(), builtin, "uuid", &hash, true, provide).unwrap();
    assert_eq!(grants.plugins[0].hash, hash);
    let commands = super::script_commands::granted_commands(root.path(), builtin, &grants);
    assert_eq!(commands.len(), 1);
    assert_eq!(commands[0].1[0].trigger, "uuid");
    let view = script_grants::view(root.path(), builtin, grants, None, &[]);
    assert_eq!(view.commands.len(), 1);
    // 不知道内置目录的读法看不到它的指令，但授权还在。
    assert!(super::script_commands::granted_commands(
        root.path(),
        None,
        &script_grants::read(root.path())
    )
    .is_empty());

    // 另一个插件授权时，宿主没给内置目录：官方条目不算「包已不在」。
    let (reader, reader_wasm) = reader("pangu");
    let reader_hash = import_pack(bundle.path(), root.path(), "pangu", &reader, &reader_wasm);
    let grants = script_grants::set(
        root.path(),
        None,
        "pangu",
        &reader_hash,
        true,
        read_commit(),
    )
    .unwrap();
    assert_eq!(
        grants
            .plugins
            .iter()
            .map(|grant| grant.id.as_str())
            .collect::<Vec<_>>(),
        ["uuid", "pangu"]
    );

    // 官方包随安装包分发之前导入过的同 id 副本：载入、授权都只认内置的那一份，删它不动授权。
    let shadow = write_pack(
        &root.path().join("script"),
        "uuid",
        &official.replace("UUID", "影子"),
        &wasm,
    );
    assert_eq!(
        script_pack::load(root.path(), builtin, "uuid")
            .unwrap()
            .pack
            .content_hash,
        hash
    );
    remove(root.path(), PluginKind::Script, "uuid").unwrap();
    assert!(!shadow.exists());
    assert!(directory.join(MANIFEST_FILE).is_file());
    assert!(script_grants::read(root.path()).get("uuid").is_some());

    // 宿主给了内置目录、包却真的不在了（新版本去掉了它）：条目照常清掉。
    fs::remove_dir_all(&directory).unwrap();
    let grants = script_grants::set(
        root.path(),
        builtin,
        "pangu",
        &reader_hash,
        true,
        read_commit(),
    )
    .unwrap();
    assert_eq!(
        grants
            .plugins
            .iter()
            .map(|grant| grant.id.as_str())
            .collect::<Vec<_>>(),
        ["pangu"]
    );
}

/// 从没导入过插件的用户：状态目录下还没有插件目录，官方脚本插件照样能授权，授权时把插件目录建出来，授权文件写在里面。
#[test]
fn an_official_script_pack_is_granted_before_the_plugin_root_exists() {
    let state = tempdir().unwrap();
    let root = state.path().join("plugins");
    let bundle = tempdir().unwrap();
    let packs = bundle.path().join("plugin-packs");
    let builtin = Some(packs.as_path());
    let wasm = module(&[COMMAND_ROW]);
    let official = commander(&command("uuid", "UUID")).replace("id = 'generator'", "id = 'uuid'");
    write_pack(&packs.join("script"), "uuid", &official, &wasm);
    let hash = script_pack::content_hash(official.as_bytes(), &wasm);
    assert!(!root.exists());

    let provide = CapabilitySet::EMPTY.with(Capability::ProvideCommands);
    let grants = script_grants::set(&root, builtin, "uuid", &hash, true, provide).unwrap();
    assert_eq!(grants.plugins[0].id, "uuid");
    assert!(root.is_dir());
    assert!(script_grants::document_path(&root).is_file());
    assert_eq!(script_grants::read(&root), grants);
}

// ---- 第二批能力：设置项、随包数据、扩展参数、加候选和持久存储的清单规则 ----

const CANDIDATE_COUNT: Import = ("candidate_count", &[], &[I32]);
const CANDIDATES_INSERT: Import = ("candidates_insert", &[I32, I32, I32, I32, I32], &[I32]);
const STORAGE_LEN: Import = ("storage_len", &[], &[I32]);
const SETTING_COUNT: Import = ("setting_count", &[], &[I32]);
const DATA_READ: Import = ("data_read", &[I32, I32, I32, I32], &[I32]);

/// 只读上屏、不需要能力地读设置和数据的包，`script` 里追加 `[script]` 的其余键（`settings`、`data`）。
fn resourceful(id: &str, extra: &str) -> (String, Vec<u8>) {
    (
        manifest(id, "'read_commit'", &format!("{SCRIPT}{extra}")),
        module(&[COMMIT_SCALAR, SETTING_COUNT, DATA_READ]),
    )
}

const ALL_SETTINGS: &str = "
[[script.settings]]
key = 'hide'
title = '隐藏生僻字'
description = '打开后不显示通用规范汉字表以外的字'
type = 'bool'
default = true

[[script.settings]]
key = 'level'
title = '字表'
type = 'choice'
options = [{ value = 'level_1', title = '一级字' }, { value = 'level_2', title = '二级字' }]
default = 'level_2'

[[script.settings]]
key = 'threshold'
title = '阈值'
type = 'number'
min = -5
max = 100
default = 7

[[script.settings]]
key = 'suffix'
title = '后缀'
type = 'text'
max_length = 4
default = ''
";

#[test]
fn settings_are_parsed_with_their_types_and_defaults() {
    let files = tempdir().unwrap();
    let (script, wasm) = resourceful("rare", ALL_SETTINGS);
    let directory = write_pack(files.path(), "rare", &script, &wasm);
    let summary = validate(&directory).unwrap();
    let pack = script_content(&summary);
    let keys: Vec<&str> = pack
        .settings
        .iter()
        .map(|setting| setting.key.as_str())
        .collect();
    assert_eq!(keys, ["hide", "level", "threshold", "suffix"]);
    assert_eq!(
        pack.settings[2].kind,
        script_pack::SettingKind::Number {
            min: -5,
            max: 100,
            default: 7
        }
    );
    let json = serde_json::to_value(&summary).unwrap();
    assert_eq!(
        json["settings"][0],
        serde_json::json!({"key": "hide", "title": "隐藏生僻字", "description": "打开后不显示通用规范汉字表以外的字", "type": "bool", "default": true})
    );
    assert_eq!(
        json["settings"][1],
        serde_json::json!({"key": "level", "title": "字表", "type": "choice", "options": [{"value": "level_1", "title": "一级字"}, {"value": "level_2", "title": "二级字"}], "default": "level_2"})
    );
    assert_eq!(
        json["settings"][3],
        serde_json::json!({"key": "suffix", "title": "后缀", "type": "text", "max_length": 4, "default": ""})
    );
    // 设置项不改变内容哈希的算法：清单字节本来就计入，值不计入。
    assert_eq!(
        pack.content_hash,
        script_pack::content_hash(script.as_bytes(), &wasm)
    );

    // 交给插件的值：没存是默认值；存了合规的值用它；类型不对、超出范围、不是选项的回到默认值；清单里没有的键不交。
    let defaults = script_pack::setting_values(&pack.settings, &serde_json::Map::new());
    assert_eq!(defaults, ["1", "level_2", "7", ""]);
    let stored = serde_json::json!({
        "hide": false, "level": "level_1", "threshold": -5, "suffix": "😀ab", "removed": 1
    });
    assert_eq!(
        script_pack::setting_values(&pack.settings, stored.as_object().unwrap()),
        ["0", "level_1", "-5", "😀ab"]
    );
    let wrong = serde_json::json!({
        "hide": "yes", "level": "level_3", "threshold": 101, "suffix": "12345"
    });
    assert_eq!(
        script_pack::setting_values(&pack.settings, wrong.as_object().unwrap()),
        defaults
    );
    let more_wrong = serde_json::json!({"threshold": 7.5, "suffix": "a\u{200b}"});
    assert_eq!(
        script_pack::setting_values(&pack.settings, more_wrong.as_object().unwrap()),
        defaults
    );
    // 没有设置项的旧包：摘要里没有 `settings`。
    let (reader, wasm) = reader("pangu");
    let directory = write_pack(files.path(), "pangu", &reader, &wasm);
    let json = serde_json::to_value(validate(&directory).unwrap()).unwrap();
    assert!(
        json.get("settings").is_none()
            && json.get("data").is_none()
            && json.get("data_bytes").is_none()
    );
}

fn setting(body: &str) -> String {
    format!("[[script.settings]]\nkey = 'k'\ntitle = '标题'\n{body}\n")
}

#[test]
fn settings_that_could_not_work_are_refused_with_the_reason() {
    let files = tempdir().unwrap();
    let many: String = (0..=limits::MAX_SETTINGS)
        .map(|index| format!("[[script.settings]]\nkey = 'k{index}'\ntitle = 'T'\ntype = 'bool'\ndefault = true\n"))
        .collect();
    let cases: Vec<(String, &str)> = vec![
        (many, "script.settings 要有 1 到 16 项"),
        ("settings = []\n".into(), "script.settings 要有 1 到 16 项"),
        ("settings = 1\n".into(), "script.settings 必须是表的数组"),
        (format!("{}{}", setting("type = 'bool'\ndefault = true"), setting("type = 'bool'\ndefault = false")), "设置项 k 重复了"),
        (setting("type = 'bool'\ndefault = true").replace("key = 'k'", "key = 'K'"), "key 必须是 1 到 32 个小写字母"),
        (setting("type = 'bool'\ndefault = true").replace("key = 'k'", &format!("key = '{}'", "k".repeat(33))), "key 必须是 1 到 32 个小写字母"),
        (setting("type = 'date'\ndefault = 1"), "type 只能是 bool、choice、number 或 text"),
        (setting("default = true"), "设置项 k 需要字符串 type"),
        (setting("type = 'bool'\ndefault = true\nmin = 1"), "设置项 k 里有未知的键 min"),
        (setting("type = 'bool'"), "设置项 k 需要 default"),
        (setting("type = 'bool'\ndefault = 1"), "default 必须是 true 或 false"),
        (setting("type = 'bool'\ndefault = true").replace("title = '标题'", &format!("title = '{}'", "字".repeat(25))), "标题必须是 1 到 24 个字符"),
        (setting("type = 'bool'\ndefault = true").replace("title = '标题'", "title = ' 标题'"), "标题必须是 1 到 24 个字符"),
        (setting(&format!("type = 'bool'\ndefault = true\ndescription = '{}'", "字".repeat(121))), "description 必须是不超过 120 个字符"),
        (setting("type = 'choice'\noptions = [{ value = 'a', title = 'A' }]\ndefault = 'a'"), "options 要有 2 到 16 个选项"),
        (setting("type = 'choice'\noptions = [{ value = 'a', title = 'A' }, { value = 'a', title = 'B' }]\ndefault = 'a'"), "选项 a 重复了"),
        (setting("type = 'choice'\noptions = [{ value = 'A', title = 'A' }, { value = 'b', title = 'B' }]\ndefault = 'b'"), "选项 A 必须是 1 到 32 个小写字母"),
        (setting("type = 'choice'\noptions = [{ value = 'a', title = 'A', note = 'x' }, { value = 'b', title = 'B' }]\ndefault = 'b'"), "设置项 k 的选项 里有未知的键 note"),
        (setting("type = 'choice'\noptions = [{ value = 'a', title = 'A' }, { value = 'b', title = 'B' }]\ndefault = 'c'"), "default 必须是其中一个选项的 value"),
        (setting("type = 'number'\nmin = 0\nmax = 10\ndefault = 11"), "min <= default <= max"),
        (setting("type = 'number'\nmin = 5\nmax = 1\ndefault = 3"), "min <= default <= max"),
        (setting("type = 'number'\nmin = 0\nmax = 3000000000\ndefault = 1"), "max 必须是 i32 范围内的整数"),
        (setting("type = 'number'\nmin = 0.5\nmax = 3\ndefault = 1"), "min 必须是 i32 范围内的整数"),
        (setting("type = 'text'\nmax_length = 0\ndefault = ''"), "max_length 必须是 1 到 256 之间的整数"),
        (setting("type = 'text'\nmax_length = 257\ndefault = ''"), "max_length 必须是 1 到 256 之间的整数"),
        (setting("type = 'text'\nmax_length = 2\ndefault = 'abc'"), "default 必须是不超过 max_length 个 UTF-16 码元"),
        (setting("type = 'text'\nmax_length = 4\ndefault = \"a\\u200Bb\""), "default 必须是不超过 max_length 个 UTF-16 码元"),
    ];
    for (extra, expected) in cases {
        let (script, wasm) = resourceful("rare", &extra);
        let directory = write_pack(files.path(), "rare", &script, &wasm);
        let reason = refusal(&directory);
        assert!(reason.contains(expected), "{extra}: {reason}");
    }
}

/// 在包目录里写数据文件。
fn write_data(directory: &Path, files: &[(&str, &[u8])]) {
    for (name, bytes) in files {
        fs::write(directory.join(name), bytes).unwrap();
    }
}

#[test]
fn data_files_are_checked_counted_and_hashed_in_order() {
    let files = tempdir().unwrap();
    let state = tempdir().unwrap();
    let (script, wasm) = resourceful("words", "data = ['words.bin', 'index.bin']\n");
    let directory = write_pack(files.path(), "words", &script, &wasm);
    write_data(&directory, &[("words.bin", b"words"), ("index.bin", b"x")]);
    let summary = validate(&directory).unwrap();
    let pack = script_content(&summary);
    assert_eq!(pack.data, ["words.bin", "index.bin"]);
    assert_eq!(pack.data_bytes, 6);
    let hash = script_pack::content_hash_with_data(
        script.as_bytes(),
        &wasm,
        &[b"words".to_vec(), b"x".to_vec()],
    );
    assert_eq!(pack.content_hash, hash);
    assert_ne!(hash, script_pack::content_hash(script.as_bytes(), &wasm));
    let json = serde_json::to_value(&summary).unwrap();
    assert_eq!(json["data"], serde_json::json!(["words.bin", "index.bin"]));
    assert_eq!(json["data_bytes"], 6);
    // 换一个字节、换顺序都换哈希。
    write_data(&directory, &[("words.bin", b"wordz")]);
    assert_ne!(
        script_content(&validate(&directory).unwrap()).content_hash,
        hash
    );
    write_data(&directory, &[("words.bin", b"words")]);
    assert_eq!(
        script_content(&validate(&directory).unwrap()).content_hash,
        hash
    );
    // 输入法进程和 `msime-pack run` 拿到的字节就是哈希的那一份，按清单顺序。
    let root = state.path().join("plugins");
    import(&directory, &root).unwrap();
    let loaded = script_pack::load(&root, None, "words").unwrap();
    assert_eq!(loaded.pack.content_hash, hash);
    assert_eq!(loaded.data, [b"words".to_vec(), b"x".to_vec()]);
    let source = load_script_source(&directory, ReservedIds::Refuse).unwrap();
    assert_eq!(source.data, loaded.data);
    assert_eq!(loaded.resident_bytes(), 6);
}

#[test]
fn data_files_that_could_not_work_are_refused_with_the_reason() {
    let files = tempdir().unwrap();
    let four_mib = vec![1u8; limits::MAX_DATA_FILE_BYTES];
    /// 清单 `[script]` 追加的键、要写进包里的数据文件、期望的拒绝原因。
    type Case<'a> = (&'a str, Vec<(&'a str, Vec<u8>)>, &'a str);
    let cases: Vec<Case> = vec![
        ("data = ['a.bin']\n", vec![], "缺少数据文件 a.bin"),
        (
            "data = ['a.bin']\n",
            vec![("a.bin", Vec::new())],
            "a.bin 为空或太大",
        ),
        (
            "data = ['a.bin']\n",
            vec![("a.bin", vec![1; limits::MAX_DATA_FILE_BYTES + 1])],
            "a.bin 为空或太大",
        ),
        (
            "data = ['a.dat']\n",
            vec![("a.dat", vec![1])],
            "a.dat 的扩展名必须是 .bin",
        ),
        (
            "data = ['a.txt']\n",
            vec![("a.txt", vec![1])],
            "a.txt 的扩展名必须是 .bin",
        ),
        ("data = []\n", vec![], "script.data 要有 1 到 4 个文件"),
        (
            "data = ['a.bin', 'b.bin', 'c.bin', 'd.bin', 'e.bin']\n",
            vec![],
            "script.data 要有 1 到 4 个文件",
        ),
        ("data = 'a.bin'\n", vec![], "script.data 必须是数组"),
        ("data = [1]\n", vec![], "每一项都必须是字符串"),
        (
            "data = ['a.bin', 'a.bin']\n",
            vec![("a.bin", vec![1])],
            "script.data 里的 a.bin 重复了",
        ),
        (
            "data = ['main.wasm']\n",
            vec![],
            "script.data 里的 main.wasm 重复了",
        ),
        (
            "data = ['../a.bin']\n",
            vec![],
            "script.data 的文件名 ../a.bin 无效",
        ),
        ("data = ['plugin.toml']\n", vec![], "plugin.toml"),
        (
            "data = ['a.bin', 'b.bin', 'c.bin']\n",
            vec![
                ("a.bin", four_mib.clone()),
                ("b.bin", four_mib.clone()),
                ("c.bin", vec![1]),
            ],
            "script.data 的文件加起来太大",
        ),
        // 没在清单里点名的 .bin 文件不是说明文件。
        (
            "",
            vec![("stray.bin", vec![1])],
            "stray.bin 没有在 plugin.toml 里用到",
        ),
    ];
    for (extra, data, expected) in cases {
        let (script, wasm) = resourceful("words", extra);
        let directory = write_pack(files.path(), "words", &script, &wasm);
        for (name, bytes) in &data {
            fs::write(directory.join(name), bytes).unwrap();
        }
        let reason = refusal(&directory);
        assert!(reason.contains(expected), "{extra}: {reason}");
        fs::remove_dir_all(&directory).unwrap();
    }
    // 正好 8 MiB 放得下。
    let (script, wasm) = resourceful("words", "data = ['a.bin', 'b.bin']\n");
    let directory = write_pack(files.path(), "words", &script, &wasm);
    write_data(&directory, &[("a.bin", &four_mib), ("b.bin", &four_mib)]);
    assert_eq!(
        script_content(&validate(&directory).unwrap()).data_bytes,
        limits::MAX_DATA_TOTAL_BYTES as u64
    );
}

/// 加数据文件之前的哈希逐字节不变：没有数据文件时什么都不追加。期望值是按设计里的公式另外算的，不是拿实现自己算出来再抄回来的。官方 uuid 包锁定在 `plugins/official-packs.json` 的哈希由 `scripts/build-official-plugins.sh` 对着真实构建核对。
#[test]
fn the_content_hash_only_grows_when_there_are_data_files() {
    let (manifest, wasm) = (b"plugin.toml".as_slice(), b"\0asm".as_slice());
    let pinned = "ba9c21779708ddf65236992f490b9b1c29273b9a32a4940825c153143d2bf711";
    assert_eq!(script_pack::content_hash(manifest, wasm), pinned);
    assert_eq!(
        script_pack::content_hash_with_data(manifest, wasm, &[]),
        pinned
    );
    assert_eq!(
        script_pack::content_hash_with_data(manifest, wasm, &[b"words".to_vec(), b"x".to_vec()]),
        "3a0400ad22e5ff9d90028e9f1099f86ba161535dc47d1ea5395cecbd13336ee0"
    );
    // 空的一段也带长度：和没有数据文件不同。
    assert_eq!(
        script_pack::content_hash_with_data(manifest, wasm, &[Vec::new()]),
        "fd321b94d696fad6578bf1f3cd600e89777d40239c6a44f04b7138748cd740b5"
    );
    // 旧测试里那个包的哈希照旧。
    let (script, wasm) = reader("pangu");
    assert_eq!(
        script_pack::content_hash_with_data(script.as_bytes(), &wasm, &[]),
        "b49377d0055743c345a30b9fed4890f404557d8def290cb7430563755c6f3315"
    );
}

#[test]
fn commands_may_take_extended_arguments() {
    let files = tempdir().unwrap();
    let script = commander(&format!(
        "{}arguments = 'extended'\n{}arguments = 'letters'\n",
        command("calc", "计算"),
        command("uuid", "UUID")
    ));
    let directory = write_pack(files.path(), "calc", &script, &module(&[COMMAND_ROW]));
    let summary = validate(&directory).unwrap();
    let pack = script_content(&summary);
    assert_eq!(
        pack.commands
            .iter()
            .map(|command| command.arguments)
            .collect::<Vec<_>>(),
        [
            script_pack::CommandArguments::Extended,
            script_pack::CommandArguments::Letters
        ]
    );
    assert_eq!(
        serde_json::to_value(&summary).unwrap()["commands"],
        serde_json::json!([
            {"trigger": "calc", "title": "计算", "arguments": "extended"},
            {"trigger": "uuid", "title": "UUID"},
        ])
    );
    for value in ["'numbers'", "1", "true"] {
        let script = commander(&format!("{}arguments = {value}\n", command("calc", "计算")));
        let directory = write_pack(files.path(), "calc", &script, &module(&[COMMAND_ROW]));
        let reason = refusal(&directory);
        assert!(reason.contains("arguments 只能是"), "{value}: {reason}");
    }
}

#[test]
fn insert_candidates_and_persist_data_follow_the_permission_rules() {
    let files = tempdir().unwrap();
    let cases: &[(&str, &[Import], Option<&str>)] = &[
        (
            "'insert_candidates'",
            &[CANDIDATES_INSERT],
            Some("申请 insert_candidates 必须同时申请 read_candidates"),
        ),
        (
            "'read_candidates', 'insert_candidates'",
            &[CANDIDATE_COUNT, CANDIDATES_INSERT],
            None,
        ),
        (
            "'read_commit', 'rewrite_commit', 'persist_data'",
            &[COMMIT_TEXT, REWRITE_COMMIT, STORAGE_LEN],
            Some("persist_data 不能和 rewrite_commit 同时申请"),
        ),
        (
            "'read_commit', 'persist_data'",
            &[COMMIT_TEXT, STORAGE_LEN],
            None,
        ),
        // 申请了却没导入属于它的函数。
        (
            "'read_commit', 'persist_data'",
            &[COMMIT_TEXT],
            Some("persist_data"),
        ),
    ];
    for (permissions, imports, expected) in cases {
        let directory = write_pack(
            files.path(),
            "memo",
            &manifest(
                "memo",
                permissions,
                "abi = 1\nmodule = 'main.wasm'\nhooks = ['commit', 'candidates']\n",
            ),
            &module(imports),
        );
        match expected {
            None => {
                let summary = validate(&directory).unwrap();
                assert!(script_content(&summary).permissions.iter().count() >= 2);
            }
            Some(expected) => {
                let reason = refusal(&directory);
                assert!(reason.contains(expected), "{permissions}: {reason}");
            }
        }
    }
    // 授权页传来的新能力名认得；同时勾选 `persist_data` 和 `rewrite_commit` 写不进授权。
    assert_eq!(
        script_grants::capabilities(&["insert_candidates".into(), "persist_data".into()]).unwrap(),
        CapabilitySet::EMPTY
            .with(Capability::InsertCandidates)
            .with(Capability::PersistData)
    );
}

#[test]
fn a_grant_cannot_combine_persist_data_with_rewrite_commit() {
    let files = tempdir().unwrap();
    let state = tempdir().unwrap();
    let root = state.path().join("plugins");
    let script = manifest(
        "memo",
        "'read_commit', 'persist_data'",
        "abi = 1\nmodule = 'main.wasm'\nhooks = ['commit']\n",
    );
    let hash = import_pack(
        files.path(),
        &root,
        "memo",
        &script,
        &module(&[COMMIT_TEXT, STORAGE_LEN]),
    );
    let persist = CapabilitySet::EMPTY
        .with(Capability::ReadCommit)
        .with(Capability::PersistData);
    let grants = script_grants::set(&root, None, "memo", &hash, true, persist).unwrap();
    assert_eq!(grants.plugins[0].granted, persist);
    // 授权文件按名字存：新能力名能读回来。
    assert_eq!(script_grants::read(&root).plugins[0].granted, persist);
    assert!(matches!(
        script_grants::set(
            &root,
            None,
            "memo",
            &hash,
            true,
            persist.with(Capability::RewriteCommit)
        ),
        Err(ScriptGrantError::Invalid(_))
    ));
}

/// 数据文件按 1 倍记进进程内存总账：64 页的小模块不带数据时 8 个都放得下，每个带 8 MiB 数据时第 5 个就放不下。
#[test]
fn admission_counts_data_files_once() {
    let files = tempdir().unwrap();
    let state = tempdir().unwrap();
    let root = state.path().join("plugins");
    let four_mib = vec![3u8; limits::MAX_DATA_FILE_BYTES];
    let pages = format!("memory_pages = {}\n", limits::MAX_MEMORY_PAGES);
    let (_, wasm) = resourceful("x", "");
    let per_plugin = limits::script_memory_bytes(wasm.len(), limits::MAX_MEMORY_PAGES)
        + limits::MAX_DATA_TOTAL_BYTES;
    let fitting = limits::PROCESS_MEMORY_BYTES / per_plugin;
    assert!(fitting < limits::MAX_ENABLED_SCRIPTS);
    assert!(
        limits::PROCESS_MEMORY_BYTES
            / limits::script_memory_bytes(wasm.len(), limits::MAX_MEMORY_PAGES)
            >= limits::MAX_ENABLED_SCRIPTS
    );
    let mut hashes = Vec::new();
    for index in 0..=fitting {
        let id = format!("data{index}");
        let (script, wasm) = resourceful(&id, &format!("{pages}data = ['a.bin', 'b.bin']\n"));
        let directory = write_pack(files.path(), &id, &script, &wasm);
        write_data(&directory, &[("a.bin", &four_mib), ("b.bin", &four_mib)]);
        let summary = import(&directory, &root).unwrap();
        hashes.push((id, script_content(&summary).content_hash.clone()));
        fs::remove_dir_all(&directory).unwrap();
    }
    let (last, rest) = hashes.split_last().unwrap();
    for (id, hash) in rest {
        script_grants::set(&root, None, id, hash, true, read_commit()).unwrap();
    }
    assert!(matches!(
        script_grants::set(&root, None, &last.0, &last.1, true, read_commit()),
        Err(ScriptGrantError::Memory)
    ));
    // 存储缓冲按一整块 64 KiB 记。
    assert_eq!(
        limits::resident_bytes(10, true),
        10 + limits::MAX_STORAGE_BYTES
    );
    assert_eq!(limits::resident_bytes(10, false), 10);
}

// ---- 设置值文件和持久存储文件 ----

use super::{script_settings, script_storage};

/// 申请 `read_commit` 和 `persist_data`、带一项数字设置的包，导入到 `root`，返回内容哈希。
fn import_memo(files: &Path, root: &Path, id: &str) -> String {
    let script = manifest(
        id,
        "'read_commit', 'persist_data'",
        &format!("{SCRIPT}[[script.settings]]\nkey = 'level'\ntitle = '等级'\ntype = 'number'\nmin = 0\nmax = 9\ndefault = 3\n"),
    );
    import_pack(
        files,
        root,
        id,
        &script,
        &module(&[COMMIT_TEXT, STORAGE_LEN, SETTING_COUNT]),
    )
}

fn persist() -> CapabilitySet {
    read_commit().with(Capability::PersistData)
}

fn set_values(
    root: &Path,
    id: &str,
    values: serde_json::Value,
) -> Result<script_settings::ScriptPluginStateView, ScriptGrantError> {
    script_settings::set(root, None, id, values.as_object().unwrap().clone())
}

#[test]
fn settings_are_written_per_plugin_checked_against_the_manifest_and_leave_grants_alone() {
    let files = tempdir().unwrap();
    let state = tempdir().unwrap();
    let root = state.path().join("plugins");
    let hash = import_memo(files.path(), &root, "memo");
    let grants = script_grants::set(&root, None, "memo", &hash, true, persist()).unwrap();

    let view = script_settings::state(&root, None, "memo").unwrap();
    assert_eq!(
        serde_json::to_value(&view).unwrap(),
        serde_json::json!({"id": "memo", "values": {"level": 3}, "storage_bytes": 0})
    );
    let view = set_values(&root, "memo", serde_json::json!({"level": 7})).unwrap();
    assert_eq!(view.values["level"], 7);
    let read = script_settings::read(&root);
    assert_eq!(read.values("memo").unwrap()["level"], 7);
    assert_eq!(read.storage_epoch("memo"), 0);
    let first = read.revision;
    // 改设置不动授权文件。
    assert_eq!(script_grants::read(&root), grants);
    // 整份替换：空表回到默认值，revision 往前走。
    set_values(&root, "memo", serde_json::json!({})).unwrap();
    let read = script_settings::read(&root);
    assert!(read.values("memo").unwrap().is_empty());
    assert!(read.revision > first);

    for (values, expected) in [
        (serde_json::json!({"width": 1}), "清单里没有设置项 width"),
        (serde_json::json!({"level": 10}), "设置项 level 的值不合规"),
        (serde_json::json!({"level": 2.5}), "设置项 level 的值不合规"),
    ] {
        match set_values(&root, "memo", values) {
            Err(ScriptGrantError::SettingInvalid(reason)) => assert_eq!(reason, expected),
            other => panic!("not refused: {other:?}"),
        }
    }
    assert!(matches!(
        set_values(&root, "absent", serde_json::json!({})),
        Err(ScriptGrantError::Missing(_))
    ));
    // 更新的版本写的文件：读出来是空的，写入拒绝覆盖。
    fs::write(
        script_settings::document_path(&root),
        r#"{"format_version":2,"plugins":{"memo":{"values":{"level":1}}}}"#,
    )
    .unwrap();
    assert_eq!(
        script_settings::read(&root),
        script_settings::ScriptSettings::default()
    );
    assert!(matches!(
        set_values(&root, "memo", serde_json::json!({"level": 1})),
        Err(ScriptGrantError::SettingsFormat)
    ));
    // 不合规的条目只跳过它自己。
    fs::write(
        script_settings::document_path(&root),
        r#"{"format_version":1,"revision":4,"plugins":{"../x":{"values":{}},"memo":{"values":{"level":5},"storage_epoch":2},"bad":{"values":3}}}"#,
    )
    .unwrap();
    let read = script_settings::read(&root);
    assert_eq!(read.plugins.len(), 1);
    assert_eq!(read.storage_epoch("memo"), 2);
}

#[test]
fn storage_is_written_only_while_granted_and_at_the_epoch_it_was_read() {
    let files = tempdir().unwrap();
    let state = tempdir().unwrap();
    let root = state.path().join("plugins");
    let hash = import_memo(files.path(), &root, "memo");
    let path = script_storage::path(&root, "memo");
    // 没有授权：写不进去。
    assert_eq!(
        script_storage::write(&root, "memo", 0, b"abc").unwrap(),
        script_storage::Written::Refused
    );
    script_grants::set(&root, None, "memo", &hash, true, persist()).unwrap();
    assert_eq!(
        script_storage::write(&root, "memo", 0, b"abc").unwrap(),
        script_storage::Written::Saved
    );
    assert_eq!(script_storage::read(&root, "memo"), b"abc");
    assert_eq!(script_storage::used_bytes(&root, "memo"), 3);
    #[cfg(unix)]
    {
        use std::os::unix::fs::PermissionsExt;
        assert_eq!(
            fs::metadata(&path).unwrap().permissions().mode() & 0o777,
            0o600
        );
    }
    // 超过上限、代次不对：不写。
    let too_big = vec![1; limits::MAX_STORAGE_BYTES + 1];
    assert_eq!(
        script_storage::write(&root, "memo", 0, &too_big).unwrap(),
        script_storage::Written::Refused
    );
    assert_eq!(
        script_storage::write(&root, "memo", 1, b"stale").unwrap(),
        script_storage::Written::Refused
    );
    assert_eq!(script_storage::read(&root, "memo"), b"abc");
    // 写空内容删掉文件。
    assert_eq!(
        script_storage::write(&root, "memo", 0, b"").unwrap(),
        script_storage::Written::Saved
    );
    assert!(!path.exists());
    // 盘上的文件超过上限：读出来是空的，已用按 0 算。
    fs::write(&path, vec![1; limits::MAX_STORAGE_BYTES + 1]).unwrap();
    assert!(script_storage::read(&root, "memo").is_empty());
    assert_eq!(script_storage::used_bytes(&root, "memo"), 0);
    fs::remove_file(&path).unwrap();

    // 清除数据：删文件、代次加 1，旧代次的写入被拒，设置值留着。
    script_storage::write(&root, "memo", 0, b"abc").unwrap();
    set_values(&root, "memo", serde_json::json!({"level": 4})).unwrap();
    assert_eq!(script_storage::clear(&root, "memo").unwrap(), 1);
    assert!(!path.exists());
    assert_eq!(
        script_storage::write(&root, "memo", 0, b"old").unwrap(),
        script_storage::Written::Refused
    );
    assert_eq!(
        script_storage::write(&root, "memo", 1, b"new").unwrap(),
        script_storage::Written::Saved
    );
    let settings = script_settings::read(&root);
    assert_eq!(settings.storage_epoch("memo"), 1);
    assert_eq!(settings.values("memo").unwrap()["level"], 4);
}

#[test]
fn revoking_persist_data_or_removing_the_plugin_deletes_its_storage() {
    let files = tempdir().unwrap();
    let state = tempdir().unwrap();
    let root = state.path().join("plugins");
    let hash = import_memo(files.path(), &root, "memo");
    let path = script_storage::path(&root, "memo");
    script_grants::set(&root, None, "memo", &hash, true, persist()).unwrap();
    script_storage::write(&root, "memo", 0, b"abc").unwrap();
    // 调整别的能力、停用而不撤销：数据留着。
    script_grants::set(&root, None, "memo", &hash, false, persist()).unwrap();
    assert!(path.exists());
    // 撤销 persist_data：文件删掉、代次加 1，旧缓冲写不回去；之后重新授予也写不回旧代次。
    script_grants::set(&root, None, "memo", &hash, true, read_commit()).unwrap();
    assert!(!path.exists());
    assert_eq!(script_settings::read(&root).storage_epoch("memo"), 1);
    script_grants::set(&root, None, "memo", &hash, true, persist()).unwrap();
    assert_eq!(
        script_storage::write(&root, "memo", 0, b"old").unwrap(),
        script_storage::Written::Refused
    );
    // `persist_data` 和 `rewrite_commit` 不能同时授予。
    assert!(matches!(
        script_grants::set(
            &root,
            None,
            "memo",
            &hash,
            true,
            persist().with(Capability::RewriteCommit)
        ),
        Err(ScriptGrantError::Invalid(_))
    ));

    // 卸载：存储和设置值都清掉，代次留着并加 1，同 id 重新导入后旧进程手上的缓冲写不回去。
    script_storage::write(&root, "memo", 1, b"abc").unwrap();
    set_values(&root, "memo", serde_json::json!({"level": 6})).unwrap();
    remove(&root, PluginKind::Script, "memo").unwrap();
    assert!(!path.exists());
    let settings = script_settings::read(&root);
    assert!(settings.values("memo").unwrap().is_empty());
    assert_eq!(settings.storage_epoch("memo"), 2);
    let hash = import_memo(files.path(), &root, "memo");
    script_grants::set(&root, None, "memo", &hash, true, persist()).unwrap();
    assert_eq!(
        script_storage::write(&root, "memo", 1, b"stale").unwrap(),
        script_storage::Written::Refused
    );
    assert_eq!(
        script_storage::write(&root, "memo", 2, b"fresh").unwrap(),
        script_storage::Written::Saved
    );
}
