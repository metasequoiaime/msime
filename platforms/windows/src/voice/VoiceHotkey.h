#pragma once

#include "VoiceHotkeyPolicy.h"
#include "VoiceInputSession.h"

#include <windows.h>

#include <atomic>
#include <functional>
#include <future>
#include <mutex>
#include <thread>

namespace msime::windows {
class VoiceHotkeyController final {
public:
  using ConfigProvider = std::function<VoiceInputConfig()>;
  using ActiveProvider = std::function<bool()>;

  VoiceHotkeyController(VoiceInputSession &voice, ConfigProvider config,
                        ActiveProvider active);
  ~VoiceHotkeyController();
  VoiceHotkeyController(const VoiceHotkeyController &) = delete;
  VoiceHotkeyController &operator=(const VoiceHotkeyController &) = delete;

  // Apply hotkey enable/shortcut changes published while the Server stays
  // alive. This mirrors the native service's RefreshKeyboardHook path and is
  // called from the Server control loop, never from the low-level hook.
  void refresh();

private:
  static LRESULT CALLBACK window_proc(HWND, UINT, WPARAM, LPARAM);
  static LRESULT CALLBACK keyboard_proc(int, WPARAM, LPARAM);
  LRESULT handle_window(HWND, UINT, WPARAM, LPARAM);
  void activate(VoiceHoldShortcut);
  void replay_as_ralt_chord(const KBDLLHOOKSTRUCT &key);
  void reset_state();
  // 钩子线程的主体：装钩子、转消息循环、卸钩子。`ready` 在钩子装完（或装不上）后兑现。
  void run_hook(std::promise<void> ready);
  // 本应由右 Alt 松开结束的按住已经失效：钩子没见到那次松开。调用时持有 state_mutex_。
  void end_missed_hold();
  VoiceModifierState modifiers() const;

  VoiceInputSession &voice_;
  ConfigProvider config_provider_;
  ActiveProvider active_provider_;
  HWND window_ = nullptr;
  // 低级键盘钩子在装它的线程上回调，系统只等几百毫秒，超时就跳过它、照常投递按键。开麦克风、放提示音和静音都在窗口线程上做，钩子若也在那里，松开右 Alt 的事件会被跳过，所以它有自己的线程，那个线程不做别的事。
  std::thread hook_thread_;
  DWORD hook_thread_id_ = 0;
  HHOOK hook_ = nullptr;
  // 钩子线程逐键改下面的状态，refresh() 和析构在窗口线程上整体重置它们。持有它时不能调用 SendInput 以外会等待钩子线程的东西。
  std::mutex state_mutex_;
  std::atomic<bool> ralt_pressed_{false};
  std::atomic<bool> lctrl_pressed_{false};
  std::atomic<bool> rctrl_pressed_{false};
  std::atomic<bool> lwin_pressed_{false};
  std::atomic<bool> rwin_pressed_{false};
  // 已消费的切换按键直到松开才释放，改绑、禁用或失焦不能把重复键交回应用。
  VoiceToggleStrokes toggle_strokes_;
  std::atomic<bool> cancel_posted_{false};
  std::atomic<bool> suppress_ralt_until_up_{false};
  std::atomic<bool> suppress_win_until_up_{false};
  std::atomic<VoiceHoldShortcut> active_hold_{VoiceHoldShortcut::None};
  // Whether space has locked the active hold. A locked hold is dictation the user asked to keep, so another key does not turn it into a chord.
  std::atomic<bool> hold_locked_{false};
  // Set when a right-Alt hold was handed to the application as a chord, until right Alt comes back up; see voice_hold_may_activate.
  std::atomic<bool> ralt_chord_until_up_{false};
  // 只在钩子线程上读写。最近一次按下的键和它的时刻，用来认出漏掉的右 Alt 松开，见 voice_hold_release_missed。
  unsigned last_down_key_ = 0;
  std::uint32_t last_down_time_ = 0;
  // Window thread only. The session epoch of the recording the latest voice hold started, 0 when it started none; kChordCancelMessage cancels only that recording.
  std::uint64_t hold_session_ = 0;
  bool observed_config_ = false;
  bool observed_enabled_ = true;
  bool observed_hotkey_ralt_ = true;
  bool observed_hotkey_ctrl_f9_ = true;
  bool observed_hotkey_ctrl_win_ = false;
  bool observed_hotkey_rctrl_ralt_ = false;
  bool observed_hotkey_hold_space_lock_ = true;
  static VoiceHotkeyController *instance_;
};
} // namespace msime::windows
