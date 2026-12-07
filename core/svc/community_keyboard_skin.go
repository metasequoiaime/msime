package svc

import (
	"context"
	"uuid"

	"msime/core/account"
	"msime/core/base/pathtrust"
	"msime/core/base/serde"
	"msime/core/prefs"
)

type communityKeyboardSkinList struct {
	_         serde.Serde `serde:"CommunityKeyboardSkinList,deny_unknown_fields"`
	Operation string      `serde:"operation"`
	Offset    uint64      `serde:"offset"`
	Search    string      `serde:"search"`
	Mine      bool        `serde:"mine,default"`
	Category  *string     `serde:"category,default"`
}

type communityKeyboardSkinPublish struct {
	_           serde.Serde                   `serde:"CommunityKeyboardSkinPublish,deny_unknown_fields"`
	Operation   string                        `serde:"operation"`
	ID          string                        `serde:"id"`
	Name        string                        `serde:"name"`
	Description string                        `serde:"description"`
	Design      prefs.TouchKeyboardSkinDesign `serde:"design"`
	Category    *string                       `serde:"category,default"`
}

type communityCodeError string

func (e communityCodeError) Error() string { return string(e) }

func isCommunityKeyboardSkinOperation(operation string) bool {
	switch operation {
	case "keyboard_skin_list", "keyboard_skin_detail", "keyboard_skin_download", "keyboard_skin_install", "keyboard_skin_rate", "keyboard_skin_publish", "keyboard_skin_set_category", "keyboard_skin_unpublish":
		return true
	default:
		return false
	}
}

func communityKeyboardSkinOperationNeedsStateRoot(operation string) bool {
	return operation == "keyboard_skin_install"
}

func communityKeyboardRemote(ctx context.Context, api *account.BackendClient, session, anonymous *account.Session, request communityRequest, operation string) (any, error) {
	var value any
	var err error
	switch operation {
	case "keyboard_skin_list":
		var action communityKeyboardSkinList
		if serde.Parse(request.Action, &action) != nil {
			return nil, account.Invalid
		}
		value, err = session.CommunitySkins(ctx, action.Offset, action.Search, action.Mine, action.Category, request.ExcludeAIGenerated)
	case "keyboard_skin_detail":
		var action communityIDAction
		if serde.Parse(request.Action, &action) != nil {
			return nil, account.Invalid
		}
		id, parseErr := uuid.Parse(action.ID)
		if parseErr != nil {
			return nil, account.Invalid
		}
		value, err = session.CommunitySkin(ctx, id, request.ExcludeAIGenerated)
	case "keyboard_skin_download", "keyboard_skin_install":
		var action communityIDAction
		if operation == "keyboard_skin_install" {
			var install struct {
				_         serde.Serde `serde:"CommunityKeyboardSkinInstall,deny_unknown_fields"`
				Operation string      `serde:"operation"`
				ID        string      `serde:"id"`
				Name      string      `serde:"name"`
			}
			if serde.Parse(request.Action, &install) != nil {
				return nil, account.Invalid
			}
			action.ID = install.ID
			id, parseErr := uuid.Parse(install.ID)
			if parseErr != nil {
				return nil, account.Invalid
			}
			access, accessErr := communitySharedAccess(ctx, api, session, anonymous, request.Directory)
			if accessErr != nil {
				return nil, accessErr
			}
			design, downloadErr := account.DownloadCommunitySkinWithToken(ctx, api, access.AccessToken, id, request.ExcludeAIGenerated)
			if downloadErr != nil {
				return nil, downloadErr
			}
			value, code := communitySkinInstallValue(*request.StateRoot, id, install.Name, design)
			if code != "" {
				return nil, communityCodeError(code)
			}
			return value, nil
		}
		if serde.Parse(request.Action, &action) != nil {
			return nil, account.Invalid
		}
		id, parseErr := uuid.Parse(action.ID)
		if parseErr != nil {
			return nil, account.Invalid
		}
		access, accessErr := communitySharedAccess(ctx, api, session, anonymous, request.Directory)
		if accessErr != nil {
			return nil, accessErr
		}
		value, err = account.DownloadCommunitySkinWithToken(ctx, api, access.AccessToken, id, request.ExcludeAIGenerated)
	case "keyboard_skin_rate":
		var action communityRateAction
		if serde.Parse(request.Action, &action) != nil {
			return nil, account.Invalid
		}
		id, parseErr := uuid.Parse(action.ID)
		if parseErr != nil {
			return nil, account.Invalid
		}
		err = session.RateCommunitySkin(ctx, id, action.Stars)
	case "keyboard_skin_publish":
		var action communityKeyboardSkinPublish
		if serde.Parse(request.Action, &action) != nil {
			return nil, account.Invalid
		}
		id, parseErr := uuid.Parse(action.ID)
		if parseErr != nil {
			return nil, account.Invalid
		}
		err = session.PublishCommunitySkin(ctx, id, action.Name, action.Description, action.Design, action.Category)
	case "keyboard_skin_set_category":
		var category struct {
			_         serde.Serde `serde:"CommunityKeyboardSkinCategory,deny_unknown_fields"`
			Operation string      `serde:"operation"`
			ID        string      `serde:"id"`
			Category  string      `serde:"category"`
		}
		if serde.Parse(request.Action, &category) != nil {
			return nil, account.Invalid
		}
		id, parseErr := uuid.Parse(category.ID)
		if parseErr != nil {
			return nil, account.Invalid
		}
		value, err = session.SetCommunitySkinCategory(ctx, id, category.Category)
	case "keyboard_skin_unpublish":
		var action communityIDAction
		if serde.Parse(request.Action, &action) != nil {
			return nil, account.Invalid
		}
		id, parseErr := uuid.Parse(action.ID)
		if parseErr != nil {
			return nil, account.Invalid
		}
		err = session.UnpublishCommunitySkin(ctx, id)
	default:
		return nil, account.Invalid
	}
	return value, err
}

func communitySharedAccess(ctx context.Context, api *account.BackendClient, signedIn, anonymous *account.Session, directory *string) (account.SharedAccessToken, error) {
	access, err := account.SharedAccessTokenIn(ctx, signedIn, anonymous, nil, nil)
	if err == account.Unauthorized && directory != nil {
		if ensureErr := account.EnsureAnonymousAccountWith(ctx, api, *directory); ensureErr != nil {
			return account.SharedAccessToken{}, ensureErr
		}
		access, err = account.SharedAccessTokenIn(ctx, signedIn, anonymous, nil, nil)
	}
	return access, err
}

func communityStoreKeyboardSkin(r *Request, d *Deps, request communityRequest, operation string, store uint64) []byte {
	if communityKeyboardSkinOperationNeedsStateRoot(operation) && (request.StateRoot == nil || len(*request.StateRoot) > 16<<10 || !pathtrust.IsAbs(*request.StateRoot)) {
		return Err("community_invalid", nil)
	}
	if d.Network == nil {
		return Err(account.Unavailable.CommunityCode(), nil)
	}
	api, err := account.NewClient(d.Network)
	if err != nil {
		return Err(account.Unavailable.CommunityCode(), nil)
	}
	defer api.Close()
	signedIn, anonymous, backend, err := newHostSessionPairWithAPI(r.Ctx, d, store, api)
	if err != nil {
		return communityStoreReportError(err)
	}
	if operation == "keyboard_skin_list" || operation == "keyboard_skin_detail" {
		value, err := communityKeyboardRemote(r.Ctx, api, signedIn, anonymous, request, operation)
		if err != nil {
			return communityStoreReportError(err)
		}
		return OK(value)
	}
	allowAnonymous := operation == "keyboard_skin_download" || operation == "keyboard_skin_install"
	access, err := communityStoreKeyboardAccess(r.Ctx, signedIn, anonymous, backend, allowAnonymous)
	if err != nil {
		return communityStoreReportError(err)
	}
	var value any
	switch operation {
	case "keyboard_skin_download":
		var action communityIDAction
		if serde.Parse(request.Action, &action) != nil {
			return Err("community_invalid", nil)
		}
		id, parseErr := uuid.Parse(action.ID)
		if parseErr != nil {
			return Err("community_invalid", nil)
		}
		value, err = account.DownloadCommunitySkinWithToken(r.Ctx, api, access.AccessToken, id, request.ExcludeAIGenerated)
	case "keyboard_skin_install":
		var action struct {
			_         serde.Serde `serde:"CommunityKeyboardSkinInstall,deny_unknown_fields"`
			Operation string      `serde:"operation"`
			ID        string      `serde:"id"`
			Name      string      `serde:"name"`
		}
		if serde.Parse(request.Action, &action) != nil {
			return Err("community_invalid", nil)
		}
		id, parseErr := uuid.Parse(action.ID)
		if parseErr != nil {
			return Err("community_invalid", nil)
		}
		design, downloadErr := account.DownloadCommunitySkinWithToken(r.Ctx, api, access.AccessToken, id, request.ExcludeAIGenerated)
		if downloadErr == nil {
			var code string
			value, code = communitySkinInstallValue(*request.StateRoot, id, action.Name, design)
			if code != "" {
				err = communityCodeError(code)
			}
		} else {
			err = downloadErr
		}
	case "keyboard_skin_rate":
		var action communityRateAction
		if serde.Parse(request.Action, &action) != nil {
			return Err("community_invalid", nil)
		}
		id, parseErr := uuid.Parse(action.ID)
		if parseErr != nil {
			return Err("community_invalid", nil)
		}
		err = account.RateCommunitySkinWithToken(r.Ctx, api, access.AccessToken, id, action.Stars)
	case "keyboard_skin_publish":
		var action communityKeyboardSkinPublish
		if serde.Parse(request.Action, &action) != nil {
			return Err("community_invalid", nil)
		}
		id, parseErr := uuid.Parse(action.ID)
		if parseErr != nil {
			return Err("community_invalid", nil)
		}
		err = account.PublishCommunitySkinWithToken(r.Ctx, api, access.AccessToken, id, action.Name, action.Description, action.Design, action.Category)
	case "keyboard_skin_set_category":
		var action struct {
			_         serde.Serde `serde:"CommunityKeyboardSkinCategory,deny_unknown_fields"`
			Operation string      `serde:"operation"`
			ID        string      `serde:"id"`
			Category  string      `serde:"category"`
		}
		if serde.Parse(request.Action, &action) != nil {
			return Err("community_invalid", nil)
		}
		id, parseErr := uuid.Parse(action.ID)
		if parseErr != nil {
			return Err("community_invalid", nil)
		}
		value, err = account.SetCommunitySkinCategoryWithToken(r.Ctx, api, access.AccessToken, id, action.Category)
	case "keyboard_skin_unpublish":
		var action communityIDAction
		if serde.Parse(request.Action, &action) != nil {
			return Err("community_invalid", nil)
		}
		id, parseErr := uuid.Parse(action.ID)
		if parseErr != nil {
			return Err("community_invalid", nil)
		}
		err = account.UnpublishCommunitySkinWithToken(r.Ctx, api, access.AccessToken, id)
	default:
		return Err("community_invalid", nil)
	}
	if err != nil {
		return communityStoreReportError(err)
	}
	return OK(value)
}

func communityStoreKeyboardAccess(ctx context.Context, signedIn, anonymous *account.Session, backend account.SessionStoreBackend, allowAnonymous bool) (account.SharedAccessToken, error) {
	access, err := account.SharedAccessTokenIn(ctx, signedIn, anonymous, nil, nil)
	if err == account.Unauthorized {
		if ensureErr := account.EnsureAnonymousAccountIn(ctx, anonymous, backend); ensureErr != nil {
			return account.SharedAccessToken{}, ensureErr
		}
		access, err = account.SharedAccessTokenIn(ctx, signedIn, anonymous, nil, nil)
	}
	if err == nil && access.Anonymous && !allowAnonymous {
		return account.SharedAccessToken{}, account.Unauthorized
	}
	return access, err
}
