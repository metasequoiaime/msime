# Toolchain for the one CMake build in the ARM64 Rust half of the Windows client: llama.cpp, which llama-cpp-sys-2 builds for the ordinary host's `local-translation` feature. Build-RustOutputs.ps1 hands it to cmake-rs through CMAKE_TOOLCHAIN_FILE_aarch64_pc_windows_msvc.
#
# ggml refuses to build its ARM CPU backend with MSVC proper unless GGML_NATIVE=ON (ggml/src/ggml-cpu/CMakeLists.txt): cl.exe has no -march for ARM, so ggml would probe the build machine's CPU, and a cross build from an x64 runner cannot run ARM64 probes at all. clang-cl, through Visual Studio's ClangCL toolset, takes the non-MSVC path instead: llama-cpp-sys-2 keeps GGML_NATIVE=OFF, so ggml compiles for the plain armv8-a baseline every Windows on Arm CPU has. The toolset set here wins over the `-Thost=x64` cmake-rs passes on the command line, because CMake reads CMAKE_GENERATOR_TOOLSET after loading the toolchain file.
#
# A toolchain file stops cmake-rs from defining the cross-compile system itself, so it is named here the way cmake-rs names it for aarch64-pc-windows-msvc.
set(CMAKE_SYSTEM_NAME Windows)
set(CMAKE_SYSTEM_PROCESSOR ARM64)
set(CMAKE_GENERATOR_TOOLSET ClangCL)

# The ARM64 host links the static C runtime (Build-RustOutputs.ps1). llama.cpp's CMake policies select the runtime through CMAKE_MSVC_RUNTIME_LIBRARY, whose default is the DLL runtime, and that wins over the -MT cmake-rs puts into CMAKE_CXX_FLAGS for LLAMA_STATIC_CRT=1.
set(CMAKE_MSVC_RUNTIME_LIBRARY MultiThreaded)
