import Foundation

/// 原生设置页经宿主调用的 Rust 入口：`msime_client_preferences_load_json`、`msime_client_preferences_patch`、`msime_client_settings_controls`，以及录快捷键时试写组合键的 `msime_client_check_toggle_hotkey`（请求与响应见 `crates/host-api/include/msime_client.h`）。
enum NativeSettingsEntry: Sendable {
  case preferencesLoad, preferencesPatch, settingsControls, checkToggleHotkey
}

/// 入口失败。`code` 是 Rust 信封里的 `error`；宿主没交来入口时是 `rust_client_unavailable`，修订号不符时是 `conflict`。
struct NativeSettingsFailure: Error, Equatable, Sendable {
  let code: String
  static let invalidResponse = NativeSettingsFailure(code: "rust_client_invalid_response")
  static let invalidRequest = NativeSettingsFailure(code: "rust_client_invalid_request")
}

/// 同步调用一个入口，成功时是信封里 `value` 的 JSON。会读写文件、等偏好锁，存储只在自己的工作队列上调用它。
typealias NativeSettingsCall = @Sendable (NativeSettingsEntry, Data) -> Result<Data, NativeSettingsFailure>

/// 设置窗口和宿主在规则上要对齐的东西：偏好目录（状态根）、平台，以及用户已加进系统输入法列表的方案。
struct NativeSettingsHost: Sendable, Equatable {
  let stateRoot: String
  let platform: String
  let enabledInputModes: [String]
}

/// 写入失败时显示的提示，语义与 iOS 的 `SettingsSaveFailure` 相同：控件已经回到文档里存着的值。
enum NativeSettingsSaveFailure {
  static let message = "设置没有保存，输入法可能正在写入同一份设置，请再试一次。"
}

/// 一份偏好文档在设置窗口里的副本，所有读写都经 Rust。
///
/// - 写入是字段级补丁：每次只带改动的那个键，按读到的修订号写；修订号不符（别的进程先写了）时重读一次，用新修订号把同一个补丁重放一次，仍然失败就重读、让控件回到存着的值并给出提示。
/// - 改动先画在控件上（排队中的补丁叠在最近一次读到的文档上），写完再换成 Rust 返回的文档；补丁按顺序一个一个写，后一个用前一个写完的修订号。
/// - 外部改动只在窗口可见时检查：宿主在窗口成为 key window 时调 `refreshIfChanged()`，窗口在屏幕上时用 `setPolling(true)` 每秒查一次修订号。有补丁在排队时不查，免得读到写一半之前的值把控件拨回去。
@MainActor
final class PreferenceDocumentStore: ObservableObject {
  /// 控件看到的文档：最近一次读到或写入后的偏好，叠上还在排队的补丁。
  @Published private(set) var preferences: [String: Any] = [:]
  /// 各行的显示与可用规则；第一次读完之前为 nil。
  @Published private(set) var controls: SettingsControls?
  /// 读不出偏好或规则时的错误码，读成功后清掉。
  @Published private(set) var loadFailure: String?
  /// 最近一次写入失败的提示，下一次写入成功后清掉。
  @Published private(set) var saveFailure: String?

  let host: NativeSettingsHost
  private let call: NativeSettingsCall
  private let queue = DispatchQueue(label: "app.msime.native-settings.store", qos: .userInitiated)
  private var stored: [String: Any] = [:]
  private(set) var revision: UInt64?
  private var pending: [(id: UUID, patch: [String: Any])] = []
  private var lastWrite: Task<Bool, Never>?
  private var polling: Task<Void, Never>?

  init(host: NativeSettingsHost, call: @escaping NativeSettingsCall) {
    self.host = host
    self.call = call
  }

  /// 重读偏好和规则。
  func reload() async {
    switch await perform(.preferencesLoad, ["preferences_directory": host.stateRoot]) {
    case .success(let data):
      guard adopt(snapshot: data) else { loadFailure = NativeSettingsFailure.invalidResponse.code; return }
      await reloadControls()
    case .failure(let failure):
      loadFailure = failure.code
    }
  }

  /// 修订号变了才换文档、重算规则；有补丁在排队时什么也不做。
  func refreshIfChanged() async {
    guard pending.isEmpty else { return }
    let before = revision
    guard case .success(let data) = await perform(.preferencesLoad, ["preferences_directory": host.stateRoot]),
          pending.isEmpty, let latest = Self.revision(in: data), latest != before || controls == nil else { return }
    guard adopt(snapshot: data) else { return }
    await reloadControls()
  }

  /// 窗口在屏幕上时每秒查一次修订号，离开屏幕时停下。
  func setPolling(_ active: Bool) {
    if !active {
      polling?.cancel()
      polling = nil
      return
    }
    guard polling == nil else { return }
    polling = Task { [weak self] in
      while !Task.isCancelled {
        try? await Task.sleep(nanoseconds: 1_000_000_000)
        guard !Task.isCancelled, let self else { return }
        await self.refreshIfChanged()
      }
    }
  }

  /// 文档里 `path`（嵌套键用 `.` 连接）的值；没有这个键时为 nil。
  func value(_ path: String) -> Any? {
    var current: Any? = preferences
    for component in path.split(separator: ".") {
      current = (current as? [String: Any])?[String(component)]
    }
    return current
  }

  /// 把 `path` 写成 `value`，nil 删除这个键（读回出厂值）。返回的任务在写完后给出是否写进了文档。
  @discardableResult func write(_ path: String, _ value: Any?) -> Task<Bool, Never> {
    enqueue(Self.patch(path, value))
  }

  /// 保存全拼的一项纠错设置，其他项的继承值由 Rust 在锁内确定。
  @discardableResult func writeQuanpinAutocorrect(_ path: String, _ enabled: Bool) -> Task<Bool, Never> {
    enqueue(Self.patch(path, enabled), preserveQuanpinAutocorrect: true)
  }

  private func enqueue(_ patch: [String: Any], preserveQuanpinAutocorrect: Bool = false) -> Task<Bool, Never> {
    let id = UUID()
    pending.append((id, patch))
    publish()
    let previous = lastWrite
    let task = Task { [weak self] () -> Bool in
      _ = await previous?.value
      guard let self else { return false }
      let saved = await self.commit(patch, preserveQuanpinAutocorrect: preserveQuanpinAutocorrect)
      self.pending.removeAll { $0.id == id }
      self.publish()
      return saved
    }
    lastWrite = task
    return task
  }

  private func commit(_ patch: [String: Any], preserveQuanpinAutocorrect: Bool) async -> Bool {
    var result: Result<Data, NativeSettingsFailure> = .failure(.invalidRequest)
    if let revision {
      result = await perform(.preferencesPatch, request(revision: revision, patch: patch,
                                                        preserveQuanpinAutocorrect: preserveQuanpinAutocorrect))
    }
    if case .failure(let failure) = result, failure.code == "conflict" {
      // 别的进程先写了：拿新修订号把同一个补丁重放一次。
      if case .success(let data) = await perform(.preferencesLoad, ["preferences_directory": host.stateRoot]), adopt(snapshot: data),
         let revision {
        result = await perform(.preferencesPatch, request(revision: revision, patch: patch,
                                                          preserveQuanpinAutocorrect: preserveQuanpinAutocorrect))
      }
    }
    if case .success(let data) = result, adopt(snapshot: data) {
      saveFailure = nil
      await reloadControls()
      return true
    }
    await reload()
    saveFailure = NativeSettingsSaveFailure.message
    return false
  }

  /// 把 `chord` 当成 `field` 槽位的绑定试写，不写文档：语法、规范化和与其他快捷键的冲突都由 Rust 按当前文档判断。
  func checkToggleHotkey(field: String, chord: String) async -> ToggleHotkeyCheck {
    let request: [String: Any] = [
      "field": field, "chord": chord,
      "keybindings": preferences["keybindings"] as? [String: Any] ?? [:],
      // 与 client-core 的出厂值相同：缺键时 Ctrl+F9 语音键开着。
      "voice_ctrl_f9": value("voice_input.hotkey_ctrl_f9") as? Bool ?? true,
    ]
    switch await perform(.checkToggleHotkey, request) {
    case .success(let data): return ToggleHotkeyCheck.decode(data)
    case .failure(let failure): return .failed(failure.code)
    }
  }

  private func request(revision: UInt64, patch: [String: Any], preserveQuanpinAutocorrect: Bool) -> [String: Any] {
    var request: [String: Any] = [
      "preferences_directory": host.stateRoot, "expected_revision": NSNumber(value: revision), "patch": patch,
    ]
    if preserveQuanpinAutocorrect { request["preserve_quanpin_autocorrect"] = true }
    return request
  }

  private func reloadControls() async {
    let request: [String: Any] = [
      "preferences_directory": host.stateRoot, "platform": host.platform, "enabled_input_modes": host.enabledInputModes,
    ]
    switch await perform(.settingsControls, request) {
    case .success(let data):
      guard let decoded = SettingsControls.decode(data) else { loadFailure = NativeSettingsFailure.invalidResponse.code; return }
      controls = decoded
      loadFailure = nil
    case .failure(let failure):
      loadFailure = failure.code
    }
  }

  /// 换上 Rust 给的快照 `{format_version, revision, preferences}`；形状不对时什么也不换。
  private func adopt(snapshot data: Data) -> Bool {
    guard let object = (try? JSONSerialization.jsonObject(with: data)) as? [String: Any],
          let preferences = object["preferences"] as? [String: Any], let revision = Self.revision(in: data) else { return false }
    stored = preferences
    self.revision = revision
    publish()
    return true
  }

  private func publish() {
    preferences = pending.reduce(stored) { Self.merging($1.patch, into: $0) }
  }

  private func perform(_ entry: NativeSettingsEntry, _ object: [String: Any]) async -> Result<Data, NativeSettingsFailure> {
    guard JSONSerialization.isValidJSONObject(object), let body = try? JSONSerialization.data(withJSONObject: object) else {
      return .failure(.invalidRequest)
    }
    let call = self.call
    return await withCheckedContinuation { continuation in
      queue.async { continuation.resume(returning: call(entry, body)) }
    }
  }

  nonisolated static func revision(in snapshot: Data) -> UInt64? {
    guard let object = (try? JSONSerialization.jsonObject(with: snapshot)) as? [String: Any],
          let number = object["revision"] as? NSNumber, CFGetTypeID(number) == CFNumberGetTypeID(), number.int64Value >= 0 else { return nil }
    return number.uint64Value
  }

  /// 只含 `path` 一个键的补丁：`a.b` 写成 `{"a":{"b":value}}`，nil 写成 JSON 的 null。
  nonisolated static func patch(_ path: String, _ value: Any?) -> [String: Any] {
    let components = path.split(separator: ".").map(String.init)
    var patch: Any = value ?? NSNull()
    for component in components.reversed() { patch = [component: patch] }
    return patch as? [String: Any] ?? [:]
  }

  /// 本地按 JSON Merge Patch 叠一个补丁，与 Rust `PreferencesStore::apply_patch` 同一套规则：null 删除键，对象逐字段合并，其余整体替换。
  nonisolated static func merging(_ patch: [String: Any], into base: [String: Any]) -> [String: Any] {
    var merged = base
    for (key, value) in patch {
      if value is NSNull {
        merged.removeValue(forKey: key)
      } else if let nested = value as? [String: Any] {
        merged[key] = merging(nested, into: base[key] as? [String: Any] ?? [:])
      } else {
        merged[key] = value
      }
    }
    return merged
  }
}
