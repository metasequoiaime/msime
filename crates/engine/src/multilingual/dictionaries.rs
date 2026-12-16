use std::borrow::Cow;
use std::ops::Range;
use std::path::Path;

use super::{decode, Conversion, Language, Lexeme, MAX_INPUT_BYTES, MAX_LEXEMES};
use crate::assets;
use crate::dictionary::english::EnglishDictionary;
use crate::japanese::{JapaneseProvider, JapaneseRomajiScheme};
use crate::pinyin::segment::cut_one_piece_min_segments;
use crate::quanpin::QuanpinEngine;
use crate::shuangpin::query::normalize_input;
use crate::shuangpin::ShuangpinProfile;
use crate::types::QueryRequest;
use crate::RuntimePaths;

/// 每次输入变化最多查询的原始跨度数，每个跨度最多查询三个所选提供者。
const MAX_SPAN_QUERIES: usize = 4096;
/// 单个提供者词面的字节上限；合并后的同语言片段可包含多个词面。
const MAX_SURFACE_BYTES: usize = 256;
/// 判断「英文边是不是最长整词」时往后看多远：英文词最长二十多个字母，
/// 再往后只可能是中文部分的编码，不必每个跨度都扫到整串末尾。
const MAX_ENGLISH_WORD_BYTES: usize = 24;
/// 与现有中文词网格的最长词一致，更长中文片段由多条词条连接。
const MAX_CHINESE_SYLLABLES: usize = 7;

/// 语言切换代价模型：五维标准化线性打分，输出 1/100 logit。
///
/// 训练语料、划分、对照与逐键退化项的说明见
/// `.agents/notes/proposed/feature/2026-12-01-learned-language-switch-cost.md`。
/// 特征只取解码时本地可得的量：区间长度、同范围能否成汉语词、是否含大写、
/// 是否全大写、右侧是否紧跟字母数字。不读整串长度，逐键解码时不会漂移。
mod switch {
    const LEN_MEAN: f32 = 2.4180;
    const LEN_STD: f32 = 1.3607;
    const LEN_W: f32 = 1.7608;
    const ZH_MEAN: f32 = 0.4143;
    const ZH_STD: f32 = 0.4926;
    const ZH_W: f32 = -1.6166;
    const UPPER_MEAN: f32 = 0.1012;
    const UPPER_STD: f32 = 0.3017;
    const UPPER_W: f32 = 0.5228;
    const ALL_UPPER_MEAN: f32 = 0.0287;
    const ALL_UPPER_STD: f32 = 0.1671;
    const ALL_UPPER_W: f32 = 0.5158;
    const NEXT_MEAN: f32 = 0.9544;
    const NEXT_STD: f32 = 0.2086;
    const NEXT_W: f32 = -0.1354;
    const BIAS: f32 = -3.5553;

    /// 单条边的 logit 截断范围，防止一个词条决定整条路径。
    const MIN_LOGIT: f32 = -12.0;
    const MAX_LOGIT: f32 = 3.0;
    /// 代价单位是 1/1000 个自然 logit，与词频项的尺度一致：路径累加时保留精度，
    /// 取整也不会抹平差异。
    const SCALE: f32 = 1_000.0;

    /// 该边作为路径代价的取值：模型给出的是「这一段像英文」的 logit，越大越像，
    /// 而路径按代价累加、越小越优先，所以取负后返回。负数表示这一段更该判成英文。
    pub(super) fn cost(
        len: usize,
        zh_word: bool,
        has_upper: bool,
        all_upper: bool,
        next_letter: bool,
    ) -> i32 {
        let bit = |value: bool| f32::from(u8::from(value));
        let logit = BIAS
            + LEN_W * (len as f32 - LEN_MEAN) / LEN_STD
            + ZH_W * (bit(zh_word) - ZH_MEAN) / ZH_STD
            + UPPER_W * (bit(has_upper) - UPPER_MEAN) / UPPER_STD
            + ALL_UPPER_W * (bit(all_upper) - ALL_UPPER_MEAN) / ALL_UPPER_STD
            + NEXT_W * (bit(next_letter) - NEXT_MEAN) / NEXT_STD;
        let logit = logit.clamp(MIN_LOGIT, MAX_LOGIT);
        (-logit * SCALE).round() as i32
    }
}

/// 词频项：把两个提供者的权重换算到同一个代价尺度。
///
/// 中文词库的 `weight` 越大越常见（`裸着` 10319、`喇叭` 37002），英文词库存的是
/// Google 计数（`love` 两亿）。两者都不是概率，取自然对数后量级却接近，可以同尺度相加。
/// 每段再补一个固定偏移：它既是「这个词出现在这里」的先验成本，也让把一句话切得更碎
/// 自然更贵——没有它，逐跨度的中文边会因为代价恒为零而永远赢过整段英文。
mod frequency {
    /// 每段的固定偏移，相当于把 e^18 权重上下的词都当成常见词。
    const OFFSET: f64 = 18_000.0;
    const SCALE: f64 = 1_000.0;
    /// 权重 0（自定义词表里的品牌写法，如 `VSCode`、`GitHub`）按中等常见词算，
    /// 不要因为「没有统计」就按 1 把它打成比生僻字还贵——那会让品牌词永远输给中文。
    const BRAND_WEIGHT: i64 = 500_000;
    const MIN_COST: f64 = -4_000.0;
    const MAX_COST: f64 = 30_000.0;

    pub(super) fn cost(weight: i64) -> i32 {
        let weight = if weight <= 0 {
            BRAND_WEIGHT
        } else {
            weight
        } as f64;
        (OFFSET - weight.ln() * SCALE).clamp(MIN_COST, MAX_COST).round() as i32
    }
}

/// 英文词面：词库写法与用户按键的大写位点取并集。
///
/// 词库只收小写（`windows`、`slack`）时跟随用户按下的 `Windows`、`Slack`；
/// 词库自带写法（`iPhone`、`VSCode`、`GitHub`）即使全小写输入也保留品牌形态；
/// 两边都标了大写的位点一律保留，`Javascript` 配 `JavaScript` 得到 `JavaScript`。
/// 长度不一致的词面（词典里的异形）原样返回，不逐字符改写。
fn english_surface(canon: &str, typed: &str) -> String {
    if canon.is_empty() || canon.len() != typed.len() {
        return canon.to_owned();
    }
    let mut surface = String::with_capacity(canon.len());
    for (dictionary, letter) in canon.chars().zip(typed.chars()) {
        surface.push(if dictionary.is_ascii_uppercase() || letter.is_ascii_uppercase() {
            dictionary.to_ascii_uppercase()
        } else {
            dictionary
        });
    }
    surface
}

/// 使用所选语言的现有词库提供者组成完整混合路径。构造应在会话准备阶段完成，
/// 不要在每次按键时重建。它持有独立查询状态，中文 n 元表和日文模型仍由现有缓存共享。
/// 语言集合或模型路径改变时重建；词典修订到达时调用 [`Self::clear`]。
pub struct DictionaryComposer {
    languages: Vec<Language>,
    chinese: Option<QuanpinEngine>,
    english: Option<EnglishDictionary>,
    japanese: Option<JapaneseProvider>,
    japanese_ready: bool,
    japanese_scheme: JapaneseRomajiScheme,
    japanese_request: QueryRequest,
    /// 上次转换使用的小写输入，用于跨按键复用已确认的跨度。
    input: String,
    /// 上次转换保留大小写的输入；只有一字不差的同一输入才复用答案。
    cases: String,
    /// 上次转换的双拼方案；`None` 表示中文段按全拼解析。换方案会让已确认跨度失效。
    shuangpin: Option<&'static ShuangpinProfile>,
    /// 当前输入的音节边界（按键字节位置，含 0 与末尾）。空表示整串切不出音节，
    /// 英文边退回任意跨度，否则英文边必须落在边界上，避免 `aim` 吃掉 `mo` 的 `m`。
    boundaries: Vec<bool>,
    /// 整串还切不出音节时放行的英文边起点。整串变回可切分后这些边不再合法，
    /// 从最早的起点重查，缓存里半截的词面（`aim`）才会让位给 `AI`。
    fallback_english: Vec<usize>,
    lexemes: Vec<Lexeme>,
    answer: Option<Conversion>,
}

impl DictionaryComposer {
    /// 只打开显式选择的语言，缺失资源按原有提供者语义返回没有词条，不下载或补写资源。
    pub fn new(paths: &RuntimePaths, languages: &[Language]) -> Self {
        Self::with_japanese_model(paths, languages, &paths.resource(assets::JAPANESE_MODEL))
    }

    /// 使用宿主已解析的日文资源包路径，其它词库仍取同一份运行时目录。
    pub fn with_japanese_model(paths: &RuntimePaths, languages: &[Language], model: &Path) -> Self {
        let languages: Vec<_> = [Language::Chinese, Language::English, Language::Japanese]
            .into_iter()
            .filter(|language| languages.contains(language))
            .collect();
        let active = languages.len() >= 2;
        Self {
            chinese: (active && languages.contains(&Language::Chinese))
                .then(|| QuanpinEngine::new(paths)),
            english: (active && languages.contains(&Language::English)).then(|| {
                EnglishDictionary::open(&paths.dictionary(assets::ENGLISH_DICTIONARY), None, None)
            }),
            japanese: (active && languages.contains(&Language::Japanese))
                .then(|| JapaneseProvider::new(model)),
            languages,
            japanese_ready: false,
            japanese_scheme: JapaneseRomajiScheme::new(),
            japanese_request: QueryRequest::default(),
            input: String::new(),
            cases: String::new(),
            shuangpin: None,
            boundaries: Vec::new(),
            fallback_english: Vec::new(),
            lexemes: Vec::new(),
            answer: None,
        }
    }

    /// 会话准备时沿现有提供者预热；未选日文时不读模型，不等待后台完成。
    pub fn warm_up_in_background(&self) {
        if let Some(japanese) = &self.japanese {
            japanese.warm_up_in_background();
        }
    }

    /// 只返回全串覆盖的混合备选，完整中文的存在性由 `chinese_complete` 保留。
    /// 按全拼解析中文段；需要双拼或大小写特征时用 [`Self::convert_with_cases`]。
    pub fn convert(&mut self, input: &str) -> Option<Conversion> {
        self.convert_with_cases(input, input, None)
    }

    /// 与 [`Self::convert`] 相同，额外接受保留大小写的原始输入与当前双拼方案。
    ///
    /// `input_with_cases` 必须与 `input` 逐字节对应，只用于判断英文词面的大小写；
    /// `shuangpin` 为 `Some` 时中文段按该方案的双拼码解析，否则按全拼。
    /// 当前只接受 ASCII 字母：数字与符号不进组字串。非法输入或预算不足时不返回部分路径。
    pub fn convert_with_cases(
        &mut self,
        input: &str,
        input_with_cases: &str,
        shuangpin: Option<&'static ShuangpinProfile>,
    ) -> Option<Conversion> {
        let japanese_ready = self
            .japanese
            .as_mut()
            .is_some_and(JapaneseProvider::prepare_if_cached);
        if japanese_ready != self.japanese_ready {
            self.forget_input();
            self.japanese_ready = japanese_ready;
        }
        if self.shuangpin.map(|profile| profile.kind) != shuangpin.map(|profile| profile.kind) {
            self.forget_input();
            self.shuangpin = shuangpin;
        }
        // 大小写不改变字节数，切分与查询一律用小写串。
        let input = if input.bytes().any(|byte| byte.is_ascii_uppercase()) {
            Cow::Owned(input.to_ascii_lowercase())
        } else {
            Cow::Borrowed(input)
        };
        let input = input.as_ref();
        // 大小写串必须与去大小写串逐字节对应，否则只按小写判定特征。
        let cases = if input_with_cases.len() == input.len() {
            input_with_cases
        } else {
            input
        };
        if input == self.input && cases == self.cases {
            return self.answer.clone();
        }
        if self.languages.len() < 2
            || input.is_empty()
            || input.len() > MAX_INPUT_BYTES
            || !input.bytes().all(|byte| byte.is_ascii_alphabetic())
        {
            self.forget_input();
            return None;
        }
        self.boundaries = Self::syllable_boundaries(self.shuangpin, input);
        let mut common = self
            .input
            .bytes()
            .zip(input.bytes())
            .take_while(|(left, right)| left == right)
            .count();
        // 整串从「切不出音节」变成「切得出」时，之前按任意跨度放行的英文边全部作废，
        // 从最早的那条起重查；只作废这几条跨度，不整串重算。
        if !self.boundaries.is_empty() && !self.fallback_english.is_empty() {
            if let Some(earliest) = self.fallback_english.drain(..).min() {
                common = common.min(earliest);
            }
        }
        self.lexemes.retain(|lexeme| lexeme.input.end <= common);
        let mut queried = 0;
        for end in common + 1..=input.len() {
            for start in 0..end {
                queried += 1;
                if queried > MAX_SPAN_QUERIES {
                    self.forget_input();
                    return None;
                }
                if self.query_span(input, cases, start..end).is_none()
                    || self.lexemes.len() > MAX_LEXEMES
                {
                    self.forget_input();
                    return None;
                }
            }
        }
        let mut answer = decode(input, &self.lexemes, &self.languages);
        if let Some(conversion) = &mut answer {
            self.rerank_chinese(input, conversion);
        }
        self.input.clear();
        self.input.push_str(input);
        self.cases.clear();
        self.cases.push_str(cases);
        self.answer = answer;
        self.answer.clone()
    }

    /// 词典修订后丢弃已确认及未命中的跨度。不可变模型更换需重建本适配器。
    pub fn clear(&mut self) {
        self.forget_input();
        if let Some(chinese) = &mut self.chinese {
            chinese.reset_cache();
        }
        if let Some(japanese) = &mut self.japanese {
            japanese.reset_cache();
        }
    }

    /// 让混输里的中文段与 26 键全拼整句共用键盘句子模型：打开神经重排并给出上文语境。
    /// 会话把 `SentenceAssociationOptions` 与 `rescoring_context` 同步进来，中文段重排时
    /// 用同一套模型挑整句。
    pub fn set_chinese_rerank(
        &mut self,
        association: &crate::types::SentenceAssociationOptions,
        scorer: &crate::ordering::SentenceScorerHandle,
        context: &str,
    ) {
        if let Some(chinese) = &mut self.chinese {
            chinese.set_sentence_association_ref(association);
            chinese.set_sentence_scorer(scorer);
            // 没有重排模型时上文语境不会被读到，不必为它复制一份字符串：混输每次候选
            // 查询都会同步一次，这条路径按分配次数计预算（`session::tests` 的 preedit 用例）。
            if association.neural_keyboard || scorer.0.is_some() {
                chinese.set_rescoring_context(context);
            }
        }
    }

    fn forget_input(&mut self) {
        self.input.clear();
        self.cases.clear();
        self.boundaries.clear();
        self.fallback_english.clear();
        self.lexemes.clear();
        self.answer = None;
    }

    fn push(
        &mut self,
        input: Range<usize>,
        language: Language,
        text: String,
        switch_cost: i32,
    ) -> Option<()> {
        if text.len() > MAX_SURFACE_BYTES {
            return None;
        }
        if !text.is_empty() {
            self.lexemes.push(Lexeme {
                input,
                language,
                text,
                // 同范围、同语言的次选没有其它后续状态，首选以外的边不会胜出。
                rank: 0,
                switch_cost,
            });
        }
        Some(())
    }

    /// 把一个跨度的原始编码切成中文音节。双拼按当前方案先换成全拼再切，
    /// 逐跨度独立解析，避免夹在中间的英文词面把后续边界带偏。
    fn syllables(shuangpin: Option<&'static ShuangpinProfile>, raw: &str) -> Vec<String> {
        match shuangpin {
            None => cut_one_piece_min_segments(raw, true),
            Some(profile) => {
                let quanpin = normalize_input(raw, profile);
                cut_one_piece_min_segments(&quanpin, true)
            }
        }
    }

    /// 整串能切成音节时返回边界表（含 0 与末尾），否则返回空表。
    ///
    /// 全拼按最小切分累加音节长度；双拼按原始按键分组，并要求分组数与音节数一致。
    /// 两种方案都要求整串切完：含英文词的输入通常切不出，英文边因此退回任意跨度。
    fn syllable_boundaries(shuangpin: Option<&'static ShuangpinProfile>, input: &str) -> Vec<bool> {
        let syllables = Self::syllables(shuangpin, input);
        if syllables.is_empty() {
            return Vec::new();
        }
        let marks = match shuangpin {
            None => {
                let mut marks = Vec::with_capacity(syllables.len() + 1);
                let mut cursor = 0;
                marks.push(0);
                for syllable in &syllables {
                    cursor += syllable.len();
                    marks.push(cursor);
                }
                marks
            }
            Some(profile) => crate::shuangpin::query::segment_raw_boundaries(input, profile),
        };
        if marks.len() != syllables.len() + 1 || marks.last().copied() != Some(input.len()) {
            return Vec::new();
        }
        let mut aligned = vec![false; input.len() + 1];
        for mark in marks {
            let Some(slot) = aligned.get_mut(mark) else {
                return Vec::new();
            };
            *slot = true;
        }
        aligned
    }

    /// 英文边能不能用。整串切不出音节时不做限制；起止都在音节边界上照旧放行；
    /// 其余位置只在「这一段正好是英文词典从它开头起能匹配到的最长词」时放行。
    ///
    /// 旧规则要求两端都在音节边界上（注释原话「`aim` 不许吃掉 `mo` 的 `m`，`dock` 不许吃掉 `er`」），
    /// 代价是 `docker容器` 里的英文边只到 `dock`：`er` 是合法拼音，英文在 `er` 前就被截断，
    /// 整词 `docker` 一次也出不来。放开成上面的条件后，`docker` 这条边保留，`do`、`doc` 这类半截前缀
    /// 仍然出不来——它们后面还有更长的命中，不是最长的那一个。
    fn english_edge_accepted(&self, input: &str, range: &Range<usize>) -> bool {
        if self.boundaries.is_empty() {
            return true;
        }
        let start_aligned = self.boundaries.get(range.start).copied().unwrap_or(false);
        if start_aligned && self.boundaries.get(range.end).copied().unwrap_or(false) {
            return true;
        }
        start_aligned && self.is_longest_english_prefix(input, range)
    }

    /// 这条跨度是不是英文词典从它开头起的最长命中。调用方已经确认这一段本身命中，
    /// 所以只要往后看比它更长的前缀还有没有命中的。
    fn is_longest_english_prefix(&self, input: &str, range: &Range<usize>) -> bool {
        let Some(english) = self.english.as_ref() else {
            return false;
        };
        let Some(tail) = input.get(range.start..) else {
            return false;
        };
        let length = range.end - range.start;
        let limit = tail.len().min(length + MAX_ENGLISH_WORD_BYTES);
        !(length + 1..=limit)
            .rev()
            .any(|end| tail.is_char_boundary(end) && english.query_exact(&tail[..end]).is_some())
    }

    /// 再长的跨度不可能切出允许的音节数，先按编码宽度排除，省掉逐跨度的转换与查询。
    fn may_be_chinese(shuangpin: Option<&'static ShuangpinProfile>, len: usize) -> bool {
        match shuangpin {
            // 全拼最长音节 `zhuang` 六字节。
            None => len <= MAX_CHINESE_SYLLABLES * 6,
            // 双拼一个音节固定两键，零声母一字节。
            Some(_) => len <= MAX_CHINESE_SYLLABLES * 2 + 1,
        }
    }

    fn query_span(
        &mut self,
        input: &str,
        cases: &str,
        range: Range<usize>,
    ) -> Option<()> {
        let raw = &input[range.clone()];
        let typed = &cases[range.clone()];
        let has_upper = typed.bytes().any(|byte| byte.is_ascii_uppercase());
        let mut chinese_hit = false;
        if self.chinese.is_some() && Self::may_be_chinese(self.shuangpin, range.len()) {
            let syllables = Self::syllables(self.shuangpin, raw);
            if !syllables.is_empty() && syllables.len() <= MAX_CHINESE_SYLLABLES {
                let row = self
                    .chinese
                    .as_mut()
                    .and_then(|chinese| chinese.conversion_rows(&syllables, 1).into_iter().next());
                if let Some(row) = row {
                    chinese_hit = true;
                    self.push(
                        range.clone(),
                        Language::Chinese,
                        row.value,
                        frequency::cost(row.weight),
                    )?;
                }
            }
        }
        // 单字母英文边只收大写的 `I`：`a`、`o` 在中文句子里几乎总是韵母。
        // 整串能切成音节时英文边要落在音节边界上，或者正好是英文词典里的一个整词（`english_edge_accepted`）：
        // `aim` 不许吃掉 `mo` 的 `m`，但 `docker` 可以吃掉 `er`——`er` 是合法拼音，旧规则会把它截成 `dock`。
        if (has_upper || range.len() > 1)
            && self.english_edge_accepted(input, &range)
        {
            if let Some(row) = self
                .english
                .as_ref()
                .and_then(|english| english.query_exact(raw))
            {
                let all_upper = has_upper && !typed.bytes().any(|byte| byte.is_ascii_lowercase());
                let next_letter = input
                    .as_bytes()
                    .get(range.end)
                    .is_some_and(u8::is_ascii_alphanumeric);
                // `zh_word` 表达「这段被当作中文解释」；含大写字母的片段不可能是拼音，
                // 即使它碰巧也能拼成一个中文词（`AI`→爱、`Zoom`→作么），也不该因此罚英文边。
                let switch_cost = switch::cost(
                    range.len(),
                    chinese_hit && !has_upper,
                    has_upper,
                    all_upper,
                    next_letter,
                );
                let cost = frequency::cost(row.weight) + switch_cost;
                if self.boundaries.is_empty() {
                    self.fallback_english.push(range.start);
                }
                self.push(
                    range.clone(),
                    Language::English,
                    english_surface(&row.word, typed),
                    cost,
                )?;
            }
        }
        if let Some(japanese) = self.japanese.as_mut().filter(|_| self.japanese_ready) {
            self.japanese_scheme.set_raw_input(raw, "");
            self.japanese_scheme
                .build_request_into(&mut self.japanese_request);
            let exact = japanese
                .whole_reading_lemma(&self.japanese_request)
                .is_some_and(|lemma| lemma.exact && lemma.morae >= 3);
            if exact {
                if let Some(path) = japanese
                    .whole_reading_best_path(&self.japanese_request)
                    .filter(|path| path.unknown_kana == 0)
                {
                    self.push(range, Language::Japanese, path.text, 0)?;
                }
            }
        }
        Some(())
    }

    fn rerank_chinese(&mut self, input: &str, conversion: &mut Conversion) {
        if self.chinese.is_none() {
            return;
        }
        let shuangpin = self.shuangpin;
        for segment in &mut conversion.segments {
            if segment.language != Language::Chinese {
                continue;
            }
            let syllables = Self::syllables(shuangpin, &input[segment.input.clone()]);
            let Some(chinese) = self.chinese.as_mut() else {
                return;
            };
            let spans = chinese.convert_pinned_reranked(&syllables, &[]);
            if spans.first().is_some_and(|span| span.start == 0)
                && spans.last().is_some_and(|span| span.end == syllables.len())
                && spans.windows(2).all(|pair| pair[0].end == pair[1].start)
            {
                segment.text = spans.into_iter().map(|span| span.word).collect();
            }
        }
    }
}

#[cfg(test)]
#[path = "dictionary_tests.rs"]
mod tests;

#[cfg(test)]
mod switch_tests {
    use super::switch;

    #[test]
    fn a_long_typed_word_is_cheaper_than_a_short_syllable_span() {
        let word = switch::cost(6, false, true, false, false);
        let syllable = switch::cost(2, true, false, false, true);
        assert!(word < 0, "带大写的 6 字母词应是负代价：{word}");
        assert!(syllable > 0, "能成汉语词的 2 字母片段应是正代价：{syllable}");
        assert!(word < syllable);
    }

    #[test]
    fn cost_stays_inside_the_clamped_range() {
        // logit 截断在 [-12, 3]，取负后代价落在 [-3000, 12000]。
        assert!(switch::cost(96, false, true, true, false) >= -3_000);
        assert!(switch::cost(1, true, false, false, true) <= 12_000);
    }

    #[test]
    fn a_span_that_is_also_a_chinese_word_costs_more() {
        let plain = switch::cost(4, false, true, false, false);
        let ambiguous = switch::cost(4, true, true, false, false);
        assert!(plain < ambiguous, "同长度下能成汉语词应当更贵");
    }
}

#[cfg(test)]
mod frequency_tests {
    use super::frequency;

    #[test]
    fn a_common_word_costs_less_than_a_rare_one() {
        let common = frequency::cost(53_237_347);
        let rare = frequency::cost(2);
        assert!(common < rare, "常见词应比罕见词便宜：{common} vs {rare}");
    }

    #[test]
    fn a_frequent_english_word_can_beat_a_rare_chinese_word() {
        // `love` 的 Google 计数与中文词库里「裸着」的权重。
        assert!(frequency::cost(201_063_526) < frequency::cost(10_319));
    }

    #[test]
    fn a_brand_word_without_statistics_is_priced_as_common_not_rare() {
        // `VSCode`/`GitHub` 这类权重为 0 的品牌写法按中等常见词算，不能比生僻字还贵。
        assert!(frequency::cost(0) < frequency::cost(2));
        assert!(frequency::cost(0) > frequency::cost(1_000_000));
    }
}

#[cfg(test)]
mod surface_tests {
    use super::english_surface;

    #[test]
    fn a_lowercase_dictionary_entry_follows_the_shifted_keys() {
        assert_eq!(english_surface("windows", "Windows"), "Windows");
        assert_eq!(english_surface("slack", "Slack"), "Slack");
    }

    #[test]
    fn a_dictionary_brand_keeps_its_case_for_lowercase_typing() {
        assert_eq!(english_surface("iPhone", "iphone"), "iPhone");
        assert_eq!(english_surface("VSCode", "vscode"), "VSCode");
    }

    #[test]
    fn upper_marks_from_both_sides_are_kept() {
        assert_eq!(english_surface("Javascript", "JavaScript"), "JavaScript");
        assert_eq!(english_surface("GitHub", "github"), "GitHub");
        assert_eq!(english_surface("windows", "WINDOWS"), "WINDOWS");
    }

    #[test]
    fn a_different_length_is_left_alone() {
        assert_eq!(english_surface("e-mail", "email"), "e-mail");
    }
}
