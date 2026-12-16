//! 停顿重解与候选身份：候选变了才换代、交回新视图；什么都没变时代次不动，宿主手上画着的身份照旧选得中（#11819）。

use super::*;

#[test]
fn checked_candidate_rejects_mismatched_identity_without_mutating_the_view() {
    let directory = tempfile::tempdir().unwrap();
    let handle = test_host_with_pinyin_fixture(directory.path(), chinese_preferences());
    read(msime_client_focus(handle, true));
    let view = type_letters(handle, b"nihao");
    let row = &view["candidates"][0];
    let generation = row["id"]["generation"].as_u64().unwrap();
    let index = row["id"]["index"].as_u64().unwrap() as usize;
    let text = row["text"].as_str().unwrap().as_bytes();
    let source = row["source"].as_u64().unwrap() as u8;
    let select = |generation, index, text: &[u8], source| {
        read(unsafe {
            msime_client_select_checked(
                handle,
                generation,
                index,
                text.as_ptr(),
                text.len(),
                source,
            )
        })
    };
    let before = read(msime_client_view(handle));
    for (reply, message) in [
        (
            select(generation - 1, index, text, source),
            "candidate belongs to an expired view or another session",
        ),
        (
            select(generation, usize::MAX, text, source),
            "candidate belongs to an expired view or another session",
        ),
        (
            select(generation, index, "合成错词".as_bytes(), source),
            "candidate text does not match the current view",
        ),
        (
            select(generation, index, text, source ^ 1),
            "candidate source does not match the current view",
        ),
        (
            select(generation, index, &vec![0xff; text.len()], source),
            "candidate text does not match the current view",
        ),
    ] {
        assert_eq!(reply["ok"], false);
        assert_eq!(reply["error"], message);
    }
    assert_eq!(read(msime_client_view(handle)), before);
    let selected = select(generation, index, text, source);
    assert_eq!(selected["ok"], true, "{selected}");
    assert_eq!(selected["value"]["commit"], row["text"]);
    assert_eq!(read(msime_client_destroy(handle))["ok"], true);
}

#[test]
fn checked_candidate_does_not_select_an_online_placeholder() {
    let directory = tempfile::tempdir().unwrap();
    let preferences = Preferences {
        cloud_candidates: true,
        ..chinese_preferences()
    };
    let handle = statistics_test_host(directory.path(), preferences);
    read(msime_client_focus(handle, true));
    let view = type_letters(handle, b"nihao");
    let source = msime_engine::CandidateSource::CloudPending as u8;
    let row = view["candidates"]
        .as_array()
        .unwrap()
        .iter()
        .find(|row| row["source"] == source)
        .expect("开启云候选后应有等待中的占位行");
    let text = row["text"].as_str().unwrap();
    let before = read(msime_client_view(handle));
    let reply = read(unsafe {
        msime_client_select_checked(
            handle,
            row["id"]["generation"].as_u64().unwrap(),
            row["id"]["index"].as_u64().unwrap() as usize,
            text.as_ptr(),
            text.len(),
            source,
        )
    });
    assert_eq!(reply["error"], "candidate is a placeholder");
    assert_eq!(read(msime_client_view(handle)), before);
    assert_eq!(read(msime_client_destroy(handle))["ok"], true);
}

#[test]
fn checked_candidate_from_expanded_list_keeps_current_page_rules_separate() {
    let directory = tempfile::tempdir().unwrap();
    let handle = test_host(directory.path());
    read(msime_client_focus(handle, true));
    read(msime_client_character(handle, b'T', true));
    let view = type_letters(handle, b"rq");
    let page_count = view["candidates"].as_array().unwrap().len();
    let all = read(msime_client_all_candidates(handle));
    let row = &all["value"]["candidates"][page_count];
    let generation = row["id"]["generation"].as_u64().unwrap();
    let index = row["id"]["index"].as_u64().unwrap() as usize;
    let text = row["text"].as_str().unwrap();
    let source = row["source"].as_u64().unwrap() as u8;
    let select = |generation, source| {
        read(unsafe {
            msime_client_select_any_candidate_checked(
                handle,
                generation,
                index,
                text.as_ptr(),
                text.len(),
                source,
            )
        })
    };
    let before = read(msime_client_view(handle));
    assert_eq!(
        read(unsafe {
            msime_client_select_checked(
                handle,
                generation,
                index,
                text.as_ptr(),
                text.len(),
                source,
            )
        })["ok"],
        false
    );
    assert_eq!(select(generation - 1, source)["ok"], false);
    assert_eq!(
        select(generation, source ^ 1)["error"],
        "candidate source does not match the current view"
    );
    assert_eq!(read(msime_client_view(handle)), before);
    let selected = select(generation, source);
    assert_eq!(selected["ok"], true, "{selected}");
    assert_eq!(selected["value"]["handled"], true);
    assert!(selected["value"]["commit"]
        .as_str()
        .is_some_and(|value| !value.is_empty()));
    assert_eq!(read(msime_client_destroy(handle))["ok"], true);
}

struct UnchangedScorer;

impl msime_input_runtime::CandidateScorer for UnchangedScorer {
    fn context_length(&self) -> usize {
        64
    }

    fn log_probabilities(&mut self, _: &str, candidates: &[&str]) -> Vec<f32> {
        vec![-5.0; candidates.len()]
    }
}

#[test]
fn unchanged_deferred_candidates_keep_the_drawn_ids() {
    let directory = tempfile::tempdir().unwrap();
    let handle = test_host_with_pinyin_fixture(directory.path(), chinese_preferences());
    read(msime_client_focus(handle, true));
    let before = type_letters(handle, b"nihao");
    SESSIONS.with(|sessions| {
        let mut sessions = sessions.borrow_mut();
        let session = sessions.get_mut(&handle).unwrap();
        session.keyboard_reranker_loading = None;
        session
            .runtime
            .set_deferred_scorer(Some(Box::new(UnchangedScorer)));
    });
    let result = read(msime_client_start_settled_rerank(handle));
    assert_eq!(result["ok"], true, "{result}");
    let value = &result["value"];
    assert_eq!(value["status"], "done");
    assert_eq!(value["moved"], false, "{result}");
    // 挂着延后的模型：宿主据此在打字的空隙里就起跑。
    assert_eq!(value["deferred"], true, "{result}");
    // 候选没变：不换代，也就没有新视图要宿主收。
    assert!(value.get("view").is_none(), "候选没变却换了代：{result}");
    let selected = read(msime_client_select(
        handle,
        before["generation"].as_u64().unwrap(),
        0,
    ));
    assert_eq!(selected["ok"], true, "{selected}");
    assert_eq!(selected["value"]["commit"], before["candidates"][0]["text"]);
    assert_eq!(read(msime_client_destroy(handle))["ok"], true);
}

/// 记下自己被调了几次的打分器：看得出模型是在打字时跑的，还是在上屏前补做的重解里跑的。
struct CountingScorer(std::sync::Arc<std::sync::atomic::AtomicUsize>);

impl msime_input_runtime::CandidateScorer for CountingScorer {
    fn context_length(&self) -> usize {
        64
    }

    fn log_probabilities(&mut self, _: &str, candidates: &[&str]) -> Vec<f32> {
        self.0.fetch_add(1, std::sync::atomic::Ordering::SeqCst);
        vec![-5.0; candidates.len()]
    }
}

fn defer(handle: u64, scorer: Box<dyn msime_input_runtime::CandidateScorer>) {
    SESSIONS.with(|sessions| {
        let mut sessions = sessions.borrow_mut();
        let session = sessions.get_mut(&handle).unwrap();
        session.keyboard_reranker_loading = None;
        session.runtime.set_deferred_scorer(Some(scorer));
    });
}

/// 打完拼音马上按空格时停顿重解还没跑：宿主先调 `msime_client_finish_pause_rerank`，它把当前组字的停顿重解做完（打字时模型一次都没跑）；候选变了交回新代次的视图，没变就不换代、不带视图，宿主照画着的高亮项上屏，上屏的都是用户看到的那一行。已经解完时再调立即返回、不再跑模型、不再换代，没挂延后的模型时什么都不做。
#[test]
fn finishing_the_pause_rerank_hands_back_the_view_to_commit_from() {
    let directory = tempfile::tempdir().unwrap();
    let handle = test_host_with_pinyin_fixture(directory.path(), chinese_preferences());
    read(msime_client_focus(handle, true));
    // 没挂延后的模型：什么都不做。
    type_letters(handle, b"ni");
    let none = read(msime_client_finish_pause_rerank(handle));
    assert_eq!(none["ok"], true, "{none}");
    assert_eq!(none["value"]["status"], "none", "{none}");
    assert_eq!(none["value"]["deferred"], false, "{none}");

    let calls = std::sync::Arc::new(std::sync::atomic::AtomicUsize::new(0));
    defer(handle, Box::new(CountingScorer(calls.clone())));
    let before = type_letters(handle, b"hao");
    let count = || calls.load(std::sync::atomic::Ordering::SeqCst);
    assert_eq!(count(), 0, "延后的模型不在字母键上跑");

    let finished = read(msime_client_finish_pause_rerank(handle));
    assert_eq!(finished["ok"], true, "{finished}");
    let value = &finished["value"];
    assert_eq!(value["status"], "done", "{finished}");
    assert_eq!(value["deferred"], true, "{finished}");
    // 这份小词库里首选是词库的确定结果，重排在调模型之前就返回，候选与不挂模型时相同：不换代、不带视图，宿主画着的身份照旧有效。带着模型重解、模型参与排序和换代由 input-runtime 的 `settle_deferred_scorer` 测试覆盖。
    assert_eq!(value["moved"], false, "{finished}");
    assert!(value.get("view").is_none(), "{finished}");

    // 已经解完（模型还挂在按键的位置上）：立即返回，不再跑模型、不再换代。
    let ran = count();
    let again = read(msime_client_finish_pause_rerank(handle));
    assert_eq!(again["value"]["status"], "done", "{again}");
    assert_eq!(again["value"]["moved"], false, "{again}");
    assert!(again["value"].get("view").is_none(), "{again}");
    assert_eq!(count(), ran);

    let selected = read(msime_client_select(
        handle,
        before["generation"].as_u64().unwrap(),
        0,
    ));
    assert_eq!(
        selected["value"]["commit"], before["candidates"][0]["text"],
        "{selected}"
    );
    assert_eq!(read(msime_client_destroy(handle))["ok"], true);
}
