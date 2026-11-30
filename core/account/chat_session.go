package account

import "context"

func (s *Session) ChatModels(ctx context.Context) (ChatModels, error) {
	_, value, _, err := authenticatedWithUserAt(ctx, s, nil, false, func(api *BackendClient, token string) (ChatModels, error) { return api.ChatModels(ctx, token) })
	return value, err
}

func (s *Session) ChatModelsDetailed(ctx context.Context) (ChatModels, error) {
	_, value, _, err := authenticatedWithUserAt(ctx, s, nil, true, func(api *BackendClient, token string) (ChatModels, error) { return api.ChatModelsDetailed(ctx, token) })
	return value, err
}

func (s *Session) Chat(ctx context.Context, messages []ChatMessage, model string) (string, error) {
	_, value, _, err := authenticatedWithUserAt(ctx, s, nil, false, func(api *BackendClient, token string) (string, error) { return api.Chat(ctx, messages, model, token) })
	return value, err
}

func (s *Session) ChatChecked(ctx context.Context, messages []ChatMessage, model string) (string, error) {
	if err := PrepareChat(messages, model); err != nil {
		return "", err
	}
	_, value, _, err := authenticatedWithUserAt(ctx, s, nil, true, func(api *BackendClient, token string) (string, error) {
		return api.ChatDetailed(ctx, messages, model, token)
	})
	return value, err
}
