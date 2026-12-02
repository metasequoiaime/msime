package svc

import (
	"context"
	"encoding/json"
	"path/filepath"
	"strings"
	"sync"
	"time"
	"uuid"

	"msime/core/account"
	"msime/core/base/pathtrust"
	"msime/core/base/serde"
	"msime/core/base/sjson"
	"msime/core/base/storage"
	"msime/core/base/text"
	"msime/core/dictionary/snapshot"
)

const (
	cloudSnapshotRetryInterval = time.Minute
	cloudSnapshotPreviewPrefix = ".msime-preview-"
)

type cloudSnapshotLocation struct {
	directory     string
	accountDir    string
	userData      string
	dictionaries  string
	queue         string
	engineStaging string
}

type cloudSnapshotPreview struct {
	token        uuid.UUID
	accountDir   string
	queue        string
	path         string
	identity     account.SessionIdentity
	metadata     snapshot.Metadata
	localVersion string
}

type cloudSnapshotApplications struct {
	mu           sync.Mutex
	closed       bool
	previews     map[string]cloudSnapshotPreview
	lastAttempts map[string]time.Time
	swept        map[string]bool
}

func newCloudSnapshotApplications() *cloudSnapshotApplications {
	return &cloudSnapshotApplications{
		previews:     make(map[string]cloudSnapshotPreview),
		lastAttempts: make(map[string]time.Time),
		swept:        make(map[string]bool),
	}
}

func (a *cloudSnapshotApplications) call(r *Request, d *Deps, call cloudDictionaryCall, operation string) []byte {
	if call.SnapshotDir == nil || len(call.Options) == 0 {
		return Err("invalid_cloud_dictionary", nil)
	}
	var token uuid.UUID
	if operation == "snapshot_enqueue" {
		var action struct {
			_         serde.Serde `serde:"SnapshotEnqueue,deny_unknown_fields"`
			Operation string      `serde:"operation"`
			Token     string      `serde:"token"`
		}
		if serde.Parse(call.Action, &action) != nil || !text.IsBoundedASCIIIdentifier(action.Token, 96) {
			return Err("invalid_cloud_dictionary", nil)
		}
		var err error
		token, err = uuid.Parse(action.Token)
		if err != nil {
			return Err("snapshot_invalid", nil)
		}
	}
	var options struct {
		UserData     string `json:"user_data"`
		Dictionaries string `json:"dictionaries"`
	}
	if sjson.Unmarshal(call.Options, &options) != nil || !pathtrust.IsAbs(options.UserData) {
		return Err("snapshot_unavailable", nil)
	}
	parent, ok := pathtrust.Parent(options.UserData)
	if !ok || !pathtrust.IsAbs(parent) {
		return Err("snapshot_unavailable", nil)
	}
	location := cloudSnapshotLocation{
		directory:     filepath.Clean(*call.SnapshotDir),
		userData:      options.UserData,
		dictionaries:  options.Dictionaries,
		queue:         pathtrust.Join(parent, "dictionary-snapshots"),
		engineStaging: pathtrust.Join(parent, "dictionary-snapshot-staging"),
		accountDir:    filepath.Clean(*call.SnapshotDir),
	}
	accountDirectory := location.directory
	if call.Directory != nil {
		accountDirectory = filepath.Clean(*call.Directory)
	}
	location.accountDir = accountDirectory
	if d.SnapshotProcessor == nil && operation == "snapshot_status" {
		return a.stateOnly(r, nil, location, operation)
	}
	session, closeSession, err := call.openSession(r.Ctx, d)
	if err != nil {
		return Err(accountCloudDictionaryCode(err), nil)
	}
	defer closeSession()
	if d.SnapshotProcessor == nil && operation == "snapshot_cancel" {
		return a.stateOnly(r, session, location, operation)
	}
	if operation != "snapshot_enqueue" {
		a.discardObsolete(r.Ctx, location.directory, accountDirectory, session)
	}
	switch operation {
	case "snapshot_preview":
		return a.preview(r, d, session, call, location)
	case "snapshot_enqueue":
		return a.enqueue(r, d, session, call, location, token)
	case "snapshot_cancel":
		var queueErr error
		if err := session.WithLockedCurrentIdentity(r.Ctx, func(current *account.SessionIdentity) error {
			if current == nil {
				return account.Unauthorized
			}
			a.discard(location.directory, accountDirectory, location.queue)
			_, queueErr = snapshot.Cancel(location.queue, current.UserID)
			return nil
		}); err != nil {
			return Err(accountCloudDictionaryCode(err), nil)
		}
		if queueErr != nil {
			return Err(snapshotQueueErrorCode(queueErr), nil)
		}
		state, code := cloudSnapshotQueueState(d, call.Options, location.queue, false)
		return cloudSnapshotQueueAnswer(state, code)
	default:
		state, code := cloudSnapshotQueueState(d, call.Options, location.queue, false)
		if code != "" {
			return Err(code, nil)
		}
		if user, _ := session.Status(); user != nil && cloudSnapshotActiveFor(state, user.ID) &&
			a.tryProcess(location.queue, cloudSnapshotNow(d), false) {
			processCloudSnapshotQueue(r, d, session, call.Options, location, user.ID)
		}
		state, code = cloudSnapshotQueueState(d, call.Options, location.queue, true)
		return cloudSnapshotQueueAnswer(state, code)
	}
}

// stateOnly 处理不需要本地 Engine 的快照状态查询和取消。队列处理、预览和入列仍由带 Engine 的路径负责。
func (a *cloudSnapshotApplications) stateOnly(r *Request, session *account.Session, location cloudSnapshotLocation, operation string) []byte {
	if operation == "snapshot_cancel" {
		if session == nil {
			return Err(account.Unavailable.Code(), nil)
		}
		a.discard(location.directory, location.accountDir, location.queue)
		var queueErr error
		if err := session.WithLockedCurrentIdentity(r.Ctx, func(current *account.SessionIdentity) error {
			if current == nil {
				return account.Unauthorized
			}
			_, queueErr = snapshot.Cancel(location.queue, current.UserID)
			return nil
		}); err != nil {
			return Err(accountCloudDictionaryCode(err), nil)
		}
		if queueErr != nil {
			return Err(snapshotQueueErrorCode(queueErr), nil)
		}
	}
	state, err := snapshot.Read(location.queue)
	if err != nil {
		return Err(snapshotQueueErrorCode(err), nil)
	}
	return cloudSnapshotQueueAnswer(state, "")
}

func (a *cloudSnapshotApplications) preview(r *Request, d *Deps, session *account.Session, call cloudDictionaryCall, location cloudSnapshotLocation) []byte {
	state, code := cloudSnapshotQueueState(d, call.Options, location.queue, false)
	if code != "" {
		return Err(code, nil)
	}
	if state.LocalVersion == nil {
		return Err("snapshot_unavailable", nil)
	}
	if ok, err := storage.CreateDirectoryAndCheck(*call.SnapshotDir); err != nil || !ok {
		return Err("snapshot_unavailable", nil)
	}
	a.cleanOrphanPreviews(location.directory, *call.SnapshotDir, cloudSnapshotNow(d))
	profile, err := session.Profile(r.Ctx)
	if err != nil {
		return Err(accountCloudDictionaryCode(err), nil)
	}
	var identity account.SessionIdentity
	if err := session.WithCurrentIdentity(func(current *account.SessionIdentity) error {
		if current == nil || current.UserID != profile.User.ID || current.SessionID == uuid.Nil() {
			return account.Cancelled
		}
		identity = *current
		return nil
	}); err != nil {
		return Err(accountCloudDictionaryCode(err), nil)
	}

	token := uuid.NewV4()
	path := pathtrust.Join(*call.SnapshotDir, cloudSnapshotPreviewPrefix+token.String()+".ndjson")
	metadata, err := session.ExportCloudDictionarySnapshot(r.Ctx, *call.SnapshotDir, path)
	if err != nil {
		return Err(accountCloudDictionaryCode(err), nil)
	}
	pending := cloudSnapshotPreview{
		token: token, accountDir: location.accountDir, queue: location.queue, path: path,
		identity: identity, metadata: metadata, localVersion: *state.LocalVersion,
	}
	err = session.WithLockedCurrentIdentity(r.Ctx, func(current *account.SessionIdentity) error {
		if !pending.sameLogin(current) {
			return account.Cancelled
		}
		return a.publish(location.directory, pending)
	})
	if err != nil {
		_ = storage.RemovePrivateFile(path)
		return Err(accountCloudDictionaryCode(err), nil)
	}
	return OK(map[string]any{"previewToken": token.String(), "snapshot": cloudDictionaryPublicSnapshot(metadata)})
}

func (a *cloudSnapshotApplications) enqueue(r *Request, d *Deps, session *account.Session, call cloudDictionaryCall, location cloudSnapshotLocation, token uuid.UUID) []byte {
	pending, ok := a.take(location.directory, location.accountDir, location.queue, token)
	if !ok {
		return Err("snapshot_invalid", nil)
	}
	defer storage.RemovePrivateFile(pending.path)
	if err := session.WithCurrentIdentity(pending.checkLogin); err != nil {
		return Err(accountCloudDictionaryCode(err), nil)
	}
	profile, err := session.Profile(r.Ctx)
	if err != nil {
		return Err(accountCloudDictionaryCode(err), nil)
	}
	if profile.User.ID != pending.identity.UserID {
		return Err(account.Conflict.Code(), nil)
	}
	action, _ := sjson.Marshal(map[string]any{"operation": "changes", "after": pending.metadata.CloudRevision, "limit": 1})
	raw, err := session.CloudDictionary(r.Ctx, action)
	if err != nil {
		return Err(accountCloudDictionaryCode(err), nil)
	}
	var page struct {
		Changes *[]json.RawMessage `json:"changes"`
		Next    *int64             `json:"next"`
		HasMore *bool              `json:"has_more"`
	}
	if sjson.Unmarshal(raw, &page) != nil || page.Changes == nil {
		return Err(account.Unavailable.Code(), nil)
	}
	if len(*page.Changes) != 0 {
		return Err(account.Conflict.Code(), nil)
	}
	if page.Next == nil || *page.Next != pending.metadata.CloudRevision || page.HasMore == nil || *page.HasMore {
		return Err(account.Unavailable.Code(), nil)
	}
	var queueErr error
	err = session.WithLockedCurrentIdentity(r.Ctx, func(current *account.SessionIdentity) error {
		if err := pending.checkLogin(current); err != nil {
			return err
		}
		_, queueErr = snapshot.Enqueue(location.queue, pending.path, pending.identity.UserID, pending.metadata.CloudRevision,
			pending.localVersion, pending.metadata.FileSHA256, true)
		return nil
	})
	if err != nil {
		return Err(accountCloudDictionaryCode(err), nil)
	}
	if queueErr != nil {
		return Err(snapshotQueueErrorCode(queueErr), nil)
	}
	if a.tryProcess(location.queue, cloudSnapshotNow(d), true) {
		processCloudSnapshotQueue(r, d, session, call.Options, location, pending.identity.UserID)
	}
	state, code := cloudSnapshotQueueState(d, call.Options, location.queue, false)
	return cloudSnapshotQueueAnswer(state, code)
}

func cloudSnapshotQueueState(d *Deps, options []byte, queue string, acknowledge bool) (snapshot.State, string) {
	version, err := d.SnapshotProcessor.PreviewLocalVersion(options)
	if err != nil {
		return snapshot.State{}, "snapshot_unavailable"
	}
	if err := snapshot.PublishLocalVersion(queue, version); err != nil {
		return snapshot.State{}, snapshotQueueErrorCode(err)
	}
	var state snapshot.State
	if acknowledge {
		state, err = snapshot.TakeState(queue)
	} else {
		state, err = snapshot.Read(queue)
	}
	if err != nil {
		return snapshot.State{}, snapshotQueueErrorCode(err)
	}
	return state, ""
}

func cloudSnapshotQueueAnswer(state snapshot.State, code string) []byte {
	if code != "" {
		return Err(code, nil)
	}
	raw, err := sjson.Marshal(state)
	if err != nil {
		return Err("snapshot_unavailable", nil)
	}
	var public map[string]any
	if sjson.Unmarshal(raw, &public) != nil {
		return Err("snapshot_unavailable", nil)
	}
	if request, ok := public["request"].(map[string]any); ok {
		delete(request, "accountId")
	}
	return OK(public)
}

func cloudSnapshotActiveFor(state snapshot.State, accountID string) bool {
	return state.Request != nil && state.Request.AccountID == accountID &&
		(state.Request.Status == snapshot.StatusQueued || state.Request.Status == snapshot.StatusPreparing)
}

func processCloudSnapshotQueue(r *Request, d *Deps, session *account.Session, options []byte, location cloudSnapshotLocation, accountID string) {
	if !pathtrust.IsAbs(location.dictionaries) {
		return
	}
	if ok, err := storage.CreateDirectoryAndCheck(location.engineStaging); err != nil || !ok {
		return
	}
	hosts := newDictionaryHosts(location.userData, dictionarySettingsAnnounce(d))
	defer hosts.close()
	hosts.run(func() (json.RawMessage, string) {
		if r.Ctx.Err() != nil {
			return nil, "snapshot_cancelled"
		}
		lease, err := d.AcquireMaintenanceLease(location.userData, location.dictionaries, 0)
		if err != nil {
			if strings.Contains(strings.ToLower(err.Error()), "busy") {
				return nil, settingsDictionaryBusy
			}
			return nil, "snapshot_unavailable"
		}
		if lease == nil || lease.Close() != nil {
			return nil, "snapshot_unavailable"
		}
		if user, err := session.Status(); err != nil || user == nil || user.ID != accountID {
			return nil, "account_cancelled"
		}
		snapshotQueueProcess(r, d.SnapshotProcessor, snapshotQueueProcessAction{
			Directory: location.queue, Options: options, StagingRoot: location.engineStaging, AccountID: &accountID,
		})
		return nil, ""
	})
}

func cloudSnapshotNow(d *Deps) time.Time {
	if d.Now != nil {
		return d.Now()
	}
	return time.Now()
}

func (a *cloudSnapshotApplications) tryProcess(queue string, now time.Time, force bool) bool {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.closed {
		return false
	}
	if last, ok := a.lastAttempts[queue]; !force && ok && now.Sub(last) < cloudSnapshotRetryInterval {
		return false
	}
	a.lastAttempts[queue] = now
	return true
}

func (p cloudSnapshotPreview) sameLogin(identity *account.SessionIdentity) bool {
	return identity != nil && identity.UserID == p.identity.UserID && identity.SessionID == p.identity.SessionID
}

func (p cloudSnapshotPreview) checkLogin(identity *account.SessionIdentity) error {
	if !p.sameLogin(identity) {
		return account.Cancelled
	}
	return nil
}

func (a *cloudSnapshotApplications) publish(directory string, preview cloudSnapshotPreview) error {
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.closed {
		return account.Cancelled
	}
	if previous, ok := a.previews[directory]; ok {
		_ = storage.RemovePrivateFile(previous.path)
	}
	a.previews[directory] = preview
	return nil
}

func (a *cloudSnapshotApplications) take(directory, accountDir, queue string, token uuid.UUID) (cloudSnapshotPreview, bool) {
	a.mu.Lock()
	defer a.mu.Unlock()
	pending, ok := a.previews[directory]
	if !ok || pending.token != token || pending.accountDir != accountDir || !pathtrust.Same(pending.queue, queue) {
		return cloudSnapshotPreview{}, false
	}
	delete(a.previews, directory)
	return pending, true
}

func (a *cloudSnapshotApplications) discardObsolete(ctx context.Context, directory, accountDir string, session *account.Session) {
	_ = session.WithLockedCurrentIdentity(ctx, func(current *account.SessionIdentity) error {
		a.mu.Lock()
		defer a.mu.Unlock()
		if pending, ok := a.previews[directory]; ok && pending.accountDir == filepath.Clean(accountDir) && !pending.sameLogin(current) {
			delete(a.previews, directory)
			_ = storage.RemovePrivateFile(pending.path)
		}
		return nil
	})
}

func (a *cloudSnapshotApplications) discard(directory, accountDir, queue string) {
	a.mu.Lock()
	defer a.mu.Unlock()
	if pending, ok := a.previews[directory]; ok && pending.accountDir == accountDir && pathtrust.Same(pending.queue, queue) {
		delete(a.previews, directory)
		_ = storage.RemovePrivateFile(pending.path)
	}
}

func (a *cloudSnapshotApplications) cleanOrphanPreviews(directory, path string, now time.Time) {
	opened, err := storage.OpenPrivateDirectory(path)
	if err != nil {
		return
	}
	defer opened.Close()
	names, err := opened.ReadNames()
	if err != nil {
		return
	}
	a.mu.Lock()
	defer a.mu.Unlock()
	if a.closed || a.swept[directory] {
		return
	}
	a.swept[directory] = true
	for _, name := range names {
		token, prefix := strings.CutPrefix(name, cloudSnapshotPreviewPrefix)
		token, suffix := strings.CutSuffix(token, ".ndjson")
		if !prefix || !suffix {
			continue
		}
		if _, err := uuid.Parse(token); err != nil {
			continue
		}
		file, err := opened.OpenFile(name)
		if err != nil {
			continue
		}
		info, err := file.Stat()
		file.Close()
		if err == nil && now.Sub(info.ModTime()) >= time.Hour {
			_ = opened.RemoveFile(name)
		}
	}
}

func (a *cloudSnapshotApplications) close() {
	a.mu.Lock()
	defer a.mu.Unlock()
	a.closed = true
	for _, pending := range a.previews {
		_ = storage.RemovePrivateFile(pending.path)
	}
	clear(a.previews)
}
