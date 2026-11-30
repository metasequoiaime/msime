//! 已按具体场景、步骤和旧宿主实测核实的正式 ABI 边界；其它差异继续失败。

// 只列已经核实的正式宿主边界；每个场景仍实际尝试，能够完全回放后必须从这里移除。
pub(super) const G1_EXCEPTIONS: &[(&str, &str)] = &[
    ("mixed_expressive_learning", "session/options.rs:36-74的桌面混输英文最短前缀固定5，不读较小的minimum_prefix；Core较短输入中的英文行在正式偏好不可达。 当前l14旧宿主逐步实测与G1一致；只允许此场景12处精确差异，长度不同处另锁定完整Core/G1数组。"),
    ("nine_key_learning_and_management", "桌面英文最短前缀固定5；runtime.rs:3809-3839拒绝越界管理操作，Core只unhandled。session/options.rs:762,894固定句子备选，runtime.rs:1191按宿主页尺寸设置首屏，步骤25/26/29的米好仍在候选中但排序不同。 当前l14旧宿主逐步实测与G1一致；只允许此场景51处精确差异，长度不同处另锁定完整Core/G1数组。"),
    ("nine_key_learning_disabled", "session/options.rs:36-74的桌面混输英文最短前缀固定5，不读较小的minimum_prefix；Core较短输入中的英文行在正式偏好不可达。 当前l14旧宿主逐步实测与G1一致；只允许此场景3处精确差异，长度不同处另锁定完整Core/G1数组。"),
    ("nine_key_session", "桌面英文最短前缀固定5；runtime.rs:3800-3839和runtime.rs:3824-3831拒绝失效候选/拼写身份；session/state.rs:178-193延后组字中的方案切换，runtime.rs:2333拒绝在组字中换引擎。Core立即清空切换；不提前Cancel或吞掉模式错误。 当前l14旧宿主逐步实测与G1一致；只允许此场景47处精确差异，长度不同处另锁定完整Core/G1数组。"),
    ("online_learning_rules", "session/candidates.rs:800-823的云占位及session/options.rs:762,894固定句子备选，步骤7新增的倪好走句子来源，选中后的个人上下文日志也随实际候选来源记录；不改成相邻索引或删除日志。 当前l14旧宿主逐步实测与G1一致；只允许此场景10处精确差异，长度不同处另锁定完整Core/G1数组。"),
    ("personal_context_break_scheme_switch", "runtime.rs:2348保留客户端已上屏上下文，新引擎继续按原上下文学习；Core的switch_scheme清上下文。步骤6的个人上下文与pick_transitions按旧正式宿主实测固定；reset_cache不能替代reset_context。 当前l14旧宿主逐步实测与G1一致；只允许此场景5处精确差异，长度不同处另锁定完整Core/G1数组。"),
    ("remove_quanpin", "步骤1/3的空闲或越界删除由runtime.rs:3809-3822报StaleCandidate，Core只unhandled；有效删除、可选的置顶及后续日志继续按原顺序执行。 当前l14旧宿主逐步实测与G1一致；只允许此场景4处精确差异，长度不同处另锁定完整Core/G1数组。"),
    ("remove_quanpin_after_pin", "步骤1/3的空闲或越界删除由runtime.rs:3809-3822报StaleCandidate，Core只unhandled；有效删除、可选的置顶及后续日志继续按原顺序执行。 当前l14旧宿主逐步实测与G1一致；只允许此场景4处精确差异，长度不同处另锁定完整Core/G1数组。"),
    ("remove_shuangpin", "步骤1/3的空闲或越界删除由runtime.rs:3809-3822报StaleCandidate，Core只unhandled；有效删除、可选的置顶及后续日志继续按原顺序执行。 当前l14旧宿主逐步实测与G1一致；只允许此场景4处精确差异，长度不同处另锁定完整Core/G1数组。"),
    ("remove_shuangpin_after_pin", "步骤1/3的空闲或越界删除由runtime.rs:3809-3822报StaleCandidate，Core只unhandled；有效删除、可选的置顶及后续日志继续按原顺序执行。 当前l14旧宿主逐步实测与G1一致；只允许此场景4处精确差异，长度不同处另锁定完整Core/G1数组。"),
    ("remove_wubi", "步骤1/3的空闲或越界删除由runtime.rs:3809-3822报StaleCandidate，Core只unhandled；有效删除、可选的置顶及后续日志继续按原顺序执行。 当前l14旧宿主逐步实测与G1一致；只允许此场景4处精确差异，长度不同处另锁定完整Core/G1数组。"),
    ("remove_wubi_after_pin", "步骤1/3的空闲或越界删除由runtime.rs:3809-3822报StaleCandidate，Core只unhandled；有效删除、可选的置顶及后续日志继续按原顺序执行。 当前l14旧宿主逐步实测与G1一致；只允许此场景4处精确差异，长度不同处另锁定完整Core/G1数组。"),
    ("ri_finish_helpcode_dedicated_english", "步骤5 finish(9999)：旧宿主和G1的Finish只结束当前高亮行，没有Core按越界索引finish的等价入口；不能用9999次导航伪造调用。此前步骤1只有固定句子备选差异。 当前l14旧宿主逐步实测与G1一致；只允许此场景1处精确差异，长度不同处另锁定完整Core/G1数组。"),
    ("ri_local_mode_markers", "session/options.rs:180-202在缺msime-others.db时关闭emoji/kaomoji模式；Core直接会话仍进入缺库模式并报诊断。步骤15-26的视图、编辑和诊断分歧均按真实旧宿主执行固定，不伪造资源。 当前l14旧宿主逐步实测与G1一致；只允许此场景54处精确差异，长度不同处另锁定完整Core/G1数组。"),
    ("ri_microsoft_semicolon_editing", "runtime.rs:4101-4103继续路由Core放过的ASCII分号为中文标点并完成组字；session/options.rs:762,894固定句子备选。只固定原场景中分号提交的后续状态和候选差异，不改变微软键位或Core输入。 当前l14旧宿主逐步实测与G1一致；只允许此场景25处精确差异，长度不同处另锁定完整Core/G1数组。"),
    ("ri_raw_edit_wubi", "步骤5仍在ka组字时切回全拼：session/state.rs:178-193延后应用，Core立即清空切换。使用原夹具SQLite的逐字节五笔文件副本完成正式冷准备，不制造词库行。 当前l14旧宿主逐步实测与G1一致；只允许此场景4处精确差异，长度不同处另锁定完整Core/G1数组。"),
    ("ri_session_a_resources", "session/candidates.rs:800-823保留云候选座位，初始为云占位，回包后按正式宿主顺序放在第二位；不能删掉占位或改写回包来源。 当前l14旧宿主逐步实测与G1一致；只允许此场景2处精确差异，长度不同处另锁定完整Core/G1数组。"),
    ("typo_learning", "session/options.rs:762,894固定句子备选，Core默认的较小备选集合没有对应关闭偏好；升级前后相关候选全部字段固定。 当前l14旧宿主逐步实测与G1一致；只允许此场景2处精确差异，长度不同处另锁定完整Core/G1数组。"),
    ("typo_suppression", "engine/src/host/options.rs:473固定learn_typed_spellings_on_enter=true；Core默认为false。正式enter_learns_english_word是包含专用英文的总开关，关闭会改变Core原来开启的专用英文学词契约，不能只为对齐关闭总开关。原样提交shabg产生的英文操作日志按实际旧宿主固定。 当前l14旧宿主逐步实测与G1一致；只允许此场景2处精确差异，长度不同处另锁定完整Core/G1数组。"),
    ("typo_suppression_learning_off", "engine/src/host/options.rs:473固定learn_typed_spellings_on_enter=true；Core默认为false。正式enter_learns_english_word是包含专用英文的总开关，关闭会改变Core原来开启的专用英文学词契约，不能只为对齐关闭总开关。原样提交shabg产生的英文操作日志按实际旧宿主固定。 当前l14旧宿主逐步实测与G1一致；只允许此场景1处精确差异，长度不同处另锁定完整Core/G1数组。"),
    ("typo_upgrade_survival", "session/options.rs:762,894固定句子备选，engine/src/host/options.rs:473固定回车原样学词；只固定升级前后候选及额外shabg英文操作行，中文纠错学习和代次重放仍全量对照。 当前l14旧宿主逐步实测与G1一致；只允许此场景5处精确差异，长度不同处另锁定完整Core/G1数组。"),
    ("wubi_select_and_gates", "已通过正式偏好关闭四码自动提交和第五码顶字；runtime.rs:4468的(top_commit_enabled || !mixed_pinyin)仍在混输关时顶字，之后撇号经runtime.rs:4101-4103提交标点。Core原场景拒绝第五码；不翻转混输设置绕过该契约。 当前l14旧宿主逐步实测与G1一致；只允许此场景14处精确差异，长度不同处另锁定完整Core/G1数组。"),
    ("zh_bpmf_enter_commits_converted", "runtime.rs:4230-4241把CommitCandidate解释为SelectHighlighted：无打开列表时先选择高亮候选进入改字列表，Core的底层CommitCandidate直接上屏转换文本。没有跳过该正式选择编排的同义输入命令，不改用CommitRaw冒充。 当前l14旧宿主逐步实测与G1一致；只允许此场景11处精确差异，长度不同处另锁定完整Core/G1数组。"),
    ("zh_bpmf_list_digit_zero_composes", "runtime.rs:4104-4113把已打开注音列表上Core放过的第二次空格解释为选择高亮行，关闭列表；随后数字继续按真实拼写符号处理。Core character入口只unhandled并保留列表，没有偏好能关闭这层正式选择编排。 当前l14旧宿主逐步实测与G1一致；只允许此场景23处精确差异，长度不同处另锁定完整Core/G1数组。"),
    ("zh_bpmf_list_select_no_commit", "runtime.rs:4230-4241把CommitCandidate解释为SelectHighlighted：无打开列表时先选择高亮候选进入改字列表，Core的底层CommitCandidate直接上屏转换文本。没有跳过该正式选择编排的同义输入命令，不改用CommitRaw冒充。 当前l14旧宿主逐步实测与G1一致；只允许此场景7处精确差异，长度不同处另锁定完整Core/G1数组。"),
    ("zh_bpmf_space_opens_list", "runtime.rs:4104-4113把已打开注音列表上Core放过的第二次空格解释为选择高亮行，关闭列表；随后数字继续按真实拼写符号处理。Core character入口只unhandled并保留列表，没有偏好能关闭这层正式选择编排。 当前l14旧宿主逐步实测与G1一致；只允许此场景7处精确差异，长度不同处另锁定完整Core/G1数组。"),
    ("typo_gating_mask_all", "crates/engine-runtime/src/session/options.rs:762,894固定开启sentence_alternatives，Core默认只取单句解码备选；不存在对应关闭偏好。 当前l14旧宿主在原夹具完整步骤实测，相关候选字段逐值与G1核对；只允许此场景2处精确候选差异，长度不同处另锁定完整Core/G1数组。"),
    ("typo_gating_mask_off", "crates/engine-runtime/src/session/options.rs:762,894固定开启sentence_alternatives，Core默认只取单句解码备选；不存在对应关闭偏好。 当前l14旧宿主在原夹具完整步骤实测，相关候选字段逐值与G1核对；只允许此场景2处精确候选差异，长度不同处另锁定完整Core/G1数组。"),
    ("typo_gating_mask_table", "crates/engine-runtime/src/session/options.rs:762,894固定开启sentence_alternatives，Core默认只取单句解码备选；不存在对应关闭偏好。 当前l14旧宿主在原夹具完整步骤实测，相关候选字段逐值与G1核对；只允许此场景2处精确候选差异，长度不同处另锁定完整Core/G1数组。"),
    ("typo_gating_shuangpin", "crates/engine-runtime/src/session/options.rs:762,894固定开启sentence_alternatives，Core默认只取单句解码备选；不存在对应关闭偏好。 当前l14旧宿主在原夹具完整步骤实测，相关候选字段逐值与G1核对；只允许此场景1处精确候选差异，长度不同处另锁定完整Core/G1数组。"),
    ("typo_learning_disabled", "crates/engine-runtime/src/session/options.rs:762,894固定开启sentence_alternatives，Core默认只取单句解码备选；不存在对应关闭偏好。 当前l14旧宿主在原夹具完整步骤实测，相关候选字段逐值与G1核对；只允许此场景1处精确候选差异，长度不同处另锁定完整Core/G1数组。"),
    ("typo_noisy_channel", "crates/engine-runtime/src/session/options.rs:762,894固定开启sentence_alternatives，Core默认只取单句解码备选；不存在对应关闭偏好。 当前l14旧宿主在原夹具完整步骤实测，相关候选字段逐值与G1核对；只允许此场景1处精确候选差异，长度不同处另锁定完整Core/G1数组。"),
    ("sp_xiaohe_delimited_no_helpcode", "crates/engine-runtime/src/session/options.rs:762,894固定开启sentence_alternatives，Core默认只取单句解码备选；不存在对应关闭偏好。 当前l14旧宿主在原夹具完整步骤实测，相关候选字段逐值与G1核对；只允许此场景2处精确候选差异，长度不同处另锁定完整Core/G1数组。"),
    ("sp_xiaohe_trailing_helpcode", "crates/engine-runtime/src/session/options.rs:762,894固定开启sentence_alternatives，Core默认只取单句解码备选；不存在对应关闭偏好。 当前l14旧宿主在原夹具完整步骤实测，相关候选字段逐值与G1核对；只允许此场景2处精确候选差异，长度不同处另锁定完整Core/G1数组。"),
    ("segmentation_contract", "crates/engine-runtime/src/session/options.rs:762,894固定开启sentence_alternatives，Core默认只取单句解码备选；不存在对应关闭偏好。 当前l14旧宿主在原夹具完整步骤实测，相关候选字段逐值与G1核对；只允许此场景10处精确候选差异，长度不同处另锁定完整Core/G1数组。"),
    ("mixed_expressive_missing_emoji_table", "桌面英文最短混输前缀由crates/engine-runtime/src/session/options.rs:36-74固定为5，Core较短前缀不可经正式偏好达到；不伪造英文词库行。 当前l14旧宿主在原夹具完整步骤实测，相关候选字段逐值与G1核对；只允许此场景5处精确候选差异，长度不同处另锁定完整Core/G1数组。"),
    ("mixed_expressive_missing_kaomoji_table", "桌面英文最短混输前缀由crates/engine-runtime/src/session/options.rs:36-74固定为5，Core较短前缀不可经正式偏好达到；不伪造英文词库行。 当前l14旧宿主在原夹具完整步骤实测，相关候选字段逐值与G1核对；只允许此场景1处精确候选差异，长度不同处另锁定完整Core/G1数组。"),
    ("online_mixed_english_ai_first", "正式云开关启用crates/engine/src/session/candidates.rs:800-823的占位，桌面英文最短前缀固定5；不删除占位或改变Core输入。 当前l14旧宿主在原夹具完整步骤实测，相关候选字段逐值与G1核对；只允许此场景7处精确候选差异，长度不同处另锁定完整Core/G1数组。"),
    ("online_rows_across_compositions", "正式云开关启用crates/engine/src/session/candidates.rs:800-823的占位，crates/engine-runtime/src/session/options.rs:762,894固定开启句子备选；Core没有这些宿主编排。 当前l14旧宿主在原夹具完整步骤实测，相关候选字段逐值与G1核对；只允许此场景6处精确候选差异，长度不同处另锁定完整Core/G1数组。"),
    ("ri_partial_selection_caret", "crates/engine-runtime/src/session/options.rs:762,894固定开启sentence_alternatives，Core默认只取单句解码备选；不存在对应关闭偏好。 当前l14旧宿主在原夹具完整步骤实测，相关候选字段逐值与G1核对；只允许此场景2处精确候选差异，长度不同处另锁定完整Core/G1数组。"),
    ("personal_context_break_edge_selection", "crates/engine-runtime/src/session/options.rs:762,894固定开启sentence_alternatives，Core默认只取单句解码备选；不存在对应关闭偏好。 当前l14旧宿主在原夹具完整步骤实测，相关候选字段逐值与G1核对；只允许此场景1处精确候选差异，长度不同处另锁定完整Core/G1数组。"),
    ("wubi_mixed_backspace_resets_fallback", "步骤1/2/3的混输拼音反查码注释：engine/src/host/session.rs:350-389始终给拼音来源附五笔码，不受wubi_code_hint管；Core快照没有这层宿主注释。 当前l14旧宿主按原夹具完整回放，每一处相关字段已与G1差异记录逐值核对；只允许这3处差异。"),
    ("wubi_mixed_tail_after_selection", "步骤1的混输拼音反查码注释：engine/src/host/session.rs:350-389按五笔宿主的拼音来源附反查码，不受wubi_code_hint管；Core快照没有这层注释。 当前l14旧宿主按原夹具完整回放，每一处相关字段已与G1差异记录逐值核对；只允许这1处差异。"),
    ("wubi_mixed_unmatched_code", "步骤1/2的混输拼音反查码注释：engine/src/host/session.rs:350-389按五笔宿主的拼音来源附反查码，不受wubi_code_hint管；Core快照没有这层注释。 当前l14旧宿主按原夹具完整回放，每一处相关字段已与G1差异记录逐值核对；只允许这2处差异。"),
    ("wubi_mixed_matched_code", "步骤4第五码a：已通过正式偏好关闭四码自动提交和第五码顶字；runtime.rs:3925-3929仍在四码完整、混输开启时放开扩展，Core拒绝并保留wqaa。 当前l14旧宿主按原夹具完整回放，每一处相关字段已与G1差异记录逐值核对；只允许这5处差异。"),
    ("wubi_mixed_live_toggle", "步骤2/4在niha组字中打开混输：session/state.rs:178-193,356-450等待组字空闲应用；Core立即生效。 当前l14旧宿主按原夹具完整回放，每一处相关字段已与G1差异记录逐值核对；只允许这2处差异。"),
    ("local_unicode_shuangpin_switch", "步骤2切换方案：session/state.rs:178-193等待组字空闲，正式宿主保留U与unicode模式，Core立即清空切换。 当前l14旧宿主按原夹具完整回放，每一处相关字段已与G1差异记录逐值核对；只允许这7处差异。"),
    ("ri_xiaohe_semicolon_rejected", "步骤2的character分号：runtime.rs:4101-4103把Core放过的ASCII标点继续路由，提交你；并结束组字；Core只unhandled。 当前l14旧宿主按原夹具完整回放，每一处相关字段已与G1差异记录逐值核对；只允许这7处差异。"),
    ("ri_live_punctuation_toggle", "步骤5关闭中文标点后的逗号：session/state.rs:146改走PunctuationAscii，runtime.rs:3680-3724先完成高亮候选再追加ASCII逗号；Core只unhandled。步骤6随后Cancel的handled差异也固定。 当前l14旧宿主按原夹具完整回放，每一处相关字段已与G1差异记录逐值核对；只允许这8处差异。"),
    ("ri_fixed_position_quanpin", "步骤2/3固定位置0/6：runtime.rs:3834-3839报正式范围错误，Core只unhandled。当前l14旧msime_client_fix_candidate_position原夹具前四步实测同G1两次拒绝且视图不变，步骤4合法位置1仍正常生效；只允许四处error/handled差异，后续步骤仍全量对照。"),
    ("ri_fixed_position_shuangpin", "步骤2/3固定位置0/6：runtime.rs:3834-3839报正式范围错误，Core只unhandled。当前l14旧msime_client_fix_candidate_position原夹具前四步实测同G1两次拒绝且视图不变，步骤4合法位置1仍正常生效；只允许四处error/handled差异，后续步骤仍全量对照。"),
    ("ri_fixed_position_wubi", "步骤2/3固定位置0/6：runtime.rs:3834-3839报正式范围错误，Core只unhandled。当前l14旧msime_client_fix_candidate_position原夹具前四步实测同G1两次拒绝且视图不变，步骤4合法位置1仍正常生效；只允许四处error/handled差异，后续步骤仍全量对照。"),
    ("ri_english_pin_replay_dedicated", "步骤4专用英文pin(999)：runtime.rs:3809-3822报StaleCandidate，Core只unhandled。当前l14旧msime_client_pin_candidate在原夹具前四步实测同G1；步骤3有效置顶help生效，越界拒绝不改he和候选顺序，只允许两处error/handled差异。"),
    ("ri_english_pin_replay_temporary", "步骤4临时英文pin(999)：runtime.rs:3809-3822报StaleCandidate，Core只unhandled。当前l14旧msime_client_pin_candidate在原夹具前四步实测同G1；步骤3有效置顶help生效，越界拒绝不改Yhe和候选顺序，只允许两处error/handled差异。"),
    ("remove_english_mixed", "步骤2 remove candidate word=help：桌面混输英文最短前缀固定5，he没有正式候选help。当前l14旧宿主在原夹具的同一步实测all_candidates确无目标，不能制造索引调用另一种操作。只允许此前1处精确视图差异，再固定于该词和步骤停止；不是对其它缺候选自动豁免。"),
    ("remove_english_mixed_after_pin", "步骤2 pin candidate word=help：桌面混输英文最短前缀固定5，he没有正式候选help。当前l14旧宿主在原夹具的同一步实测all_candidates确无目标，不能制造索引调用另一种操作。只允许此前1处精确视图差异，再固定于该词和步骤停止；不是对其它缺候选自动豁免。"),
    ("ri_english_fixed_slot_mixed", "步骤2 fix_position candidate word=help：桌面混输英文最短前缀固定5，he没有正式候选help。当前l14旧宿主在原夹具的同一步实测all_candidates确无目标，不能制造索引调用另一种操作。只允许此前1处精确视图差异，再固定于该词和步骤停止；不是对其它缺候选自动豁免。"),
    ("ri_mixed_english_pin", "步骤2 pin candidate word=help：桌面混输英文最短前缀固定5，he没有正式候选help。当前l14旧宿主在原夹具的同一步实测all_candidates确无目标，不能制造索引调用另一种操作。只允许此前1处精确视图差异，再固定于该词和步骤停止；不是对其它缺候选自动豁免。"),
    ("temp_japanese_mode", "步骤5 select candidate word=か：夹具没有日文模型，正式宿主关闭临时日文并保留Rka普通文本。当前l14旧宿主在原夹具的同一步实测all_candidates确无目标，不能制造索引调用另一种操作。只允许此前7处精确视图差异，再固定于该词和步骤停止；不是对其它缺候选自动豁免。"),
    ("temp_japanese_from_shuangpin", "步骤3 select candidate word=か：夹具没有日文模型，正式宿主关闭临时日文并保留Rka普通文本。当前l14旧宿主在原夹具的同一步实测all_candidates确无目标，不能制造索引调用另一种操作。只允许此前5处精确视图差异，再固定于该词和步骤停止；不是对其它缺候选自动豁免。"),
    ("online_quanpin_slots", "步骤6的Core来源0是本地词库，正式G3与旧宿主只有cloud/AI两种在线种类，不能把0碰巧同值当成cloud。当前l14旧online_query/apply_online_candidates实测前五步与G1一致；前缀只允许步骤1/5两处云占位差异，然后在这一个无映射步骤停止，不伪造applied:false或其它非法种类。"),
    ("online_autocorrected_cache", "正式云开关经session/state.rs:220与focus.rs:88启用engine/session/candidates.rs:800-823的云占位；桌面英文最短前缀固定5。相同文档和完整夹具步骤经当前双导出库l14的旧msime_client_online_query/apply_online_candidates实测，逐步候选及应用结果与G1一致；仅允许该场景的2处精确候选差异，不删除占位行或改Core输入。"),
    ("online_cloud_and_ai_slots", "正式云开关经session/state.rs:220与focus.rs:88启用engine/session/candidates.rs:800-823的云占位；桌面英文最短前缀固定5。相同文档和完整夹具步骤经当前双导出库l14的旧msime_client_online_query/apply_online_candidates实测，逐步候选及应用结果与G1一致；仅允许该场景的2处精确候选差异，不删除占位行或改Core输入。"),
    ("online_japanese_cloud_only", "正式云开关经session/state.rs:220与focus.rs:88启用engine/session/candidates.rs:800-823的云占位；桌面英文最短前缀固定5。相同文档和完整夹具步骤经当前双导出库l14的旧msime_client_online_query/apply_online_candidates实测，逐步候选及应用结果与G1一致；仅允许该场景的1处精确候选差异，不删除占位行或改Core输入。"),
    ("online_repeated_composition", "正式云开关经session/state.rs:220与focus.rs:88启用engine/session/candidates.rs:800-823的云占位；桌面英文最短前缀固定5。相同文档和完整夹具步骤经当前双导出库l14的旧msime_client_online_query/apply_online_candidates实测，逐步候选及应用结果与G1一致；仅允许该场景的2处精确候选差异，不删除占位行或改Core输入。"),
    ("online_mixed_english_slots", "正式云开关经session/state.rs:220与focus.rs:88启用engine/session/candidates.rs:800-823的云占位；桌面英文最短前缀固定5。相同文档和完整夹具步骤经当前双导出库l14的旧msime_client_online_query/apply_online_candidates实测，逐步候选及应用结果与G1一致；仅允许该场景的5处精确候选差异，不删除占位行或改Core输入。"),
    ("online_shuangpin", "正式云开关经session/state.rs:220与focus.rs:88启用engine/session/candidates.rs:800-823的云占位；桌面英文最短前缀固定5。相同文档和完整夹具步骤经当前双导出库l14的旧msime_client_online_query/apply_online_candidates实测，逐步候选及应用结果与G1一致；仅允许该场景的6处精确候选差异，不删除占位行或改Core输入。"),
    ("ri_pin_replay_quanpin", "步骤1空闲pin(0)与步骤4 pin(999)：runtime.rs:3809-3822校验候选身份，Core只unhandled。旧msime_client_pin_candidate在原夹具前四步实测同G1两次StaleCandidate；中间有效置顶拟好正常，错误不改视图。后续finish、新代次和日志仍全量比较。"),
    ("ri_pin_replay_shuangpin", "步骤1空闲pin(0)与步骤4 pin(999)：runtime.rs:3809-3822校验候选身份，Core只unhandled。旧msime_client_pin_candidate在原夹具前四步实测同G1两次StaleCandidate；中间有效置顶拟好正常，错误不改视图。后续finish、新代次和日志仍全量比较。"),
    ("ri_pin_replay_wubi", "步骤1空闲pin(0)与步骤4 pin(999)：runtime.rs:3809-3822校验候选身份，Core只unhandled。旧msime_client_pin_candidate在原夹具前四步实测同G1两次StaleCandidate；中间有效置顶拟好正常，错误不改视图。后续finish、新代次和日志仍全量比较。"),
    ("qp_paging_and_page_selection", "步骤9 page(next)：engine-runtime/src/runtime.rs:3859-3862将目标页钳制在最后一页；Core golden的宿主页计数可越过末页。旧msime_client_command(100)实测与G1都留在第0页并保留西特乐/西，只允许这一处候选差异。"),
    ("qp_selection_completes_composition", "步骤8/11/14/17/20/23越界select：engine-runtime/src/runtime.rs:3800-3806返回StaleCandidate，Core只unhandled；旧msime_client_select_any_candidate六次实测均同G1报错并保留xi'te'le及西特乐/西，只允许这十二处error/handled差异。"),
    ("qp_backspace_raw_cancel_switch", "步骤7 switch_scheme：Core switch_scheme立即清组字切换；正式偏好更新经engine-runtime/src/session/state.rs:178-193,356-450等到组字空闲。相同文档、夹具和更新操作的旧msime_client_update_preferences实测与G1保留同一组字、方案和候选，只允许这6处视图差异。"),
    ("temp_english_mode", "步骤14 switch_scheme：Core switch_scheme立即清组字切换；正式偏好更新经engine-runtime/src/session/state.rs:178-193,356-450等到组字空闲。相同文档、夹具和更新操作的旧msime_client_update_preferences实测与G1保留同一组字、方案和候选，只允许这7处视图差异。"),
    ("ri_raw_edit_japanese", "步骤5 switch_scheme：Core switch_scheme立即清组字切换；正式偏好更新经engine-runtime/src/session/state.rs:178-193,356-450等到组字空闲。相同文档、夹具和更新操作的旧msime_client_update_preferences实测与G1保留同一组字、方案和候选，只允许这5处视图差异。"),
    ("ri_raw_edit_shuangpin", "步骤5 switch_scheme：Core switch_scheme立即清组字切换；正式偏好更新经engine-runtime/src/session/state.rs:178-193,356-450等到组字空闲。相同文档、夹具和更新操作的旧msime_client_update_preferences实测与G1保留同一组字、方案和候选，只允许这5处视图差异。"),
    ("qp_idle_chinese_punctuation", "步骤11 punctuation('$')：Core punctuation.rs:17给出全角￥；engine-runtime/src/session/dispatch.rs:79-94仅把本次标点生成的尾字按半角宽度变为¥。相同文档的旧msime_client_punctuation实测也提交¥，只允许该commit差异，不改变宽度默认值。"),
    ("temp_japanese_enter", "夹具没有日文模型；engine-runtime/src/session/options.rs:184-195按真实文件关闭临时日文，旧msime_client_character实测R与Rka保持普通文本、local_mode=none，CommitRaw提交Rka。只允许步骤1/2的五处资源门槛差异，不伪造模型文件、不改夹具。"),
    ("fixed_position_quanpin", "步骤3 fix_position(6)：crates/engine/src/session/mod.rs:572-581只返回unhandled；正式runtime在crates/engine-runtime/src/runtime.rs:3834-3839拒绝1..5之外的位置。相同文档和正式英文schema的旧msime_client_fix_candidate_position实测同G1报candidate position must be between 1 and 5，组字仍nihao；只允许error/handled两处差异。"),
    ("bridge_nine_key_spelling_choices", "步骤4 choose_nine_key_spelling(999)：crates/engine-runtime/src/runtime.rs:3825-3832按当前网格拼写数组边界报StaleNineKeySpelling，Core的NineKeySession::choose_spelling只unhandled。旧msime_client_choose_nine_key_spelling实测同G1报错、保留6，步骤5有效选择仍正常推进到634；只允许步骤4的error/handled差异。"),
    ("fourteen_key_session", "步骤7 character('6')：crates/engine-runtime/src/runtime.rs:4115-4131在引擎放过数字但已有候选时吞掉越界数字，返回handled=true，不提交不改组字；Core直接会话为unhandled。旧msime_client_character实测同G1保留bugao、handled=true，只允许这一个布尔值差异。"),
    ("english_minimum_prefix", "步骤2：crates/engine-runtime/src/session/options.rs:36-74,716,845在桌面固定使用混输最短前缀5，Core设置的更小值不能经正式偏好到达。相同文档的旧msime_client_character实测同G1不返回Ninja，只允许这一处空候选差异。"),
    ("english_mixed_candidates", "步骤1：桌面混输最短前缀固定为5（crates/engine-runtime/src/session/options.rs:36-74,716,845）；旧msime_client_character实测同G1给你/Ni/倪，不给Core较短门槛下的Ninja/Nimbus。只允许这一处候选数组差异。"),
    ("mixed_expressive_order", "步骤1：桌面最短英文前缀固定为5（crates/engine-runtime/src/session/options.rs:36-74,716,845），不插入Core门槛2下的Ninja，后续表情行顺延。旧msime_client_character实测同G1给你/Ni/倪/😀/😁/(^_^)，只允许所列六个候选字段差异。"),
    ("mixed_expressive_missing_others_db", "步骤1：桌面最短英文前缀固定为5（crates/engine-runtime/src/session/options.rs:36-74,716,845）；旧msime_client_character实测同G1给你/Ni/倪，缺失表情库不改变这条英文门槛。只允许这一处候选数组差异。"),
    ("local_emoji_missing_db", "步骤1/2：crates/engine-runtime/src/session/options.rs:180-202在资源缺msime-others.db时关闭emoji本地模式，Core直接会话仍进入模式并在查询时报缺库。旧msime_client_character实测同G1保持none、依次组字E和Ex；只允许五个模式/诊断/辅助码字段差异。"),
    ("personal_context_break_reset_context", "步骤3 reset_context：crates/engine/src/session/mod.rs:746-751清已上屏上下文；旧宿主和G1无该入口（实测旧符号不存在）。crates/engine-capi/src/input/operations.rs:519-523仅到crates/engine-runtime/src/runtime.rs:3974清cache，不能替代。"),
    ("personal_context_public_session", "步骤3 reset_context：crates/engine/src/session/mod.rs:746-751清已上屏上下文；旧宿主和G1无该入口（实测旧符号不存在）。crates/engine-capi/src/input/operations.rs:519-523仅到crates/engine-runtime/src/runtime.rs:3974清cache，不能替代。"),
    ("personal_context_rerank", "步骤19/21 reset_context：crates/engine/src/session/mod.rs:746-751清已上屏上下文；旧宿主和G1无该入口（实测旧符号不存在）。crates/engine-capi/src/input/operations.rs:519-523仅到crates/engine-runtime/src/runtime.rs:3974清cache，不能替代。"),
    ("personal_context_sentence_commit", "步骤4 reset_context：crates/engine/src/session/mod.rs:746-751清已上屏上下文；旧宿主和G1无该入口。此前步骤1另有一处精确候选差异：crates/engine-runtime/src/session/options.rs:762,894固定开启sentence_alternatives，旧msime_client_character实测同G1给出你好子/你好丑/你好寅等六行，Core给五行。前缀的其它字段与步骤仍逐字段比较。"),
    ("pick_pair_becomes_word", "步骤6/11/20 reset_context：crates/engine/src/session/mod.rs:746-751清已上屏上下文；旧宿主和G1无该入口（实测旧符号不存在）。crates/engine-capi/src/input/operations.rs:519-523仅到crates/engine-runtime/src/runtime.rs:3974清cache，不能替代。"),
    ("pick_pair_break_reset_context", "步骤3 reset_context：crates/engine/src/session/mod.rs:746-751清已上屏上下文；旧宿主和G1无该入口（实测旧符号不存在）。crates/engine-capi/src/input/operations.rs:519-523仅到crates/engine-runtime/src/runtime.rs:3974清cache，不能替代。"),
    ("pick_pair_deleted_stays_deleted", "步骤5起的多次reset_context：crates/engine/src/session/mod.rs:746-751清已上屏上下文；旧宿主和G1无该入口（实测旧符号不存在）。crates/engine-capi/src/input/operations.rs:519-523仅到crates/engine-runtime/src/runtime.rs:3974清cache，不能替代。"),
    ("pick_pair_generation_replay", "步骤5/10/15 reset_context：crates/engine/src/session/mod.rs:746-751清已上屏上下文；旧宿主和G1无该入口（实测旧符号不存在）。crates/engine-capi/src/input/operations.rs:519-523仅到crates/engine-runtime/src/runtime.rs:3974清cache，不能替代。"),
    ("pick_pair_ineligible", "步骤8/13/19 reset_context：crates/engine/src/session/mod.rs:746-751清已上屏上下文；旧宿主和G1无该入口（实测旧符号不存在）。crates/engine-capi/src/input/operations.rs:519-523仅到crates/engine-runtime/src/runtime.rs:3974清cache，不能替代。"),
    ("pick_pair_learning_disabled", "步骤5/10/15 reset_context：crates/engine/src/session/mod.rs:746-751清已上屏上下文；旧宿主和G1无该入口（实测旧符号不存在）。crates/engine-capi/src/input/operations.rs:519-523仅到crates/engine-runtime/src/runtime.rs:3974清cache，不能替代。"),
    ("pick_pair_public_session", "步骤8 reset_context：crates/engine/src/session/mod.rs:746-751清已上屏上下文；旧宿主和G1无该入口（实测旧符号不存在）。crates/engine-capi/src/input/operations.rs:519-523仅到crates/engine-runtime/src/runtime.rs:3974清cache，不能替代。"),
    ("pick_pair_shuangpin_key", "步骤5/10/15 reset_context：crates/engine/src/session/mod.rs:746-751清已上屏上下文；旧宿主和G1无该入口（实测旧符号不存在）。crates/engine-capi/src/input/operations.rs:519-523仅到crates/engine-runtime/src/runtime.rs:3974清cache，不能替代。"),
    ("qp_initial_expansion_and_toggles", "步骤5/12 set_personal_context_enabled与13 reset_context：crates/engine/src/session/mod.rs:787和746-751改变个人上下文门禁并清上下文，旧宿主与G1无对应入口；关闭全部learning不等价。步骤2已通过G1完整候选入口真实展开，不再当作缺入口。"),
    ("bridge_shuangpin_semicolon_shoudao", "步骤2 character(';')：crates/engine-runtime/src/runtime.rs:4101-4103把Core未handled的ASCII标点交给标点路由；旧msime_client_character实测同G1提交b；，Core只返回unhandled并保留b。"),
    ("bridge_shuangpin_semicolon_xiaohe", "步骤2 character(';')：crates/engine-runtime/src/runtime.rs:4101-4103把Core未handled的ASCII标点交给标点路由；旧msime_client_character实测同G1提交b；，Core只返回unhandled并保留b。"),
    ("bridge_shuangpin_semicolon_ziranma", "步骤2 character(';')：crates/engine-runtime/src/runtime.rs:4101-4103把Core未handled的ASCII标点交给标点路由；旧msime_client_character实测同G1提交b；，Core只返回unhandled并保留b。"),
    ("qp_uppercase_and_duplicate_apostrophe", "步骤6重复撇号的character入口：crates/engine-runtime/src/runtime.rs:4101-4103路由Core放过的ASCII标点，旧msime_client_character实测同G1提交ni'‘；Core保留ni'并返回unhandled。"),
    ("yue_apostrophe_boundary", "步骤1空闲character(0x27)：crates/engine-runtime/src/runtime.rs:4101-4103路由Core放过的ASCII标点，旧msime_client_character实测同G1提交‘；步骤9组字末尾重复撇号两侧仍同为unhandled，不能放宽为所有撇号。"),
    ("bo_ewts_raw_restore_backspace", "步骤14 candidate_key('2')没有目标候选：crates/engine/src/session/input.rs:1214与crates/engine/src/session/commit.rs:44-45返回unhandled；crates/engine-runtime/src/runtime.rs:3818-3822按可见页拒绝为StaleCandidate。旧msime_client_select实测同G1报错且保留ཀཱ，下一步MoveLeft仍按原顺序提交。"),
    ("qp_nihao_select_and_commit", "步骤6 select(99)：crates/engine/src/session/commit.rs:44-45返回unhandled；crates/engine-runtime/src/runtime.rs:3800-3806拒绝整代不存在的候选。旧msime_client_select_any_candidate实测同G1报StaleCandidate，前面两次有效选词都正常提交。"),
    ("qp_idle_passthrough", "步骤4空闲select(0)由crates/engine-runtime/src/runtime.rs:3800-3806报StaleCandidate，crates/engine/src/session/commit.rs:44-45只unhandled；步骤5空闲撇号又经crates/engine-runtime/src/runtime.rs:4101-4103提交‘。旧宿主这两个正式调用实测都与G1一致，只允许这四处差异。"),
    ("bridge_wubi_unique_four_code", "步骤12的第五码x：已用正式偏好关闭四码自动提交和第五码顶字，前11步与Core一致；crates/engine-runtime/src/runtime.rs:3925-3928和4468起的allow_wubi_mixed_extension仍接受四码后的混输扩展。相同偏好的旧msime_client_character实测同G1：handled=true、wqabx、空候选；Core保留wqab及合成乙/合成丙并返回unhandled。"),
];

pub(super) fn expected_unavailable(name: &str, message: &str) -> bool {
    let operation = match name {
        "ri_finish_helpcode_dedicated_english" => "finish out-of-range index",
        "remove_english_mixed" => "remove candidate word=help",
        "remove_english_mixed_after_pin" => "pin candidate word=help",
        "ri_english_fixed_slot_mixed" => "fix_position candidate word=help",
        "ri_mixed_english_pin" => "pin candidate word=help",
        "temp_japanese_mode" => "select candidate word=か",
        "temp_japanese_from_shuangpin" => "select candidate word=か",
        "online_quanpin_slots" => "apply_online_candidates source=0",
        "personal_context_break_reset_context"
        | "personal_context_public_session"
        | "personal_context_rerank"
        | "personal_context_sentence_commit"
        | "pick_pair_becomes_word"
        | "pick_pair_break_reset_context"
        | "pick_pair_deleted_stays_deleted"
        | "pick_pair_generation_replay"
        | "pick_pair_ineligible"
        | "pick_pair_learning_disabled"
        | "pick_pair_public_session"
        | "pick_pair_shuangpin_key" => "reset_context",
        "qp_initial_expansion_and_toggles" => "set_personal_context_enabled",
        _ => return false,
    };
    message == format!("G1 adapter has no mapping for {operation}")
}

pub(super) fn expected_unavailable_at(name: &str, step: usize, operation: &str) -> bool {
    let first = match name {
        "ri_finish_helpcode_dedicated_english" => 5,
        "remove_english_mixed" => 2,
        "remove_english_mixed_after_pin" => 2,
        "ri_english_fixed_slot_mixed" => 2,
        "ri_mixed_english_pin" => 2,
        "temp_japanese_mode" => 5,
        "temp_japanese_from_shuangpin" => 3,
        "online_quanpin_slots" => 6,
        "personal_context_break_reset_context"
        | "personal_context_public_session"
        | "pick_pair_break_reset_context" => 3,
        "personal_context_sentence_commit" => 4,
        "personal_context_rerank" => 19,
        "pick_pair_becomes_word" => 6,
        "pick_pair_deleted_stays_deleted"
        | "pick_pair_generation_replay"
        | "pick_pair_learning_disabled"
        | "pick_pair_shuangpin_key"
        | "qp_initial_expansion_and_toggles" => 5,
        "pick_pair_ineligible" | "pick_pair_public_session" => 8,
        _ => return false,
    };
    step == first
        && expected_unavailable(name, &format!("G1 adapter has no mapping for {operation}"))
}

const SENTENCE_COMMIT_PREFIX: &[&str] = &[
    "steps[1].view.candidates: expected 5 items [你好子, 你好, 甲, 乙, 丙], got 6 items [你好子, 你好丑, 你好寅, 你好, 甲, 乙]",
];

const NON_ONLINE_SOURCE_PREFIX: &[&str] = &[
    "steps[1].view.candidates: expected 2 items [你, 倪], got 3 items [你, ☁, 倪]",
    "steps[5].view.candidates: expected 3 items [你, 倪, 拟], got 4 items [你, ☁, 倪, 拟]",
];

const MISSING_MIXED_ENGLISH_PREFIX: &[&str] =
    &["steps[1].view.candidates: expected 2 items [hello, help], got 0 items []"];

const MISSING_TEMPORARY_JAPANESE_PREFIX: &[&str] = &[
    "steps[1].view.local_mode: expected \"temporary_japanese\", got \"none\"",
    "steps[1].view.spelling_symbols: expected \"-#$%&\", got \"@#$%&\"",
    "steps[3].view.local_mode: expected \"temporary_japanese\", got \"none\"",
    "steps[3].view.spelling_symbols: expected \"-#$%&\", got \"@#$%&\"",
    "steps[4].view.candidates: expected 2 items [か, カ], got 1 items [Rka]",
    "steps[4].view.local_mode: expected \"temporary_japanese\", got \"none\"",
    "steps[4].view.spelling_symbols: expected \"-\", got \"@#$%&\"",
];

const MISSING_SHUANGPIN_JAPANESE_PREFIX: &[&str] = &[
    "steps[1].view.local_mode: expected \"temporary_japanese\", got \"none\"",
    "steps[1].view.spelling_symbols: expected \"-#$%&\", got \"@#$%&\"",
    "steps[2].view.candidates: expected 2 items [か, カ], got 1 items [Rka]",
    "steps[2].view.local_mode: expected \"temporary_japanese\", got \"none\"",
    "steps[2].view.spelling_symbols: expected \"-\", got \"@#$%&\"",
];

pub(super) fn expected_prefix_differences(name: &str, differences: &[String]) -> bool {
    if name == "ri_finish_helpcode_dedicated_english" {
        return super::host_boundaries::expected_differences(name, differences);
    }
    let expected: &[&str] = match name {
        "remove_english_mixed" => MISSING_MIXED_ENGLISH_PREFIX,
        "remove_english_mixed_after_pin" => MISSING_MIXED_ENGLISH_PREFIX,
        "ri_english_fixed_slot_mixed" => MISSING_MIXED_ENGLISH_PREFIX,
        "ri_mixed_english_pin" => MISSING_MIXED_ENGLISH_PREFIX,
        "temp_japanese_mode" => MISSING_TEMPORARY_JAPANESE_PREFIX,
        "temp_japanese_from_shuangpin" => MISSING_SHUANGPIN_JAPANESE_PREFIX,
        "online_quanpin_slots" => NON_ONLINE_SOURCE_PREFIX,
        "personal_context_sentence_commit" => SENTENCE_COMMIT_PREFIX,
        _ => &[],
    };
    differences
        .iter()
        .map(String::as_str)
        .eq(expected.iter().copied())
}

#[test]
fn an_unavailable_operation_does_not_hide_a_different_prefix() {
    let online = NON_ONLINE_SOURCE_PREFIX
        .iter()
        .map(|line| (*line).to_owned())
        .collect::<Vec<_>>();
    assert!(expected_prefix_differences("online_quanpin_slots", &online));
    for index in 0..online.len() {
        let mut changed = online.clone();
        changed[index].push_str(" unexpected value");
        assert!(!expected_prefix_differences(
            "online_quanpin_slots",
            &changed
        ));
    }
    let mut extra = online.clone();
    extra.push("steps[2].result.applied: expected true, got false".into());
    assert!(!expected_prefix_differences("online_quanpin_slots", &extra));
    let exact = SENTENCE_COMMIT_PREFIX
        .iter()
        .map(|line| (*line).to_owned())
        .collect::<Vec<_>>();
    assert!(expected_prefix_differences(
        "personal_context_sentence_commit",
        &exact
    ));
    assert!(!expected_prefix_differences(
        "personal_context_sentence_commit",
        &[]
    ));
    assert!(!expected_prefix_differences(
        "personal_context_break_reset_context",
        &exact
    ));
    assert!(expected_prefix_differences(
        "personal_context_break_reset_context",
        &[]
    ));
    let mut changed = exact.clone();
    changed[0].push_str(" unexpected value");
    assert!(!expected_prefix_differences(
        "personal_context_sentence_commit",
        &changed
    ));
    let mut extra = exact;
    extra.push("steps[2].result.commit: expected <absent>, got unexpected".to_owned());
    assert!(!expected_prefix_differences(
        "personal_context_sentence_commit",
        &extra
    ));
}

#[test]
fn an_unavailable_operation_must_be_at_its_reviewed_step() {
    for (name, step, operation) in [
        ("remove_english_mixed", 2, "remove candidate word=help"),
        (
            "remove_english_mixed_after_pin",
            2,
            "pin candidate word=help",
        ),
        (
            "ri_english_fixed_slot_mixed",
            2,
            "fix_position candidate word=help",
        ),
        ("ri_mixed_english_pin", 2, "pin candidate word=help"),
        ("temp_japanese_mode", 5, "select candidate word=か"),
        (
            "temp_japanese_from_shuangpin",
            3,
            "select candidate word=か",
        ),
        (
            "online_quanpin_slots",
            6,
            "apply_online_candidates source=0",
        ),
        ("personal_context_break_reset_context", 3, "reset_context"),
        ("personal_context_public_session", 3, "reset_context"),
        ("personal_context_rerank", 19, "reset_context"),
        ("personal_context_sentence_commit", 4, "reset_context"),
        ("pick_pair_becomes_word", 6, "reset_context"),
        ("pick_pair_break_reset_context", 3, "reset_context"),
        ("pick_pair_deleted_stays_deleted", 5, "reset_context"),
        ("pick_pair_generation_replay", 5, "reset_context"),
        ("pick_pair_ineligible", 8, "reset_context"),
        ("pick_pair_learning_disabled", 5, "reset_context"),
        ("pick_pair_public_session", 8, "reset_context"),
        ("pick_pair_shuangpin_key", 5, "reset_context"),
        (
            "qp_initial_expansion_and_toggles",
            5,
            "set_personal_context_enabled",
        ),
    ] {
        assert!(expected_unavailable_at(name, step, operation));
        assert!(!expected_unavailable_at(name, step + 1, operation));
        assert!(!expected_unavailable_at(name, step, "reset_cache"));
        assert!(!expected_unavailable_at(
            "another_scenario",
            step,
            operation
        ));
    }
}

const BRIDGE_SEMICOLON: &[&str] = &[
    "steps[2].result.commit: expected <absent>, got \"b；\"",
    "steps[2].result.handled: expected false, got true",
    "steps[2].view.caret_byte: expected 1, got 0",
    "steps[2].view.editing_text: expected \"b\", got \"\"",
    "steps[2].view.preedit: expected \"b\", got \"\"",
    "steps[2].view.spelling_symbols: expected \"@#$%&\", got \"\"",
];

const QUANPIN_DUPLICATE_APOSTROPHE: &[&str] = &[
    "steps[6].result.commit: expected <absent>, got \"ni'‘\"",
    "steps[6].result.handled: expected false, got true",
    "steps[6].view.caret_byte: expected 3, got 0",
    "steps[6].view.editing_text: expected \"ni'\", got \"\"",
    "steps[6].view.preedit: expected \"ni'\", got \"\"",
    "steps[6].view.spelling_symbols: expected \"#$%&\", got \"\"",
];

const CANTONESE_IDLE_APOSTROPHE: &[&str] = &[
    "steps[1].result.commit: expected <absent>, got \"‘\"",
    "steps[1].result.handled: expected false, got true",
];

const TIBETAN_MISSING_CANDIDATE: &[&str] = &[
    "steps[14].result.error: expected <absent>, got \"candidate belongs to an expired view or another session\"",
    "steps[14].result.handled: expected false, got <absent>",
];

const QUANPIN_MISSING_CANDIDATE: &[&str] = &[
    "steps[6].result.error: expected <absent>, got \"candidate belongs to an expired view or another session\"",
    "steps[6].result.handled: expected false, got <absent>",
];

const QUANPIN_IDLE_SELECTION_AND_APOSTROPHE: &[&str] = &[
    "steps[4].result.error: expected <absent>, got \"candidate belongs to an expired view or another session\"",
    "steps[4].result.handled: expected false, got <absent>",
    "steps[5].result.commit: expected <absent>, got \"‘\"",
    "steps[5].result.handled: expected false, got true",
];

const WUBI_FIFTH_MIXED_EXTENSION: &[&str] = &[
    "steps[12].result.handled: expected false, got true",
    "steps[12].view.candidates: expected 2 items [合成乙, 合成丙], got 0 items []",
    "steps[12].view.caret_byte: expected 4, got 5",
    "steps[12].view.editing_text: expected \"wqab\", got \"wqabx\"",
    "steps[12].view.preedit: expected \"wqab\", got \"wqabx\"",
];

const ENGLISH_MINIMUM_PREFIX: &[&str] =
    &["steps[2].view.candidates: expected 1 items [Ninja], got 0 items []"];
const ENGLISH_MIXED_CANDIDATES: &[&str] = &[
    "steps[1].view.candidates: expected 5 items [你, Ni, 倪, Ninja, Nimbus], got 3 items [你, Ni, 倪]",
];
const MIXED_EXPRESSIVE_ORDER: &[&str] = &[
    "steps[1].view.candidates[3].code: expected \"ninja\", got \"ni\"",
    "steps[1].view.candidates[3].source: expected 4, got 6",
    "steps[1].view.candidates[3].word: expected \"Ninja\", got \"😀\"",
    "steps[1].view.candidates[4].word: expected \"😀\", got \"😁\"",
    "steps[1].view.candidates[5].source: expected 6, got 7",
    "steps[1].view.candidates[5].word: expected \"😁\", got \"(^_^)\"",
];
const MIXED_EXPRESSIVE_MISSING_OTHERS: &[&str] =
    &["steps[1].view.candidates: expected 4 items [你, Ni, 倪, Ninja], got 3 items [你, Ni, 倪]"];
const LOCAL_EMOJI_MISSING_DATABASE: &[&str] = &[
    "steps[1].view.local_mode: expected \"emoji\", got \"none\"",
    "steps[1].view.spelling_symbols: expected \"#$%&\", got \"@#$%&\"",
    "steps[2].result.diagnostic: expected \"Emoji database is unavailable.\", got <absent>",
    "steps[2].view.local_mode: expected \"emoji\", got \"none\"",
    "steps[2].view.spelling_symbols: expected \"\", got \"@#$%&\"",
];
const INVALID_FIXED_POSITION: &[&str] = &[
    "steps[3].result.error: expected <absent>, got \"candidate position must be between 1 and 5\"",
    "steps[3].result.handled: expected false, got <absent>",
];
const INVALID_NINE_KEY_SPELLING: &[&str] = &[
    "steps[4].result.error: expected <absent>, got \"nine-key spelling belongs to an expired view or another session\"",
    "steps[4].result.handled: expected false, got <absent>",
];
const FOURTEEN_KEY_OUT_OF_PAGE_DIGIT: &[&str] =
    &["steps[7].result.handled: expected false, got true"];

const HALFWIDTH_CURRENCY: &[&str] = &["steps[11].result.commit: expected \"￥\", got \"¥\""];
const TEMPORARY_JAPANESE_WITHOUT_MODEL: &[&str] = &[
    "steps[1].view.local_mode: expected \"temporary_japanese\", got \"none\"",
    "steps[1].view.spelling_symbols: expected \"-#$%&\", got \"@#$%&\"",
    "steps[2].view.candidates: expected 2 items [か, カ], got 1 items [Rka]",
    "steps[2].view.local_mode: expected \"temporary_japanese\", got \"none\"",
    "steps[2].view.spelling_symbols: expected \"-\", got \"@#$%&\"",
];

const QUANPIN_DEFERRED_SCHEME: &[&str] = &[
    "steps[7].view.candidates: expected 0 items [], got 5 items [你好, 拟好, 𠀀方案𠮷, C语言 2, GitHub]",
    "steps[7].view.caret_byte: expected 0, got 5",
    "steps[7].view.editing_text: expected \"\", got \"nihao\"",
    "steps[7].view.preedit: expected \"\", got \"ni'hao\"",
    "steps[7].view.scheme: expected 1, got 0",
    "steps[7].view.spelling_symbols: expected \"\", got \"@#$%&\"",
];

const TEMPORARY_ENGLISH_DEFERRED_SCHEME: &[&str] = &[
    "steps[14].view.candidates: expected 0 items [], got 1 items [Y]",
    "steps[14].view.caret_byte: expected 0, got 1",
    "steps[14].view.editing_text: expected \"\", got \"Y\"",
    "steps[14].view.local_mode: expected \"none\", got \"temporary_english\"",
    "steps[14].view.preedit: expected \"\", got \"Y\"",
    "steps[14].view.scheme: expected 1, got 0",
    "steps[14].view.spelling_symbols: expected \"\", got \"#$%&\"",
];

const JAPANESE_DEFERRED_SCHEME: &[&str] = &[
    "steps[5].view.candidates: expected 0 items [], got 2 items [か, カ]",
    "steps[5].view.caret_byte: expected 0, got 1",
    "steps[5].view.editing_text: expected \"\", got \"ka\"",
    "steps[5].view.preedit: expected \"\", got \"ka\"",
    "steps[5].view.scheme: expected 0, got 3",
];

const SHUANGPIN_DEFERRED_SCHEME: &[&str] = &[
    "steps[5].view.caret_byte: expected 0, got 1",
    "steps[5].view.editing_text: expected \"\", got \"ka\"",
    "steps[5].view.preedit: expected \"\", got \"ka\"",
    "steps[5].view.scheme: expected 0, got 1",
    "steps[5].view.spelling_symbols: expected \"\", got \"#$%&\"",
];

const CLAMPED_LAST_PAGE: &[&str] =
    &["steps[9].view.candidates: expected 0 items [], got 2 items [西特乐, 西]"];

const OUT_OF_RANGE_SELECTIONS: &[&str] = &[
    "steps[8].result.error: expected <absent>, got \"candidate belongs to an expired view or another session\"",
    "steps[8].result.handled: expected false, got <absent>",
    "steps[11].result.error: expected <absent>, got \"candidate belongs to an expired view or another session\"",
    "steps[11].result.handled: expected false, got <absent>",
    "steps[14].result.error: expected <absent>, got \"candidate belongs to an expired view or another session\"",
    "steps[14].result.handled: expected false, got <absent>",
    "steps[17].result.error: expected <absent>, got \"candidate belongs to an expired view or another session\"",
    "steps[17].result.handled: expected false, got <absent>",
    "steps[20].result.error: expected <absent>, got \"candidate belongs to an expired view or another session\"",
    "steps[20].result.handled: expected false, got <absent>",
    "steps[23].result.error: expected <absent>, got \"candidate belongs to an expired view or another session\"",
    "steps[23].result.handled: expected false, got <absent>",
];

const INVALID_PINNED_CANDIDATES: &[&str] = &[
    "steps[1].result.error: expected <absent>, got \"candidate belongs to an expired view or another session\"",
    "steps[1].result.handled: expected false, got <absent>",
    "steps[4].result.error: expected <absent>, got \"candidate belongs to an expired view or another session\"",
    "steps[4].result.handled: expected false, got <absent>",
];

const ONLINE_AUTOCORRECTED_PENDING: &[&str] = &[
    "steps[1].view.candidates: expected 1 items [昂], got 2 items [昂, ☁]",
    "steps[4].view.candidates: expected 1 items [昂], got 2 items [昂, ☁]",
];

const ONLINE_CLOUD_AI_PENDING: &[&str] = &[
    "steps[1].view.candidates: expected 2 items [你, 倪], got 3 items [你, ☁, 倪]",
    "steps[4].view.candidates: expected 3 items [你, 倪, 尼], got 4 items [你, ☁, 倪, 尼]",
];

const ONLINE_JAPANESE_PENDING: &[&str] =
    &["steps[1].view.candidates: expected 2 items [か, カ], got 3 items [か, ☁, カ]"];

const ONLINE_REPEATED_PENDING: &[&str] = &[
    "steps[1].view.candidates: expected 2 items [你, 倪], got 3 items [你, ☁, 倪]",
    "steps[3].view.candidates: expected 2 items [你, 倪], got 3 items [你, ☁, 倪]",
];

const ONLINE_ENGLISH_PREFIX: &[&str] = &[
    "steps[1].view.candidates[1].code: expected \"ninja\", got \"ni\"",
    "steps[1].view.candidates[1].source: expected 4, got 15",
    "steps[1].view.candidates[1].word: expected \"Ninja\", got \"☁\"",
    "steps[2].view.candidates: expected 4 items [你, 泥, Ninja, 倪], got 3 items [你, 泥, 倪]",
    "steps[3].view.candidates: expected 5 items [你, 泥, Ninja, 倪, 拟], got 4 items [你, 泥, 倪, 拟]",
];

const ONLINE_SHUANGPIN_ORDER: &[&str] = &[
    "steps[1].view.candidates: expected 2 items [你, 倪], got 3 items [你, ☁, 倪]",
    "steps[2].view.candidates: expected 3 items [你, 倪, 拟], got 4 items [你, ☁, 倪, 拟]",
    "steps[4].view.candidates[1].source: expected 0, got 2",
    "steps[4].view.candidates[1].word: expected \"倪\", got \"泥\"",
    "steps[4].view.candidates[2].source: expected 2, got 0",
    "steps[4].view.candidates[2].word: expected \"泥\", got \"倪\"",
];

const INVALID_ZERO_AND_SIX_POSITIONS: &[&str] = &[
    "steps[2].result.error: expected <absent>, got \"candidate position must be between 1 and 5\"",
    "steps[2].result.handled: expected false, got <absent>",
    "steps[3].result.error: expected <absent>, got \"candidate position must be between 1 and 5\"",
    "steps[3].result.handled: expected false, got <absent>",
];
const INVALID_ENGLISH_PIN: &[&str] = &[
    "steps[4].result.error: expected <absent>, got \"candidate belongs to an expired view or another session\"",
    "steps[4].result.handled: expected false, got <absent>",
];

const WUBI_MIXED_BACKSPACE_ANNOTATIONS: &[&str] = &[
    "steps[1].view.candidates[0].annotation: expected \"\", got \"wq\"",
    "steps[2].view.candidates[0].annotation: expected \"\", got \"wq\"",
    "steps[3].view.candidates[0].annotation: expected \"\", got \"wq\"",
];

const WUBI_MIXED_TAIL_ANNOTATION: &[&str] =
    &["steps[1].view.candidates[0].annotation: expected \"\", got \"wq\""];

const WUBI_MIXED_UNMATCHED_ANNOTATIONS: &[&str] = &[
    "steps[1].view.candidates[0].annotation: expected \"\", got \"wq\"",
    "steps[2].view.candidates[0].annotation: expected \"\", got \"wq\"",
];

const WUBI_MATCHED_FIFTH_EXTENSION: &[&str] = &[
    "steps[4].result.handled: expected false, got true",
    "steps[4].view.candidates: expected 1 items [众人], got 0 items []",
    "steps[4].view.caret_byte: expected 4, got 5",
    "steps[4].view.editing_text: expected \"wqaa\", got \"wqaaa\"",
    "steps[4].view.preedit: expected \"wqaa\", got \"wqaaa\"",
];

const WUBI_DEFERRED_MIXED_SWITCH: &[&str] = &[
    "steps[2].view.candidates: expected 3 items [你好, 拟好, 你], got 0 items []",
    "steps[4].view.candidates: expected 3 items [你好, 拟好, 你], got 0 items []",
];

const UNICODE_DEFERRED_SCHEME: &[&str] = &[
    "steps[2].view.candidates: expected 0 items [], got 1 items [U]",
    "steps[2].view.caret_byte: expected 0, got 1",
    "steps[2].view.editing_text: expected \"\", got \"U\"",
    "steps[2].view.local_mode: expected \"none\", got \"unicode\"",
    "steps[2].view.preedit: expected \"\", got \"U\"",
    "steps[2].view.scheme: expected 0, got 1",
    "steps[2].view.spelling_symbols: expected \"\", got \"0123456789#$%&\"",
];

const XIAOHE_SEMICOLON_COMMIT: &[&str] = &[
    "steps[2].result.commit: expected <absent>, got \"你；\"",
    "steps[2].result.handled: expected false, got true",
    "steps[2].view.candidates: expected 2 items [你, 拟], got 0 items []",
    "steps[2].view.caret_byte: expected 1, got 0",
    "steps[2].view.editing_text: expected \"n\", got \"\"",
    "steps[2].view.preedit: expected \"n\", got \"\"",
    "steps[2].view.spelling_symbols: expected \"@#$%&\", got \"\"",
];

const LIVE_ASCII_PUNCTUATION_FINISH: &[&str] = &[
    "steps[5].result.commit: expected <absent>, got \"你,\"",
    "steps[5].result.handled: expected false, got true",
    "steps[5].view.candidates: expected 2 items [你, 拟], got 0 items []",
    "steps[5].view.caret_byte: expected 1, got 0",
    "steps[5].view.editing_text: expected \"ni\", got \"\"",
    "steps[5].view.preedit: expected \"ni\", got \"\"",
    "steps[5].view.spelling_symbols: expected \"#$%&\", got \"\"",
    "steps[6].result.handled: expected true, got false",
];

const TYPO_ALL_SENTENCE_ALTERNATIVES: &[&str] = &[
    "steps[1].view.candidates: expected 4 items [没干系, 没关系, 没, 美], got 5 items [没干系, 没关系, 美干系, 没, 美]",
    "steps[3].view.candidates: expected 3 items [没关系, 没, 美], got 4 items [没关系, 美关系, 没, 美]",
];

const TYPO_OFF_SENTENCE_ALTERNATIVES: &[&str] = &[
    "steps[1].view.candidates: expected 3 items [没干系, 没, 美], got 4 items [没干系, 美干系, 没, 美]",
    "steps[3].view.candidates: expected 3 items [没关系, 没, 美], got 4 items [没关系, 美关系, 没, 美]",
];

const TYPO_TABLE_SENTENCE_ALTERNATIVES: &[&str] = &[
    "steps[1].view.candidates: expected 4 items [没干系, 没关系, 没, 美], got 5 items [没干系, 没关系, 美干系, 没, 美]",
    "steps[3].view.candidates: expected 3 items [没关系, 没, 美], got 4 items [没关系, 美关系, 没, 美]",
];

const TYPO_SHUANGPIN_SENTENCE_ALTERNATIVES: &[&str] = &[
    "steps[1].view.candidates: expected 3 items [没干系, 没, 美], got 4 items [没干系, 美干系, 没, 美]",
];

const TYPO_DISABLED_SENTENCE_ALTERNATIVES: &[&str] = &[
    "steps[1].view.candidates: expected 4 items [没干系, 没关系, 没, 美], got 5 items [没干系, 没关系, 美干系, 没, 美]",
];

const TYPO_NOISY_SENTENCE_ALTERNATIVES: &[&str] = &[
    "steps[1].view.candidates: expected 3 items [没干系, 没, 美], got 4 items [没干系, 美干系, 没, 美]",
];

const SHUANGPIN_DELIMITED_SENTENCE_ALTERNATIVES: &[&str] = &[
    "steps[1].view.candidates: expected 3 items [使使, 使, 是], got 6 items [使使, 使, 是, 使是, 是使, 是是]",
    "steps[3].view.candidates: expected 3 items [使使, 使, 是], got 6 items [使使, 使, 是, 使是, 是使, 是是]",
];

const SHUANGPIN_HELP_SENTENCE_ALTERNATIVES: &[&str] = &[
    "steps[1].view.candidates: expected 3 items [是, 使使, 使], got 6 items [是, 使使, 使, 使是, 是使, 是是]",
    "steps[3].view.candidates: expected 3 items [使使, 使, 是], got 6 items [使使, 使, 是, 使是, 是使, 是是]",
];

const SEGMENTATION_SENTENCE_ALTERNATIVES: &[&str] = &[
    "steps[1].view.candidates[2].code: expected \"xian'xian'xian'xi'an\", got \"xian'xian'xian'xian\"",
    "steps[1].view.candidates[2].word: expected \"__primary_xian_1____primary_xian_1____primary_xian_1____alternative_xi_an__\", got \"__primary_xian_1____primary_xian_2____primary_xian_1____primary_xian_1__\"",
    "steps[1].view.candidates[3].code: expected \"xian'xian'xi'an'xian\", got \"xian'xian'xian'xian\"",
    "steps[1].view.candidates[3].word: expected \"__primary_xian_1____primary_xian_1____alternative_xi_an____primary_xian_1__\", got \"__primary_xian_1____primary_xian_1____primary_xian_1____primary_xian_2__\"",
    "steps[1].view.candidates[4].code: expected \"xian'xian'xi'an'xi'an\", got \"xian'xian'xian'xi'an\"",
    "steps[1].view.candidates[4].word: expected \"__primary_xian_1____primary_xian_1____alternative_xi_an____alternative_xi_an__\", got \"__primary_xian_1____primary_xian_1____primary_xian_1____alternative_xi_an__\"",
    "steps[1].view.candidates[5].code: expected \"xian'xi'an'xian'xian\", got \"xian'xian'xian'xi'an\"",
    "steps[1].view.candidates[5].word: expected \"__primary_xian_1____three_syllable_alternative__\", got \"__primary_xian_1____primary_xian_1____primary_xian_2____alternative_xi_an__\"",
    "steps[3].view.candidates: expected 4 items [__primary_xian_1____primary_xian_1____primary_xian_1____primary_xian_1____primary_xian_1__, __primary_xian_1__, __primary_xian_2__, __primary_xian_3__], got 6 items [__primary_xian_1____primary_xian_1____primary_xian_1____primary_xian_1____primary_xian_1__, __primary_xian_2____primary_xian_1____primary_xian_1____primary_xian_1____primary_xian_1__, __primary_xian_1____primary_xian_1____primary_xian_2____primary_xian_1____primary_xian_1__, __primary_xian_1__, __primary_xian_2__, __primary_xian_3__]",
    "steps[5].view.candidates: expected 4 items [__primary_xian_1____primary_xian_1____primary_xian_1____primary_xian_1__, __primary_xian_1__, __primary_xian_2__, __primary_xian_3__], got 6 items [__primary_xian_1____primary_xian_1____primary_xian_1____primary_xian_1__, __primary_xian_1____primary_xian_2____primary_xian_1____primary_xian_1__, __primary_xian_1____primary_xian_1____primary_xian_1____primary_xian_2__, __primary_xian_1__, __primary_xian_2__, __primary_xian_3__]",
];

const MIXED_NO_EMOJI_ENGLISH_PREFIX: &[&str] = &[
    "steps[1].view.candidates[3].code: expected \"ninja\", got \"ni\"",
    "steps[1].view.candidates[3].source: expected 4, got 7",
    "steps[1].view.candidates[3].word: expected \"Ninja\", got \"😀\"",
    "steps[1].view.candidates[4].word: expected \"😀\", got \"(^_^)\"",
    "steps[1].view.candidates[5].word: expected \"(^_^)\", got \"(T_T)\"",
];

const MIXED_NO_KAOMOJI_ENGLISH_PREFIX: &[&str] = &[
    "steps[1].view.candidates: expected 6 items [你, Ni, 倪, Ninja, 😀, 😁], got 5 items [你, Ni, 倪, 😀, 😁]",
];

const ONLINE_AI_FIRST_ENGLISH_PREFIX: &[&str] = &[
    "steps[1].view.candidates[1].code: expected \"ninja\", got \"ni\"",
    "steps[1].view.candidates[1].source: expected 4, got 15",
    "steps[1].view.candidates[1].word: expected \"Ninja\", got \"☁\"",
    "steps[2].view.candidates[1].code: expected \"ninja\", got \"ni\"",
    "steps[2].view.candidates[1].source: expected 4, got 15",
    "steps[2].view.candidates[1].word: expected \"Ninja\", got \"☁\"",
    "steps[3].view.candidates: expected 5 items [你, 泥, Ninja, 倪, 拟], got 4 items [你, 泥, 倪, 拟]",
];

const ONLINE_ROWS_SENTENCE_ALTERNATIVES: &[&str] = &[
    "steps[1].view.candidates: expected 3 items [你好, 你, 倪], got 5 items [你好, ☁, 倪好, 你, 倪]",
    "steps[2].view.candidates: expected 4 items [你好, 你, 倪, 您好], got 6 items [你好, ☁, 倪好, 你, 倪, 您好]",
    "steps[4].view.candidates: expected 4 items [你好, 你, 倪, 您好], got 6 items [你好, ☁, 倪好, 你, 倪, 您好]",
    "steps[5].view.candidates: expected 5 items [你好, 倪好, 你, 倪, 您好], got 6 items [你好, ☁, 倪好, 你, 倪, 您好]",
    "steps[7].view.candidates: expected 1 items [的], got 2 items [的, ☁]",
    "steps[8].view.candidates: expected 1 items [的], got 2 items [的, ☁]",
];

const PARTIAL_SELECTION_SENTENCE_ALTERNATIVES: &[&str] = &[
    "steps[1].view.candidates: expected 3 items [你好, 你, 拟], got 4 items [你好, 你, 拟, 拟好]",
    "steps[2].view.candidates: expected 3 items [你好, 你, 拟], got 4 items [你好, 你, 拟, 拟好]",
];

const EDGE_SELECTION_SENTENCE_ALTERNATIVES: &[&str] = &[
    "steps[3].view.candidates: expected 4 items [你好, 甲, 乙, 丙], got 6 items [你好, 甲子, 甲, 乙, 丙, 甲丑]",
];

pub(super) fn expected_differences(name: &str, differences: &[String]) -> bool {
    let expected = match name {
        "typo_gating_mask_all" => TYPO_ALL_SENTENCE_ALTERNATIVES,
        "typo_gating_mask_off" => TYPO_OFF_SENTENCE_ALTERNATIVES,
        "typo_gating_mask_table" => TYPO_TABLE_SENTENCE_ALTERNATIVES,
        "typo_gating_shuangpin" => TYPO_SHUANGPIN_SENTENCE_ALTERNATIVES,
        "typo_learning_disabled" => TYPO_DISABLED_SENTENCE_ALTERNATIVES,
        "typo_noisy_channel" => TYPO_NOISY_SENTENCE_ALTERNATIVES,
        "sp_xiaohe_delimited_no_helpcode" => SHUANGPIN_DELIMITED_SENTENCE_ALTERNATIVES,
        "sp_xiaohe_trailing_helpcode" => SHUANGPIN_HELP_SENTENCE_ALTERNATIVES,
        "segmentation_contract" => SEGMENTATION_SENTENCE_ALTERNATIVES,
        "mixed_expressive_missing_emoji_table" => MIXED_NO_EMOJI_ENGLISH_PREFIX,
        "mixed_expressive_missing_kaomoji_table" => MIXED_NO_KAOMOJI_ENGLISH_PREFIX,
        "online_mixed_english_ai_first" => ONLINE_AI_FIRST_ENGLISH_PREFIX,
        "online_rows_across_compositions" => ONLINE_ROWS_SENTENCE_ALTERNATIVES,
        "ri_partial_selection_caret" => PARTIAL_SELECTION_SENTENCE_ALTERNATIVES,
        "personal_context_break_edge_selection" => EDGE_SELECTION_SENTENCE_ALTERNATIVES,
        "wubi_mixed_backspace_resets_fallback" => WUBI_MIXED_BACKSPACE_ANNOTATIONS,
        "wubi_mixed_tail_after_selection" => WUBI_MIXED_TAIL_ANNOTATION,
        "wubi_mixed_unmatched_code" => WUBI_MIXED_UNMATCHED_ANNOTATIONS,
        "wubi_mixed_matched_code" => WUBI_MATCHED_FIFTH_EXTENSION,
        "wubi_mixed_live_toggle" => WUBI_DEFERRED_MIXED_SWITCH,
        "local_unicode_shuangpin_switch" => UNICODE_DEFERRED_SCHEME,
        "ri_xiaohe_semicolon_rejected" => XIAOHE_SEMICOLON_COMMIT,
        "ri_live_punctuation_toggle" => LIVE_ASCII_PUNCTUATION_FINISH,
        "ri_fixed_position_quanpin" | "ri_fixed_position_shuangpin" | "ri_fixed_position_wubi" => {
            INVALID_ZERO_AND_SIX_POSITIONS
        }
        "ri_english_pin_replay_dedicated" | "ri_english_pin_replay_temporary" => {
            INVALID_ENGLISH_PIN
        }
        "online_autocorrected_cache" => ONLINE_AUTOCORRECTED_PENDING,
        "online_cloud_and_ai_slots" => ONLINE_CLOUD_AI_PENDING,
        "online_japanese_cloud_only" => ONLINE_JAPANESE_PENDING,
        "online_repeated_composition" => ONLINE_REPEATED_PENDING,
        "online_mixed_english_slots" => ONLINE_ENGLISH_PREFIX,
        "online_shuangpin" => ONLINE_SHUANGPIN_ORDER,
        "ri_pin_replay_quanpin" | "ri_pin_replay_shuangpin" | "ri_pin_replay_wubi" => {
            INVALID_PINNED_CANDIDATES
        }
        "qp_paging_and_page_selection" => CLAMPED_LAST_PAGE,
        "qp_selection_completes_composition" => OUT_OF_RANGE_SELECTIONS,
        "qp_backspace_raw_cancel_switch" => QUANPIN_DEFERRED_SCHEME,
        "temp_english_mode" => TEMPORARY_ENGLISH_DEFERRED_SCHEME,
        "ri_raw_edit_japanese" => JAPANESE_DEFERRED_SCHEME,
        "ri_raw_edit_shuangpin" => SHUANGPIN_DEFERRED_SCHEME,
        "qp_idle_chinese_punctuation" => HALFWIDTH_CURRENCY,
        "temp_japanese_enter" => TEMPORARY_JAPANESE_WITHOUT_MODEL,
        "fixed_position_quanpin" => INVALID_FIXED_POSITION,
        "bridge_nine_key_spelling_choices" => INVALID_NINE_KEY_SPELLING,
        "fourteen_key_session" => FOURTEEN_KEY_OUT_OF_PAGE_DIGIT,
        "english_minimum_prefix" => ENGLISH_MINIMUM_PREFIX,
        "english_mixed_candidates" => ENGLISH_MIXED_CANDIDATES,
        "mixed_expressive_order" => MIXED_EXPRESSIVE_ORDER,
        "mixed_expressive_missing_others_db" => MIXED_EXPRESSIVE_MISSING_OTHERS,
        "local_emoji_missing_db" => LOCAL_EMOJI_MISSING_DATABASE,
        "bridge_shuangpin_semicolon_shoudao"
        | "bridge_shuangpin_semicolon_xiaohe"
        | "bridge_shuangpin_semicolon_ziranma" => BRIDGE_SEMICOLON,
        "qp_uppercase_and_duplicate_apostrophe" => QUANPIN_DUPLICATE_APOSTROPHE,
        "yue_apostrophe_boundary" => CANTONESE_IDLE_APOSTROPHE,
        "bo_ewts_raw_restore_backspace" => TIBETAN_MISSING_CANDIDATE,
        "qp_nihao_select_and_commit" => QUANPIN_MISSING_CANDIDATE,
        "qp_idle_passthrough" => QUANPIN_IDLE_SELECTION_AND_APOSTROPHE,
        "bridge_wubi_unique_four_code" => WUBI_FIFTH_MIXED_EXTENSION,
        _ => return super::host_boundaries::expected_differences(name, differences),
    };
    differences
        .iter()
        .map(String::as_str)
        .eq(expected.iter().copied())
}

#[test]
fn a_documented_boundary_never_accepts_another_field_value_or_operation() {
    let pairs = [
        ("typo_gating_mask_all", TYPO_ALL_SENTENCE_ALTERNATIVES),
        ("typo_gating_mask_off", TYPO_OFF_SENTENCE_ALTERNATIVES),
        ("typo_gating_mask_table", TYPO_TABLE_SENTENCE_ALTERNATIVES),
        (
            "typo_gating_shuangpin",
            TYPO_SHUANGPIN_SENTENCE_ALTERNATIVES,
        ),
        (
            "typo_learning_disabled",
            TYPO_DISABLED_SENTENCE_ALTERNATIVES,
        ),
        ("typo_noisy_channel", TYPO_NOISY_SENTENCE_ALTERNATIVES),
        (
            "sp_xiaohe_delimited_no_helpcode",
            SHUANGPIN_DELIMITED_SENTENCE_ALTERNATIVES,
        ),
        (
            "sp_xiaohe_trailing_helpcode",
            SHUANGPIN_HELP_SENTENCE_ALTERNATIVES,
        ),
        ("segmentation_contract", SEGMENTATION_SENTENCE_ALTERNATIVES),
        (
            "mixed_expressive_missing_emoji_table",
            MIXED_NO_EMOJI_ENGLISH_PREFIX,
        ),
        (
            "mixed_expressive_missing_kaomoji_table",
            MIXED_NO_KAOMOJI_ENGLISH_PREFIX,
        ),
        (
            "online_mixed_english_ai_first",
            ONLINE_AI_FIRST_ENGLISH_PREFIX,
        ),
        (
            "online_rows_across_compositions",
            ONLINE_ROWS_SENTENCE_ALTERNATIVES,
        ),
        (
            "ri_partial_selection_caret",
            PARTIAL_SELECTION_SENTENCE_ALTERNATIVES,
        ),
        (
            "personal_context_break_edge_selection",
            EDGE_SELECTION_SENTENCE_ALTERNATIVES,
        ),
        (
            "wubi_mixed_backspace_resets_fallback",
            WUBI_MIXED_BACKSPACE_ANNOTATIONS,
        ),
        (
            "wubi_mixed_tail_after_selection",
            WUBI_MIXED_TAIL_ANNOTATION,
        ),
        (
            "wubi_mixed_unmatched_code",
            WUBI_MIXED_UNMATCHED_ANNOTATIONS,
        ),
        ("wubi_mixed_matched_code", WUBI_MATCHED_FIFTH_EXTENSION),
        ("wubi_mixed_live_toggle", WUBI_DEFERRED_MIXED_SWITCH),
        ("local_unicode_shuangpin_switch", UNICODE_DEFERRED_SCHEME),
        ("ri_xiaohe_semicolon_rejected", XIAOHE_SEMICOLON_COMMIT),
        ("ri_live_punctuation_toggle", LIVE_ASCII_PUNCTUATION_FINISH),
        ("ri_fixed_position_quanpin", INVALID_ZERO_AND_SIX_POSITIONS),
        (
            "ri_fixed_position_shuangpin",
            INVALID_ZERO_AND_SIX_POSITIONS,
        ),
        ("ri_fixed_position_wubi", INVALID_ZERO_AND_SIX_POSITIONS),
        ("ri_english_pin_replay_dedicated", INVALID_ENGLISH_PIN),
        ("ri_english_pin_replay_temporary", INVALID_ENGLISH_PIN),
        ("online_autocorrected_cache", ONLINE_AUTOCORRECTED_PENDING),
        ("online_cloud_and_ai_slots", ONLINE_CLOUD_AI_PENDING),
        ("online_japanese_cloud_only", ONLINE_JAPANESE_PENDING),
        ("online_repeated_composition", ONLINE_REPEATED_PENDING),
        ("online_mixed_english_slots", ONLINE_ENGLISH_PREFIX),
        ("online_shuangpin", ONLINE_SHUANGPIN_ORDER),
        ("ri_pin_replay_quanpin", INVALID_PINNED_CANDIDATES),
        ("ri_pin_replay_shuangpin", INVALID_PINNED_CANDIDATES),
        ("ri_pin_replay_wubi", INVALID_PINNED_CANDIDATES),
        ("qp_paging_and_page_selection", CLAMPED_LAST_PAGE),
        (
            "qp_selection_completes_composition",
            OUT_OF_RANGE_SELECTIONS,
        ),
        ("qp_backspace_raw_cancel_switch", QUANPIN_DEFERRED_SCHEME),
        ("temp_english_mode", TEMPORARY_ENGLISH_DEFERRED_SCHEME),
        ("ri_raw_edit_japanese", JAPANESE_DEFERRED_SCHEME),
        ("ri_raw_edit_shuangpin", SHUANGPIN_DEFERRED_SCHEME),
        ("qp_idle_chinese_punctuation", HALFWIDTH_CURRENCY),
        ("temp_japanese_enter", TEMPORARY_JAPANESE_WITHOUT_MODEL),
        ("fixed_position_quanpin", INVALID_FIXED_POSITION),
        (
            "bridge_nine_key_spelling_choices",
            INVALID_NINE_KEY_SPELLING,
        ),
        ("fourteen_key_session", FOURTEEN_KEY_OUT_OF_PAGE_DIGIT),
        ("english_minimum_prefix", ENGLISH_MINIMUM_PREFIX),
        ("english_mixed_candidates", ENGLISH_MIXED_CANDIDATES),
        ("mixed_expressive_order", MIXED_EXPRESSIVE_ORDER),
        (
            "mixed_expressive_missing_others_db",
            MIXED_EXPRESSIVE_MISSING_OTHERS,
        ),
        ("local_emoji_missing_db", LOCAL_EMOJI_MISSING_DATABASE),
        ("bridge_shuangpin_semicolon_shoudao", BRIDGE_SEMICOLON),
        ("bridge_shuangpin_semicolon_xiaohe", BRIDGE_SEMICOLON),
        ("bridge_shuangpin_semicolon_ziranma", BRIDGE_SEMICOLON),
        (
            "qp_uppercase_and_duplicate_apostrophe",
            QUANPIN_DUPLICATE_APOSTROPHE,
        ),
        ("yue_apostrophe_boundary", CANTONESE_IDLE_APOSTROPHE),
        ("bo_ewts_raw_restore_backspace", TIBETAN_MISSING_CANDIDATE),
        ("qp_nihao_select_and_commit", QUANPIN_MISSING_CANDIDATE),
        ("qp_idle_passthrough", QUANPIN_IDLE_SELECTION_AND_APOSTROPHE),
        ("bridge_wubi_unique_four_code", WUBI_FIFTH_MIXED_EXTENSION),
    ];
    for (name, exact) in pairs {
        let values = exact
            .iter()
            .map(|value| (*value).to_owned())
            .collect::<Vec<_>>();
        assert!(expected_differences(name, &values));
        assert!(!expected_differences("another_scenario", &values));
        assert!(!expected_unavailable(
            name,
            "G1 adapter has no mapping for reset_context"
        ));
        let mut extra = values.clone();
        extra.push("steps[0].view.scheme: expected 0, got 2".into());
        assert!(!expected_differences(name, &extra));
        for index in 0..values.len() {
            let mut changed = values.clone();
            changed[index].push_str(" unexpected value");
            assert!(!expected_differences(name, &changed));
        }
    }
    assert!(!expected_unavailable(
        "another_scenario",
        "G1 adapter has no mapping for reset_context"
    ));
    assert!(!expected_unavailable(
        "pick_pair_becomes_word",
        "G1 adapter has no mapping for expand_initial_candidates"
    ));
    assert!(!expected_unavailable(
        "qp_initial_expansion_and_toggles",
        "G1 adapter has no mapping for expand_initial_candidates"
    ));
}

#[test]
fn a_missing_candidate_boundary_does_not_hide_another_prefix_field() {
    for (name, exact) in [
        ("remove_english_mixed", MISSING_MIXED_ENGLISH_PREFIX),
        (
            "remove_english_mixed_after_pin",
            MISSING_MIXED_ENGLISH_PREFIX,
        ),
        ("ri_english_fixed_slot_mixed", MISSING_MIXED_ENGLISH_PREFIX),
        ("ri_mixed_english_pin", MISSING_MIXED_ENGLISH_PREFIX),
        ("temp_japanese_mode", MISSING_TEMPORARY_JAPANESE_PREFIX),
        (
            "temp_japanese_from_shuangpin",
            MISSING_SHUANGPIN_JAPANESE_PREFIX,
        ),
    ] {
        let values = exact
            .iter()
            .map(|line| (*line).to_owned())
            .collect::<Vec<_>>();
        assert!(expected_prefix_differences(name, &values));
        assert!(!expected_prefix_differences(name, &[]));
        assert!(!expected_prefix_differences("another_scenario", &values));
        for index in 0..values.len() {
            let mut changed = values.clone();
            changed[index].push_str(" unexpected value");
            assert!(!expected_prefix_differences(name, &changed));
        }
        let mut extra = values;
        extra.push("steps[1].result.commit: expected <absent>, got unexpected".into());
        assert!(!expected_prefix_differences(name, &extra));
    }
}
