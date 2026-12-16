import Foundation
import XCTest

final class QuanpinAutocorrectPreferenceTests: XCTestCase {
  func testMissingFieldsInheritEachLegacyCombination() {
    typealias Correction = QuanpinAutocorrectPreference
    XCTAssertTrue(Correction.allCases.allSatisfy { $0.isEnabled(in: nil) })
    for neighbor in [false, true] {
      for transposition in [false, true] {
        let document = ["quanpin": ["autocorrect_neighbor": neighbor,
                                    "autocorrect_transposition": transposition]]
        XCTAssertEqual(Correction.neighbor.isEnabled(in: document), neighbor)
        XCTAssertEqual(Correction.transposition.isEnabled(in: document), transposition)
        XCTAssertEqual(Correction.missing.isEnabled(in: document), neighbor || transposition)
        XCTAssertEqual(Correction.extra.isEnabled(in: document), neighbor || transposition)
      }
    }
  }

  func testChangingOldSwitchPreservesBothIndependentValues() throws {
    typealias Correction = QuanpinAutocorrectPreference
    var document: [String: Any] = ["learning": true, "quanpin": ["future_setting": "keep"]]
    Correction.neighbor.set(false, in: &document)
    Correction.transposition.set(false, in: &document)
    XCTAssertFalse(Correction.neighbor.isEnabled(in: document))
    XCTAssertFalse(Correction.transposition.isEnabled(in: document))
    XCTAssertTrue(Correction.missing.isEnabled(in: document))
    XCTAssertTrue(Correction.extra.isEnabled(in: document))

    Correction.extra.set(false, in: &document)
    XCTAssertTrue(Correction.missing.isEnabled(in: document))
    XCTAssertFalse(Correction.extra.isEnabled(in: document))
    let stored = try XCTUnwrap(document["quanpin"] as? [String: Any])
    XCTAssertEqual(stored["future_setting"] as? String, "keep")
    XCTAssertEqual(document["learning"] as? Bool, true)
  }

  func testEditingNewSwitchLeavesOtherInheritedKeyAbsent() throws {
    typealias Correction = QuanpinAutocorrectPreference
    var document: [String: Any] = ["quanpin": ["autocorrect_neighbor": false,
                                              "autocorrect_transposition": false]]
    Correction.missing.set(true, in: &document)
    XCTAssertNil((document["quanpin"] as? [String: Any])?[Correction.extra.rawValue])
    XCTAssertTrue(Correction.missing.isEnabled(in: document))
    XCTAssertFalse(Correction.extra.isEnabled(in: document))

    Correction.neighbor.set(true, in: &document)
    let stored = try XCTUnwrap(document["quanpin"] as? [String: Any])
    XCTAssertEqual(stored[Correction.extra.rawValue] as? Bool, false)
    XCTAssertTrue(Correction.missing.isEnabled(in: document))
    XCTAssertFalse(Correction.extra.isEnabled(in: document))
  }
}
