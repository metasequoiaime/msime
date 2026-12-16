import UIKit

/// 重复键占据中缝靠右的一个键宽，整行其余按键仍由原来的约束分配宽度。
final class KeyboardSplitLetterGap: UIView {
  let letter: String
  let key: UIButton

  init(letter: String, key: UIButton) {
    self.letter = letter
    self.key = key
    super.init(frame: .zero)
    key.isHidden = true
    key.translatesAutoresizingMaskIntoConstraints = false
    addSubview(key)
    NSLayoutConstraint.activate([
      key.trailingAnchor.constraint(equalTo: trailingAnchor),
      key.topAnchor.constraint(equalTo: topAnchor),
      key.bottomAnchor.constraint(equalTo: bottomAnchor),
    ])
  }

  @available(*, unavailable)
  required init?(coder: NSCoder) { fatalError() }
}
