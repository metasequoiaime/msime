import UIKit

extension KeyboardViewController {
  /// 横滑删除这次删什么：组字时删组码（要能按原样重打回去，见 `BackspaceSwipeDeletion.canRetype`），否则删光标前的文字。手写板上的 ⌫ 撤的是笔迹；韩文、注音、越南文这类就地组字的方案，14/18 键的组码网格、本地模式、已选了一段词的组字，以及笔画和日文，组码重打不回原样，都不接横滑，⌫ 照常点按和长按连删。
  func backspaceSwipeUnit() -> BackspaceSwipeDeletion.Unit? {
    guard handwriting.isHidden else { return nil }
    if hasComposition {
      guard isChineseMode, !composesInPlace, !typesLetterGrid, !isInLocalMode, visiblePhrasePrefix.isEmpty,
            !inputScheme.isStroke, !inputScheme.isJapanese,
            BackspaceSwipeDeletion.canRetype(composition: lastEditingText, caret: lastEditingCaret) else { return nil }
      return .composition(original: lastEditingText)
    }
    // With a selection, the first deleteBackward removes the whole selection rather than the character before it, and swiping back would then insert characters that were never deleted. ⌫ keeps its tap and hold behaviour there.
    guard textDocumentProxy.selectedText?.isEmpty != false,
          let context = textDocumentProxy.documentContextBeforeInput, !context.isEmpty else { return nil }
    return .text(context: context)
  }

  /// 上滑清空能不能开始：手写板上的 ⌫ 撤的是笔迹，不接；有组字时清组字，没有组字时要有可删的正文。有选区时不接——一次 `deleteBackward` 会把整段选区删掉，清空既数不准也收不回来。
  var canClearBackspace: Bool {
    guard handwriting.isHidden else { return false }
    if hasComposition { return true }
    guard textDocumentProxy.selectedText?.isEmpty != false else { return false }
    return !(textDocumentProxy.documentContextBeforeInput ?? "").isEmpty
  }

  /// 展开面板右列那个删除键：与底部 ⌫ 共用同一个手势（`handleBackspaceSwipe`），点按仍走 `handleBackspace()`。滑动期间候选跟着换代、面板留着不收起，与在面板里选候选同一条路（`candidatePanelFollowsSelection`）；上滑清空把组字清掉之后，`refreshCandidatePanelAnnotations` 照常收起面板。
  @objc func handlePanelDeleteSwipe(_ pan: UIPanGestureRecognizer) {
    switch pan.state {
    case .began, .changed: candidatePanelFollowsSelection = true
    default: candidatePanelFollowsSelection = false
    }
    handleBackspaceSwipe(pan)
  }

  /// 按住 ⌫ 滑动：向上越过待命线后松手清空（`BackspaceClearSwipe`）；向下松手执行配置的下滑动作（出厂默认撤销）；向左每滑一格（`KeyboardLayoutPreference.backspaceSwipeStep`，设置里的「滑动删除速度」）删一个组码或一个字，不松手往右滑把刚删的按原样恢复。起手方向决定这一次是哪种，中途不切换。
  @objc func handleBackspaceSwipe(_ pan: UIPanGestureRecognizer) {
    switch pan.state {
    case .began:
      let velocity = pan.velocity(in: view)
      if abs(velocity.y) > abs(velocity.x) {
        if velocity.y > 0 {
          // 下滑撤销（或用户改绑的动作）：取消这次按压，松手才执行，手势取消就不动正文。
          guard let action = configuredBackspaceDownSwipeAction(), action != .none else {
            pan.isEnabled = false
            pan.isEnabled = true
            return
          }
          cancelBackspacePress()
          backspaceDownSwipe = BackspaceDownSwipe()
          applyBackspaceDownSwipe(to: pan.translation(in: view).y)
          return
        }
        // 上滑清空：手指越过待命线后松手才清，滑回来就取消。
        guard beginBackspaceClear() else {
          pan.isEnabled = false
          pan.isEnabled = true
          return
        }
        showGestureHint(BackspaceGestureHint.clear)
        applyBackspaceClear(to: -pan.translation(in: view).y)
        return
      }
      // 不能滑就让这次手势作废。
      guard beginBackspaceSwipe() else {
        pan.isEnabled = false
        pan.isEnabled = true
        return
      }
      // 三条提示都只在按住期间显示；抬手或手势被取消时收掉，滑回原点也算这一次按住。
      showGestureHint(BackspaceGestureHint.horizontal)
      applyBackspaceSwipe(to: pan.translation(in: view).x)
    case .changed:
      if backspaceDownSwipe != nil {
        applyBackspaceDownSwipe(to: pan.translation(in: view).y)
        return
      }
      if backspaceClear != nil {
        applyBackspaceClear(to: -pan.translation(in: view).y)
      } else {
        applyBackspaceSwipe(to: pan.translation(in: view).x)
      }
    default:
      if let swipe = backspaceDownSwipe {
        backspaceDownSwipe = nil
        dismissGestureHint()
        if pan.state == .ended && swipe.armed { performConfiguredBackspaceDownSwipe() }
        return
      }
      if let clear = backspaceClear {
        // 只有手势正常结束、且此刻仍在待命位才清空；手势被取消或滑回来了都作废。
        backspaceClear = nil
        dismissGestureHint()
        if pan.state == .ended && clear.armed { clearBackspace() }
        return
      }
      endBackspaceSwipe()
    }
  }

  /// 下滑过程中更新待命状态；刚越过待命线时补一次触感并显示动作提示，撤防后收掉提示。
  func applyBackspaceDownSwipe(to downward: CGFloat) {
    guard var swipe = backspaceDownSwipe else { return }
    let wasArmed = swipe.armed
    swipe.move(downward: downward)
    backspaceDownSwipe = swipe
    if swipe.armed && !wasArmed {
      if hapticsEnabled { hapticStrength.impact(keyFeedback) }
      // 提示跟着动作走：改绑了自定义文本就显示裁剪后的文本，其他动作显示短名。
      let binding = bottomKeySwipeBinding(for: .backspace, direction: .down)
      let text = binding.action == .text && !binding.trimmedText.isEmpty
        ? binding.trimmedText : binding.action.shortTitle()
      showGestureHint(text)
    } else if !swipe.armed && wasArmed {
      dismissGestureHint()
    }
  }

  /// 开始一次上滑清空：取消这次按压，交付挂起的按键（组字可能因此变了），没有可清的就返回 false。
  func beginBackspaceClear() -> Bool {
    cancelBackspacePress()
    session.flushPendingCharacters()
    flushDeferredInputSnapshot()
    guard canClearBackspace else { return false }
    backspaceClear = BackspaceClearSwipe()
    if hapticsEnabled { hapticStrength.impact(keyFeedback) }
    return true
  }

  /// 上滑过程中更新待命状态；刚越过待命线时补一次触感，与开始滑动时相同。
  func applyBackspaceClear(to upward: CGFloat) {
    guard var clear = backspaceClear else { return }
    let wasArmed = clear.armed
    clear.move(upward: upward)
    backspaceClear = clear
    if clear.armed && !wasArmed, hapticsEnabled {
      hapticStrength.impact(keyFeedback)
    }
  }

  /// 上滑清空：有组字时只清组码和候选（与 Android `ClearTarget.COMPOSITION` 相同），没有组字时清空光标前的文字。
  func clearBackspace() {
    session.flushPendingCharacters()
    flushDeferredInputSnapshot()
    playInputClick(.backspace)
    pairedPunctuation.clear()
    if hasComposition {
      render(session.cancel())
      return
    }
    lastUndoDeletion = nil
    temporaryUndoVisible = false
    clearDocumentBeforeCursor()
    showTemporaryUndoIfPossible()
    if !isChineseMode { refreshEnglishSuggestions() }
  }

  /// 上滑清空成功后在候选栏显示的临时「撤销」入口：主体留在本扩展，不堆积到 `KeyboardViewController.swift`。
  func configureTemporaryUndoButton() {
    var configuration = UIButton.Configuration.tinted()
    configuration.title = "撤销"
    configuration.contentInsets = NSDirectionalEdgeInsets(top: 5, leading: 10, bottom: 5, trailing: 10)
    configuration.background.cornerRadius = 9
    configuration.baseForegroundColor = KeyboardTheme.current.accent
    configuration.titleTextAttributesTransformer = Self.fontTransformer(.body, scale: 1)
    temporaryUndoButton.configuration = configuration
    temporaryUndoButton.accessibilityIdentifier = "temporaryUndoButton"
    temporaryUndoButton.accessibilityLabel = "撤销删除"
    temporaryUndoButton.isHidden = true
    temporaryUndoButton.widthAnchor.constraint(equalToConstant: 56).isActive = true
    temporaryUndoButton.setContentCompressionResistancePriority(.required, for: .horizontal)
    temporaryUndoButton.addTarget(self, action: #selector(prepareKeyFeedback), for: .touchDown)
    temporaryUndoButton.addAction(
      UIAction { [weak self] _ in self?.performTemporaryUndo() },
      for: .primaryActionTriggered)
  }

  /// iOS 工具栏目前不展示固定撤销项（`TouchToolbarPreference.undo` 仅为 Android 工具栏同步保留），
  /// 因此只要这次上滑清空留下了有效记录且未组字、未处于隐私门闩，就显示临时入口。
  var shouldShowTemporaryUndo: Bool {
    temporaryUndoVisible && lastUndoDeletion?.isValid == true && !hasComposition && !privacyGate.suppressed
  }

  /// 上滑清空成功后显示候选栏里的临时撤销按钮；记录无效时不制造一个点了没有作用的入口。
  func showTemporaryUndoIfPossible() {
    temporaryUndoVisible = lastUndoDeletion?.isValid == true && !hasComposition && !privacyGate.suppressed
    renderCandidateStrip()
  }

  /// 临时撤销入口正在显示时立即隐藏并刷新候选栏；未显示时跳过重绘。
  func hideTemporaryUndoIfNeeded() {
    guard temporaryUndoVisible else { return }
    temporaryUndoVisible = false
    renderCandidateStrip()
  }

  /// 宿主切换输入框、切入隐私框或外部改写正文后，旧的清空记录不再匹配，立即作废并隐藏按钮。
  func invalidateTemporaryUndoIfContextChanged() {
    guard temporaryUndoVisible else { return }
    if privacyGate.suppressed {
      lastUndoDeletion = nil
      hideTemporaryUndoIfNeeded()
      return
    }
    guard let deletion = lastUndoDeletion, deletion.isValid else {
      hideTemporaryUndoIfNeeded()
      return
    }
    let before = textDocumentProxy.documentContextBeforeInput ?? ""
    let after = textDocumentProxy.documentContextAfterInput ?? ""
    let document = KeyboardHostContext.documentIdentifier(for: textDocumentProxy)
    if !deletion.stillMatches(before: before, after: after, document: document) {
      lastUndoDeletion = nil
      hideTemporaryUndoIfNeeded()
    }
  }

  func performTemporaryUndo() {
    guard temporaryUndoVisible else { return }
    playInputClick()
    temporaryUndoVisible = false
    performHistoryAction(redoing: false)
    renderCandidateStrip()
  }

  /// 逐字删掉光标前的全部文字；轮次和每轮字数由 `BackspaceClear` 限制，编辑器不配合时也会停下。
  /// 删之前记下整段正文供滑动撤销整段写回；删完再记删除后的前后文，恢复时据此判断用户有没有再编辑过。
  /// 只有「读到的整段正好等于删掉的字数」才记：编辑器不配合中途停下、或宿主的 context 被截断时，
  /// 读到的只是全文的一部分，照它整段写回会把没删掉的文字再插一遍。
  func clearDocumentBeforeCursor() {
    let original = textDocumentProxy.documentContextBeforeInput ?? ""
    guard !original.isEmpty else { return }
    let document = KeyboardHostContext.documentIdentifier(for: textDocumentProxy)
    let suffix = textDocumentProxy.documentContextAfterInput ?? ""
    let deleted = BackspaceClear.clearBeforeCursor(
      read: { [weak self] in self?.textDocumentProxy.documentContextBeforeInput },
      deleteOne: { [weak self] in
        guard let self else { return }
        self.deleteOwnBackward()
      })
    guard deleted > 0, deleted == original.count else { return }
    recordUndoDeletion(text: original, document: document, suffixAfterDelete: suffix)
  }

  /// 开始一次横滑：取消这次按压，交付挂起的按键后重新判断删什么（组字可能变了）；没有可删的就返回 false。
  func beginBackspaceSwipe() -> Bool {
    cancelBackspacePress()
    session.flushPendingCharacters()
    flushDeferredInputSnapshot()
    guard let unit = backspaceSwipeUnit() else { return false }
    if case .text = unit {
      pairedPunctuation.clear()
      // Deleting committed text goes straight to the host and never reaches the session, and the echo of that edit skips `textWillChange`'s refocus. Clear the after-commit prediction here the way a tap on ⌫ does, so its chips (and digit picks) do not outlive the text they followed.
      if enginePrediction { render(session.refocus()) }
    }
    backspaceSwipe = BackspaceSwipeDeletion(unit: unit, step: KeyboardLayoutPreference.backspaceSwipeStep)
    if hapticsEnabled { hapticStrength.impact(keyFeedback) }
    return true
  }

  /// 松手（或手势被取消）：删掉的就此定下来。文字删除记进撤销缓存，整段供滑动撤销写回；
  /// 组字删除不走这里（引擎命令，横滑自身已能不松手恢复），恢复时重打组码由横滑处理。
  func endBackspaceSwipe() {
    if let swipe = backspaceSwipe, case .text = swipe.unit, swipe.applied > 0 {
      // deletedText 以离光标最近为 0，删掉的那段按正文顺序是 applied-1 递减到 0。
      var deleted = ""
      for index in stride(from: swipe.applied - 1, through: 0, by: -1) {
        if let character = swipe.deletedText(at: index) { deleted += character }
      }
      if !deleted.isEmpty {
        recordUndoDeletion(text: deleted, document: KeyboardHostContext.documentIdentifier(for: textDocumentProxy))
      }
    }
    if backspaceSwipe != nil && !isChineseMode { refreshEnglishSuggestions() }
    backspaceSwipe = nil
    // 横滑提示只在这次按住期间显示，抬手、系统取消都收掉。
    dismissGestureHint()
  }

  func applyBackspaceSwipe(to translation: CGFloat) {
    guard var swipe = backspaceSwipe else { return }
    let before = swipe.applied
    let change = swipe.move(to: Double(translation))
    backspaceSwipe = swipe
    guard change != 0 else { return }
    switch swipe.unit {
    case .composition:
      if change > 0 {
        // 一格删一个音节（与长按 ⌫ 连删相同）。一次跨好几格时只在最后画一次，中间不刷新候选，滑得快也不卡。
        session.flushPendingCharacters()
        flushDeferredInputSnapshot()
        var current = lastEditingText
        var last: MetasequoiaInputSnapshot?
        for index in 0..<change {
          playInputClick(.backspace)
          let snapshot = session.segmentBackspace()
          swipe.recordRemoved(before: current, after: snapshot.editingText)
          current = snapshot.editingText
          last = snapshot
          if current.isEmpty {
            swipe.stop(at: before + index + 1)
            break
          }
        }
        backspaceSwipe = swipe
        if let last { render(last) }
      } else if swipe.restorable {
        // 按原顺序重打删掉的音节，组字连同候选回到删之前的样子。
        for _ in 0..<(-change) {
          guard let code = backspaceSwipe?.popRemovedCode() else { break }
          for character in code { handleCharacter(String(character)) }
        }
      }
    case .text:
      if change > 0 {
        for _ in 0..<change {
          playInputClick(.backspace)
          deleteOwnBackward()
        }
      } else {
        // 离光标最远的那个最后删，所以最先插回。
        for index in stride(from: before - 1, through: swipe.applied, by: -1) {
          guard let text = swipe.deletedText(at: index) else { continue }
          playInputClick()
          textDocumentProxy.insertText(text)
          noteOwnEdit()
        }
      }
    }
  }
}
