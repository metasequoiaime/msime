package account

import "context"

func (s *Session) SetClipboardEnabled(ctx context.Context, enabled bool) error {
	_, _, _, err := authenticatedWithUserAt(ctx, s, nil, false, func(api *BackendClient, token string) (struct{}, error) {
		return struct{}{}, api.SetClipboardEnabled(ctx, enabled, token)
	})
	return err
}

func (s *Session) DeleteClipboard(ctx context.Context, id *string) error {
	_, _, _, err := authenticatedWithUserAt(ctx, s, nil, false, func(api *BackendClient, token string) (struct{}, error) {
		return struct{}{}, api.DeleteClipboard(ctx, id, token)
	})
	return err
}

func (s *Session) PinClipboard(ctx context.Context, id string, pinned bool) error {
	_, _, _, err := authenticatedWithUserAt(ctx, s, nil, false, func(api *BackendClient, token string) (struct{}, error) {
		return struct{}{}, api.PinClipboard(ctx, id, pinned, token)
	})
	return err
}

func (s *Session) SetClipboardRetention(ctx context.Context, days uint32) error {
	_, _, _, err := authenticatedWithUserAt(ctx, s, nil, false, func(api *BackendClient, token string) (struct{}, error) {
		return struct{}{}, api.SetClipboardRetention(ctx, days, token)
	})
	return err
}
