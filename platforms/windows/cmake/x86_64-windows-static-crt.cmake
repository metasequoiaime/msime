# Toolchain for the one CMake build in the x64 Rust half of the Windows client: llama.cpp, which llama-cpp-sys-2 builds for the ordinary host's `local-translation` feature. Build-RustOutputs.ps1 hands it to cmake-rs through CMAKE_TOOLCHAIN_FILE_x86_64_pc_windows_msvc.
#
# Every Windows binary links the static C runtime so the installer needs no Visual C++ Redistributable (.agents/notes/implemented/architecture/2026-12-02-windows-static-crt.md). llama.cpp's CMake policies select the runtime through CMAKE_MSVC_RUNTIME_LIBRARY, whose default is the DLL runtime, and that wins over the -MT cmake-rs puts into CMAKE_CXX_FLAGS for LLAMA_STATIC_CRT=1. The compiler and generator stay whatever cmake-rs picks for a native x64 build.
set(CMAKE_MSVC_RUNTIME_LIBRARY MultiThreaded)

if (DEFINED ENV{MSIME_TRANSLATION_VULKAN_SDK})
    # vcpkg 的 glslc 位于 tools/shaderc，需要把位置交给 FindVulkan。
    set(Vulkan_GLSLC_EXECUTABLE "$ENV{MSIME_TRANSLATION_VULKAN_SDK}/tools/shaderc/glslc.exe" CACHE FILEPATH "" FORCE)
endif()
