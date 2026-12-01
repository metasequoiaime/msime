import SwiftUI

/// 常用语，对应 Android 的 `PhrasesPage`：列出键盘 常用语 面板中那些不带编码的短语，每条都可删除，并提供 添加常用语 操作。它通过 `CommonPhrasesBridge` 读写 App Group 里同一份 `CommonPhrases.json`，所以键盘下次打开面板时就会显示改动。每次调用存储都要拿文件锁并读写磁盘，所以放在主线程之外执行。
struct CommonPhrasesSettingsView: View {
  @State private var phrases: [CommonPhrasesBridge.Phrase]?
  @State private var loadFailed = false
  @State private var adding = false
  @State private var editing: CommonPhrasesBridge.Phrase?
  @State private var deleting: CommonPhrasesBridge.Phrase?
  @State private var requestState = CommonPhrasesRequestState()
  @State private var pending: Task<Void, Never>?
  @State private var request = ViewRequestGeneration()

  var body: some View {
    List {
      Section {
        if let phrases {
          if phrases.isEmpty {
            note("还没有常用语。")
          }
          ForEach(Array(phrases.enumerated()), id: \.element.id) { index, phrase in
            // 别名就是用来挡正文的：设了别名只显示别名，正文一个字都不画，截图、录屏、旁人一眼都看不到内容。
            // 要核对或修改正文，点一下进编辑页（那里必须显示正文）。
            let alias = phrase.note?.trimmingCharacters(in: .whitespacesAndNewlines) ?? ""
            VStack(alignment: .leading, spacing: 2) {
              Text(alias.isEmpty ? phrase.text : alias)
                .font(.system(size: 17)).foregroundStyle(.primary).lineLimit(3)
              if !alias.isEmpty {
                Text("正文已隐藏，点按查看")
                  .font(.system(size: 13)).foregroundStyle(MetasequoiaTheme.sub).lineLimit(1)
                  .accessibilityIdentifier("commonPhraseHint-\(index)")
              }
            }
            .frame(maxWidth: .infinity, minHeight: 34, alignment: .leading)
            .contentShape(Rectangle())
            .onTapGesture { editing = phrase }
            // 整行合成一个读屏元素，点按编辑、左右滑仍作用于整行；设了别名时读屏也只念别名。
            .accessibilityElement(children: .combine)
            .accessibilityLabel(alias.isEmpty ? phrase.text : "常用语 \(alias)，正文已隐藏")
            .accessibilityIdentifier("commonPhrase-\(index)")
            .swipeActions(edge: .trailing) {
              Button("删除", role: .destructive) { deleting = phrase }
            }
            .swipeActions(edge: .leading) {
              Button("编辑别名") { editing = phrase }
            }
            .designRow()
          }
        } else {
          note(loadFailed ? "常用语读取失败，请稍后重试。" : "正在读取常用语…")
        }
        Button { adding = true } label: {
          HStack(spacing: 8) {
            Image(systemName: "plus").font(.system(size: 16, weight: .semibold)).accessibilityHidden(true)
            Text("添加常用语").font(.system(size: 17))
            Spacer(minLength: 0)
          }
          .foregroundStyle(MetasequoiaTheme.accent)
          .frame(minHeight: 34)
          .contentShape(Rectangle())
        }
        .disabled(requestState.busy || phrases == nil)
        .accessibilityIdentifier("addCommonPhrase")
        .designRow()
      } footer: {
        Text("在键盘的「常用语」面板中，点一下即可发送。点一条可编辑别名，左滑删除、右滑编辑。设了别名的，列表和键盘面板里都只显示别名、正文隐藏，截图或录屏时不会露出内容；发送的仍是正文。")
      }
    }
    .designPage()
    .navigationTitle("常用语")
    .navigationBarTitleDisplayMode(.inline)
    .reloadOnAppearAndActive(reload, onAppear: { request.appear() })
    .onDisappear {
      ViewRequestTask.disappear(request: $request, pending: $pending)
      requestState.invalidate()
    }
    .sheet(isPresented: $adding) {
      CommonPhraseEditor { text, alias in
        run(success: "已添加") { try CommonPhrasesBridge.add(text, note: alias) }
      }
    }
    .sheet(item: $editing) { phrase in
      CommonPhraseEditor(text: phrase.text, alias: phrase.note ?? "") { text, alias in
        run(success: "已保存") { try CommonPhrasesBridge.replace(id: phrase.id, text: text, note: alias) }
      }
    }
    .alert("删除这条常用语？", isPresented: Binding(get: { deleting != nil }, set: { if !$0 { deleting = nil } }),
           presenting: deleting) { phrase in
      Button("取消", role: .cancel) {}
      Button("删除", role: .destructive) { run(success: "已删除") { try CommonPhrasesBridge.remove(id: phrase.id) } }
    } message: { phrase in
      // 确认框也可能被截图，设了别名就只列别名。
      if let alias = phrase.note?.trimmingCharacters(in: .whitespacesAndNewlines), !alias.isEmpty {
        Text("\(alias)\n正文已隐藏")
      } else {
        Text(phrase.text)
      }
    }
  }

  private func note(_ text: String) -> some View {
    Text(text).font(.system(size: 14)).foregroundStyle(MetasequoiaTheme.sub)
      .frame(maxWidth: .infinity, alignment: .leading)
      .padding(.vertical, 8)
      .designRow()
  }

  private func reload() {
    guard request.isVisible, let reloadRequest = requestState.beginReload() else { return }
    let id = ViewRequestTask.claim(request: $request, pending: $pending)
    pending = Task { @MainActor in
      defer { ViewRequestTask.clear(request: $request, pending: $pending, id: id) }
      do {
        try request.checkCurrent(id)
        let loaded = await Task.detached(priority: .userInitiated) { Result { try CommonPhrasesBridge.load() } }.value
        try request.checkCurrent(id)
        guard requestState.acceptReload(reloadRequest) else { return }
        switch loaded {
        case .success(let list):
          phrases = list
          loadFailed = false
        case .failure:
          // 已经加载的列表保留不动；刷新失败只替换加载提示。
          if phrases == nil { loadFailed = true }
        }
      } catch is CancellationError {
      } catch {
        // 业务错误已由 Result 返回；完整捕获保证任务的失败类型为 Never。
      }
    }
  }

  /// 在主线程之外执行一次写入，并显示它返回的已存储列表，或说明存储拒绝的原因。写入被拒绝时会重新加载，这样在别处被删除的短语（`common_phrases_not_found`）也会从列表中消失。
  private func run(success: String, _ operation: @escaping @Sendable () throws -> [CommonPhrasesBridge.Phrase]) {
    guard request.isVisible, requestState.beginMutation() else { return }
    let id = ViewRequestTask.claim(request: $request, pending: $pending)
    pending = Task { @MainActor in
      var mutationFinished = false
      defer {
        if request.isCurrent(id) {
          if !mutationFinished { requestState.finishMutation() }
          ViewRequestTask.clear(request: $request, pending: $pending, id: id)
        }
      }
      do {
        try request.checkCurrent(id)
        let result = await Task.detached(priority: .userInitiated) { Result { try operation() } }.value
        try request.checkCurrent(id)
        requestState.finishMutation()
        mutationFinished = true
        ViewRequestTask.clear(request: $request, pending: $pending, id: id)
        switch result {
        case .success(let list):
          phrases = list
          loadFailed = false
          ToastCenter.shared.show(success)
        case .failure(let error):
          ToastCenter.shared.show(CommonPhrasesBridge.message(for: error))
          reload()
        }
      } catch is CancellationError {
      } catch {
        // 业务错误已由 Result 返回；完整捕获保证任务的失败类型为 Never。
      }
    }
  }
}

/// 添加 / 编辑常用语 弹窗：正文多行输入框 + 别名单行输入框。别名复用存储的 note 字段，本机可见、不随云同步。
private struct CommonPhraseEditor: View {
  /// 传 nil 时是「添加」，传值时是「编辑」，标题和按钮随之变化。
  var text: String? = nil
  var alias: String = ""
  let save: (String, String) -> Void
  @Environment(\.dismiss) private var dismiss
  @State private var draftText: String
  @State private var draftAlias: String
  @FocusState private var focused: Bool

  private static let limit = 1000
  private var isEditing: Bool { text != nil }
  private var trimmed: String { draftText.trimmingCharacters(in: .whitespacesAndNewlines) }
  /// 存储按 UTF-16 单元计数，与 Android 的 `validText` 一致。别名走同一个 note 校验。
  private var valid: Bool {
    !trimmed.isEmpty && draftText.utf16.count <= Self.limit && draftAlias.utf16.count <= Self.limit
      && !draftAlias.contains("\0")
  }

  init(text: String? = nil, alias: String = "", save: @escaping (String, String) -> Void) {
    self.text = text
    self.alias = alias
    self.save = save
    _draftText = State(initialValue: text ?? "")
    _draftAlias = State(initialValue: alias)
  }

  var body: some View {
    NavigationStack {
      Form {
        Section {
          TextField("输入常用语", text: $draftText, axis: .vertical)
            .lineLimit(3...6)
            .focused($focused)
            .accessibilityIdentifier("commonPhraseText")
        } footer: {
          Text(draftText.utf16.count > Self.limit ? "最多 1000 字，已超出 \(draftText.utf16.count - Self.limit) 字。" : "可以换行，最多 1000 字。")
        }
        .designRow()
        Section {
          TextField("别名（可选，仅本机显示）", text: $draftAlias)
            .accessibilityIdentifier("commonPhraseAlias")
        } footer: {
          Text("填了别名，列表和键盘的常用语面板就只显示别名、把正文藏起来，截图或录屏时不会露出内容；发送的仍是正文。别名只在本机，不随账号同步。")
        }
        .designRow()
      }
      .designPage()
      .fittedSheet()
      .navigationTitle(isEditing ? "编辑常用语" : "添加常用语")
      .navigationBarTitleDisplayMode(.inline)
      .toolbar {
        ToolbarItem(placement: .cancellationAction) { Button("取消") { dismiss() } }
        ToolbarItem(placement: .confirmationAction) {
          Button(isEditing ? "保存" : "添加") {
            save(draftText, draftAlias)
            dismiss()
          }
          .disabled(!valid)
          .accessibilityIdentifier("saveCommonPhrase")
        }
      }
      .onAppear { if !isEditing { focused = true } }
    }
    .tint(MetasequoiaTheme.accent)
  }
}
