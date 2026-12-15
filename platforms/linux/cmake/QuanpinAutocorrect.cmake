if(MSIME_EDITION STREQUAL "full" OR MSIME_EDITION STREQUAL "pinyin")
  pkg_check_modules(QUANPIN_AUTOCORRECT_GTK QUIET IMPORTED_TARGET gtk+-3.0>=3.22)
  if(QUANPIN_AUTOCORRECT_GTK_FOUND)
    add_compile_definitions(MSIME_HAS_QUANPIN_AUTOCORRECT_SETTINGS)
    add_executable(msime-linux-quanpin-autocorrect src/settings/QuanpinAutocorrectWindow.cpp)
    target_include_directories(msime-linux-quanpin-autocorrect PRIVATE ../../crates/host-api/include)
    target_compile_options(msime-linux-quanpin-autocorrect PRIVATE -Wall -Wextra -Werror)
    target_link_libraries(msime-linux-quanpin-autocorrect PRIVATE PkgConfig::QUANPIN_AUTOCORRECT_GTK
      nlohmann_json::nlohmann_json "${MSIME_HOST_LIBRARY}")
    set_target_properties(msime-linux-quanpin-autocorrect PROPERTIES
      OUTPUT_NAME "${MSIME_EDITION_PACKAGE}-quanpin-autocorrect"
      INSTALL_RPATH "$ORIGIN/${MSIME_HOST_LIBRARY_RELATIVE_DIR}")
    install(TARGETS msime-linux-quanpin-autocorrect RUNTIME DESTINATION "${CMAKE_INSTALL_BINDIR}")
    if(BUILD_TESTING)
      add_test(NAME ibus-quanpin-autocorrect-launcher COMMAND ibus-mode-hint-lifecycle quanpin-settings)
      set_tests_properties(ibus-quanpin-autocorrect-launcher PROPERTIES TIMEOUT 20)
    endif()
    if(MSIME_EDITION_SYSTEM_PATHS)
      file(CREATE_LINK "${CMAKE_INSTALL_FULL_BINDIR}/${MSIME_EDITION_PACKAGE}-quanpin-autocorrect"
        "${CMAKE_CURRENT_BINARY_DIR}/edition/usr-bin/${MSIME_EDITION_PACKAGE}-quanpin-autocorrect" SYMBOLIC)
      install(FILES "${CMAKE_CURRENT_BINARY_DIR}/edition/usr-bin/${MSIME_EDITION_PACKAGE}-quanpin-autocorrect" DESTINATION "/usr/bin")
    endif()
  endif()
endif()
