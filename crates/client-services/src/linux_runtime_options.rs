//! Linux 的 `runtime-options.json` 与已保存偏好的同步：保存、恢复和其他写偏好的操作之后改写宿主读的运行选项，文档过大时由调用方回滚，Tauri 外壳和设置宿主调用同一份。
//!
//! The IBus and Fcitx5 hosts read the preferences and the installed skin catalog only from this document, so every writer of either republishes it here. The document rules (the 16 KiB host limit, trimming the catalog, "unchanged means unwritten") are `skin::linux_runtime_options`; this module adds the file reads and writes and the save that is refused when the hosts could not read its result. Reads and writes go through the opened parent directory (`file_lock::PrivateDirectory`), so neither follows a symbolic link in the path or at the file, and a parent replaced after it was opened cannot redirect the write.

use crate::file_lock::{self, PrivateDirectory};
use crate::preferences::{Preferences, PreferencesError, PreferencesSnapshot, PreferencesStore};
use crate::skin::catalog::SkinCatalog;
use crate::skin::linux_runtime_options as document;
use serde_json::Value;
use std::ffi::OsStr;
use std::io;
use std::path::Path;

/// The largest runtime options document read, as the Tauri shell reads it (`RUNTIME_OPTIONS_READ_LIMIT`). Larger than what the hosts read (`skin::linux_runtime_options::LINUX_RUNTIME_OPTIONS_LIMIT`), so a document that outgrew the hosts through an old catalog can still be read and rewritten with a catalog that fits.
pub const RUNTIME_OPTIONS_READ_LIMIT: u64 = 2 << 20;

/// Why the runtime options the Linux hosts read were not rewritten.
#[derive(Debug)]
pub enum RuntimeOptionsError {
    /// Reading, parsing or writing the document failed; the page is told `storage`.
    Io(io::Error),
    /// The document would be longer than the Linux hosts read, so it was not written and the previous file stays in place.
    TooLarge,
}

impl RuntimeOptionsError {
    /// The error code the settings pages know: `storage`, or `runtime_options_too_large`.
    pub fn code(&self) -> &'static str {
        match self {
            RuntimeOptionsError::Io(_) => "storage",
            RuntimeOptionsError::TooLarge => "runtime_options_too_large",
        }
    }
}

impl From<io::Error> for RuntimeOptionsError {
    fn from(value: io::Error) -> Self {
        Self::Io(value)
    }
}

impl From<document::TooLarge> for RuntimeOptionsError {
    fn from(_: document::TooLarge) -> Self {
        Self::TooLarge
    }
}

/// Open the document's parent directory: every later read and write is relative to it.
fn open(path: &Path) -> io::Result<(PrivateDirectory, &OsStr)> {
    let (Some(parent), Some(name)) = (path.parent(), path.file_name()) else {
        return Err(io::Error::new(
            io::ErrorKind::InvalidInput,
            "runtime options path has no parent or file name",
        ));
    };
    if !path.is_absolute() {
        return Err(io::Error::new(
            io::ErrorKind::InvalidInput,
            "runtime options path must be absolute",
        ));
    }
    Ok((file_lock::open_private_directory(parent)?, name))
}

fn read_at(directory: &PrivateDirectory, name: &OsStr) -> io::Result<Value> {
    let file = file_lock::open_private_file_at(directory, name)?;
    let bytes = crate::bounded_io::read_bounded(file, RUNTIME_OPTIONS_READ_LIMIT)?;
    let value: Value = serde_json::from_slice(&bytes)
        .map_err(|error| io::Error::new(io::ErrorKind::InvalidData, error))?;
    if !value.is_object() {
        return Err(io::Error::new(
            io::ErrorKind::InvalidData,
            "runtime options must be an object",
        ));
    }
    Ok(value)
}

/// The runtime options document at the absolute `path`: a JSON object of at most [`RUNTIME_OPTIONS_READ_LIMIT`] bytes, read without following a symbolic link. A missing file is `NotFound`.
pub fn read(path: &Path) -> io::Result<Value> {
    let (directory, name) = open(path)?;
    read_at(&directory, name)
}

/// The copy of `preferences` the hosts get. The IBus and Fcitx5 hosts never draw the screen keyboard, and the settings app's own keyboard reads the preference store, so the base64 photo of the custom theme's keyboard design stays out of their copy: a few hundred KiB of it would put the whole document past what they read.
pub fn host_preferences(preferences: &Preferences) -> io::Result<Value> {
    let mut host = serde_json::to_value(preferences)
        .map_err(|error| io::Error::new(io::ErrorKind::InvalidData, error))?;
    if let Some(design) = host
        .pointer_mut("/custom_theme/keyboard")
        .and_then(Value::as_object_mut)
    {
        design.remove("photo");
    }
    Ok(host)
}

/// Replace the preferences in the document at `path` with `preferences`, keeping every other key as it is on disk (another settings process or the host may have updated endpoints and resource paths), and republish `catalog`, the installed skins scanned from its root, beside them. Returns the document written. A document that would outgrow the hosts is not written ([`RuntimeOptionsError::TooLarge`]).
///
/// The Linux hosts draw an installed skin from the catalog in this document, and no other writer keeps it current, so it is published with every save: a user who picks one sees its colours without ever rescanning. Callers that know no skins directory pass `None` and publish no catalog.
pub fn sync(
    path: &Path,
    catalog: Option<(&Path, &SkinCatalog)>,
    preferences: &Preferences,
) -> Result<Value, RuntimeOptionsError> {
    let (directory, name) = open(path)?;
    let mut current = read_at(&directory, name)?;
    current["preferences"] = host_preferences(preferences)?;
    let bytes = match catalog {
        Some((root, catalog)) => {
            document::runtime_options_with_skin_catalog(&mut current, root, catalog)?
        }
        None => document::runtime_options_bytes(&current)?,
    };
    file_lock::write_private_file_at(&directory, name, &bytes)?;
    Ok(current)
}

/// Write `catalog`, freshly scanned from `root`, into the document at `path`, leaving every other key as it is on disk. Returns the document as it now stands, or `None` before setup, when there is no document to publish into, which is not an error. A rescan that finds what was already published leaves the file alone, so the hosts watching it do not reload for nothing.
pub fn publish_skin_catalog(
    path: &Path,
    root: &Path,
    catalog: &SkinCatalog,
) -> Result<Option<Value>, RuntimeOptionsError> {
    let (directory, name) = match open(path) {
        Ok(opened) => opened,
        Err(error) if error.kind() == io::ErrorKind::NotFound => return Ok(None),
        Err(error) => return Err(error.into()),
    };
    let mut current = match read_at(&directory, name) {
        Ok(current) => current,
        Err(error) if error.kind() == io::ErrorKind::NotFound => return Ok(None),
        Err(error) => return Err(error.into()),
    };
    if let Some(bytes) = document::republish_skin_catalog(&mut current, root, catalog)? {
        file_lock::write_private_file_at(&directory, name, &bytes)?;
    }
    Ok(Some(current))
}

/// Why [`save_synced`] failed.
#[derive(Debug)]
pub enum SyncedSaveError {
    /// Loading or saving the preferences failed; nothing was published.
    Preferences(PreferencesError),
    /// The preferences were saved, but publishing them failed. On [`RuntimeOptionsError::TooLarge`] the save was rolled back.
    RuntimeOptions(RuntimeOptionsError),
}

/// Save `preferences` under compare-and-swap on `expected_revision` and publish the result with `publish` (the caller's [`sync`]), as the Tauri settings save does on Linux.
///
/// A document the Linux hosts could not read is refused, and so is the save that produced it: the store goes back to the preferences the hosts still run with, so the error is the whole outcome rather than a store and a runtime options file that disagree. A concurrent writer wins over the rollback. Publishing comes before clearing a disabled clipboard history, so a save refused here has not already deleted the history its restored preferences keep enabled; the clear runs whatever the publish's outcome, because any other failure leaves history disabled in the store and its captured history must not outlive that, and it re-reads the store, so after a rollback that restored history it keeps the file.
pub fn save_synced(
    store: &PreferencesStore,
    expected_revision: u64,
    preferences: Preferences,
    publish: impl FnOnce(&Preferences) -> Result<(), RuntimeOptionsError>,
) -> Result<PreferencesSnapshot, SyncedSaveError> {
    let previous = store.load().map_err(SyncedSaveError::Preferences)?;
    let snapshot = store
        .save(expected_revision, preferences)
        .map_err(SyncedSaveError::Preferences)?;
    let published = publish(&snapshot.preferences);
    if matches!(published, Err(RuntimeOptionsError::TooLarge)) {
        let _ = store.save(snapshot.revision, previous.preferences);
    }
    if !snapshot.preferences.clipboard_history {
        store
            .clear_disabled_clipboard_history()
            .map_err(SyncedSaveError::Preferences)?;
    }
    published.map_err(SyncedSaveError::RuntimeOptions)?;
    Ok(snapshot)
}

#[cfg(test)]
mod tests {
    use super::*;
    use crate::skin::catalog::scan;
    use crate::skin::linux_runtime_options::LINUX_RUNTIME_OPTIONS_LIMIT;
    use serde_json::json;
    use std::path::PathBuf;

    fn write_skin(skins: &Path, id: &str, name: &str) {
        let package = skins.join(id);
        std::fs::create_dir_all(&package).unwrap();
        std::fs::write(
            package.join("skin.toml"),
            format!("schema_version = 1\nid = '{id}'\nname = '{name}'\nversion = '1.0'\nbase = 'paper'\n[supports]\nlayouts = ['vertical', 'horizontal']\nthemes = ['light', 'dark']\n[candidate_window]\nmin_width_dip = 10\n[candidate_window.decoration]\ntop_inset_dip = 0\nwidth_dip = 0\n[candidate.light]\nsurface = '#fff0f5'\nselected = '#ff69b4'\ntext = '#301020'\n[candidate.dark]\nsurface = '#301020'\ntext = '#ffe4e1'\nborder = '#ff000080'\n"),
        )
        .unwrap();
    }

    /// About 440 KiB once decoded: a PNG signature followed by zeros, which the preference validation accepts as a screen-keyboard photo.
    fn screen_keyboard_photo() -> String {
        let photo = format!("iVBORw0KGgoA{}", "AAAA".repeat(149_997));
        assert_eq!(photo.len(), 600_000);
        photo
    }

    fn fixture(directory: &Path) -> (PathBuf, PathBuf) {
        let path = directory.join("runtime-options.json");
        let skins = directory.join("skins");
        for (id, name) in [("sakura", "樱花"), ("bamboo", "竹"), ("sumi", "墨")] {
            write_skin(&skins, id, name);
        }
        let document = json!({
            "api_version": 1,
            "resources": "/resources",
            "preferences": Preferences::default(),
        });
        std::fs::write(&path, serde_json::to_vec_pretty(&document).unwrap()).unwrap();
        (path, skins)
    }

    fn read_back(path: &Path) -> Value {
        serde_json::from_slice(&std::fs::read(path).unwrap()).unwrap()
    }

    #[test]
    fn linux_runtime_options_sync_replaces_the_preferences_and_keeps_the_rest() {
        let directory = tempfile::tempdir().unwrap();
        let path = directory.path().join("runtime-options.json");
        std::fs::write(
            &path,
            br#"{"api_version":1,"resources":"/resources","preferences":{"candidate_page_size":5}}"#,
        )
        .unwrap();
        let preferences = Preferences {
            candidate_page_size: 9,
            ..Preferences::default()
        };
        let written = sync(&path, None, &preferences).unwrap();
        let updated = read_back(&path);
        assert_eq!(updated, written);
        assert_eq!(updated["preferences"]["candidate_page_size"], 9);
        assert_eq!(updated["resources"], "/resources");
        assert!(updated.get("candidate_skin_catalog").is_none());
    }

    #[test]
    fn linux_runtime_options_sync_publishes_the_installed_skin_catalog_and_a_rescan_republishes_it()
    {
        let directory = tempfile::tempdir().unwrap();
        let path = directory.path().join("runtime-options.json");
        let skins = directory.path().join("skins");
        write_skin(&skins, "sakura", "樱花");
        std::fs::write(
            &path,
            br#"{"api_version":1,"resources":"/resources","preferences":{}}"#,
        )
        .unwrap();
        sync(
            &path,
            Some((&skins, &scan(&skins))),
            &Preferences::default(),
        )
        .unwrap();
        let updated = read_back(&path);
        // The shape CandidateSkinCatalog.h and CandidateColors.h read: the manifest name under the key `title`, and the colours per theme.
        assert_eq!(
            updated["candidate_skin_catalog"],
            json!({"packages": [{
                "id": "sakura",
                "title": "樱花",
                "base": "paper",
                "layouts": ["vertical", "horizontal"],
                "candidate": {
                    "light": {"surface": "#FFF0F5", "selected": "#FF69B4", "text": "#301020"},
                    "dark": {"surface": "#301020", "text": "#FFE4E1", "border": "#FF000080"},
                },
            }]})
        );
        assert_eq!(updated["resources"], "/resources");

        // A rescan after the user removes the package publishes the smaller list without a save.
        std::fs::remove_dir_all(skins.join("sakura")).unwrap();
        let rescanned = publish_skin_catalog(&path, &skins, &scan(&skins))
            .unwrap()
            .unwrap();
        assert_eq!(read_back(&path), rescanned);
        assert_eq!(rescanned["candidate_skin_catalog"], json!({"packages": []}));
        assert_eq!(rescanned["preferences"], updated["preferences"]);

        // An unchanged rescan leaves the file alone, so the hosts watching it do not reload.
        let written = std::fs::read(&path).unwrap();
        let before = std::fs::metadata(&path).unwrap().modified().unwrap();
        publish_skin_catalog(&path, &skins, &scan(&skins)).unwrap();
        assert_eq!(std::fs::read(&path).unwrap(), written);
        assert_eq!(
            std::fs::metadata(&path).unwrap().modified().unwrap(),
            before
        );

        // Before setup there is no document to publish into, and that is not a failure.
        assert!(publish_skin_catalog(
            &directory.path().join("absent.json"),
            &skins,
            &SkinCatalog::default()
        )
        .unwrap()
        .is_none());
        assert!(publish_skin_catalog(
            &directory.path().join("absent/runtime-options.json"),
            &skins,
            &SkinCatalog::default()
        )
        .unwrap()
        .is_none());
    }

    #[test]
    fn linux_runtime_options_sync_keeps_the_screen_keyboard_photo_out_of_the_host_copy() {
        let directory = tempfile::tempdir().unwrap();
        let (path, skins) = fixture(directory.path());
        let mut preferences = Preferences {
            candidate_page_size: 9,
            ..Preferences::default()
        };
        preferences.custom_theme.keyboard =
            Some(msime_client_core::preferences::TouchKeyboardSkinDesign {
                photo: Some(screen_keyboard_photo()),
                photo_shade: Some(0.5),
                ..Default::default()
            });
        sync(&path, Some((&skins, &scan(&skins))), &preferences).unwrap();

        let bytes = std::fs::read(&path).unwrap();
        assert!(
            bytes.len() <= LINUX_RUNTIME_OPTIONS_LIMIT,
            "{}",
            bytes.len()
        );
        let updated: Value = serde_json::from_slice(&bytes).unwrap();
        assert_eq!(updated["preferences"]["candidate_page_size"], 9);
        let design = updated["preferences"]["custom_theme"]["keyboard"]
            .as_object()
            .unwrap();
        assert!(!design.contains_key("photo"));
        assert_eq!(design["photoShade"], 0.5);
        assert_eq!(
            updated["candidate_skin_catalog"]["packages"]
                .as_array()
                .unwrap()
                .len(),
            3
        );
        // The host copy is still a whole Preferences document to the Host API, which reads the missing photo as none.
        let host: Preferences = serde_json::from_value(updated["preferences"].clone()).unwrap();
        assert_eq!(
            host.custom_theme.keyboard.and_then(|design| design.photo),
            None
        );
    }

    #[test]
    fn linux_runtime_options_the_hosts_could_not_read_are_refused_and_the_old_file_kept() {
        let directory = tempfile::tempdir().unwrap();
        let (path, skins) = fixture(directory.path());
        let original = std::fs::read(&path).unwrap();
        let mut preferences = Preferences::default();
        // Nothing strips a prompt from the host copy, so a long one is what still outgrows the hosts' read.
        preferences.voice_input.polish_prompt_custom_1 = "润色".repeat(4000);
        let catalog = scan(&skins);
        // Both the path that publishes a skin catalog and the one without a skins directory are held to the same limit.
        for catalog in [Some((skins.as_path(), &catalog)), None] {
            assert!(matches!(
                sync(&path, catalog, &preferences),
                Err(RuntimeOptionsError::TooLarge)
            ));
            assert_eq!(std::fs::read(&path).unwrap(), original);
        }
        assert_eq!(
            RuntimeOptionsError::TooLarge.code(),
            "runtime_options_too_large"
        );

        // A rescan cannot republish a file that is already past the limit either: the catalog is dropped, and what remains is still refused rather than rewritten.
        let mut oversized: Value = serde_json::from_slice(&original).unwrap();
        oversized["preferences"]["voice_input"]["polish_prompt_custom_1"] =
            "润色".repeat(4000).into();
        let oversized = serde_json::to_vec_pretty(&oversized).unwrap();
        std::fs::write(&path, &oversized).unwrap();
        assert!(matches!(
            publish_skin_catalog(&path, &skins, &scan(&skins)),
            Err(RuntimeOptionsError::TooLarge)
        ));
        assert_eq!(std::fs::read(&path).unwrap(), oversized);
    }

    #[test]
    fn linux_runtime_options_reads_refuse_damaged_redirected_and_oversized_documents() {
        let directory = tempfile::tempdir().unwrap();
        let path = directory.path().join("runtime-options.json");
        assert_eq!(read(&path).unwrap_err().kind(), io::ErrorKind::NotFound);
        assert!(matches!(
            sync(&path, None, &Preferences::default()),
            Err(RuntimeOptionsError::Io(error)) if error.kind() == io::ErrorKind::NotFound
        ));
        std::fs::write(&path, b"[1]").unwrap();
        assert_eq!(read(&path).unwrap_err().kind(), io::ErrorKind::InvalidData);
        std::fs::write(&path, b"{not json").unwrap();
        assert_eq!(read(&path).unwrap_err().kind(), io::ErrorKind::InvalidData);
        std::fs::write(&path, vec![b' '; RUNTIME_OPTIONS_READ_LIMIT as usize + 1]).unwrap();
        assert!(read(&path).is_err());
        assert!(read(Path::new("relative/runtime-options.json")).is_err());

        #[cfg(unix)]
        {
            use std::os::unix::fs::symlink;
            let outside = tempfile::tempdir().unwrap();
            let target = outside.path().join("runtime-options.json");
            std::fs::write(&target, br#"{"api_version":1}"#).unwrap();
            let linked = directory.path().join("linked.json");
            symlink(&target, &linked).unwrap();
            assert!(sync(&linked, None, &Preferences::default()).is_err());
            assert_eq!(std::fs::read(&target).unwrap(), br#"{"api_version":1}"#);

            let linked_parent = directory.path().join("linked-parent");
            symlink(outside.path(), &linked_parent).unwrap();
            assert!(sync(
                &linked_parent.join("runtime-options.json"),
                None,
                &Preferences::default()
            )
            .is_err());
            assert_eq!(std::fs::read(&target).unwrap(), br#"{"api_version":1}"#);
        }
    }

    #[test]
    fn linux_runtime_options_a_save_the_hosts_could_not_read_is_refused_and_the_store_keeps_its_preferences(
    ) {
        let directory = tempfile::tempdir().unwrap();
        let (path, skins) = fixture(directory.path());
        let store = PreferencesStore::new(directory.path().join("state"));
        let save = |revision: u64, preferences: Preferences| {
            save_synced(&store, revision, preferences, |saved| {
                sync(&path, Some((&skins, &scan(&skins))), saved).map(|_| ())
            })
        };

        // Picking a photo for the screen keyboard saves: the store keeps it, and the hosts get a copy they can still read.
        let mut photographed = store.load().unwrap().preferences;
        photographed.custom_theme.keyboard =
            Some(msime_client_core::preferences::TouchKeyboardSkinDesign {
                photo: Some(screen_keyboard_photo()),
                ..Default::default()
            });
        let saved = save(store.load().unwrap().revision, photographed.clone()).unwrap();
        assert_eq!(
            store.load().unwrap().preferences.custom_theme.keyboard,
            photographed.custom_theme.keyboard
        );
        let published = std::fs::read(&path).unwrap();
        assert!(
            published.len() <= LINUX_RUNTIME_OPTIONS_LIMIT,
            "{}",
            published.len()
        );

        // A save the hosts could not read is refused whole: the runtime options stay as they were, and so does the store.
        let mut oversized = saved.preferences.clone();
        oversized.voice_input.polish_prompt_custom_1 = "润色".repeat(4000);
        let refused = save(saved.revision, oversized).unwrap_err();
        assert!(matches!(
            refused,
            SyncedSaveError::RuntimeOptions(RuntimeOptionsError::TooLarge)
        ));
        assert_eq!(std::fs::read(&path).unwrap(), published);
        let current = store.load().unwrap();
        assert_eq!(current.preferences, saved.preferences);
        assert!(current.revision > saved.revision);

        // A save that lost the compare-and-swap publishes nothing.
        let stale = save(saved.revision, Preferences::default()).unwrap_err();
        assert!(matches!(
            stale,
            SyncedSaveError::Preferences(PreferencesError::Conflict)
        ));
        assert_eq!(std::fs::read(&path).unwrap(), published);
    }

    #[test]
    fn linux_runtime_options_a_refused_save_keeps_the_clipboard_history_its_restored_preferences_keep_on(
    ) {
        let directory = tempfile::tempdir().unwrap();
        let (path, _) = fixture(directory.path());
        let state = directory.path().join("state");
        let store = PreferencesStore::new(&state);
        let mut enabled = store.load().unwrap().preferences;
        enabled.clipboard_history = true;
        let saved = save_synced(&store, store.load().unwrap().revision, enabled, |p| {
            sync(&path, None, p).map(|_| ())
        })
        .unwrap();
        let history = state.join("clipboard_history.json");
        assert!(store.capture_clipboard_text("kept".into()).unwrap());
        assert!(history.is_file());

        // Turning history off in a save the hosts could not read: the save is rolled back, history stays on, and so does what it captured.
        let mut disabled = saved.preferences.clone();
        disabled.clipboard_history = false;
        disabled.voice_input.polish_prompt_custom_1 = "润色".repeat(4000);
        assert!(save_synced(&store, saved.revision, disabled, |p| {
            sync(&path, None, p).map(|_| ())
        })
        .is_err());
        assert!(store.load().unwrap().preferences.clipboard_history);
        assert!(history.is_file());

        // Turning it off in a save that publishes clears the history.
        let current = store.load().unwrap();
        let mut disabled = current.preferences.clone();
        disabled.clipboard_history = false;
        save_synced(&store, current.revision, disabled, |p| {
            sync(&path, None, p).map(|_| ())
        })
        .unwrap();
        assert!(!read_back(&path)["preferences"]["clipboard_history"]
            .as_bool()
            .unwrap());
        let remaining = std::fs::read_to_string(&history).unwrap_or_default();
        assert!(!remaining.contains("kept"), "{remaining}");
    }
}
