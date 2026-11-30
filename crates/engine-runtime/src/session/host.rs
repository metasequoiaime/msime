//! 会话的宿主一侧，由 P1C-23 从 host-api 搬入：[`InputSession`](super::state::InputSession) 应用偏好、重建 Engine 时，在今天的时点把读写宿主状态的步骤交回宿主。
//!
//! 每个方法对应 host-api `HostSession` 里原来的一处宿主代码（插件表、语法模型和资源包的路径、本地翻译的取消、键音设置、完整偏好的镜像），方法体由宿主照原样实现。engine-runtime 只认打字子集，所以这些步骤要读的完整偏好（`plugins`、`local_translation` 的开关）由宿主自己从它那份里取：宿主与会话的 `requested` 和 `applied` 在每个方法被调用时都是对应的同一份偏好。

use crate::prefs::types::SentenceAssociationPreferences;
use crate::session::options::LanguageDictionaries;
use crate::session::state::InputSession;
use msime_engine::host::EngineOptions;
use std::path::{Path, PathBuf};

/// 会话在应用偏好时调用的宿主步骤。
pub trait SessionHost {
    /// 这个会话能用的粤拼、注音、笔画词库和五笔码表，按 `options` 里此刻的路径算（本平台发布包可以不内置哪些文件由宿主知道），决定方案回退。
    fn dictionaries(&self, options: &EngineOptions) -> LanguageDictionaries;

    /// 选中的语法模型装好后的文件路径，在宿主的状态目录下的资源包里找；没装时为空。
    fn collocation_model(&self, preferences: &SentenceAssociationPreferences) -> PathBuf;

    /// 重建时给插件表打戳并按戳填进 `options`（`/` 指令表、K 模式短语表、辅助码表、`@` 名单）。在换算定下辅助码设置之后、整句联想之前调用；打好的戳等 [`Self::commit_plugin_tables`] 再记下。
    fn stamp_plugin_tables(&mut self, options: &mut EngineOptions);

    /// 新 Engine 已经换上：记下 [`Self::stamp_plugin_tables`] 打的戳。
    fn commit_plugin_tables(&mut self);

    /// 会话刚把要应用的打字子集记成已应用的那份：宿主把它的完整偏好也记成已应用的那份（请求过偏好时是请求的那份，否则不变）。
    fn preferences_applied(&mut self);

    /// 内置音效包所在的目录，逐键重排在这里找随包的 ONNX 模型。
    fn sound_packs(&self) -> Option<&Path>;

    /// 按需下载的资源包所在的状态目录，不是绝对路径时为 `None`。
    fn state_root(&self) -> Option<&Path>;

    /// 落定重排模型接上没有，写一行诊断。只看候选的会话和开关关着的会话不写；`session` 是此刻的会话状态，`session.rerank` 说明接上的是哪个文件。
    fn report_settled_model(&self, session: &InputSession);

    /// 收到新的偏好快照、清掉旧云行之后，在使旧释义失效之前：本地翻译从开着变成关着时取消全部并卸载。新快照由宿主自己拿着，旧的是它此刻请求或已应用的那份。
    fn cancel_local_translation(&mut self);

    /// 会话刚把新快照记成请求的偏好：宿主把它拿着的完整快照也记成请求的那份。
    fn requested_replaced(&mut self);

    /// 按请求的偏好更新键音、旋律、上屏、成就和音乐设置：它们不是 Engine 状态，立刻生效。
    fn update_key_sound(&mut self);

    /// 偏好快照与上一份相同：只给音效包、效果包的清单重新盖戳，戳变了才重读效果包。
    fn restamp_key_sound(&mut self);
}

/// 会话的重排模型在哪些目录里找：`options` 的随包资源目录和辅助码回退目录，加上宿主给的内置音效包目录和状态目录。
pub(crate) fn rerank_locations<'a>(
    options: &'a EngineOptions,
    host: &'a impl SessionHost,
) -> crate::rerank::RerankLocations<'a> {
    crate::rerank::RerankLocations {
        resources: &options.resources,
        bundle: options.helpcode_fallback_resources.as_deref(),
        sound_packs: host.sound_packs(),
        state_root: host.state_root(),
    }
}
