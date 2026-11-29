// swift-tools-version:5.9
// 原生设置页，macOS 与 iOS 共用。macOS 的输入法把这里的源码和 shared/backend 一起编进 MSIMEBackend.dylib（platforms/macos/scripts/build_backend_swift.sh），以 `--native-settings` 独立进程承载；这个清单让两端各自按自己的最低版本单独编一遍，`scripts/check-settings-ui-portability.py` 另外拦住只在更高版本才有的 API。
import PackageDescription

let package = Package(
  name: "MSIMESettingsUI",
  platforms: [.macOS(.v13), .iOS(.v17)],
  products: [
    .library(name: "MSIMESettingsUI", targets: ["MSIMESettingsUI"]),
  ],
  targets: [
    .target(name: "MSIMESettingsUI", path: ".", exclude: ["Package.swift"], sources: ["store", "preferences", "components", "pages", "app"]),
  ]
)
