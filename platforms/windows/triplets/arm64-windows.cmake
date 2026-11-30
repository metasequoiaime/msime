# Overlay of vcpkg's arm64-windows for the release workflow's native ARM64 Server dependencies (release-windows.yml). The vcpkg tool at the pinned baseline does not know Visual Studio 2026's v145 toolset and loads the v143 (MSVC 14.44) environment instead, which the runner image installs without ARM64 libraries, so the build silently falls back to the x64 compiler. The workflow enters a Developer PowerShell for arm64 with the latest toolset, the one the Arm64X TIP and the ARM64 Server are built with, and this triplet keeps that environment.
set(VCPKG_TARGET_ARCHITECTURE arm64)
set(VCPKG_CRT_LINKAGE dynamic)
set(VCPKG_LIBRARY_LINKAGE dynamic)
set(VCPKG_LOAD_VCVARS_ENV OFF)
# vcpkg builds in a cleaned environment; pass through what the Developer PowerShell set up for the arm64 compiler and its libraries.
set(VCPKG_ENV_PASSTHROUGH PATH INCLUDE LIB LIBPATH VCINSTALLDIR VCToolsInstallDir VCToolsVersion WindowsSdkDir WindowsSDKVersion WindowsSDKLibVersion UCRTVersion UniversalCRTSdkDir VSCMD_ARG_TGT_ARCH VSCMD_ARG_HOST_ARCH Platform)
