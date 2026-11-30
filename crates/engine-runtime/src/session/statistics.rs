//! 会话的打字统计，由 P1C-24 从 host-api 搬入：选中的是第几个候选、哪些会话不记统计、上屏效率只在哪些宿主上计，以及「少按键」的全拼基准。攒批、写统计文件和统计开关仍在宿主（host-api 在 client-services 的 `TypingStatisticsStore` 之上），[`InputSession::dispatch`](crate::session::state::InputSession::dispatch) 在今天的时点经 [`StatisticsHost`] 交给它。

use crate::session::state::InputSession;
use crate::Action;
use msime_engine::host::EngineOptions;
use msime_engine::SchemeType;

/// 宿主在派发里记打字统计的那几步，[`InputSession::dispatch`](crate::session::state::InputSession::dispatch) 在今天的时点调用：派发前取选中的候选，派发后、`complete_transition` 之前先记效率再记位置，所以宿主满一批交出选词时看到的还是重建前的 `options`。
pub trait StatisticsHost {
    /// 派发选择前从视图里读出的那个候选，宿主写效率时用。
    type Efficiency;

    /// 选中的候选在派发前的样子，供上屏后计效率：只对 `Select` 和 `SelectAnyCandidate` 调用，在派发之前（派发之后它相对的视图已经没了）。不记统计的会话、统计关闭、不计效率的宿主或找不到这个候选时为 `None`。
    fn efficiency_candidate(
        &mut self,
        session: &InputSession,
        action: &Action,
    ) -> Option<Self::Efficiency>;

    /// 记下一次计入打字的上屏的效率，等下一次写统计时一起算。
    fn count_efficiency(&mut self, candidate: Self::Efficiency);

    /// 记下一次计入打字的选词上屏的位置（从 1 数）；攒满一批时交出去，这时读的 `session.options` 还是重建前的。
    fn count_selection(&mut self, session: &InputSession, position: usize);
}

/// The one-based position of the candidate an action is about, or `None` when it is not about one.
///
/// Both selection actions carry the absolute candidate index from the runtime's generation, so adding a view page offset would double-count candidates after the first page.
pub fn selected_position(action: &Action) -> Option<usize> {
    match action {
        // Candidate IDs carry the absolute index in the cached generation, even when the view only shows one page. Adding the page offset here counted every selection after the first page twice (and pushed it into the aggregate `beyond` bucket in typing statistics).
        Action::Select(id) => Some(id.index + 1),
        Action::SelectAnyCandidate(id) => Some(id.index + 1),
        _ => None,
    }
}

/// 上屏效率（少按键、联想、整句）只在 Android 上计：只有 Android 的统计页显示它，其他宿主不为它多查读音。测试里也打开，好覆盖计法：本 crate 的测试是 `test`，host-api 的测试经它的 dev-dependency 打开 `test-support`。
pub const COUNTS_COMMIT_EFFICIENCY: bool =
    cfg!(any(target_os = "android", test, feature = "test-support"));

/// Android 宿主在隐私模式和不学习的输入框里、鸿蒙和 iOS 宿主在隐私模式里经 `msime_client_set_private_session` 标出隐私会话；这时选词位置和上屏效率都不计（鸿蒙和 iOS 本来就不计上屏效率）。其他宿主不变。测试里的打开方式同 [`COUNTS_COMMIT_EFFICIENCY`]。
pub const PRIVATE_SESSIONS_SKIP_STATISTICS: bool = cfg!(any(
    target_os = "android",
    target_env = "ohos",
    target_os = "ios",
    test,
    feature = "test-support"
));

impl InputSession {
    /// 这个会话是否不记统计。`recorded_elsewhere` 是宿主知道的那一半：只看候选的会话（`preview`）和宿主声明由别的会话记统计的会话，在任何平台上都不计。其余只看宿主经 `msime_client_set_private_session` 标出的隐私会话（Android、鸿蒙与 iOS）：用户在设置里关掉学习不算，统计开着就照常计数。只在 [`PRIVATE_SESSIONS_SKIP_STATISTICS`] 时成立，其他宿主照旧计数。
    pub fn private_session(&self, recorded_elsewhere: bool) -> bool {
        recorded_elsewhere || (PRIVATE_SESSIONS_SKIP_STATISTICS && self.statistics_private)
    }
}

/// 用全拼打出 `text` 要按的键数，作为「少按键」的基准：只有拼音系方案（全拼含九键、双拼）有答案，双拼也按全拼计，这样统计页的「比全拼少按」对双拼用户才有意义。读音来自 Engine 的 `hanzi_to_pinyin`，它先查整词、再逐字回退。
pub fn spelling_keys(options: &EngineOptions, text: &str) -> Option<u64> {
    match SchemeType::from_u8(options.scheme)? {
        SchemeType::Quanpin | SchemeType::Shuangpin => {}
        _ => return None,
    }
    let reading = msime_engine::host::hanzi_to_pinyin(options, text);
    if reading.is_empty() {
        return None;
    }
    Some(
        reading
            .split('\'')
            .map(|syllable| syllable.bytes().filter(u8::is_ascii_alphabetic).count() as u64)
            .sum(),
    )
}
