//! The input runtime lives in msime-engine-runtime and is re-exported here unchanged, so `msime_input_runtime::X` paths keep working. This crate keeps only the provider transport (`providers.rs`: the Unix socket providers and the online provider worker) and the measurement examples until it is deleted.

pub use msime_engine_runtime::*;

// The Unix socket providers below are the only consumers of these imports; `providers.rs` takes them through `use super::*`.
#[cfg(unix)]
use serde::Deserialize;
#[cfg(unix)]
use serde_json::{json, Value};
#[cfg(unix)]
use std::io::{Read, Write};
#[cfg(unix)]
use std::os::unix::net::UnixStream;
#[cfg(unix)]
use std::path::{Path, PathBuf};
#[cfg(unix)]
use std::sync::atomic::{AtomicBool, Ordering};
use std::sync::mpsc;
use std::sync::{Arc, Mutex};
use std::thread::{self, JoinHandle};

mod providers;

pub use providers::*;
