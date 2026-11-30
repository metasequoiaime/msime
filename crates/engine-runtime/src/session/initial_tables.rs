//! 构造独立会话前已经解析的 G5 表快照；只填 EngineOptions，不刷新视图或推进代次。

use super::standalone::TypingEffect;
use msime_engine::host::EngineOptions;
use msime_engine::{CommandTableEntry, MentionEntry, QuickPhraseEntry, SharedKeymap};

/// 初始表与 live G5 使用同一组类型；缺省字段保留构造选项，空集合显式清空。
#[derive(Default)]
pub struct InitialTables {
    pub command_table: Option<Vec<CommandTableEntry>>,
    pub mention_entries: Option<Vec<MentionEntry>>,
    pub quick_phrase_table: Option<Vec<QuickPhraseEntry>>,
    /// 外层 None 不覆盖，Some(None) 回到方案自己的辅助码表。
    pub helpcode_table: Option<Option<SharedKeymap>>,
    /// 初始快照的特效设置最后安装，覆盖 host_json 的同名设置。
    pub typing_effect: Option<TypingEffect>,
}

impl InitialTables {
    pub(super) fn install(self, options: &mut EngineOptions) -> Option<TypingEffect> {
        if let Some(table) = self.command_table {
            options.command_table = table;
        }
        if let Some(entries) = self.mention_entries {
            options.mention_entries = entries;
        }
        if let Some(table) = self.quick_phrase_table {
            options.quick_phrase_table = table;
        }
        if let Some(table) = self.helpcode_table {
            options.helpcode_table = table;
        }
        self.typing_effect
    }
}
