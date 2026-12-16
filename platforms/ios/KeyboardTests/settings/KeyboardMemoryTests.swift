import UIKit
import XCTest

/// 键盘在内存上的几件事：诊断日志各行带上的内存读数，内存警告不能让候选条和引擎的候选列表对不上、又要在组字结束后补清引擎缓存（#6685），以及重新加载键盘时旧的那一套视图要释放。
@MainActor
final class KeyboardMemoryTests: XCTestCase {
  private var savedScheme: ChineseInputScheme?

  override func setUp() {
    super.setUp()
    savedScheme = InputSchemePreference.scheme
  }

  override func tearDown() {
    if let savedScheme { InputSchemePreference.scheme = savedScheme }
    super.tearDown()
  }

  private func descendants(_ view: UIView) -> [UIView] {
    [view] + view.subviews.flatMap { descendants($0) }
  }

  private func press(_ label: String, in controller: KeyboardViewController) throws {
    let key = try XCTUnwrap(
      descendants(controller.view).first { $0.accessibilityLabel == label } as? UIButton, "no key labelled \(label)")
    key.sendActions(for: .primaryActionTriggered)
  }

  private func preedit(_ controller: KeyboardViewController) throws -> String? {
    let button = try XCTUnwrap(
      descendants(controller.view).first { $0.accessibilityIdentifier == "preeditButton" } as? UIButton)
    // 拼写写进输入框，候选栏不画它；读屏值仍是完整的组字。
    return button.accessibilityValue
  }

  /// 打开共享的诊断日志跑 `body`，返回这期间写下的各行；结束后恢复原来的开关并删掉日志。
  private func withSharedLog(_ body: () throws -> Void) throws -> [String] {
    guard let log = DiagnosticLog.url(in: MetasequoiaInputSessionBridge.sharedStateDirectory) else {
      throw XCTSkip("the test host has no App Group state directory")
    }
    let stored = MetasequoiaInputSessionBridge.loadSharedPreferences()?["diagnostic_log"]
    XCTAssertTrue(MetasequoiaInputSessionBridge.updateSharedPreferences {
      var diagnostic = $0["diagnostic_log"] as? [String: Any] ?? [:]
      diagnostic["server"] = true
      $0["diagnostic_log"] = diagnostic
    })
    try? FileManager.default.removeItem(at: log)
    defer {
      _ = MetasequoiaInputSessionBridge.updateSharedPreferences { $0["diagnostic_log"] = stored }
      DiagnosticLog.shared.configure(directory: nil, enabled: false)
      try? FileManager.default.removeItem(at: log)
    }
    try body()
    return try String(contentsOf: log, encoding: .utf8).split(separator: "\n").map(String.init)
  }

  /// 日志里 `event` 最后一行的 `key=value` 字段。
  private func fields(_ event: String, in lines: [String]) throws -> [String: String] {
    let line = try XCTUnwrap(lines.last { $0.contains("] \(event) ") }, "no \(event) line in \(lines)")
    var values: [String: String] = [:]
    for pair in line.split(separator: " ") {
      let parts = pair.split(separator: "=", maxSplits: 1)
      if parts.count == 2 { values[String(parts[0])] = String(parts[1]) }
    }
    return values
  }

  /// 内存读数的两个字段都在：`mem` 是整数，`avail` 是整数或表示系统没给出余量的 `-`。
  private func assertMemoryFields(_ values: [String: String], _ event: String, file: StaticString = #filePath, line: UInt = #line) {
    XCTAssertNotNil(values["mem"].flatMap { UInt64($0) }, "\(event) has no mem", file: file, line: line)
    let avail = values["avail"]
    XCTAssertTrue(avail == "-" || avail.flatMap { UInt64($0) } != nil, "\(event) has avail=\(avail ?? "nil")", file: file, line: line)
  }

  private func composingKeyboard() -> KeyboardViewController {
    enableAllInputSchemes()
    InputSchemePreference.scheme = .quanpin
    let controller = KeyboardViewController()
    controller.loadViewIfNeeded()
    controller.view.frame = CGRect(x: 0, y: 0, width: 390, height: KeyboardViewController.defaultKeyboardHeight)
    controller.viewWillAppear(false)
    controller.view.layoutIfNeeded()
    return controller
  }

  /// 在窗口里、已经组了字（`nihao`）的键盘：内存警告的气泡只在键盘真的在屏幕上时弹，那条分支要这样走进去。
  private func presentedComposingKeyboard() -> (controller: KeyboardViewController, window: UIWindow) {
    enableAllInputSchemes()
    InputSchemePreference.scheme = .quanpin
    let controller = KeyboardViewController()
    controller.loadViewIfNeeded()
    let window = UIWindow(frame: CGRect(x: 0, y: 0, width: 390, height: KeyboardViewController.defaultKeyboardHeight))
    window.rootViewController = controller
    window.isHidden = false
    controller.viewWillAppear(false)
    window.layoutIfNeeded()
    for letter in ["N", "I", "H", "A", "O"] { try? press("字母 \(letter)", in: controller) }
    controller.view.layoutIfNeeded()
    return (controller, window)
  }

  /// 点候选条上的展开按钮，打开候选网格。
  private func expandCandidates(in controller: KeyboardViewController) throws {
    let button = try XCTUnwrap(
      descendants(controller.view).first { $0.accessibilityIdentifier == "expandCandidates" } as? UIButton,
      "no expandCandidates button on the strip")
    button.sendActions(for: .primaryActionTriggered)
    controller.view.layoutIfNeeded()
  }

  /// 候选条上可见的词块，按序号排列。
  private func shownCandidates(_ controller: KeyboardViewController) -> [String] {
    descendants(controller.view)
      .compactMap { view -> (Int, String)? in
        guard let button = view as? UIButton, !button.isHidden,
              let identifier = button.accessibilityIdentifier, identifier.hasPrefix("candidate-"),
              let index = Int(identifier.dropFirst("candidate-".count)),
              let title = button.configuration?.title, !title.isEmpty else { return nil }
        return (index, title)
      }
      .sorted { $0.0 < $1.0 }
      .map(\.1)
  }

  // MARK: - 日志字段

  func testMemoryFieldsAreWholeMebibytes() {
    let sample = DiagnosticLog.MemorySample(footprint: 41 * 1024 * 1024 + 1023, available: 7 * 1024 * 1024)
    XCTAssertEqual(sample.fields, "mem=41 avail=7")
    // 系统没给出余量（模拟器、不算「App」的进程或已超限）写成 `-`；余量不足 1 MiB 仍是数字 0。
    XCTAssertEqual(DiagnosticLog.MemorySample(footprint: 0, available: 0).fields, "mem=0 avail=-")
    XCTAssertEqual(DiagnosticLog.MemorySample(footprint: 0, available: 1023).fields, "mem=0 avail=0")
    XCTAssertEqual(DiagnosticLog.MemorySample.mebibytes(1024 * 1024 - 1), 0)
  }

  func testCurrentSampleReadsTheFootprint() {
    // 模拟器上 `os_proc_available_memory` 是 0；键盘扩展在真机上能不能读到余量还没有实测，这里只查占用。
    XCTAssertGreaterThan(DiagnosticLog.MemorySample.current().footprint, 0)
  }

  /// 最长的那一行在数字最大时也不会被 192 字节截掉，并且仍是可打印 ASCII。
  func testTheLongestMemoryLineFitsTheRecord() {
    let huge = DiagnosticLog.MemorySample(footprint: .max, available: .max)
    let line = "keyboard_loaded full_access=1 idiom=phone base=\(DiagnosticLog.MemorySample.mebibytes(.max)) session=\(DiagnosticLog.MemorySample.mebibytes(.max)) \(huge.fields)"
    XCTAssertEqual(DiagnosticLog.sanitize(line), line)
    XCTAssertTrue(line.hasPrefix("keyboard_loaded full_access=1 idiom=phone "))
  }

  // MARK: - 双击品牌键的内存读数气泡
  /// 一行三个读数：占用、余量、峰值，都带一位小数；系统没给余量时写「未知」，峰值不会比占用小。
  func testMemoryBubbleReadsOutFootprintAvailableAndPeak() {
    XCTAssertEqual(
      KeyboardMemoryBubble.text(for: DiagnosticLog.MemorySample(
        footprint: 41 * 1024 * 1024 + 200_000, available: 12 * 1024 * 1024, peak: 48 * 1024 * 1024)),
      "占用 41.2 MiB · 余量 12.0 MiB · 峰值 48.0 MiB")
    XCTAssertEqual(
      KeyboardMemoryBubble.text(for: DiagnosticLog.MemorySample(footprint: 0, available: 0)),
      "占用 0.0 MiB · 余量 未知 · 峰值 0.0 MiB")
    // 系统取不到峰值（`ledger_phys_footprint_peak` 读失败）时按当前占用算。
    XCTAssertEqual(
      KeyboardMemoryBubble.text(for: DiagnosticLog.MemorySample(
        footprint: 3 * 1024 * 1024, available: 1024, peak: 0)),
      "占用 3.0 MiB · 余量 0.0 MiB · 峰值 3.0 MiB")
    XCTAssertEqual(KeyboardMemoryBubble.mebibytes(1024 * 512), "0.5 MiB")
    XCTAssertEqual(KeyboardMemoryBubble.mebibytes(1000), "0.0 MiB")
  }

  /// 到点自己消失，点气泡外那一下也消失；两者都只回调一次 `onDismiss`。
  func testMemoryBubbleDismissesOnTimeoutAndOutsideTap() {
    let container = UIView(frame: CGRect(x: 0, y: 0, width: 390, height: 300))
    var dismissed = 0
    // 关掉动画，淡出不占时间，两条路径都只等 0.2 秒。
    UIView.setAnimationsEnabled(false)
    defer { UIView.setAnimationsEnabled(true) }

    let tapped = KeyboardMemoryBubble(sample: DiagnosticLog.MemorySample(footprint: 1, available: 1),
                                      autoDismissAfter: 60)
    tapped.onDismiss = { dismissed += 1 }
    container.addSubview(tapped)
    tapped.catcher.sendActions(for: .touchDown)
    // 摘掉视图那一步在淡出的完成回调里，等它跑完再断言，不赌它是不是同步。
    let tappedOut = expectation(description: "bubble dismisses on an outside tap")
    DispatchQueue.main.asyncAfter(deadline: .now() + 0.2) { tappedOut.fulfill() }
    wait(for: [tappedOut], timeout: 2)
    XCTAssertEqual(dismissed, 1)
    XCTAssertNil(tapped.superview)
    // 再关一次什么也不做。
    tapped.dismiss()
    XCTAssertEqual(dismissed, 1)

    let timed = KeyboardMemoryBubble(sample: DiagnosticLog.MemorySample(footprint: 1, available: 1),
                                     autoDismissAfter: 0.05)
    timed.onDismiss = { dismissed += 1 }
    container.addSubview(timed)
    let timedOut = expectation(description: "bubble dismisses itself")
    DispatchQueue.main.asyncAfter(deadline: .now() + 0.4) { timedOut.fulfill() }
    wait(for: [timedOut], timeout: 2)
    XCTAssertEqual(dismissed, 2)
    XCTAssertNil(timed.superview)
  }

  /// 内存警告那一份是只读的：整棵子树都不接触摸，点它也不关（只有计时到点会关），文字与交互式那份相同。
  func testTheWarningBubbleDoesNotTakeTouches() {
    let bubble = KeyboardMemoryBubble(
      sample: DiagnosticLog.MemorySample(footprint: 3 * 1024 * 1024, available: 1024, peak: 0),
      autoDismissAfter: 60, interactive: false)
    XCTAssertFalse(bubble.isInteractive)
    XCTAssertFalse(bubble.isUserInteractionEnabled, "只读气泡不能接住按键的触摸")
    XCTAssertEqual(bubble.text, "占用 3.0 MiB · 余量 0.0 MiB · 峰值 3.0 MiB")

    let container = UIView(frame: CGRect(x: 0, y: 0, width: 390, height: 300))
    container.addSubview(bubble)
    bubble.frame = container.bounds
    // 点在气泡身上，命中的是下面的容器：触摸穿过去了。
    XCTAssertTrue(container.hitTest(CGPoint(x: 195, y: 150), with: nil) === container)
  }

  /// 品牌键上挂着双击识别器，长按那条路（编辑工具栏）不受影响。两个识别器都显式关掉 `delaysTouchesEnded`：
  /// UIKit 默认是 true，会扣住按钮抬手等双击判定，单击菜单因此慢两百多毫秒（用户实测反馈）。
  func testBrandKeyCarriesTheDoubleTap() throws {
    let controller = KeyboardViewController()
    controller.loadViewIfNeeded()
    let logo = try XCTUnwrap(
      descendants(controller.view).first { $0.accessibilityIdentifier == "moreShortcut" })
    let gestures = logo.gestureRecognizers ?? []
    let taps = gestures.compactMap { $0 as? UITapGestureRecognizer }
    let doubleTap = try XCTUnwrap(taps.first { $0.numberOfTapsRequired == 2 && $0.name == "brandDoubleTap" })
    XCTAssertFalse(doubleTap.delaysTouchesEnded, "单击菜单不能等双击判定")
    XCTAssertFalse(doubleTap.delaysTouchesBegan)
    let hold = try XCTUnwrap(gestures.first { $0.name == "toolbarEditorHold" })
    XCTAssertFalse(hold.delaysTouchesEnded, "长按也不能扣住单击的抬手")
  }

  // MARK: - 内存警告与组字

  /// 内存警告收起网格时顺手把读数摆出来：气泡盖在键盘上但不接触摸，触摸落到下面的键上，这次组字不受影响。
  func testAMemoryWarningShowsTheReadingWithoutTakingTouches() throws {
    let (controller, window) = presentedComposingKeyboard()
    defer { window.isHidden = true }
    try expandCandidates(in: controller)
    XCTAssertNotNil(descendants(controller.view).first { $0.accessibilityIdentifier == "candidatePanel" }, "网格应当已经展开")

    controller.didReceiveMemoryWarning()
    controller.view.layoutIfNeeded()

    XCTAssertNil(descendants(controller.view).first { $0.accessibilityIdentifier == "candidatePanel" }, "警告后收起网格")
    let bubble = try XCTUnwrap(
      descendants(controller.view).first { $0.accessibilityIdentifier == "memoryBubble" } as? KeyboardMemoryBubble,
      "警告后应当弹出读数气泡")
    XCTAssertFalse(bubble.isInteractive)
    XCTAssertFalse(bubble.isUserInteractionEnabled)
    XCTAssertTrue(bubble.text.hasPrefix("占用 "), bubble.text)
    XCTAssertTrue(bubble.text.contains(" · 余量 "), bubble.text)
    // 气泡盖住整块键盘，触摸要穿过去落到下面的视图上，不能吞掉用户紧接着的那一下。
    XCTAssertFalse(controller.view.hitTest(bubble.center, with: nil)?.isDescendant(of: bubble) == true,
                   "只读气泡接住了触摸")

    // 收起网格不动这次组字，接着打字照常。
    let composing = try preedit(controller)
    try press("字母 N", in: controller)
    controller.view.layoutIfNeeded()
    XCTAssertNotEqual(try preedit(controller), composing)

    bubble.dismiss()
    controller.viewWillDisappear(false)
  }

  /// 键盘不在屏幕上时收到警告只写日志、不弹气泡：加在看不见的视图上只会拖到下次出现时还挂着。
  func testAMemoryWarningOffscreenDoesNotShowTheBubble() throws {
    let controller = composingKeyboard()
    for letter in ["N", "I", "H", "A", "O"] { try press("字母 \(letter)", in: controller) }
    controller.view.layoutIfNeeded()
    try expandCandidates(in: controller)

    controller.didReceiveMemoryWarning()
    controller.view.layoutIfNeeded()
    XCTAssertNil(descendants(controller.view).first { $0.accessibilityIdentifier == "memoryBubble" })
    XCTAssertNil(descendants(controller.view).first { $0.accessibilityIdentifier == "candidatePanel" })
    controller.viewWillDisappear(false)
  }

  /// 点候选条上的第 `number` 个词块（从 1 数起）。
  private func tapCandidate(_ number: Int, in controller: KeyboardViewController) throws {
    let chip = try XCTUnwrap(
      descendants(controller.view).first { $0.accessibilityIdentifier == "candidate-\(number)" && !$0.isHidden } as? UIButton,
      "no candidate-\(number) on the strip")
    chip.sendActions(for: .primaryActionTriggered)
  }

  /// 组字中收到内存警告：引擎缓存不动，组字和候选条原样保留；选词上屏结束这次组字（推迟的清缓存在这时补上）后接着打字照常。这一条在组字中也清缓存的旧写法上同样通过，它守的是组字不被打断。
  func testAMemoryWarningMidCompositionKeepsTheComposition() throws {
    let controller = composingKeyboard()
    for letter in ["N", "I", "H", "A", "O"] { try press("字母 \(letter)", in: controller) }
    controller.view.layoutIfNeeded()
    let composing = try preedit(controller)
    let candidates = shownCandidates(controller)
    XCTAssertFalse(candidates.isEmpty)

    controller.didReceiveMemoryWarning()
    controller.view.layoutIfNeeded()
    XCTAssertEqual(try preedit(controller), composing)
    XCTAssertEqual(shownCandidates(controller), candidates)

    try tapCandidate(1, in: controller)
    controller.view.layoutIfNeeded()
    XCTAssertEqual(shownCandidates(controller), [], "selecting the whole word should end the composition")
    for letter in ["N", "I"] { try press("字母 \(letter)", in: controller) }
    controller.view.layoutIfNeeded()
    XCTAssertNotEqual(try preedit(controller), composing)
    XCTAssertFalse(shownCandidates(controller).isEmpty)
    controller.viewWillDisappear(false)
  }

  /// 没有组字时内存警告照常清引擎缓存，键盘随后正常组字。
  func testAMemoryWarningWhileIdleLeavesTheKeyboardUsable() throws {
    let controller = composingKeyboard()
    let idle = try preedit(controller)

    controller.didReceiveMemoryWarning()
    for letter in ["N", "I"] { try press("字母 \(letter)", in: controller) }
    controller.view.layoutIfNeeded()
    XCTAssertNotEqual(try preedit(controller), idle)
    XCTAssertFalse(shownCandidates(controller).isEmpty)
    controller.viewWillDisappear(false)
  }

  /// 日志写明每次警告引擎缓存是当场清了还是留到组字结束：空闲时 `engine_cache=reset`；组字中 `engine_cache=deferred`，上屏后补清并写 `engine_cache_reset`。前后几行都带内存读数。
  func testTheMemoryWarningLinesTellWhenTheEngineCacheWasReleased() throws {
    let lines = try withSharedLog {
      let controller = composingKeyboard()
      controller.didReceiveMemoryWarning()
      for letter in ["N", "I", "H", "A", "O"] { try press("字母 \(letter)", in: controller) }
      controller.view.layoutIfNeeded()
      XCTAssertFalse(shownCandidates(controller).isEmpty)
      controller.didReceiveMemoryWarning()
      try tapCandidate(1, in: controller)
      controller.view.layoutIfNeeded()
      XCTAssertEqual(shownCandidates(controller), [], "selecting the whole word should end the composition")
      controller.viewWillDisappear(false)
    }
    let released = lines.filter { $0.contains("] memory_released ") }
    XCTAssertEqual(released.count, 2, "\(lines)")
    XCTAssertTrue(released.first?.contains(" engine_cache=reset ") == true, "\(released)")
    XCTAssertTrue(released.last?.contains(" engine_cache=deferred ") == true, "\(released)")
    let resets = lines.filter { $0.contains("] engine_cache_reset ") }
    XCTAssertEqual(resets.count, 1, "the deferred reset runs once, when the composition ends: \(lines)")
    if let reset = resets.first, let deferred = released.last {
      XCTAssertGreaterThan(lines.firstIndex(of: reset) ?? -1, lines.firstIndex(of: deferred) ?? .max)
    }
    for event in ["memory_warning", "memory_released", "engine_cache_reset"] {
      let values = try fields(event, in: lines)
      assertMemoryFields(values, event)
    }
  }

  // MARK: - 启动占用

  /// 按键盘自己写进诊断日志的读数，量出启动各阶段的 `phys_footprint`：引擎会话（`base` → `session`）、其余存储属性（→ `keyboard_loaded` 的 `mem`）、建界面（→ `keyboard_built`）、按屏幕宽度画出第一帧（→ `keyboard_shown`）。
  ///
  /// 模拟器的数字不是真机的数字：模拟器不设上限、`avail` 写成 `-`，内存页的计法也与设备不同，只用来看各阶段的比例和防止哪一段突然变大。单独跑这一条（`-only-testing`）得到的是冷进程的数；整套里跑时前面的用例已经映射过词库，引擎那一段会偏小。
  func testKeyboardLaunchFootprintIsLoggedPerStage() throws {
    let width = UIScreen.main.bounds.width
    let lines = try withSharedLog {
      let controller = KeyboardViewController()
      controller.loadViewIfNeeded()
      let window = UIWindow(frame: CGRect(x: 0, y: 0, width: width, height: 420))
      window.rootViewController = controller
      window.isHidden = false
      defer { window.isHidden = true }
      controller.viewWillAppear(false)
      window.layoutIfNeeded()
      // 提交一次 Core Animation 事务，让各视图真的画出位图，与系统显示键盘时一样。
      CATransaction.flush()
      controller.viewDidAppear(false)
      controller.viewWillDisappear(false)
    }
    let loaded = try fields("keyboard_loaded", in: lines)
    let built = try fields("keyboard_built", in: lines)
    let shown = try fields("keyboard_shown", in: lines)
    let focus = try fields("focus_in", in: lines)
    for (event, values) in [("keyboard_loaded", loaded), ("keyboard_built", built), ("keyboard_shown", shown), ("focus_in", focus)] {
      assertMemoryFields(values, event)
    }
    let base = try XCTUnwrap(loaded["base"].flatMap { UInt64($0) })
    let session = try XCTUnwrap(loaded["session"].flatMap { UInt64($0) })
    let afterLoad = try XCTUnwrap(loaded["mem"].flatMap { UInt64($0) })
    let afterBuild = try XCTUnwrap(built["mem"].flatMap { UInt64($0) })
    let afterShow = try XCTUnwrap(shown["mem"].flatMap { UInt64($0) })
    print("keyboard launch footprint (MiB, idiom=\(UIDevice.current.userInterfaceIdiom == .pad ? "pad" : "phone"), width=\(width)): base=\(base) session=\(session) loaded=\(afterLoad) built=\(afterBuild) shown=\(afterShow); engine=\(Int(session) - Int(base)) stored=\(Int(afterLoad) - Int(session)) ui=\(Int(afterBuild) - Int(afterLoad)) render=\(Int(afterShow) - Int(afterBuild))")
    XCTAssertGreaterThan(base, 0)
    XCTAssertLessThanOrEqual(base, session)
    // 2026-10-10 在 iOS 27.0 的 13 英寸 iPad Pro 模拟器上冷进程实测从 `base` 到 `keyboard_shown` 约 20 MiB；上限取它的三倍，只拦突然翻倍的那种回归。
    XCTAssertLessThan(afterShow - min(afterShow, base), 60,
      "the keyboard's launch grew past the regression budget; see the per-stage numbers above")
  }

  // MARK: - 重新加载

  /// 未进入窗口的键盘也会在布局偏好和方案切换后销毁，不能把整套约束迁移成非法的布局引擎。
  func testUnpresentedKeyboardsReleaseViewsAfterCompositionAndLayoutChanges() throws {
    enableAllInputSchemes()
    let previousSpacing = KeyboardLayoutPreference.keySpacing
    defer { KeyboardLayoutPreference.keySpacing = previousSpacing }
    for iteration in 0..<12 {
      for scheme in [ChineseInputScheme.quanpin, .nineKey] {
        InputSchemePreference.scheme = scheme
        weak var released: KeyboardViewController?
        var keyboardViews: [WeakView] = []
        try autoreleasepool {
          let controller = KeyboardViewController()
          released = controller
          controller.loadViewIfNeeded()
          if scheme == .quanpin {
            try press("字母 N", in: controller)
          } else {
            let key = try XCTUnwrap(descendants(controller.view).first {
              $0.accessibilityIdentifier == "nineKey6"
            } as? UIButton)
            key.sendActions(for: .primaryActionTriggered)
          }
          KeyboardLayoutPreference.keySpacing = iteration.isMultiple(of: 2) ? 4 : 7
          controller.viewWillAppear(false)
          keyboardViews = controller.view.subviews
            .filter { !String(describing: type(of: $0)).hasPrefix("_UIInputViewContent") }
            .flatMap { descendants($0) }
            .map(WeakView.init)
        }
        XCTAssertNil(released, "第 \(iteration) 轮的 \(scheme) 控制器未释放")
        XCTAssertFalse(keyboardViews.isEmpty)
        XCTAssertTrue(keyboardViews.allSatisfy { $0.view == nil }, "第 \(iteration) 轮的 \(scheme) 键盘视图未释放")
      }
    }
  }

  /// 系统每换一个宿主应用、每弹出一次键盘就新建一个 `KeyboardViewController`，旧的那个连同根视图和整套键盘视图要真的释放。`UIInputView` 自己释放不掉（iOS 18 和 27 都是），根视图若是它，挂在下面的视图跟着留下：2026-11-02 在 iPhone 17 上同一个键盘进程里每重新加载一次键盘，`keyboard_loaded` 的 `base=` 就涨 10 MB 左右，五六次后碰到 176 MB 的上限被系统结束。只摘子视图也不够，留下的根视图带着布局引擎的存储表，每个 400–500 KB，iPhone XR 上弹出、收起 50 次后被系统结束（#10944，见 `KeyboardInputView`）。
  func testADismissedKeyboardControllerReleasesItsViews() {
    weak var released: KeyboardViewController?
    weak var root: UIView?
    var keyboardViews: [WeakView] = []
    autoreleasepool {
      let controller = presentAndDismiss()
      released = controller
      root = controller.view
      keyboardViews = descendants(controller.view).map(WeakView.init)
    }
    // 主线程上排着的回调都是弱引用，跑一轮让它们结束。
    RunLoop.main.run(until: Date().addingTimeInterval(0.3))
    XCTAssertNil(released, "the keyboard controller outlived its dismissal")
    XCTAssertNil(root, "the keyboard's root view outlived its controller, and with it the layout engine that held every keyboard constraint")
    XCTAssertGreaterThan(keyboardViews.count, 1)
    let alive = keyboardViews.compactMap(\.view).map { String(describing: type(of: $0)) }
    XCTAssertEqual(alive, [], "keyboard views outlived their controller")
  }

  /// 在窗口里弹出、收起三十次，堆上的占用不随次数上涨（#10944）。根视图释放不掉时，每次留下一个布局引擎和它为整套键盘约束长出来的存储表，这里每次多 300 KB 上下；`footprint` 粒度太粗、又混着词库映射，量不出这一点，所以量 `malloc_zone_statistics` 的在用字节。前五次建进程级的缓存（词库、字体、皮肤、重排器），从第六次起比较。
  func testPresentingTheKeyboardInAWindowThirtyTimesKeepsTheHeapFlat() {
    func heapInUse() -> Int {
      var statistics = malloc_statistics_t()
      malloc_zone_statistics(nil, &statistics)
      return statistics.size_in_use
    }
    let width = UIScreen.main.bounds.width
    var samples: [Int] = []
    for _ in 0..<30 {
      autoreleasepool {
        let controller = KeyboardViewController()
        controller.loadViewIfNeeded()
        let window = UIWindow(frame: CGRect(x: 0, y: 0, width: width, height: 420))
        window.rootViewController = controller
        window.isHidden = false
        controller.viewWillAppear(false)
        window.layoutIfNeeded()
        CATransaction.flush()
        controller.viewDidAppear(false)
        controller.viewWillDisappear(false)
        controller.viewDidDisappear(false)
        window.isHidden = true
        window.rootViewController = nil
      }
      RunLoop.main.run(until: Date().addingTimeInterval(0.1))
      samples.append(heapInUse())
    }
    // 单次读数会因为别的缓存来回跳 1–2 MiB，所以取第六次起的最小二乘斜率，不拿首尾两次相减。
    let points = samples.dropFirst(5).enumerated().map { (Double($0.offset), Double($0.element)) }
    let meanX = points.map(\.0).reduce(0, +) / Double(points.count)
    let meanY = points.map(\.1).reduce(0, +) / Double(points.count)
    let slope = points.map { ($0.0 - meanX) * ($0.1 - meanY) }.reduce(0, +) / points.map { ($0.0 - meanX) * ($0.0 - meanX) }.reduce(0, +)
    let perCycle = Int(slope) >> 10
    print("keyboard presentation heap in use KiB: \(samples.map { $0 >> 10 }), \(perCycle) KiB per presentation")
    XCTAssertLessThan(perCycle, 100, "each presentation left \(perCycle) KiB on the heap: \(samples.map { $0 >> 10 })")
  }

  /// 连续十次加载再收起键盘，占用不随次数上涨。修复前模拟器上每次涨 7 到 8 MiB（十次 38 → 109 MiB），修复后 26 → 28 MiB。第一次加载会建进程级的缓存（词库映射、字体、皮肤），从第二次起比较；阈值远小于泄漏一个控制器的量。
  func testReloadingTheKeyboardTenTimesDoesNotAccumulateMemory() {
    var samples: [UInt64] = []
    for _ in 0..<10 {
      autoreleasepool { _ = presentAndDismiss() }
      RunLoop.main.run(until: Date().addingTimeInterval(0.1))
      samples.append(DiagnosticLog.MemorySample.current().footprint)
    }
    let mebibytes = samples.map(DiagnosticLog.MemorySample.mebibytes)
    print("keyboard reload footprint MiB: \(mebibytes)")
    let growth = Int64(samples[9]) - Int64(samples[1])
    XCTAssertLessThan(growth, 8 << 20, "footprint grew \(growth >> 20) MiB over eight reloads: \(mebibytes)")
  }

  private struct WeakView {
    weak var view: UIView?
    init(_ view: UIView) { self.view = view }
  }

  /// 照系统的顺序走一遍：建控制器、加载视图、出现、收起。
  private func presentAndDismiss() -> KeyboardViewController {
    let controller = KeyboardViewController()
    controller.loadViewIfNeeded()
    controller.view.frame = CGRect(x: 0, y: 0, width: 390, height: KeyboardViewController.defaultKeyboardHeight)
    controller.viewWillAppear(false)
    controller.view.layoutIfNeeded()
    controller.viewDidAppear(false)
    controller.viewWillDisappear(false)
    controller.viewDidDisappear(false)
    return controller
  }
}
