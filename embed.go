// Package msime holds the repository files the Go core embeds at build time. It sits at the repository root because //go:embed patterns cannot contain '..' and only reach files below the package's own directory, so only a package here can embed shared/contracts, resources and platforms. It carries no logic; embed_test.go keeps the embed set in step with the include_str! calls of the Rust crates it replaces.
package msime

import "embed"

// EditionsJSON is shared/contracts/editions.json, the edition contract crates/client-core/src/edition.rs:19 includes as EDITIONS_JSON.
//
//go:embed shared/contracts/editions.json
var EditionsJSON []byte

// ResourceLocks holds the resource lock files and the grammar model catalog under their repository-relative paths (for example resources/desktop-dictionary.lock.json): the locks crates/client-core/src/edition.rs:261-280, crates/client-core/src/resources.rs:1092 and crates/client-providers/src/resource_packs.rs:26-40,341-353 include.
//
//go:embed resources/*.lock.json resources/editions/*.lock.json resources/grammar-models.catalog.json
var ResourceLocks embed.FS

// PlatformVersions holds the desktop platforms' release version files under their repository-relative paths (platforms/<platform>/version.txt), the files crates/host-api/src/dispatch/ext/support.rs:20-28 includes as PLATFORM_VERSION.
//
//go:embed platforms/macos/version.txt platforms/windows/version.txt platforms/linux/version.txt
var PlatformVersions embed.FS

// GoogleCallbackTemplate 与 Rust 桌面监听共用原页面；这里只嵌入资源，不承载业务判断。
//
//go:embed crates/client-services/src/account/google_callback.html
var GoogleCallbackTemplate string
