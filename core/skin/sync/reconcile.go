package sync

import (
	"context"
	"errors"
	"io/fs"
	"maps"
	"os"
	"slices"
	"strings"
	"uuid"

	"msime/core/account"
	"msime/core/base/storage"
	"msime/core/skin/catalog"
	"msime/core/skin/editor"
	"msime/core/skin/folder"
)

const (
	publicationKept = "candidate_skin_public_kept"
	libraryLimit    = "candidate_skin_library_limit"
)

type SyncSkip struct {
	PackageID string `json:"package_id"`
	Code      string `json:"code"`
}

type SyncReport struct {
	Uploaded     []string   `json:"uploaded"`
	Downloaded   []string   `json:"downloaded"`
	DeletedLocal []string   `json:"deleted_local"`
	DeletedCloud []string   `json:"deleted_cloud"`
	Skipped      []SyncSkip `json:"skipped"`
	Stopped      *string    `json:"stopped"`
}

// NativeDrafts 用于兼容 Go 解码器尚不支持的 JPEG。每次只检查或安装当前包。
type NativeDrafts struct {
	Check   func(editor.Draft) error
	Install func(editor.Draft) error
}

type syncLibrary interface {
	UserID() string
	WithCurrentLogin(func() error) error
	List(context.Context) ([]account.CandidateSkinLibraryEntry, error)
	Detail(context.Context, uuid.UUID) (account.CandidateSkinItem, error)
	Publish(context.Context, uuid.UUID, account.CandidateSkinContent, account.CandidateSkinVisibility, *string) (account.CandidateSkinItem, error)
	Replace(context.Context, uuid.UUID, account.CandidateSkinContent) (account.CandidateSkinItem, error)
	Download(context.Context, uuid.UUID) (account.CandidateSkinPackage, error)
	Unpublish(context.Context, uuid.UUID) error
}

// Reconcile 以本机包、云端库和上次同步摘要为输入，更新两端及同步状态。
func Reconcile(ctx context.Context, root string, session *account.Session, native NativeDrafts) (SyncReport, error) {
	return reconcile(ctx, root, native, func() (syncLibrary, error) {
		return session.CandidateSkinLibrary(ctx)
	})
}

func reconcile(ctx context.Context, root string, native NativeDrafts, login func() (syncLibrary, error)) (SyncReport, error) {
	report := SyncReport{
		Uploaded: []string{}, Downloaded: []string{}, DeletedLocal: []string{},
		DeletedCloud: []string{}, Skipped: []SyncSkip{},
	}
	err := withPublicationState(StatePath(root), func(state *publicationState, save func() error) error {
		if storage.RejectSymlink(root) != nil {
			return account.Storage
		}
		library, err := login()
		if err != nil {
			return err
		}
		state.bindUser(library.UserID())
		rows, err := library.List(ctx)
		if err != nil {
			return err
		}
		local, err := localPackages(root, len(state.Packages) != 0)
		if err != nil {
			return err
		}
		run := syncRun{ctx: ctx, root: root, library: library, native: native,
			state: state, save: save, report: &report, owned: make(map[string]bool, len(rows))}
		// 服务端按新到旧排序。保留每个包最先出现的行，同时识别由自己发布的其他行。
		newest := make(map[string]account.CandidateSkinLibraryEntry, len(rows))
		for _, row := range rows {
			run.owned[row.ID] = true
			if _, exists := newest[row.PackageID]; !exists {
				newest[row.PackageID] = row
			}
		}
		ids := make(map[string]struct{}, len(local)+len(newest))
		addPackageIDs(ids, local)
		addPackageIDs(ids, newest)
		addPackageIDs(ids, state.Packages)
		addPackageIDs(ids, state.Installed)
		for _, id := range slices.Sorted(maps.Keys(ids)) {
			if err := run.reconcilePackage(id, local[id], newest[id]); err != nil {
				return err
			}
		}
		return run.localEffect(save)
	})
	return report, err
}

func addPackageIDs[T any](ids map[string]struct{}, packages map[string]T) {
	for id := range packages {
		ids[id] = struct{}{}
	}
}

func localPackages(root string, hadSyncedPackages bool) (map[string]bool, error) {
	entries, err := os.ReadDir(root)
	if err != nil && (!errors.Is(err, fs.ErrNotExist) || hadSyncedPackages) {
		// 已同步过的根目录消失可能意味着磁盘卸载，不能当作用户删空了目录。
		return nil, account.Storage
	}
	local := make(map[string]bool, len(entries))
	for _, entry := range entries {
		if entry.IsDir() && catalog.IsExternalID(entry.Name()) {
			local[entry.Name()] = true
		}
	}
	return local, nil
}

type syncRun struct {
	ctx     context.Context
	root    string
	library syncLibrary
	native  NativeDrafts
	state   *publicationState
	save    func() error
	report  *SyncReport
	owned   map[string]bool
}

func (run *syncRun) localEffect(effect func() error) error {
	if run.ctx.Err() != nil {
		return account.Cancelled
	}
	return run.library.WithCurrentLogin(effect)
}

func (run *syncRun) record(id, cloudID, cloudDigest, localDigest string) {
	run.state.Packages[id] = syncedPublication{CloudID: cloudID, CloudDigest: cloudDigest, LocalDigest: localDigest}
	// 逐包保存已完成的副作用，最终保存会报告写入失败。
	_ = run.save()
}

func (run *syncRun) forget(id string) {
	delete(run.state.Packages, id)
	_ = run.save()
}

func (run *syncRun) skip(id, code string) {
	run.report.Skipped = append(run.report.Skipped, SyncSkip{PackageID: id, Code: code})
}

func (run *syncRun) skipPackage(id string, err error) {
	var failure *editor.Failure
	if errors.As(err, &failure) {
		run.skip(id, failure.Code)
	} else if errors.Is(err, editor.ErrNeedsNative) {
		run.skip(id, "candidate_skin_image_invalid")
	} else {
		run.skip(id, ErrorStorage)
	}
}

type syncRequest uint8

const (
	syncReadOrDelete syncRequest = iota
	syncCreate
	syncReplace
)

func (run *syncRun) remoteFailure(id string, err error, request syncRequest) error {
	if run.ctx.Err() != nil || errors.Is(err, account.Cancelled) {
		return account.Cancelled
	}
	if errors.Is(err, account.Unauthorized) {
		return err
	}
	switch {
	case errors.Is(err, account.RateLimited) && request != syncReadOrDelete:
		code := account.RateLimited.Code()
		run.report.Stopped = &code
	case errors.Is(err, account.Conflict) && request == syncCreate:
		code := libraryLimit
		run.report.Stopped = &code
	default:
		var failure account.Error
		if !errors.As(err, &failure) {
			failure = account.Unavailable
		}
		run.skip(id, failure.Code())
	}
	return nil
}

func (run *syncRun) reconcilePackage(id string, present bool, row account.CandidateSkinLibraryEntry) error {
	if err := run.localEffect(func() error { return nil }); err != nil {
		return err
	}
	inLibrary := row.ID != ""
	saved, recorded := run.state.Packages[id]
	recorded = recorded && (!inLibrary || saved.CloudID == row.ID)
	if !present {
		delete(run.state.Installed, id)
		switch {
		case !inLibrary:
			delete(run.state.Packages, id)
			return nil
		case !recorded || row.RequestSHA256 != saved.CloudDigest:
			return run.download(id, row)
		case row.Visibility == "public":
			run.skip(id, publicationKept)
			return nil
		default:
			return run.deleteCloud(id, row)
		}
	}
	if installed := run.state.Installed[id]; !recorded && installed != "" && !run.owned[installed] {
		return nil
	}
	pack, err := editor.PackPackage(run.root, id, true, run.native.Check)
	if err != nil {
		run.skipPackage(id, err)
		return nil
	}
	digest, err := candidateRequestDigest("", "", pack.Manifest, pack.Files)
	if err != nil {
		run.skipPackage(id, err)
		return nil
	}
	switch {
	case !inLibrary && recorded && digest == saved.LocalDigest:
		return run.deleteLocal(id)
	case !inLibrary:
		return run.upload(id, pack, digest, row, false)
	case !recorded:
		return run.upload(id, pack, digest, row, true)
	case digest != saved.LocalDigest:
		return run.upload(id, pack, digest, row, false)
	case row.RequestSHA256 != saved.CloudDigest:
		return run.download(id, row)
	default:
		return nil
	}
}

func (run *syncRun) upload(id string, pack editor.PackedPackage, digest string, row account.CandidateSkinLibraryEntry, compare bool) error {
	if run.report.Stopped != nil && !compare {
		return nil
	}
	content := account.CandidateSkinContent{
		Name: pack.SuggestedName, Description: pack.SuggestedDescription, Manifest: pack.Manifest, Files: pack.Files,
	}
	var cloudID uuid.UUID
	existing := row.ID != ""
	if existing {
		var err error
		cloudID, err = uuid.Parse(row.ID)
		if err != nil {
			return run.remoteFailure(id, account.Unavailable, syncReadOrDelete)
		}
		item, err := run.library.Detail(run.ctx, cloudID)
		if err != nil {
			return run.remoteFailure(id, err, syncReadOrDelete)
		}
		content.Name, content.Description = item.Name, item.Description
	}
	requestDigest, err := candidateRequestDigest(content.Name, content.Description, content.Manifest, content.Files)
	if err != nil {
		run.skipPackage(id, err)
		return nil
	}
	if compare && requestDigest == row.RequestSHA256 {
		return run.localEffect(func() error {
			run.record(id, row.ID, requestDigest, digest)
			return nil
		})
	}
	if run.report.Stopped != nil {
		return nil
	}
	if existing && row.Visibility == "public" {
		assets := pack.License.Assets
		if assets == nil || strings.TrimSpace(*assets) == "" {
			run.skip(id, "candidate_skin_license_required")
			return nil
		}
	}
	var item account.CandidateSkinItem
	if existing {
		item, err = run.library.Replace(run.ctx, cloudID, content)
		if err != nil {
			return run.remoteFailure(id, err, syncReplace)
		}
	} else {
		item, err = run.library.Publish(run.ctx, uuid.New(), content, "private", nil)
		if err != nil {
			return run.remoteFailure(id, err, syncCreate)
		}
	}
	return run.localEffect(func() error {
		run.record(id, item.ID, requestDigest, digest)
		run.report.Uploaded = append(run.report.Uploaded, id)
		return nil
	})
}

func (run *syncRun) download(id string, row account.CandidateSkinLibraryEntry) error {
	cloudID, err := uuid.Parse(row.ID)
	if err != nil {
		return run.remoteFailure(id, account.Unavailable, syncReadOrDelete)
	}
	pack, err := run.library.Download(run.ctx, cloudID)
	if err != nil {
		return run.remoteFailure(id, err, syncReadOrDelete)
	}
	if pack.PackageID != id {
		run.skip(id, ErrorPackage)
		return nil
	}
	draft := editor.Draft{ID: pack.PackageID, Manifest: pack.Manifest, Files: pack.Files}
	digest, err := candidateRequestDigest("", "", draft.Manifest, draft.Files)
	if err != nil {
		run.skipPackage(id, err)
		return nil
	}
	return run.localEffect(func() error {
		_, err := draft.Install(run.root, true)
		if errors.Is(err, editor.ErrNeedsNative) && run.native.Install != nil {
			err = folder.WithWriteLock(func() error { return run.native.Install(draft) })
		}
		if err != nil {
			run.skipPackage(id, err)
			return nil
		}
		delete(run.state.Installed, id)
		run.record(id, row.ID, row.RequestSHA256, digest)
		run.report.Downloaded = append(run.report.Downloaded, id)
		return nil
	})
}

func (run *syncRun) deleteLocal(id string) error {
	return run.localEffect(func() error {
		if err := removePackage(run.root, id); err != nil {
			run.skip(id, ErrorStorage)
			return nil
		}
		run.forget(id)
		run.report.DeletedLocal = append(run.report.DeletedLocal, id)
		return nil
	})
}

func (run *syncRun) deleteCloud(id string, row account.CandidateSkinLibraryEntry) error {
	cloudID, err := uuid.Parse(row.ID)
	if err != nil {
		return run.remoteFailure(id, account.Unavailable, syncReadOrDelete)
	}
	if err := run.library.Unpublish(run.ctx, cloudID); err != nil && !errors.Is(err, account.NotFound) {
		return run.remoteFailure(id, err, syncReadOrDelete)
	}
	return run.localEffect(func() error {
		run.forget(id)
		run.report.DeletedCloud = append(run.report.DeletedCloud, id)
		return nil
	})
}
