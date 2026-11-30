// Package authority is the Go port of crates/client-core/src/preferences/reporting_authority.rs: the reporting (telemetry consent) authority that one writer, the settings process, publishes from the consent fields of preferences.json, and that receivers in other sandboxes only read. The shared read lock covers only local work, never the network.
//
// Persisted state: inventory entry preferences-reporting-authority (shared/contracts/persisted-state/inventory.json): <directory>/authority.json, at most 2048 bytes, written compact as serde_json::to_vec writes it, replaced through storage.Directory.WriteFile under the exclusive lock of <directory>/authority.lock and read under its shared lock taken without waiting. The directory is the one the host chooses.
package authority

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"io"
	"io/fs"
	"path/filepath"
	"time"

	"msime/core/base/filelock"
	"msime/core/base/sjson"
	"msime/core/base/storage"
	"msime/core/prefs"
)

// The names and the read limit of reporting_authority.rs:12-14.
const (
	authorityLockName     = "authority.lock"
	authorityDocumentName = "authority.json"
	authorityMaxBytes     = 2048
)

var (
	// ErrBusy is io::ErrorKind::WouldBlock of with_document (reporting_authority.rs:88-90): the publisher holds the exclusive lock, and a reader does not wait for it.
	ErrBusy = errors.New("reporting authority is busy")
	// ErrInvalid is io::ErrorKind::InvalidData of read (reporting_authority.rs:219-242): authority.json is larger than 2048 bytes, is not the document or does not validate. Errors for a document that is too large wrap it.
	ErrInvalid = errors.New("invalid reporting authority")

	authorityErrTooLarge       = &authorityKindError{message: "reporting authority is too large"}
	authorityErrPolicyTooLarge = errors.New("reporting policy identity is too large")
	authorityErrNotDirectory   = errors.New("reporting authority directory is not a directory")
	// authorityErrUnpublishable is the io::Error::other of validate when publish would write a document that does not validate (reporting_authority.rs:47-58, :208); it is not InvalidData.
	authorityErrUnpublishable = errors.New("invalid reporting authority")
)

// authorityKindError is an InvalidData error with its own message.
type authorityKindError struct{ message string }

func (e *authorityKindError) Error() string        { return e.message }
func (e *authorityKindError) Is(target error) bool { return target == ErrInvalid }

// AuthorizationKind tells the three states of ReportingAuthorization (reporting_authority.rs:16-22) apart.
type AuthorizationKind uint8

const (
	// AuthorizationDisabled is ReportingAuthorization::Disabled.
	AuthorizationDisabled AuthorizationKind = iota
	// AuthorizationEnabled is ReportingAuthorization::Enabled; Authorization.Consent holds the consent.
	AuthorizationEnabled
	// AuthorizationSuspended is ReportingAuthorization::Suspended. A pause is not a revocation: after a failed read the old queue may be kept, and recovering from the same source reuses the old epoch.
	AuthorizationSuspended
)

// Authorization is ReportingAuthorization (reporting_authority.rs:16-22). Consent is set only when Kind is AuthorizationEnabled.
type Authorization struct {
	Kind    AuthorizationKind
	Consent prefs.UsageReportingConsent
}

// Source is what publish_from reads of the source PreferencesStore (reporting_authority.rs:98-136): the directory holding preferences.json, usage_reporting_consent (preferences.rs:4613-4621, which starts the consent history when the switch is on without one) and with_usage_reporting_consent (preferences.rs:4664-4677, the switch and consent read under the exclusive preferences lock, the operation run inside it). The core/prefs store gains the two consent entry points in P2-37; the operation runs at most once and only when the read succeeded.
type Source interface {
	Directory() string
	UsageReportingConsent() (*prefs.UsageReportingConsent, error)
	WithUsageReportingConsent(operation func(enabled bool, consent *prefs.UsageReportingConsent)) error
}

// The preferences store is the Source the hosts pass.
var _ Source = (*prefs.PreferencesStore)(nil)

// authorityDocument is Document (reporting_authority.rs:24-33).
type authorityDocument struct {
	Format     uint8
	Source     *prefs.UsageReportingEpoch
	Policy     string
	Consent    *prefs.UsageReportingConsent
	Suspended  bool
	SourceSeen bool
}

// authorityDocumentOut is Document as serde writes it: the fields in declaration order, None as null.
type authorityDocumentOut struct {
	Format     uint8                        `json:"format"`
	Source     *prefs.UsageReportingEpoch   `json:"source"`
	Policy     string                       `json:"policy"`
	Consent    *prefs.UsageReportingConsent `json:"consent"`
	Suspended  bool                         `json:"suspended"`
	SourceSeen bool                         `json:"source_seen"`
}

// authorityDocumentIn is Document as serde reads it with deny_unknown_fields: the two Option fields may be missing (serde reads a missing Option as None), the other four are required, so they are pointers here to tell a missing member apart.
type authorityDocumentIn struct {
	_          sjson.DenyUnknownFields
	Format     *uint8                       `json:"format"`
	Source     *prefs.UsageReportingEpoch   `json:"source"`
	Policy     *string                      `json:"policy"`
	Consent    *prefs.UsageReportingConsent `json:"consent"`
	Suspended  *bool                        `json:"suspended"`
	SourceSeen *bool                        `json:"source_seen"`
}

// status is Document::status (reporting_authority.rs:36-45).
func (d *authorityDocument) status() Authorization {
	switch {
	case d.Suspended:
		return Authorization{Kind: AuthorizationSuspended}
	case d.Consent == nil:
		return Authorization{Kind: AuthorizationDisabled}
	default:
		return Authorization{Kind: AuthorizationEnabled, Consent: *d.Consent}
	}
}

// valid is Document::validate (reporting_authority.rs:47-58): format 1, a policy of 64 hex digits (either case, as is_ascii_hexdigit), a source that is not the nil UUID, a valid consent, and a consent only with a source that was seen.
func (d *authorityDocument) valid() bool {
	if d.Format != 1 || len(d.Policy) != 64 {
		return false
	}
	for i := 0; i < len(d.Policy); i++ {
		c := d.Policy[i]
		if !('0' <= c && c <= '9' || 'a' <= c && c <= 'f' || 'A' <= c && c <= 'F') {
			return false
		}
	}
	if d.Source != nil && *d.Source == (prefs.UsageReportingEpoch{}) {
		return false
	}
	if d.Consent != nil && (!d.Consent.Valid() || d.Source == nil || !d.SourceSeen) {
		return false
	}
	return true
}

// equal is the derived PartialEq of Document.
func (d *authorityDocument) equal(other *authorityDocument) bool {
	return d.Format == other.Format && d.Policy == other.Policy && d.Suspended == other.Suspended && d.SourceSeen == other.SourceSeen &&
		(d.Source == nil) == (other.Source == nil) && (d.Source == nil || *d.Source == *other.Source) &&
		(d.Consent == nil) == (other.Consent == nil) && (d.Consent == nil || *d.Consent == *other.Consent)
}

// clone copies the document and what its pointers hold.
func (d *authorityDocument) clone() *authorityDocument {
	copied := *d
	if d.Source != nil {
		source := *d.Source
		copied.Source = &source
	}
	if d.Consent != nil {
		consent := *d.Consent
		copied.Consent = &consent
	}
	return &copied
}

// authorityEncode is serde_json::to_vec(&document) (reporting_authority.rs:213).
func authorityEncode(d *authorityDocument) ([]byte, error) {
	return sjson.Marshal(authorityDocumentOut{
		Format:     d.Format,
		Source:     d.Source,
		Policy:     d.Policy,
		Consent:    d.Consent,
		Suspended:  d.Suspended,
		SourceSeen: d.SourceSeen,
	})
}

// authorityDecode is serde_json::from_slice::<Document> followed by validate (reporting_authority.rs:235-240); every failure is ErrInvalid.
func authorityDecode(data []byte) (*authorityDocument, error) {
	var in authorityDocumentIn
	if err := sjson.Unmarshal(data, &in); err != nil {
		return nil, ErrInvalid
	}
	if in.Format == nil || in.Policy == nil || in.Suspended == nil || in.SourceSeen == nil {
		return nil, ErrInvalid
	}
	document := &authorityDocument{
		Format:     *in.Format,
		Source:     in.Source,
		Policy:     *in.Policy,
		Consent:    in.Consent,
		Suspended:  *in.Suspended,
		SourceSeen: *in.SourceSeen,
	}
	if !document.valid() {
		return nil, ErrInvalid
	}
	return document, nil
}

// Authority is ReportingAuthority (reporting_authority.rs:61-64): the authority kept in one directory.
type Authority struct {
	directory string
}

// New is ReportingAuthority::new (reporting_authority.rs:67-71).
func New(directory string) *Authority {
	return &Authority{directory: directory}
}

// Directory is ReportingAuthority::directory (reporting_authority.rs:73-75).
func (a *Authority) Directory() string {
	return a.directory
}

// WithCurrent is ReportingAuthority::with_current (reporting_authority.rs:77-83): operation runs with the published authorization while the shared lock is held, so a publication waits for it. A receiver creates neither the directory nor the lock: a busy lock is ErrBusy, a missing directory, lock or document an error satisfying errors.Is(err, fs.ErrNotExist), a damaged document ErrInvalid; none of them is ever read as an authorization.
func (a *Authority) WithCurrent(operation func(Authorization)) error {
	return a.withDocument(func(document *authorityDocument) { operation(document.status()) })
}

// withDocument is with_document (reporting_authority.rs:85-94).
func (a *Authority) withDocument(operation func(*authorityDocument)) error {
	directory, err := storage.OpenPrivateDirectory(a.directory)
	if err != nil {
		return err
	}
	defer directory.Close()
	file, err := directory.OpenFile(authorityLockName)
	if err != nil {
		return err
	}
	lock, err := filelock.TryShared(file)
	if err != nil {
		return err
	}
	if lock == nil {
		return ErrBusy
	}
	defer lock.Release()
	document, err := authorityRead(directory)
	if err != nil {
		return err
	}
	operation(document)
	return nil
}

// PublishFrom is ReportingAuthority::publish_from (reporting_authority.rs:96-136), called only by the authoritative settings process. The policy identity comes from the persisted policy decision and holds no user data; only its SHA-256 is stored. The source's preferences lock is taken before the authority's lock. While the source cannot be read the authority is suspended: an old grant is never carried on.
func (a *Authority) PublishFrom(source Source, policyAllowed bool, policyIdentity string) (Authorization, error) {
	if len(policyIdentity) > 1024 {
		return Authorization{}, authorityErrPolicyTooLarge
	}
	digest := sha256.Sum256([]byte(policyIdentity))
	policy := hex.EncodeToString(digest[:])
	// A source file that was observed and is gone must not be re-authorized from the defaults; a first publication before the policy agreed does not count as observing the source.
	missing := false
	if file, err := storage.OpenPrivateFileIn(filepath.Join(source.Directory(), "preferences.json")); err != nil {
		missing = errors.Is(err, fs.ErrNotExist)
	} else {
		file.Close()
	}
	if !policyAllowed {
		return a.publish(nil, policy, false, !missing)
	}
	seen := false
	if err := a.withDocument(func(document *authorityDocument) { seen = document.SourceSeen }); err != nil {
		seen = !errors.Is(err, fs.ErrNotExist)
	}
	if missing && seen {
		return a.publish(nil, policy, true, false)
	}
	if _, err := source.UsageReportingConsent(); err != nil {
		return a.publish(nil, policy, true, !missing)
	}
	var result Authorization
	var publishErr error
	err := source.WithUsageReportingConsent(func(enabled bool, consent *prefs.UsageReportingConsent) {
		var published *prefs.UsageReportingConsent
		if enabled {
			published = consent
		}
		result, publishErr = a.publish(published, policy, enabled && consent == nil, true)
	})
	if err != nil {
		return a.publish(nil, policy, true, !missing)
	}
	return result, publishErr
}

// publish is publish (reporting_authority.rs:138-217).
func (a *Authority) publish(source *prefs.UsageReportingConsent, policy string, suspended, sourceSeen bool) (Authorization, error) {
	isDirectory, err := storage.CreateDirectoryAndCheck(a.directory)
	if err != nil {
		return Authorization{}, err
	}
	if !isDirectory {
		return Authorization{}, authorityErrNotDirectory
	}
	directory, err := storage.OpenPrivateDirectory(a.directory)
	if err != nil {
		return Authorization{}, err
	}
	defer directory.Close()
	lockFile, err := directory.OpenLockFile(authorityLockName)
	if err != nil {
		return Authorization{}, err
	}
	lock, err := filelock.Exclusive(lockFile)
	if err != nil {
		return Authorization{}, err
	}
	defer lock.Release()
	previous, err := authorityRead(directory)
	// Damage never turns into a default grant; the next valid input may rebuild the authority explicitly, but does not inherit the old identity.
	if err != nil && !errors.Is(err, fs.ErrNotExist) && !errors.Is(err, ErrInvalid) {
		return Authorization{}, err
	}
	var document *authorityDocument
	switch {
	case suspended && previous != nil:
		document = previous.clone()
		document.Suspended = true
		if document.Policy != policy {
			document.Policy = policy
			document.Source = nil
			document.Consent = nil
		}
	case suspended:
		document = &authorityDocument{Format: 1, Policy: policy, Suspended: true, SourceSeen: sourceSeen}
	default:
		document = &authorityDocument{Format: 1, Policy: policy, SourceSeen: sourceSeen}
		if source != nil {
			epoch := source.Epoch
			document.Source = &epoch
			if previous != nil && previous.Source != nil && *previous.Source == source.Epoch && previous.Policy == policy && previous.Consent != nil {
				consent := *previous.Consent
				document.Consent = &consent
			} else {
				consent, err := prefs.NewUsageReportingConsent(time.Now())
				if err != nil {
					return Authorization{}, err
				}
				consent.SinceUnixMS = max(consent.SinceUnixMS, source.SinceUnixMS)
				document.Consent = &consent
			}
		}
	}
	if previous != nil && previous.SourceSeen {
		document.SourceSeen = true
	}
	if !document.valid() {
		return Authorization{}, authorityErrUnpublishable
	}
	status := document.status()
	if previous != nil && previous.equal(document) {
		return status, nil
	}
	encoded, err := authorityEncode(document)
	if err != nil {
		return Authorization{}, err
	}
	if err := directory.WriteFile(authorityDocumentName, encoded); err != nil {
		return Authorization{}, err
	}
	if err := directory.Sync(); err != nil {
		return Authorization{}, err
	}
	return status, nil
}

// authorityRead is read (reporting_authority.rs:219-242): authority.json opened without following a link, refused above 2048 bytes before and while it is read.
func authorityRead(directory *storage.Directory) (*authorityDocument, error) {
	file, err := directory.OpenFile(authorityDocumentName)
	if err != nil {
		return nil, err
	}
	defer file.Close()
	info, err := file.Stat()
	if err != nil {
		return nil, err
	}
	if info.Size() > authorityMaxBytes {
		return nil, authorityErrTooLarge
	}
	var data bytes.Buffer
	if _, err := data.ReadFrom(io.LimitReader(file, authorityMaxBytes+1)); err != nil {
		return nil, err
	}
	if data.Len() > authorityMaxBytes {
		return nil, authorityErrTooLarge
	}
	return authorityDecode(data.Bytes())
}
