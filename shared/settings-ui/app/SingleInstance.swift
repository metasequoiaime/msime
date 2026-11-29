#if os(macOS)
import Foundation

/// 同一个状态目录只开一个原生设置窗口。输入菜单每点一次都起一个新进程（`createsNewApplicationInstance`），先到的进程对 `<状态根>/native-settings.lock` 加 `flock` 并一直持有，后来的进程拿不到锁，就把要打开的页名经分布式通知交给持锁的进程，然后退出。锁随进程退出或崩溃由内核释放，不会留下死锁。
///
/// 通知的 object 是状态根，不同版本（各自的状态目录）的设置窗口互不干扰。用 `deliverImmediately`：持锁的进程不在前台时，AppKit 会暂停投递普通的分布式通知。
final class NativeSettingsSingleInstance {
  static let showNotification = Notification.Name("app.msime.native-settings.show")

  enum Claim {
    /// 本进程持锁，窗口由它显示；收到后来者的页名时调 `onShow`。
    case primary(NativeSettingsSingleInstance)
    /// 已有进程持锁，页名已经交给它。
    case forwarded
  }

  private let descriptor: Int32
  private let center: NotificationCenter
  private var observer: NSObjectProtocol?

  private init(descriptor: Int32, center: NotificationCenter) {
    self.descriptor = descriptor
    self.center = center
  }

  deinit {
    if let observer { center.removeObserver(observer) }
    if descriptor >= 0 { close(descriptor) }
  }

  /// 在状态根上拿锁。锁文件打不开（状态根不可写）时照样当作本进程持锁，窗口仍然打开，只是不再去重。`center` 只在测试里换成普通的通知中心。
  static func claim(stateRoot: String, page: String?, center: NotificationCenter = DistributedNotificationCenter.default(),
                    onShow: @escaping (String?) -> Void) -> Claim {
    let path = (stateRoot as NSString).appendingPathComponent("native-settings.lock")
    let descriptor = open(path, O_RDWR | O_CREAT | O_CLOEXEC, 0o600)
    if descriptor >= 0, flock(descriptor, LOCK_EX | LOCK_NB) != 0 {
      let busy = errno == EWOULDBLOCK
      close(descriptor)
      if busy {
        post(center: center, stateRoot: stateRoot, page: page)
        return .forwarded
      }
      return .primary(listening(NativeSettingsSingleInstance(descriptor: -1, center: center), stateRoot: stateRoot, onShow: onShow))
    }
    return .primary(listening(NativeSettingsSingleInstance(descriptor: descriptor, center: center), stateRoot: stateRoot, onShow: onShow))
  }

  private static func listening(_ instance: NativeSettingsSingleInstance, stateRoot: String,
                                onShow: @escaping (String?) -> Void) -> NativeSettingsSingleInstance {
    // 按值比较状态根：普通通知中心按对象身份过滤 object，桥接出来的字符串每次都是新对象。
    instance.observer = instance.center.addObserver(forName: showNotification, object: nil, queue: .main) { notification in
      guard notification.object as? String == stateRoot else { return }
      onShow(notification.userInfo?["page"] as? String)
    }
    return instance
  }

  private static func post(center: NotificationCenter, stateRoot: String, page: String?) {
    let info: [AnyHashable: Any]? = page.map { ["page": $0] }
    if let distributed = center as? DistributedNotificationCenter {
      distributed.postNotificationName(showNotification, object: stateRoot, userInfo: info, deliverImmediately: true)
    } else {
      center.post(name: showNotification, object: stateRoot, userInfo: info)
    }
  }
}
#endif
