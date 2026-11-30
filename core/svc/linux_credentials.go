//go:build linux && !android

package svc

import (
	"errors"

	"msime/core/base/sjson"
	"msime/core/providers/credentials"
	"msime/core/wire"
)

// This file is the linux_credentials area, crates/settings-host/src/linux_credentials.rs over core/providers/credentials: on Linux the AI, Tencent Cloud and voice credentials live in the user's provider services' owner-only files under $XDG_CONFIG_HOME/<client_directory> (inventory entries linux-provider-credentials-ai, -tencent and -voice), and these methods are the NSGo settings app's way to them. settings-host registers them on Linux only (registry.rs:68-76).
//
//   - linux.provider_credentials_status -> the status: which providers have a credential and what each is bound to, never a secret.
//   - linux.save_ai_credential {provider, endpoint, model, token?} and linux.clear_ai_credential {provider} -> the status.
//   - linux.save_tencent_credential {secret_id?, secret_key?, region} and linux.clear_tencent_credential -> the status.
//   - linux.save_voice_credential {kind, provider, endpoint, model, token?, app_key?, resource_id, auth_mode} and linux.clear_voice_credential {kind, provider} -> {status, serviceUpdated}.
//
// An absent secret keeps the stored one. Failures answer the file module's codes (provider_credentials_*). Secrets travel into this process and never back: no answer carries one.

func init() {
	addArea("linux_credentials", linuxCredentialsRegister)
}

// The registrations of linux_credentials.rs:321-360.
var linuxCredentialsSpecs = []Spec{
	{Name: "linux.provider_credentials_status", Shape: wire.ShapeVoid},
	{Name: "linux.save_ai_credential", Shape: wire.ShapeMulti, Args: []wire.Arg{{Name: "provider", Enc: wire.EncText}, {Name: "endpoint", Enc: wire.EncText}, {Name: "model", Enc: wire.EncText}, {Name: "token", Enc: wire.EncOptText}}},
	{Name: "linux.clear_ai_credential", Shape: wire.ShapeMulti, Args: []wire.Arg{{Name: "provider", Enc: wire.EncText}}},
	{Name: "linux.save_tencent_credential", Shape: wire.ShapeMulti, Args: []wire.Arg{{Name: "secret_id", Enc: wire.EncOptText}, {Name: "secret_key", Enc: wire.EncOptText}, {Name: "region", Enc: wire.EncText}}},
	{Name: "linux.clear_tencent_credential", Shape: wire.ShapeVoid},
	{Name: "linux.save_voice_credential", Shape: wire.ShapeMulti, Args: []wire.Arg{{Name: "kind", Enc: wire.EncText}, {Name: "provider", Enc: wire.EncText}, {Name: "endpoint", Enc: wire.EncText}, {Name: "model", Enc: wire.EncText}, {Name: "token", Enc: wire.EncOptText}, {Name: "app_key", Enc: wire.EncOptText}, {Name: "resource_id", Enc: wire.EncText}, {Name: "auth_mode", Enc: wire.EncText}}},
	{Name: "linux.clear_voice_credential", Shape: wire.ShapeMulti, Args: []wire.Arg{{Name: "kind", Enc: wire.EncText}, {Name: "provider", Enc: wire.EncText}}},
}

// linuxCredentialsArea is the area's handlers; systemctl runs systemctl --user for the voice save (credentials.SystemctlUser outside tests).
type linuxCredentialsArea struct {
	systemctl func(args ...string) bool
}

func linuxCredentialsRegister(c *wire.Core, _ *Deps) {
	(&linuxCredentialsArea{systemctl: credentials.SystemctlUser}).handle(c)
}

func (a *linuxCredentialsArea) handle(c *wire.Core) {
	handlers := map[string]HandlerFunc{
		"linux.provider_credentials_status": a.status,
		"linux.save_ai_credential":          a.saveAI,
		"linux.clear_ai_credential":         a.clearAI,
		"linux.save_tencent_credential":     a.saveTencent,
		"linux.clear_tencent_credential":    a.clearTencent,
		"linux.save_voice_credential":       a.saveVoice,
		"linux.clear_voice_credential":      a.clearVoice,
	}
	for _, spec := range linuxCredentialsSpecs {
		Handle(c, spec, handlers[spec.Name])
	}
}

// linuxCredentialsInDirectory is in_directory (linux_credentials.rs:216-228): the envelope of operation run in the user's credentials directory, a failure answered with its file module code (storage for one that has none). The value goes through serde_json::to_value, whose map sorts the members, so it is written with sorted keys rather than in the declaration order of the credentials package's structs; one that cannot be written is storage.
func linuxCredentialsInDirectory[T any](operation func(directory string) (T, error)) []byte {
	directory, err := credentials.ConfigDirectory()
	if err != nil {
		return linuxCredentialsErr(err)
	}
	value, err := operation(directory)
	if err != nil {
		return linuxCredentialsErr(err)
	}
	raw, err := sjson.Marshal(value)
	if err != nil {
		return linuxCredentialsErr(credentials.ErrStorage)
	}
	sorted, err := ParseValue(raw)
	if err != nil {
		return linuxCredentialsErr(credentials.ErrStorage)
	}
	return OK(sorted)
}

// linuxCredentialsErr is the envelope of a CredentialError.
func linuxCredentialsErr(err error) []byte {
	var e credentials.Error
	if !errors.As(err, &e) {
		e = credentials.ErrStorage
	}
	return Err(e.Code(), nil)
}

// status is linux.provider_credentials_status; its params are ignored, as the Rust handler ignores them (linux_credentials.rs:230-232).
func (a *linuxCredentialsArea) status(*Request) []byte {
	return linuxCredentialsInDirectory(credentials.StatusIn)
}

// linuxCredentialsSaveAI is SaveAi (linux_credentials.rs:168-176).
type linuxCredentialsSaveAI struct {
	_        Serde   `serde:"SaveAi,deny_unknown_fields"`
	Provider string  `serde:"provider"`
	Endpoint string  `serde:"endpoint"`
	Model    string  `serde:"model"`
	Token    *string `serde:"token,default"`
}

func (a *linuxCredentialsArea) saveAI(r *Request) []byte {
	var params linuxCredentialsSaveAI
	if env := r.Parse(&params); env != nil {
		return env
	}
	return linuxCredentialsInDirectory(func(directory string) (credentials.Status, error) {
		if err := credentials.SaveAIIn(directory, params.Provider, params.Endpoint, params.Model, params.Token); err != nil {
			return credentials.Status{}, err
		}
		return credentials.StatusIn(directory)
	})
}

// linuxCredentialsClearAI is ClearAi (linux_credentials.rs:178-182).
type linuxCredentialsClearAI struct {
	_        Serde  `serde:"ClearAi,deny_unknown_fields"`
	Provider string `serde:"provider"`
}

func (a *linuxCredentialsArea) clearAI(r *Request) []byte {
	var params linuxCredentialsClearAI
	if env := r.Parse(&params); env != nil {
		return env
	}
	return linuxCredentialsInDirectory(func(directory string) (credentials.Status, error) {
		if err := credentials.ClearAIIn(directory, params.Provider); err != nil {
			return credentials.Status{}, err
		}
		return credentials.StatusIn(directory)
	})
}

// linuxCredentialsSaveTencent is SaveTencent (linux_credentials.rs:184-192).
type linuxCredentialsSaveTencent struct {
	_         Serde   `serde:"SaveTencent,deny_unknown_fields"`
	SecretID  *string `serde:"secret_id,default"`
	SecretKey *string `serde:"secret_key,default"`
	Region    string  `serde:"region"`
}

func (a *linuxCredentialsArea) saveTencent(r *Request) []byte {
	var params linuxCredentialsSaveTencent
	if env := r.Parse(&params); env != nil {
		return env
	}
	return linuxCredentialsInDirectory(func(directory string) (credentials.Status, error) {
		if err := credentials.SaveTencentIn(directory, params.SecretID, params.SecretKey, params.Region); err != nil {
			return credentials.Status{}, err
		}
		return credentials.StatusIn(directory)
	})
}

// clearTencent is linux.clear_tencent_credential; its params are ignored, as the Rust handler ignores them (linux_credentials.rs:278-283).
func (a *linuxCredentialsArea) clearTencent(*Request) []byte {
	return linuxCredentialsInDirectory(func(directory string) (credentials.Status, error) {
		if err := credentials.ClearTencentIn(directory); err != nil {
			return credentials.Status{}, err
		}
		return credentials.StatusIn(directory)
	})
}

// linuxCredentialsSaveVoice is SaveVoice (linux_credentials.rs:194-207).
type linuxCredentialsSaveVoice struct {
	_          Serde   `serde:"SaveVoice,deny_unknown_fields"`
	Kind       string  `serde:"kind"`
	Provider   string  `serde:"provider"`
	Endpoint   string  `serde:"endpoint"`
	Model      string  `serde:"model"`
	Token      *string `serde:"token,default"`
	AppKey     *string `serde:"app_key,default"`
	ResourceID string  `serde:"resource_id"`
	AuthMode   string  `serde:"auth_mode"`
}

// saveVoice stores one voice credential and enables the voice socket unit (linux_credentials.rs:285-305); the kind is checked in the credentials directory, after its location.
func (a *linuxCredentialsArea) saveVoice(r *Request) []byte {
	var params linuxCredentialsSaveVoice
	if env := r.Parse(&params); env != nil {
		return env
	}
	return linuxCredentialsInDirectory(func(directory string) (credentials.VoiceSaveResponse, error) {
		kind, err := credentials.ParseVoiceKind(params.Kind)
		if err != nil {
			return credentials.VoiceSaveResponse{}, err
		}
		return credentials.SaveVoiceAndEnable(directory, credentials.VoiceCredential{
			Kind:       kind,
			Provider:   params.Provider,
			Endpoint:   params.Endpoint,
			Model:      params.Model,
			Token:      params.Token,
			AppKey:     params.AppKey,
			ResourceID: params.ResourceID,
			AuthMode:   params.AuthMode,
		}, a.systemctl)
	})
}

// linuxCredentialsClearVoice is ClearVoice (linux_credentials.rs:209-214).
type linuxCredentialsClearVoice struct {
	_        Serde  `serde:"ClearVoice,deny_unknown_fields"`
	Kind     string `serde:"kind"`
	Provider string `serde:"provider"`
}

func (a *linuxCredentialsArea) clearVoice(r *Request) []byte {
	var params linuxCredentialsClearVoice
	if env := r.Parse(&params); env != nil {
		return env
	}
	return linuxCredentialsInDirectory(func(directory string) (credentials.VoiceSaveResponse, error) {
		kind, err := credentials.ParseVoiceKind(params.Kind)
		if err != nil {
			return credentials.VoiceSaveResponse{}, err
		}
		return credentials.ClearVoiceAndReport(directory, kind, params.Provider)
	})
}
