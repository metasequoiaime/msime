#!/usr/bin/env python3
"""守住 iOS 上滑清空后的候选栏临时撤销入口。"""
from pathlib import Path
import unittest

ROOT = Path(__file__).resolve().parents[1]
CONTROLLER = (ROOT / "platforms/ios/KeyboardExtension/Sources/keyboard/KeyboardViewController.swift").read_text(encoding="utf-8")
SWIPE = (ROOT / "platforms/ios/KeyboardExtension/Sources/keyboard/KeyboardViewController+BackspaceSwipe.swift").read_text(encoding="utf-8")


class TemporaryUndoContractTests(unittest.TestCase):
    def test_button_is_in_candidate_content_and_has_stable_accessibility_id(self):
        self.assertIn('private let temporaryUndoButton = UIButton()', CONTROLLER)
        self.assertIn('temporaryUndoButton.accessibilityIdentifier = "temporaryUndoButton"', CONTROLLER)
        self.assertIn('candidateScrollView, temporaryUndoButton, diagnosticLabel', CONTROLLER)
        self.assertIn('temporaryUndoButton.widthAnchor.constraint(equalToConstant: 56).isActive = true', CONTROLLER)
        self.assertIn('temporaryUndoButton.addTarget(self, action: #selector(prepareKeyFeedback), for: .touchDown)', CONTROLLER)
        self.assertIn('self?.performTemporaryUndo()', CONTROLLER)
        self.assertIn('temporaryUndoButton.isHidden = !showsTemporaryUndo', CONTROLLER)

    def test_clear_path_exposes_only_a_valid_unpinned_record(self):
        clear = SWIPE.split('func clearBackspace()', 1)[1].split('  /// 逐字删掉', 1)[0]
        self.assertIn('clearDocumentBeforeCursor()', clear)
        self.assertIn('showTemporaryUndoIfPossible()', clear)
        self.assertIn('temporaryUndoVisible = !toolbar.undo && lastUndoDeletion?.isValid == true', CONTROLLER)
        self.assertIn('!TouchToolbarPreference(in: session.sharedPreferences).undo', CONTROLLER)

    def test_new_edits_and_lifecycle_clear_the_temporary_entry(self):
        self.assertIn('temporaryUndoVisible = false', CONTROLLER)
        delete = CONTROLLER.split('func deleteOwnBackward()', 1)[1].split('  /// Bring the host', 1)[0]
        self.assertIn('lastUndoDeletion = nil', delete)
        insert = CONTROLLER.split('private func insertOwnText', 1)[1].split('  /// 韩语', 1)[0]
        self.assertIn('temporaryUndoVisible = false', insert)
        self.assertIn('performHistoryAction(redoing: false)', CONTROLLER)


if __name__ == "__main__":
    unittest.main()
