import CoreFoundation
import Foundation

enum MacLearningSyncRuntime {
  static func options() async throws -> [String: Any] {
    let data: Data? = await BackendRustClient.onDedicatedThread {
      autoreleasepool {
        let type = NSClassFromString("MSIMELearningSyncHost") as? NSObject.Type
        return type?.perform(NSSelectorFromString("options"))?.takeUnretainedValue() as? Data
      }
    }
    guard let data, let options = try JSONSerialization.jsonObject(with: data) as? [String: Any] else {
      throw BackendRustClient.Failure(code: "learning_invalid_options")
    }
    return options
  }

  static func canContinue(_ started: [String: Any], _ current: [String: Any]) -> Bool {
    guard let preferences = current["preferences"] as? [String: Any],
          let learning = preferences["learning"] as? NSNumber,
          CFGetTypeID(learning) == CFBooleanGetTypeID(), learning.boolValue else { return false }
    return ["preferences_directory", "user_data", "resources", "cache", "dictionaries"].allSatisfy { key in
      let path = current[key] as? String
      return path != nil && path == (started[key] as? String)
    }
  }
}
