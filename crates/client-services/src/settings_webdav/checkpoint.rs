//! 事件链的拉取断点。一轮的请求额度或密文上限拉不完整条链时，下一轮从已经验证到的事件接着拉。
use super::*;

const CHECKPOINT_FILE: &str = "settings-sync-checkpoint";

/// 只是拉取进度，不是基线：合并仍以 [`StoredState`] 为准，读不出或对不上时丢掉重拉。
#[derive(Debug, Serialize, Deserialize)]
#[serde(deny_unknown_fields)]
struct Checkpoint {
    version: u64,
    relay: String,
    space: String,
    device: String,
    /// 从哪个已确认事件开始验证的（它的摘要）；首次加入时为空。
    anchor: String,
    event: SettingsSyncEvent,
}

fn anchor(known: Option<&SettingsSyncEvent>) -> Result<String, SettingsWebDavError> {
    Ok(known
        .map(SettingsSyncEvent::head)
        .transpose()?
        .unwrap_or_default())
}

impl SettingsWebDav {
    fn load_checkpoint(&self, device: &str, anchor: &str) -> Option<SettingsSyncEvent> {
        let bytes = self
            .storage()
            .read_private(CHECKPOINT_FILE, STATE_LIMIT)
            .ok()??;
        let checkpoint: Checkpoint = serde_json::from_slice(&bytes).ok()?;
        let matches = checkpoint.version == 1
            && checkpoint.relay == self.config.url()
            && checkpoint.space == self.config.space()
            && checkpoint.device == device
            && checkpoint.anchor == anchor;
        (matches && checkpoint.event.to_json().is_ok()).then_some(checkpoint.event)
    }

    /// 拉取并验证 `known` 之后的事件；中途停下也留住已经验证的部分。
    pub(super) fn pull_log(
        &self,
        device: &str,
        cipher: &SettingsSyncCipher,
        log: &log::EventLog<'_>,
        known: Option<&SettingsSyncEvent>,
    ) -> Result<Option<SettingsSyncEvent>, SettingsWebDavError> {
        let anchor = anchor(known)?;
        let resume = self.load_checkpoint(device, &anchor);
        let mut reached = None;
        let result = log.pull(cipher, known, resume.as_ref(), &mut reached);
        let saved = match reached {
            Some(event) => self.save_private_json(
                CHECKPOINT_FILE,
                &Checkpoint {
                    version: 1,
                    relay: self.config.url().to_owned(),
                    space: self.config.space(),
                    device: device.to_owned(),
                    anchor,
                    event,
                },
                STATE_LIMIT,
            ),
            None => Ok(()),
        };
        let latest = result?;
        saved?;
        Ok(latest)
    }

    /// 基线已经推进到链头，断点不再有用。
    pub(super) fn clear_checkpoint(&self) -> Result<(), SettingsWebDavError> {
        self.remove_private(CHECKPOINT_FILE)
    }
}
