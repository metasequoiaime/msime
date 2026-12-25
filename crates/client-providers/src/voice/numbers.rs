//! 把识别结果里用汉字写的数字改成打字时习惯的阿拉伯数字（二零二四年 → 2024年，百分之十二 → 12%，三百二十块 → 320块）。
//!
//! 只用于自己不做反向文本规整的模型：X-ASR transducer（`online_transducer`、`offline_transducer`）一个阿拉伯数字都不写，而 SenseVoice 和 FunASR-nano 在 sherpa-onnx 里已经打开了模型自带的 ITN。见 [`applies_to_kind`]。
//!
//! 原则是宁可少改：汉字数字大量出现在不表示数量的词里（一个、十分、万一、一点儿），改错一个比漏改一个难受得多。所以只在下面这些读起来确定是数的场合改写，其余一律保留汉字：
//!
//! - 百分数：百分之十二 → 12%，百分之三点五 → 3.5%。
//! - 年份：两到四个数字字后接「年」（二零二四年、九八年），两个数字字后接「后」或「年代」（八零后）。
//! - 完整日期：某月某日（号）。
//! - 时刻：小时后接「点」，再接「X分」、「半」或「整」，或接省掉「分」的两位分钟（十点十五）；只有小时时，前面要有星期或时段词，或者是一段时间的一头（八点到十点）。
//! - 小数：后面跟着单位（元、公斤、万、亿……），或整数部分是零（零点五）。
//! - 版本号和 IP 地址：「版本」后面用「点」连起来的三段以上（版本二点零点三 → 版本2.0.3），或四段都不超过 255 的数（一九二点一六八点一点一）。其他两个以上「点」连起来的数整段保留。
//! - 带位的整数：含十、百、千、万、亿并且读得通的数（三百二十、一千四百万、两万五）。只有一个「十」时，要后接量词或前有「第」。
//! - 一头不满二十的范围和比分：十八到二十五岁 → 18到25岁，二十一比十九 → 21比19。下限可能省了位的（三到五百块）整段保留。
//! - 三个及以上的数字字连写（电话、编号）：一三八零零 → 13800，其中的「一」可以读成「幺」。
//!
//! 约数（几十、二十几、十来个）、百分数以外的分数（二十分之一）、并列的两个数（三四个）、叠词（三三两两）和几个固定说法（二百五、一五一十）保留汉字。

/// 这种模型的最终文本是否要经过 [`convert`]。按清单里的 `kind` 判断，所以在这一规则出现之前装好的模型同样适用，不必重装。
pub fn applies_to_kind(kind: &str) -> bool {
    matches!(kind, "online_transducer" | "offline_transducer")
}

/// 读起来像数、其实不是的固定说法，整段保留。
const KEEP_AS_WRITTEN: &[&str] = &[
    "二百五",
    "一五一十",
    "十全十美",
    "五十步笑百步",
    "三十而立",
    "四十不惑",
    "十万火急",
    "十万八千里",
    "七十二变",
    "三十六计",
    "十八般",
    "十有八九",
    "九九归一",
    "百分之百",
    "七零八落",
    "七零八碎",
    "零七八碎",
    "二八年华",
    "一百单八",
    "一千零一夜",
];

/// 一天中的时段词：后面的「X点」即使没有分钟也是钟点。
const TIMES_OF_DAY: &[&str] = &[
    "凌晨", "早上", "早晨", "上午", "中午", "下午", "傍晚", "晚上", "夜里", "半夜", "今晚", "明早",
    "明晚",
];

/// 小数后面跟着这些字时一定是一个量。
const DECIMAL_UNITS: &[&str] = &[
    "万", "亿", "元", "块", "角", "毛", "米", "公里", "千米", "厘米", "毫米", "公斤", "千克", "克",
    "斤", "吨", "升", "毫升", "度", "秒", "倍", "寸", "英寸", "分",
];

/// 单独一个「十」后面跟着这些量词时才写成 10。
const MEASURES: &[&str] = &[
    "个", "人", "位", "名", "次", "遍", "天", "年", "月", "日", "号", "岁", "分钟", "秒", "小时",
    "元", "块", "米", "公里", "斤", "公斤", "件", "条", "张", "本", "页", "家", "款", "台", "辆",
    "届", "期", "章", "节", "层", "楼", "点",
];

fn digit_of(c: char) -> Option<u64> {
    let value = match c {
        '零' | '〇' => 0,
        '一' => 1,
        '二' | '两' => 2,
        '三' => 3,
        '四' => 4,
        '五' => 5,
        '六' => 6,
        '七' => 7,
        '八' => 8,
        '九' => 9,
        _ => return None,
    };
    Some(value)
}

fn place_of(c: char) -> Option<u64> {
    match c {
        '十' => Some(10),
        '百' => Some(100),
        '千' => Some(1_000),
        _ => None,
    }
}

fn is_numeral(c: char) -> bool {
    digit_of(c).is_some() || place_of(c).is_some() || c == '万' || c == '亿'
}

fn ascii_digit(value: u64) -> char {
    char::from_digit((value % 10) as u32, 10).unwrap_or('0')
}

/// 文本按字符切开后的视图，所有规则都在它上面按位置匹配。
struct Text {
    chars: Vec<char>,
}

impl Text {
    fn at(&self, index: usize) -> Option<char> {
        self.chars.get(index).copied()
    }

    fn has(&self, index: usize, word: &str) -> bool {
        word.chars()
            .enumerate()
            .all(|(offset, c)| self.at(index + offset) == Some(c))
    }

    fn has_any<'a>(&self, index: usize, words: &[&'a str]) -> Option<&'a str> {
        words.iter().copied().find(|word| self.has(index, word))
    }

    fn ends_with_any(&self, end: usize, words: &[&str]) -> bool {
        words.iter().any(|word| {
            let length = word.chars().count();
            end >= length && self.has(end - length, word)
        })
    }

    /// 从 `start` 起连续的数字字和位字的结束位置。
    fn numeral_end(&self, start: usize) -> usize {
        let mut end = start;
        while self.at(end).is_some_and(is_numeral) {
            end += 1;
        }
        end
    }

    /// 从 `start` 起连续的数字字（不含位字）的结束位置：小数点后的部分只由它们组成。
    fn digit_end(&self, start: usize) -> usize {
        let mut end = start;
        while self.at(end).and_then(digit_of).is_some() {
            end += 1;
        }
        end
    }

    fn slice(&self, start: usize, end: usize) -> &[char] {
        &self.chars[start..end]
    }
}

/// 一段只含数字字的串写成数字（二零二四 → 2024）。
fn digit_string(chars: &[char]) -> Option<String> {
    chars
        .iter()
        .map(|c| digit_of(*c).map(ascii_digit))
        .collect()
}

/// 万以下的一节：千、百、十与数字，允许中间的「零」和末尾省略的位（三千五 = 3500）。
fn section_value(chars: &[char]) -> Option<u64> {
    if chars.is_empty() {
        return None;
    }
    let mut total = 0u64;
    let mut pending: Option<u64> = None;
    let mut last_place = 10_000u64;
    let mut zero_after_place = false;
    for (index, c) in chars.iter().copied().enumerate() {
        if let Some(place) = place_of(c) {
            if place >= last_place {
                return None;
            }
            let count = match pending.take() {
                Some(digit) => digit,
                // 开头单独的「十」就是一十；其他位前面必须有数字。
                None if place == 10 && index == 0 => 1,
                None => return None,
            };
            total += count * place;
            last_place = place;
            zero_after_place = false;
        } else {
            let digit = digit_of(c)?;
            if pending.is_some() {
                // 两个数字并列（三四）读不成一个数。
                return None;
            }
            if digit == 0 {
                if zero_after_place || last_place == 10_000 {
                    return None;
                }
                zero_after_place = true;
            } else {
                pending = Some(digit);
            }
        }
    }
    match pending {
        None if zero_after_place => None,
        None => Some(total),
        Some(digit) if last_place == 10_000 => Some(digit),
        Some(digit) if zero_after_place || last_place == 10 => Some(total + digit),
        // 末尾省略了位：三千五是 3500。
        Some(digit) => Some(total + digit * last_place / 10),
    }
}

/// 整个数的值：先按亿、再按万切开，每一节交给 [`section_value`]。读不通时为 None。
fn cardinal_value(chars: &[char]) -> Option<u64> {
    if let [only] = chars {
        if digit_of(*only) == Some(0) {
            return Some(0);
        }
    }
    for (unit_char, unit) in [('亿', 100_000_000u64), ('万', 10_000u64)] {
        if let Some(split) = chars.iter().position(|c| *c == unit_char) {
            let rest = &chars[split + 1..];
            // 低位再含同级单位时必然不小于当前单位，递归前拒绝；每条路径最多经过亿、万、节三层。
            if rest.contains(&unit_char) {
                return None;
            }
            let high = cardinal_value(&chars[..split])?;
            let low = match rest {
                [] => 0,
                // 两万五：位后只剩一个数字时，它是下一位。
                [single] if digit_of(*single).is_some_and(|d| d > 0) => {
                    digit_of(*single)? * (unit / 10)
                }
                ['零', tail @ ..] => cardinal_value(tail)?,
                _ => cardinal_value(rest)?,
            };
            if high == 0 || low >= unit {
                return None;
            }
            return high.checked_mul(unit)?.checked_add(low);
        }
    }
    section_value(chars)
}

/// 一段整数的写法：以万或亿结尾、前面没有更大的位时保留这个字（一千四百万 → 1400万），否则写成完整的数。
fn cardinal_written(chars: &[char]) -> Option<String> {
    let value = cardinal_value(chars)?;
    if let Some((last, body)) = chars.split_last() {
        if (*last == '万' || *last == '亿') && !body.contains(&'万') && !body.contains(&'亿') {
            return Some(format!("{}{}", cardinal_value(body)?, last));
        }
    }
    Some(value.to_string())
}

/// 一个匹配：从当前位置到 `end` 的文字换成 `written`。
struct Match {
    end: usize,
    written: String,
}

/// 百分之 + 数（可带小数）。
fn percent(text: &Text, start: usize) -> Option<Match> {
    let number_start = start + 3;
    let run_end = text.numeral_end(number_start);
    if run_end == number_start {
        return None;
    }
    // 保留时也消耗整段，防止后续整数规则再改写约数里的「二十」。
    let original = |end| {
        Some(Match {
            end,
            written: text.slice(start, end).iter().collect(),
        })
    };
    let mut end = run_end;
    let fraction = if text.at(end) == Some('点') {
        let fraction_end = text.numeral_end(end + 1);
        let Some(fraction) =
            digit_string(text.slice(end + 1, fraction_end)).filter(|f| !f.is_empty())
        else {
            return original(fraction_end);
        };
        end = fraction_end;
        Some(fraction)
    } else {
        None
    };
    if matches!(text.at(end), Some('几' | '多' | '来')) {
        return original(end + 1);
    }
    // 整段必须读得通，不能只改写「百分之三四十」开头的合法前缀。
    let Some(value) = cardinal_value(text.slice(number_start, run_end)) else {
        return original(end);
    };
    let written = fraction.map_or_else(
        || value.to_string(),
        |fraction| format!("{value}.{fraction}"),
    );
    Some(Match {
        end,
        written: format!("{written}%"),
    })
}

/// 两个以上「点」连起来的一串数：版本号（版本二点零点三）和 IP 地址（一九二点一六八点一点一）写成数字，其余（八点十点十二点各一次）分不清，整段保留，不能按小数或时刻只改其中一截。
///
/// 每一截里的「一」都可以读成「幺」（幺九二点幺六八点一点幺），所以先于号码规则判断。
fn dotted(text: &Text, start: usize) -> Option<Match> {
    let part_end = |from: usize| {
        let mut end = from;
        while text.at(end).is_some_and(|c| c == '幺' || is_numeral(c)) {
            end += 1;
        }
        end
    };
    let mut end = part_end(start);
    if end == start {
        return None;
    }
    let mut parts = vec![(start, end)];
    while text.at(end) == Some('点') {
        let part_end = part_end(end + 1);
        if part_end == end + 1 {
            break;
        }
        parts.push((end + 1, part_end));
        end = part_end;
    }
    if parts.len() < 3 {
        return None;
    }
    let written: Option<Vec<String>> = parts
        .iter()
        .map(|&(from, to)| {
            let part: Vec<char> = text
                .slice(from, to)
                .iter()
                .map(|&c| if c == '幺' { '一' } else { c })
                .collect();
            digit_string(&part).or_else(|| Some(cardinal_value(&part)?.to_string()))
        })
        .collect();
    // 后面还有「点」说明是几个钟点，跟着单位说明最后一截是量。
    let closed = text.at(end) != Some('点') && text.has_any(end, DECIMAL_UNITS).is_none();
    let written = written.filter(|parts| {
        let version =
            text.ends_with_any(start, &["版本", "版本号", "版本是", "版本号是", "V", "v"]);
        let address = parts.len() == 4 && parts.iter().all(|part| part.parse::<u8>().is_ok());
        closed && (version || address)
    });
    Some(Match {
        end,
        written: written.map_or_else(
            || text.slice(start, end).iter().collect(),
            |parts| parts.join("."),
        ),
    })
}

/// 分数：整段保留汉字。几分之一这类说法的分母常是单个数字字，本来就不改；只改带位的那一半会写成「20分之一」「万分之25」。
fn fraction(text: &Text, start: usize, run_end: usize) -> Option<Match> {
    let numerator = run_end + 2;
    // 「二十分之前」的「分」是分钟，后面没有数。
    if !text.has(run_end, "分之") || text.numeral_end(numerator) == numerator {
        return None;
    }
    let mut end = text.numeral_end(numerator);
    if text.at(end) == Some('点') {
        let decimals_end = text.digit_end(end + 1);
        if decimals_end > end + 1 {
            end = decimals_end;
        }
    }
    Some(Match {
        end,
        written: text.slice(start, end).iter().collect(),
    })
}

/// 年份、年代：二零二四年、九八年、八零后、九零年代。
fn year(text: &Text, start: usize, run_end: usize) -> Option<Match> {
    let run = text.slice(start, run_end);
    // 年份不用「两」来读；带「两」的是约数（一两年、两三年）。相邻递增的两个数字（三四年、七八年）同样是约数：把它们当成年份的代价（三四年前 → 34年前）比漏改二三年、八九年这类简称大。
    if run.contains(&'两') {
        return None;
    }
    if let [first, second] = run {
        if digit_of(*second)
            .zip(digit_of(*first))
            .is_some_and(|(b, a)| b == a + 1)
        {
            return None;
        }
    }
    let digits = digit_string(run)?;
    let after_year = text.at(run_end) == Some('年') && !text.has(run_end, "年级");
    let decade = run.len() == 2 && (text.at(run_end) == Some('后') || text.has(run_end, "年代"));
    ((2..=4).contains(&run.len()) && (after_year || decade)).then_some(Match {
        end: run_end,
        written: digits,
    })
}

/// 月和日都在的日期：十月一日、三月十五号。
fn date(text: &Text, start: usize, run_end: usize) -> Option<Match> {
    let month = cardinal_value(text.slice(start, run_end))?;
    if text.at(run_end) != Some('月') || !(1..=12).contains(&month) {
        return None;
    }
    let day_start = run_end + 1;
    let day_end = text.numeral_end(day_start);
    let day = cardinal_value(text.slice(day_start, day_end))?;
    let mark = text.at(day_end).filter(|c| matches!(c, '日' | '号'))?;
    if !(1..=31).contains(&day) {
        return None;
    }
    Some(Match {
        end: day_end + 1,
        written: format!("{month}月{day}{mark}"),
    })
}

/// 时刻：小时 + 点 + 分钟/半/整，或者时段词后的「X点」。
fn clock(text: &Text, start: usize, run_end: usize) -> Option<Match> {
    if text.at(run_end) != Some('点') {
        return None;
    }
    // 「周二十点」的「二」属于星期。只在时刻匹配成功时拆开，不能改写「每周二十点五公里」。
    let weekday = run_end > start + 1
        && matches!(text.chars[start], '一' | '二' | '三' | '四' | '五' | '六')
        && text.ends_with_any(start, &["周", "星期", "礼拜"]);
    let hour_start = start + usize::from(weekday);
    // 「第三点」是条目，不是三点钟。
    if text.ends_with_any(hour_start, &["第"]) {
        return None;
    }
    let hour = cardinal_value(text.slice(hour_start, run_end)).filter(|&hour| hour <= 24)?;
    let mut found = clock_suffix(
        text,
        run_end + 1,
        hour,
        weekday
            || text.ends_with_any(start, TIMES_OF_DAY)
            || in_time_range(text, start, run_end + 1),
        !refers_to_a_point(text, hour_start, run_end),
    )?;
    if weekday {
        found.written.insert(0, text.chars[start]);
    }
    Some(found)
}

/// 「这一点二十世纪就有人提出」「这两点二十年前就定了」：「点」是前面说过的一条，后面的数不是分钟。「一点」还常是「有一点」「差一点」，所以一点前面要没有别的字或是「从」，才接省掉「分」的分钟。
fn refers_to_a_point(text: &Text, start: usize, run_end: usize) -> bool {
    text.ends_with_any(start, &["这", "那", "哪", "以上", "以下", "上述"])
        || (text.slice(start, run_end) == ['一'] && !stands_alone(text, start))
}

/// `start` 前面没有别的字，或者是「从」。
fn stands_alone(text: &Text, start: usize) -> bool {
    start
        .checked_sub(1)
        .and_then(|index| text.at(index))
        .is_none_or(|c| c == '从' || !c.is_alphanumeric())
}

/// 「八点到十点」「十点半到两点」里的钟点：没有时段词也确定是时刻。否则十以上的那一头按「X点」的量词规则改了，另一头还是汉字。
fn in_time_range(text: &Text, start: usize, after_point: usize) -> bool {
    const TO: [char; 2] = ['到', '至'];
    let previous = |back: usize| start.checked_sub(back).and_then(|index| text.at(index));
    if previous(1).is_some_and(|c| TO.contains(&c)) && matches!(previous(2), Some('点' | '半')) {
        return true;
    }
    if !text.at(after_point).is_some_and(|c| TO.contains(&c)) {
        return false;
    }
    let next = after_point + 1;
    let next_end = text.numeral_end(next);
    // 「早一点到十点」的「一点」不是钟点，一点前面要没有别的字或是「从」。
    let one = text.slice(start, after_point - 1) == ['一'];
    (!one || stands_alone(text, start))
        && text.at(next_end) == Some('点')
        && cardinal_value(text.slice(next, next_end)).is_some_and(|hour| hour <= 24)
}

fn clock_suffix(
    text: &Text,
    after_point: usize,
    hour: u64,
    after_time_of_day: bool,
    bare_minutes: bool,
) -> Option<Match> {
    let minute_run = text.numeral_end(after_point);
    if minute_run > after_point {
        // 分钟：数 + 分（不是「分钟」）。点后跟着数却没有「分」时，可能是小数也可能是时刻，交给小数规则或保留。
        let said = text.slice(after_point, minute_run);
        let padded = said.len() > 1 && said[0] == '零';
        let minute = cardinal_value(if padded { &said[1..] } else { said }).filter(|m| *m < 60)?;
        if text.at(minute_run) != Some('分') || text.has(minute_run, "分钟") {
            // 口语常省掉「分」。小数是逐字读的（三点一五），所以带「十」的两位数只能是分钟；「零五」两者都像，要有时段词。后面还跟着量词或约数词时，这个数不属于时刻。
            let spoken =
                (said.len() > 1 && said.contains(&'十') && (bare_minutes || after_time_of_day))
                    || (padded && after_time_of_day);
            let counted = text.has_any(minute_run, MEASURES).is_some()
                || text.has_any(minute_run, DECIMAL_UNITS).is_some()
                || text.has_any(minute_run, &["世纪", "年代"]).is_some()
                || matches!(text.at(minute_run), Some('几' | '多' | '来'));
            return (spoken && !counted).then(|| Match {
                end: minute_run,
                written: format!("{hour}点{minute:02}"),
            });
        }
        // 「X点十分」也是「这一点十分重要」里的副词「十分」，没有时段词时分不清，保留汉字。
        if said == ['十'] && !after_time_of_day {
            return None;
        }
        let written = if padded {
            format!("{hour}点{minute:02}分")
        } else {
            format!("{hour}点{minute}分")
        };
        return Some(Match {
            end: minute_run + 1,
            written,
        });
    }
    // 半、整：「一点半」常是「一点儿」开头，所以小时是一时要有时段词。
    if let Some(mark @ ('半' | '整')) = text.at(after_point) {
        return (hour != 1 || after_time_of_day).then(|| Match {
            end: after_point + 1,
            written: format!("{hour}点{mark}"),
        });
    }
    after_time_of_day.then(|| Match {
        end: after_point,
        written: format!("{hour}点"),
    })
}

/// 小数：整数 + 点 + 数字串，后面跟单位，或整数部分为零。
fn decimal(text: &Text, start: usize, run_end: usize) -> Option<Match> {
    let whole = cardinal_value(text.slice(start, run_end))?;
    if text.at(run_end) != Some('点') {
        return None;
    }
    let fraction_end = text.digit_end(run_end + 1);
    let fraction = digit_string(text.slice(run_end + 1, fraction_end)).filter(|f| !f.is_empty())?;
    // 「分之」属于百分数，不是单位「分」。
    let unit = text
        .has_any(fraction_end, DECIMAL_UNITS)
        .filter(|u| *u != "分" || !text.has(fraction_end, "分之"));
    if unit.is_none() && text.at(start) != Some('零') {
        return None;
    }
    // 万、亿并进数里：三点五亿 → 3.5亿。
    Some(match unit {
        Some(big @ ("万" | "亿")) => Match {
            end: fraction_end + 1,
            written: format!("{whole}.{fraction}{big}"),
        },
        _ => Match {
            end: fraction_end,
            written: format!("{whole}.{fraction}"),
        },
    })
}

/// 整个数字字连写的串：三个以上写成数字（电话、编号），叠词和带「两」的不算。
fn digit_run(text: &Text, start: usize, run_end: usize) -> Option<Match> {
    let run = text.slice(start, run_end);
    if run.len() < 3 || run.contains(&'两') {
        return None;
    }
    // 三三两两、七七八八这样的 AABB 叠词。
    if run.len() == 4 && run[0] == run[1] && run[2] == run[3] {
        return None;
    }
    Some(Match {
        end: run_end,
        written: digit_string(run)?,
    })
}

/// 带「幺」的号码：电话、房间号里的「一」常读成「幺」，连着三个以上数字字才算（幺幺零、一三八幺二三……）。「幺」不当作普通数字字，「老幺三岁」「幺儿」不受影响。
fn spelled_number(text: &Text, start: usize) -> Option<Match> {
    let digit = |c: char| if c == '幺' { Some(1) } else { digit_of(c) };
    let mut end = start;
    while text.at(end).is_some_and(|c| digit(c).is_some()) {
        end += 1;
    }
    let run = text.slice(start, end);
    if run.len() < 3 || !run.contains(&'幺') || run.contains(&'两') {
        return None;
    }
    // 后面紧跟位字时，最后一个数字字属于下一个数（幺妹三百块这类不会连成三个，留作保险）。
    if text.at(end).is_some_and(is_numeral) {
        return None;
    }
    Some(Match {
        end,
        written: run
            .iter()
            .map(|c| digit(*c).map(ascii_digit))
            .collect::<Option<String>>()?,
    })
}

/// 带位的整数。
fn cardinal(text: &Text, start: usize, run_end: usize) -> Option<Match> {
    let run = text.slice(start, run_end);
    if !run
        .iter()
        .any(|c| place_of(*c).is_some() || *c == '万' || *c == '亿')
    {
        return None;
    }
    // 约数：几十、数百、二十几、十来个。
    let before = start.checked_sub(1).and_then(|index| text.at(index));
    if matches!(before, Some('几' | '数')) || matches!(text.at(run_end), Some('几' | '来')) {
        return None;
    }
    // 二十点五、十二点零五：没有单位也没有时段词，分不清小数和时刻，只改「点」前面会写成「20点五」，整段保留。
    if text.at(run_end) == Some('点') {
        let tail_end = text.digit_end(run_end + 1);
        if tail_end > run_end + 1
            && tail_end == text.numeral_end(run_end + 1)
            && text.has_any(tail_end, MEASURES).is_none()
        {
            return Some(Match {
                end: tail_end,
                written: text.slice(start, tail_end).iter().collect(),
            });
        }
    }
    // 单独的十和十一到十九常是别的词（十分、十全、十一长假），后面跟着量词或前面有「第」才确定是数。
    let teens = run.first() == Some(&'十') && run.len() <= 2;
    if teens && text.has_any(run_end, MEASURES).is_none() && before != Some('第') {
        return None;
    }
    // 三十六度五、二十块零五是一个数的口语读法，只改前半截会写成「36度五」；和三块五一样整段保留。后面跟量词的（一百元一张、三十块两个）照常改。
    if matches!(text.at(run_end), Some('度' | '块' | '元')) {
        let tail = run_end + 1;
        let tail_end = text.numeral_end(tail);
        let spoken_fraction = match text.slice(tail, tail_end) {
            ['零', digit] => digit_of(*digit).is_some_and(|value| value > 0),
            [digit] => matches!(digit, '二' | '三' | '四' | '五' | '六' | '七' | '八' | '九'),
            _ => false,
        };
        if spoken_fraction && text.has_any(tail_end, MEASURES).is_none() {
            return None;
        }
    }
    Some(Match {
        end: run_end,
        written: cardinal_written(run)?,
    })
}

/// 单独看不会改写的小数目：一个数字字，或十到十九。
fn small_number(chars: &[char]) -> Option<u64> {
    match chars {
        [digit] | ['十', digit] if digit_of(*digit).is_some() => cardinal_value(chars),
        ['十'] => Some(10),
        _ => None,
    }
}

/// 周五、初三、高三、老三、张三、双十一：前面的字和数字字是一个词，数字字不是数目。
fn belongs_to_a_word(text: &Text, start: usize) -> bool {
    start
        .checked_sub(1)
        .and_then(|index| text.at(index))
        .is_some_and(|c| "周期拜初高大研月点分年号日双比几数老小阿张李王赵".contains(c))
}

/// 二十一比十九：一边会按带位的整数改写，另一边是小数目时两边都改。两边都小的（三比二、十一比九）照旧保留汉字。
fn ratio(text: &Text, start: usize, run_end: usize) -> Option<Match> {
    if text.at(run_end) != Some('比') || belongs_to_a_word(text, start) {
        return None;
    }
    let right = run_end + 1;
    let end = text.numeral_end(right);
    if text.has_any(right, KEEP_AS_WRITTEN).is_some()
        || matches!(text.at(end), Some('几' | '来' | '点' | '分'))
    {
        return None;
    }
    let sides = (text.slice(start, run_end), text.slice(right, end));
    let written = |chars: &[char]| {
        chars
            .iter()
            .any(|c| place_of(*c).is_some())
            .then(|| cardinal_written(chars))
            .flatten()
    };
    let (left, right) = match (small_number(sides.0), small_number(sides.1)) {
        (Some(small), None) => (small.to_string(), written(sides.1)?),
        (None, Some(small)) if text.has_any(end, MEASURES).is_none() => {
            (written(sides.0)?, small.to_string())
        }
        _ => return None,
    };
    Some(Match {
        end,
        written: format!("{left}比{right}"),
    })
}

/// 「五到二十个」「十八到二十五岁」：下限单独看不会改，上限却会按带位的整数改写，两头要一起判断。
fn count_range(text: &Text, start: usize, run_end: usize) -> Option<Match> {
    let low = text.slice(start, run_end);
    let low_value = small_number(low).filter(|value| *value > 0)?;
    let joiner = text.at(run_end).filter(|c| matches!(c, '到' | '至'))?;
    let before = start.checked_sub(1).and_then(|index| text.at(index));
    if belongs_to_a_word(text, start) {
        return None;
    }
    let high = run_end + 1;
    let high_end = text.numeral_end(high);
    if text.has_any(high, KEEP_AS_WRITTEN).is_some() || date(text, high, high_end).is_some() {
        return None;
    }
    // 三到五百块可以是三百到五百，也可以是三到五百；写成「3到500」就只剩后一种意思，整段保留。
    let omitted_place = match text.slice(high, high_end) {
        [digit, places @ ..] if !places.is_empty() => {
            digit_of(*digit).is_some_and(|value| value > low_value)
                && places
                    .iter()
                    .all(|c| place_of(*c).is_some() || matches!(c, '万' | '亿'))
        }
        _ => false,
    };
    // 「一到三十岁就……」的「一到」是「刚到」，只有从一到、第一到确定是下限；一到两百块仍是省了位的范围。
    let just_arrived = low == ['一'] && !matches!(before, Some('从' | '第'));
    if omitted_place && (!just_arrived || matches!(text.at(high), Some('两' | '二'))) {
        return Some(Match {
            end: high_end,
            written: text.slice(start, high_end).iter().collect(),
        });
    }
    if just_arrived {
        return None;
    }
    let found = clock(text, high, high_end)
        .or_else(|| decimal(text, high, high_end))
        .or_else(|| cardinal(text, high, high_end))
        .filter(|found| found.written.starts_with(|c: char| c.is_ascii_digit()))?;
    Some(Match {
        end: found.end,
        written: format!("{low_value}{joiner}{}", found.written),
    })
}

/// 把 `text` 里读起来确定是数的汉字数字改写成阿拉伯数字，其余原样返回。
pub fn convert(text: &str) -> String {
    let text = Text {
        chars: text.chars().collect(),
    };
    let mut out = String::with_capacity(text.chars.len() * 3);
    let mut index = 0;
    while index < text.chars.len() {
        // 固定说法以数字结尾且后面紧跟数字字时，可能只是更长数字的开头（二百五十块），交给下面的规则整段读。
        if let Some(kept) = text.has_any(index, KEEP_AS_WRITTEN).filter(|kept| {
            !kept.chars().last().is_some_and(is_numeral)
                || !text
                    .at(index + kept.chars().count())
                    .is_some_and(is_numeral)
        }) {
            out.push_str(kept);
            index += kept.chars().count();
            continue;
        }
        if let Some(found) = text
            .has(index, "百分之")
            .then(|| percent(&text, index))
            .flatten()
        {
            out.push_str(&found.written);
            index = found.end;
            continue;
        }
        if let Some(found) = dotted(&text, index).or_else(|| spelled_number(&text, index)) {
            out.push_str(&found.written);
            index = found.end;
            continue;
        }
        if !is_numeral(text.chars[index]) {
            out.push(text.chars[index]);
            index += 1;
            continue;
        }
        let run_end = text.numeral_end(index);
        let found = fraction(&text, index, run_end)
            .or_else(|| year(&text, index, run_end))
            .or_else(|| date(&text, index, run_end))
            .or_else(|| clock(&text, index, run_end))
            .or_else(|| decimal(&text, index, run_end))
            .or_else(|| count_range(&text, index, run_end))
            .or_else(|| ratio(&text, index, run_end))
            .or_else(|| digit_run(&text, index, run_end))
            .or_else(|| cardinal(&text, index, run_end));
        match found {
            Some(found) => {
                out.push_str(&found.written);
                index = found.end;
            }
            None => {
                out.extend(text.slice(index, run_end));
                index = run_end;
            }
        }
    }
    out
}

#[cfg(test)]
mod tests {
    use super::*;

    #[track_caller]
    fn becomes(said: &str, written: &str) {
        assert_eq!(convert(said), written, "{said}");
    }

    #[track_caller]
    fn stays(said: &str) {
        becomes(said, said);
    }

    fn value(said: &str) -> Option<u64> {
        cardinal_value(&said.chars().collect::<Vec<_>>())
    }

    #[test]
    fn only_transducer_models_take_rule_based_numbers() {
        assert!(applies_to_kind("online_transducer"));
        assert!(applies_to_kind("offline_transducer"));
        assert!(!applies_to_kind("offline_sense_voice"));
        assert!(!applies_to_kind("offline_funasr_nano"));
        assert!(!applies_to_kind(""));
    }

    #[test]
    fn reads_whole_numbers() {
        assert_eq!(value("零"), Some(0));
        assert_eq!(value("十"), Some(10));
        assert_eq!(value("三百二十"), Some(320));
        assert_eq!(value("一千零八"), Some(1008));
        assert_eq!(value("三千五"), Some(3500));
        assert_eq!(value("两万五"), Some(25_000));
        assert_eq!(value("十二万零三百"), Some(120_300));
        assert_eq!(value("一千四百万"), Some(14_000_000));
        assert_eq!(value("三亿五千万"), Some(350_000_000));
        for nonsense in [
            "万一",
            "千万",
            "三四",
            "十十",
            "百",
            "一千零",
            "零零五",
            "九亿亿",
        ] {
            assert_eq!(value(nonsense), None, "{nonsense}");
        }
    }

    #[test]
    fn repeated_large_units_fit_a_small_stack() {
        const CHILD: &str = "MSIME_NUMBER_SMALL_STACK_CHILD";
        const COMPLETE: &str = "MSIME_NUMBER_SMALL_STACK_COMPLETE";
        let name = concat!(module_path!(), "::repeated_large_units_fit_a_small_stack")
            .split_once("::")
            .unwrap()
            .1;
        if let Some(target) = std::env::var_os(CHILD) {
            assert_eq!(target, name);
            std::thread::Builder::new()
                .stack_size(1024 * 1024)
                .spawn(|| {
                    for unit in ["一万", "一亿"] {
                        let said = unit.repeat(5_000);
                        assert_eq!(convert(&said), said);
                    }
                    let digits = "一".repeat(10_000);
                    assert_eq!(convert(&digits), "1".repeat(10_000));
                    let invalid = "一千".repeat(5_000);
                    assert_eq!(convert(&invalid), invalid);
                })
                .unwrap()
                .join()
                .unwrap();
            eprintln!("{COMPLETE}");
            return;
        }
        // 栈溢出会直接终止进程，子进程隔离避免拖垮其余测试。
        let output = std::process::Command::new(std::env::current_exe().unwrap())
            .args(["--exact", name, "--nocapture", "--test-threads=1"])
            .env(CHILD, name)
            .output()
            .unwrap();
        assert!(
            output.status.success(),
            "子进程失败：{}\n{}",
            String::from_utf8_lossy(&output.stdout),
            String::from_utf8_lossy(&output.stderr)
        );
        assert!(
            String::from_utf8_lossy(&output.stderr)
                .lines()
                .any(|line| line == COMPLETE),
            "子进程未完成目标测试"
        );
    }

    #[test]
    fn large_units_keep_valid_sections_and_reject_repetition() {
        assert_eq!(value("一万亿"), Some(1_000_000_000_000));
        assert_eq!(value("一万亿一万"), Some(1_000_000_010_000));
        assert_eq!(value("一亿零三万零五"), Some(100_030_005));
        for said in ["一万一万", "一亿一亿", "一亿零一亿", "一万零一万"] {
            assert_eq!(value(said), None);
            stays(said);
        }
        stays("一万一万月三号");
        stays("一亿一亿点五元");
        stays("百分之一万一万");
    }

    #[test]
    fn years_and_dates() {
        becomes("我二零二四年毕业", "我2024年毕业");
        becomes("九八年那场洪水", "98年那场洪水");
        becomes("八零后的父母", "80后的父母");
        becomes("九零年代的歌", "90年代的歌");
        becomes("十月一日放假", "10月1日放假");
        becomes("三月十五号见", "3月15号见");
        stays("三年级的学生");
        stays("五月天的演唱会");
        stays("过一两年再说");
        stays("两三年前");
        stays("三四年前的事");
        stays("七八年没见");
    }

    #[test]
    fn weekdays_do_not_become_part_of_the_hour() {
        becomes("周一十点去", "周一10点去");
        becomes("下周二十点半开会", "下周二10点半开会");
        becomes("周三十点开会", "周三10点开会");
        becomes("周四十一点半开会", "周四11点半开会");
        becomes("周五十二点半吃饭", "周五12点半吃饭");
        becomes("礼拜六十点整出发", "礼拜六10点整出发");
        becomes("星期三九点零五分到", "星期三9点05分到");
        becomes("下周二上午十点半", "下周二上午10点半");
        becomes("星期五一点半", "星期五1点半");
        becomes("下周十点半", "下周10点半");
        becomes("一周二十公里", "一周20公里");
        becomes("每周二十点五公里", "每周20.5公里");
        stays("星期二和礼拜六");
    }

    #[test]
    fn clock_times() {
        becomes("上午十点半开会", "上午10点半开会");
        becomes("晚上八点见", "晚上8点见");
        becomes("两点十五分出发", "2点15分出发");
        becomes("九点零五分到站", "9点05分到站");
        becomes("下午一点半到", "下午1点半到");
        becomes("十二点整吃饭", "12点整吃饭");
        stays("有一点累");
        stays("一点一点来");
        stays("这一点很重要");
        stays("一点半信半疑");
        stays("等五分钟");
        stays("这一点十分重要");
        stays("这两点十分关键");
        becomes("晚上八点十分到", "晚上8点10分到");
    }

    #[test]
    fn numbers_joined_by_several_points_are_not_partly_normalized() {
        becomes("版本二点零点三", "版本2.0.3");
        becomes("升级到版本号十点十二点一", "升级到版本号10.12.1");
        becomes("IP是一九二点一六八点一点一", "IP是192.168.1.1");
        becomes("网关是十点零点零点一", "网关是10.0.0.1");
        stays("八点十点十二点各一次");
        stays("二点零点三");
        stays("三百点二十点一百点五十");
        // 只有一个「点」的照旧按小数和时刻读。
        becomes("二点五公斤", "2.5公斤");
        becomes("下午三点二十分", "下午3点20分");
        stays("版本三点零");
    }

    #[test]
    fn numbers_spelled_with_yao_are_whole() {
        becomes("电话一三八幺二三四五六七八", "电话13812345678");
        becomes("拨打幺幺零", "拨打110");
        becomes("幺二零急救", "120急救");
        becomes("房间号八幺二", "房间号812");
        stays("老幺三岁");
        stays("幺儿和幺妹");
        stays("幺蛾子");
        stays("老幺二百五");
    }

    #[test]
    fn yao_inside_versions_and_addresses_is_whole() {
        becomes("IP是幺九二点幺六八点一点幺", "IP是192.168.1.1");
        becomes("IP是一九二点幺六八点一点一", "IP是192.168.1.1");
        becomes("版本二点幺点三", "版本2.1.3");
        stays("幺二零点三点五");
        becomes(
            "版本二点零点三，电话一三八幺二三四五六七八",
            "版本2.0.3，电话13812345678",
        );
    }

    #[test]
    fn fractions_are_not_partly_normalized() {
        for said in [
            "三分之一",
            "二十分之一",
            "二十五分之十二",
            "一千分之一秒",
            "万分之二十五",
            "二百分之三十五",
            "三分之二十点五",
        ] {
            stays(said);
        }
        becomes("只剩二十分之一，共三百二十块", "只剩二十分之一，共320块");
        becomes("上午十点二十分之前到", "上午10点20分之前到");
        becomes("等二十分钟", "等20分钟");
        // 与版本号、带「幺」的号码在同一句里时各按各的规则。
        becomes("版本二点零点三占二十分之一", "版本2.0.3占二十分之一");
        becomes("拨打幺幺零的占万分之二十五", "拨打110的占万分之二十五");
    }

    #[test]
    fn minutes_said_without_the_mark_are_still_a_time() {
        becomes("十点十五到", "10点15到");
        becomes("下午三点二十开会", "下午3点20开会");
        becomes("周五十二点四十五出发", "周五12点45出发");
        becomes("晚上八点零五到", "晚上8点05到");
        becomes("十二点零五元", "12.05元");
        becomes("上午十点二十个人到", "上午10点20个人到");
        becomes("十点二十分钟后", "10点20分钟后");
        stays("第三点十五");
        stays("三点二十几");
    }

    #[test]
    fn a_point_that_was_made_is_not_an_hour() {
        // 「点」是前面说过的一条，后面的数照旧单独读。
        becomes("这一点二十世纪就有人提出", "这一点20世纪就有人提出");
        becomes("这一点二十年前就有人提出", "这一点20年前就有人提出");
        becomes("这两点二十多年前就定了", "这两点20多年前就定了");
        becomes("那三点二十五人都同意", "那三点25人都同意");
        becomes("以上三点二十五位代表都同意", "以上三点25位代表都同意");
        becomes("有一点二十世纪的味道", "有一点20世纪的味道");
        becomes("这三点三十家公司都做到了", "这三点30家公司都做到了");
        becomes("这一点三十所学校都做到了", "这一点30所学校都做到了");
        stays("这一点三十六计里也有");
        // 真的钟点照改。
        becomes("一点二十开会", "1点20开会");
        becomes("下午一点二十开会", "下午1点20开会");
        becomes("从一点二十开始", "从1点20开始");
        becomes("两点四十五出发", "2点45出发");
        becomes("晚饭后三点二十见", "晚饭后3点20见");
    }

    #[test]
    fn both_ends_of_a_time_range_are_written_alike() {
        becomes("八点到十点", "8点到10点");
        becomes("十点到两点", "10点到2点");
        becomes("九点半到十一点半", "9点半到11点半");
        becomes("从一点至三点", "从1点至3点");
        becomes("八点到八点半", "8点到8点半");
        stays("早一点到");
        becomes("早一点到十点", "早一点到10点");
        stays("三点到家");
    }

    #[test]
    fn a_decimal_without_a_unit_is_not_partly_normalized() {
        stays("得了二十点五");
        stays("十二点零五");
        stays("平均分一百二十点三七");
        becomes("二十点五公里", "20.5公里");
        becomes("十点一个人来", "10点一个人来");
    }

    #[test]
    fn percentages_and_decimals() {
        becomes("涨了百分之十二", "涨了12%");
        becomes("利率百分之三点五", "利率3.5%");
        becomes("零点五公斤", "0.5公斤");
        becomes("售价九点九元", "售价9.9元");
        becomes("营收三点五亿", "营收3.5亿");
        stays("百分之百确定");
        stays("百分之二十几");
        stays("百分之三四十");
    }

    #[test]
    fn approximate_percentages_keep_their_whole_expression() {
        for said in [
            "利率百分之三点几",
            "利率百分之二十点几",
            "涨幅百分之三点多",
            "涨幅百分之三点五多",
            "涨幅百分之二十多",
            "涨幅百分之二十来",
            "涨幅百分之一二三点几",
        ] {
            stays(said);
        }
        becomes(
            "约百分之三点几，精确值百分之三点五",
            "约百分之三点几，精确值3.5%",
        );
    }

    #[test]
    fn a_percentage_requires_a_complete_decimal_fraction() {
        for said in [
            "百分之三点",
            "百分之二十点",
            "百分之零点",
            "百分之三点五十",
            "百分之二十点五百",
        ] {
            stays(said);
        }
    }

    #[test]
    fn an_invalid_percentage_is_not_partly_normalized() {
        for said in ["百分之一二三", "百分之一二三点五"] {
            stays(said);
        }
    }

    #[test]
    fn amounts_and_counts() {
        becomes("一共三百二十块", "一共320块");
        becomes("人口一千四百万", "人口1400万");
        becomes("预算两万五", "预算25000");
        becomes("月薪三千五", "月薪3500");
        becomes("第十二届", "第12届");
        becomes("十个苹果", "10个苹果");
        becomes("第十名", "第10名");
        becomes("十五个人", "15个人");
        becomes("第十一届", "第11届");
        stays("十一放假");
        stays("十一长假去哪");
        becomes("等了二十分钟", "等了20分钟");
        becomes("电话一三八零零", "电话13800");
        becomes("二百五十块", "250块");
        becomes("二百五十万", "250万");
        becomes("一九二八年华北大旱", "1928年华北大旱");
        becomes("七零八号房间", "708号房间");
    }

    #[test]
    fn words_that_are_not_amounts() {
        for word in [
            "一个人",
            "三四个",
            "十分好看",
            "万一下雨",
            "千万别去",
            "几十个",
            "二十几岁",
            "十来个人",
            "一五一十",
            "三三两两",
            "七七八八",
            "一一说明",
            "十全十美",
            "二百五",
            "五十步笑百步",
            "三十而立",
            "成千上万",
            "七零八落",
            "零七八碎",
            "二八年华",
            "一千零一夜",
            "一百单八将",
            "第三点",
            "两人",
        ] {
            stays(word);
        }
    }

    #[test]
    fn both_ends_of_a_count_range_are_written_alike() {
        becomes("五到二十个", "5到20个");
        becomes("每天跑五到十公里", "每天跑5到10公里");
        becomes("第三至十二页", "第3至12页");
        becomes("两到十五公斤", "2到15公斤");
        becomes("五到十点五公斤", "5到10.5公斤");
        becomes("从一到一百", "从1到100");
        becomes("五到三百块", "5到300块");
        becomes("十八到二十五岁", "18到25岁");
        becomes("十到二十分钟", "10到20分钟");
        becomes("十二到十五个", "12到15个");
        becomes("十五到二十万", "15到20万");
        // 省了位的下限不能单独写成个位数。
        stays("三到五百块");
        stays("两到三万人");
        stays("三到五十个");
        stays("一到两百块");
        // 数字字不是下限。
        becomes("周五到二十号", "周五到20号");
        becomes("初三到二十号", "初三到20号");
        becomes("一到三十岁", "一到30岁");
        stays("三到五个");
        stays("五到家");
        stays("十到十五");
        becomes("双十一到二十号", "双十一到20号");
    }

    #[test]
    fn both_sides_of_a_score_are_written_alike() {
        becomes("二十一比十九获胜", "21比19获胜");
        becomes("三比二十", "3比20");
        becomes("一百比五", "100比5");
        becomes("二十五比零", "25比0");
        becomes("一百比九十八", "100比98");
        stays("三比二");
        stays("十一比九");
        becomes("二十比十几", "20比十几");
        becomes("二十比三分之一", "20比三分之一");
        becomes("周五比二十号", "周五比20号");
    }

    #[test]
    fn idioms_ending_in_words_stay_intact_before_another_number() {
        stays("三十而立四十不惑");
        becomes("十万火急十分钟内出发", "十万火急10分钟内出发");
        for idiom in KEEP_AS_WRITTEN {
            if !idiom.chars().last().is_some_and(is_numeral) {
                becomes(&format!("{idiom}二十分钟"), &format!("{idiom}20分钟"));
            }
        }
    }

    #[test]
    fn leaves_other_text_alone() {
        becomes(
            "下午三点十分 meeting，room 3",
            "下午3点10分 meeting，room 3",
        );
        stays("昨天是 Monday，today is 礼拜二。");
        stays("九亿亿");
        stays("零");
        becomes("凌晨零点出发", "凌晨0点出发");
        stays("");
    }

    #[test]
    fn spoken_amounts_with_a_trailing_digit_stay_whole() {
        for said in [
            "体温三十六度五",
            "三十七度二的低烧",
            "二十块零五毛",
            "一百块零五",
            "三十块五",
            "十二元八",
        ] {
            stays(said);
        }
        becomes("一百元一张", "100元一张");
        becomes("三十块两个", "30块两个");
        becomes("二十块一碗", "20块一碗");
        becomes("一百块钱", "100块钱");
        becomes("零下二十度", "零下20度");
        becomes("二十度五个人", "20度五个人");
    }
}
