# 按 pnpm-lock.yaml 里每个包的 integrity 逐个下载，摆成 npm registry 放 tarball 的目录结构
# （<包名>/-/<不带 scope 的包名>-<版本>.tgz）。构建时把这个目录当 registry 在本机回环地址上提供出去，
# pnpm 拿原样的锁文件 --frozen-lockfile 就能装好。锁文件就是 pin，依赖变了不用另改哈希。
#
# 锁文件不改写：pnpm 11.29 起核对每个条目的键与 resolution 是否同一种来源，registry 写法的键
# （name@version）配上指向本地文件的 tarball 会被拒绝，trustLockfile 也关不掉这项检查。
#
# 只认 lockfile v9 的 packages: 段里 registry 包的写法（resolution 只有 integrity），逐行匹配，
# 不是通用的 YAML 解析；遇到别的写法（git、tarball 地址等）求值时直接失败，而不是装出缺包的结果。
# 带 os、cpu、libc 限制的包只取构建机能用的，其余不下载，pnpm 本来也会跳过它们。node 和 vite 在构建机上跑，交叉编译时要的是构建机的原生包（rolldown、lightningcss 等），不是目标机的。
{
  lib,
  stdenv,
  fetchurl,
  linkFarm,
}:
{
  lockfile,
  registry ? "https://registry.npmjs.org",
}:
let
  text = builtins.readFile lockfile;
  lines = lib.splitString "\n" text;

  unquote = value: lib.removePrefix "'" (lib.removeSuffix "'" value);

  # 逐行收集 packages: 段里每个包的 integrity 与平台限制。段的边界是顶层键（行首不缩进）。
  parsed =
    lib.foldl'
      (
        state: line:
        let
          key = builtins.match "  '?([^' ]+)'?:" line;
          resolution = builtins.match "    resolution: \\{integrity: ([^,}]+)}" line;
          constraint = builtins.match "    (os|cpu|libc): \\[(.*)]" line;
          set =
            field: value:
            state
            // {
              packages = state.packages // {
                ${state.current} = state.packages.${state.current} // {
                  ${field} = value;
                };
              };
            };
        in
        if builtins.match "[^ ].*" line != null then
          state // { inPackages = line == "packages:"; }
        else if !state.inPackages then
          state
        else if key != null then
          state
          // {
            current = builtins.head key;
            packages = state.packages // {
              ${builtins.head key} = { };
            };
          }
        else if resolution != null then
          set "integrity" (builtins.head resolution)
        else if lib.hasPrefix "    resolution:" line then
          throw "pnpm-lock.nix: ${state.current} 不是只带 integrity 的 registry 包：${line}"
        else if constraint != null then
          set (builtins.elemAt constraint 0) (
            map unquote (lib.splitString ", " (builtins.elemAt constraint 1))
          )
        else
          state
      )
      {
        inPackages = false;
        current = null;
        packages = { };
      }
      lines;

  # npm 的平台字段：全是 "!xxx" 时是排除列表，否则是允许列表。
  build = {
    os = stdenv.buildPlatform.node.platform;
    cpu = stdenv.buildPlatform.node.arch;
    libc = if stdenv.buildPlatform.isMusl then "musl" else "glibc";
  };
  allows =
    package: field:
    let
      list = package.${field} or [ ];
    in
    list == [ ]
    || (
      if lib.all (lib.hasPrefix "!") list then
        !(lib.elem "!${build.${field}}" list)
      else
        lib.elem build.${field} list
    );
  usable = package: lib.all (allows package) (builtins.attrNames build);

  # 锁文件里的 resolution 不带 tarball 地址时，pnpm 按这个规则从 registry 地址拼出下载路径。
  tarball =
    key: package:
    let
      parts = builtins.match "(@?[^@]+)@(.+)" key;
      name = builtins.elemAt parts 0;
      version = builtins.elemAt parts 1;
      path = "${name}/-/${lib.last (lib.splitString "/" name)}-${version}.tgz";
    in
    assert lib.assertMsg (package ? integrity) "pnpm-lock.nix: ${key} 没有 resolution";
    {
      name = path;
      path = fetchurl {
        url = "${registry}/${path}";
        hash = package.integrity;
      };
    };

  selected = lib.filterAttrs (_: usable) parsed.packages;
in
assert lib.assertMsg (parsed.packages != { }) "pnpm-lock.nix: ${toString lockfile} 里没有找到 packages:";
linkFarm "pnpm-registry" (lib.mapAttrsToList tarball selected)
