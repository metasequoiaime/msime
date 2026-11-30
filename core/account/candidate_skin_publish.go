package account

import (
	"context"
	"net/http"
	"path"
	"strings"
	"time"
	"uuid"

	"github.com/BurntSushi/toml"
	"msime/core/base/serde"
	"msime/core/base/text"
	"msime/core/skin/catalog"
)

// CandidateSkinLibrary 把一组候选皮肤库操作绑定到同一个登录代次。
type CandidateSkinLibrary struct {
	session *Session
	login   loginGeneration
}

func (s *Session) CandidateSkinLibrary(ctx context.Context) (*CandidateSkinLibrary, error) {
	user, _, generation, err := s.CredentialsWithGeneration(ctx, nil, nil)
	if err != nil {
		return nil, err
	}
	return &CandidateSkinLibrary{session: s, login: loginGeneration{user, generation}}, nil
}

func (library *CandidateSkinLibrary) UserID() string { return library.login.userID }

func (library *CandidateSkinLibrary) WithCurrentLogin(operation func() error) error {
	return library.session.WithGeneration(library.login.generation, &library.login.userID, operation)
}

func (library *CandidateSkinLibrary) Detail(ctx context.Context, id uuid.UUID) (CandidateSkinItem, error) {
	if id == uuid.Nil() {
		return CandidateSkinItem{}, Invalid
	}
	_, item, _, err := authenticatedWithUserAt(ctx, library.session, &library.login, false, func(api *BackendClient, token string) (CandidateSkinItem, error) {
		return requestCandidateSkinItem(ctx, api, http.MethodGet, id, candidateSkinDetailFields, &token, nil, jsonPolicy())
	})
	return item, err
}

func (library *CandidateSkinLibrary) Download(ctx context.Context, id uuid.UUID) (CandidateSkinPackage, error) {
	return library.session.downloadCandidateSkinAt(ctx, &library.login, id)
}

func (library *CandidateSkinLibrary) Unpublish(ctx context.Context, id uuid.UUID) error {
	return library.session.unpublishCandidateSkinAt(ctx, &library.login, id)
}

type CandidateSkinLibraryEntry struct {
	_             serde.Serde             `serde:"CandidateSkinSyncEntry,deny_unknown_fields"`
	ID            string                  `serde:"id"`
	PackageID     string                  `serde:"package_id"`
	RequestSHA256 string                  `serde:"request_sha256"`
	Visibility    CandidateSkinVisibility `serde:"visibility"`
	UpdatedAt     string                  `serde:"updated_at"`
}

func (library *CandidateSkinLibrary) List(ctx context.Context) ([]CandidateSkinLibraryEntry, error) {
	type listing struct {
		_     serde.Serde                 `serde:"CandidateSkinSyncList,deny_unknown_fields"`
		Skins []CandidateSkinLibraryEntry `serde:"skins"`
	}
	policy := jsonPolicy()
	policy.responseLimit = 512 << 10
	_, value, _, err := authenticatedWithUserAt(ctx, library.session, &library.login, false, func(api *BackendClient, token string) (listing, error) {
		list, err := requestJSON[listing](ctx, api, http.MethodGet, candidateSkinPath+"/sync?resources=canvas-v1", &token, nil, policy, false)
		if err != nil {
			return listing{}, err
		}
		if len(list.Skins) > 1000 {
			return listing{}, Unavailable
		}
		seen := make(map[uuid.UUID]struct{}, len(list.Skins))
		for i := range list.Skins {
			row := &list.Skins[i]
			id, err := uuid.Parse(row.ID)
			if err != nil || id == uuid.Nil() || !catalog.IsExternalID(row.PackageID) ||
				!text.IsLowerHex(row.RequestSHA256, 64) || !text.IsBoundedText(row.UpdatedAt, 64) {
				return listing{}, Unavailable
			}
			if _, duplicate := seen[id]; duplicate {
				return listing{}, Unavailable
			}
			seen[id] = struct{}{}
			row.ID = id.String()
		}
		return list, nil
	})
	return value.Skins, err
}

type CandidateSkinContent struct {
	Name        string            `json:"name"`
	Description string            `json:"description"`
	Manifest    string            `json:"manifest"`
	Files       map[string]string `json:"files"`
}

func (content CandidateSkinContent) valid() bool {
	if !validCommunityName(content.Name, 32) || !validCommunityDescription(content.Description) ||
		len(content.Manifest) == 0 || len(content.Manifest) > maxCandidateManifestBytes || len(content.Files) == 0 || len(content.Files) > maxCandidateFiles {
		return false
	}
	for name := range content.Files {
		if !catalog.SafeResourcePath(name) {
			return false
		}
	}
	return true
}

func (library *CandidateSkinLibrary) Publish(ctx context.Context, id uuid.UUID, content CandidateSkinContent, visibility CandidateSkinVisibility, category *string) (CandidateSkinItem, error) {
	if id == uuid.Nil() || !content.valid() || visibility != "private" && visibility != "public" {
		return CandidateSkinItem{}, Invalid
	}
	if category != nil {
		canonical := CandidateSkinCategory(*category)
		category = &canonical
	}
	payload := struct {
		ID string `json:"id"`
		CandidateSkinContent
		Visibility CandidateSkinVisibility `json:"visibility"`
		Category   *string                 `json:"category,omitzero"`
	}{id.String(), content, visibility, category}
	_, item, _, err := authenticatedWithUserAt(ctx, library.session, &library.login, false, func(api *BackendClient, token string) (CandidateSkinItem, error) {
		if err := checkCandidateResourceSupport(ctx, api, token, content); err != nil {
			return CandidateSkinItem{}, err
		}
		item, err := requestJSON[CandidateSkinItem](ctx, api, http.MethodPost, candidateSkinPath+"?"+candidateSkinFields, &token, payload, candidateSkinUploadPolicy(), false)
		if err != nil {
			return CandidateSkinItem{}, err
		}
		if err := item.validate(); err != nil || item.ID != id.String() {
			return CandidateSkinItem{}, Unavailable
		}
		return item, nil
	})
	return item, err
}

func (library *CandidateSkinLibrary) Replace(ctx context.Context, id uuid.UUID, content CandidateSkinContent) (CandidateSkinItem, error) {
	if id == uuid.Nil() || !content.valid() {
		return CandidateSkinItem{}, Invalid
	}
	_, item, _, err := authenticatedWithUserAt(ctx, library.session, &library.login, false, func(api *BackendClient, token string) (CandidateSkinItem, error) {
		if err := checkCandidateResourceSupport(ctx, api, token, content); err != nil {
			return CandidateSkinItem{}, err
		}
		return requestCandidateSkinItem(ctx, api, http.MethodPut, id, candidateSkinFields, &token, content, candidateSkinUploadPolicy())
	})
	return item, err
}

func (library *CandidateSkinLibrary) SetVisibility(ctx context.Context, id uuid.UUID, visibility CandidateSkinVisibility) (CandidateSkinItem, error) {
	return library.session.patchCandidateSkinAt(ctx, &library.login, id, "visibility", string(visibility), func(item CandidateSkinItem) bool {
		return item.Visibility == visibility
	})
}

func (library *CandidateSkinLibrary) SetCategory(ctx context.Context, id uuid.UUID, category string) (CandidateSkinItem, error) {
	category = CandidateSkinCategory(category)
	return library.session.patchCandidateSkinAt(ctx, &library.login, id, "category", category, func(item CandidateSkinItem) bool {
		return item.Category != nil && *item.Category == category
	})
}

func candidateSkinItemPath(id uuid.UUID, query string) string {
	return candidateSkinPath + "/" + id.String() + "?" + query
}

func candidateSkinUploadPolicy() requestPolicy {
	policy := jsonPolicy()
	policy.requestLimit, policy.responseLimit, policy.timeout = 3_200_000, 64<<10, 90*time.Second
	return policy
}

func checkCandidateResourceSupport(ctx context.Context, api *BackendClient, token string, content CandidateSkinContent) error {
	var declared struct {
		Base        string `toml:"base"`
		Author      any    `toml:"author"`
		Description any    `toml:"description"`
		Toolbar     struct {
			Mode string `toml:"mode"`
		} `toml:"toolbar"`
	}
	if _, err := toml.Decode(strings.TrimLeft(content.Manifest, "\ufeff"), &declared); err != nil {
		return Invalid
	}
	if declared.Toolbar.Mode == "image" {
		if err := requireCandidateResource(ctx, api, token, "X-MSIME-Candidate-Toolbar", "image-v1"); err != nil {
			return err
		}
	}
	author, hasAuthor := declared.Author.(string)
	description, hasDescription := declared.Description.(string)
	extended := len(content.Files) > 3 || declared.Base == "canvas" || declared.Base == "wechat_scroll" ||
		hasAuthor && author == "" || hasDescription && description == ""
	for name := range content.Files {
		switch strings.ToLower(path.Ext(name)) {
		case ".png", ".jpg", ".jpeg":
		default:
			extended = true
		}
	}
	if extended {
		return requireCandidateResource(ctx, api, token, "X-MSIME-Candidate-Resources", "canvas-v1")
	}
	return nil
}

func requireCandidateResource(ctx context.Context, api *BackendClient, token, header, wanted string) error {
	policy := jsonPolicy()
	request, err := api.prepare(ctx, http.MethodGet, candidateSkinPath+"?resources=canvas-v1", &token, nil, policy)
	if err != nil {
		return err
	}
	response, err := api.send(request, policy.timeout)
	if err != nil {
		return Unavailable
	}
	supported := response.Header.Get(header) == wanted
	if _, err := readDetailedResponse(response, policy.responseLimit); err != nil {
		if failure, ok := err.(Failure); ok {
			return failure.Err
		}
		return err
	}
	if !supported {
		return Invalid
	}
	return nil
}
