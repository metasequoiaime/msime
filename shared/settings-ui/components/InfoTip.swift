import SwiftUI
#if os(macOS)
import AppKit
#else
import UIKit
#endif

/// 设置项标题旁的「?」：解释性说明不常驻页面（见 docs/ARCHITECTURE.md「设置项说明收进「?」」）。从 iOS 的 `DesignInfoTip` 移植：桌面上指针悬停或键盘聚焦时弹出气泡、点一下固定，手机上点按弹出、点别处收起。
///
/// 读屏名称与 iOS、Android 逐字相同：「<subject>的说明：<正文>」，没有 `subject` 时是「说明：<正文>」；identifier 是 `designInfoTip`，与 iOS 的界面测试共用。
struct InfoTip: View {
  let text: String
  var subject: String? = nil
  @State private var pinned = false
  @State private var hovering = false
  @FocusState private var focused: Bool

  static func accessibilityName(subject: String?, text: String) -> String {
    (subject.map { $0.isEmpty ? "说明：" : $0 + "的说明：" } ?? "说明：") + text
  }

  private var presented: Binding<Bool> {
    Binding(get: { pinned || hovering || focused }, set: { shown in
      if !shown { pinned = false; hovering = false; focused = false }
    })
  }

  var body: some View {
    // 无边框按钮：放在整行可点的行里时只响应「?」本身。
    Button { pinned.toggle() } label: {
      Image(systemName: "questionmark.circle")
        .font(.system(size: 14))
        .foregroundStyle(.secondary)
        .frame(width: 22, height: 22)
        .contentShape(Rectangle())
    }
    .buttonStyle(.borderless)
    .focused($focused)
    .accessibilityLabel(Self.accessibilityName(subject: subject, text: text))
    .accessibilityIdentifier("designInfoTip")
    #if os(macOS)
    .onHover { hovering = $0 }
    #endif
    .popover(isPresented: presented) {
      bubble
    }
  }

  @ViewBuilder private var bubble: some View {
    #if os(iOS)
    // 手机上 popover 默认会变成整页弹窗；固定成气泡。
    InfoBubble(text: text).presentationCompactAdaptation(.popover)
    #else
    InfoBubble(text: text)
    #endif
  }
}

/// 「?」弹出的气泡内容。popover 按内容不给宽度时的理想尺寸定气泡大小，只写 `frame(maxWidth:)` 时 Text 按一行量高度，长说明折成多行后上下被裁掉（#10708），所以先按文字量出宽度并固定下来，Text 在这个宽度下自己算高度。
struct InfoBubble: View {
  let text: String

  static let fontSize: CGFloat = 13
  /// 气泡里文字的最大宽度。
  static let maxTextWidth: CGFloat = 280

  /// 一行放得下的短说明按它自己的宽度（多留 1pt，免得 SwiftUI 排版比这里量的宽一点就把最后一个字挤到下一行），放不下的固定为最大宽度、折行显示。
  static func textWidth(for text: String) -> CGFloat {
    #if os(macOS)
    let font = NSFont.systemFont(ofSize: fontSize)
    #else
    let font = UIFont.systemFont(ofSize: fontSize)
    #endif
    let measured = (text as NSString).boundingRect(
      with: CGSize(width: maxTextWidth, height: .greatestFiniteMagnitude),
      options: [.usesLineFragmentOrigin, .usesFontLeading],
      attributes: [.font: font],
      context: nil
    ).width
    return min(maxTextWidth, ceil(measured) + 1)
  }

  var body: some View {
    Text(text)
      .font(.system(size: Self.fontSize))
      .foregroundStyle(.primary)
      .multilineTextAlignment(.leading)
      .fixedSize(horizontal: false, vertical: true)
      .frame(width: Self.textWidth(for: text), alignment: .leading)
      .padding(.horizontal, 12)
      .padding(.vertical, 10)
  }
}

/// 标题和它后面的「?」排在一行；没有说明时只有标题。
struct InfoTitle: View {
  let title: String
  var info: String?

  var body: some View {
    HStack(spacing: 4) {
      Text(title)
      if let info { InfoTip(text: info, subject: title) }
    }
  }
}
