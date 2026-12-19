//! Development bootstrap for the reviewed desktop dictionary release.
//! Does not activate a generation or modify an installed input method.
use msime_client_core::resources::{ResourceSet, ResourceStore};
use std::fs::File;
use std::io::{self, Read, Seek};
use std::time::{Duration, Instant};

/// 每个文件最多下载几次。CI 的 runner 偶尔连不上 GitHub 或下到一半断开，一次失败不该让整次构建作废。等待的节奏与 `scripts/download_retry.py` 相同：2 秒起每次翻倍，单次最多 60 秒。
const ATTEMPTS: u32 = 8;
const MAX_DELAY: Duration = Duration::from_secs(60);
/// 从第一次请求算起，下一次重试会晚于这个时长才开始时就放弃，免得每次都挂到超时把作业拖得太久。
const RETRY_BUDGET: Duration = Duration::from_secs(600);

enum DownloadError {
    /// 连不上、超时、中途断开，或者服务器暂时答不了（5xx、408、429），值得再试。
    Transient(reqwest::Error),
    /// 地址不对、没有权限或本地写不进去，再试也一样。
    Permanent(Box<dyn std::error::Error + Send + Sync>),
}

/// 把 `url` 整个下到一个匿名临时文件。下完再交给 `ResourceStore`，中途断开时才能从头重试；长度和 SHA-256 仍由它核对。
fn download(client: &reqwest::blocking::Client, url: &str) -> Result<File, DownloadError> {
    let mut response = client.get(url).send().map_err(DownloadError::Transient)?;
    let status = response.status();
    if let Err(error) = response.error_for_status_ref() {
        return Err(
            if status.is_server_error()
                || matches!(
                    status,
                    reqwest::StatusCode::REQUEST_TIMEOUT | reqwest::StatusCode::TOO_MANY_REQUESTS
                )
            {
                DownloadError::Transient(error)
            } else {
                DownloadError::Permanent(error.into())
            },
        );
    }
    let mut file = tempfile::tempfile().map_err(|error| DownloadError::Permanent(error.into()))?;
    response
        .copy_to(&mut file)
        .map_err(DownloadError::Transient)?;
    file.rewind()
        .map_err(|error| DownloadError::Permanent(error.into()))?;
    Ok(file)
}

fn download_with_retries(client: &reqwest::blocking::Client, url: &str) -> io::Result<File> {
    let started = Instant::now();
    for attempt in 1.. {
        let error = match download(client, url) {
            Ok(file) => return Ok(file),
            Err(DownloadError::Permanent(error)) => return Err(io::Error::other(error)),
            Err(DownloadError::Transient(error)) => error,
        };
        let wait = Duration::from_secs(1 << attempt).min(MAX_DELAY);
        if attempt >= ATTEMPTS || started.elapsed() + wait > RETRY_BUDGET {
            return Err(io::Error::other(error));
        }
        eprintln!("Attempt {attempt} of {ATTEMPTS} failed, retrying in {wait:?}: {error}");
        std::thread::sleep(wait);
    }
    unreachable!("the last attempt returns")
}

fn main() -> Result<(), Box<dyn std::error::Error>> {
    let root = std::env::args_os()
        .nth(1)
        .ok_or("usage: install_resources <resource-cache-directory>")?;
    let specification: ResourceSet = serde_json::from_str(include_str!(
        "../../../resources/desktop-dictionary.lock.json"
    ))?;
    let client = reqwest::blocking::Client::builder()
        .https_only(true)
        .connect_timeout(Duration::from_secs(15))
        .timeout(Duration::from_secs(300))
        .build()?;
    let destination = ResourceStore::new(root).install(&specification, |artifact| {
        eprintln!("Verifying {}", artifact.name);
        Ok(Box::new(download_with_retries(&client, &artifact.url)?) as Box<dyn Read>)
    })?;
    println!("{}", destination.display());
    Ok(())
}
