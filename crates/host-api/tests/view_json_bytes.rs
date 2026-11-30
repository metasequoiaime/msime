//! 同一测试二进制的两个全新进程顺序驱动两套 ABI；会话编号和进程缓存从相同初态开始，View 原文不作任何归一化。
#![allow(unsafe_code)]

#[path = "view_json_bytes/driver.rs"]
mod driver;

use driver::{Arm, Snapshot};
use serde_json::Value;
use std::collections::BTreeMap;
use std::path::{Path, PathBuf};
use std::process::{Command, Stdio};
use std::time::{Duration, Instant};

const DEFERRED: &[(&str, &str)] = &[
    ("english_completions_read_only", "english_completions"),
    ("glide_bilingual", "glide"),
    ("glide_malformed_requests", "glide"),
    ("glide_nihao", "glide"),
    ("glide_refused_during_nine_key", "glide"),
    ("glide_refused_in_english_mode", "glide"),
    ("glide_refused_in_wubi", "glide"),
    ("glide_requires_selection", "glide"),
    ("glide_then_letters", "glide"),
    ("glide_unknown_stroke", "glide"),
    ("nk_filters", "set_nine_key_filter"),
    ("nk_stroke_filter", "set_nine_key_filter"),
    ("qp_display_page", "set_display_page"),
];

fn scenarios() -> Vec<PathBuf> {
    let mut paths: Vec<_> =
        std::fs::read_dir(Path::new(env!("CARGO_MANIFEST_DIR")).join("tests/golden/scenarios"))
            .unwrap()
            .map(|entry| entry.unwrap().path())
            .filter(|path| {
                path.extension()
                    .is_some_and(|extension| extension == "json")
            })
            .collect();
    paths.sort();
    assert_eq!(paths.len(), 233, "宿主语料数量变化时须重新审阅覆盖清单");
    paths
}

fn document(path: &Path) -> Value {
    serde_json::from_slice(&std::fs::read(path).unwrap()).unwrap()
}

fn deferred(scenario: &Value) -> Option<&str> {
    scenario["steps"]
        .as_array()
        .unwrap()
        .iter()
        .find_map(|step| {
            let op = step["op"].as_str().unwrap();
            matches!(
                op,
                "glide"
                    | "smart_punctuation"
                    | "set_display_page"
                    | "english_completions"
                    | "set_nine_key_filter"
            )
            .then_some(op)
        })
}

#[test]
fn exclusions_are_exactly_the_reviewed_deferred_g2_scenarios() {
    let actual: BTreeMap<_, _> = scenarios()
        .iter()
        .filter_map(|path| {
            let scenario = document(path);
            deferred(&scenario)
                .map(|op| (scenario["name"].as_str().unwrap().to_owned(), op.to_owned()))
        })
        .collect();
    let expected: BTreeMap<_, _> = DEFERRED
        .iter()
        .map(|(name, op)| (name.to_string(), op.to_string()))
        .collect();
    assert_eq!(actual, expected);
}

fn run_arm(arm: Arm, scenario: &Path, root: &Path) -> Result<Vec<Snapshot>, String> {
    driver::stage(root, &document(scenario));
    let output = root.join("raw-views.json");
    let stdout = root.join("child.stdout");
    let stderr = root.join("child.stderr");
    let mut child = Command::new(std::env::current_exe().unwrap())
        .args(["--exact", "record_arm", "--nocapture", "--test-threads=1"])
        .env("MSIME_VIEW_BYTES_ARM", arm.name())
        .env("MSIME_VIEW_BYTES_SCENARIO", scenario)
        .env("MSIME_VIEW_BYTES_ROOT", root)
        .env("MSIME_VIEW_BYTES_OUTPUT", &output)
        .stdout(Stdio::from(std::fs::File::create(&stdout).unwrap()))
        .stderr(Stdio::from(std::fs::File::create(&stderr).unwrap()))
        .spawn()
        .map_err(|error| error.to_string())?;
    let deadline = Instant::now() + Duration::from_secs(60);
    let status = loop {
        match child.try_wait() {
            Ok(Some(status)) => break status,
            Err(error) => {
                let _ = child.kill();
                let _ = child.wait();
                return Err(error.to_string());
            }
            Ok(None) if Instant::now() >= deadline => {
                let _ = child.kill();
                let _ = child.wait();
                return Err(format!("{} arm exceeded 60s", arm.name()));
            }
            Ok(None) => std::thread::sleep(Duration::from_millis(10)),
        }
    };
    if !status.success() {
        let diagnostics = [stdout, stderr]
            .map(|path| std::fs::read_to_string(path).unwrap_or_default())
            .join("\n");
        return Err(format!(
            "{} arm exited {status}: {}",
            arm.name(),
            diagnostics.chars().take(8000).collect::<String>()
        ));
    }
    serde_json::from_slice(&std::fs::read(output).map_err(|error| error.to_string())?)
        .map_err(|error| error.to_string())
}

#[test]
fn views_are_byte_identical_for_every_eligible_host_scenario() {
    let work = tempfile::tempdir().unwrap();
    let root = std::fs::canonicalize(work.path()).unwrap().join("scenario");
    let mut failures = Vec::new();
    let mut compared = 0;
    let mut snapshots = 0;
    for path in scenarios() {
        let scenario = document(&path);
        if deferred(&scenario).is_some() {
            continue;
        }
        let name = scenario["name"].as_str().unwrap();
        // 第二个进程启动前重铺同一个绝对目录；第一个进程已退出，连接、租约和个人学习缓存均不跨 arm。
        let host = run_arm(Arm::Host, &path, &root);
        let engine = run_arm(Arm::Input, &path, &root);
        match (host, engine) {
            (Ok(host), Ok(engine)) => {
                compared += 1;
                snapshots += host.len();
                if host != engine {
                    let difference = host
                        .iter()
                        .zip(&engine)
                        .position(|(left, right)| left != right);
                    failures.push(format!("{name}: first difference at {difference:?}; host/input lengths {}/{}\nhost={:?}\ninput={:?}", host.len(), engine.len(), difference.and_then(|index| host.get(index)), difference.and_then(|index| engine.get(index))));
                }
            }
            (host, engine) => {
                let summary = |result: Result<Vec<Snapshot>, String>| match result {
                    Ok(snapshots) => format!("{} snapshots recorded", snapshots.len()),
                    Err(error) => error,
                };
                failures.push(format!(
                    "{name}: host={}; input={}",
                    summary(host),
                    summary(engine)
                ));
            }
        }
    }
    eprintln!("View bytes: {compared}/{} eligible scenarios completed both arms, {snapshots} snapshots, {} explicitly deferred G2 scenarios", 233 - DEFERRED.len(), DEFERRED.len());
    assert!(
        failures.is_empty(),
        "{} failures:\n{}",
        failures.len(),
        failures.join("\n")
    );
    assert_eq!(compared, 233 - DEFERRED.len());
}

#[test]
fn record_arm() {
    let Ok(arm) = std::env::var("MSIME_VIEW_BYTES_ARM") else {
        return;
    };
    let scenario = document(Path::new(
        &std::env::var_os("MSIME_VIEW_BYTES_SCENARIO").unwrap(),
    ));
    let root = PathBuf::from(std::env::var_os("MSIME_VIEW_BYTES_ROOT").unwrap());
    let arm = match arm.as_str() {
        "host" => Arm::Host,
        "input" => Arm::Input,
        _ => panic!("unknown arm"),
    };
    let mut driver = driver::Driver::open(arm, &root, &scenario);
    let mut snapshots = vec![Snapshot {
        label: "create".to_owned(),
        raw: driver.raw_view(),
        ok: true,
    }];
    for (index, step) in scenario["steps"].as_array().unwrap().iter().enumerate() {
        let op = step["op"].as_str().unwrap();
        snapshots.extend(driver.run(index, op, &step["arg"]));
    }
    driver.close();
    // 文件只封装原文字符串；父进程解封后直接比较 String 的字节，不重排或归一化 View JSON。
    std::fs::write(
        std::env::var_os("MSIME_VIEW_BYTES_OUTPUT").unwrap(),
        serde_json::to_vec(&snapshots).unwrap(),
    )
    .unwrap();
}
