package snapshot

import (
	"errors"
	"fmt"
	"path/filepath"
	"strings"
	"uuid"

	"msime/core/base/storage"
)

const activationBackupPrefix = ".msime-snapshot-old-"
const dictionaryAccessLockName = ".msime-dictionary-access.lock"

// ActivationRoot 保存调用方已规范化的路径和对应的目录。Unix 上活动用户
// 和词库目录必须取自当前 Engine 维护租约。
type ActivationRoot struct {
	Path      string
	Directory *storage.Directory
}

// ActivationRoots 描述要切换的三处目录，以及在其中需要保护的资源目录。
type ActivationRoots struct {
	UserData     ActivationRoot
	Cache        ActivationRoot
	Dictionaries ActivationRoot
	Resources    string
}

func (roots ActivationRoots) ordered() [3]ActivationRoot {
	return [3]ActivationRoot{roots.UserData, roots.Cache, roots.Dictionaries}
}

// PublishActivation 在调用方持有独占维护租约、Engine 已关闭词库连接时
// 切换三处目录的内容。目录自身和租约锁文件留在原处，回执最后换入。
// 调用方保有传入的目录，不在此处关闭。
func PublishActivation(active, staged ActivationRoots) (err error) {
	current, replacement := active.ordered(), staged.ordered()
	if err := checkActivationRoots(current, replacement, active.Resources, staged.Resources); err != nil {
		return err
	}
	tx := activationTransaction{backupName: activationBackupPrefix + uuid.New().String()}
	defer func() { err = errors.Join(err, tx.finish()) }()
	for _, root := range current {
		if err := tx.backup(root.Directory); err != nil {
			return fmt.Errorf("snapshot activation backup: %w", err)
		}
	}
	for index, root := range current {
		protected := activationProtected(root.Path, current, active.Resources)
		incoming := replacement[index]
		if err := tx.moveEntries(root.Directory, tx.backups[index].directory, protected, nil, false); err != nil {
			return fmt.Errorf("snapshot activation move out: %w", err)
		}
		if err := tx.moveEntries(incoming.Directory, root.Directory, activationProtected(incoming.Path, replacement, staged.Resources), protected, index == 0); err != nil {
			return fmt.Errorf("snapshot activation move in: %w", err)
		}
	}
	if tx.hasReceipt {
		if err := tx.move(replacement[0].Directory, current[0].Directory, activationReceiptName); err != nil {
			return fmt.Errorf("snapshot activation receipt: %w", err)
		}
	}
	tx.committed = true
	return nil
}

func checkActivationRoots(active, staged [3]ActivationRoot, resources, stagedResources string) error {
	for _, roots := range [][3]ActivationRoot{active, staged} {
		for index, root := range roots {
			if root.Directory == nil || !filepath.IsAbs(root.Path) {
				return errors.New("invalid snapshot activation directory")
			}
			for _, earlier := range roots[:index] {
				if activationRelative(root.Path, earlier.Path) == "." {
					return errors.New("duplicate snapshot activation directory")
				}
			}
		}
	}
	for _, root := range active {
		for _, incoming := range staged {
			if activationRelative(root.Path, incoming.Path) != "" || activationRelative(incoming.Path, root.Path) != "" {
				return errors.New("snapshot activation directories overlap")
			}
		}
	}
	for _, paths := range []struct {
		roots     [3]ActivationRoot
		resources string
	}{{active, resources}, {staged, stagedResources}} {
		if !filepath.IsAbs(paths.resources) {
			return errors.New("invalid snapshot activation resources")
		}
		for _, root := range paths.roots {
			if activationRelative(paths.resources, root.Path) != "" {
				return errors.New("snapshot activation directory overlaps resources")
			}
		}
	}
	return nil
}

// activationRelative 返回位于 base 内的 path 的相对路径，同一个目录返回 "."。
func activationRelative(base, path string) string {
	relative, err := filepath.Rel(base, path)
	if err != nil || relative == ".." || strings.HasPrefix(relative, ".."+string(filepath.Separator)) {
		return ""
	}
	return relative
}

type activationMove struct {
	from, to *storage.Directory
	name     string
}

type activationBackup struct {
	parent    *storage.Directory
	directory *storage.Directory
}

type activationTransaction struct {
	backupName string
	backups    []activationBackup
	moves      []activationMove
	hasReceipt bool
	committed  bool
}

func (tx *activationTransaction) backup(parent *storage.Directory) error {
	if err := parent.CreateDirectory(tx.backupName); err != nil {
		return err
	}
	directory, err := parent.OpenDirectory(tx.backupName)
	if err != nil {
		_ = parent.RemoveDirectory(tx.backupName)
		return err
	}
	tx.backups = append(tx.backups, activationBackup{parent: parent, directory: directory})
	return nil
}

func (tx *activationTransaction) move(from, to *storage.Directory, name string) error {
	if err := storage.Rename(from, name, to, name); err != nil {
		return err
	}
	tx.moves = append(tx.moves, activationMove{from: from, to: to, name: name})
	return nil
}

func activationProtected(base string, roots [3]ActivationRoot, resources string) map[string]struct{} {
	protected := make(map[string]struct{})
	for _, path := range []string{roots[0].Path, roots[1].Path, roots[2].Path, resources} {
		relative := activationRelative(base, path)
		if relative != "" && relative != "." {
			name, _, _ := strings.Cut(relative, string(filepath.Separator))
			protected[name] = struct{}{}
		}
	}
	return protected
}

func (tx *activationTransaction) moveEntries(from, to *storage.Directory, keep, occupied map[string]struct{}, deferReceipt bool) error {
	names, err := from.ReadNames()
	if err != nil {
		return err
	}
	for _, name := range names {
		if _, protected := keep[name]; protected || name == dictionaryAccessLockName || strings.HasPrefix(name, activationBackupPrefix) {
			continue
		}
		if _, collision := occupied[name]; collision {
			return errors.New("incoming snapshot entry overlaps a protected directory")
		}
		if deferReceipt && name == activationReceiptName {
			tx.hasReceipt = true
			continue
		}
		if err := tx.move(from, to, name); err != nil {
			return err
		}
	}
	return nil
}

func (tx *activationTransaction) finish() error {
	var rollbackErr error
	if !tx.committed {
		for index := len(tx.moves) - 1; index >= 0; index-- {
			move := tx.moves[index]
			if err := storage.Rename(move.to, move.name, move.from, move.name); err != nil && rollbackErr == nil {
				rollbackErr = fmt.Errorf("snapshot activation rollback: %w", err)
			}
		}
	}
	for _, backup := range tx.backups {
		if tx.committed {
			if names, err := backup.directory.ReadNames(); err == nil {
				for _, name := range names {
					_ = backup.directory.RemoveTree(name)
				}
			}
		}
		_ = backup.directory.Close()
		// 只删空目录。回滚失败的旧数据或换名后占用原路径的内容都保留。
		_ = backup.parent.RemoveDirectory(tx.backupName)
	}
	return rollbackErr
}
