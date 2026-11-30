//! Generic dispatch over the C ABI (wire protocol v1): one entry point, `msime_client_call(method, params)`, in place of a hand-written binding per export.
//!
//! A method is looked up by name. Names without a dot are the C exports with the `msime_client_` prefix removed, decoded by the per-export rows in `table.rs`; dotted names are adapted methods (`dispatch.describe`, `events.*`, `job.*`, `host.*`) or extension methods that host-api itself or the desktop settings host registers. Long calls run as jobs on a fixed worker pool, their progress and every other notification reach the caller through `events.poll`, and Rust can call back into the caller through `host_call`.
//!
//! Every answer is an envelope: `{"ok":true,"value":V}` or `{"ok":false,"error":"<code>", ...extra}`. Errors the dispatcher raises itself carry the `dispatch_` prefix so they never collide with the codes of the function being called.

mod builtin;
#[cfg(feature = "dispatch-test")]
mod debug;
mod events;
mod ext;
mod host_rpc;
mod jobs;
#[cfg(test)]
mod parity;
mod table;
#[cfg(test)]
mod tests;
mod watch;

pub use events::emit_event;
pub use ext::dictionary::{
    dictionary_settings_announcing, dictionary_sync_announcing, DICTIONARY_SETTINGS_ARGS,
    DICTIONARY_SYNC_ARGS,
};
pub use ext::support::set_release_date;
pub use host_rpc::{host_call, host_serves, HostCallError, DEFAULT_HOST_CALL_TIMEOUT};
pub use jobs::JobCtx;

use serde::de::DeserializeOwned;
use serde::{Deserialize, Deserializer};
use serde_json::{json, Map, Value};
use std::collections::HashMap;
use std::ffi::{c_char, CString};
use std::panic::{catch_unwind, AssertUnwindSafe};
use std::sync::{Arc, Once, OnceLock, PoisonError, RwLock};

/// Version of the wire protocol `dispatch.describe` reports.
pub const DISPATCH_VERSION: u32 = 1;

/// Longest method name the dispatcher accepts, in bytes.
pub const MAX_METHOD_NAME_BYTES: usize = 128;

/// Largest integer a JSON number carries exactly through every caller (a Go `float64` included): 2^53 - 1.
pub const MAX_U53: u64 = (1 << 53) - 1;

/// Where a method comes from. When two registrations share a name the higher origin wins, whatever order they were registered in: `SettingsHost` over `HostApiExt` over `Builtin`.
#[derive(Clone, Copy, Debug, PartialEq, Eq, PartialOrd, Ord, Hash)]
pub enum Origin {
    /// A C export of this crate, or one of the dispatcher's own adapted methods.
    Builtin,
    /// An extension method host-api registers under `dispatch/ext`.
    HostApiExt,
    /// A method the desktop settings host (`msime-settings-host`) registers.
    SettingsHost,
}

/// What a method allows. Combine with `|`.
#[derive(Clone, Copy, Debug, Default, PartialEq, Eq)]
pub struct Flags(u8);

impl Flags {
    pub const NONE: Flags = Flags(0);
    /// Only runs as a job: a synchronous call is refused with `dispatch_requires_job`.
    pub const JOB_REQUIRED: Flags = Flags(1);
    /// May run either synchronously or as a job.
    pub const JOB_ALLOWED: Flags = Flags(1 << 1);
    /// The handler watches `JobCtx::is_cancelled` and stops early, so `job.cancel` really cancels it.
    pub const CANCELLABLE: Flags = Flags(1 << 2);
    /// Accepts `{session_store: id}` in place of `{directory}` (`msime_client.h`, the session store section).
    pub const ACCEPTS_STORE: Flags = Flags(1 << 3);
    /// May write the shared preferences document.
    pub const WRITES_PREFERENCES: Flags = Flags(1 << 4);

    pub const fn contains(self, other: Flags) -> bool {
        self.0 & other.0 == other.0
    }

    pub const fn union(self, other: Flags) -> Flags {
        Flags(self.0 | other.0)
    }
}

impl std::ops::BitOr for Flags {
    type Output = Flags;

    fn bitor(self, other: Flags) -> Flags {
        self.union(other)
    }
}

/// How a method's params are laid out, as `dispatch.describe` reports it.
#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub enum Shape {
    /// No params: `null` (or an empty object).
    Void,
    /// One buffer: the params are the argument itself.
    Buf,
    /// Several arguments: the params are an object keyed by argument name, and an unknown key is an error.
    Multi,
}

impl Shape {
    pub const fn as_str(self) -> &'static str {
        match self {
            Shape::Void => "void",
            Shape::Buf => "buf",
            Shape::Multi => "multi",
        }
    }
}

/// How one argument is encoded in the params, as `dispatch.describe` reports it.
#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub enum Enc {
    /// Any JSON value.
    Json,
    /// A JSON string, passed on as its UTF-8 bytes.
    Text,
    /// A JSON string, or `null` for no buffer at all.
    OptText,
    /// A non-negative integer no larger than 2^53 - 1 (narrower native widths are range-checked against their own maximum).
    U64,
    /// A signed integer within the native width of the argument.
    I32,
    /// A JSON boolean.
    Bool,
}

impl Enc {
    pub const fn as_str(self) -> &'static str {
        match self {
            Enc::Json => "json",
            Enc::Text => "text",
            Enc::OptText => "opt_text",
            Enc::U64 => "u64",
            Enc::I32 => "i32",
            Enc::Bool => "bool",
        }
    }
}

/// One named argument of a method, as `dispatch.describe` reports it.
#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub struct Arg {
    pub name: &'static str,
    pub enc: Enc,
}

impl Arg {
    pub const fn new(name: &'static str, enc: Enc) -> Arg {
        Arg { name, enc }
    }
}

/// One call of a method.
pub struct Request<'a> {
    /// The name the method was called by.
    pub method: &'a str,
    /// The params as UTF-8 JSON; never empty (an empty buffer arrives as `null`).
    pub params: &'a [u8],
    /// Present when the call runs as a job.
    pub job: Option<&'a JobCtx>,
}

impl Request<'_> {
    /// Deserialize the params, or the `dispatch_invalid_params` envelope to answer with when they do not fit.
    pub fn parse<T: DeserializeOwned>(&self) -> Result<T, String> {
        serde_json::from_slice(self.params)
            .map_err(|error| invalid_params(self.method, &error.to_string()))
    }
}

/// The work a method does: params in, envelope out.
pub type Handler = Arc<dyn Fn(&Request<'_>) -> String + Send + Sync>;

/// Turns the params a job was started with into the call that cancels it, or `None` when this particular job cannot be cancelled that way.
pub type CancelFn = fn(&Value) -> Option<CancelAction>;

/// A rule over a call's params, for the cases a static flag cannot decide (`account`'s operation).
pub type ParamsRule = fn(&Value) -> bool;

/// Runs after a method's handler with the envelope it produced and returns the envelope to answer with.
pub type PostHook = fn(&Request<'_>, String) -> String;

/// The call `job.cancel` makes for a running job: a method, its params, and what its answer says about whether the job will stop.
#[derive(Clone, Debug, PartialEq)]
pub struct CancelAction {
    pub method: &'static str,
    pub params: Value,
    pub ack: CancelAck,
}

/// What a cancel call's answer tells `job.cancel`. A job is marked running before its export has registered the work the cancel call looks for, so a cancel can arrive in between; each kind says how that window is covered and so how far the answer can be trusted.
#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub enum CancelAck {
    /// The target remembers an id it has not seen yet and cancels that work as soon as it starts (`account_chat_cancel`, `ai_skin_cancel`), so any `ok` answer means the job stops, whether its value says something was running or not.
    Remembered,
    /// The export reports progress right after it registers the work and lets its progress callback cancel it, and the dispatcher's callback repeats the cancel there once the job is flagged (`resource_pack_cancel`, `voice_local_model_cancel`). A cancel that arrives first is therefore not lost, and any `ok` answer means the job stops.
    Repeated,
    /// The target forgets an id it has not registered yet and cannot say whether it stopped anything (`local_translation_cancel`, `account` `google_cancel`). `job.cancel` repeats the call until the job ends, for a bounded time, and reports it cancelled only when it saw it end.
    Unconfirmed,
}

/// A registered method.
#[derive(Clone)]
pub struct Method {
    pub name: String,
    pub origin: Origin,
    pub flags: Flags,
    pub handler: Handler,
    pub cancel: Option<CancelFn>,
    shape: Shape,
    args: Vec<Arg>,
    ret: &'static str,
    cancel_target: Option<&'static str>,
    job_rule: Option<ParamsRule>,
    writes_rule: Option<ParamsRule>,
    request_id: bool,
}

impl Method {
    /// A method whose params are one JSON value, answered with an envelope.
    pub fn new(
        name: impl Into<String>,
        origin: Origin,
        flags: Flags,
        handler: impl Fn(&Request<'_>) -> String + Send + Sync + 'static,
    ) -> Method {
        Method {
            name: name.into(),
            origin,
            flags,
            handler: Arc::new(handler),
            cancel: None,
            shape: Shape::Buf,
            args: vec![Arg::new("params", Enc::Json)],
            ret: "envelope",
            cancel_target: None,
            job_rule: None,
            writes_rule: None,
            request_id: false,
        }
    }

    /// Describe the params as an object with these keys.
    pub fn with_args(mut self, args: &[Arg]) -> Method {
        self.shape = Shape::Multi;
        self.args = args.to_vec();
        self
    }

    /// Describe the method as taking no params.
    pub fn without_params(mut self) -> Method {
        self.shape = Shape::Void;
        self.args = Vec::new();
        self
    }

    /// Cancel a running job of this method by calling `target` with what `cancel` derives from the job's params.
    pub fn with_cancel(mut self, target: &'static str, cancel: CancelFn) -> Method {
        self.cancel = Some(cancel);
        self.cancel_target = Some(target);
        self
    }

    /// Refuse a synchronous call whose params satisfy `rule`, as if the method were `JOB_REQUIRED` for those params only.
    pub fn with_job_rule(mut self, rule: ParamsRule) -> Method {
        self.job_rule = Some(rule);
        self
    }

    /// Narrow `WRITES_PREFERENCES` to the calls whose params satisfy `rule`.
    pub fn with_writes_rule(mut self, rule: ParamsRule) -> Method {
        self.writes_rule = Some(rule);
        self
    }

    /// `job.start` fills a missing `request_id` in the params with the caller's or `job-<n>`.
    pub fn with_request_id(mut self) -> Method {
        self.request_id = true;
        self
    }

    fn job_mode(&self) -> &'static str {
        if self.flags.contains(Flags::JOB_REQUIRED) {
            "required"
        } else if self.flags.contains(Flags::JOB_ALLOWED) || self.job_rule.is_some() {
            "allowed"
        } else {
            "never"
        }
    }

    fn runs_as_job(&self) -> bool {
        self.job_mode() != "never"
    }

    fn requires_job(&self, params: &[u8]) -> bool {
        self.flags.contains(Flags::JOB_REQUIRED)
            || self.job_rule.is_some_and(|rule| {
                serde_json::from_slice::<Value>(params).is_ok_and(|params| rule(&params))
            })
    }

    fn describe(&self) -> Value {
        let cancel = self.cancel_target.or_else(|| {
            self.flags
                .contains(Flags::CANCELLABLE)
                .then_some("cooperative")
        });
        json!({
            "name": self.name,
            "shape": self.shape.as_str(),
            "args": match self.shape {
                Shape::Void => Value::Null,
                Shape::Buf | Shape::Multi => Value::Array(
                    self.args
                        .iter()
                        .map(|arg| json!({"name": arg.name, "enc": arg.enc.as_str()}))
                        .collect(),
                ),
            },
            "ret": self.ret,
            "job": self.job_mode(),
            "cancel": cancel,
            "store": self.flags.contains(Flags::ACCEPTS_STORE),
            "writes_preferences": self.flags.contains(Flags::WRITES_PREFERENCES),
        })
    }
}

/// An integer no larger than 2^53 - 1; anything larger is refused while deserializing, because a JSON number past it does not survive every caller.
#[derive(Clone, Copy, Debug, Default, PartialEq, Eq, PartialOrd, Ord, Hash)]
pub struct U53(pub u64);

impl<'de> Deserialize<'de> for U53 {
    fn deserialize<D: Deserializer<'de>>(deserializer: D) -> Result<U53, D::Error> {
        let value = u64::deserialize(deserializer)?;
        if value > MAX_U53 {
            return Err(serde::de::Error::custom("integer exceeds 2^53-1"));
        }
        Ok(U53(value))
    }
}

/// `{"ok":true,"value":value}`.
pub fn envelope_ok(value: Value) -> String {
    let mut envelope = Map::new();
    envelope.insert("ok".into(), Value::Bool(true));
    envelope.insert("value".into(), value);
    Value::Object(envelope).to_string()
}

/// `{"ok":false,"error":code}` with the members of `extra` (an object; anything else adds nothing) beside it. `extra` cannot replace `ok` or `error`.
pub fn envelope_err(code: &str, extra: Value) -> String {
    let mut envelope = Map::new();
    if let Value::Object(extra) = extra {
        envelope.extend(extra);
    }
    envelope.insert("ok".into(), Value::Bool(false));
    envelope.insert("error".into(), Value::String(code.to_owned()));
    Value::Object(envelope).to_string()
}

/// The `dispatch_invalid_params` envelope for `method`.
pub fn invalid_params(method: &str, detail: &str) -> String {
    envelope_err(
        "dispatch_invalid_params",
        json!({"method": method, "detail": detail}),
    )
}

/// Run `f`, answering a panic the way every export does (`response` in lib.rs): `{"ok":false,"error":"internal runtime failure"}`.
pub fn catch(f: impl FnOnce() -> String) -> String {
    catch_unwind(AssertUnwindSafe(f))
        .unwrap_or_else(|_| envelope_err("internal runtime failure", Value::Null))
}

struct Registry {
    methods: HashMap<String, Arc<Method>>,
    hooks: HashMap<String, Vec<PostHook>>,
}

fn registry() -> &'static RwLock<Registry> {
    static REGISTRY: OnceLock<RwLock<Registry>> = OnceLock::new();
    REGISTRY.get_or_init(|| {
        RwLock::new(Registry {
            methods: HashMap::new(),
            hooks: HashMap::new(),
        })
    })
}

/// Two registrations of one name at the same origin is a programming error; test and debug builds stop on it, a release build keeps the first.
fn duplicate_registration(name: &str) {
    if cfg!(any(test, feature = "dispatch-test", debug_assertions)) {
        panic!("dispatch method {name} registered twice at the same origin");
    }
}

/// Register a method. A method already registered under the same name stays when its origin is higher, and is replaced when it is lower.
pub fn register(method: Method) {
    if !valid_method_name(&method.name) {
        if cfg!(any(test, feature = "dispatch-test", debug_assertions)) {
            panic!("invalid dispatch method name {:?}", method.name);
        }
        return;
    }
    let mut registry = registry().write().unwrap_or_else(PoisonError::into_inner);
    match registry.methods.get(&method.name) {
        Some(existing) if existing.origin > method.origin => {}
        Some(existing) if existing.origin == method.origin => {
            let name = method.name.clone();
            drop(registry);
            duplicate_registration(&name);
        }
        _ => {
            registry
                .methods
                .insert(method.name.clone(), Arc::new(method));
        }
    }
}

/// Run `hook` after every call of `method` (synchronous or as a job), in registration order, with the envelope the call produced.
pub fn add_post_hook(method: &str, hook: PostHook) {
    registry()
        .write()
        .unwrap_or_else(PoisonError::into_inner)
        .hooks
        .entry(method.to_owned())
        .or_default()
        .push(hook);
}

fn lookup(name: &str) -> Option<Arc<Method>> {
    registry()
        .read()
        .unwrap_or_else(PoisonError::into_inner)
        .methods
        .get(name)
        .cloned()
}

fn hooks(name: &str) -> Vec<PostHook> {
    registry()
        .read()
        .unwrap_or_else(PoisonError::into_inner)
        .hooks
        .get(name)
        .cloned()
        .unwrap_or_default()
}

/// Register the built-in, adapted, debug and extension methods, once per process. Runs on the first `msime_client_call`; the desktop settings host runs it from its init.
pub fn ensure_initialized() {
    static INIT: Once = Once::new();
    INIT.call_once(|| {
        table::register_builtins();
        register_adapted();
        jobs::register_methods();
        events::register_methods();
        watch::register_methods();
        host_rpc::register_methods();
        #[cfg(feature = "dispatch-test")]
        debug::register_methods();
        ext::register_all();
    });
}

struct HostIdentity {
    settings_host: Option<u32>,
    platform: Option<String>,
}

fn host_identity() -> &'static RwLock<HostIdentity> {
    static IDENTITY: OnceLock<RwLock<HostIdentity>> = OnceLock::new();
    IDENTITY.get_or_init(|| {
        RwLock::new(HostIdentity {
            settings_host: None,
            platform: None,
        })
    })
}

/// Called by the desktop settings host from its init: `dispatch.describe` then reports `settings_host` as `version` and `platform` as the platform the host was started for.
pub fn set_settings_host(version: u32, platform: &str) {
    let mut identity = host_identity()
        .write()
        .unwrap_or_else(PoisonError::into_inner);
    identity.settings_host = Some(version);
    identity.platform = Some(platform.to_owned());
}

/// The platform this library was compiled for, in `HostPlatform` spelling.
fn compiled_platform() -> &'static str {
    if cfg!(target_os = "macos") {
        "macos"
    } else if cfg!(target_os = "windows") {
        "windows"
    } else if cfg!(target_os = "ios") {
        "ios"
    } else if cfg!(target_os = "android") {
        "android"
    } else if cfg!(target_env = "ohos") {
        "harmony"
    } else {
        "linux"
    }
}

/// Whether a call of `method` with `params` may write the shared preferences: the method's `WRITES_PREFERENCES`, narrowed by its rule (`account` writes only for `preferences_apply`).
pub fn writes_preferences(method: &str, params: &[u8]) -> bool {
    ensure_initialized();
    lookup(method).is_some_and(|method| {
        method.flags.contains(Flags::WRITES_PREFERENCES)
            && method.writes_rule.is_none_or(|rule| {
                serde_json::from_slice::<Value>(params).is_ok_and(|params| rule(&params))
            })
    })
}

/// `^[a-z][a-z0-9_]*(\.[a-z][a-z0-9_]*)?$`, at most 128 bytes.
fn valid_method_name(name: &str) -> bool {
    fn segment(segment: &str) -> bool {
        let mut bytes = segment.bytes();
        bytes.next().is_some_and(|first| first.is_ascii_lowercase())
            && bytes.all(|byte| byte.is_ascii_lowercase() || byte.is_ascii_digit() || byte == b'_')
    }
    if name.len() > MAX_METHOD_NAME_BYTES {
        return false;
    }
    match name.split_once('.') {
        Some((head, tail)) => segment(head) && segment(tail),
        None => segment(name),
    }
}

/// Params a method without arguments accepts: `null`, or an empty object for callers that always send one.
fn takes_no_params(params: &[u8]) -> bool {
    match serde_json::from_slice::<Value>(params) {
        Ok(Value::Null) => true,
        Ok(Value::Object(object)) => object.is_empty(),
        _ => false,
    }
}

fn unknown_method(name: &str) -> String {
    envelope_err("dispatch_unknown_method", json!({"method": name}))
}

/// The answer for a name nothing is registered under: excluded exports say so, anything else is unknown.
fn missing_method(name: &str) -> String {
    if table::is_excluded(name) {
        envelope_err("dispatch_excluded", json!({"method": name}))
    } else {
        unknown_method(name)
    }
}

/// A registered method by name, or the envelope that says why there is none.
fn resolve(name: &str) -> Result<Arc<Method>, String> {
    if !valid_method_name(name) {
        return Err(unknown_method(name));
    }
    lookup(name).ok_or_else(|| missing_method(name))
}

/// Run a method's handler and then its post hooks.
fn execute(method: &Method, params: &[u8], job: Option<&JobCtx>) -> String {
    let request = Request {
        method: &method.name,
        params,
        job,
    };
    let mut envelope = catch(|| (method.handler)(&request));
    for hook in hooks(&method.name) {
        envelope = catch(|| hook(&request, envelope));
    }
    envelope
}

/// Call a method synchronously, the way `msime_client_call` does, without crossing the C boundary. An empty `params` is `null`.
pub fn call(method: &str, params: &[u8]) -> String {
    ensure_initialized();
    catch(|| {
        let params: &[u8] = if params.is_empty() { b"null" } else { params };
        let method = match resolve(method) {
            Ok(method) => method,
            Err(envelope) => return envelope,
        };
        if method.requires_job(params) {
            return envelope_err("dispatch_requires_job", json!({"method": method.name}));
        }
        execute(&method, params, None)
    })
}

fn register_adapted() {
    register(
        Method::new("dispatch.describe", Origin::Builtin, Flags::NONE, describe).without_params(),
    );
}

/// `dispatch.describe`: the ABI and protocol versions and every method compiled into this target.
fn describe(request: &Request<'_>) -> String {
    if !takes_no_params(request.params) {
        return invalid_params(request.method, "describe takes no params");
    }
    let mut methods: Vec<Value> = registry()
        .read()
        .unwrap_or_else(PoisonError::into_inner)
        .methods
        .values()
        .map(|method| method.describe())
        .collect();
    methods.sort_by(|a, b| a["name"].as_str().cmp(&b["name"].as_str()));
    let identity = host_identity()
        .read()
        .unwrap_or_else(PoisonError::into_inner);
    envelope_ok(json!({
        "abi": crate::ffi::host::msime_client_abi_version(),
        "dispatch": DISPATCH_VERSION,
        "settings_host": identity.settings_host,
        "platform": identity.platform.as_deref().unwrap_or(compiled_platform()),
        "methods": methods,
    }))
}

/// Generic dispatch: call `method` (UTF-8, `^[a-z][a-z0-9_]*(\.[a-z][a-z0-9_]*)?$`, at most 128 bytes) with `params` (UTF-8 JSON; a zero length is `null`). Returns an envelope the caller frees with `msime_client_string_free`. Any thread; never the UI thread, since a method may block.
///
/// # Safety
/// `method` points to `method_length` readable bytes. `params` points to `params_length` readable bytes, or is null with a zero length.
#[no_mangle]
pub unsafe extern "C" fn msime_client_call(
    method: *const u8,
    method_length: usize,
    params: *const u8,
    params_length: usize,
) -> *mut c_char {
    let envelope = catch(|| {
        if method.is_null() || method_length == 0 {
            return unknown_method("");
        }
        // SAFETY: guaranteed by the documented caller contract; null was rejected above.
        let method_bytes = unsafe { std::slice::from_raw_parts(method, method_length) };
        let Ok(name) = std::str::from_utf8(method_bytes) else {
            let shown =
                String::from_utf8_lossy(&method_bytes[..method_length.min(MAX_METHOD_NAME_BYTES)])
                    .into_owned();
            return unknown_method(&shown);
        };
        if params.is_null() && params_length != 0 {
            return invalid_params(name, "params pointer is null");
        }
        let params: &[u8] = if params_length == 0 {
            &[]
        } else {
            // SAFETY: guaranteed by the documented caller contract; null was rejected above.
            unsafe { std::slice::from_raw_parts(params, params_length) }
        };
        call(name, params)
    });
    // JSON escapes embedded NUL bytes; an envelope passed through verbatim from an export is JSON too.
    CString::new(envelope)
        .unwrap_or_else(|_| {
            CString::new(envelope_err("internal runtime failure", Value::Null))
                .expect("JSON contains no NUL")
        })
        .into_raw()
}
