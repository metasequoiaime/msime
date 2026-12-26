# Agent Note: Nix 的前端依赖改由本机 registry 提供，不再改写锁文件

Status: implemented

## Problem

`platforms/linux/nix/pnpm-lock.nix` 原先把 `pnpm-lock.yaml` 里每个包的 `resolution` 改写成 `{integrity: …, tarball: 'file:/nix/store/…'}`，`desktop.nix` 再用 `pnpm install --offline --frozen-lockfile` 从这些 tarball 安装，并设 `pnpm_config_trust_lockfile` 让 pnpm 11 的供应链策略放行。

nixos-unstable 在 2026-12-24 的提交 `cdaea047` 把 `pnpm_11` 从 11.27.0 升到 11.29.1。新版在安装前核对每个锁文件条目的键与 `resolution` 是否同一种来源：键是 registry 写法（`name@version`）而 `resolution` 指向本地文件时报

```
[ERR_PNPM_RESOLUTION_SHAPE_MISMATCH] 153 lockfile entries failed verification:
  @babel/code-frame@7.29.7 a registry-style dependency path is backed by a non-registry resolution
The lockfile contains entries that pnpm cannot verify, whatever the configured policies.
```

这项检查不受 `trustLockfile` 控制。`msime-desktop-frontend` 因此在 configurePhase 失败，`msime-desktop`、`msime-fcitx5` 跟着构建不出来；用 pnpm 11.27.0 的 nixpkgs 不受影响。上游 CI 没有 Nix 的 job，这是在 fork 的 cachix 构建里按 nixos-unstable 求值的那一份上发现的。

## Decision

锁文件不改写，把下载好的 tarball 当成一个只有 tarball 的 registry 提供给 pnpm。

- `pnpm-lock.nix` 的解析、平台过滤和逐包 `fetchurl`（哈希取锁文件的 `integrity`）不变，输出从改写后的锁文件换成一个 `linkFarm`：每个包链接在 `<包名>/-/<不带 scope 的包名>-<版本>.tgz`。锁文件里的 `resolution` 不带 tarball 地址时，pnpm 正是按这个规则从 registry 地址拼出下载路径。
- `desktop.nix` 的 configurePhase 用 `python3 -u -m http.server 0 --bind 127.0.0.1 --directory <linkFarm>` 在回环地址上提供这个目录（`python3` 本来就在 `nativeBuildInputs` 里），从它的启动行读出系统挑的端口，`pnpm install --frozen-lockfile --registry http://127.0.0.1:<端口>/`，装完停掉。Linux 的 Nix 沙箱没有外网，但有自己的回环接口。
- `pnpm_config_trust_lockfile` 保留：不信任锁文件时 pnpm 11.29.1 先向 registry 查每个包的元数据（`GET /<包名>`）来核对供应链策略，本地目录只有 tarball，会 404。tarball 的内容由 `fetchurl` 和 pnpm 各按 `integrity` 核对一遍。
- `pnpm_config_fetch_retries = "0"`：registry 在本机，缺包时立刻失败；默认的重试会让一次必然失败的构建多等几分钟。
- `msime-desktop` 加 `passthru.frontend`，`nix build .#msime-desktop.frontend` 可以单独构建前端，换 nixpkgs 验证 pnpm 版本时不必编 Rust。

## Alternatives considered

- **继续改写锁文件，把键和 `snapshots:`、`importers:` 里的引用也改成非 registry 写法** — 仍然是纯离线安装，不需要起进程。但那等于在 Nix 里按字符串重写整份锁文件的依赖图，逐行匹配做不到，pnpm 以后再加一项一致性检查还会再坏一次。
- **nixpkgs 的 `fetchPnpmDeps` 与 `pnpmConfigHook`** — 这是 nixpkgs 里的标准做法，由 nixpkgs 跟着 pnpm 的变化维护。它把整个依赖目录当成一个固定输出，锁文件每变一次都要有人更新哈希，上游没有 Nix 的 CI 提醒；store 的内容还随 pnpm 版本变，同一份源码按两份 nixpkgs 构建时哈希未必相同。当初选锁文件驱动就是为了避开这一点（见 `platforms/linux/nix/README.md` 的「前端依赖」一节），这次的问题不改变那个理由。
- **把 pnpm 钉在 11.27.0** — 改动最小。但经 overlay 和模块时用的是使用方的 nixpkgs，自带一份旧 pnpm 要另外维护它的来源和哈希，也只是把问题推迟到下一次不得不升级的时候。
- **`resolution` 里的 tarball 改写成 `http://127.0.0.1:<端口>/…`** — 键和 `resolution` 都算 registry 来源，可能通过检查。但端口在构建时才知道，锁文件得在构建时再改一遍，比不改写多一步而没有好处。

## Consequences

- **收益**：pnpm 11.27.0 和 11.29.1 都能构建；pnpm 看到的是仓库里原样的锁文件，不再依赖它对锁文件内部写法的容忍度。逐包缓存、锁文件就是 pin、不另记哈希这几点不变。
- **代价**：构建时多一个短命的 HTTP 服务进程，依赖沙箱里有回环接口。Linux 沙箱和关掉沙箱时都有；macOS 的 Nix 沙箱要 `__darwinAllowLocalNetworking`，这些包只面向 Linux，没有设。
- **约束**：`linkFarm` 的路径规则要与 pnpm 拼 tarball 地址的规则一致。锁文件里出现 `resolution` 自带 tarball 地址的包（非标准 registry）时，`pnpm-lock.nix` 仍在求值时失败并指出是哪个包。
- **仍然信任锁文件**：`trustLockfile` 关掉的是 pnpm 的发布时间、来源证明这类策略检查，它们需要完整的 registry 元数据，沙箱里给不了。完整性由 `integrity` 保证。

## Verification

`nix build .#msime-desktop.frontend` 分别按三份 nixpkgs 构建通过：flake 锁定的那份（pnpm 11.27.0）、`--override-input nixpkgs github:NixOS/nixpkgs/23bf3288d87fd6d46b0f2ef6e7050b770839f5d6`（pnpm 11.27.0）、`--override-input nixpkgs github:NixOS/nixpkgs/cdaea047fcab9e534ffff5011e32872ec500665d`（pnpm 11.29.1，改动前在这一份上失败）。去掉 `pnpm_config_trust_lockfile` 时在 11.29.1 上以 `ERR_PNPM_FETCH_404` 失败，所以它不是多余的。
