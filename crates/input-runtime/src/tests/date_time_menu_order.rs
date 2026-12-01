use super::*;

/// 挂到完整输入会话的逐键打分器：池大小覆盖增强模式，分数不改变词典首选。
struct DateMenuScorer(usize);

impl CandidateScorer for DateMenuScorer {
    fn context_length(&self) -> usize {
        64
    }

    fn log_probabilities(&mut self, _context: &str, candidates: &[&str]) -> Vec<f32> {
        assert!(!candidates.contains(&"📅日期"), "入口不能参与句子比较");
        vec![-5.0; candidates.len()]
    }

    fn sentence_pool(&self) -> usize {
        self.0
    }
}

/// 本地墙钟定在这些日子（年、月、日、星期，0 是星期日），测试不随运行的日子变。年月日行与 ISO 行字数相同的日子（2026年12月1日、2026年8月10日与 2026-12-01、2026-08-10 都是十个字）曾让整句读法降位把 ISO 行当成第二条读法提到入口前面；2026年11月30日、2026年12月10日是十一个字，整句池下 ISO 行曾被当成另一种切分挪到「日企」后面。
const DATES: [(i32, u32, u32, u32); 4] = [
    (2026, 11, 30, 1),
    (2026, 12, 1, 2),
    (2026, 8, 10, 1),
    (2026, 12, 10, 4),
];

fn date_runtime(
    pool: usize,
    (year, month, day, weekday): (i32, u32, u32, u32),
) -> (tempfile::TempDir, Runtime) {
    let directory = tempfile::tempdir().unwrap();
    let mut options = real_engine_options(directory.path());
    options.mixed_english = false;
    rusqlite::Connection::open(
        std::path::Path::new(&options.dictionaries).join(msime_engine::assets::MAIN_DICTIONARY),
    )
    .unwrap()
    .execute_batch(
        "CREATE TABLE tbl_1_r(key TEXT,jp TEXT,value TEXT,weight INTEGER);
         INSERT INTO tbl_1_r VALUES('ri','r','日',100000);
         CREATE TABLE tbl_1_q(key TEXT,jp TEXT,value TEXT,weight INTEGER);
         INSERT INTO tbl_1_q VALUES('qi','q','期',100000);
         INSERT INTO tbl_1_q VALUES('qi','q','企',80000);
         CREATE TABLE tbl_2_r(key TEXT,jp TEXT,value TEXT,weight INTEGER);
         INSERT INTO tbl_2_r VALUES('ri''qi','rq','日期',200000);
         INSERT INTO tbl_2_r VALUES('ri''qi','rq','日企',50000);",
    )
    .unwrap();
    let mut engine = msime_engine::host::Session::new(&options).unwrap();
    engine.set_clock(msime_engine::Clock {
        steady: Box::new(std::time::Instant::now),
        local: std::sync::Arc::new(move || msime_engine::LocalDateTime {
            year,
            month,
            day,
            weekday,
            hour: 9,
            minute: 5,
            second: 0,
        }),
    });
    let mut runtime = Runtime::new(engine, 6).unwrap();
    runtime.focus(true).unwrap();
    if pool != 0 {
        runtime.set_candidate_scorer(Some(Box::new(DateMenuScorer(pool))));
    }
    (directory, runtime)
}

fn texts(rows: &[Candidate]) -> Vec<&str> {
    rows.iter().map(|row| row.text.as_str()).collect()
}

/// #11513：独立查询不挂逐键重排器，必须通过 runtime 打字，才能覆盖整句池之后的读法降位。
#[test]
fn date_time_menu_stays_after_the_first_date_with_a_pooled_scorer() {
    for date in DATES {
        let (year, month, day, _) = date;
        let first = format!("{year}年{month}月{day}日");
        let iso = format!("{year:04}-{month:02}-{day:02}");
        for pool in [0, 9, 32] {
            for keys in ["riqi", "rq"] {
                let (_directory, mut runtime) = date_runtime(pool, date);
                type_characters(&mut runtime, keys);
                let rows = runtime.all_candidates().candidates;
                let texts = texts(&rows);
                let date = texts
                    .iter()
                    .position(|text| *text == first)
                    .expect("第一条年月日日期值");
                // 入口紧跟第一条日期，ISO 行紧跟入口：日期行不是整句读法，降位不挪它们。
                assert_eq!(
                    texts[date + 1..date + 3],
                    ["📅日期", iso.as_str()],
                    "pool={pool}, keys={keys}, rows={texts:?}"
                );
            }
        }
    }
}

#[test]
fn date_time_menu_after_reranking_opens_formats_and_commits_the_selected_date() {
    for date in DATES {
        for pool in [0, 9, 32] {
            for keys in ["riqi", "rq"] {
                let (_directory, mut runtime) = date_runtime(pool, date);
                type_characters(&mut runtime, keys);
                let rows = runtime.all_candidates().candidates;
                let menu = rows
                    .iter()
                    .find(|row| row.text == "📅日期")
                    .expect("日期入口");
                // 选中经过重排后的入口仍然换格式页，不把标签上屏；再选格式仍提交对应日期。
                let opened = runtime
                    .dispatch(Action::SelectAnyCandidate(menu.id))
                    .unwrap();
                assert!(opened.handled);
                assert!(opened.commit.is_none());
                let formats = runtime.all_candidates().candidates;
                assert!(formats.len() > 6, "{formats:?}");
                assert!(!formats.iter().any(|row| row.text == "📅日期"));
                let expected = formats[1].text.clone();
                let committed = runtime
                    .dispatch(Action::SelectAnyCandidate(formats[1].id))
                    .unwrap();
                assert_eq!(
                    committed.commit.as_deref(),
                    Some(expected.as_str()),
                    "pool={pool}, keys={keys}, result={committed:?}"
                );
            }
        }
    }
}
