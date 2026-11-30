//! 双拼与句中声母混输的合成词库回归。

use super::*;

const MIXED_FIXTURE: &str = "CREATE TABLE tbl_2_n(key TEXT,jp TEXT,value TEXT,weight INTEGER);\
     INSERT INTO tbl_2_n VALUES('ni''hao','nh','你好',1000);\
     CREATE TABLE tbl_2_c(key TEXT,jp TEXT,value TEXT,weight INTEGER);\
     INSERT INTO tbl_2_c VALUES('ce''ke','ck','测科',900),\
     ('che''ke','ck','车科',90000),('ce''ken','ck','测肯',80000);\
     CREATE TABLE tbl_2_g(key TEXT,jp TEXT,value TEXT,weight INTEGER);\
     INSERT INTO tbl_2_g VALUES('gong''ju','gj','工具',800);";

#[test]
fn middle_initial_and_incomplete_tail_compose_the_whole_sentence() {
    let fixture = Fixture::new(MIXED_FIXTURE);
    let mut engine = fixture.engine(ShuangpinProfileKind::Xiaohe);
    for _ in 0..2 {
        for typed in ["nihcckegsju", "nihcckegsj", "ni'hc'c'ke'gs'j"] {
            let rows = engine.query(&request(typed, false), None);
            assert_eq!(words(&rows)[0], "你好测科工具", "{typed}");
            assert_eq!(rows[0].canonical_pinyin, "ni'hao'ce'ke'gong'ju");
            assert_eq!(rows[0].pinyin, typed.replace('\'', ""));
            assert!(rows[0].corrected_from.is_empty());
            assert!(rows[0].sentence_association);
            assert_eq!(rows[0].word.chars().count(), 6);
            assert!(words(&rows).contains(&"你好"));
        }
    }
}

#[test]
fn mixed_initials_follow_every_builtin_profile_with_manual_boundaries() {
    let fixture = Fixture::new(MIXED_FIXTURE);
    for kind in [
        ShuangpinProfileKind::Xiaohe,
        ShuangpinProfileKind::Ziranma,
        ShuangpinProfileKind::Shoudao,
        ShuangpinProfileKind::Microsoft,
        ShuangpinProfileKind::SmartAbc,
    ] {
        let profile = profile(kind).unwrap();
        let full = super::super::utils::encode_pinyin("ni'hao'ce'ke'gong'ju", profile).unwrap();
        let mut parts: Vec<_> = full.split('\'').map(str::to_owned).collect();
        parts[2].truncate(1);
        parts[5].truncate(1);
        let typed = parts.join("'");
        let mut engine = fixture.engine(kind);
        let rows = engine.query(&request(&typed, false), None);
        assert_eq!(words(&rows)[0], "你好测科工具", "{kind:?}: {typed}");
        assert_eq!(rows[0].canonical_pinyin, "ni'hao'ce'ke'gong'ju");
    }
}

#[test]
fn mixed_initial_sentences_obey_the_lattice_switch() {
    let fixture = Fixture::new(MIXED_FIXTURE);
    let mut engine = fixture.engine(ShuangpinProfileKind::Xiaohe);
    let mut typed = request("nihcckegsj", false);
    typed.sentence_association.word_lattice = false;
    assert!(!engine
        .query(&typed, None)
        .iter()
        .any(|row| row.sentence_association));
    typed.sentence_association.word_lattice = true;
    assert_eq!(words(&engine.query(&typed, None))[0], "你好测科工具");
    typed.sentence_association.word_lattice = false;
    assert!(!engine
        .query(&typed, None)
        .iter()
        .any(|row| row.sentence_association));
}

#[test]
fn mixed_sentence_prefix_keeps_its_consumed_range_before_an_unmatched_tail() {
    let fixture = Fixture::new(MIXED_FIXTURE);
    let mut engine = fixture.engine(ShuangpinProfileKind::Xiaohe);
    let rows = engine.query(&request("nihcckegsjux", false), None);
    assert_eq!(words(&rows)[0], "你好测科工具");
    assert_eq!(rows[0].pinyin, "nihcckegsju");
}

#[test]
fn mixed_initial_sentence_filters_helpcodes_before_decoding() {
    let fixture = Fixture::new(MIXED_FIXTURE);
    Connection::open(fixture.paths.dictionary(assets::MAIN_DICTIONARY))
        .unwrap()
        .execute_batch("INSERT INTO tbl_2_c VALUES('ce''ke','ck','策科',1);")
        .unwrap();
    let codes = keymap(&[("测", "ab"), ("策", "cd")]);
    let mut typed = request("nihcckegsj", false);
    typed.shuangpin_helpcode_modes.mid_sentence = true;
    typed.syllable_helpcodes = vec![crate::types::SyllableHelpcode {
        syllable: 2,
        first: b'c',
        second: 0,
    }];
    let mut engine = fixture.engine(ShuangpinProfileKind::Xiaohe);
    let rows = engine.query(&typed, Some(&codes));
    assert_eq!(words(&rows)[0], "你好策科工具");
    assert!(!words(&rows).contains(&"你好测科工具"));
    typed.syllable_helpcodes.clear();
    let rows = engine.query(&typed, Some(&codes));
    assert_eq!(words(&rows)[0], "你好测科工具");
}

// #11766 的复现：7 个声母、没有任何完整音节。旧版有 Google 整句，Rust 侧只把带完整音节的
// 混输交给词网格，纯声母串一条整句边都没有，首选退回 `mtt` 前缀组的三字词。
const PURE_INITIAL_FIXTURE: &str =
    "CREATE TABLE tbl_2_m(key TEXT,jp TEXT,value TEXT,weight INTEGER);\
     INSERT INTO tbl_2_m VALUES('ming''tian','mt','明天',9000);\
     CREATE TABLE tbl_2_t(key TEXT,jp TEXT,value TEXT,weight INTEGER);\
     INSERT INTO tbl_2_t VALUES('tian''qi','tq','天气',9000);\
     CREATE TABLE tbl_3_z(key TEXT,jp TEXT,value TEXT,weight INTEGER);\
     INSERT INTO tbl_3_z VALUES('zen''me''yang','zmy','怎么样',9000);";

#[test]
fn pure_initial_string_decodes_the_whole_sentence() {
    let fixture = Fixture::new(PURE_INITIAL_FIXTURE);
    let mut engine = fixture.engine(ShuangpinProfileKind::Xiaohe);
    let candidate_pinyin = "ming'tian'tian'qi'zen'me'yang";
    for typed in ["mttqzmy", "m't't'q'z'm'y", "mttqizmy"] {
        let rows = engine.query(&request(typed, false), None);
        assert_eq!(words(&rows)[0], "明天天气怎么样", "{typed}");
        assert_eq!(rows[0].canonical_pinyin, candidate_pinyin, "{typed}");
        assert!(rows[0].sentence_association, "{typed}");
        assert_eq!(rows[0].word.chars().count(), 7, "{typed}");
    }
}

#[test]
fn pure_initial_strings_obey_the_lattice_switch() {
    let fixture = Fixture::new(PURE_INITIAL_FIXTURE);
    let mut engine = fixture.engine(ShuangpinProfileKind::Xiaohe);
    let mut typed = request("mttqzmy", false);
    typed.sentence_association.word_lattice = false;
    assert!(!engine
        .query(&typed, None)
        .iter()
        .any(|row| row.sentence_association));
    typed.sentence_association.word_lattice = true;
    assert_eq!(words(&engine.query(&typed, None))[0], "明天天气怎么样");
}

// #12008 的复现：单声母与完整双拼混输时，前两键恰好也是合法音节（小鹤 `nr` = nuan、`gj` = gan），前向贪心切分把它们吃成一个音节，`n'rs` 的内容、`q'g'j'xt` 的勤工俭学永远查不到。
const SPLIT_FIXTURE: &str = "CREATE TABLE tbl_2_n(key TEXT,jp TEXT,value TEXT,weight INTEGER);\
     INSERT INTO tbl_2_n VALUES('nei''rong','nr','内容',503105),('nuan''se','ns','暖色',15550),\
     ('nuan''shen','ns','暖身',5075),('ni''hao','nh','你好',9000);\
     CREATE TABLE tbl_4_q(key TEXT,jp TEXT,value TEXT,weight INTEGER);\
     INSERT INTO tbl_4_q VALUES('qin''gong''jian''xue','qgjx','勤工俭学',27760);\
     CREATE TABLE tbl_2_d(key TEXT,jp TEXT,value TEXT,weight INTEGER);\
     INSERT INTO tbl_2_d VALUES('da''liang','dl','大量',500930),('da''liang','dl','打量',51560);\
     CREATE TABLE tbl_3_d(key TEXT,jp TEXT,value TEXT,weight INTEGER);\
     INSERT INTO tbl_3_d VALUES('dai''lai''le','dll','带来了',382700);\
     CREATE TABLE tbl_2_c(key TEXT,jp TEXT,value TEXT,weight INTEGER);\
     INSERT INTO tbl_2_c VALUES('cang''ku','ck','仓库',90000);";

fn position(rows: &[WordItem], word: &str) -> Option<usize> {
    rows.iter().position(|row| row.word == word)
}

#[test]
fn lone_initial_before_a_greedy_pair_still_reaches_the_word() {
    let fixture = Fixture::new(SPLIT_FIXTURE);
    let mut engine = fixture.engine(ShuangpinProfileKind::Xiaohe);
    for _ in 0..2 {
        let rows = engine.query(&request("nrs", false), None);
        let target = position(&rows, "内容").expect("内容 listed for nrs");
        assert_eq!(rows[target].canonical_pinyin, "nei'rong");
        assert_eq!(rows[target].pinyin, "nrs");
        // 按权重并进整段行：常用的内容排在贪心读法的暖色之前，暖色、暖身之间的顺序不变。
        let warm = position(&rows, "暖色").expect("greedy reading kept");
        assert!(target < warm, "{:?}", words(&rows));
        assert!(warm < position(&rows, "暖身").unwrap());

        let rows = engine.query(&request("qgjxt", false), None);
        let target = position(&rows, "勤工俭学").expect("勤工俭学 listed for qgjxt");
        assert_eq!(rows[target].canonical_pinyin, "qin'gong'jian'xue");
        assert_eq!(rows[target].pinyin, "qgjxt");
    }
}

#[test]
fn split_alternatives_leave_working_inputs_alone() {
    let fixture = Fixture::new(SPLIT_FIXTURE);
    let mut engine = fixture.engine(ShuangpinProfileKind::Xiaohe);
    // 完整双拼不枚举其他切分。
    assert_eq!(
        words(&engine.query(&request("nihc", false), None))[0],
        "你好"
    );
    // 其他切分只剩纯声母（d'l'l、c'k'u）的输入，答案与之前一致。
    let rows = engine.query(&request("dll", false), None);
    assert_eq!(&words(&rows)[..2], ["大量", "打量"]);
    assert!(!words(&rows).contains(&"带来了"));
    assert_eq!(
        words(&engine.query(&request("cku", false), None))[0],
        "仓库"
    );
    // 手动分隔的输入按用户的边界查询，不再补查。
    let rows = engine.query(&request("nr's", false), None);
    assert!(!words(&rows).contains(&"内容"));
    assert_eq!(
        words(&engine.query(&request("n'rs", false), None))[0],
        "内容"
    );
}
