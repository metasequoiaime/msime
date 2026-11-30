package svc

import (
	"context"
	"errors"

	"msime/core/account"
	"msime/core/base/pathtrust"
	"msime/core/base/serde"
	"msime/core/plugins"
	"msime/core/router"
	"uuid"
)

type communityPluginInstallAction struct {
	_         serde.Serde  `serde:"PluginInstall,deny_unknown_fields"`
	Operation string       `serde:"operation"`
	ID        string       `serde:"id"`
	Kind      plugins.Kind `serde:"kind"`
	PluginID  string       `serde:"plugin_id"`
}

func communityInstallPlugin(ctx context.Context, rust router.Caller, session *account.Session, request communityRequest, reader plugins.Reader) (any, error) {
	var action communityPluginInstallAction
	if serde.Parse(request.Action, &action) != nil || request.StateRoot == nil {
		return nil, account.Invalid
	}
	id, err := uuid.Parse(action.ID)
	if err != nil {
		return nil, account.Invalid
	}
	download, err := session.DownloadCommunityPlugin(ctx, id)
	if err != nil {
		return nil, err
	}
	return communityInstallPluginDownload(ctx, rust, pathtrust.Join(*request.StateRoot, "plugins"), &download, action.Kind, action.PluginID, reader)
}

// 下载之后只处理这份字节，任何错误都不得重放整个 community 操作。
func communityInstallPluginDownload(ctx context.Context, rust router.Caller, root string, download *plugins.CommunityDownload, kind plugins.Kind, id string, reader plugins.Reader) (any, error) {
	archive, err := plugins.VerifyCommunityDownload(download, kind, id)
	if err != nil {
		return nil, err
	}
	pack, err := reader.ReadArchiveBytes(archive)
	if errors.Is(err, plugins.ErrNeedsNative) {
		pack, err = communityValidateNativePluginArchive(ctx, rust, archive, download, reader)
	}
	if err == nil {
		err = plugins.CheckCommunityPackage(pack, download)
	}
	if err == nil {
		err = pluginsInstallPackage(root, pack)
	}
	if err != nil {
		var failure *plugins.Error
		if errors.As(err, &failure) {
			return nil, err
		}
		return nil, &plugins.Error{Code: "storage"}
	}
	return pack.Summary, nil
}
