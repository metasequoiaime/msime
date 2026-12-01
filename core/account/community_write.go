package account

import (
	"context"
	"net/http"
	"uuid"

	"msime/core/base/serde"
)

func (s *Session) rateCommunityItem(ctx context.Context, path string, id uuid.UUID, stars uint8) error {
	type rating struct {
		_     serde.Serde `serde:"CommunityRatingResponse,deny_unknown_fields"`
		Stars uint8       `serde:"stars" json:"stars"`
	}
	_, _, _, err := authenticatedWithUserAt(ctx, s, nil, false, func(api *BackendClient, token string) (rating, error) {
		if id == uuid.Nil() || stars < 1 || stars > 5 {
			return rating{}, Invalid
		}
		result, err := requestJSON[rating](ctx, api, http.MethodPut, path+"/"+id.String()+"/rating", &token, rating{Stars: stars}, jsonPolicy(), false)
		if err == nil && result.Stars != stars {
			err = Unavailable
		}
		return result, err
	})
	return err
}

func (s *Session) deleteCommunityItem(ctx context.Context, expected *loginGeneration, path string, id uuid.UUID) error {
	if id == uuid.Nil() {
		return Invalid
	}
	type deletion struct {
		_       serde.Serde `serde:"CommunityDeletionResponse,deny_unknown_fields"`
		Deleted bool        `serde:"deleted"`
	}
	_, _, _, err := authenticatedWithUserAt(ctx, s, expected, false, func(api *BackendClient, token string) (deletion, error) {
		result, err := requestJSON[deletion](ctx, api, http.MethodDelete, path+"/"+id.String(), &token, nil, jsonPolicy(), false)
		if err == nil && !result.Deleted {
			err = Unavailable
		}
		return result, err
	})
	return err
}

func rateCommunityItemWithToken(ctx context.Context, c *BackendClient, path, token string, id uuid.UUID, stars uint8) error {
	type rating struct {
		_     serde.Serde `serde:"CommunityRatingResponse,deny_unknown_fields"`
		Stars uint8       `serde:"stars" json:"stars"`
	}
	if id == uuid.Nil() || stars < 1 || stars > 5 {
		return Invalid
	}
	result, err := requestJSON[rating](ctx, c, http.MethodPut, path+"/"+id.String()+"/rating", &token, rating{Stars: stars}, jsonPolicy(), false)
	if err == nil && result.Stars != stars {
		err = Unavailable
	}
	return err
}

func deleteCommunityItemWithToken(ctx context.Context, c *BackendClient, path, token string, id uuid.UUID) error {
	if id == uuid.Nil() {
		return Invalid
	}
	type deletion struct {
		_       serde.Serde `serde:"CommunityDeletionResponse,deny_unknown_fields"`
		Deleted bool        `serde:"deleted"`
	}
	result, err := requestJSON[deletion](ctx, c, http.MethodDelete, path+"/"+id.String(), &token, nil, jsonPolicy(), false)
	if err == nil && !result.Deleted {
		err = Unavailable
	}
	return err
}
