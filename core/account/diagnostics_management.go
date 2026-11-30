package account

import (
	"context"
	"net/http"
	"strings"
	"time"

	"msime/core/base/serde"
	"msime/core/base/text"
)

const (
	diagnosticsPath            = "/v1/users/me/diagnostics"
	diagnosticsManagementLimit = 64 * 1024
)

type diagnosticSnapshotInfo struct {
	_         serde.Serde `serde:"DiagnosticSnapshotInfo"`
	Bytes     uint64      `serde:"bytes" json:"bytes"`
	CreatedAt string      `serde:"created_at" json:"created_at"`
	ExpiresAt string      `serde:"expires_at" json:"expires_at"`
	ID        string      `serde:"id" json:"id"`
	Sections  []string    `serde:"sections" json:"sections"`
	TokenHint string      `serde:"token_hint" json:"token_hint"`
}

type diagnosticAccess struct {
	_           serde.Serde `serde:"DiagnosticAccess"`
	Arguments   any         `serde:"arguments" json:"arguments"`
	At          string      `serde:"at" json:"at"`
	Bytes       uint64      `serde:"bytes" json:"bytes"`
	ResultCount uint64      `serde:"result_count" json:"result_count"`
	Tool        string      `serde:"tool" json:"tool"`
}

type DiagnosticState struct {
	_        serde.Serde             `serde:"DiagnosticState"`
	Accesses []diagnosticAccess      `serde:"accesses" json:"accesses"`
	Snapshot *diagnosticSnapshotInfo `serde:"snapshot" json:"snapshot"`
}

func (s DiagnosticState) valid() bool {
	if snapshot := s.Snapshot; snapshot != nil {
		if !text.IsLowerHex(snapshot.ID, 24) || !validAccountTimestamp(snapshot.CreatedAt) ||
			!validAccountTimestamp(snapshot.ExpiresAt) || len(snapshot.Sections) > 4 ||
			!text.IsBoundedText(snapshot.TokenHint, 16) {
			return false
		}
		for _, section := range snapshot.Sections {
			if !text.IsBoundedText(section, 32) {
				return false
			}
		}
	}
	if len(s.Accesses) > 50 {
		return false
	}
	for _, access := range s.Accesses {
		if !validAccountTimestamp(access.At) || !text.IsBoundedText(access.Tool, 128) {
			return false
		}
	}
	return true
}

func diagnosticsManagementPolicy(limit int) requestPolicy {
	return requestPolicy{requestLimit: diagnosticsManagementLimit, responseLimit: limit, timeout: 15 * time.Second, accept: "application/json"}
}

func (c *BackendClient) DiagnosticsState(ctx context.Context, token string) (DiagnosticState, error) {
	if !text.IsLowerHex(token, 64) {
		return DiagnosticState{}, Failure{Err: Invalid}
	}
	result, err := requestJSON[DiagnosticState](ctx, c, http.MethodGet, diagnosticsPath, &token, nil, diagnosticsManagementPolicy(maxJSONBytes), true)
	if err != nil {
		return DiagnosticState{}, err
	}
	if !result.valid() {
		return DiagnosticState{}, Failure{Err: Unavailable}
	}
	return result, nil
}

func (c *BackendClient) DiagnosticsRegenerateToken(ctx context.Context, token string) (string, error) {
	if !text.IsLowerHex(token, 64) {
		return "", Failure{Err: Invalid}
	}
	type response struct {
		_     serde.Serde `serde:"Token"`
		Token string      `serde:"token"`
	}
	result, err := requestJSON[response](ctx, c, http.MethodPost, diagnosticsPath+"/token", &token, nil, diagnosticsManagementPolicy(diagnosticsManagementLimit), true)
	if err != nil {
		return "", err
	}
	if !validDiagnosticToken(result.Token) {
		return "", Failure{Err: Unavailable}
	}
	return result.Token, nil
}

func validDiagnosticToken(value string) bool {
	return strings.HasPrefix(value, "msk_") && len(value) <= 128 && text.IsASCIIGraphic(value)
}

func (c *BackendClient) DiagnosticsDelete(ctx context.Context, token string) error {
	if !text.IsLowerHex(token, 64) {
		return Failure{Err: Invalid}
	}
	_, err := c.requestDetailed(ctx, http.MethodDelete, diagnosticsPath, &token, nil, diagnosticsManagementPolicy(diagnosticsManagementLimit))
	return err
}
