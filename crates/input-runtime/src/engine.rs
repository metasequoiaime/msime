//! The engine boundary: the trait the runtime drives, and the `msime_engine::host::Session` implementation of it.

use super::*;

#[derive(Debug, thiserror::Error)]
pub enum RuntimeError {
    #[error("candidate page size must be between 1 and 10")]
    InvalidPageSize,
    #[error("candidate belongs to an expired view or another session")]
    StaleCandidate,
    #[error("nine-key spelling belongs to an expired view or another session")]
    StaleNineKeySpelling,
    #[error("session identity exhausted")]
    IdentityExhausted,
    #[error("cannot replace an engine while composition is active")]
    CompositionActive,
    #[error("nine-key mode requires the quanpin or zhuyin scheme")]
    InvalidNineKeyScheme,
    #[error("punctuation action requires an ASCII punctuation character")]
    InvalidPunctuation,
    #[error("engine action failed: {0}")]
    Engine(String),
}

pub trait InputEngine {
    /// 隐私输入禁止上屏后联想；不提供该能力的引擎没有状态可清。
    fn set_prediction_allowed(&mut self, _allowed: bool) {}
    /// 上屏后联想的词库续写多取一池留给模型排序，runtime 挂上或拿掉逐键打分器、换引擎时下发；没有联想的引擎忽略它。
    fn set_prediction_pool(&mut self, _enabled: bool) {}
    /// 整句读法至少解出几条留给逐键打分器比较（[`msime_engine::ordering::SENTENCE_POOL`]），0 是引擎的默认条数；时机同 [`Self::set_prediction_pool`]。没有整句的引擎忽略它。
    fn set_sentence_pool(&mut self, _paths: usize) {}
    /// 拼整句时给前缀打分的模型（[`msime_engine::ordering::SentenceScorer`]），时机同 [`Self::set_sentence_pool`]。没有整句的引擎忽略它。
    fn set_sentence_scorer(
        &mut self,
        _scorer: Option<std::sync::Arc<dyn msime_engine::ordering::SentenceScorer>>,
    ) {
    }
    /// 按模型给刚上屏之后的联想排序，`before` 是这次上屏之前的文字；每次上屏只排一次。返回显示的行变了没有，没有联想的引擎什么都不做。
    fn order_prediction(&mut self, _scorer: &mut dyn CandidateScorer, _before: &str) -> bool {
        false
    }
    /// Ends the committed-word context the Engine learns and ranks against. Engines without one ignore it.
    fn reset_context(&mut self) {}
    /// The committed text the Engine's neural sentence models condition on, pushed by the runtime whenever the text it keeps changes. Engines without such models ignore it.
    fn set_rescoring_context(&mut self, _context: &str) {}
    /// 首页放得下几行，runtime 建立、换引擎和改每页候选数时都把自己的分页下发给它；没有按切分查词库的引擎忽略它。
    fn set_first_page_rows(&mut self, _rows: usize) {}
    /// Moves the caret prefix decoding answers for; `None` returns to the end of the composition. Engines without
    /// prefix decoding ignore it and report nothing pending below.
    fn set_caret(&mut self, _caret: Option<usize>) {}
    /// 下一次 `character` 的触点；没有触点纠错的引擎忽略它。
    fn set_key_touch(&mut self, _touch: Option<msime_engine::touch::KeyTouch>) {}
    /// 触屏宿主注册的字母键几何，`None` 清除；没有触点纠错的引擎忽略它。
    fn set_key_geometry(&mut self, _geometry: Option<Arc<msime_engine::touch::KeyGeometry>>) {}
    fn prefix_end(&self) -> usize {
        0
    }
    fn pending_suffix(&self) -> String {
        String::new()
    }
    /// Whether an apostrophe is input to the open local mode (`3jin'g`, `/fyhello'world`) rather than punctuation that ends it. Engines without such modes answer no.
    fn takes_local_separator(&self) -> bool {
        false
    }
    /// The `/fy` translation request, the only request a local mode makes. Engines without the command answer none.
    fn command_translation_query(&self) -> Option<CommandTranslationQuery> {
        None
    }
    /// Put a translation of the live `/fy` text first; false for a stale query. Engines without the command refuse it.
    fn apply_command_translation(
        &mut self,
        _query: &CommandTranslationQuery,
        _translation: &str,
    ) -> bool {
        false
    }
    /// 脚本插件在 `/` 模式里的指令；没有 `/` 模式的引擎忽略它。
    fn set_plugin_commands(&mut self, _commands: &[PluginCommand]) -> Result<(), RuntimeError> {
        Ok(())
    }
    /// 插件指令要宿主去问的那一次；没有 `/` 模式的引擎永远没有。
    fn plugin_command_query(&self) -> Option<PluginCommandQuery> {
        None
    }
    /// 生效的插件指令里 `trigger` 的标题；没有 `/` 模式的引擎永远没有。
    fn plugin_command_title(&self, _trigger: &str) -> Option<&str> {
        None
    }
    /// 把插件给的行（文本，插件注释）放到 `/` 列表前面；过期的查询返回 false。没有 `/` 模式的引擎一律拒绝。
    fn apply_plugin_command_rows(
        &mut self,
        _query: &PluginCommandQuery,
        _rows: &[(String, String)],
    ) -> bool {
        false
    }
    /// 内置剪贴板 `/` 指令要宿主查历史的那一次；没有 `/` 模式的引擎永远没有。
    fn clipboard_command_query(&self) -> Option<ClipboardCommandQuery> {
        None
    }
    /// 将宿主筛选好的剪贴板行放到 `/` 列表前面；过期的查询返回 false。
    fn apply_clipboard_command_rows(
        &mut self,
        _query: &ClipboardCommandQuery,
        _rows: &[ClipboardCommandRow],
    ) -> bool {
        false
    }
    /// 第 `index` 条候选对应的剪贴板完整原文。
    fn clipboard_commit_text(&self, _index: usize) -> Option<&str> {
        None
    }
    fn reset_cache(&mut self) -> Result<(), RuntimeError> {
        Err(RuntimeError::Engine(
            "Engine cache reset is unsupported".into(),
        ))
    }
    /// 按现在的整句池和整句打分器重解当前组字，见 [`crate::Runtime::settle_deferred_scorer`]。
    fn recompute_candidates(&mut self) -> Result<(), RuntimeError> {
        Err(RuntimeError::Engine(
            "Engine candidate recompute is unsupported".into(),
        ))
    }
    /// 把在线行（来源码，同 `EngineSnapshot::candidate_sources`）照原样放回当前组字的候选，见 [`crate::Runtime::settle_deferred_scorer`]。
    fn restore_online_rows(&mut self, _rows: &[(String, u8)]) {}
    /// Remove cached rows for one online provider (host source 0 = cloud, 1 = AI).
    fn clear_online_candidates(&mut self, _source: u8) -> Result<(), RuntimeError> {
        Err(RuntimeError::Engine(
            "Online candidate clearing is unsupported".into(),
        ))
    }
    /// Whether the host allows the cloud provider to reserve its stable candidate seat.
    fn set_cloud_candidates_enabled(&mut self, _enabled: bool) -> Result<(), RuntimeError> {
        Ok(())
    }
    fn set_paired_punctuation_enabled(&mut self, _enabled: bool) -> Result<(), RuntimeError> {
        Ok(())
    }
    fn balance_paired_punctuation_after_auto_close(
        &mut self,
        _opening: u8,
    ) -> Result<(), RuntimeError> {
        Ok(())
    }
    fn set_punctuation_lock(&mut self, _lock: u8) -> Result<(), RuntimeError> {
        Ok(())
    }
    fn set_dedicated_english(&mut self, _enabled: bool) -> Result<(), RuntimeError> {
        Ok(())
    }
    fn set_nine_key_enabled(&mut self, _enabled: bool) -> Result<(), RuntimeError> {
        Err(RuntimeError::Engine("Nine-key mode is unsupported".into()))
    }
    /// 触屏的组码网格（九键、14 键），`None` 不用网格；没有九宫格的引擎不支持。
    fn set_key_grid(&mut self, _grid: Option<KeyGrid>) -> Result<(), RuntimeError> {
        Err(RuntimeError::Engine("Key grids are unsupported".into()))
    }
    /// 14 键的一键，`letter` 是这一组里的任一字母；没有网格的引擎不处理。
    fn grid_key(&mut self, _letter: u8) -> Result<EngineResult, RuntimeError> {
        Ok(EngineResult {
            handled: false,
            has_commit: false,
            commit: String::new(),
            diagnostic: String::new(),
        })
    }
    /// Replace the `/` mode's command table. Engines without the mode ignore it.
    fn set_command_table(&mut self, _table: &[CommandTableEntry]) -> Result<(), RuntimeError> {
        Ok(())
    }
    /// 替换宿主给的辅助码表；`None` 回到方案自己的表。没有辅助码的引擎忽略它。
    fn set_helpcode_table(&mut self, _table: Option<SharedKeymap>) -> Result<(), RuntimeError> {
        Ok(())
    }
    /// 替换 K 模式的宿主短语表。没有这个模式的引擎忽略它。
    fn set_quick_phrase_table(&mut self, _table: &[QuickPhraseEntry]) -> Result<(), RuntimeError> {
        Ok(())
    }
    /// Replace the `@` mode's name list. Engines without the mode ignore it.
    fn set_mention_entries(&mut self, _entries: &[MentionEntry]) -> Result<(), RuntimeError> {
        Ok(())
    }
    /// Offer the places after the `@` mode's name list. Engines without the mode ignore it.
    fn set_mention_places(&mut self, _enabled: bool) -> Result<(), RuntimeError> {
        Ok(())
    }
    /// Ask for candidates withheld from the first answer, reporting whether the list grew. The
    /// default answers no, which is what an engine that already returns everything it has means.
    fn expand_initial_candidates(&mut self) -> Result<bool, RuntimeError> {
        Ok(false)
    }
    fn choose_nine_key_spelling(&mut self, _index: usize) -> Result<EngineResult, RuntimeError> {
        Err(RuntimeError::Engine(
            "Nine-key spelling selection is unsupported".into(),
        ))
    }
    /// 十四／十八键网格辅助码的分隔符、确定字母和清除；没有网格辅助码的引擎不处理。
    fn grid_helpcode(&mut self, _op: GridHelpcodeOp) -> Result<EngineResult, RuntimeError> {
        Ok(EngineResult {
            handled: false,
            has_commit: false,
            commit: String::new(),
            diagnostic: String::new(),
        })
    }
    /// 九宫格候选只留单字、按笔顺前缀筛选；没有九宫格的引擎不支持。
    fn set_nine_key_filter(
        &mut self,
        _single_character: bool,
        _strokes: &str,
    ) -> Result<EngineResult, RuntimeError> {
        Err(RuntimeError::Engine(
            "Nine-key candidate filters are unsupported".into(),
        ))
    }
    /// 引擎持有的明确选词门禁；默认适配器沿用普通确认规则。
    fn requires_candidate_selection(&self) -> bool {
        false
    }

    /// 可选的中英混合滑行；未实现的适配器保持不处理。
    fn bilingual_glide(
        &mut self,
        _keyboard: &GlideKeyboard,
        _points: &[GlidePoint],
    ) -> Result<EngineResult, RuntimeError> {
        Ok(EngineResult {
            handled: false,
            ..EngineResult::default()
        })
    }

    /// 滑行的一笔；没有滑行输入的引擎不处理。
    fn glide(
        &mut self,
        _keyboard: &GlideKeyboard,
        _points: &[GlidePoint],
    ) -> Result<EngineResult, RuntimeError> {
        Ok(EngineResult {
            handled: false,
            has_commit: false,
            commit: String::new(),
            diagnostic: String::new(),
        })
    }

    /// 可选的双拼滑行，包含分号韵母键。
    fn glide_with_final_key(
        &mut self,
        _keyboard: &GlideKeyboard,
        _semicolon: (f32, f32),
        _points: &[GlidePoint],
    ) -> Result<EngineResult, RuntimeError> {
        Ok(EngineResult::default())
    }
    fn snapshot(&self) -> Result<EngineSnapshot, RuntimeError>;
    /// 后续按键能继续当前五笔混输拼音时保留组字；没有混输的引擎沿用顶字。
    fn wubi_pinyin_continues(&self, _value: u8, _shift: bool) -> bool {
        false
    }
    /// 顶字关掉、混输开着时，让完整四码后的下一个字母并进混输串，而不是被四码上限挡掉。没有混输的引擎什么也不做。
    fn allow_wubi_mixed_extension(&mut self) -> bool {
        false
    }
    /// 五笔拼音混输是否打开。顶字关掉时，混输关着就没有地方容纳第五个字母，仍要顶字上屏；混输开着才让它并进混输串。
    fn wubi_mixed_pinyin(&self) -> bool {
        false
    }
    /// 九宫格组码到上限时，这一键能不能先选掉首选再接着打。`grid_key` 为真时 `value` 来自 `grid_key`，否则来自 `character`。没有九宫格的引擎没有上限。
    fn grid_limit_pick_ready(&self, _value: u8, _grid_key: bool) -> bool {
        false
    }
    fn character(&mut self, value: u8, shift: bool) -> Result<EngineResult, RuntimeError>;
    fn command(&mut self, command: Command) -> Result<EngineResult, RuntimeError>;
    fn segment_command(&mut self, command: SegmentCommand) -> Result<EngineResult, RuntimeError> {
        let snapshot = self.snapshot()?;
        let has_segment_boundaries = !snapshot.segment_raw_boundaries.is_empty();
        let fallback = match command {
            SegmentCommand::Backspace => Command::Backspace,
            SegmentCommand::MoveLeft => Command::MoveLeft,
            SegmentCommand::MoveRight => Command::MoveRight,
        };
        let caret = snapshot.caret_position as u64;
        let steps = match command {
            SegmentCommand::Backspace | SegmentCommand::MoveLeft => snapshot
                .segment_raw_boundaries
                .iter()
                .rev()
                .find(|&&boundary| boundary < caret)
                .map_or(1, |&boundary| (caret - boundary) as usize),
            SegmentCommand::MoveRight => snapshot
                .segment_raw_boundaries
                .iter()
                .find(|&&boundary| boundary > caret)
                .map_or(1, |&boundary| (boundary - caret) as usize),
        };
        let mut result = EngineResult {
            handled: false,
            has_commit: false,
            commit: String::new(),
            diagnostic: String::new(),
        };
        for _ in 0..steps {
            result = self.command(fallback)?;
        }
        if matches!(command, SegmentCommand::Backspace) && has_segment_boundaries {
            let after = self.snapshot()?;
            if needs_dangling_segment_delimiter_backspace(&after.editing_text, after.caret_position)
            {
                // The boundary is owned by Engine; remove only the separator
                // left adjacent to the new caret through Engine's command path.
                result = self.command(Command::Backspace)?;
            }
        }
        Ok(result)
    }
    fn select(&mut self, index: usize) -> Result<EngineResult, RuntimeError>;
    /// 整句改字的左移，进入改字时从引擎的第 `index` 个候选开始。没有整句改字的引擎当作普通的改字命令。
    fn conversion_left_from(&mut self, _index: usize) -> Result<EngineResult, RuntimeError> {
        self.command(Command::ConversionLeft)
    }
    fn pin_candidate(&mut self, _index: usize) -> Result<EngineResult, RuntimeError> {
        Err(RuntimeError::Engine(
            "Candidate pinning is unsupported".into(),
        ))
    }
    fn remove_candidate(&mut self, _index: usize) -> Result<EngineResult, RuntimeError> {
        Err(RuntimeError::Engine(
            "Candidate removal is unsupported".into(),
        ))
    }
    fn fix_candidate_position(
        &mut self,
        _index: usize,
        _position: u8,
    ) -> Result<EngineResult, RuntimeError> {
        Err(RuntimeError::Engine(
            "Candidate position fixing is unsupported".into(),
        ))
    }
    fn clear_candidate_position(&mut self, _index: usize) -> Result<EngineResult, RuntimeError> {
        Err(RuntimeError::Engine(
            "Candidate position clearing is unsupported".into(),
        ))
    }
    fn select_edge(
        &mut self,
        index: usize,
        edge: CandidateEdge,
    ) -> Result<EngineResult, RuntimeError>;
    fn finish(&mut self, index: usize) -> Result<EngineResult, RuntimeError>;
    fn punctuation(&mut self, value: u8) -> Result<EngineResult, RuntimeError>;
}

#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub enum SegmentCommand {
    Backspace,
    MoveLeft,
    MoveRight,
}

impl InputEngine for Session {
    fn set_prediction_allowed(&mut self, allowed: bool) {
        Session::set_prediction_allowed(self, allowed);
    }
    fn set_prediction_pool(&mut self, enabled: bool) {
        Session::set_prediction_pool(self, enabled);
    }
    fn set_sentence_pool(&mut self, paths: usize) {
        Session::set_sentence_pool(self, paths);
    }
    fn set_sentence_scorer(
        &mut self,
        scorer: Option<std::sync::Arc<dyn msime_engine::ordering::SentenceScorer>>,
    ) {
        Session::set_sentence_scorer(self, scorer);
    }
    fn order_prediction(&mut self, scorer: &mut dyn CandidateScorer, before: &str) -> bool {
        Session::order_prediction(self, scorer, before)
    }
    fn reset_context(&mut self) {
        Session::reset_context(self);
    }
    fn set_rescoring_context(&mut self, context: &str) {
        Session::set_rescoring_context(self, context);
    }
    fn set_first_page_rows(&mut self, rows: usize) {
        Session::set_first_page_rows(self, rows);
    }
    fn set_caret(&mut self, caret: Option<usize>) {
        Session::set_caret(self, caret);
    }
    fn set_key_touch(&mut self, touch: Option<msime_engine::touch::KeyTouch>) {
        Session::set_key_touch(self, touch);
    }
    fn set_key_geometry(&mut self, geometry: Option<Arc<msime_engine::touch::KeyGeometry>>) {
        Session::set_key_geometry(self, geometry);
    }
    fn prefix_end(&self) -> usize {
        Session::prefix_end(self)
    }
    fn pending_suffix(&self) -> String {
        Session::pending_suffix(self)
    }
    fn takes_local_separator(&self) -> bool {
        Session::takes_local_separator(self)
    }
    fn command_translation_query(&self) -> Option<CommandTranslationQuery> {
        Session::command_translation_query(self)
    }
    fn apply_command_translation(
        &mut self,
        query: &CommandTranslationQuery,
        translation: &str,
    ) -> bool {
        Session::apply_command_translation(self, query, translation)
    }
    fn set_plugin_commands(&mut self, commands: &[PluginCommand]) -> Result<(), RuntimeError> {
        Session::set_plugin_commands(self, commands)
            .map_err(|error| RuntimeError::Engine(error.to_string()))
    }
    fn plugin_command_query(&self) -> Option<PluginCommandQuery> {
        Session::plugin_command_query(self)
    }
    fn plugin_command_title(&self, trigger: &str) -> Option<&str> {
        Session::plugin_command_title(self, trigger)
    }
    fn apply_plugin_command_rows(
        &mut self,
        query: &PluginCommandQuery,
        rows: &[(String, String)],
    ) -> bool {
        Session::apply_plugin_command_rows(self, query, rows)
    }
    fn clipboard_command_query(&self) -> Option<ClipboardCommandQuery> {
        Session::clipboard_command_query(self)
    }
    fn apply_clipboard_command_rows(
        &mut self,
        query: &ClipboardCommandQuery,
        rows: &[ClipboardCommandRow],
    ) -> bool {
        Session::apply_clipboard_command_rows(self, query, rows)
    }
    fn clipboard_commit_text(&self, index: usize) -> Option<&str> {
        Session::clipboard_commit_text(self, index)
    }
    fn reset_cache(&mut self) -> Result<(), RuntimeError> {
        Session::reset_cache(self);
        Ok(())
    }
    fn recompute_candidates(&mut self) -> Result<(), RuntimeError> {
        Session::recompute_candidates(self);
        Ok(())
    }
    fn restore_online_rows(&mut self, rows: &[(String, u8)]) {
        Session::restore_online_rows(self, rows);
    }
    fn clear_online_candidates(&mut self, source: u8) -> Result<(), RuntimeError> {
        Session::clear_online_candidates(self, source)
            .map_err(|error| RuntimeError::Engine(error.to_string()))
    }
    fn set_cloud_candidates_enabled(&mut self, enabled: bool) -> Result<(), RuntimeError> {
        Session::set_cloud_candidates_enabled(self, enabled);
        Ok(())
    }
    fn set_paired_punctuation_enabled(&mut self, enabled: bool) -> Result<(), RuntimeError> {
        Session::set_paired_punctuation_enabled(self, enabled)
            .map_err(|e| RuntimeError::Engine(e.to_string()))
    }
    fn balance_paired_punctuation_after_auto_close(
        &mut self,
        opening: u8,
    ) -> Result<(), RuntimeError> {
        Session::balance_paired_punctuation_after_auto_close(self, opening)
            .map_err(|e| RuntimeError::Engine(e.to_string()))
    }
    fn set_punctuation_lock(&mut self, lock: u8) -> Result<(), RuntimeError> {
        Session::set_punctuation_lock(self, lock).map_err(|e| RuntimeError::Engine(e.to_string()))
    }
    fn set_dedicated_english(&mut self, enabled: bool) -> Result<(), RuntimeError> {
        Session::set_dedicated_english(self, enabled)
            .map_err(|e| RuntimeError::Engine(e.to_string()))
    }
    fn set_nine_key_enabled(&mut self, enabled: bool) -> Result<(), RuntimeError> {
        Session::set_nine_key_enabled(self, enabled)
            .map_err(|e| RuntimeError::Engine(e.to_string()))
    }
    fn set_key_grid(&mut self, grid: Option<KeyGrid>) -> Result<(), RuntimeError> {
        Session::set_key_grid(self, grid).map_err(|e| RuntimeError::Engine(e.to_string()))
    }
    fn grid_key(&mut self, letter: u8) -> Result<EngineResult, RuntimeError> {
        Session::grid_key(self, letter).map_err(|e| RuntimeError::Engine(e.to_string()))
    }
    fn set_command_table(&mut self, table: &[CommandTableEntry]) -> Result<(), RuntimeError> {
        Session::set_command_table(self, table).map_err(|e| RuntimeError::Engine(e.to_string()))
    }
    fn set_quick_phrase_table(&mut self, table: &[QuickPhraseEntry]) -> Result<(), RuntimeError> {
        Session::set_quick_phrase_table(self, table)
            .map_err(|e| RuntimeError::Engine(e.to_string()))
    }
    fn set_helpcode_table(&mut self, table: Option<SharedKeymap>) -> Result<(), RuntimeError> {
        Session::set_helpcode_table(self, table).map_err(|e| RuntimeError::Engine(e.to_string()))
    }
    fn set_mention_entries(&mut self, entries: &[MentionEntry]) -> Result<(), RuntimeError> {
        Session::set_mention_entries(self, entries).map_err(|e| RuntimeError::Engine(e.to_string()))
    }
    fn set_mention_places(&mut self, enabled: bool) -> Result<(), RuntimeError> {
        Session::set_mention_places(self, enabled).map_err(|e| RuntimeError::Engine(e.to_string()))
    }
    fn expand_initial_candidates(&mut self) -> Result<bool, RuntimeError> {
        Session::expand_initial_candidates(self).map_err(|e| RuntimeError::Engine(e.to_string()))
    }
    fn choose_nine_key_spelling(&mut self, index: usize) -> Result<EngineResult, RuntimeError> {
        Session::choose_nine_key_spelling(self, index)
            .map_err(|e| RuntimeError::Engine(e.to_string()))
    }
    fn grid_helpcode(&mut self, op: GridHelpcodeOp) -> Result<EngineResult, RuntimeError> {
        Session::grid_helpcode(self, op).map_err(|e| RuntimeError::Engine(e.to_string()))
    }
    fn set_nine_key_filter(
        &mut self,
        single_character: bool,
        strokes: &str,
    ) -> Result<EngineResult, RuntimeError> {
        Session::set_nine_key_filter(self, single_character, strokes)
            .map_err(|e| RuntimeError::Engine(e.to_string()))
    }
    fn glide(
        &mut self,
        keyboard: &GlideKeyboard,
        points: &[GlidePoint],
    ) -> Result<EngineResult, RuntimeError> {
        Session::glide(self, keyboard, points).map_err(|e| RuntimeError::Engine(e.to_string()))
    }

    fn glide_with_final_key(
        &mut self,
        keyboard: &GlideKeyboard,
        semicolon: (f32, f32),
        points: &[GlidePoint],
    ) -> Result<EngineResult, RuntimeError> {
        Session::glide_with_final_key(self, keyboard, semicolon, points)
            .map_err(|e| RuntimeError::Engine(e.to_string()))
    }

    fn bilingual_glide(
        &mut self,
        keyboard: &GlideKeyboard,
        points: &[GlidePoint],
    ) -> Result<EngineResult, RuntimeError> {
        Session::bilingual_glide(self, keyboard, points)
            .map_err(|e| RuntimeError::Engine(e.to_string()))
    }
    fn requires_candidate_selection(&self) -> bool {
        Session::requires_candidate_selection(self)
    }
    fn punctuation(&mut self, value: u8) -> Result<EngineResult, RuntimeError> {
        Session::punctuation(self, value).map_err(|error| RuntimeError::Engine(error.to_string()))
    }
    fn snapshot(&self) -> Result<EngineSnapshot, RuntimeError> {
        Session::snapshot(self).map_err(|error| RuntimeError::Engine(error.to_string()))
    }
    fn wubi_pinyin_continues(&self, value: u8, shift: bool) -> bool {
        Session::wubi_pinyin_continues(self, value, shift)
    }
    fn wubi_mixed_pinyin(&self) -> bool {
        Session::wubi_mixed_pinyin(self)
    }
    fn allow_wubi_mixed_extension(&mut self) -> bool {
        Session::allow_wubi_mixed_extension(self)
    }
    fn grid_limit_pick_ready(&self, value: u8, grid_key: bool) -> bool {
        Session::grid_limit_pick_ready(self, value, grid_key)
    }
    fn character(&mut self, value: u8, shift: bool) -> Result<EngineResult, RuntimeError> {
        Session::character(self, value, shift)
            .map_err(|error| RuntimeError::Engine(error.to_string()))
    }
    fn command(&mut self, command: Command) -> Result<EngineResult, RuntimeError> {
        Session::command(self, command).map_err(|error| RuntimeError::Engine(error.to_string()))
    }
    fn select(&mut self, index: usize) -> Result<EngineResult, RuntimeError> {
        Session::select(self, index).map_err(|error| RuntimeError::Engine(error.to_string()))
    }
    fn conversion_left_from(&mut self, index: usize) -> Result<EngineResult, RuntimeError> {
        Session::conversion_left_from(self, index)
            .map_err(|error| RuntimeError::Engine(error.to_string()))
    }
    fn pin_candidate(&mut self, index: usize) -> Result<EngineResult, RuntimeError> {
        Session::pin_candidate(self, index).map_err(|e| RuntimeError::Engine(e.to_string()))
    }
    fn remove_candidate(&mut self, index: usize) -> Result<EngineResult, RuntimeError> {
        Session::remove_candidate(self, index).map_err(|e| RuntimeError::Engine(e.to_string()))
    }
    fn fix_candidate_position(
        &mut self,
        index: usize,
        position: u8,
    ) -> Result<EngineResult, RuntimeError> {
        Session::fix_candidate_position(self, index, position)
            .map_err(|e| RuntimeError::Engine(e.to_string()))
    }
    fn clear_candidate_position(&mut self, index: usize) -> Result<EngineResult, RuntimeError> {
        Session::clear_candidate_position(self, index)
            .map_err(|e| RuntimeError::Engine(e.to_string()))
    }
    fn finish(&mut self, index: usize) -> Result<EngineResult, RuntimeError> {
        Session::finish(self, index).map_err(|error| RuntimeError::Engine(error.to_string()))
    }
    fn select_edge(
        &mut self,
        index: usize,
        edge: CandidateEdge,
    ) -> Result<EngineResult, RuntimeError> {
        Session::select_edge(self, index, edge)
            .map_err(|error| RuntimeError::Engine(error.to_string()))
    }
}
