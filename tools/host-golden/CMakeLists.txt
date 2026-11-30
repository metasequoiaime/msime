# Builds the host-level golden recorder against an already-built libmsime_host_api (see README.md). Tooling only: nothing here ships.
cmake_minimum_required(VERSION 3.25)
project(MsimeHostGolden LANGUAGES CXX)

set(CMAKE_CXX_STANDARD 17)
set(CMAKE_CXX_STANDARD_REQUIRED ON)
set(CMAKE_CXX_EXTENSIONS OFF)
if(NOT CMAKE_BUILD_TYPE)
    set(CMAKE_BUILD_TYPE Release)
endif()

get_filename_component(MSIME_REPO_ROOT "${CMAKE_CURRENT_SOURCE_DIR}/../.." ABSOLUTE)
# The static library, linked the way platforms/macos/CMakeLists.txt links the input method: linking the release cdylib with the Studio's Xcode 27.1 linker (ld-27037.1) fails with "mis-aligned LINKEDIT string pool".
set(MSIME_HOST_LIBRARY "${MSIME_REPO_ROOT}/target/release/${CMAKE_STATIC_LIBRARY_PREFIX}msime_host_api${CMAKE_STATIC_LIBRARY_SUFFIX}" CACHE FILEPATH "libmsime_host_api static library built by cargo build --release -p msime-host-api")
if(NOT EXISTS "${MSIME_HOST_LIBRARY}")
    message(FATAL_ERROR "MSIME_HOST_LIBRARY does not exist: ${MSIME_HOST_LIBRARY}. Build msime-host-api with Cargo first.")
endif()

# The same header-only JSON library tools/engine-golden uses (Homebrew nlohmann-json), and the system SQLite to stage fixture databases.
find_package(nlohmann_json 3 CONFIG REQUIRED)
find_package(SQLite3 REQUIRED)
if(TARGET SQLite3::SQLite3)
    set(GOLDEN_SQLITE SQLite3::SQLite3)
else()
    set(GOLDEN_SQLITE SQLite::SQLite3)
endif()

add_library(MsimeHostApi STATIC IMPORTED)
set_target_properties(MsimeHostApi PROPERTIES
    IMPORTED_LOCATION "${MSIME_HOST_LIBRARY}"
    INTERFACE_INCLUDE_DIRECTORIES "${MSIME_REPO_ROOT}/crates/host-api/include")

if(APPLE)
    # The same frameworks platforms/macos/CMakeLists.txt gives the static library (MSIME_HOST_LIBRARY_FRAMEWORKS) plus AppKit.
    set_property(TARGET MsimeHostApi PROPERTY INTERFACE_LINK_LIBRARIES "-framework Foundation" "-framework Security" "-framework CoreText" "-framework CoreAudio" "-framework AudioToolbox" "-framework SystemConfiguration" "-framework Metal" "-framework MetalKit" "-framework Accelerate" "-framework AppKit")
endif()

add_executable(host_golden_recorder recorder.cpp)
target_link_libraries(host_golden_recorder PRIVATE MsimeHostApi nlohmann_json::nlohmann_json ${GOLDEN_SQLITE})
