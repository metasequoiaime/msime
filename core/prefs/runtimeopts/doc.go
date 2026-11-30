// Package runtimeopts is the Go port of the Linux runtime-options.json writers: crates/client-services/src/skin/linux_runtime_options.rs (the document rules) and crates/client-services/src/linux_runtime_options.rs (the file reads and writes and the synced save).
//
// The IBus and Fcitx5 hosts read the preferences and the installed skin catalog only from runtime-options.json, and only its first 16 KiB, so every writer of either republishes it here: the document is at most Limit bytes, the catalog grows it to at most CatalogBudget and is trimmed to fit (WithSkinCatalog), a rescan that finds what was already published leaves the file alone (PublishSkinCatalog), and a preferences save whose document the hosts could not read is rolled back (SaveSynced). The bytes are serde_json::to_vec_pretty of the document as a serde_json::Value, written through core/base/sjson, so a Go and a Rust writer leave the same file.
//
// Reads and writes go through the opened parent directory (core/base/storage.Directory, file_lock::PrivateDirectory in Rust), so neither follows a symbolic link in the path or at the file, and a parent replaced after it was opened cannot redirect the write. The file is persisted-state inventory entry runtime-options-linux (shared/contracts/persisted-state/inventory.json).
//
// 皮肤通过与设置页共用的 Go 目录扫描器读取，并发布到 Linux 原生宿主。
package runtimeopts
