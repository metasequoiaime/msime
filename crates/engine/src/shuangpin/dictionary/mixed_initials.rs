//! 混输整句只接受完整音节和严格声母；纯声母串（每段都是严格声母、没有任何完整音节）同样走混合跨度查询，这样 7 个声母能拼出整句，而不是退回到前缀组的三字词（#11766）。
//!
//! 双拼的前向贪心切分在“单声母 + 完整音节”混输时会切错：`nrs`（小鹤）的 `nr` 本身是 nuan，贪心切成 `nr's`，想要的 `n'rs`（内容）就永远查不到；`qgjxt` 的 `gj` 是 gan，切成 `q'gj'xt`，勤工俭学同样丢失（#12008）。`split_alternatives` 枚举把某些两键位置改读成单声母的其他切分，供整段查询补查。

use super::super::utils::{initial_for_key, takes_two_keys};
use super::super::ShuangpinProfile;
use crate::pinyin::jianpin::extract_initial_token;
use crate::pinyin::syllables::{is_intact, is_prefix};

/// Inputs longer than this are not re-split: a single dictionary word rarely spans more keys, and the enumeration stays small (at most a few hundred splits).
const MAX_SPLIT_KEYS: usize = 12;
/// At most this many alternative splits are queried per input, closest to the greedy split first.
pub(super) const MAX_SPLIT_ALTERNATIVES: usize = 8;

fn is_strict_initial(part: &str) -> bool {
    is_prefix(part) && extract_initial_token(part) == part
}

pub(super) fn has_mixed_initials(segments: &[String]) -> bool {
    segments.len() >= 2
        && segments.iter().any(|part| !is_intact(part))
        && segments
            .iter()
            .all(|part| is_intact(part) || is_strict_initial(part))
}

/// 贪心切分里有单键段时，列出同一串按键的其他“完整音节 + 严格声母”切分（用 `'` 分隔的双拼码）。
///
/// Only splits that keep at least one two-key syllable are returned: a split made of lone initials only is the pure-initial reading, which the greedy query already reaches for inputs like `dll` and must keep its current answers. Splits are ordered by how many lone initials they use (fewest first), then by enumeration order, and capped at [`MAX_SPLIT_ALTERNATIVES`]. Inputs with manual delimiters, non-lowercase keys, or no lone key in the greedy split yield nothing, so complete shuangpin input is untouched.
pub(super) fn split_alternatives(
    pure: &str,
    greedy: &str,
    profile: &ShuangpinProfile,
) -> Vec<String> {
    let bytes = pure.as_bytes();
    if bytes.len() < 3
        || bytes.len() > MAX_SPLIT_KEYS
        || !bytes.iter().all(u8::is_ascii_lowercase)
        || !greedy.split('\'').any(|piece| piece.len() == 1)
    {
        return Vec::new();
    }
    let lone_initial = |position: usize| {
        is_strict_initial(initial_for_key(&pure[position..position + 1], profile))
    };
    let mut found: Vec<(usize, String)> = Vec::new();
    let mut widths: Vec<usize> = Vec::with_capacity(bytes.len());
    collect_splits(
        bytes.len(),
        0,
        &mut widths,
        &|position| takes_two_keys(bytes, position, profile),
        &lone_initial,
        &mut |widths| {
            let lone = widths.iter().filter(|&&width| width == 1).count();
            if lone == widths.len() {
                return;
            }
            let mut split = String::with_capacity(bytes.len() + widths.len());
            let mut position = 0;
            for &width in widths {
                if position > 0 {
                    split.push('\'');
                }
                split.push_str(&pure[position..position + width]);
                position += width;
            }
            if split != greedy {
                found.push((lone, split));
            }
        },
    );
    // Stable: equal lone counts keep the two-key-first enumeration order.
    found.sort_by_key(|(lone, _)| *lone);
    found.truncate(MAX_SPLIT_ALTERNATIVES);
    found.into_iter().map(|(_, split)| split).collect()
}

fn collect_splits(
    length: usize,
    position: usize,
    widths: &mut Vec<usize>,
    pair: &dyn Fn(usize) -> bool,
    lone: &dyn Fn(usize) -> bool,
    emit: &mut dyn FnMut(&[usize]),
) {
    if position == length {
        emit(widths);
        return;
    }
    if pair(position) {
        widths.push(2);
        collect_splits(length, position + 2, widths, pair, lone, emit);
        widths.pop();
    }
    if lone(position) {
        widths.push(1);
        collect_splits(length, position + 1, widths, pair, lone, emit);
        widths.pop();
    }
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::shuangpin::profile::profile;
    use crate::shuangpin::utils::pinyin_segmentation;
    use crate::types::ShuangpinProfileKind;

    fn xiaohe() -> &'static ShuangpinProfile {
        profile(ShuangpinProfileKind::Xiaohe).unwrap()
    }

    fn alternatives(pure: &str) -> Vec<String> {
        split_alternatives(pure, &pinyin_segmentation(pure, xiaohe()), xiaohe())
    }

    #[test]
    fn lone_initials_inside_greedy_pairs_are_offered() {
        assert_eq!(pinyin_segmentation("nrs", xiaohe()), "nr's");
        assert_eq!(alternatives("nrs"), ["n'rs"]);
        assert_eq!(pinyin_segmentation("qgjxt", xiaohe()), "q'gj'xt");
        assert!(alternatives("qgjxt").contains(&"q'g'j'xt".to_owned()));
    }

    #[test]
    fn complete_and_pure_initial_inputs_get_no_alternatives() {
        // Complete shuangpin keeps the greedy split only.
        assert!(alternatives("nihc").is_empty());
        assert!(alternatives("gsju").is_empty());
        // Every other split of these is lone initials only.
        for typed in ["dll", "cku", "pyb", "cwu"] {
            assert!(alternatives(typed).is_empty(), "{typed}");
        }
        assert!(split_alternatives("n'rs", "n'rs", xiaohe()).is_empty());
        assert!(alternatives(&"nrs".repeat(5)).is_empty());
    }

    #[test]
    fn alternatives_are_capped_and_ordered_by_lone_initials() {
        let typed = "nrsnrsnrs";
        let found = alternatives(typed);
        assert_eq!(found.len(), MAX_SPLIT_ALTERNATIVES);
        let lone = |split: &str| split.split('\'').filter(|piece| piece.len() == 1).count();
        assert!(found
            .windows(2)
            .all(|pair| lone(&pair[0]) <= lone(&pair[1])));
        assert!(found.iter().all(|split| split.replace('\'', "") == typed));
    }
}
