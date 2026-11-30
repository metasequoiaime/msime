package sync

import (
	"context"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"io"
	"maps"
	"slices"
	"uuid"

	"msime/core/account"
	"msime/core/skin/editor"
)

type PublishRequest struct {
	PackageID   string
	ID          uuid.UUID
	Name        string
	Description string
	Visibility  account.CandidateSkinVisibility
	Category    *string
}

type candidatePublisher interface {
	UserID() string
	WithCurrentLogin(func() error) error
	List(context.Context) ([]account.CandidateSkinLibraryEntry, error)
	Publish(context.Context, uuid.UUID, account.CandidateSkinContent, account.CandidateSkinVisibility, *string) (account.CandidateSkinItem, error)
	Replace(context.Context, uuid.UUID, account.CandidateSkinContent) (account.CandidateSkinItem, error)
	SetVisibility(context.Context, uuid.UUID, account.CandidateSkinVisibility) (account.CandidateSkinItem, error)
	SetCategory(context.Context, uuid.UUID, string) (account.CandidateSkinItem, error)
}

// PublishSkin 保留本地包与远端作品的关联，优先更新库里已有的作品。
func PublishSkin(ctx context.Context, root string, session *account.Session, request PublishRequest) (account.CandidateSkinItem, error) {
	return publishSkin(ctx, root, request, func() (candidatePublisher, error) {
		return session.CandidateSkinLibrary(ctx)
	})
}

func publishSkin(ctx context.Context, root string, request PublishRequest, login func() (candidatePublisher, error)) (account.CandidateSkinItem, error) {
	var item account.CandidateSkinItem
	err := withPublicationState(StatePath(root), func(state *publicationState, save func() error) error {
		pack, err := editor.PackPackage(root, request.PackageID, request.Visibility == "private", nil)
		if err != nil {
			return err
		}
		content := account.CandidateSkinContent{
			Name: request.Name, Description: request.Description, Manifest: pack.Manifest, Files: pack.Files,
		}
		localDigest, err := candidateRequestDigest("", "", pack.Manifest, pack.Files)
		if err != nil {
			return err
		}
		cloudDigest, err := candidateRequestDigest(content.Name, content.Description, pack.Manifest, pack.Files)
		if err != nil {
			return err
		}
		library, err := login()
		if err != nil {
			return err
		}
		state.bindUser(library.UserID())
		item, err = publishToLibrary(ctx, library, state.Packages[request.PackageID].CloudID, request, content)
		if err != nil {
			return err
		}
		return library.WithCurrentLogin(func() error {
			delete(state.Installed, request.PackageID)
			state.Packages[request.PackageID] = syncedPublication{
				CloudID: item.ID, CloudDigest: cloudDigest, LocalDigest: localDigest,
			}
			return save()
		})
	})
	return item, err
}

func publishToLibrary(ctx context.Context, library candidatePublisher, existing string, request PublishRequest, content account.CandidateSkinContent) (account.CandidateSkinItem, error) {
	if existing == "" {
		rows, err := library.List(ctx)
		if err != nil && !errors.Is(err, account.NotFound) {
			return account.CandidateSkinItem{}, err
		}
		for _, row := range rows {
			if row.PackageID == request.PackageID {
				existing = row.ID
				break
			}
		}
	}
	if existing != "" {
		id, err := uuid.Parse(existing)
		if err != nil {
			return account.CandidateSkinItem{}, account.Unavailable
		}
		item, err := updatePublishedSkin(ctx, library, id, request, content)
		if !errors.Is(err, account.NotFound) {
			return item, err
		}
	}
	return library.Publish(ctx, request.ID, content, request.Visibility, request.Category)
}

func updatePublishedSkin(ctx context.Context, library candidatePublisher, id uuid.UUID, request PublishRequest, content account.CandidateSkinContent) (account.CandidateSkinItem, error) {
	item, err := library.Replace(ctx, id, content)
	if err != nil {
		return item, err
	}
	if item.Visibility != request.Visibility {
		item, err = library.SetVisibility(ctx, id, request.Visibility)
		if err != nil {
			return item, err
		}
	}
	if request.Category != nil && (item.Category == nil || *item.Category != *request.Category) {
		return library.SetCategory(ctx, id, *request.Category)
	}
	return item, nil
}

func candidateRequestDigest(name, description, manifest string, files map[string]string) (string, error) {
	hash := sha256.New()
	for _, part := range []string{name, description, manifest} {
		_, _ = io.WriteString(hash, part)
		_, _ = hash.Write([]byte{0})
	}
	for _, path := range slices.Sorted(maps.Keys(files)) {
		data, err := base64.StdEncoding.Strict().DecodeString(files[path])
		if err != nil {
			return "", &editor.Failure{Code: "candidate_skin_image_invalid"}
		}
		sum := sha256.Sum256(data)
		_, _ = io.WriteString(hash, path+"\x00"+hex.EncodeToString(sum[:])+"\n")
	}
	return hex.EncodeToString(hash.Sum(nil)), nil
}
