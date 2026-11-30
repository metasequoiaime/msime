package account

import (
	"context"

	"msime/core/base/sjson"
)

func (s *Session) PreferenceSchema(ctx context.Context) (PreferenceSchema, error) {
	_, value, _, err := authenticatedWithUserAt(ctx, s, nil, false, func(api *BackendClient, token string) (PreferenceSchema, error) {
		return api.PreferenceSchema(ctx, token)
	})
	return value, err
}

func (s *Session) Preferences(ctx context.Context) (Preferences, error) {
	_, value, _, err := authenticatedWithUserAt(ctx, s, nil, false, func(api *BackendClient, token string) (Preferences, error) { return api.Preferences(ctx, token) })
	return value, err
}

func (s *Session) PutPreferences(ctx context.Context, value Preferences) (Preferences, error) {
	if err := ValidatePreferences(value); err != nil {
		return Preferences{}, err
	}
	_, updated, _, err := authenticatedWithUserAt(ctx, s, nil, false, func(api *BackendClient, token string) (Preferences, error) {
		return api.PutPreferences(ctx, value, token)
	})
	return updated, err
}

func (s *Session) PutPreferencesChecked(ctx context.Context, value Preferences, expectedUserID *string) (Preferences, error) {
	if ValidatePreferences(value) != nil {
		return Preferences{}, Failure{Err: Invalid}
	}
	data, err := sjson.Marshal(value)
	if err != nil {
		return Preferences{}, Failure{Err: Invalid}
	}
	if len(data) > maxJSONBytes {
		return Preferences{}, TooLarge()
	}
	var expected *loginGeneration
	if expectedUserID != nil {
		_, _, generation, err := s.CredentialsWithGeneration(ctx, nil, expectedUserID)
		if err != nil {
			return Preferences{}, accountFailure(err, true)
		}
		expected = &loginGeneration{userID: *expectedUserID, generation: generation}
	}
	_, updated, _, err := authenticatedWithUserAt(ctx, s, expected, true, func(api *BackendClient, token string) (Preferences, error) {
		return api.PutPreferencesDetailed(ctx, value, token)
	})
	return updated, err
}

func (s *Session) PutPreferencesWithGeneration(ctx context.Context, value Preferences, generation uint64, userID string) (Preferences, error) {
	if err := ValidatePreferences(value); err != nil {
		return Preferences{}, err
	}
	_, updated, _, err := authenticatedWithUserAt(ctx, s, &loginGeneration{userID: userID, generation: generation}, false, func(api *BackendClient, token string) (Preferences, error) {
		return api.PutPreferences(ctx, value, token)
	})
	return updated, err
}
