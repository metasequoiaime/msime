// Package credentials is the Go port of crates/client-providers/src/credentials_file.rs and of the settings pages' endpoint and credential checks (crates/host-api/src/ffi/credentials.rs:89-111, crates/host-api/src/ffi/voice.rs:7-73).
//
// On Linux the network requests belong to the user's provider services: msime-linux-online-provider reads ai-provider.json and tencent-provider.json, and msime-linux-voice-provider reads voice-provider.json, all from $XDG_CONFIG_HOME/<client_directory> and on every request (inventory entries linux-provider-credentials-ai, -tencent and -voice). The file half of this package (Unix only) lets the settings pages write those files: owner-only 0600 files in a 0700 directory, at most 16 KiB, written to <name>.new in the opened directory and renamed over the file, with no lock, as the Rust writer does (credentials_file.rs:317-383). Validation mirrors the provider scripts' readers (load_private_config, load_ai_config, load_tencent_config, load_config), so a document written here is one the provider accepts; a single bad AI profile disables every provider in the file, so the AI file is validated as a whole.
//
// The settings pages only learn which providers have a credential and the endpoint and model each one is bound to; secrets travel from the page into this process and never back.
//
// The issue checks (TranslationEndpointIssue, VoiceEndpointIssue, VoiceCredentialIssue) are pure and build on every platform.
package credentials
