//! `events.watch` and `events.unwatch`: once a second, look at the shared preferences (and optionally the clipboard history) of a directory and emit an event when they change.
//!
//! The check is cheap: the file's modification time and length. Only when those move is the preferences document read for its revision, and `preferences.changed` is emitted only when the revision differs from the last one seen, so a rewrite of the same document stays quiet.

use super::events::events;
use super::{envelope_ok, invalid_params, register, Arg, Enc, Flags, Method, Origin, Request, U53};
use msime_client_core::preferences::PreferencesStore;
use serde::Deserialize;
use serde_json::{json, Value};
use std::collections::HashMap;
use std::path::{Path, PathBuf};
use std::sync::{Mutex, MutexGuard, OnceLock, PoisonError};
use std::time::{Duration, SystemTime};

const INTERVAL: Duration = Duration::from_secs(1);
const MAX_PATH_BYTES: usize = 16_384;

/// What the last look at a file found: its modification time and length, or nothing when it was not there.
type Stamp = Option<(SystemTime, u64)>;

fn stamp(path: &Path) -> Stamp {
    let metadata = std::fs::metadata(path).ok()?;
    Some((metadata.modified().ok()?, metadata.len()))
}

fn revision(directory: &Path) -> Option<u64> {
    PreferencesStore::new(directory)
        .load()
        .ok()
        .map(|snapshot| snapshot.revision)
}

#[derive(Clone)]
struct Watch {
    preferences_directory: PathBuf,
    preferences_stamp: Stamp,
    revision: Option<u64>,
    clipboard_directory: Option<PathBuf>,
    clipboard_stamp: Stamp,
}

impl Watch {
    fn new(preferences_directory: PathBuf, clipboard_directory: Option<PathBuf>) -> Watch {
        let preferences_stamp = stamp(&preferences_directory.join("preferences.json"));
        let revision = preferences_stamp.and_then(|_| revision(&preferences_directory));
        let clipboard_stamp = clipboard_directory
            .as_deref()
            .and_then(|directory| stamp(&directory.join("clipboard_history.json")));
        Watch {
            preferences_directory,
            preferences_stamp,
            revision,
            clipboard_directory,
            clipboard_stamp,
        }
    }

    /// Look once and emit what changed since the last look.
    fn check(&mut self) {
        let preferences_stamp = stamp(&self.preferences_directory.join("preferences.json"));
        if preferences_stamp != self.preferences_stamp {
            self.preferences_stamp = preferences_stamp;
            let revision = preferences_stamp.and_then(|_| revision(&self.preferences_directory));
            if let Some(current) = revision.filter(|&current| Some(current) != self.revision) {
                self.revision = Some(current);
                events().emit(
                    "preferences.changed",
                    None,
                    json!({
                        "directory": self.preferences_directory.to_string_lossy(),
                        "revision": current,
                    }),
                );
            }
        }
        if let Some(directory) = &self.clipboard_directory {
            let clipboard_stamp = stamp(&directory.join("clipboard_history.json"));
            if clipboard_stamp != self.clipboard_stamp {
                self.clipboard_stamp = clipboard_stamp;
                events().emit(
                    "clipboard_history.changed",
                    None,
                    json!({ "directory": directory.to_string_lossy() }),
                );
            }
        }
    }
}

struct Watches {
    next_id: u64,
    watches: HashMap<u64, Watch>,
    running: bool,
}

fn watches() -> MutexGuard<'static, Watches> {
    static WATCHES: OnceLock<Mutex<Watches>> = OnceLock::new();
    WATCHES
        .get_or_init(|| {
            Mutex::new(Watches {
                next_id: 1,
                watches: HashMap::new(),
                running: false,
            })
        })
        .lock()
        .unwrap_or_else(PoisonError::into_inner)
}

/// The watcher thread: runs while there is something to watch. Each round copies the watches out of the lock and looks at the files without it, since a look may stat a slow file system or wait for the preferences lock while reading the document; `events.watch` and `events.unwatch` never wait behind that. What a round found is written back only for watches still there.
fn run() {
    loop {
        std::thread::sleep(INTERVAL);
        let mut round: Vec<(u64, Watch)> = {
            let mut watches = watches();
            if watches.watches.is_empty() {
                watches.running = false;
                return;
            }
            watches
                .watches
                .iter()
                .map(|(&id, watch)| (id, watch.clone()))
                .collect()
        };
        for (_, watch) in &mut round {
            watch.check();
        }
        let mut watches = watches();
        for (id, checked) in round {
            if let Some(watch) = watches.watches.get_mut(&id) {
                *watch = checked;
            }
        }
    }
}

fn absolute_directory(value: &str) -> Option<PathBuf> {
    (value.len() <= MAX_PATH_BYTES && Path::new(value).is_absolute()).then(|| PathBuf::from(value))
}

#[derive(Deserialize)]
#[serde(deny_unknown_fields)]
struct WatchParams {
    preferences_directory: String,
    #[serde(default)]
    clipboard_directory: Option<String>,
}

/// `events.watch {preferences_directory, clipboard_directory?}` → `{watch}`.
fn watch(request: &Request<'_>) -> String {
    let params: WatchParams = match request.parse() {
        Ok(params) => params,
        Err(envelope) => return envelope,
    };
    let Some(preferences_directory) = absolute_directory(&params.preferences_directory) else {
        return invalid_params(request.method, "preferences_directory must be absolute");
    };
    let clipboard_directory = match params.clipboard_directory.as_deref() {
        None => None,
        Some(value) => match absolute_directory(value) {
            Some(directory) => Some(directory),
            None => {
                return invalid_params(request.method, "clipboard_directory must be absolute");
            }
        },
    };
    // The first look happens outside the lock: it may read the preferences document.
    let watch = Watch::new(preferences_directory, clipboard_directory);
    let mut watches = watches();
    let id = watches.next_id;
    watches.next_id += 1;
    watches.watches.insert(id, watch);
    if !watches.running {
        watches.running = true;
        std::thread::Builder::new()
            .name("msime-dispatch-watch".into())
            .spawn(run)
            .expect("spawn the dispatch watcher");
    }
    envelope_ok(json!({ "watch": id }))
}

#[derive(Deserialize)]
#[serde(deny_unknown_fields)]
struct UnwatchParams {
    watch: U53,
}

/// `events.unwatch {watch}` → null. Unwatching an id that is not watched is not an error.
fn unwatch(request: &Request<'_>) -> String {
    let params: UnwatchParams = match request.parse() {
        Ok(params) => params,
        Err(envelope) => return envelope,
    };
    watches().watches.remove(&params.watch.0);
    envelope_ok(Value::Null)
}

pub(crate) fn register_methods() {
    register(
        Method::new("events.watch", Origin::Builtin, Flags::NONE, watch).with_args(&[
            Arg::new("preferences_directory", Enc::Text),
            Arg::new("clipboard_directory", Enc::OptText),
        ]),
    );
    register(
        Method::new("events.unwatch", Origin::Builtin, Flags::NONE, unwatch)
            .with_args(&[Arg::new("watch", Enc::U64)]),
    );
}
