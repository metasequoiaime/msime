//! 用宿主 latency 基线的固定九键语料测量 G1 的 key + view_json + string_free；输入目录须已按 desktop-dictionary.lock.json 核验。
#![allow(unsafe_code)]

use msime_engine_capi::*;
use msime_engine_runtime::prefs::{edition::EditionTyping, typing::TypingPreferences};
use serde_json::{json, Value};
use std::error::Error;
use std::ffi::{c_char, CStr};
use std::path::{Path, PathBuf};
use std::ptr::null_mut;
use std::time::Instant;

type Result<T> = std::result::Result<T, Box<dyn Error>>;

struct Case {
    id: String,
    input: String,
    keys: Vec<u8>,
}

fn cases(path: &Path) -> Result<Vec<Case>> {
    let mut cases = Vec::new();
    for line in std::fs::read_to_string(path)?.lines() {
        if line.is_empty() || line.starts_with('#') || line.starts_with("id\t") {
            continue;
        }
        let fields: Vec<_> = line.split('\t').collect();
        if fields.len() < 4 {
            return Err("malformed corpus row".into());
        }
        let keys = fields[1]
            .bytes()
            .map(|letter| {
                [
                    b"abc".as_slice(),
                    b"def",
                    b"ghi",
                    b"jkl",
                    b"mno",
                    b"pqrs",
                    b"tuv",
                    b"wxyz",
                ]
                .iter()
                .position(|letters| letters.contains(&letter))
                .map(|index| b'2' + index as u8)
                .ok_or("corpus input must be lowercase ASCII pinyin")
            })
            .collect::<std::result::Result<Vec<_>, _>>()?;
        if keys.is_empty() {
            return Err("empty corpus input".into());
        }
        cases.push(Case {
            id: fields[0].to_owned(),
            input: fields[1].to_owned(),
            keys,
        });
    }
    if cases.is_empty() {
        return Err("empty corpus".into());
    }
    Ok(cases)
}

fn check(status: i32) -> Result<()> {
    if status == MSIME_ENGINE_OK {
        return Ok(());
    }
    // SAFETY: 在失败调用的同一线程立刻读取并复制错误文本。
    let message = unsafe { CStr::from_ptr(msime_engine_last_error()).to_str()? };
    Err(format!("engine status {status}: {message}").into())
}

fn text(path: &Path) -> Result<String> {
    Ok(path.to_str().ok_or("path is not UTF-8")?.to_owned())
}
fn borrowed(text: &str) -> msime_engine_str {
    msime_engine_str {
        ptr: text.as_ptr().cast(),
        len: text.len(),
    }
}
fn owned(raw: *mut c_char) -> Result<String> {
    if raw.is_null() {
        return Err("engine returned NULL".into());
    }
    // SAFETY: 库交出的字符串只复制、释放一次。
    unsafe {
        let value = CStr::from_ptr(raw).to_str().map(str::to_owned);
        msime_engine_string_free(raw);
        Ok(value?)
    }
}

fn copy_resources(source: &Path, destination: &Path) -> Result<()> {
    std::fs::create_dir_all(destination)?;
    for entry in std::fs::read_dir(source)? {
        let entry = entry?;
        let kind = entry.file_type()?;
        let copied = destination.join(entry.file_name());
        if kind.is_dir() {
            copy_resources(&entry.path(), &copied)?;
        } else if kind.is_file() {
            std::fs::copy(entry.path(), copied)?;
        } else {
            return Err(
                "verified resources must contain regular files and directories only".into(),
            );
        }
    }
    Ok(())
}

fn prepare(resources: &Path, user: &Path, cache: &Path) -> Result<String> {
    let (resources, user, cache) = (text(resources)?, text(user)?, text(cache)?);
    let paths = msime_engine_paths {
        struct_size: std::mem::size_of::<msime_engine_paths>() as u32,
        resources: borrowed(&resources),
        user_data: borrowed(&user),
        cache: borrowed(&cache),
        dictionaries: borrowed(""),
    };
    let mut dictionaries = null_mut();
    let generation = "input_latency";
    // SAFETY: 三个根目录互不重叠，所有借用路径与输出指针覆盖同步调用。
    check(unsafe {
        msime_engine_prepare_runtime(
            &paths,
            generation.as_ptr().cast(),
            generation.len(),
            &mut dictionaries,
        )
    })?;
    owned(dictionaries)
}

fn preferences_document(keyboard_model: bool) -> Result<Value> {
    let mut preferences: Value = serde_json::to_value(TypingPreferences::defaults(
        EditionTyping::full(),
        msime_engine_runtime::platform::compiled_platform(),
    ))?;
    preferences["scheme"] = json!("quanpin");
    preferences["default_ime_mode"] = json!("chinese");
    preferences["learning"] = json!(false);
    preferences["sentence_association"]["neural_keyboard"] = json!(keyboard_model);
    // 与当前完整出厂文档一样声明三个迁移已经完成；否则读取器会把显式关闭的增强当作旧文档迁移回开启。
    for marker in [
        "smart_punctuation_migrated",
        "translation_ai_migrated",
        "keyboard_reranker_migrated",
    ] {
        preferences[marker] = json!(true);
    }
    Ok(json!({"format_version":1,"revision":0,"preferences":preferences}))
}

struct Input {
    raw: *mut msime_engine_input,
}
impl Input {
    fn new(
        resources: &Path,
        user: &Path,
        cache: &Path,
        state: &Path,
        dictionaries: &str,
        keyboard_model: bool,
    ) -> Result<Self> {
        let preferences = preferences_document(keyboard_model)?;
        let document = json!({"api_version":1,"paths":{"resources":resources,"user_data":user,"cache":cache,"dictionaries":dictionaries,"state":state},"preferences":{"doc":preferences},"surface":"desktop","statistics":true}).to_string();
        let mut raw = null_mut();
        // SAFETY: 文档与输出句柄覆盖同步调用，后续全部调用仍在本线程。
        check(unsafe {
            msime_engine_input_new(document.as_ptr().cast(), document.len(), &mut raw)
        })?;
        let input = Self { raw };
        let field = msime_engine_field {
            struct_size: std::mem::size_of::<msime_engine_field>() as u32,
            op: MSIME_ENGINE_FOCUS,
            traits: 0,
        };
        // SAFETY: 输入结构体完整，两个输出均允许为空。
        check(unsafe { msime_engine_input_focus(raw, &field, null_mut()) })?;
        let mut applied = 0;
        check(unsafe {
            msime_engine_input_set_mode(
                raw,
                MSIME_ENGINE_INPUT_MODE_KEY_GRID,
                MSIME_ENGINE_KEY_GRID_NINE_KEY.into(),
                &mut applied,
            )
        })?;
        if applied != i64::from(MSIME_ENGINE_KEY_GRID_NINE_KEY) {
            return Err("nine-key grid refused".into());
        }
        Ok(input)
    }

    fn type_case(&self, case: &Case, samples: Option<&mut Vec<f64>>) -> Result<()> {
        // SAFETY: CANCEL 位于测量窗口之外；句柄有效且属于本线程。
        check(unsafe {
            msime_engine_input_command(self.raw, MSIME_ENGINE_INPUT_COMMAND_CANCEL, null_mut())
        })?;
        let mut samples = samples;
        for &code in &case.keys {
            let key = msime_engine_key_event {
                struct_size: std::mem::size_of::<msime_engine_key_event>() as u32,
                kind: MSIME_ENGINE_INPUT_KEY_CHAR,
                codepoint: code.into(),
                modifiers: 0,
                press: 0,
                caps_lock: 0,
                context_before: 0,
                geometry_id: 0,
                x: 0.0,
                y: 0.0,
            };
            let mut view = null_mut();
            let started = Instant::now();
            // SAFETY: 事件和输出指针有效；计时覆盖完整的逐键调用、View JSON 序列化和正式字符串释放。
            let (key_status, view_status) = unsafe {
                let key_status = msime_engine_input_key(self.raw, &key, null_mut());
                let view_status = msime_engine_input_view_json(self.raw, &mut view);
                msime_engine_string_free(view);
                (key_status, view_status)
            };
            let elapsed = started.elapsed().as_secs_f64() * 1000.0;
            if key_status != MSIME_ENGINE_OK {
                return Err(format!("key failed with status {key_status}").into());
            }
            check(view_status)?;
            if let Some(samples) = samples.as_mut() {
                samples.push(elapsed);
            }
        }
        Ok(())
    }

    fn close(&mut self) -> Result<()> {
        if self.raw.is_null() {
            return Ok(());
        }
        // SAFETY: 成功后清掉唯一拥有的句柄，Drop 不再重复释放；失败会传给测量入口。
        check(unsafe { msime_engine_input_free(self.raw) })?;
        self.raw = null_mut();
        Ok(())
    }
}
impl Drop for Input {
    fn drop(&mut self) {
        // SAFETY: 唯一拥有本线程的有效句柄；退出测量前显式释放。
        if self.raw.is_null() {
            return;
        }
        let status = unsafe { msime_engine_input_free(self.raw) };
        if status != MSIME_ENGINE_OK {
            eprintln!("input_free failed with status {status}");
        }
    }
}

fn percentile(sorted: &[f64], percent: usize) -> f64 {
    if sorted.is_empty() {
        return 0.0;
    }
    let rank = (percent * sorted.len()).div_ceil(100).max(1);
    sorted[rank.min(sorted.len()) - 1]
}
fn row(label: &str, samples: &[f64]) {
    let mut sorted = samples.to_vec();
    sorted.sort_by(f64::total_cmp);
    let mean = sorted.iter().sum::<f64>() / sorted.len() as f64;
    println!(
        "  {label:<20} mean {mean:7.2}  p50 {:7.2}  p95 {:7.2}  p99 {:7.2}  max {:7.2}",
        percentile(&sorted, 50),
        percentile(&sorted, 95),
        percentile(&sorted, 99),
        percentile(&sorted, 100)
    );
}

fn main() -> Result<()> {
    let mut args = std::env::args_os().skip(1);
    let resources = std::fs::canonicalize(
        args.next()
            .ok_or("usage: input_latency <verified-resources> [corpus.tsv]")?,
    )?;
    let corpus = args.next().map(PathBuf::from).unwrap_or_else(|| {
        Path::new(env!("CARGO_MANIFEST_DIR")).join("../../resources/eval/sentences-nine-key-v1.tsv")
    });
    if args.next().is_some() {
        return Err("too many arguments".into());
    }
    let cases = cases(&corpus)?;
    let work = tempfile::tempdir()?;
    let copied = work.path().join("resources");
    let user = work.path().join("user");
    let cache = work.path().join("cache");
    let state = work.path().join("state");
    copy_resources(&resources, &copied)?;
    std::fs::create_dir_all(&state)?;
    let dictionaries = prepare(&copied, &user, &cache)?;
    let mut off = Input::new(&copied, &user, &cache, &state, &dictionaries, false)?;
    let mut on = Input::new(&copied, &user, &cache, &state, &dictionaries, true)?;
    let warmup = 5.min(cases.len());
    for case in cases.iter().take(warmup) {
        on.type_case(case, None)?;
        off.type_case(case, None)?;
    }
    let (mut off_samples, mut on_samples, mut worst) = (Vec::new(), Vec::new(), Vec::new());
    for (index, case) in cases.iter().enumerate() {
        let before = on_samples.len();
        if index % 2 == 0 {
            off.type_case(case, Some(&mut off_samples))?;
            on.type_case(case, Some(&mut on_samples))?;
        } else {
            on.type_case(case, Some(&mut on_samples))?;
            off.type_case(case, Some(&mut off_samples))?;
        }
        let maximum = on_samples[before..].iter().copied().fold(0.0, f64::max);
        worst.push((maximum, format!("{} ({})", case.id, case.input)));
    }
    on.close()?;
    off.close()?;
    println!(
        "{} cases, {} keystrokes per arm, {warmup} warm-up cases discarded",
        cases.len(),
        on_samples.len()
    );
    println!("milliseconds per keystroke (msime_engine_input_key + msime_engine_input_view_json + msime_engine_string_free, nine-key grid):");
    row("keyboard model off", &off_samples);
    row("keyboard model on", &on_samples);
    worst.sort_by(|left, right| right.0.total_cmp(&left.0));
    println!("slowest keystroke by case (keyboard model on):");
    for (milliseconds, name) in worst.iter().take(5) {
        println!("  {milliseconds:8.2}  {name}");
    }
    Ok(())
}

#[cfg(test)]
mod tests {
    use super::*;

    #[test]
    fn current_preferences_preserve_both_keyboard_model_switches() {
        for enabled in [false, true] {
            let document = preferences_document(enabled).unwrap().to_string();
            let read = msime_engine_runtime::prefs::reader::decode(document.as_bytes()).unwrap();
            assert_eq!(read.typing.sentence_association.neural_keyboard, enabled);
            assert!(!read.typing.learning);
        }
    }
}
