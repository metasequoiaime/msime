# 编辑器保存文件基准

`authored-manifests-rust.json` 记录 16 个合成 `AuthoredPack` 经真实 `msime_client_plugins` 的 `authoring_save` 保存后，从安装目录逐字节读出的文件。每项包含完整 `pack` 输入和按文件名对应的 UTF-8 内容；不包含路径、随机 id、真实输入或账号数据。

生成依据为本仓 `112bb9b01a502cc8a00f3270a22d5cfbbc17bdcb` 的 Rust 编辑器及其锁文件：`toml 1.1.6+spec-1.1.0` 与 `toml_writer 1.1.2+spec-1.1.0`。这里保存的是实际 C ABI 输出，不是从 Go 编码器反向生成的期望值。

重新生成时，对每个 `pack` 创建独立临时 `state_root`，调用 `msime_client_plugins`，请求形状为 `{"state_root":"<临时目录>","action":{"operation":"authoring_save","pack":<pack>,"replace":false}}`；要求返回 `ok: true`，再读取 `<state_root>/plugins/<kind>/<id>/` 下的全部文件填入 `files`。C ABI 的返回值用 `msime_client_string_free` 释放。

基准覆盖四种编辑器、两列及三列 TSV、空白可选文本、原样保留的非空文本、单双引号及其连续序列、反斜杠、三引号和非 BMP 字符。`TestAuthoredFilesMatchRustGolden` 在普通 Go 测试中执行，不要求本机链接 Rust；`bridge` 标签下的保存测试另外以实时 Rust 库对照完整应答、失败顺序和安装字节，包括 256 KiB 边界。
