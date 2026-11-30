//go:build linux && !android

package linux

import (
	"bytes"
	"errors"
	"io"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"

	"msime/core/base/serde"
	"msime/core/base/sjson"
	"msime/core/base/storage"
	"msime/core/dictionary/quiesce"
)

type datadirTestLayout struct{ base, root, target, locator string }

func datadirTestMust(t *testing.T, err error) {
	t.Helper()
	if err != nil {
		t.Fatal(err)
	}
}
func datadirTestWrite(t *testing.T, path string, data []byte) {
	t.Helper()
	datadirTestMust(t, os.WriteFile(path, data, 0600))
}
func datadirTestRead(t *testing.T, path string) []byte {
	t.Helper()
	value, err := os.ReadFile(path)
	datadirTestMust(t, err)
	return value
}
func datadirTestBytes(t *testing.T, path, want string) {
	t.Helper()
	if got := string(datadirTestRead(t, path)); got != want {
		t.Fatalf("%s = %q, want %q", filepath.Base(path), got, want)
	}
}
func datadirTestExists(t *testing.T, path string, want bool) {
	t.Helper()
	_, err := os.Stat(path)
	if (err == nil) != want {
		t.Fatalf("%s existence = %v, want %v", filepath.Base(path), err, want)
	}
}
func datadirTestEmpty(t *testing.T, path string) {
	t.Helper()
	names, err := os.ReadDir(path)
	datadirTestMust(t, err)
	if len(names) != 0 {
		t.Fatalf("directory not empty: %v", names)
	}
}
func datadirTestJSON(t *testing.T, path string, value any) {
	t.Helper()
	data, err := sjson.MarshalPretty(value)
	datadirTestMust(t, err)
	datadirTestWrite(t, path, data)
}
func datadirTestDocument(t *testing.T, layout datadirTestLayout) map[string]any {
	t.Helper()
	value, err := serde.ParseValue(datadirTestRead(t, layout.locator))
	datadirTestMust(t, err)
	return value.(map[string]any)
}
func datadirTestSetup(t *testing.T) datadirTestLayout {
	t.Helper()
	base, err := filepath.EvalSymlinks(t.TempDir())
	datadirTestMust(t, err)
	l := datadirTestLayout{base: base, root: filepath.Join(base, "config/msime-client"), target: filepath.Join(base, "chosen-empty")}
	l.locator = filepath.Join(l.root, datadirOptions)
	datadirTestMust(t, os.MkdirAll(filepath.Join(l.root, "user"), 0700))
	datadirTestMust(t, os.Mkdir(l.target, 0700))
	datadirTestWrite(t, filepath.Join(l.root, "preferences.json"), []byte("synthetic-preferences"))
	datadirTestWrite(t, filepath.Join(l.root, "user/msime_user.db"), []byte("synthetic-dictionary"))
	datadirTestWrite(t, filepath.Join(l.root, "ai-provider.json"), []byte("synthetic-credential"))
	datadirTestJSON(t, l.locator, map[string]any{"resources": filepath.Join(base, "resources"), "user_data": filepath.Join(l.root, "user"), "cache": filepath.Join(l.root, "cache"), "preferences_directory": l.root, "dictionaries": []any{map[string]any{"path": filepath.Join(l.root, "user/msime_user.db")}}, "online_provider_socket": "/run/user/1000/msime-client/online.sock"})
	return l
}
func datadirTestPlan(t *testing.T, l datadirTestLayout, source, target string) *DataDirMovePlan {
	t.Helper()
	plan, err := DataDirPlanMove(source, source, target, l.root, []string{l.locator})
	datadirTestMust(t, err)
	return plan
}
func datadirTestRelocate(t *testing.T, l datadirTestLayout, source, target string) DataDirMoveOutcome {
	t.Helper()
	plan := datadirTestPlan(t, l, source, target)
	if plan == nil {
		return DataDirMoveOutcome{}
	}
	out, err := plan.Execute()
	datadirTestMust(t, err)
	return out
}
func datadirTestRefused(t *testing.T, l datadirTestLayout, source, target string, want error) {
	t.Helper()
	plan, err := DataDirPlanMove(source, source, target, l.root, []string{l.locator})
	if err == nil && plan != nil {
		_, err = plan.Execute()
	}
	if !errors.Is(err, want) {
		t.Fatalf("error = %v, want %v", err, want)
	}
}
func datadirTestUnexpectedHold(t *testing.T) func() (io.Closer, error) {
	return func() (io.Closer, error) { t.Fatal("unexpected hold"); return nil, nil }
}
func datadirTestUnexpectedRestart(t *testing.T) func() bool {
	return func() bool { t.Fatal("unexpected restart"); return false }
}

// 对应 Rust linux_data_directory_busy_hosts_fail_the_move_before_anything_is_copied_or_restarted。
func TestLinuxDataDirectoryBusyHostsFailTheMoveBeforeAnythingIsCopiedOrRestarted(t *testing.T) {
	l := datadirTestSetup(t)
	before := datadirTestRead(t, l.locator)
	_, _, err := DataDirMoveHoldingHosts(datadirTestPlan(t, l, l.root, l.target), func() (io.Closer, error) { return nil, DataDirBusy }, datadirTestUnexpectedRestart(t))
	if !errors.Is(err, DataDirBusy) || DataDirBusy.Code() != "data_directory_busy" {
		t.Fatal(err)
	}
	datadirTestEmpty(t, l.target)
	if !bytes.Equal(before, datadirTestRead(t, l.locator)) {
		t.Fatal("locator changed")
	}
	datadirTestBytes(t, filepath.Join(l.root, "user/msime_user.db"), "synthetic-dictionary")
	datadirTestExists(t, filepath.Join(l.root, "preferences.json"), true)
}

// 对应 Rust linux_data_directory_a_user_directory_that_cannot_be_held_is_reported_unavailable_before_anything_is_copied。
func TestLinuxDataDirectoryAUserDirectoryThatCannotBeHeldIsReportedUnavailableBeforeAnythingIsCopied(t *testing.T) {
	l := datadirTestSetup(t)
	before := datadirTestRead(t, l.locator)
	for _, user := range []string{"relative/user", filepath.Join(l.root, "preferences.json")} {
		_, _, err := DataDirMoveHoldingHosts(datadirTestPlan(t, l, l.root, l.target), func() (io.Closer, error) {
			return DataDirHoldHostsForMove(user, user, func(string, string, time.Duration) (io.Closer, error) {
				t.Fatal("unavailable path reached native")
				return nil, nil
			})
		}, datadirTestUnexpectedRestart(t))
		if !errors.Is(err, DataDirInvalidSource) {
			t.Fatal(err)
		}
	}
	if DataDirInvalidSource.Code() != "data_directory_unavailable" {
		t.Fatal("wrong code")
	}
	datadirTestEmpty(t, l.target)
	if !bytes.Equal(before, datadirTestRead(t, l.locator)) {
		t.Fatal("locator changed")
	}
	datadirTestExists(t, filepath.Join(l.root, "user/msime_user.db"), true)
}

// 对应 Rust linux_data_directory_a_missing_user_directory_needs_no_hold_and_a_relative_one_is_refused。
func TestLinuxDataDirectoryAMissingUserDirectoryNeedsNoHoldAndARelativeOneIsRefused(t *testing.T) {
	missing := filepath.Join(t.TempDir(), "user")
	held, err := datadirHoldWith(missing, 2*time.Second, datadirTestUnexpectedHold(t))
	datadirTestMust(t, err)
	if held != nil {
		t.Fatal("missing directory held")
	}
	datadirTestExists(t, missing, false)
	_, err = datadirHoldWith("relative/user", 2*time.Second, func() (io.Closer, error) { return nil, nil })
	if !errors.Is(err, DataDirInvalidSource) {
		t.Fatal(err)
	}
}

// 对应 Rust linux_data_directory_what_a_failed_cleanup_could_not_delete_goes_back_under_its_own_name。
func TestLinuxDataDirectoryWhatAFailedCleanupCouldNotDeleteGoesBackUnderItsOwnName(t *testing.T) {
	l := datadirTestSetup(t)
	trash := filepath.Join(l.root, datadirStagingPrefix+"trash")
	datadirTestMust(t, os.Mkdir(trash, 0700))
	datadirTestMust(t, os.Rename(filepath.Join(l.root, "user"), filepath.Join(trash, "user")))
	datadirTestMust(t, os.Remove(filepath.Join(l.root, "preferences.json")))
	datadirRestoreSurvivors(l.root, trash, []string{"preferences.json", "user"})
	datadirTestBytes(t, filepath.Join(l.root, "user/msime_user.db"), "synthetic-dictionary")
	datadirTestExists(t, filepath.Join(l.root, "preferences.json"), false)
	datadirTestExists(t, trash, false)
}

// 对应 Rust linux_data_directory_a_leftover_staging_directory_is_neither_moved_nor_in_the_way_of_moving_back。
func TestLinuxDataDirectoryALeftoverStagingDirectoryIsNeitherMovedNorInTheWayOfMovingBack(t *testing.T) {
	l := datadirTestSetup(t)
	leftover := filepath.Join(l.root, datadirStagingPrefix+"stale")
	datadirTestMust(t, os.Mkdir(leftover, 0700))
	datadirTestWrite(t, filepath.Join(leftover, "preferences.json"), []byte("stale"))
	datadirTestRelocate(t, l, l.root, l.target)
	names, err := os.ReadDir(l.target)
	datadirTestMust(t, err)
	for _, name := range names {
		if datadirStaging(name.Name()) {
			t.Fatal("staging copied")
		}
	}
	datadirTestExists(t, filepath.Join(leftover, "preferences.json"), true)
	out := datadirTestRelocate(t, l, l.target, l.root)
	if out.RetainedOldData {
		t.Fatal("old data retained")
	}
	datadirTestBytes(t, filepath.Join(l.root, "user/msime_user.db"), "synthetic-dictionary")
}

// 对应 Rust linux_data_directory_moving_onto_the_same_directory_holds_nothing。
func TestLinuxDataDirectoryMovingOntoTheSameDirectoryHoldsNothing(t *testing.T) {
	l := datadirTestSetup(t)
	plan := datadirTestPlan(t, l, l.root, l.root)
	if plan != nil {
		t.Fatal("same directory has plan")
	}
	out, restarted, err := DataDirMoveHoldingHosts(plan, datadirTestUnexpectedHold(t), datadirTestUnexpectedRestart(t))
	datadirTestMust(t, err)
	if out.RetainedOldData || !restarted {
		t.Fatal(out, restarted)
	}
}

// 对应 Rust linux_data_directory_moves_state_and_rebases_only_the_state_paths_of_the_fixed_locator。
func TestLinuxDataDirectoryMovesStateAndRebasesOnlyTheStatePathsOfTheFixedLocator(t *testing.T) {
	l := datadirTestSetup(t)
	out := datadirTestRelocate(t, l, l.root, l.target)
	if out.RetainedOldData {
		t.Fatal("retained old data")
	}
	datadirTestBytes(t, filepath.Join(l.target, "user/msime_user.db"), "synthetic-dictionary")
	datadirTestExists(t, filepath.Join(l.target, DataDirMarker), true)
	for _, name := range []string{"preferences.json", "user"} {
		datadirTestExists(t, filepath.Join(l.root, name), false)
	}
	datadirTestExists(t, l.locator, true)
	datadirTestExists(t, filepath.Join(l.root, "ai-provider.json"), true)
	for _, name := range []string{"ai-provider.json", datadirOptions} {
		datadirTestExists(t, filepath.Join(l.target, name), false)
	}
	d := datadirTestDocument(t, l)
	if d["preferences_directory"] != l.target || d["user_data"] != filepath.Join(l.target, "user") || d["dictionaries"].([]any)[0].(map[string]any)["path"] != filepath.Join(l.target, "user/msime_user.db") || d["online_provider_socket"] != "/run/user/1000/msime-client/online.sock" || d["resources"] == filepath.Join(l.target, "resources") {
		t.Fatal(d)
	}
}

// 对应 Rust linux_data_directory_moving_back_to_the_default_root_removes_the_owned_custom_directory。
func TestLinuxDataDirectoryMovingBackToTheDefaultRootRemovesTheOwnedCustomDirectory(t *testing.T) {
	l := datadirTestSetup(t)
	datadirTestRelocate(t, l, l.root, l.target)
	out := datadirTestRelocate(t, l, l.target, l.root)
	if out.RetainedOldData {
		t.Fatal("retained")
	}
	datadirTestExists(t, l.target, false)
	datadirTestBytes(t, filepath.Join(l.root, "preferences.json"), "synthetic-preferences")
	datadirTestExists(t, filepath.Join(l.root, DataDirMarker), false)
	if datadirTestDocument(t, l)["preferences_directory"] != l.root {
		t.Fatal("wrong locator")
	}
}

// 对应 Rust linux_data_directory_refuses_nonempty_nested_and_symlinked_targets_without_touching_anything。
func TestLinuxDataDirectoryRefusesNonemptyNestedAndSymlinkedTargetsWithoutTouchingAnything(t *testing.T) {
	l := datadirTestSetup(t)
	before := datadirTestRead(t, l.locator)
	datadirTestWrite(t, filepath.Join(l.target, "unrelated.txt"), []byte("keep"))
	datadirTestRefused(t, l, l.root, l.target, DataDirTargetNotEmpty)
	nested := filepath.Join(l.root, "user/nested")
	datadirTestMust(t, os.Mkdir(nested, 0700))
	datadirTestRefused(t, l, l.root, nested, DataDirInvalidTarget)
	link := filepath.Join(filepath.Dir(l.root), "linked-target")
	datadirTestMust(t, os.Symlink(l.target, link))
	datadirTestRefused(t, l, l.root, link, DataDirInvalidTarget)
	if !bytes.Equal(before, datadirTestRead(t, l.locator)) {
		t.Fatal("locator changed")
	}
	datadirTestExists(t, filepath.Join(l.root, "preferences.json"), true)
	datadirTestBytes(t, filepath.Join(l.target, "unrelated.txt"), "keep")
}

// 对应 Rust linux_data_directory_refuses_a_symlinked_marker_without_following_it。
func TestLinuxDataDirectoryRefusesASymlinkedMarkerWithoutFollowingIt(t *testing.T) {
	l := datadirTestSetup(t)
	outside := filepath.Join(l.base, "outside-marker")
	datadirTestWrite(t, outside, []byte("keep"))
	datadirTestMust(t, os.Symlink(outside, filepath.Join(l.target, DataDirMarker)))
	datadirTestRefused(t, l, l.root, l.target, DataDirInvalidTarget)
	datadirTestBytes(t, outside, "keep")
	datadirTestExists(t, filepath.Join(l.root, "preferences.json"), true)
}

// 对应 Rust linux_data_directory_refuses_a_symlinked_locator_without_replacing_it。
func TestLinuxDataDirectoryRefusesASymlinkedLocatorWithoutReplacingIt(t *testing.T) {
	l := datadirTestSetup(t)
	outside := filepath.Join(l.base, "outside-locator")
	datadirTestWrite(t, outside, datadirTestRead(t, l.locator))
	datadirTestMust(t, os.Remove(l.locator))
	datadirTestMust(t, os.Symlink(outside, l.locator))
	datadirTestRefused(t, l, l.root, l.target, DataDirPublish)
	info, err := os.Lstat(l.locator)
	datadirTestMust(t, err)
	if info.Mode()&os.ModeSymlink == 0 {
		t.Fatal("locator replaced")
	}
	if !bytes.Equal(datadirTestRead(t, outside), datadirTestRead(t, l.locator)) {
		t.Fatal("outside changed")
	}
	datadirTestExists(t, filepath.Join(l.root, "preferences.json"), true)
	datadirTestEmpty(t, l.target)
}

// 对应 Rust linux_data_directory_unreadable_locator_aborts_before_any_state_is_copied。
func TestLinuxDataDirectoryUnreadableLocatorAbortsBeforeAnyStateIsCopied(t *testing.T) {
	l := datadirTestSetup(t)
	datadirTestWrite(t, l.locator, []byte("not json"))
	datadirTestRefused(t, l, l.root, l.target, DataDirPublish)
	datadirTestEmpty(t, l.target)
	datadirTestExists(t, filepath.Join(l.root, "preferences.json"), true)
}

// 对应 Rust linux_data_directory_oversized_locator_aborts_before_any_state_is_copied。
func TestLinuxDataDirectoryOversizedLocatorAbortsBeforeAnyStateIsCopied(t *testing.T) {
	l := datadirTestSetup(t)
	datadirTestWrite(t, l.locator, bytes.Repeat([]byte{'x'}, datadirMaxOptions+1))
	datadirTestRefused(t, l, l.root, l.target, DataDirPublish)
	datadirTestEmpty(t, l.target)
}

// 对应 Rust linux_data_directory_unowned_custom_source_is_copied_but_never_deleted。
func TestLinuxDataDirectoryUnownedCustomSourceIsCopiedButNeverDeleted(t *testing.T) {
	l := datadirTestSetup(t)
	source := filepath.Join(filepath.Dir(l.root), "external-source")
	datadirTestMust(t, os.Mkdir(source, 0700))
	datadirTestWrite(t, filepath.Join(source, "preferences.json"), []byte("synthetic"))
	out := datadirTestRelocate(t, l, source, l.target)
	if !out.RetainedOldData {
		t.Fatal("unowned source removed")
	}
	datadirTestExists(t, filepath.Join(source, "preferences.json"), true)
	datadirTestExists(t, filepath.Join(l.target, "preferences.json"), true)
}

// 对应 Rust linux_data_directory_pinned_files_include_in_flight_credential_writes。
func TestLinuxDataDirectoryPinnedFilesIncludeInFlightCredentialWrites(t *testing.T) {
	if !datadirPinned("voice-provider.json.new") || !datadirPinned(datadirOptions) || datadirPinned("preferences.json") || datadirPinned("skins") {
		t.Fatal("wrong pinned files")
	}
}

// 对应 Rust linux_data_directory_atomic_write_at_stays_in_the_open_directory_after_its_path_is_replaced。
func TestLinuxDataDirectoryAtomicWriteAtStaysInTheOpenDirectoryAfterItsPathIsReplaced(t *testing.T) {
	root := t.TempDir()
	original, outside, moved := filepath.Join(root, "original"), filepath.Join(root, "outside"), filepath.Join(root, "moved")
	datadirTestMust(t, os.Mkdir(original, 0700))
	datadirTestMust(t, os.Mkdir(outside, 0700))
	directory, err := storage.OpenPrivateDirectory(original)
	datadirTestMust(t, err)
	defer directory.Close()
	datadirTestMust(t, os.Rename(original, moved))
	datadirTestMust(t, os.Symlink(outside, original))
	datadirTestMust(t, datadirAtomicWriteAt(directory, datadirOptions, []byte("synthetic-locator"), 0640))
	datadirTestBytes(t, filepath.Join(moved, datadirOptions), "synthetic-locator")
	info, err := os.Stat(filepath.Join(moved, datadirOptions))
	datadirTestMust(t, err)
	if info.Mode().Perm() != 0640 {
		t.Fatal(info.Mode())
	}
	datadirTestExists(t, filepath.Join(outside, datadirOptions), false)
}

// 对应 Rust linux_data_directory_copies_nested_directories_and_permissions_but_no_links_or_leases。
func TestLinuxDataDirectoryCopiesNestedDirectoriesAndPermissionsButNoLinksOrLeases(t *testing.T) {
	root := t.TempDir()
	source, destination := filepath.Join(root, "source"), filepath.Join(root, "destination")
	datadirTestMust(t, os.MkdirAll(filepath.Join(source, "nested"), 0700))
	datadirTestWrite(t, filepath.Join(source, "nested/file.txt"), []byte("synthetic"))
	datadirTestMust(t, os.Chmod(filepath.Join(source, "nested/file.txt"), 0640))
	datadirTestMust(t, os.Chmod(filepath.Join(source, "nested"), 0750))
	datadirTestWrite(t, filepath.Join(source, quiesce.LeaseName), []byte("1"))
	datadirTestMust(t, datadirCopyEntry(source, destination))
	datadirTestBytes(t, filepath.Join(destination, "nested/file.txt"), "synthetic")
	for name, mode := range map[string]os.FileMode{"nested/file.txt": 0640, "nested": 0750} {
		info, err := os.Stat(filepath.Join(destination, name))
		datadirTestMust(t, err)
		if info.Mode().Perm() != mode {
			t.Fatal(name, info.Mode())
		}
	}
	datadirTestExists(t, filepath.Join(destination, quiesce.LeaseName), false)
	datadirTestMust(t, os.Symlink(filepath.Join(source, "nested"), filepath.Join(source, "link")))
	if err := datadirCopyEntry(source, filepath.Join(root, "again")); err == nil {
		t.Fatal("symlink copied")
	}
}

// 对应 Rust linux_data_directory_status_and_move_read_the_runtime_options_and_report_the_result。
func TestLinuxDataDirectoryStatusAndMoveReadTheRuntimeOptionsAndReportTheResult(t *testing.T) {
	l := datadirTestSetup(t)
	document := datadirTestDocument(t, l)
	status, err := DataDirStatus(document, l.root)
	datadirTestMust(t, err)
	if status != (DataDirStatusResult{Path: l.root, IsDefault: true}) {
		t.Fatal(status)
	}
	status, err = DataDirStatus(document, l.target)
	datadirTestMust(t, err)
	if status.IsDefault {
		t.Fatal(status)
	}
	_, err = DataDirStatus(map[string]any{"preferences_directory": "relative"}, l.root)
	if !errors.Is(err, DataDirInvalidSource) {
		t.Fatal(err)
	}
	unreachable := func(string, string) (io.Closer, error) { t.Fatal("unexpected hold"); return nil, nil }
	_, err = DataDirMove(map[string]any{"preferences_directory": l.root}, l.locator, l.target, l.root, unreachable, datadirTestUnexpectedRestart(t))
	if !errors.Is(err, DataDirInvalidSource) {
		t.Fatal(err)
	}
	_, err = DataDirMove(document, l.locator, "relative", l.root, unreachable, datadirTestUnexpectedRestart(t))
	if !errors.Is(err, DataDirInvalidTarget) {
		t.Fatal(err)
	}
	var held [][2]string
	moved, err := DataDirMove(document, l.locator, l.target, l.root, func(user, dictionaries string) (io.Closer, error) {
		held = append(held, [2]string{user, dictionaries})
		return nil, nil
	}, func() bool { return false })
	datadirTestMust(t, err)
	user := filepath.Join(l.root, "user")
	if !reflect.DeepEqual(held, [][2]string{{user, user}}) {
		t.Fatal(held)
	}
	if moved != (DataDirMoveResult{Path: l.target, IsDefault: false, RetainedOldData: false, InputMethodRestarted: false}) {
		t.Fatal(moved)
	}
	if datadirTestDocument(t, l)["user_data"] != filepath.Join(l.target, "user") {
		t.Fatal("locator not rebased")
	}
}

func TestLinuxDataDirectoryPublicationFailureRestoresEarlierLocatorBytesAndRemovesPlacedState(t *testing.T) {
	l := datadirTestSetup(t)
	before := datadirTestRead(t, l.locator)
	second := filepath.Join(l.base, "second-locator.json")
	datadirTestWrite(t, second, before)
	plan, err := DataDirPlanMove(l.root, l.root, l.target, l.root, []string{l.locator, second})
	datadirTestMust(t, err)
	// 规划后第二个定位器变成目录，第一份已发布时才遇到失败，必须回滚原始字节和已放置的状态。
	datadirTestMust(t, os.Remove(second))
	datadirTestMust(t, os.Mkdir(second, 0700))
	_, err = plan.Execute()
	if !errors.Is(err, DataDirPublish) {
		t.Fatal(err)
	}
	if !bytes.Equal(before, datadirTestRead(t, l.locator)) {
		t.Fatal("earlier locator bytes not restored")
	}
	datadirTestEmpty(t, l.target)
	datadirTestBytes(t, filepath.Join(l.root, "preferences.json"), "synthetic-preferences")
	datadirTestBytes(t, filepath.Join(l.root, "user/msime_user.db"), "synthetic-dictionary")
}

func TestLinuxDataDirectoryFailedCopyLeavesNoMarkerOrStagedState(t *testing.T) {
	l := datadirTestSetup(t)
	before := datadirTestRead(t, l.locator)
	datadirTestMust(t, os.Symlink(filepath.Join(l.root, "preferences.json"), filepath.Join(l.root, "unsafe-link")))
	_, err := datadirTestPlan(t, l, l.root, l.target).Execute()
	if !errors.Is(err, DataDirCopy) {
		t.Fatal(err)
	}
	datadirTestEmpty(t, l.target)
	if !bytes.Equal(before, datadirTestRead(t, l.locator)) {
		t.Fatal("locator changed before copy completed")
	}
	datadirTestExists(t, filepath.Join(l.root, "preferences.json"), true)
}

func TestLinuxDataDirectoryEntriesRejectSymlinkBeforeParentComponent(t *testing.T) {
	l := datadirTestSetup(t)
	other := filepath.Join(l.base, "other")
	datadirTestMust(t, os.Mkdir(other, 0700))
	datadirTestMust(t, os.Symlink(other, filepath.Join(l.base, "link")))
	// Rust 的 Path::parent 保留 link/..；先清理路径会漏掉必须拒绝的链接祖先。
	path := l.base + "/link/../config/msime-client/runtime-options.json"
	before := datadirTestRead(t, l.locator)
	_, err := datadirReadLocator(path, l.root, l.root, l.target)
	if !errors.Is(err, DataDirPublish) {
		t.Errorf("linked locator ancestor accepted: %v", err)
	}
	if err := datadirAtomicWrite(path, []byte("must-not-publish")); err == nil {
		t.Error("write accepted linked ancestor")
	}
	if !bytes.Equal(before, datadirTestRead(t, l.locator)) {
		t.Error("locator changed")
	}
	if err := datadirCopyEntry(l.base+"/link/../config/msime-client/preferences.json", filepath.Join(l.target, "copied")); err == nil {
		t.Error("copy accepted linked source ancestor")
	}
	if err := datadirCopyEntry(filepath.Join(l.root, "preferences.json"), l.base+"/link/../chosen-empty/copied-target"); err == nil {
		t.Error("copy accepted linked destination ancestor")
	}
}

func TestLinuxDataDirectoryTargetErrorsFollowDirectoryIterationOrder(t *testing.T) {
	l := datadirTestSetup(t)
	datadirTestWrite(t, filepath.Join(l.target, "z-unrelated"), []byte("keep"))
	datadirTestMust(t, os.Symlink(l.locator, filepath.Join(l.target, "a-link")))
	directory, err := os.Open(l.target)
	datadirTestMust(t, err)
	defer directory.Close()
	entries, err := directory.ReadDir(-1)
	datadirTestMust(t, err)
	var want error
	for _, entry := range entries {
		if entry.Type()&os.ModeSymlink != 0 {
			want = DataDirInvalidTarget
		}
		break
	}
	empty, got := datadirTargetEmpty(l.target, l.root)
	if empty || !errors.Is(got, want) {
		t.Fatalf("directory first entry %q: empty=%v error=%v, want %v", entries[0].Name(), empty, got, want)
	}
}

func datadirTestHasLease(t *testing.T, user string) bool {
	t.Helper()
	names, err := os.ReadDir(user)
	datadirTestMust(t, err)
	for _, name := range names {
		if quiesce.IsLeaseFile(name.Name()) && name.Name() != quiesce.LeaseLockName {
			return true
		}
	}
	return false
}
func datadirTestNoStaging(t *testing.T, path string) {
	t.Helper()
	names, err := os.ReadDir(path)
	datadirTestMust(t, err)
	for _, name := range names {
		if strings.HasPrefix(name.Name(), datadirStagingPrefix) {
			t.Fatal("staging leftover", name.Name())
		}
	}
}
