//! The Rust side of the cross-language lock test of the Go core (core/base/filelock/crosslang_test.go, design section 4.1): it takes and gives back the same file locks the Go port takes, and runs compare-and-swap writers on a preferences.json-shaped document, so that a Go test can check that the two languages exclude each other.
//!
//! The Go test starts this program and drives it over stdin, one command per line; every command is answered with one line on stdout.
//!
//! - `lock <mode> <opener> <path>` takes a lock and keeps it. `mode` is `exclusive` (waits), `try-exclusive`, `try-exclusive-grace` or `try-shared`; `opener` is `lock` (`file_lock::open_lock_file`, how `preferences.lock` is opened), `private` (`open_private_lock_file`) or `at` (`open_private_lock_file_at` below the opened parent directory). Answers `held` or `busy`.
//! - `release` drops every lock this program holds. Answers `released`.
//! - `cas <directory> <writer> <rounds>` commits `rounds` compare-and-swap updates to `<directory>/preferences.json` under `preferences.lock`, each adding one to `preferences.counters.<writer>`. Answers `done <conflicts> <revision>,<revision>,...` with the revision of every commit in order.
//! - `quit` exits.
//!
//! Any failure is answered `error <message>` and the program goes on reading commands.
use std::ffi::OsStr;
use std::io::{self, BufRead, Read, Write};
use std::path::Path;

use msime_client_base::file_lock::{self, ScopedFileLock};

const MAX_DOCUMENT_BYTES: u64 = 1 << 20;

fn main() {
    let stdin = io::stdin();
    let mut stdout = io::stdout();
    let mut held: Vec<ScopedFileLock> = Vec::new();
    writeln!(stdout, "ready {}", std::process::id()).expect("stdout");
    stdout.flush().expect("stdout");
    for line in stdin.lock().lines() {
        let line = line.expect("stdin");
        let words: Vec<&str> = line.split(' ').collect();
        let answer = match words.as_slice() {
            ["lock", mode, opener, path] => {
                lock(mode, opener, Path::new(path)).map(|lock| match lock {
                    Some(lock) => {
                        held.push(lock);
                        "held".to_owned()
                    }
                    None => "busy".to_owned(),
                })
            }
            ["release"] => {
                held.clear();
                Ok("released".to_owned())
            }
            ["cas", directory, writer, rounds] => rounds
                .parse::<u32>()
                .map_err(|error| io::Error::new(io::ErrorKind::InvalidInput, error))
                .and_then(|rounds| cas(Path::new(directory), writer, rounds)),
            ["quit"] => break,
            _ => Err(io::Error::new(
                io::ErrorKind::InvalidInput,
                format!("unknown command {line:?}"),
            )),
        };
        let answer = answer.unwrap_or_else(|error| format!("error {error}"));
        writeln!(stdout, "{answer}").expect("stdout");
        stdout.flush().expect("stdout");
    }
}

fn open(opener: &str, path: &Path) -> io::Result<std::fs::File> {
    match opener {
        "lock" => file_lock::open_lock_file(path),
        "private" => file_lock::open_private_lock_file(path),
        "at" => {
            let parent = path.parent().unwrap_or_else(|| Path::new("."));
            let name = path.file_name().ok_or_else(|| {
                io::Error::new(io::ErrorKind::InvalidInput, "lock path has no name")
            })?;
            file_lock::open_private_lock_file_at(&file_lock::open_private_directory(parent)?, name)
        }
        _ => Err(io::Error::new(
            io::ErrorKind::InvalidInput,
            format!("unknown opener {opener}"),
        )),
    }
}

fn lock(mode: &str, opener: &str, path: &Path) -> io::Result<Option<ScopedFileLock>> {
    let file = open(opener, path)?;
    match mode {
        "exclusive" => ScopedFileLock::exclusive(file).map(Some),
        "try-exclusive" => ScopedFileLock::try_exclusive(file),
        "try-exclusive-grace" => ScopedFileLock::try_exclusive_with_grace(file),
        "try-shared" => ScopedFileLock::try_shared(file),
        _ => Err(io::Error::new(
            io::ErrorKind::InvalidInput,
            format!("unknown mode {mode}"),
        )),
    }
}

/// Reads the document the way a settings page does before it saves: without the lock, relying on every writer replacing the file whole.
fn read_document(directory: &Path) -> io::Result<serde_json::Value> {
    let file = match file_lock::open_private_file_in(directory.join("preferences.json")) {
        Ok(file) => file,
        Err(error) if error.kind() == io::ErrorKind::NotFound => {
            return Ok(serde_json::json!({"format_version": 1, "revision": 0, "preferences": {}}));
        }
        Err(error) => return Err(error),
    };
    let mut bytes = Vec::new();
    file.take(MAX_DOCUMENT_BYTES + 1).read_to_end(&mut bytes)?;
    if bytes.len() as u64 > MAX_DOCUMENT_BYTES {
        return Err(io::Error::new(
            io::ErrorKind::InvalidData,
            "preferences document is too large",
        ));
    }
    serde_json::from_slice(&bytes)
        .map_err(|error| io::Error::new(io::ErrorKind::InvalidData, error))
}

fn revision(document: &serde_json::Value) -> io::Result<u64> {
    document["revision"]
        .as_u64()
        .ok_or_else(|| io::Error::new(io::ErrorKind::InvalidData, "document has no revision"))
}

/// The compare-and-swap of `Preferences::save`: read the revision, take `preferences.lock`, read again, and write revision + 1 only if nobody committed in between; otherwise count a conflict and start over.
fn cas(directory: &Path, writer: &str, rounds: u32) -> io::Result<String> {
    let mut conflicts = 0u32;
    let mut committed = Vec::with_capacity(rounds as usize);
    while committed.len() < rounds as usize {
        let expected = revision(&read_document(directory)?)?;
        let _lock = ScopedFileLock::exclusive(file_lock::open_lock_file(
            directory.join("preferences.lock"),
        )?)?;
        let mut document = read_document(directory)?;
        let current = revision(&document)?;
        if current != expected {
            conflicts += 1;
            continue;
        }
        let next = current + 1;
        document["revision"] = next.into();
        let counters = &mut document["preferences"]["counters"];
        if counters.is_null() {
            *counters = serde_json::json!({});
        }
        let count = counters[writer].as_u64().unwrap_or(0);
        counters[writer] = (count + 1).into();
        let bytes = serde_json::to_vec_pretty(&document)
            .map_err(|error| io::Error::new(io::ErrorKind::InvalidData, error))?;
        file_lock::write_private_file_at(
            &file_lock::open_private_directory(directory)?,
            OsStr::new("preferences.json"),
            &bytes,
        )?;
        committed.push(next.to_string());
    }
    Ok(format!("done {conflicts} {}", committed.join(",")))
}
