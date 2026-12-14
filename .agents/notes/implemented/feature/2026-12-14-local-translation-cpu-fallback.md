# Agent Note: 本地翻译模型加载失败时回退到 CPU

Status: implemented

## Problem

[#12319](https://github.com/metasequoiaime/msime/issues/12319) 希望 Windows x64 完整版在可用时使用 GPU，并在设备或模型加载失败时继续运行 CPU 推理。原有运行库根据设备能力选一次层卸载参数，GPU 加载失败就报告模型不可用，也没有在加载阶段检查实际推理上下文能否在剩余显存中分配。

## Decision

已有 GPU 后端的构建先尝试按默认卸载层数加载模型，并用与正式翻译相同的参数尝试构建上下文。权重或初始上下文失败时，释放 GPU 模型，并用原路径、同一取消标志和截止时间加载一份 CPU 模型。发生回退时明确排除 GPU 设备，关闭 KV 缓存、QKV 和算子卸载。只有 CPU 的构建沿用原先的上下文参数。取消、超时和成功直接返回。

本文是 [离线翻译模型](2026-11-05-embedded-desktop-translation.md) 的加载策略补充，沿用已有固定模型文件和资源校验。

## Windows x64 安装包

完整版的 x64 宿主将 llama.cpp、GGML 和 Vulkan 后端静态链接进同一个 DLL。宿主提供 `vkGetInstanceProcAddr`，按需从系统目录加载驱动安装的 `vulkan-1.dll`，并保留模块引用供 Vulkan 分派表使用。缺少加载器、Vulkan 版本不足或没有可用设备时，GGML 保留 CPU 后端。打包前检查宿主的 PE 导入表，保证 DLL 可在没有 Vulkan Loader 的系统启动。

Vulkan 头文件和 shaderc 由既有 vcpkg 基线固定，工具用于编译，宿主和公共头文件许可证进入安装包。Vulkan 宿主单独暂存，供现代 Windows x64 完整版选择。TSF、Win7 和其他版本使用各自的普通宿主。本地翻译继续读取原资源目录内按 SHA-256 校验的 PLaMo 模型。

## Alternatives considered

- 只将卸载层数设为零，改动较少，但 Tensor 设备选择与 KV 和算子卸载还有独立入口，不能依赖零层把后续上下文配置限制到 CPU。
- 只在 GPU 权重加载失败时重试，成功时少一次上下文分配，但无法覆盖权重能驻留、实际推理上下文分配失败的情况。
- llama.cpp 的动态后端可以把 CPU 和 GPU 模块分别分发，但同一套构建的 `llama.dll` 和 `ggml-base.dll` 都静态链接 CRT。`ggml_fopen` 返回的 `FILE*` 在 `llama.dll` 调用 `_fileno` 时触发了 MSVC 无效参数 fast-fail。把模型与后端静态链接进宿主使文件对象留在同一 CRT。
- 直接链接 Vulkan SDK 的导入库无需提供 Windows 加载入口，但 Windows 加载宿主时就会解析 `vulkan-1.dll`，没有 Loader 的机器进不了 CPU 回退逻辑。

## Consequences

已有 GPU 后端的构建在首次装入新模型时多验证一次上下文，验证完即释放它。回退仍受原请求截止时间约束，CPU 失败继续报告不可用。完整版编译需要额外的 Vulkan 着色器生成步骤，运行时使用驱动提供的 Vulkan 1.2 或更新能力。RTX 3050 Laptop 的耗时和升级后的既有模型验收需要在实际硬件与签名安装包上完成。
