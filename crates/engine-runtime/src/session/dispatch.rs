//! 会话的按键分派，由 P1C-24 从 host-api 的 `dispatch_value` 搬入：一次派发类调用里各步的先后（[`InputSession::dispatch`]）。宿主的步骤（偏好应用时的 [`SessionHost`]、打字统计的 [`StatisticsHost`]、内置反馈的 [`FeedbackConsumer`]）由同一个宿主对象在今天的时点给出。

use crate::lifecycle::{FeedbackConsumer, FeedbackCue, InputClass};
use crate::read_only;
use crate::session::host::SessionHost;
use crate::session::state::InputSession;
use crate::session::statistics::{selected_position, StatisticsHost};
use crate::{Action, CharacterWidth, DispatchFacts, Transition};

/// 一次派发的结果：交给宿主的 transition，加上调用方（host-api 的 transition JSON、engine-capi 的结果结构）要的派发事实。
#[derive(Debug)]
pub struct Dispatched {
    /// 收尾之后（全角转换、中英文之间加空格、脚本的 `before_commit` 改写之后）的 transition，就是宿主拿到的字节。
    pub transition: Transition,
    /// 这次调用的派发事实（`Runtime::facts`），在 `complete_transition` 之前读的。
    pub facts: DispatchFacts,
    /// 这次选中的候选在整代候选里的位置，从 1 数；不是选择时为 `None`。
    pub selected_position: Option<usize>,
    /// 这次有上屏，并且计入打字统计（不是计算器结果、命令、提及这类引擎生成的文本）。
    pub counts_as_typing: bool,
    /// 上屏效率记下的那一行的位置，从 1 数；这次不计效率时为 `None`。
    pub efficiency_rank: Option<usize>,
    /// FEEDBACK 下这次调用的打字特效（transition JSON 的 `feedback.typing_effect`）；没开 FEEDBACK 时为 `None`。
    pub typing_effect: Option<u32>,
    /// FEEDBACK 下内置消费者判定这次调用要出的声音；宿主的消费者已经按它出过声。
    pub sound_cue: Option<FeedbackCue>,
}

impl InputSession {
    /// 派发一个动作。`class` 只对命令 19、20 有值：动作同 Cancel、Finish，生命周期里的类别是 `HostCommit`（结束原因记 HostCommit）或 `FocusLoss`（上屏来源记 FocusLoss，不出声不画）。
    ///
    /// 选择加入生命周期的会话按这个顺序：调用前采样并发 `input` → `runtime.dispatch`（脚本的 `candidates` 在里面的 refresh 和展开之后）→ 统计 → 读派发事实 → `complete_transition`（全角转换、再中英文之间加空格都在这里，之后才是宿主拿到的字节，宿主再做简繁转换）→ `before_commit`（脚本可以改写 body）→ 其余事件和内置消费者 → 序列化（宿主做），FEEDBACK 开着时插入 `feedback`。没选择加入的会话只走原来的几步。
    pub fn dispatch<H>(
        &mut self,
        action: Action,
        class: Option<InputClass>,
        host: &mut H,
    ) -> Result<Dispatched, String>
    where
        H: SessionHost + StatisticsHost + FeedbackConsumer,
    {
        // 大写锁定改道先于其余处理，后面看到的都是改道后的动作。
        let action = self.caps_lock_punctuation(action);
        let action = self.runtime.candidate_shortcut(action);
        // 只读会话不改词库（#10945）：在快捷键改道之后拦，组字原样留着，见 `read_only::edits_dictionary`。
        if self.read_only_state && read_only::edits_dictionary(&action) {
            return Err(read_only::CANDIDATE_EDITING_UNAVAILABLE.to_owned());
        }
        let currency_punctuation = matches!(
            action,
            Action::Character { value: b'$', .. } | Action::Punctuation(b'$')
        );
        let pending = self.lifecycle_input(&action, class, host);
        // Which row the user reached for, read before dispatching because the view it is relative to is gone afterwards. Every platform host routes candidate selection through here, so counting it here covers all of them without a line of platform code; doing it per host would have meant six chances to forget.
        let position = selected_position(&action);
        let efficiency = position.and_then(|_| host.efficiency_candidate(self, &action));
        let result = self.runtime.dispatch(action).map_err(|e| e.to_string());
        // 报错前 runtime 可能已经改了组字，生命周期照样收尾。
        let mut result = self.lifecycle_on_error(pending, result, host)?;
        // Text the Engine generated (a calculator result, a command, a mention) was picked, not typed, and stays out of the statistics the way it stays out of learning.
        let counts_as_typing = result
            .commit_context
            .as_ref()
            .is_none_or(|context| context.typing_statistics);
        let counts_as_typing = result.commit.is_some() && counts_as_typing;
        let mut efficiency_rank = None;
        if counts_as_typing {
            // 先记效率再记位置：位置攒满一批会立刻写盘并带走待写的效率，这一次的效率要赶上同一批，否则进程在下一批之前被杀就丢了。
            if let Some(candidate) = efficiency {
                host.count_efficiency(candidate);
                efficiency_rank = position;
            }
            if let Some(position) = position {
                host.count_selection(self, position);
            }
        }
        let facts = self.runtime.facts();
        // 固定标点表返回全角人民币；半角只改本次 `$` 产生的尾巴，候选和短语里的符号保持原文。
        if currency_punctuation
            && result.view.character_width == CharacterWidth::Halfwidth
            && facts.tail_chars == 1
            && result.commit.as_deref().is_some_and(|c| c.ends_with('￥'))
        {
            // 光标后缀带着同一个单字尾巴，正文以 `￥` 结尾时它也以 `￥` 结尾；两者一起改写，`complete_transition` 核对时后缀仍是正文的真后缀。
            for text in result
                .commit
                .iter_mut()
                .chain(result.commit_cursor_suffix.iter_mut())
            {
                if text.ends_with('￥') {
                    text.truncate(text.len() - '￥'.len_utf8());
                    text.push('¥');
                }
            }
        }
        let mut result = self.complete_transition(host, result);
        // 脚本插件可能在这里改写上屏的 body（`before_commit`），宿主拿到的是改写之后的文本；引擎学习和 AI 上文已经按原文记下。
        let typing_effect = self.lifecycle_after(pending, facts, &mut result, host);
        let sound_cue = typing_effect
            .and(self.lifecycle.as_deref())
            .and_then(|state| state.sound_cue());
        Ok(Dispatched {
            transition: result,
            facts,
            selected_position: position,
            counts_as_typing,
            efficiency_rank,
            typing_effect,
            sound_cue,
        })
    }
}
