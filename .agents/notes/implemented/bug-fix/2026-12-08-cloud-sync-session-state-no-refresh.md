# Agent Note: 云同步本地状态读取不刷新账号令牌

Status: implemented

## Problem

带 `session_store` 的云同步 `status`、`set_enabled` 和 `sign_out` 只需要读取当前登录身份。Go 路由却通过 `SharedAccessTokenIn` 获取访问令牌，令牌过期时会进入刷新路径。这个本地状态操作不需要网络，移动端原生会话来源也可能没有可用的网络客户端。

## Decision

云同步状态路由只对账号槽调用 `Session.WithCurrentIdentity`，读取用户 ID 后交给 `core/cloudsync`。不再创建匿名会话或请求访问令牌，目录会话路径继续使用相同的身份读取规则。

## Alternatives considered

- **继续刷新令牌后读取身份。** 会让不联网的状态操作依赖网络并重复账号刷新，保留了本次缺陷。
- **在状态文件中直接取账号 ID。** 不能确认当前会话是否已经换号，可能把旧账号的状态当作当前账号。

## Consequences

过期令牌不再阻止本地云同步状态显示和开关操作。真正需要网络的 `run` 与 `commit` 仍由原生云同步边界负责。

## Verification

- `go test ./core/svc -count=1`
- `go vet ./core/svc`
- `git diff --check`
