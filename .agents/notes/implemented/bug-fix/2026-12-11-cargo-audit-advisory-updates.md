# Agent Note: 更新 Cargo 审计公告涉及的 serde_json

Status: implemented

## Problem

`main` 的 Cargo audit 在 2026-12-10 因 `serde_json 1.0.154` 的三条 RustSec 公告失败：RUSTSEC-2026-0649、RUSTSEC-2026-0650 和 RUSTSEC-2026-0659。审计给出的修复版本下限分别为 1.0.157、1.0.157 和 1.0.156。

## Decision

只在 `Cargo.lock` 中把 `serde_json` 精确更新到三条公告共同要求的首个修复版本 `1.0.157`，保留其他依赖的锁定版本和现有 Cargo audit 策略。更新时 Cargo 的解析器尝试把 `cssparser-macros` 指向另一条 `syn` 版本，已恢复该无关漂移，最终锁文件只改变 `serde_json` 的版本与校验和，网页引擎发布所需的 `resources/licenses/web-engine-NOTICE.md` 同步更新了版本表和许可证使用清单。

## Alternatives considered

- 在 `.cargo/audit.toml` 中忽略这三条公告：会继续分发带已知漏洞的依赖，不能接受。
- 更新整套依赖：改变范围更大，不利于定位构建或行为回归。
- 只接受 1.0.156：仍无法消除前两条要求 1.0.157 的公告。

## Consequences

所有使用该锁文件的构建都会解析到修复版本。锁文件拓扑、Cargo manifest、运行时默认值和代码行为均保持不变。

## Verification

- `cargo audit` 通过，结果仅保留仓库现有策略允许的 8 条 unmaintained/yanked 警告。
- `cargo test -p msime-client-core --locked --lib`：733 项测试通过。
- `cargo test -p msime-client-services --locked --lib`：1634 项测试通过，1 项忽略。
- `cargo test -p msime-client-providers --locked --lib`：333 项测试通过。
- `cargo metadata --locked --format-version 1 --no-deps`、`git diff --check`、`scripts/web-engine-notice.sh --check` 和 `pnpm run verify-notes` 通过。
