package account

import (
	"context"
	"maps"

	"msime/core/edition"
	"msime/core/prefs"
)

// 上传按原宿主、版本和服务端字段表过滤后的本地设置，并保留账号文档中其他设备的字段。
func (s *Session) UploadDesktopSettings(ctx context.Context, store *prefs.PreferencesStore, product *edition.Edition) (Preferences, error) {
	userID, _, generation, err := s.CredentialsWithGeneration(ctx, nil, nil)
	if err != nil {
		return Preferences{}, err
	}
	schema, err := s.PreferenceSchema(ctx)
	if err != nil {
		return Preferences{}, err
	}
	cloud, err := s.Preferences(ctx)
	if err != nil {
		return Preferences{}, err
	}
	local, err := store.Load()
	if err != nil {
		return Preferences{}, Storage
	}
	values := ExportDesktopSettings(local.Preferences)
	FilterUploadedSettings(product, values)
	for key := range values {
		if _, supported := schema.Fields[key]; !supported {
			delete(values, key)
		}
	}
	if len(values) == 0 {
		return Preferences{}, Unavailable
	}
	merged, err := MergePreferences(cloud, values, schema)
	if err != nil {
		return Preferences{}, err
	}
	return s.PutPreferencesWithGeneration(ctx, merged, generation, userID)
}

// 只准备 CAS 的修订号和偏好；实际写回仍由原宿主负责，换号或重新登录时拒绝交回结果。
func (s *Session) PrepareDesktopSettingsApply(ctx context.Context, store *prefs.PreferencesStore, product *edition.Edition, userID string, cloud Preferences) (uint64, prefs.Preferences, error) {
	cloud.Settings = maps.Clone(cloud.Settings)
	FilterDownloadedSettings(product, cloud.Settings)
	_, _, generation, err := s.CredentialsWithGeneration(ctx, nil, &userID)
	if err != nil {
		return 0, prefs.Preferences{}, err
	}
	schema, err := s.PreferenceSchema(ctx)
	if err != nil {
		return 0, prefs.Preferences{}, err
	}
	local, err := store.Load()
	if err != nil {
		return 0, prefs.Preferences{}, Storage
	}
	applied, err := ApplyDesktopSettings(local.Preferences, cloud, schema)
	if err != nil {
		return 0, prefs.Preferences{}, err
	}
	if err := s.WithGeneration(generation, &userID, func() error { return nil }); err != nil {
		return 0, prefs.Preferences{}, err
	}
	return local.Revision, applied.Preferences, nil
}
