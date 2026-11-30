package dictionary

import (
	"context"
	"encoding/base64"
	"strings"

	"msime/settings-nsgo/internal/rust"
)

// Method names this package calls, checked against dispatch.describe by its tests.
const (
	methodSettings = "dictionary.settings"
	methodSync     = "dictionary.sync"
	methodScelText = "dictionary_scel_text"
)

// api is the dictionary of one HostOptions document: every action goes to dictionary.settings, which releases the input hosts before a write, batches a large import and answers a refusal with the page's code. Its methods block: call them off the graph goroutine.
type api struct {
	client      *rust.Client
	hostOptions string
}

// read sends a read-only action.
func (a api) read(ctx context.Context, action map[string]any, out any) error {
	return a.client.Call(ctx, methodSettings, map[string]any{"host_options": a.hostOptions, "action": action}, out)
}

// write sends an action that changes the dictionary as a job: a large import or a release of busy input sessions can take longer than one call may wait on a phone's host channel.
func (a api) write(ctx context.Context, action map[string]any, out any) error {
	job, err := a.client.Start(ctx, methodSettings, map[string]any{"host_options": a.hostOptions, "action": action})
	if err != nil {
		return err
	}
	return job.Wait(ctx, out)
}

// listPage is the list action's answer.
type listPage struct {
	Entries        []Entry   `json:"entries"`
	HasMore        bool      `json:"has_more"`
	PendingCount   int       `json:"pending_count"`
	FailedRequests []Failure `json:"failed_requests"`
	SnapshotError  *string   `json:"snapshot_error"`
}

// browsePage is the browse action's answer: the bundled rows too; available is false while the language resource is not installed.
type browsePage struct {
	Entries   []Entry `json:"entries"`
	HasMore   bool    `json:"has_more"`
	Available *bool   `json:"available"`
}

func (a api) list(ctx context.Context, offset, limit int, kind Kind, query string) (listPage, error) {
	var p listPage
	err := a.read(ctx, map[string]any{"operation": "list", "offset": offset, "limit": limit, "kind": kind, "query": query}, &p)
	return p, err
}

func (a api) browse(ctx context.Context, offset, limit int, kind string, query string) (browsePage, error) {
	var p browsePage
	err := a.read(ctx, map[string]any{"operation": "browse", "offset": offset, "limit": limit, "kind": kind, "query": query}, &p)
	return p, err
}

// edit replaces previous with replacement: previous nil adds, replacement nil deletes.
func (a api) edit(ctx context.Context, previous, replacement *Entry, requestID string) error {
	action := map[string]any{"operation": "edit", "previous": previous, "replacement": replacement, "request_id": requestID}
	return a.write(ctx, action, nil)
}

func (a api) importText(ctx context.Context, kind Kind, format Format, text, requestID string) (ImportResult, error) {
	var r ImportResult
	err := a.write(ctx, map[string]any{"operation": "import", "kind": kind, "format": format, "text": text, "request_id": requestID}, &r)
	return r, err
}

type exportPage struct {
	Text    string `json:"text"`
	HasMore bool   `json:"has_more"`
}

func (a api) export(ctx context.Context, kind Kind, format Format, offset, limit int) (exportPage, error) {
	var p exportPage
	err := a.read(ctx, map[string]any{"operation": "export", "kind": kind, "format": format, "offset": offset, "limit": limit}, &p)
	return p, err
}

func (a api) retry(ctx context.Context, requestID string) error {
	return a.write(ctx, map[string]any{"operation": "retry", "request_id": requestID}, nil)
}

func (a api) dismiss(ctx context.Context, requestID string) error {
	return a.write(ctx, map[string]any{"operation": "dismiss_failure", "request_id": requestID}, nil)
}

func (a api) reset(ctx context.Context) error {
	return a.write(ctx, map[string]any{"operation": "reset"}, nil)
}

// updates runs one command of the official dictionary's independent updates: status, automatic, check, configure (with enabled) or rollback.
func (a api) updates(ctx context.Context, command string, enabled *bool) (UpdateStatus, error) {
	action := map[string]any{"operation": "updates", "command": command}
	if enabled != nil {
		action["enabled"] = *enabled
	}
	var s UpdateStatus
	err := a.read(ctx, action, &s)
	return s, err
}

// scelText turns a Sogou cell dictionary into standard TSV text; a pure function of the bytes that needs no host options.
func (a api) scelText(ctx context.Context, data []byte) (ScelText, error) {
	var t ScelText
	err := a.client.Call(ctx, methodScelText, map[string]string{"bytes_base64": base64.StdEncoding.EncodeToString(data)}, &t)
	return t, err
}

// exportText reads one kind's rows page by page, as loadDictionaryExportText does, refusing more than MaxExportBytes.
func (a api) exportText(ctx context.Context, kind Kind, format Format) (string, error) {
	var b strings.Builder
	offset := 0
	for offset <= maxScannedRows {
		page, err := a.export(ctx, kind, format, offset, exportPageLimit)
		if err != nil {
			return "", err
		}
		b.WriteString(page.Text)
		if b.Len() > MaxExportBytes {
			return "", errExportLimit
		}
		count := 0
		if trimmed := strings.TrimRight(page.Text, " \t\r\n"); trimmed != "" {
			count = strings.Count(trimmed, "\n") + 1
		}
		offset += count
		if !page.HasMore || count == 0 {
			break
		}
	}
	return b.String(), nil
}

// allUserEntries lists every user entry of every kind for 导出全部, refusing an export past MaxExportBytes (loadAllPersonalDictionaryEntries).
func (a api) allUserEntries(ctx context.Context, rowBytes func(Entry) int) ([]Entry, error) {
	var out []Entry
	total := len(personalExportHeader)
	for _, kind := range exportKinds {
		offset, hasMore := 0, true
		for hasMore && offset <= maxScannedRows {
			page, err := a.list(ctx, offset, PageSize, kind, "")
			if err != nil {
				return nil, err
			}
			for _, e := range page.Entries {
				if Kind(e.Kind) != kind || e.bundled() {
					continue
				}
				total += rowBytes(e) + 1
				if total > MaxExportBytes {
					return nil, errExportLimit
				}
				out = append(out, e)
			}
			if len(page.Entries) == 0 {
				hasMore = false
				break
			}
			offset += len(page.Entries)
			hasMore = page.HasMore
		}
		if hasMore {
			return nil, errExportLimit
		}
	}
	return out, nil
}
