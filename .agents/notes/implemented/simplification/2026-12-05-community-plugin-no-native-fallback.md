# Agent Note: 删除社区插件的通用 Rust 回退

Status: implemented

## Problem

社区插件的 Go 流程已经负责普通插件归档读取、发布前校验、下载校验和整包安装，但脚本校验器缺失时仍会把整个社区操作交给 Rust。安装流程还会把下载后的归档写入临时目录，再调用 Rust `plugins` 重新校验，已迁移的社区插件因此保留了隐式原生依赖和第二套归档读取路径。

## Decision

社区插件打包、发布和安装遇到 `plugins.ErrNeedsNative` 时直接返回 `engine_unavailable`，不调用 Rust、不重放下载、不创建原生校验临时目录。普通插件继续由 Go 完成，脚本插件必须注入同一进程的 `ScriptModuleValidator`，模块执行和校验规则仍归 Engine。移除社区插件专用的 Rust 临时归档桥及仅验证该桥的测试，保留 Go 社区插件和脚本校验测试。

这片收窄了[社区插件 Go 迁移](../architecture/2026-11-22-community-plugin-go.md)中“特殊归档仍保留原生字节校验”的过渡边界，也继续遵守[脚本模块校验 ABI](../architecture/2026-11-22-script-validation-engine-abi.md)的 Engine 所有权。

## Alternatives considered

- **继续用 Rust 校验缺少 Go 能力的归档。** 能暂时覆盖脚本校验器缺失和旧归档路径，但会让 Go 已接管的社区事务重新依赖完整 Rust dispatcher，并需要临时目录和二次归档读取。
- **在 Go 中复制脚本模块校验。** 会绕过同一进程 Engine 的 ABI 和脚本运行时规则，无法保证导入、授权与执行使用同一份校验。
- **下载后再次请求社区服务。** 会重复计数和网络请求，违反下载后的字节只能校验一次的事务约束。

## Consequences

普通社区插件流程的 owner 完全是 Go，脚本校验器缺失时错误稳定为 `engine_unavailable`，旧插件目录和账号目录不会因回退而产生副作用。脚本模块校验和执行仍依赖 Engine，原生社区 Rust 接口仍可由显式整方法路由使用。测试覆盖脚本打包、发布和下载归档在缺少校验器时不调用 Rust，以及普通插件导入仍由 Go 完成。
