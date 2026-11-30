//! 上屏文字的整理，由 P1C-23 从 host-api 的 `HostSession::complete_transition` 搬入：核对光标后缀、全角转换（网址和插件行例外）、中英文之间加空格。[`InputSession::complete_transition`](super::state::InputSession::complete_transition) 按这个顺序调用它们：后缀核对、全角、加空格、再核对一次后缀。

use crate::spacing;
use crate::{CharacterWidth, Transition};
use msime_engine::SchemeType;

/// 位置以原上屏的真实后缀为准；失配时不猜测编辑器里的光标偏移：光标后缀不是上屏正文的后缀时去掉它。
pub fn drop_mismatched_cursor_suffix(result: &mut Transition) {
    if result.commit_cursor_suffix.as_ref().is_some_and(|suffix| {
        !result
            .commit
            .as_ref()
            .is_some_and(|commit| commit.ends_with(suffix))
    }) {
        result.commit_cursor_suffix = None;
    }
}

/// 全角时把上屏正文和光标后缀里的空格与可打印 ASCII 转成全角。
///
/// 不转全角的方案（韩文）无论宽度开关如何都写半角 ASCII 标点和数字；专用英文模式在任何方案里都按自己的规则走，所以它的上屏和中文方案下一样转全角。网址模式的网址部分始终是半角：上屏后 view 已回到 `none`，所以看上屏前记下的 `commit_context`；结束网址的那个标点不是网址能收的字符，照常转全角。脚本插件在 `/` 指令里给的行（UUID 之类）原样上屏，不转全角：转了以后上屏的和候选窗里显示的不一样。同一次 `/` 模式里内置指令（`/rq`）的上屏照旧转全角。
pub fn widen(result: &mut Transition) {
    let half_width_text = SchemeType::from_u8(result.view.scheme)
        .is_some_and(|scheme| !scheme.widens_full_width())
        && !result.view.dedicated_english
        && result.view.local_mode == "none";
    let url_commit = result
        .commit_context
        .as_ref()
        .is_some_and(|context| context.local_mode == "url");
    let plugin_commit = result
        .commit_context
        .as_ref()
        .is_some_and(|context| context.plugin_row);
    if result.view.character_width == CharacterWidth::Fullwidth
        && !half_width_text
        && !plugin_commit
    {
        for c in result
            .commit
            .iter_mut()
            .chain(result.commit_cursor_suffix.iter_mut())
        {
            *c = c
                .chars()
                .map(|x| {
                    if url_commit && x.is_ascii() && msime_engine::url::accepts(x as u8) {
                        x
                    } else if x == ' ' {
                        '\u{3000}'
                    } else if ('!'..='~').contains(&x) {
                        char::from_u32(x as u32 + 0xfee0).unwrap()
                    } else {
                        x
                    }
                })
                .collect();
        }
    }
}

/// 「中英文之间加空格」：这次上屏适用（[`spacing::applies`]）时，分别转换正文与后缀。边界新增的空格留在光标前，光标仍紧邻原后缀的首字符。
///
/// 排在全角转换之后：先加的半角空格会被转成 U+3000；全角下字母已是全角，本来就不会触发。宿主的简繁转换在拿到上屏文本之后才做，OpenCC 只换汉字、不动空格。之后的 `before_commit` 看到的是加过空格的文本。
pub fn space(result: &mut Transition) {
    if !spacing::applies(result.commit_context.as_ref()) {
        return;
    }
    for commit in result
        .commit
        .iter_mut()
        .chain(result.commit_cursor_suffix.iter_mut())
    {
        if let Some(spaced) = spacing::space(commit) {
            *commit = spaced;
        }
    }
}
