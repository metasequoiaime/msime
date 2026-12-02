# Overlay of vcpkg's arm64-windows-static for the release workflow's native ARM64 Server dependencies (release-windows.yml). Like x64-windows-static and x86-windows-static, it links the libraries and the C runtime statically, so the Server side ships no dependency DLLs and needs no Visual C++ Redistributable (.agents/notes/implemented/architecture/2026-12-02-windows-static-crt.md). The vcpkg tool at the pinned baseline does not know Visual Studio 2026's v145 toolset and loads the v143 (MSVC 14.44) environment instead, which the runner image installs without ARM64 tools, so the build silently falls back to the x64 compiler. The workflow enters a Developer PowerShell for arm64 with the newest MSVC that has the ARM64 compiler and libraries; this triplet keeps that environment and arm64-windows-toolchain.cmake names its compiler.
set(VCPKG_TARGET_ARCHITECTURE arm64)
set(VCPKG_CRT_LINKAGE static)
set(VCPKG_LIBRARY_LINKAGE static)
set(VCPKG_LOAD_VCVARS_ENV OFF)
set(VCPKG_CHAINLOAD_TOOLCHAIN_FILE "${CMAKE_CURRENT_LIST_DIR}/arm64-windows-toolchain.cmake")
# vcpkg builds in a cleaned environment; pass through what the Developer PowerShell set up for the ARM64 compiler and its libraries.
set(VCPKG_ENV_PASSTHROUGH PATH INCLUDE LIB LIBPATH VCINSTALLDIR VCToolsInstallDir VCToolsVersion WindowsSdkDir WindowsSDKVersion WindowsSDKLibVersion UCRTVersion UniversalCRTSdkDir VSCMD_ARG_TGT_ARCH VSCMD_ARG_HOST_ARCH Platform MSIME_ARM64_CL MSIME_VCPKG_ROOT)
