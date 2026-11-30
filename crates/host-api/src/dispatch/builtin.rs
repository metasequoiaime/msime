//! Calling a C export from a table row: decode the params into the export's arguments, call it, and turn what it returns into an envelope.

use super::jobs::JobCtx;
use super::table::{Ret, Row};
use super::{envelope_err, envelope_ok, invalid_params, takes_no_params, Enc, Shape, MAX_U53};
use serde_json::{json, Value};
use std::ffi::{c_char, c_void, CStr};
use std::panic::{catch_unwind, AssertUnwindSafe};

/// How one argument of an export is decoded. Several native widths share one wire encoding (`Enc`), each checked against its own range.
#[derive(Clone, Copy, Debug, PartialEq, Eq)]
pub(crate) enum Kind {
    /// Any JSON value: forwarded as the params bytes in the `buf` shape, re-serialized compactly in `multi`.
    Json,
    /// A JSON string, forwarded as its UTF-8.
    Text,
    /// A JSON string that must not be empty: the cancel exports read an empty id as "cancel everything".
    NonEmptyText,
    /// A JSON string, or `null` (or an absent key) for a null pointer and zero length.
    OptText,
    U64,
    U32,
    U8,
    Usize,
    I8,
    Bool,
}

impl Kind {
    pub(crate) const fn enc(self) -> Enc {
        match self {
            Kind::Json => Enc::Json,
            Kind::Text | Kind::NonEmptyText => Enc::Text,
            Kind::OptText => Enc::OptText,
            Kind::U64 | Kind::U32 | Kind::U8 | Kind::Usize => Enc::U64,
            Kind::I8 => Enc::I32,
            Kind::Bool => Enc::Bool,
        }
    }

    const fn unsigned_max(self) -> u64 {
        match self {
            Kind::U32 => u32::MAX as u64,
            Kind::U8 => u8::MAX as u64,
            Kind::Usize if (usize::MAX as u64) < MAX_U53 => usize::MAX as u64,
            _ => MAX_U53,
        }
    }
}

/// What a row's call produced.
pub(crate) enum Raw {
    /// An envelope from `response()`, passed through verbatim; null (a Unix provider with nothing to answer) is `value: null`.
    Envelope(*mut c_char),
    /// A bare string (the Chinese conversions); null means the input was invalid.
    Text(*mut c_char),
    /// A count where -1 means the request was invalid (`typing_statistics_enabled`, `vocabulary_due_count`).
    Count(i32),
    /// Nothing (the cancel exports).
    Void,
}

impl Raw {
    fn ret(&self) -> Ret {
        match self {
            Raw::Envelope(_) => Ret::Envelope,
            Raw::Text(_) => Ret::Text,
            Raw::Count(_) => Ret::I32,
            Raw::Void => Ret::Void,
        }
    }

    pub(crate) fn into_envelope(self) -> String {
        match self {
            Raw::Envelope(pointer) => match take_string(pointer) {
                Some(envelope) => envelope,
                None => envelope_ok(Value::Null),
            },
            Raw::Text(pointer) => match take_string(pointer) {
                Some(text) => envelope_ok(Value::String(text)),
                None => envelope_err("invalid", Value::Null),
            },
            Raw::Count(-1) => envelope_err("invalid", Value::Null),
            Raw::Count(count) => envelope_ok(json!(count)),
            Raw::Void => envelope_ok(Value::Null),
        }
    }
}

/// Copy a string an export returned and release it with `msime_client_string_free`.
fn take_string(pointer: *mut c_char) -> Option<String> {
    if pointer.is_null() {
        return None;
    }
    // SAFETY: a non-null result of an export is a NUL-terminated string this crate allocated.
    let text = unsafe { CStr::from_ptr(pointer) }
        .to_string_lossy()
        .into_owned();
    // SAFETY: the pointer came from this library and is released exactly once, here.
    unsafe { crate::ffi::lifecycle::msime_client_string_free(pointer) };
    Some(text)
}

enum Decoded {
    Bytes(Vec<u8>),
    Null,
    Unsigned(u64),
    Signed(i64),
    Bool(bool),
}

/// The decoded arguments of one call, by position.
pub(crate) struct Args(Vec<Decoded>);

impl Args {
    /// The buffer's pointer: null for an absent `opt_text`.
    pub(crate) fn ptr(&self, index: usize) -> *const u8 {
        match &self.0[index] {
            Decoded::Bytes(bytes) => bytes.as_ptr(),
            _ => std::ptr::null(),
        }
    }

    /// The buffer's length in bytes: 0 for an absent `opt_text`.
    pub(crate) fn size(&self, index: usize) -> usize {
        match &self.0[index] {
            Decoded::Bytes(bytes) => bytes.len(),
            _ => 0,
        }
    }

    fn unsigned(&self, index: usize) -> u64 {
        match self.0[index] {
            Decoded::Unsigned(value) => value,
            _ => 0,
        }
    }

    pub(crate) fn u64(&self, index: usize) -> u64 {
        self.unsigned(index)
    }

    pub(crate) fn u32(&self, index: usize) -> u32 {
        u32::try_from(self.unsigned(index)).unwrap_or(u32::MAX)
    }

    pub(crate) fn u8(&self, index: usize) -> u8 {
        u8::try_from(self.unsigned(index)).unwrap_or(u8::MAX)
    }

    pub(crate) fn usize(&self, index: usize) -> usize {
        usize::try_from(self.unsigned(index)).unwrap_or(usize::MAX)
    }

    pub(crate) fn i8(&self, index: usize) -> i8 {
        match self.0[index] {
            Decoded::Signed(value) => i8::try_from(value).unwrap_or(i8::MAX),
            _ => 0,
        }
    }

    pub(crate) fn bool(&self, index: usize) -> bool {
        matches!(self.0[index], Decoded::Bool(true))
    }
}

fn decode_text(value: &Value, kind: Kind, name: &str) -> Result<Decoded, String> {
    match (value, kind) {
        (Value::Null, Kind::OptText) => Ok(Decoded::Null),
        (Value::String(text), Kind::NonEmptyText) if text.is_empty() => {
            Err(format!("{name} must not be empty"))
        }
        (Value::String(text), _) => Ok(Decoded::Bytes(text.as_bytes().to_vec())),
        _ => Err(format!("{name} must be a string")),
    }
}

fn decode_value(value: &Value, kind: Kind, name: &str) -> Result<Decoded, String> {
    match kind {
        Kind::Json => serde_json::to_vec(value)
            .map(Decoded::Bytes)
            .map_err(|error| error.to_string()),
        Kind::Text | Kind::NonEmptyText | Kind::OptText => decode_text(value, kind, name),
        Kind::U64 | Kind::U32 | Kind::U8 | Kind::Usize => match value.as_u64() {
            Some(number) if number <= kind.unsigned_max() => Ok(Decoded::Unsigned(number)),
            _ => Err(format!(
                "{name} must be an integer from 0 to {}",
                kind.unsigned_max()
            )),
        },
        Kind::I8 => match value.as_i64() {
            Some(number) if i8::try_from(number).is_ok() => Ok(Decoded::Signed(number)),
            _ => Err(format!("{name} must be an integer from -128 to 127")),
        },
        Kind::Bool => value
            .as_bool()
            .map(Decoded::Bool)
            .ok_or_else(|| format!("{name} must be a boolean")),
    }
}

/// Decode `params` (never empty) for an export with this shape and these arguments; the error is the detail of `dispatch_invalid_params`.
pub(crate) fn decode(
    shape: Shape,
    args: &[(&'static str, Kind)],
    params: &[u8],
) -> Result<Args, String> {
    match shape {
        Shape::Void => {
            if takes_no_params(params) {
                Ok(Args(Vec::new()))
            } else {
                Err("this method takes no params".into())
            }
        }
        Shape::Buf => {
            let (name, kind) = args[0];
            if kind == Kind::Json {
                // Forwarded as sent, so the export reads exactly the document the caller wrote.
                return Ok(Args(vec![Decoded::Bytes(params.to_vec())]));
            }
            let value: Value = serde_json::from_slice(params)
                .map_err(|error| format!("params are not JSON: {error}"))?;
            Ok(Args(vec![decode_value(&value, kind, name)?]))
        }
        Shape::Multi => {
            let value: Value = serde_json::from_slice(params)
                .map_err(|error| format!("params are not JSON: {error}"))?;
            let Value::Object(object) = value else {
                return Err("params must be an object".into());
            };
            if let Some(unknown) = object
                .keys()
                .find(|key| !args.iter().any(|(name, _)| name == key))
            {
                return Err(format!("unknown key {unknown}"));
            }
            args.iter()
                .map(|&(name, kind)| match object.get(name) {
                    Some(value) => decode_value(value, kind, name),
                    None if kind == Kind::OptText => Ok(Decoded::Null),
                    None => Err(format!("missing key {name}")),
                })
                .collect::<Result<Vec<_>, _>>()
                .map(Args)
        }
    }
}

/// Decode, call and wrap one export call. A job cancelled before its export starts never starts it: its result is `dispatch_cancelled`, as for a job cancelled while queued. Checking here, right before the call, leaves the shortest window in which a cancel reaches a job whose export has not registered its work yet.
pub(crate) fn invoke(row: &Row, params: &[u8], job: Option<&JobCtx>) -> String {
    match decode(row.shape, row.args, params) {
        Ok(decoded) => {
            if let Some(job) = job.filter(|job| job.is_cancelled()) {
                return envelope_err("dispatch_cancelled", json!({"job": job.id()}));
            }
            let raw = (row.call)(&decoded, job);
            debug_assert_eq!(raw.ret(), row.ret, "{} returns what its row says", row.name);
            raw.into_envelope()
        }
        Err(detail) => invalid_params(row.name, &detail),
    }
}

/// The job as the `context` of an export's callback; null outside a job.
pub(crate) fn context(job: Option<&JobCtx>) -> *mut c_void {
    job.map_or(std::ptr::null_mut(), |job| {
        std::ptr::from_ref(job).cast_mut().cast()
    })
}

/// Run a callback body without letting a panic unwind into C.
fn guarded(body: impl FnOnce()) {
    let _ = catch_unwind(AssertUnwindSafe(body));
}

/// # Safety
/// `context` is a `JobCtx` that outlives the call it was passed to (see [`context`]).
unsafe fn job_of<'a>(context: *mut c_void) -> &'a JobCtx {
    // SAFETY: guaranteed by the caller.
    unsafe { &*context.cast::<JobCtx>() }
}

unsafe extern "C" fn on_chat_delta(context: *mut c_void, text: *const u8, length: usize) {
    guarded(|| {
        if context.is_null() || text.is_null() {
            return;
        }
        // SAFETY: the export passes back the context it was given and `length` readable bytes.
        let (job, bytes) = unsafe { (job_of(context), std::slice::from_raw_parts(text, length)) };
        job.delta(&String::from_utf8_lossy(bytes));
    });
}

unsafe extern "C" fn on_ai_skin_progress(context: *mut c_void, completed: u32) {
    guarded(|| {
        if context.is_null() {
            return;
        }
        // SAFETY: the export passes back the context it was given.
        unsafe { job_of(context) }.progress(json!({"completed": completed}));
    });
}

unsafe extern "C" fn on_voice_model_progress(json: *const u8, length: usize, context: *mut c_void) {
    guarded(|| {
        if context.is_null() || json.is_null() {
            return;
        }
        // SAFETY: the export passes back the context it was given and `length` readable bytes, valid for this call only.
        let (job, bytes) = unsafe { (job_of(context), std::slice::from_raw_parts(json, length)) };
        // The install reports right after it registers and lets this callback cancel it (h:694), so a job.cancel that came before the registration takes effect here.
        job.repeat_cancel();
        if let Ok(progress) = serde_json::from_slice::<Value>(bytes) {
            job.progress(progress);
        }
    });
}

unsafe extern "C" fn on_resource_pack_progress(
    context: *mut c_void,
    phase: *const c_char,
    done: u64,
    total: u64,
) {
    guarded(|| {
        if context.is_null() || phase.is_null() {
            return;
        }
        // SAFETY: the export passes back the context it was given and a NUL-terminated phase valid for this call only.
        let (job, phase) = unsafe { (job_of(context), CStr::from_ptr(phase)) };
        // The install reports right after it registers the pack and lets this callback cancel it, so a job.cancel that came before the registration takes effect here.
        job.repeat_cancel();
        job.progress(json!({
            "phase": phase.to_string_lossy(),
            "done": done,
            "total": total,
        }));
    });
}

/// `on_delta` for `account_chat_stream`: each delta becomes a `job.delta` event.
pub(crate) fn chat_delta(
    job: Option<&JobCtx>,
) -> Option<crate::ffi::chat_stream::ChatDeltaCallback> {
    job.map(|_| on_chat_delta as crate::ffi::chat_stream::ChatDeltaCallback)
}

/// `progress` for `ai_skin_generate`: `{completed}` progress.
pub(crate) fn ai_skin_progress(
    job: Option<&JobCtx>,
) -> Option<crate::ffi::ai_skin::AiSkinProgressCallback> {
    job.map(|_| on_ai_skin_progress as crate::ffi::ai_skin::AiSkinProgressCallback)
}

/// The progress callback type of `voice_local_model_install`.
pub(crate) type VoiceModelProgress = unsafe extern "C" fn(*const u8, usize, *mut c_void);

/// `progress` for `voice_local_model_install`: its JSON progress as is.
pub(crate) fn voice_model_progress(job: Option<&JobCtx>) -> Option<VoiceModelProgress> {
    job.map(|_| on_voice_model_progress as VoiceModelProgress)
}

/// `progress` for `resource_pack_install`, normalized to `{phase, done, total}`.
pub(crate) fn resource_pack_progress(
    job: Option<&JobCtx>,
) -> Option<crate::ffi::pack_downloads::ResourcePackProgress> {
    job.map(|_| on_resource_pack_progress as crate::ffi::pack_downloads::ResourcePackProgress)
}
