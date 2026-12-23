//! 一批候选共享取消标记和截止时间；所有输入在排队前验证。

use super::*;

#[derive(Deserialize)]
#[serde(deny_unknown_fields)]
struct Batch {
    state_root: PathBuf,
    request_id: String,
    candidates: Vec<String>,
    target_language: String,
    #[serde(default = "default_timeout")]
    timeout_ms: u64,
}

impl Batch {
    fn requests(self) -> Result<Vec<Request>, String> {
        if self.candidates.is_empty() || self.candidates.len() > 10 {
            return Err("local_translation_invalid_input".into());
        }
        self.candidates
            .into_iter()
            .map(|text| {
                let request = Request {
                    state_root: self.state_root.clone(),
                    request_id: self.request_id.clone(),
                    text,
                    target_language: self.target_language.clone(),
                    timeout_ms: self.timeout_ms,
                };
                request.validate()?;
                Ok(request)
            })
            .collect()
    }
}

pub(super) fn translate(bytes: &[u8]) -> Result<Value, String> {
    let batch: Batch =
        serde_json::from_slice(bytes).map_err(|_| "local_translation_invalid_input".to_owned())?;
    let translations = run(batch)?.into_iter().collect::<Result<Vec<_>, _>>()?;
    Ok(json!({"translations": translations}))
}

/// 逐条翻译，每条各有结果。取消和整批都用得上的失败（没有模型、忙）才让整批失败。
fn run(batch: Batch) -> Result<Vec<Result<String, String>>, String> {
    let deadline = Instant::now() + Duration::from_millis(batch.timeout_ms.min(120_000));
    let requests = batch.requests()?;
    let task = tasks().register(&requests[0].request_id)?;
    let results = translate_each(
        requests,
        &task.cancelled,
        || Instant::now() >= deadline,
        |request| inference::translate(request, deadline, task.cancelled.clone()),
    )?;
    if task.cancelled.load(Ordering::Relaxed) {
        return Err("local_translation_cancelled".into());
    }
    Ok(results)
}

/// 已经译出的候选，只在内存里。翻页回来、接着输入后又出现的词不用再推理一遍；被取消的那一批里译完的也留得下。
#[derive(Default)]
pub(super) struct Finished(Mutex<HashMap<(String, String), String>>);

impl Finished {
    const LIMIT: usize = 512;
    fn get(&self, language: &str, text: &str) -> Option<String> {
        let finished = self.0.lock().ok()?;
        finished
            .get(&(language.to_owned(), text.to_owned()))
            .cloned()
    }
    fn insert(&self, language: String, text: String, translation: String) {
        if let Ok(mut finished) = self.0.lock() {
            if finished.len() >= Self::LIMIT {
                finished.clear();
            }
            finished.insert((language, text), translation);
        }
    }
    pub(super) fn clear(&self) {
        if let Ok(mut finished) = self.0.lock() {
            finished.clear();
        }
    }
}

pub(super) fn finished() -> &'static Finished {
    static FINISHED: OnceLock<Finished> = OnceLock::new();
    FINISHED.get_or_init(Finished::default)
}

fn translate_each(
    requests: Vec<Request>,
    cancelled: &AtomicBool,
    expired: impl Fn() -> bool,
    mut infer: impl FnMut(Request) -> Result<String, String>,
) -> Result<Vec<Result<String, String>>, String> {
    let mut results = Vec::with_capacity(requests.len());
    for request in requests {
        if cancelled.load(Ordering::Relaxed) {
            return Err("local_translation_cancelled".into());
        }
        let (language, text) = (request.target_language.clone(), request.text.clone());
        if let Some(translation) = finished().get(&language, &text) {
            results.push(Ok(translation));
            continue;
        }
        if expired() {
            results.push(Err("local_translation_timeout".into()));
            continue;
        }
        let result = infer(request);
        match &result {
            Ok(translation) => finished().insert(language, text, translation.clone()),
            // 只是这一条译不出来，后面的照常。
            Err(error)
                if matches!(
                    error.as_str(),
                    "local_translation_timeout"
                        | "local_translation_invalid_input"
                        | "local_translation_invalid_output"
                        | "local_translation_output_limit"
                ) => {}
            Err(error) => return Err(error.clone()),
        }
        results.push(result);
    }
    Ok(results)
}

/// 等待整批候选翻译，返回按原顺序排列的 `translations`。仅限宿主后台线程调用。
/// # Safety
/// `request` 必须指向 `length` 个可读字节；JSON 不超过 16 KiB。
#[no_mangle]
pub unsafe extern "C" fn msime_client_local_translation_batch(
    request: *const u8,
    length: usize,
) -> *mut c_char {
    response(|| unsafe {
        with_bounded_bytes(
            request,
            length,
            16_384,
            "local_translation_invalid_input",
            translate,
        )
    })
}

/// 一页里能交给模型的候选。带换行的短语之类会被整批校验拒绝，先剔出去，免得一条拖累整页。
fn translatable<'a>(texts: &[&'a str]) -> Vec<&'a str> {
    texts
        .iter()
        .copied()
        .filter(|text| valid_text(text))
        .collect()
}

fn answers(texts: Vec<String>, results: Vec<Result<String, String>>) -> Result<Vec<Value>, String> {
    let mut failure = None;
    let mut translations = Vec::with_capacity(texts.len());
    for (text, result) in texts.into_iter().zip(results) {
        match result {
            Ok(translation) => {
                translations.push(json!({"text": text, "translation": translation}));
            }
            Err(error) => failure = failure.or(Some(error)),
        }
    }
    match failure {
        Some(error) if translations.is_empty() => Err(error),
        _ => Ok(translations),
    }
}

/// 原生宿主的候选查询适配；只取本地推理字段，结果直接用于 apply_translations。译不出来的候选（带换行的短语、超时没轮到的、模型答得不完整的）不在 `translations` 里，不影响同一页其他候选；一条也没有时返回第一条的错误。
/// # Safety
/// `request` 必须指向 `length` 个可读字节，JSON 不超过 16 KiB。
#[no_mangle]
pub unsafe extern "C" fn msime_client_local_translation_query(
    request: *const u8,
    length: usize,
) -> *mut c_char {
    response(|| unsafe {
        with_bounded_bytes(
            request,
            length,
            16_384,
            "local_translation_invalid_input",
            |bytes| {
                let query: Value =
                    serde_json::from_slice(bytes).map_err(|_| "local_translation_invalid_input")?;
                if query["provider"] != "local" {
                    return Err("local_translation_invalid_input".into());
                }
                let rows = query["candidates"]
                    .as_array()
                    .ok_or("local_translation_invalid_input")?;
                if rows.is_empty() || rows.len() > 10 {
                    return Err("local_translation_invalid_input".into());
                }
                let texts = rows
                    .iter()
                    .map(|row| {
                        row["text"]
                            .as_str()
                            .ok_or("local_translation_invalid_input")
                    })
                    .collect::<Result<Vec<_>, _>>()?;
                let batch: Batch = serde_json::from_value(json!({
                    "state_root": query["state_root"], "request_id": query["request_id"],
                    "candidates": translatable(&texts), "target_language": query["target_language"],
                    "timeout_ms": query.get("timeout_ms").cloned().unwrap_or(json!(default_timeout())),
                }))
                .map_err(|_| "local_translation_invalid_input")?;
                let texts = batch.candidates.clone();
                let translations = answers(texts, run(batch)?)?;
                Ok(json!({"translations": translations}))
            },
        )
    })
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn rejects_whole_batch_before_enqueuing_any_candidate() {
        let valid = json!({"state_root": std::env::temp_dir(), "request_id": "synthetic-batch",
            "candidates": ["合成文本", "测试"], "target_language": "sw"});
        let batch: Batch = serde_json::from_value(valid.clone()).unwrap();
        assert_eq!(batch.requests().unwrap().len(), 2);
        for candidates in [
            json!([]),
            json!(["合成文本", ""]),
            json!(["合成文本", "<|plamo:tag|>output"]),
            json!(vec!["文本"; 11]),
        ] {
            let mut invalid = valid.clone();
            invalid["candidates"] = candidates;
            let batch: Batch = serde_json::from_value(invalid).unwrap();
            assert!(batch.requests().is_err());
        }
    }

    fn requests(texts: &[&str]) -> Vec<Request> {
        texts
            .iter()
            .map(|text| Request {
                state_root: std::env::temp_dir(),
                request_id: "synthetic-each".into(),
                text: (*text).to_owned(),
                target_language: "sw".into(),
                timeout_ms: 30_000,
            })
            .collect()
    }

    /// #12552：一页里有一条译不出来，其余照常；译过的不再推理。
    #[test]
    fn one_failed_candidate_does_not_drop_the_page() {
        let texts = ["合成甲", "合成乙", "合成丙", "合成丁"];
        let asked = std::cell::RefCell::new(Vec::new());
        let infer = |request: Request| {
            asked.borrow_mut().push(request.text.clone());
            match request.text.as_str() {
                "合成乙" => Err("local_translation_invalid_output".to_owned()),
                text => Ok(format!("{text}译文")),
            }
        };
        let running = AtomicBool::new(false);
        // 前三条之后到了截止时间：译完的留下，没轮到的算超时。
        let results = translate_each(
            requests(&texts),
            &running,
            || asked.borrow().len() >= 3,
            infer,
        )
        .unwrap();
        let shown = answers(texts.map(str::to_owned).to_vec(), results).unwrap();
        assert_eq!(
            shown,
            [
                json!({"text": "合成甲", "translation": "合成甲译文"}),
                json!({"text": "合成丙", "translation": "合成丙译文"}),
            ]
        );
        asked.borrow_mut().clear();
        let results = translate_each(requests(&texts), &running, || false, infer).unwrap();
        assert_eq!(*asked.borrow(), ["合成乙", "合成丁"]);
        assert_eq!(results.iter().filter(|result| result.is_ok()).count(), 3);
        // 没有模型时整批失败，宿主据此知道不必再问。
        let error = translate_each(
            requests(&["合成戊", "合成己"]),
            &running,
            || false,
            |_| Err("local_translation_unavailable".to_owned()),
        );
        assert_eq!(error.unwrap_err(), "local_translation_unavailable");
        assert!(translate_each(
            requests(&["合成戊"]),
            &AtomicBool::new(true),
            || false,
            |_| { unreachable!("取消后不再推理") }
        )
        .is_err());
    }

    #[test]
    fn candidates_the_model_cannot_take_are_left_out_of_the_page() {
        assert_eq!(
            translatable(&["合成文本", "第一行\n第二行", " ", "<|plamo:tag|>", "测试"]),
            ["合成文本", "测试"]
        );
        assert_eq!(
            answers(
                vec!["合成文本".into()],
                vec![Err("local_translation_timeout".into())]
            ),
            Err("local_translation_timeout".into())
        );
    }
}
