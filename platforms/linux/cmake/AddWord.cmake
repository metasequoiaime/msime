# 选中文字造词（#11949）的原生添加词条窗口：输入法宿主按快捷键启动它，写入走宿主 API 的个人词库 edit 动作。
pkg_check_modules(ADD_WORD_GTK QUIET IMPORTED_TARGET gtk4>=4.8)
if(ADD_WORD_GTK_FOUND)
  find_package(Threads REQUIRED)
  add_executable(msime-linux-add-word src/settings/AddWordWindow.cpp)
  target_include_directories(msime-linux-add-word PRIVATE ../../crates/host-api/include src/core)
  target_compile_options(msime-linux-add-word PRIVATE -Wall -Wextra -Werror)
  target_link_libraries(msime-linux-add-word PRIVATE PkgConfig::ADD_WORD_GTK
    nlohmann_json::nlohmann_json Threads::Threads "${MSIME_HOST_LIBRARY}")
  set_target_properties(msime-linux-add-word PROPERTIES
    OUTPUT_NAME "${MSIME_EDITION_PACKAGE}-add-word"
    INSTALL_RPATH "$ORIGIN/${MSIME_HOST_LIBRARY_RELATIVE_DIR}")
  install(TARGETS msime-linux-add-word RUNTIME DESTINATION "${CMAKE_INSTALL_BINDIR}")
  if(MSIME_EDITION_SYSTEM_PATHS)
    file(CREATE_LINK "${CMAKE_INSTALL_FULL_BINDIR}/${MSIME_EDITION_PACKAGE}-add-word"
      "${CMAKE_CURRENT_BINARY_DIR}/edition/usr-bin/${MSIME_EDITION_PACKAGE}-add-word" SYMBOLIC)
    install(FILES "${CMAKE_CURRENT_BINARY_DIR}/edition/usr-bin/${MSIME_EDITION_PACKAGE}-add-word" DESTINATION "/usr/bin")
  endif()
endif()
