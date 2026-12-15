import UIKit
import ImageIO
import Darwin

enum SkinKeyShape: String, Codable, CaseIterable, Sendable {
  case rounded, capsule, ticket, pebble
  var title: String { switch self { case .rounded: return "圆角"; case .capsule: return "胶囊"; case .ticket: return "票券"; case .pebble: return "卵石" } }
}
enum SkinKeyMaterial: String, Codable, CaseIterable, Sendable {
  case flat, raised, glass, paper
  var title: String { switch self { case .flat: return "哑光"; case .raised: return "立体"; case .glass: return "玻璃"; case .paper: return "纸张" } }
}

struct KeyboardSkinLayout: Codable, Hashable, Sendable {
  static let keySpacingRange: ClosedRange<Double> = 3...6
  static let rowSpacingRange: ClosedRange<Double> = 4...10
  static let horizontalPaddingRange: ClosedRange<Double> = 0...16
  static let verticalPaddingRange: ClosedRange<Double> = 0...12

  var keySpacing: Double?
  var rowSpacing: Double?
  var horizontalPadding: Double?
  var verticalPadding: Double?

  var normalized: Self? {
    func bounded(_ value: Double?, to range: ClosedRange<Double>) -> Double? {
      guard let value, value.isFinite else { return nil }
      return SharedNumber.clamped(value, to: range)
    }
    let result = Self(keySpacing: bounded(keySpacing, to: Self.keySpacingRange),
                      rowSpacing: bounded(rowSpacing, to: Self.rowSpacingRange),
                      horizontalPadding: bounded(horizontalPadding, to: Self.horizontalPaddingRange),
                      verticalPadding: bounded(verticalPadding, to: Self.verticalPaddingRange))
    return result == Self() ? nil : result
  }

  func applying(to geometry: KeyboardGeometry) -> KeyboardGeometry {
    var result = geometry
    result.keySpacing = keySpacing ?? geometry.keySpacing
    result.rowSpacing = rowSpacing ?? geometry.rowSpacing
    return result
  }

  func applying(to padding: NSDirectionalEdgeInsets) -> NSDirectionalEdgeInsets {
    NSDirectionalEdgeInsets(top: verticalPadding.map { CGFloat($0) } ?? padding.top,
                            leading: horizontalPadding.map { CGFloat($0) } ?? padding.leading,
                            bottom: verticalPadding.map { CGFloat($0) } ?? padding.bottom,
                            trailing: horizontalPadding.map { CGFloat($0) } ?? padding.trailing)
  }
}

struct CustomKeyboardSkin: Codable, Equatable, Hashable, Sendable {
  var background: UInt32 = 0xE8F0EB
  var keyBackground: UInt32 = 0xFFFFFF
  var keyForeground: UInt32 = 0x17251D
  var accent: UInt32 = 0x185C47
  var actionBackground: UInt32 = 0x185C47
  var cornerRadius: Double = 8
  var borderWidth: Double = 0
  var shadow: Double = 0
  var pattern: Int = 0
  var monospaced = false
  // Optional fields preserve decoding of existing v1 designs.
  var keyShape: SkinKeyShape?
  var keyMaterial: SkinKeyMaterial?
  var keyOpacity: Double?
  var gradientEnd: UInt32?
  var gradientHorizontal: Bool?
  var patternOpacity: Double?
  var customBorderColor: UInt32?
  var photo: Data?
  var photoShade: Double?
  var photoPosition: Double?
  var iosNativeBackground: Bool?
  var iosLayout: KeyboardSkinLayout?


  var normalized: Self {
    var result = self
    result.background &= 0xFFFFFF
    result.keyBackground &= 0xFFFFFF
    result.keyForeground &= 0xFFFFFF
    result.accent &= 0xFFFFFF
    result.actionBackground &= 0xFFFFFF
    result.cornerRadius = cornerRadius.isFinite ? SharedNumber.clamped(cornerRadius, to: 0...20) : 8
    result.borderWidth = borderWidth.isFinite ? SharedNumber.clamped(borderWidth, to: 0...2) : 0
    result.shadow = shadow.isFinite ? SharedNumber.clamped(shadow, to: 0...0.4) : 0
    result.keyOpacity = keyOpacity.map { $0.isFinite ? SharedNumber.clamped($0, to: 0.25...1) : 1 }
    result.gradientEnd = gradientEnd.map { $0 & 0xFFFFFF }
    result.customBorderColor = customBorderColor.map { $0 & 0xFFFFFF }
    result.patternOpacity = patternOpacity.map { $0.isFinite ? SharedNumber.clamped($0, to: 0...0.5) : 0.15 }
    result.photoShade = photoShade.map { $0.isFinite ? SharedNumber.clamped($0, to: 0...0.8) : 0.25 }
    result.photoPosition = photoPosition.map { $0.isFinite ? SharedNumber.clamped($0, to: 0...1) : 0.5 }
    result.iosNativeBackground = iosNativeBackground == true ? true : nil
    result.iosLayout = iosLayout?.normalized
    if let photo, photo.count > 512_000 { result.photo = nil }
    result.pattern = (0...3).contains(pattern) ? pattern : 0
    return result
  }

  static func color(_ rgb: UInt32) -> UIColor {
    UIColor(red: CGFloat((rgb >> 16) & 255) / 255, green: CGFloat((rgb >> 8) & 255) / 255,
            blue: CGFloat(rgb & 255) / 255, alpha: 1)
  }

  static func rgb(_ color: UIColor) -> UInt32 {
    var r: CGFloat = 0, g: CGFloat = 0, b: CGFloat = 0, a: CGFloat = 0
    guard color.getRed(&r, green: &g, blue: &b, alpha: &a) else { return 0 }
    return UInt32((SharedNumber.clamped(r, to: 0...1) * 255).rounded()) << 16
      | UInt32((SharedNumber.clamped(g, to: 0...1) * 255).rounded()) << 8
      | UInt32((SharedNumber.clamped(b, to: 0...1) * 255).rounded())
  }

  static func luminance(_ rgb: UInt32) -> Double {
    func channel(_ value: UInt32) -> Double {
      let c = Double(value & 255) / 255
      return c <= 0.04045 ? c / 12.92 : pow((c + 0.055) / 1.055, 2.4)
    }
    return 0.2126 * channel(rgb >> 16) + 0.7152 * channel(rgb >> 8) + 0.0722 * channel(rgb)
  }

  static func readableText(on rgb: UInt32) -> UInt32 {
    luminance(rgb) > 0.179 ? 0x000000 : 0xFFFFFF
  }

  static func contrast(_ first: UInt32, _ second: UInt32) -> Double {
    let a = luminance(first), b = luminance(second)
    return (max(a, b) + 0.05) / (min(a, b) + 0.05)
  }

  var hasReadableText: Bool {
    Self.contrast(keyForeground, keyBackground) >= 4.5
      && Self.contrast(accent, background) >= 4.5
      && Self.contrast(accent, keyBackground) >= 4.5
      && (gradientEnd.map { Self.contrast(accent, $0) >= 4.5 } ?? true)
  }
}

enum CustomKeyboardSkinStore {
  static let key = "customKeyboardSkin.v1"
  private static let maximumEncodedBytes = 1_000_000
  private static let cache = Cache()
  static var current: CustomKeyboardSkin { cache.load() }
  /// The saved design, or nil when there is none: `current` falls back to the editor's starting design, which is not one the user applied.
  static var stored: CustomKeyboardSkin? {
    KeyboardFeedbackPreference.defaults.data(forKey: key) == nil ? nil : cache.load()
  }
  /// 保存当前设计；内容变了时记一次设置改动，云同步下一轮上传。把共享文档里的设计抄过来（`GlobalThemePreference.mirror`）不是用户的改动，它在 `CloudSyncState.suppressingMarks` 里调用。
  static func save(_ skin: CustomKeyboardSkin) {
    let skin = skin.normalized
    guard let data = try? JSONEncoder().encode(skin) else { return }
    // Compared as designs, not bytes: the encoding of the same design is not byte-stable.
    let changed = stored != skin
    KeyboardFeedbackPreference.defaults.set(data, forKey: key)
    if changed { CloudSyncState.shared.markDirty(.settings) }
  }

  private final class Cache: @unchecked Sendable {
    private let lock = NSLock()
    private var previousData: Data?
    private var value = CustomKeyboardSkin()
    func load() -> CustomKeyboardSkin {
      let data = KeyboardFeedbackPreference.defaults.data(forKey: key)
      lock.lock()
      defer { lock.unlock() }
      if data != previousData {
        previousData = data
        value = data.flatMap { data -> CustomKeyboardSkin? in
          guard data.count <= CustomKeyboardSkinStore.maximumEncodedBytes else { return nil }
          return try? JSONDecoder().decode(CustomKeyboardSkin.self, from: data)
        }?.normalized
          ?? CustomKeyboardSkin()
      }
      return value
    }
  }
}

struct SavedKeyboardSkin: Codable, Identifiable, Equatable {
  var id = UUID()
  var name: String
  var design: CustomKeyboardSkin
}

enum CustomSkinLibrary {
  // Keep the multi-photo library out of preferences, which the keyboard reads on each key.
  private static func file(in directory: URL? = nil) -> URL {
    let root = directory ?? IOSSharedPaths.sharedContainerOrApplicationSupport(
      for: InputSchemePreference.appGroupIdentifier)
    return root.appendingPathComponent("CustomSkins", isDirectory: true).appendingPathComponent("library.json")
  }
  private static func rejectsSymlinkAncestors(_ path: URL) -> Bool {
    SafePath.hasRefusedSymbolicLink(path)
  }
  static var designs: [SavedKeyboardSkin] { designs(in: nil) }
  static func designs(in directory: URL?) -> [SavedKeyboardSkin] {
    let file = file(in: directory)
    guard !rejectsSymlinkAncestors(file),
          let size = try? file.resourceValues(forKeys: [.fileSizeKey]).fileSize,
          size <= 9_000_000,
          let data = try? BoundedFileReader.read(from: file, maximumBytes: 9_000_000),
          let items = try? JSONDecoder().decode([SavedKeyboardSkin].self, from: data) else { return [] }
    guard items.count <= 12 else { return [] }
    return Array(items.prefix(12)).map { item in
      var item = item
      item.design = item.design.normalized
      return item
    }
  }
  #if DEBUG
  /// Empties the library. Only the UI suite's reset argument calls this: the library lives in the
  /// app group, which survives uninstalling the app, so a test that leaks a skin has no other way
  /// of getting back to a known state.
  static func removeAll() { try? FileManager.default.removeItem(at: file()) }
  #endif
  @discardableResult
  static func save(_ items: [SavedKeyboardSkin], in directory: URL? = nil) -> Bool {
    let file = file(in: directory)
    guard !rejectsSymlinkAncestors(file) else { return false }
    let items = items.prefix(12).map { item in
      var item = item
      item.name = String(item.name.trimmingCharacters(in: .whitespacesAndNewlines).prefix(32))
      item.design = item.design.normalized
      return item
    }
    do {
      let data = try JSONEncoder().encode(items)
      try FileManager.default.createDirectory(at: file.deletingLastPathComponent(), withIntermediateDirectories: true)
      try data.write(to: file, options: .atomic)
      return true
    } catch { return false }
  }
}

extension CustomKeyboardSkin {
  static var templates: [(String, CustomKeyboardSkin)] {
    var paper = Self()
    paper.background = 0xE3D6BD; paper.keyBackground = 0xFFF5DF; paper.keyForeground = 0x382A1C
    paper.accent = 0x53391F; paper.actionBackground = 0x53391F
    paper.cornerRadius = 4; paper.borderWidth = 1; paper.shadow = 0.3; paper.monospaced = true; paper.pattern = 1
    paper.keyShape = .ticket; paper.keyMaterial = .paper
    var night = Self()
    night.background = 0x151022; night.gradientEnd = 0x30224A; night.keyBackground = 0x291E40
    night.keyForeground = 0xFFFFFF; night.accent = 0xD4BBFF; night.actionBackground = 0x69469B
    night.borderWidth = 1; night.customBorderColor = 0xA987E8; night.pattern = 1
    night.keyShape = .rounded; night.keyMaterial = .glass
    var peach = Self()
    peach.background = 0xFFE0D0; peach.gradientEnd = 0xF9D6E5; peach.keyBackground = 0xFFF8EE
    peach.keyForeground = 0x51283A; peach.accent = 0x84334F; peach.actionBackground = 0x84334F
    peach.cornerRadius = 18; peach.shadow = 0.15; peach.pattern = 3
    peach.keyShape = .pebble; peach.keyMaterial = .raised
    var blue = Self()
    blue.background = 0xDCEAF8; blue.gradientEnd = 0xDDEFE9; blue.gradientHorizontal = true
    blue.accent = 0x224E75; blue.actionBackground = 0x224E75; blue.borderWidth = 0.5
    var grid = night
    grid.background = 0x102438; grid.gradientEnd = nil; grid.keyBackground = 0x17354F
    grid.accent = 0xA2D8FA; grid.actionBackground = 0x285D84; grid.cornerRadius = 2
    grid.monospaced = true; grid.pattern = 2; grid.customBorderColor = 0x548CAA
    return [("水杉留白", Self()), ("复古纸感", paper), ("紫夜星光", night), ("奶油桃桃", peach), ("海盐渐变", blue), ("工程蓝图", grid)] + curatedTemplates
  }
}

// Decode only a bounded thumbnail, even when the chosen original is a large panorama.
enum SkinPhotoData {
  static let maximumSourceBytes = 16 * 1024 * 1024

  static func sourceData(at url: URL) -> Data? {
    try? BoundedFileReader.read(from: url, maximumBytes: maximumSourceBytes)
  }

  static func thumbnail(at url: URL) -> Data? {
    guard let data = sourceData(at: url),
          let source = CGImageSourceCreateWithData(data as CFData, nil),
          let cg = CGImageSourceCreateThumbnailAtIndex(source, 0, [
            kCGImageSourceCreateThumbnailFromImageAlways: true,
            kCGImageSourceCreateThumbnailWithTransform: true,
            kCGImageSourceThumbnailMaxPixelSize: 1024,
            kCGImageSourceShouldCacheImmediately: true
          ] as CFDictionary) else { return nil }
    let image = UIImage(cgImage: cg)
    for quality in [0.8, 0.6, 0.4, 0.2] {
      if let data = image.jpegData(compressionQuality: quality), data.count <= 512_000 { return data }
    }
    return nil
  }

  // 同步或下载的照片不会经过导入缩图。键盘仍限制长边，选择器只解码铺满缩略图需要的像素。
  static func image(from data: Data, maxPixelSize: Int = 1536, filling pixels: CGSize? = nil) -> UIImage? {
    guard maxPixelSize > 0,
          let source = CGImageSourceCreateWithData(data as CFData, [kCGImageSourceShouldCache: false] as CFDictionary)
    else { return nil }
    let limit = pixels.map { fillLimit(source, pixels: $0, maximum: maxPixelSize) } ?? maxPixelSize
    guard let cg = CGImageSourceCreateThumbnailAtIndex(source, 0, [
            kCGImageSourceCreateThumbnailFromImageAlways: true,
            kCGImageSourceCreateThumbnailWithTransform: true,
            kCGImageSourceThumbnailMaxPixelSize: limit,
            kCGImageSourceShouldCacheImmediately: true
          ] as CFDictionary) else { return nil }
    return UIImage(cgImage: cg)
  }

  // 壁纸按比例铺满后裁剪。竖图或全景图的短边也要铺满画布，不能只取格子的长边。
  private static func fillLimit(_ source: CGImageSource, pixels: CGSize, maximum: Int) -> Int {
    guard pixels.width > 0, pixels.height > 0,
          let info = CGImageSourceCopyPropertiesAtIndex(source, 0, nil) as? [CFString: Any],
          let width = info[kCGImagePropertyPixelWidth] as? NSNumber,
          let height = info[kCGImagePropertyPixelHeight] as? NSNumber else { return maximum }
    var w = CGFloat(width.doubleValue), h = CGFloat(height.doubleValue)
    if (5...8).contains((info[kCGImagePropertyOrientation] as? NSNumber)?.intValue ?? 1) { swap(&w, &h) }
    guard w > 0, h > 0 else { return maximum }
    let longest = (max(pixels.width / w, pixels.height / h) * max(w, h)).rounded(.up)
    guard longest > 0, longest < CGFloat(maximum) else { return maximum }
    return Int(longest)
  }
}
