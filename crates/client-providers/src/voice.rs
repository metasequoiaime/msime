//! Host-independent voice session lifecycle. Audio and ASR transports are injected.
//!
//! [`controller`] drives one recognition session over an injected transport;
//! [`doubao_frame`] is the bounded decoder for one provider's wire format.
//! [`local_models`] installs the on-device models the `local` provider runs, and [`hotwords`] turns the user dictionary into their hotword list.
//! [`numbers`] 把不自带 ITN 的模型写出的汉字数字改成数字；[`punctuation`] 按用户选的语音标点方式处理最终文本。

pub mod controller;
pub mod doubao_frame;
pub mod hold_key_catalog;
pub mod hotwords;
pub mod language_catalog;
pub mod local_models;
pub mod numbers;
pub mod polish_catalog;
pub mod provider;
pub mod provider_catalog;
pub mod provider_settings;
pub mod punctuation;

/// Whether a host supplied voice operation identifier fits the shared wire contract.
pub fn is_valid_request_id(value: &str) -> bool {
    !value.is_empty() && value.len() <= 64 && crate::is_ascii_alphanumeric_dash(value)
}

/// Platform-injected streaming voice transport.
pub trait VoiceTransport {
    type Error;
    fn start(&mut self, generation: u64) -> Result<(), Self::Error>;
    fn send_audio(&mut self, generation: u64, pcm16_mono_16khz: &[u8]) -> Result<(), Self::Error>;
    fn finish(&mut self, generation: u64) -> Result<(), Self::Error>;
    fn cancel(&mut self, generation: u64) -> Result<(), Self::Error>;
}

/// The session lifecycle lives in `msime_engine_runtime::voice`; re-exported on its old path.
pub use msime_engine_runtime::voice::VoiceSessionState;

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn request_ids_are_non_empty_ascii_alphanumeric_dashes() {
        assert!(is_valid_request_id("fixture-request-1"));
        assert!(!is_valid_request_id(""));
        assert!(!is_valid_request_id("fixture_request"));
        assert!(!is_valid_request_id(&"x".repeat(65)));
    }
}

#[cfg(test)]
mod provider_catalog_tests;
