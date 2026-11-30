//! Desktop voice methods (`desktop.*`) of the 语音输入 page, which the Tauri settings shell answered as commands:
//!
//! - `desktop.voice_capture_devices` -> `[{backend, id, label}]`: the microphones under 「录音设备」, the Tauri `list_voice_capture_devices` command. macOS lists its CoreAudio input devices through `msime_host_macos::voice_capture_devices` (backend `macos`, id the device UID); Linux asks PulseAudio, PipeWire and ALSA as the Tauri shell's `linux_audio_devices` did (backends `pulse`, `pipewire` and `alsa`, ids what the voice service records from). Windows has no such method here: the built-in `voice_capture_devices` export lists its WASAPI endpoints. Ids and labels may identify the user's hardware, so nothing here logs them.
//! - `desktop.voice_model_root` -> `{root}`: the directory the on-device speech models are installed under, `<app data>/voice-models` of the Tauri settings app (its `local_model_root`), so models installed from either settings app are the same models. The app data directory is Tauri's `app_data_dir`: `~/Library/Application Support/<settings_bundle_id>` on macOS, `%APPDATA%\<tauri_identifier>` on Windows and `$XDG_DATA_HOME/<tauri_identifier>` (else `~/.local/share/...`) on Linux, for the edition init named, else the HostOptions document's, else full. The page passes the root to `voice_local_models`, `voice_local_model_install` and `voice_local_model_remove`.

use crate::registry::register_desktop;
use msime_client_core::edition::Edition;
use msime_client_core::host_surface::HostPlatform;
use msime_host_api::dispatch::{
    envelope_err, envelope_ok, invalid_params, Flags, Method, Origin, Request,
};
use serde_json::{json, Value};
use std::ffi::OsString;
use std::io::Read;
use std::path::{Path, PathBuf};

/// The directory under the app data directory the models live in, as the Tauri settings name it.
const MODEL_DIRECTORY: &str = "voice-models";
/// Largest HostOptions document read for its edition, as the settings methods read it.
const MAX_HOST_OPTIONS_BYTES: u64 = 1024 * 1024;

/// Refuse params other than none: both methods take nothing.
fn no_params(request: &Request<'_>) -> Result<(), String> {
    match request.parse::<Value>() {
        Ok(Value::Null) => Ok(()),
        Ok(Value::Object(object)) if object.is_empty() => Ok(()),
        _ => Err(invalid_params(request.method, "takes no params")),
    }
}

/// `desktop.voice_capture_devices`: the capture devices of this platform, `[]` when there are none.
fn voice_capture_devices(request: &Request<'_>) -> String {
    if let Err(envelope) = no_params(request) {
        return envelope;
    }
    envelope_ok(Value::Array(capture_devices()))
}

#[cfg(target_os = "macos")]
fn capture_devices() -> Vec<Value> {
    msime_host_api::voice_capture_device_values("macos", msime_host_macos::voice_capture_devices())
}

#[cfg(all(target_os = "linux", not(target_env = "ohos")))]
fn capture_devices() -> Vec<Value> {
    linux_audio::list()
        .into_iter()
        .map(|device| json!({"backend": device.backend, "id": device.id, "label": device.label}))
        .collect()
}

#[cfg(not(any(
    target_os = "macos",
    all(target_os = "linux", not(target_env = "ohos"))
)))]
fn capture_devices() -> Vec<Value> {
    Vec::new()
}

/// The edition the settings speak for: the one init named, else the HostOptions document's (no readable document is full).
fn edition() -> &'static Edition {
    let Some(params) = crate::host_params() else {
        return Edition::full();
    };
    if let Some(edition) = params.edition {
        return edition;
    }
    params
        .host_options_path
        .as_deref()
        .and_then(read_host_options)
        .and_then(|document| Edition::of_host_options(&document))
        .unwrap_or_else(Edition::full)
}

fn read_host_options(path: &Path) -> Option<Value> {
    let mut text = Vec::new();
    std::fs::File::open(path)
        .ok()?
        .take(MAX_HOST_OPTIONS_BYTES)
        .read_to_end(&mut text)
        .ok()?;
    serde_json::from_slice(&text).ok()
}

/// An absolute directory from the environment.
fn absolute_env(env: &dyn Fn(&str) -> Option<OsString>, key: &str) -> Option<PathBuf> {
    env(key)
        .map(PathBuf::from)
        .filter(|path| path.is_absolute())
}

/// The Tauri settings app's `app_data_dir()` joined with `voice-models` on `platform`, for `edition`, reading the environment through `env`.
fn model_root(
    platform: HostPlatform,
    edition: &Edition,
    env: &dyn Fn(&str) -> Option<OsString>,
) -> Result<PathBuf, &'static str> {
    let app_data = match platform {
        HostPlatform::Macos => absolute_env(env, "HOME")
            .ok_or("HOME is not an absolute directory")?
            .join("Library/Application Support")
            .join(
                &edition
                    .macos()
                    .ok_or("the edition has no macOS identifiers")?
                    .settings_bundle_id,
            ),
        HostPlatform::Windows => absolute_env(env, "APPDATA")
            .ok_or("APPDATA is not an absolute directory")?
            .join(
                &edition
                    .windows()
                    .ok_or("the edition has no Windows identifiers")?
                    .tauri_identifier,
            ),
        HostPlatform::Linux => absolute_env(env, "XDG_DATA_HOME")
            .or_else(|| absolute_env(env, "HOME").map(|home| home.join(".local/share")))
            .ok_or("neither XDG_DATA_HOME nor HOME is an absolute directory")?
            .join(
                &edition
                    .linux()
                    .ok_or("the edition has no Linux identifiers")?
                    .tauri_identifier,
            ),
        _ => return Err("not a desktop platform"),
    };
    Ok(app_data.join(MODEL_DIRECTORY))
}

/// `desktop.voice_model_root`: `{root}`, or `voice_model_root_unavailable {detail}` before init or without the directories it is made from.
fn voice_model_root(request: &Request<'_>) -> String {
    if let Err(envelope) = no_params(request) {
        return envelope;
    }
    let Some(params) = crate::host_params() else {
        return envelope_err(
            "voice_model_root_unavailable",
            json!({"detail": "the settings host is not initialized"}),
        );
    };
    match model_root(params.platform, edition(), &|key| std::env::var_os(key)) {
        Ok(root) => envelope_ok(json!({"root": root.to_string_lossy()})),
        Err(detail) => envelope_err("voice_model_root_unavailable", json!({ "detail": detail })),
    }
}

/// Register this module's settings host methods.
pub(crate) fn register() {
    if cfg!(any(
        target_os = "macos",
        all(target_os = "linux", not(target_env = "ohos"))
    )) {
        register_desktop(
            Method::new(
                "desktop.voice_capture_devices",
                Origin::SettingsHost,
                Flags::NONE,
                voice_capture_devices,
            )
            .without_params(),
        );
    }
    register_desktop(
        Method::new(
            "desktop.voice_model_root",
            Origin::SettingsHost,
            Flags::NONE,
            voice_model_root,
        )
        .without_params(),
    );
}

/// The Linux capture device listing, ported from the Tauri settings shell's `linux_audio_devices.rs`: PulseAudio sources (`pactl`), PipeWire audio source nodes (`pw-dump`) and ALSA PCMs (`arecord -L`), each tool bounded in time and output, deduplicated per backend and sorted by backend, then id.
#[cfg(any(all(target_os = "linux", not(target_env = "ohos")), test))]
#[cfg_attr(
    not(all(target_os = "linux", not(target_env = "ohos"))),
    allow(dead_code)
)]
mod linux_audio {
    use serde_json::Value;
    use std::io::Read;
    use std::process::{Command, Stdio};
    use std::sync::mpsc;
    use std::time::Duration;

    /// The most devices listed.
    const MAX_CAPTURE_DEVICES: usize = 256;
    /// The most output read from one tool.
    const MAX_OUTPUT_BYTES: usize = 1024 * 1024;
    /// How long one tool may take.
    const TOOL_TIMEOUT: Duration = Duration::from_secs(2);

    #[derive(Debug, PartialEq, Eq)]
    pub(super) struct CaptureDevice {
        pub(super) backend: &'static str,
        pub(super) id: String,
        pub(super) label: String,
    }

    /// Add a device unless the list is full, the id is empty, too long or has control characters, or the backend already has it. A label loses its control characters, is cut to 160 characters and falls back to the id.
    fn add(devices: &mut Vec<CaptureDevice>, backend: &'static str, id: &str, label: &str) {
        if devices.len() >= MAX_CAPTURE_DEVICES
            || id.is_empty()
            || id.len() > 512
            || id.chars().count() > 128
            || msime_client_core::has_disallowed_control_with_options(id, false)
            || devices
                .iter()
                .any(|device| device.backend == backend && device.id == id)
        {
            return;
        }
        let label: String = label
            .chars()
            .filter(|c| !c.is_control())
            .take(160)
            .collect();
        devices.push(CaptureDevice {
            backend,
            id: id.to_owned(),
            label: if label.is_empty() {
                id.to_owned()
            } else {
                label
            },
        });
    }

    /// Keep the picker stable whatever order the tools enumerate in: backends in the order the settings page offers them, then the stable endpoint ids, so duplicate labels stay selectable.
    fn sort_devices(devices: &mut [CaptureDevice]) {
        fn backend_rank(backend: &str) -> u8 {
            match backend {
                "pulse" => 0,
                "pipewire" => 1,
                "alsa" => 2,
                _ => 3,
            }
        }
        devices.sort_by(|left, right| {
            backend_rank(left.backend)
                .cmp(&backend_rank(right.backend))
                .then_with(|| left.id.cmp(&right.id))
                .then_with(|| left.label.cmp(&right.label))
        });
    }

    /// The standard output of `program` with `args` when it exits successfully within the timeout and writes at most the byte limit of UTF-8 without NUL. A tool that hangs is killed; the thread reading its output ends when the pipe closes.
    fn output(program: &str, args: &[&str]) -> Option<String> {
        let mut command = Command::new(program);
        command
            .args(args)
            .stdin(Stdio::null())
            .stdout(Stdio::piped())
            .stderr(Stdio::null());
        #[cfg(unix)]
        {
            use std::os::unix::process::CommandExt;
            command.process_group(0);
        }
        let mut child = command.spawn().ok()?;
        let mut stdout = child.stdout.take()?;
        let (sender, receiver) = mpsc::channel();
        std::thread::Builder::new()
            .name("msime-audio-devices".to_owned())
            .spawn(move || {
                let mut bytes = Vec::new();
                let read = (&mut stdout)
                    .take(MAX_OUTPUT_BYTES as u64 + 1)
                    .read_to_end(&mut bytes);
                let _ = sender.send(read.map(|_| bytes));
            })
            .ok()?;
        let bytes = match receiver.recv_timeout(TOOL_TIMEOUT) {
            Ok(Ok(bytes)) => bytes,
            Ok(Err(_)) | Err(_) => {
                let _ = child.kill();
                let _ = child.wait();
                return None;
            }
        };
        let status = child.wait().ok()?;
        if !status.success() || bytes.len() > MAX_OUTPUT_BYTES {
            return None;
        }
        String::from_utf8(bytes)
            .ok()
            .filter(|text| !text.contains('\0'))
    }

    fn pipewire_value_id(value: &Value) -> Option<String> {
        value
            .as_str()
            .map(str::to_owned)
            .or_else(|| value.as_u64().map(|id| id.to_string()))
    }

    /// The audio sources of a `pw-dump` document. pw-cat accepts a node name or `object.serial`, and some sources expose only the latter, so a source without a name is listed by its serial.
    pub(super) fn pipewire_devices(document: &Value) -> Vec<CaptureDevice> {
        let Some(nodes) = document.as_array() else {
            return Vec::new();
        };
        let mut devices = Vec::with_capacity(nodes.len().min(MAX_CAPTURE_DEVICES));
        for node in nodes {
            if node.get("type").and_then(Value::as_str) != Some("PipeWire:Interface:Node") {
                continue;
            }
            let props = &node["info"]["props"];
            if !matches!(
                props["media.class"].as_str(),
                Some("Audio/Source" | "Audio/Source/Virtual")
            ) {
                continue;
            }
            let id = props["node.name"]
                .as_str()
                .map(str::to_owned)
                .or_else(|| pipewire_value_id(&props["object.serial"]));
            let Some(id) = id else {
                continue;
            };
            let label = props["node.description"]
                .as_str()
                .or_else(|| props["node.nick"].as_str())
                .unwrap_or(&id);
            add(&mut devices, "pipewire", &id, label);
        }
        devices
    }

    /// The PulseAudio sources of `pactl --format=json list sources`, without the monitor sources, which record playback rather than a microphone.
    pub(super) fn pulse_devices(sources: &Value) -> Vec<CaptureDevice> {
        let mut devices = Vec::new();
        for source in sources.as_array().into_iter().flatten() {
            let Some(id) = source.get("name").and_then(Value::as_str) else {
                continue;
            };
            if id.ends_with(".monitor") {
                continue;
            }
            let label = source
                .get("description")
                .and_then(Value::as_str)
                .unwrap_or(id);
            add(&mut devices, "pulse", id, label);
        }
        devices
    }

    /// The PCMs of `arecord -L`: each unindented line names one, the indented line after it describes it; `null` is no device.
    pub(super) fn alsa_devices(text: &str) -> Vec<CaptureDevice> {
        let mut devices = Vec::new();
        let mut lines = text.lines().peekable();
        while let Some(line) = lines.next() {
            if line.is_empty() || line.starts_with(char::is_whitespace) || line == "null" {
                continue;
            }
            let label = lines
                .peek()
                .filter(|next| next.starts_with(char::is_whitespace))
                .map(|next| next.trim())
                .unwrap_or(line);
            add(&mut devices, "alsa", line, label);
        }
        devices
    }

    /// Merge per-backend listings into one bounded, deduplicated, sorted list.
    pub(super) fn merge(listings: Vec<Vec<CaptureDevice>>) -> Vec<CaptureDevice> {
        let mut devices = Vec::with_capacity(MAX_CAPTURE_DEVICES);
        for device in listings.into_iter().flatten() {
            add(&mut devices, device.backend, &device.id, &device.label);
        }
        sort_devices(&mut devices);
        devices
    }

    pub(super) fn list() -> Vec<CaptureDevice> {
        let pulse = output("pactl", &["--format=json", "list", "sources"])
            .and_then(|text| serde_json::from_str::<Value>(&text).ok())
            .map(|sources| pulse_devices(&sources))
            .unwrap_or_default();
        let pipewire = output("pw-dump", &[])
            .and_then(|text| serde_json::from_str::<Value>(&text).ok())
            .map(|document| pipewire_devices(&document))
            .unwrap_or_default();
        let alsa = output("arecord", &["-L"])
            .map(|text| alsa_devices(&text))
            .unwrap_or_default();
        merge(vec![pulse, pipewire, alsa])
    }
}

#[cfg(test)]
mod tests {
    use super::linux_audio::{alsa_devices, merge, pipewire_devices, pulse_devices};
    use super::*;

    fn env_of(pairs: &'static [(&'static str, &'static str)]) -> impl Fn(&str) -> Option<OsString> {
        move |key| {
            pairs
                .iter()
                .find(|(name, _)| *name == key)
                .map(|(_, value)| OsString::from(value))
        }
    }

    #[test]
    fn the_model_root_is_where_the_tauri_settings_keep_models() {
        let full = Edition::full();
        let env = env_of(&[
            ("HOME", "/home/someone"),
            ("APPDATA", "/c/Users/someone/AppData/Roaming"),
        ]);
        assert_eq!(
            model_root(HostPlatform::Macos, full, &env).unwrap(),
            Path::new("/home/someone/Library/Application Support")
                .join(&full.macos().unwrap().settings_bundle_id)
                .join("voice-models")
        );
        assert_eq!(
            model_root(HostPlatform::Windows, full, &env).unwrap(),
            Path::new("/c/Users/someone/AppData/Roaming")
                .join(&full.windows().unwrap().tauri_identifier)
                .join("voice-models")
        );
        assert_eq!(
            model_root(HostPlatform::Linux, full, &env).unwrap(),
            Path::new("/home/someone/.local/share")
                .join(&full.linux().unwrap().tauri_identifier)
                .join("voice-models")
        );
        let xdg = env_of(&[("HOME", "/home/someone"), ("XDG_DATA_HOME", "/data")]);
        assert_eq!(
            model_root(HostPlatform::Linux, full, &xdg).unwrap(),
            Path::new("/data")
                .join(&full.linux().unwrap().tauri_identifier)
                .join("voice-models")
        );
    }

    #[test]
    fn the_model_root_follows_the_edition_and_refuses_relative_directories() {
        let wubi = Edition::by_id("wubi").unwrap();
        let env = env_of(&[("HOME", "/Users/someone")]);
        let root = model_root(HostPlatform::Macos, wubi, &env).unwrap();
        assert!(root
            .ends_with(Path::new(&wubi.macos().unwrap().settings_bundle_id).join("voice-models")));
        let relative = env_of(&[("HOME", "someone"), ("XDG_DATA_HOME", "data")]);
        assert!(model_root(HostPlatform::Macos, wubi, &relative).is_err());
        assert!(model_root(HostPlatform::Linux, wubi, &relative).is_err());
        assert!(model_root(HostPlatform::Windows, wubi, &relative).is_err());
        assert!(model_root(HostPlatform::Android, wubi, &env).is_err());
    }

    fn envelope(text: &str) -> Value {
        serde_json::from_str(text).expect("envelope is JSON")
    }

    fn platform_name() -> &'static str {
        if cfg!(target_os = "macos") {
            "macos"
        } else if cfg!(target_os = "windows") {
            "windows"
        } else {
            "linux"
        }
    }

    fn call(method: &str, params: &str) -> Value {
        let answer = envelope(&crate::init(
            json!({"platform": platform_name()}).to_string().as_bytes(),
        ));
        assert_eq!(answer["ok"], true, "{answer}");
        envelope(&msime_host_api::dispatch::call(method, params.as_bytes()))
    }

    #[test]
    fn the_methods_take_no_params() {
        let root = call("desktop.voice_model_root", "null");
        assert_eq!(root["ok"], true, "{root}");
        assert!(Path::new(root["value"]["root"].as_str().unwrap()).is_absolute());
        assert!(root["value"]["root"]
            .as_str()
            .unwrap()
            .ends_with("voice-models"));
        assert_eq!(
            call("desktop.voice_model_root", r#"{"root":"/tmp"}"#)["error"],
            "dispatch_invalid_params"
        );
        if cfg!(any(target_os = "macos", target_os = "linux")) {
            let devices = call("desktop.voice_capture_devices", "{}");
            assert_eq!(devices["ok"], true, "{devices}");
            for device in devices["value"].as_array().unwrap() {
                assert!(matches!(
                    device["backend"].as_str(),
                    Some("macos" | "pulse" | "pipewire" | "alsa")
                ));
                assert!(device["id"].as_str().is_some_and(|id| !id.is_empty()));
            }
            assert_eq!(
                call("desktop.voice_capture_devices", "[]")["error"],
                "dispatch_invalid_params"
            );
        } else {
            assert_eq!(
                call("desktop.voice_capture_devices", "null")["error"],
                "dispatch_unknown_method"
            );
        }
    }

    #[test]
    fn pipewire_sources_prefer_name_and_fall_back_to_serial() {
        let devices = pipewire_devices(&json!([
            {"id": 11, "type": "PipeWire:Interface:Node", "info": {"props": {
                "media.class": "Audio/Source", "node.name": "alsa_input.synthetic",
                "object.serial": "101", "node.description": "Synthetic microphone"}}},
            {"id": 12, "type": "PipeWire:Interface:Node", "info": {"props": {
                "media.class": "Audio/Source/Virtual", "object.serial": 202, "node.nick": "Virtual source"}}},
            {"id": 13, "type": "PipeWire:Interface:Node", "info": {"props": {"media.class": "Audio/Source"}}},
            {"id": 14, "type": "PipeWire:Interface:Node", "info": {"props": {"media.class": "Audio/Sink"}}}
        ]));
        assert_eq!(devices.len(), 2);
        assert_eq!(devices[0].id, "alsa_input.synthetic");
        assert_eq!(devices[0].label, "Synthetic microphone");
        assert_eq!(devices[1].id, "202");
        assert_eq!(devices[1].label, "Virtual source");
        assert!(pipewire_devices(&json!({})).is_empty());
    }

    #[test]
    fn pulse_skips_monitors_and_alsa_reads_descriptions() {
        let pulse = pulse_devices(&json!([
            {"name": "alsa_input.usb", "description": "USB Mic"},
            {"name": "alsa_output.speakers.monitor", "description": "Monitor"},
            {"description": "nameless"},
            {"name": "bare"}
        ]));
        let ids: Vec<_> = pulse
            .iter()
            .map(|device| (device.id.as_str(), device.label.as_str()))
            .collect();
        assert_eq!(ids, vec![("alsa_input.usb", "USB Mic"), ("bare", "bare")]);
        let alsa = alsa_devices("null\n    Discard all samples\ndefault\n    Default ALSA Output\nhw:CARD=PCH,DEV=0\n    HDA Intel PCH\nsysdefault\n");
        let ids: Vec<_> = alsa
            .iter()
            .map(|device| (device.id.as_str(), device.label.as_str()))
            .collect();
        assert_eq!(
            ids,
            vec![
                ("default", "Default ALSA Output"),
                ("hw:CARD=PCH,DEV=0", "HDA Intel PCH"),
                ("sysdefault", "sysdefault")
            ]
        );
    }

    #[test]
    fn merged_devices_are_deduplicated_bounded_and_sorted_by_backend() {
        let alsa = alsa_devices("hw:0\n    ALSA\n");
        let pulse = pulse_devices(&json!([
            {"name": "z-source", "description": "Z"},
            {"name": "a-source", "description": "A"},
            {"name": "a-source", "description": "A again"},
            {"name": "bad\u{7}id", "description": "control"},
            {"name": "x".repeat(129), "description": "long"},
            {"name": "label", "description": "\u{1}\u{2}"}
        ]));
        let pipewire = pipewire_devices(&json!([
            {"type": "PipeWire:Interface:Node", "info": {"props": {"media.class": "Audio/Source", "node.name": "node-2"}}}
        ]));
        let devices = merge(vec![alsa, pulse, pipewire]);
        let keys: Vec<_> = devices
            .iter()
            .map(|device| (device.backend, device.id.as_str(), device.label.as_str()))
            .collect();
        assert_eq!(
            keys,
            vec![
                ("pulse", "a-source", "A"),
                ("pulse", "label", "label"),
                ("pulse", "z-source", "Z"),
                ("pipewire", "node-2", "node-2"),
                ("alsa", "hw:0", "ALSA"),
            ]
        );
        let many: Vec<Vec<_>> = vec![pulse_devices(&Value::Array(
            (0..300)
                .map(|n| json!({"name": format!("source-{n:03}")}))
                .collect(),
        ))];
        assert_eq!(merge(many).len(), 256);
    }
}
