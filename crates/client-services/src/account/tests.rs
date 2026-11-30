//! Unit tests for the parent module, in their own file because the module
//! is large enough that mixing them with the implementation obscured both.
//! Same `mod tests` as before, so `use super::*` still names the parent.

use super::*;
use crate::cloud::clipboard_e2e::HttpRequest;
use std::collections::HashMap;
use std::io::Read;
use std::net::TcpListener;
use std::path::Path;
use std::sync::atomic::{AtomicBool, AtomicUsize, Ordering};
use std::sync::mpsc::{self, Receiver};
use std::thread;
use std::time::{SystemTime, UNIX_EPOCH};

mod refresh_generation;

fn token(byte: u8) -> String {
    std::iter::repeat_n(char::from(byte), 64).collect()
}

fn user() -> AccountUser {
    AccountUser {
        id: "fixture-user".into(),
        display_name: "Fixture".into(),
        created_at: "2026-01-01T00:00:00Z".into(),
        email: None,
        avatar_url: None,
    }
}

fn tokens(access: u8, refresh: u8, expires_in: u64) -> AccountTokens {
    AccountTokens {
        access_token: token(access),
        refresh_token: token(refresh),
        token_type: "Bearer".into(),
        expires_in,
        user: user(),
    }
}

#[test]
fn validates_clipboard_boundaries() {
    let valid_id = "0123456789abcdef".repeat(4);
    assert!(validate_clipboard_id(&valid_id).is_ok());
    assert!(validate_clipboard_id(&valid_id.to_uppercase()).is_err());
    assert!(validate_clipboard_id(&format!("{valid_id}0")).is_err());

    assert!(validate_clipboard_search(&"a".repeat(1024)).is_ok());
    assert!(validate_clipboard_search(&"a".repeat(1025)).is_err());
    assert!(validate_clipboard_search("safe\u{7f}query").is_err());

    let valid_text = "😀".repeat(2000);
    assert!(validate_clipboard_text(&valid_text).is_ok());
    assert!(validate_clipboard_text(&format!("{valid_text}😀")).is_err());
    assert!(validate_clipboard_text("\n\r\t").is_err());

    let item = || AccountClipboardItem {
        id: valid_id.clone(),
        text: "fixture clipboard text".into(),
        updated_at: "2026-01-01T00:00:00Z".into(),
        pinned: false,
        device: "Fixture".into(),
    };
    let page = |items| AccountClipboardPage {
        enabled: true,
        retention_days: 0,
        items,
        e2e: AccountClipboardE2e {
            status: AccountClipboardE2eStatus::Ready,
            code: "0000 0000 0000 0000".into(),
            pending_devices: 0,
            undecryptable: 0,
        },
    };
    assert!(validate_clipboard_page(&page(vec![item(); 50])).is_ok());
    let mut too_many = vec![item(); 50];
    too_many.push(item());
    assert!(validate_clipboard_page(&page(too_many)).is_err());
}

#[test]
fn validates_chat_catalog_and_request_boundaries() {
    let models = AccountChatModels {
        data: vec![
            AccountChatModel {
                id: "fixture-chat".into(),
            },
            AccountChatModel {
                id: "fixture-fast".into(),
            },
        ],
        default_model: "fixture-chat".into(),
    };
    assert!(validate_chat_models(&models).is_ok());

    let messages = vec![AccountChatMessage {
        role: "user".into(),
        content: "fixture message".into(),
    }];
    assert!(validate_chat_request(&messages, "fixture-chat").is_ok());
    assert!(validate_chat_request(&messages, "").is_err());
    assert!(validate_chat_request(
        &[AccountChatMessage {
            role: "tool".into(),
            content: "x".into(),
        }],
        "fixture-chat",
    )
    .is_err());
    assert!(validate_chat_request(
        &[AccountChatMessage {
            role: "user".into(),
            content: "\n".into(),
        }],
        "fixture-chat",
    )
    .is_err());
    let chat = |content: &str| {
        validate_chat_request(
            &[AccountChatMessage {
                role: "user".into(),
                content: content.into(),
            }],
            "fixture-chat",
        )
    };
    assert!(chat("第一行\n第二行").is_ok());
    assert!(chat("a\r\n\tb").is_ok());
    for rejected in ["  \n", "a\u{0}b", "a\u{1b}[31mb"] {
        assert!(chat(rejected).is_err(), "{rejected:?}");
    }
    assert!(!crate::text::has_disallowed_control("第一段\n\n第二段"));
    assert!(crate::text::has_disallowed_control("a\u{7f}"));

    let mut duplicate = models.clone();
    duplicate.data.push(AccountChatModel {
        id: "fixture-chat".into(),
    });
    assert!(validate_chat_models(&duplicate).is_err());
}

#[test]
fn model_catalog_validation_stops_after_the_first_invalid_id() {
    let consumed = std::cell::Cell::new(0);
    let models = std::iter::from_fn(|| {
        let index = consumed.get();
        consumed.set(index + 1);
        match index {
            0 => Some(""),
            1 => Some("unused"),
            _ => None,
        }
    });

    assert!(!valid_model_catalog(models, "unused", 33, 200));
    assert_eq!(consumed.get(), 1);
}

#[test]
fn validates_dictionary_boundaries() {
    let valid_id = "0123456789abcdef".repeat(4);
    assert_eq!(
        crate::cloud::dictionary::dictionary_path(DictionaryKind::Pinyin, 2, "ni hao").unwrap(),
        "/v1/users/me/dictionaries/pinyin?q=ni%20hao&offset=2&limit=100"
    );
    assert_eq!(
        dictionary_catalog_path(DictionaryKind::Pinyin, "nihc", 0, "shuangpin", "xiaohe")
            .unwrap(),
        "/v1/users/me/dictionaries/pinyin/catalog?q=nihc&offset=0&limit=100&scheme=shuangpin&profile=xiaohe"
    );
    assert!(
        crate::cloud::dictionary::dictionary_path(DictionaryKind::Wubi, 1_000_001, "").is_none()
    );
    assert!(dictionary_catalog_path(DictionaryKind::Pinyin, "", 1_000_001, "pinyin", "x").is_err());
    assert!(validate_dictionary_catalog_query("", 0, "", "x").is_err());
    assert!(validate_dictionary_id(&valid_id).is_ok());
    assert!(validate_dictionary_id(&valid_id.to_uppercase()).is_err());

    assert!(validate_dictionary_value(DictionaryKind::Pinyin, "ni' hao", "你好", 1).is_ok());
    assert!(validate_dictionary_value(DictionaryKind::Wubi, "abcd", "字", 0).is_ok());
    assert!(validate_dictionary_value(DictionaryKind::Wubi, "abcde", "字", 0).is_err());
    assert!(validate_dictionary_value(DictionaryKind::Quick, "k2", &"字".repeat(199), 1).is_ok());
    assert!(validate_dictionary_value(DictionaryKind::Quick, "k2", &"字".repeat(200), 1).is_err());
    // Inbound rows tolerate a digit in a quick phrase code; a value this client writes does not.
    assert!(validate_new_dictionary_value(DictionaryKind::Quick, "k2", "字", 1).is_err());
    assert!(validate_new_dictionary_value(DictionaryKind::Quick, "kk", "字", 1).is_ok());
    assert!(validate_dictionary_value(DictionaryKind::English, "hello", "word", 1).is_ok());
    assert!(validate_dictionary_value(DictionaryKind::English, "hello1", "word", 1).is_err());
    assert!(validate_dictionary_import(DictionaryKind::Pinyin, "hans", "你好").is_ok());
    assert!(validate_dictionary_import(DictionaryKind::Wubi, "hans", "你好").is_err());
    assert!(validate_dictionary_import(DictionaryKind::Pinyin, "standard", "bad\u{0001}").is_err());

    let entry = || AccountDictionaryEntry {
        id: valid_id.clone(),
        kind: DictionaryKind::Pinyin,
        code: "ni".into(),
        word: "你".into(),
        weight: 1,
        revision: 2,
    };
    assert!(validate_dictionary_page(
        &AccountDictionaryPage {
            entries: vec![entry(); 100],
            has_more: true,
            offset: 0,
        },
        DictionaryKind::Pinyin
    )
    .is_ok());
    assert!(validate_dictionary_page(
        &AccountDictionaryPage {
            entries: vec![entry(); 101],
            has_more: true,
            offset: 0,
        },
        DictionaryKind::Pinyin
    )
    .is_err());
    assert!(validate_dictionary_catalog_page(
        &AccountDictionaryCatalogPage {
            entries: vec![AccountDictionaryCatalogEntry {
                kind: DictionaryKind::Pinyin,
                code: "ni".into(),
                word: "你".into(),
                weight: 1,
            }],
            has_more: false,
            offset: 0,
            revision: 2,
            normalized: "ni".into(),
        },
        DictionaryKind::Pinyin
    )
    .is_ok());
}

#[derive(Clone, Default)]
struct MemoryStorage(Arc<Mutex<Option<SavedAccountSession>>>);

impl AccountSessionStorage for MemoryStorage {
    fn load(&self) -> Result<Option<SavedAccountSession>, AccountError> {
        self.0
            .lock()
            .map(|value| value.clone())
            .map_err(|_| AccountError::Storage)
    }

    fn save(&self, session: &SavedAccountSession) -> Result<(), AccountError> {
        *self.0.lock().map_err(|_| AccountError::Storage)? = Some(session.clone());
        Ok(())
    }

    fn clear(&self) -> Result<(), AccountError> {
        *self.0.lock().map_err(|_| AccountError::Storage)? = None;
        Ok(())
    }
}

#[derive(Clone, Default)]
struct SharedMemoryStorage(MemoryStorage);

impl AccountSessionStorage for SharedMemoryStorage {
    fn load(&self) -> Result<Option<SavedAccountSession>, AccountError> {
        self.0.load()
    }

    fn save(&self, session: &SavedAccountSession) -> Result<(), AccountError> {
        self.0.save(session)
    }

    fn clear(&self) -> Result<(), AccountError> {
        self.0.clear()
    }

    fn shared_across_processes(&self) -> bool {
        true
    }
}

#[derive(Clone)]
struct ReplacingLockStorage {
    inner: MemoryStorage,
    replacement: SavedAccountSession,
    replaced: Arc<AtomicBool>,
}

impl AccountSessionStorage for ReplacingLockStorage {
    fn load(&self) -> Result<Option<SavedAccountSession>, AccountError> {
        self.inner.load()
    }
    fn save(&self, session: &SavedAccountSession) -> Result<(), AccountError> {
        self.inner.save(session)
    }
    fn clear(&self) -> Result<(), AccountError> {
        self.inner.clear()
    }
    fn shared_across_processes(&self) -> bool {
        true
    }
    fn with_refresh_lock<T>(
        &self,
        body: impl FnOnce() -> Result<T, AccountError>,
    ) -> Result<T, AccountError> {
        if !self.replaced.swap(true, Ordering::SeqCst) {
            self.inner.save(&self.replacement)?;
        }
        body()
    }
}

#[derive(Clone, Default)]
struct FailingLockStorage(MemoryStorage);

impl AccountSessionStorage for FailingLockStorage {
    fn load(&self) -> Result<Option<SavedAccountSession>, AccountError> {
        self.0.load()
    }

    fn save(&self, session: &SavedAccountSession) -> Result<(), AccountError> {
        self.0.save(session)
    }

    fn clear(&self) -> Result<(), AccountError> {
        self.0.clear()
    }

    fn shared_across_processes(&self) -> bool {
        true
    }

    fn with_refresh_lock<T>(
        &self,
        _body: impl FnOnce() -> Result<T, AccountError>,
    ) -> Result<T, AccountError> {
        Err(AccountError::Unavailable)
    }
}

#[derive(Clone)]
struct FakeApi {
    refreshes: Arc<AtomicUsize>,
    reject_refresh: Arc<AtomicBool>,
    reject_logout: Arc<AtomicBool>,
    refresh_gate: Option<Arc<(Mutex<bool>, Condvar)>>,
    preferences_started: Arc<AtomicBool>,
    preferences_gate: Option<Arc<(Mutex<bool>, Condvar)>>,
    put_preferences_started: Arc<AtomicBool>,
    put_preferences_gate: Option<Arc<(Mutex<bool>, Condvar)>>,
    logins: Arc<Mutex<Vec<(String, String)>>>,
    profile_calls: Arc<AtomicUsize>,
}

impl FakeApi {
    fn new() -> Self {
        Self {
            refreshes: Arc::new(AtomicUsize::new(0)),
            reject_refresh: Arc::new(AtomicBool::new(false)),
            reject_logout: Arc::new(AtomicBool::new(false)),
            refresh_gate: None,
            preferences_started: Arc::new(AtomicBool::new(false)),
            preferences_gate: None,
            put_preferences_started: Arc::new(AtomicBool::new(false)),
            put_preferences_gate: None,
            logins: Arc::new(Mutex::new(Vec::new())),
            profile_calls: Arc::new(AtomicUsize::new(0)),
        }
    }
}

const GOOGLE_FIXTURE_STATE: &str = "fixture-state_0123456789";

fn google_authorization_url(target: &str, state: &str) -> String {
    let mut url = Url::parse("https://accounts.google.com/o/oauth2/v2/auth").unwrap();
    url.query_pairs_mut()
        .append_pair("client_id", "fixture-client.apps.googleusercontent.com")
        .append_pair("redirect_uri", target)
        .append_pair("response_type", "code")
        .append_pair("scope", "openid email profile")
        .append_pair("nonce", "fixture-nonce")
        .append_pair("state", state)
        .append_pair("code_challenge", "fixture-challenge")
        .append_pair("code_challenge_method", "S256");
    url.to_string()
}

impl AccountApi for FakeApi {
    fn providers(&self) -> Result<HashMap<String, bool>, AccountError> {
        Ok(HashMap::from([("email".into(), true)]))
    }

    fn challenge(&self, provider: &str, target: &str) -> Result<AccountChallenge, AccountError> {
        Ok(AccountChallenge {
            challenge_id: "fixture-challenge".into(),
            expires_in: 300,
            nonce: None,
            authorization_url: (provider == "google")
                .then(|| google_authorization_url(target, GOOGLE_FIXTURE_STATE)),
        })
    }

    fn login(&self, challenge: &str, credential: &str) -> Result<AccountTokens, AccountError> {
        self.logins
            .lock()
            .unwrap()
            .push((challenge.into(), credential.into()));
        Ok(tokens(b'a', b'b', 900))
    }

    fn refresh(&self, _refresh_token: &str) -> Result<AccountTokens, AccountError> {
        self.refreshes.fetch_add(1, Ordering::SeqCst);
        if let Some(gate) = &self.refresh_gate {
            let (lock, ready) = &**gate;
            let mut open = lock.lock().map_err(|_| AccountError::Unavailable)?;
            while !*open {
                open = ready.wait(open).map_err(|_| AccountError::Unavailable)?;
            }
        }
        if self.reject_refresh.load(Ordering::SeqCst) {
            Err(AccountError::Unauthorized)
        } else {
            Ok(tokens(b'c', b'd', 900))
        }
    }

    fn profile(&self, _access_token: &str) -> Result<AccountProfile, AccountError> {
        self.profile_calls.fetch_add(1, Ordering::SeqCst);
        Ok(AccountProfile {
            user: user(),
            identities: vec![AccountProfileIdentity {
                provider: "email".into(),
                subject: "masked-fixture".into(),
            }],
        })
    }

    fn rename(&self, _display_name: &str, _access_token: &str) -> Result<(), AccountError> {
        Ok(())
    }

    fn logout(&self, _access_token: &str, _all: bool) -> Result<(), AccountError> {
        if self.reject_logout.load(Ordering::SeqCst) {
            Err(AccountError::Unavailable)
        } else {
            Ok(())
        }
    }

    fn delete_account(&self, _access_token: &str) -> Result<(), AccountError> {
        Ok(())
    }

    fn preference_schema(
        &self,
        access_token: &str,
    ) -> Result<AccountPreferenceSchema, AccountError> {
        if access_token == token(b'a') {
            return Err(AccountError::Unauthorized);
        }
        Ok(AccountPreferenceSchema {
            fields: BTreeMap::from([
                (
                    "input.schema".into(),
                    AccountPreferenceField {
                        value_type: "string".into(),
                    },
                ),
                (
                    "platform.ios.nine_key".into(),
                    AccountPreferenceField {
                        value_type: "boolean".into(),
                    },
                ),
            ]),
            maximum_bytes: 65_536,
            update_mode: "replace".into(),
            revision_required: true,
        })
    }

    fn preferences(&self, access_token: &str) -> Result<AccountPreferences, AccountError> {
        if access_token == token(b'a') {
            return Err(AccountError::Unauthorized);
        }
        self.preferences_started.store(true, Ordering::SeqCst);
        if let Some(gate) = &self.preferences_gate {
            let (lock, ready) = &**gate;
            let mut open = lock.lock().map_err(|_| AccountError::Unavailable)?;
            while !*open {
                open = ready.wait(open).map_err(|_| AccountError::Unavailable)?;
            }
        }
        Ok(AccountPreferences {
            revision: 42,
            settings: BTreeMap::from([
                (
                    "input.schema".into(),
                    AccountPreferenceValue::String("quanpin".into()),
                ),
                (
                    "platform.ios.nine_key".into(),
                    AccountPreferenceValue::Boolean(true),
                ),
            ]),
        })
    }

    fn put_preferences(
        &self,
        preferences: &AccountPreferences,
        access_token: &str,
    ) -> Result<AccountPreferences, AccountError> {
        if access_token == token(b'a') {
            return Err(AccountError::Unauthorized);
        }
        self.put_preferences_started.store(true, Ordering::SeqCst);
        if let Some(gate) = &self.put_preferences_gate {
            let (lock, ready) = &**gate;
            let mut open = lock.lock().map_err(|_| AccountError::Unavailable)?;
            while !*open {
                open = ready.wait(open).map_err(|_| AccountError::Unavailable)?;
            }
        }
        Ok(AccountPreferences {
            revision: preferences.revision + 1,
            settings: preferences.settings.clone(),
        })
    }
}

fn installed(storage: &MemoryStorage, expires_at_unix_ms: u64) {
    *storage.0.lock().unwrap() = Some(SavedAccountSession {
        tokens: tokens(b'a', b'b', 900),
        expires_at_unix_ms,
        session_id: None,
    });
}

fn valid_future_expiry() -> u64 {
    SystemTime::now()
        .duration_since(UNIX_EPOCH)
        .unwrap()
        .as_millis() as u64
        + 60_000
}

#[test]
fn validates_public_inputs_and_tokens() {
    let mut providers = HashMap::new();
    for index in 0..16 {
        providers.insert(format!("provider-{}", (b'a' + index as u8) as char), true);
    }
    assert!(validate_providers(&providers).is_ok());
    providers.insert("provider-q".into(), true);
    assert_eq!(
        validate_providers(&providers),
        Err(AccountError::Unavailable)
    );
    providers.clear();
    providers.insert("provider\n".into(), true);
    assert_eq!(
        validate_providers(&providers),
        Err(AccountError::Unavailable)
    );

    assert!(validate_identity(&AccountIdentity {
        user_id: "user-1".into()
    })
    .is_ok());
    assert!(validate_identity(&AccountIdentity {
        user_id: "bad\n".into()
    })
    .is_err());
    assert_eq!(
        validate_provider_target("email", " fixture@example.test"),
        Err(AccountError::Invalid)
    );
    assert_eq!(validate_provider_target("apple", ""), Ok(()));
    assert_eq!(
        validate_provider_target("apple", "unexpected-target"),
        Err(AccountError::Invalid)
    );
    assert_eq!(
        validate_login("challenge", "１２３４５６"),
        Err(AccountError::Invalid)
    );
    assert_eq!(
        validate_apple_login("challenge", "identity-token\n"),
        Err(AccountError::Invalid)
    );
    assert_eq!(
        validate_google_login("challenge", "4/0Afixture-code"),
        Ok(())
    );
    for code in ["", "4/0A fixture", "4/0A\u{1}", "码"] {
        assert_eq!(
            validate_google_login("challenge", code),
            Err(AccountError::Invalid)
        );
    }
    assert_eq!(
        validate_google_login("challenge", &"a".repeat(2049)),
        Err(AccountError::Invalid)
    );
    assert_eq!(
        validate_login_request("challenge", "4/0Afixture-code"),
        Ok(())
    );
    assert_eq!(validate_login_request("challenge", "123456"), Ok(()));
    let mut invalid = tokens(b'a', b'b', 900);
    invalid.access_token = token(b'A');
    assert_eq!(validate_tokens(&invalid), Err(AccountError::Unavailable));

    let mut unbounded = tokens(b'a', b'b', 86_400 * 30 + 1);
    assert_eq!(validate_tokens(&unbounded), Err(AccountError::Unavailable));
    unbounded.expires_in = 86_400 * 30;
    assert!(validate_tokens(&unbounded).is_ok());
}

#[test]
fn rejects_persisted_session_expiry_beyond_thirty_days() {
    let storage = MemoryStorage::default();
    installed(&storage, u64::MAX);
    let session = BackendAccountSession::new(FakeApi::new(), storage);
    assert_eq!(session.status(), Err(AccountError::Storage));
}

#[test]
fn account_preferences_validate_and_merge_preserves_other_platforms() {
    let base = AccountPreferences {
        revision: 42,
        settings: BTreeMap::from([
            (
                "input.schema".into(),
                AccountPreferenceValue::String("quanpin".into()),
            ),
            (
                "platform.ios.nine_key".into(),
                AccountPreferenceValue::Boolean(true),
            ),
        ]),
    };
    let schema = AccountPreferenceSchema {
        fields: BTreeMap::from([
            (
                "input.schema".into(),
                AccountPreferenceField {
                    value_type: "string".into(),
                },
            ),
            (
                "platform.android.nine_key".into(),
                AccountPreferenceField {
                    value_type: "boolean".into(),
                },
            ),
        ]),
        maximum_bytes: 65_536,
        update_mode: "replace".into(),
        revision_required: true,
    };
    let replacing = BTreeMap::from([
        (
            "input.schema".into(),
            AccountPreferenceValue::String("shuangpin".into()),
        ),
        (
            "platform.android.nine_key".into(),
            AccountPreferenceValue::Boolean(false),
        ),
    ]);
    let merged = merge_account_preferences(&base, &replacing, &schema).unwrap();
    assert_eq!(merged.revision, 42);
    assert_eq!(
        merged.settings["input.schema"],
        AccountPreferenceValue::String("shuangpin".into())
    );
    assert_eq!(
        merged.settings["platform.ios.nine_key"],
        AccountPreferenceValue::Boolean(true)
    );
    assert_eq!(
        merged.settings["platform.android.nine_key"],
        AccountPreferenceValue::Boolean(false)
    );
    assert_eq!(
        merge_account_preferences(
            &base,
            &BTreeMap::from([("input.schema".into(), AccountPreferenceValue::Boolean(true),)]),
            &schema
        ),
        Err(AccountError::Invalid)
    );
}

#[test]
fn account_preferences_keep_photo_sized_strings_within_the_negotiated_limit() {
    let photo = "A".repeat(4 * 512_000_usize.div_ceil(3));
    let design = format!(r#"{{"photo":"{photo}"}}"#);
    let key = "platform.harmony.custom_keyboard_skin";
    let base = AccountPreferences {
        revision: 1,
        settings: BTreeMap::new(),
    };
    let mut schema = AccountPreferenceSchema {
        fields: BTreeMap::from([(
            key.into(),
            AccountPreferenceField {
                value_type: "string".into(),
            },
        )]),
        maximum_bytes: MAX_JSON_BYTES,
        update_mode: "replace".into(),
        revision_required: true,
    };
    let replacing = BTreeMap::from([(key.into(), AccountPreferenceValue::String(design.clone()))]);

    let merged = merge_account_preferences(&base, &replacing, &schema).unwrap();
    assert_eq!(merged.settings[key], AccountPreferenceValue::String(design));

    schema.maximum_bytes = 65_536;
    assert_eq!(
        merge_account_preferences(&base, &replacing, &schema),
        Err(AccountError::Invalid)
    );
}

#[test]
fn account_preferences_refresh_after_unauthorized_and_preserve_revision_conflicts() {
    let storage = MemoryStorage::default();
    installed(&storage, valid_future_expiry());
    let api = FakeApi::new();
    let refreshes = Arc::clone(&api.refreshes);
    let session = BackendAccountSession::new(api, storage);
    let schema = session.preference_schema().unwrap();
    assert!(schema.fields.contains_key("input.schema"));
    let cloud = session.preferences().unwrap();
    assert_eq!(cloud.revision, 42);
    let updated = session
        .put_preferences(&cloud)
        .expect("refresh should make the write succeed");
    assert_eq!(updated.revision, 43);
    assert_eq!(refreshes.load(Ordering::SeqCst), 1);
    assert_eq!(
        AccountError::from_status(StatusCode::CONFLICT),
        AccountError::Conflict
    );
    assert_eq!(AccountError::Conflict.code(), "account_conflict");
}

#[test]
fn refreshes_once_for_concurrent_callers() {
    let storage = MemoryStorage::default();
    installed(&storage, 0);
    let gate = Arc::new((Mutex::new(false), Condvar::new()));
    let mut api = FakeApi::new();
    api.refresh_gate = Some(Arc::clone(&gate));
    let count = Arc::clone(&api.refreshes);
    let session = Arc::new(BackendAccountSession::new(api, storage));
    let handles: Vec<_> = (0..8)
        .map(|_| {
            let session = Arc::clone(&session);
            thread::spawn(move || session.access_token(None))
        })
        .collect();
    while count.load(Ordering::SeqCst) == 0 {
        thread::yield_now();
    }
    let (lock, ready) = &*gate;
    *lock.lock().unwrap() = true;
    ready.notify_all();
    let values: Vec<_> = handles
        .into_iter()
        .map(|handle| handle.join().unwrap().unwrap())
        .collect();
    assert_eq!(count.load(Ordering::SeqCst), 1);
    assert!(values.iter().all(|value| value == &token(b'c')));
}

#[test]
fn unauthorized_refresh_clears_storage() {
    let storage = MemoryStorage::default();
    installed(&storage, 0);
    let api = FakeApi::new();
    api.reject_refresh.store(true, Ordering::SeqCst);
    let session = BackendAccountSession::new(api, storage.clone());
    assert_eq!(session.access_token(None), Err(AccountError::Unauthorized));
    assert!(storage.load().unwrap().is_none());
    assert_eq!(session.status().unwrap(), None);
}

#[test]
fn late_refresh_cannot_restore_forgotten_session() {
    let storage = MemoryStorage::default();
    installed(&storage, 0);
    let gate = Arc::new((Mutex::new(false), Condvar::new()));
    let mut api = FakeApi::new();
    api.refresh_gate = Some(Arc::clone(&gate));
    let count = Arc::clone(&api.refreshes);
    let session = Arc::new(BackendAccountSession::new(api, storage.clone()));
    let worker = {
        let session = Arc::clone(&session);
        thread::spawn(move || session.access_token(None))
    };
    while count.load(Ordering::SeqCst) == 0 {
        thread::yield_now();
    }
    session.forget().unwrap();
    let (lock, ready) = &*gate;
    *lock.lock().unwrap() = true;
    ready.notify_all();
    assert_eq!(worker.join().unwrap(), Err(AccountError::Cancelled));
    assert!(storage.load().unwrap().is_none());
}

#[test]
fn sign_out_does_not_clear_when_shared_lock_cannot_be_taken() {
    let storage = FailingLockStorage::default();
    storage
        .0
        .save(&SavedAccountSession {
            tokens: tokens(b'a', b'b', 900),
            expires_at_unix_ms: valid_future_expiry(),
            session_id: None,
        })
        .unwrap();
    let session = BackendAccountSession::new(FakeApi::new(), storage.clone());

    assert_eq!(session.forget(), Err(AccountError::Unavailable));
    assert_eq!(
        storage.load().unwrap().unwrap().tokens.refresh_token,
        token(b'b'),
        "an unlocked clear could race an in-flight refresh and resurrect the session"
    );
}

#[test]
fn generation_exhaustion_refuses_async_account_operations() {
    let storage = MemoryStorage::default();
    installed(&storage, 0);
    let session = BackendAccountSession::new(FakeApi::new(), storage);
    session.set_generation_for_test(u64::MAX - 1);

    assert_eq!(
        session.sign_in("synthetic-challenge", "123456"),
        Err(AccountError::Unavailable)
    );
    session.set_generation_for_test(u64::MAX);
    assert_eq!(
        session.access_token(Some(&token(b'a'))),
        Err(AccountError::Unavailable)
    );
    session.forget().unwrap();
    assert_eq!(session.status().unwrap(), None);
}

#[test]
fn logout_clears_local_session_before_remote_result() {
    let storage = MemoryStorage::default();
    installed(&storage, valid_future_expiry());
    let session = BackendAccountSession::new(FakeApi::new(), storage.clone());
    session.logout(true).unwrap();
    assert!(storage.load().unwrap().is_none());
    assert_eq!(session.status().unwrap(), None);
}

#[test]
fn logout_remote_failure_still_invalidates_local_identity() {
    let storage = MemoryStorage::default();
    installed(&storage, valid_future_expiry());
    let api = FakeApi::new();
    api.reject_logout.store(true, Ordering::SeqCst);
    let session = BackendAccountSession::new(api, storage);

    assert_eq!(session.logout(true), Err(AccountError::Unavailable));
    assert_eq!(
        session.with_current_identity(|identity| Ok(identity.map(|(user, _)| user.to_owned()))),
        Ok(None)
    );
}

#[test]
fn logout_cleanup_receives_old_identity_even_when_remote_logout_fails() {
    let storage = MemoryStorage::default();
    installed(&storage, valid_future_expiry());
    let api = FakeApi::new();
    api.reject_logout.store(true, Ordering::SeqCst);
    let session = BackendAccountSession::new(api, storage.clone());
    let mut pending_snapshot_owner = Some("fixture-user".to_owned());

    assert_eq!(
        session.logout_with_cleanup(true, |account_id| {
            if pending_snapshot_owner.as_deref() == account_id {
                pending_snapshot_owner = None;
            }
        }),
        Err(AccountError::Unavailable)
    );
    assert_eq!(pending_snapshot_owner, None);
    assert!(storage.load().unwrap().is_none());
}

#[test]
fn switching_accounts_cancels_only_the_previous_snapshot_owner() {
    let storage = MemoryStorage::default();
    let mut previous = tokens(b'a', b'b', 900);
    previous.user.id = "previous-user".into();
    storage
        .save(&SavedAccountSession {
            tokens: previous,
            expires_at_unix_ms: valid_future_expiry(),
            session_id: None,
        })
        .unwrap();
    let session = BackendAccountSession::new(FakeApi::new(), storage.clone());
    let mut cancelled = None;
    assert_eq!(session.status().unwrap().unwrap().id, "previous-user");

    session
        .sign_in_with_cleanup("synthetic-challenge", "123456", |account_id| {
            assert_eq!(
                storage.load().unwrap().unwrap().tokens.user.id,
                "fixture-user"
            );
            cancelled = Some(account_id.to_owned());
        })
        .unwrap();

    assert_eq!(cancelled.as_deref(), Some("previous-user"));
}

#[test]
fn signing_in_again_as_same_account_keeps_its_pending_snapshot() {
    let storage = MemoryStorage::default();
    installed(&storage, valid_future_expiry());
    let session = BackendAccountSession::new(FakeApi::new(), storage);
    let mut cancelled = false;

    session
        .sign_in_with_cleanup("synthetic-challenge", "123456", |_| cancelled = true)
        .unwrap();

    assert!(!cancelled);
}

#[test]
fn stale_logout_does_not_clear_or_cancel_a_new_login() {
    let storage = MemoryStorage::default();
    installed(&storage, 0);
    let gate = Arc::new((Mutex::new(false), Condvar::new()));
    let mut api = FakeApi::new();
    api.refresh_gate = Some(Arc::clone(&gate));
    let started = Arc::clone(&api.refreshes);
    let session = Arc::new(BackendAccountSession::new(api, storage.clone()));
    let cleanup_called = Arc::new(AtomicBool::new(false));
    let worker = {
        let session = Arc::clone(&session);
        let cleanup_called = Arc::clone(&cleanup_called);
        thread::spawn(move || {
            session.logout_with_cleanup(true, |_| {
                cleanup_called.store(true, Ordering::SeqCst);
            })
        })
    };
    while started.load(Ordering::SeqCst) == 0 {
        thread::yield_now();
    }
    session.sign_in("synthetic-challenge", "123456").unwrap();
    let (lock, ready) = &*gate;
    *lock.lock().unwrap() = true;
    ready.notify_all();

    assert_eq!(worker.join().unwrap(), Err(AccountError::Cancelled));
    assert!(!cleanup_called.load(Ordering::SeqCst));
    assert_eq!(session.status().unwrap(), Some(user()));
    assert!(storage.load().unwrap().is_some());
}

#[test]
fn revoked_logout_still_cancels_its_pending_snapshot() {
    let storage = MemoryStorage::default();
    installed(&storage, 0);
    let api = FakeApi::new();
    api.reject_refresh.store(true, Ordering::SeqCst);
    let session = BackendAccountSession::new(api, storage);
    let mut cancelled_owner = None;

    assert_eq!(
        session.logout_with_cleanup(true, |account_id| {
            cancelled_owner = account_id.map(str::to_owned);
        }),
        Err(AccountError::Unauthorized)
    );
    assert_eq!(cancelled_owner.as_deref(), Some("fixture-user"));
    assert_eq!(session.status().unwrap(), None);
}

#[test]
fn delete_and_forget_cleanup_receive_old_identity() {
    let storage = MemoryStorage::default();
    installed(&storage, valid_future_expiry());
    let session = BackendAccountSession::new(FakeApi::new(), storage.clone());
    let mut deleted_owner = Some("fixture-user".to_owned());
    session
        .delete_account_with_cleanup(|account_id| {
            if deleted_owner.as_deref() == account_id {
                deleted_owner = None;
            }
        })
        .unwrap();
    assert_eq!(deleted_owner, None);

    installed(&storage, valid_future_expiry());
    let session = BackendAccountSession::new(FakeApi::new(), storage);
    let mut forgotten_owner = Some("fixture-user".to_owned());
    session
        .forget_with_cleanup(|account_id| {
            if forgotten_owner.as_deref() == account_id {
                forgotten_owner = None;
            }
        })
        .unwrap();
    assert_eq!(forgotten_owner, None);
}

#[test]
fn host_cleanup_runs_after_local_token_is_removed() {
    let storage = MemoryStorage::default();
    installed(&storage, valid_future_expiry());
    let session = BackendAccountSession::new(FakeApi::new(), storage.clone());

    session
        .forget_with_cleanup(|account_id| {
            assert_eq!(account_id, Some("fixture-user"));
            assert!(storage.load().unwrap().is_none());
        })
        .unwrap();
}

#[test]
fn authenticated_operation_is_cancelled_when_session_changes_before_completion() {
    let storage = MemoryStorage::default();
    installed(&storage, valid_future_expiry());
    let gate = Arc::new((Mutex::new(false), Condvar::new()));
    let mut api = FakeApi::new();
    let started = Arc::clone(&api.preferences_started);
    api.preferences_gate = Some(Arc::clone(&gate));
    let session = Arc::new(BackendAccountSession::new(api, storage));
    let worker = {
        let session = Arc::clone(&session);
        thread::spawn(move || session.preferences())
    };
    while !started.load(Ordering::SeqCst) {
        thread::yield_now();
    }
    session.forget().unwrap();
    let (lock, ready) = &*gate;
    *lock.lock().unwrap() = true;
    ready.notify_all();
    assert_eq!(worker.join().unwrap(), Err(AccountError::Cancelled));
}

#[test]
fn account_request_is_cancelled_when_same_user_signs_in_again_before_completion() {
    let storage = MemoryStorage::default();
    installed(&storage, valid_future_expiry());
    let session = Arc::new(BackendAccountSession::new(FakeApi::new(), storage));
    let gate = Arc::new((Mutex::new(false), Condvar::new()));
    let started = Arc::new(AtomicBool::new(false));
    let worker = {
        let session = Arc::clone(&session);
        let gate = Arc::clone(&gate);
        let started = Arc::clone(&started);
        thread::spawn(move || {
            request_with_account_session(&FakeApi::new(), &session, true, |_api, _token| {
                started.store(true, Ordering::SeqCst);
                let (lock, ready) = &*gate;
                let mut open = lock.lock().map_err(|_| AccountError::Unavailable)?;
                while !*open {
                    open = ready.wait(open).map_err(|_| AccountError::Unavailable)?;
                }
                Ok::<_, AccountError>("stale result")
            })
        })
    };
    while !started.load(Ordering::SeqCst) {
        thread::yield_now();
    }
    session.forget().unwrap();
    session.sign_in("synthetic-challenge", "123456").unwrap();
    let (lock, ready) = &*gate;
    *lock.lock().unwrap() = true;
    ready.notify_all();
    assert_eq!(worker.join().unwrap(), Err(AccountError::Cancelled));
}

#[test]
fn shared_account_request_does_not_retry_after_same_user_signs_in_again() {
    let storage = SharedMemoryStorage::default();
    installed(&storage.0, valid_future_expiry());
    let stale = BackendAccountSession::new(FakeApi::new(), storage.clone());
    let replacement = BackendAccountSession::new(FakeApi::new(), storage);
    let attempts = AtomicUsize::new(0);

    let result = request_with_account_session(&FakeApi::new(), &stale, true, |_, _| {
        if attempts.fetch_add(1, Ordering::SeqCst) == 0 {
            replacement
                .sign_in("synthetic-challenge", "123456")
                .unwrap();
            Err(AccountError::Unauthorized)
        } else {
            Ok("stale retry")
        }
    });

    assert_eq!(result, Err(AccountError::Cancelled));
    assert_eq!(attempts.load(Ordering::SeqCst), 1);
}

#[test]
fn shared_account_request_discards_success_after_same_user_signs_in_again() {
    let storage = SharedMemoryStorage::default();
    installed(&storage.0, valid_future_expiry());
    let stale = BackendAccountSession::new(FakeApi::new(), storage.clone());
    let replacement = BackendAccountSession::new(FakeApi::new(), storage);

    let result = request_with_account_session(&FakeApi::new(), &stale, true, |_, _| {
        replacement
            .sign_in("synthetic-challenge", "123456")
            .unwrap();
        Ok("stale result")
    });

    assert_eq!(result, Err(AccountError::Cancelled));
}

#[test]
fn profile_followup_rejects_same_users_new_login_before_request() {
    let storage = SharedMemoryStorage::default();
    installed(&storage.0, valid_future_expiry());
    let api = FakeApi::new();
    let profile_calls = Arc::clone(&api.profile_calls);
    let stale = BackendAccountSession::new(api, storage.clone());
    let (user_id, _, generation) = stale.credentials_with_generation(None, None).unwrap();
    let replacement = BackendAccountSession::new(FakeApi::new(), storage);
    replacement
        .sign_in("synthetic-challenge", "123456")
        .unwrap();

    assert_eq!(
        stale.profile_for_login(Some((&user_id, generation))),
        Err(AccountError::Cancelled)
    );
    assert_eq!(profile_calls.load(Ordering::SeqCst), 0);
}

#[test]
fn shared_logout_does_not_clear_same_users_new_session_while_waiting_for_lock() {
    let inner = MemoryStorage::default();
    installed(&inner, valid_future_expiry());
    let mut replacement = inner.load().unwrap().unwrap();
    replacement.session_id = Some(uuid::Uuid::new_v4());
    let storage = ReplacingLockStorage {
        inner: inner.clone(),
        replacement: replacement.clone(),
        replaced: Arc::new(AtomicBool::new(false)),
    };
    let stale = BackendAccountSession::new(FakeApi::new(), storage);

    assert_eq!(stale.logout(false), Err(AccountError::Cancelled));
    assert_eq!(
        inner.load().unwrap().unwrap().session_id,
        replacement.session_id
    );
}

#[test]
fn a_generation_guard_rejects_a_same_user_relogin_before_local_write() {
    let storage = MemoryStorage::default();
    installed(&storage, valid_future_expiry());
    let session = BackendAccountSession::new(FakeApi::new(), storage);
    let (_, _, generation) = session
        .credentials_with_generation(None, Some("fixture-user"))
        .unwrap();

    session.forget().unwrap();
    session.sign_in("synthetic-challenge", "123456").unwrap();

    let mut wrote = false;
    assert_eq!(
        session.with_generation(generation, Some("fixture-user"), || {
            wrote = true;
            Ok::<_, AccountError>(())
        }),
        Err(AccountError::Cancelled)
    );
    assert!(
        !wrote,
        "a stale account operation must not reach its local write"
    );

    let cloud = AccountPreferences {
        revision: 1,
        settings: BTreeMap::new(),
    };
    assert_eq!(
        session.put_preferences_with_generation(&cloud, generation, "fixture-user"),
        Err(AccountError::Cancelled)
    );
}

#[test]
fn current_identity_guard_tracks_same_user_relogin() {
    let storage = MemoryStorage::default();
    installed(&storage, valid_future_expiry());
    let session = BackendAccountSession::new(FakeApi::new(), storage);
    let original = session
        .with_current_identity(|identity| {
            Ok(identity.map(|(user, generation)| (user.to_owned(), generation)))
        })
        .unwrap()
        .unwrap();

    session.forget().unwrap();
    assert_eq!(
        session.with_current_identity(|identity| Ok(identity.map(|(user, _)| user.to_owned()))),
        Ok(None)
    );
    session.sign_in("synthetic-challenge", "123456").unwrap();
    let current = session
        .with_current_identity(|identity| {
            Ok(identity.map(|(user, generation)| (user.to_owned(), generation)))
        })
        .unwrap()
        .unwrap();
    assert_eq!(current.0, original.0);
    assert_ne!(current.1, original.1);
}

#[test]
fn a_shared_logout_during_preference_upload_reports_cancellation() {
    let storage = SharedMemoryStorage::default();
    installed(&storage.0, valid_future_expiry());
    let api = FakeApi::new();
    let gate = Arc::new((Mutex::new(false), Condvar::new()));
    let mut api_for_request = api.clone();
    api_for_request.put_preferences_gate = Some(Arc::clone(&gate));
    let session = Arc::new(BackendAccountSession::new(api_for_request, storage.clone()));
    let (_, _, generation) = session
        .credentials_with_generation(None, Some("fixture-user"))
        .unwrap();
    let cloud = AccountPreferences {
        revision: 1,
        settings: BTreeMap::new(),
    };
    let request_session = Arc::clone(&session);
    let request = thread::spawn(move || {
        request_session.put_preferences_with_generation(&cloud, generation, "fixture-user")
    });
    while !api.put_preferences_started.load(Ordering::SeqCst) {
        thread::yield_now();
    }
    storage.clear().unwrap();
    {
        let (lock, ready) = &*gate;
        *lock.lock().unwrap() = true;
        ready.notify_all();
    }
    assert_eq!(request.join().unwrap(), Err(AccountError::Cancelled));
}

fn serve_once(response: Vec<u8>) -> String {
    let listener = TcpListener::bind("127.0.0.1:0").unwrap();
    let address = listener.local_addr().unwrap();
    thread::spawn(move || {
        let (mut stream, _) = listener.accept().unwrap();
        let mut request = [0_u8; 4096];
        let _ = stream.read(&mut request);
        std::io::Write::write_all(&mut stream, &response).unwrap();
    });
    format!("http://{address}")
}

fn serve_once_and_capture(response: Vec<u8>) -> (String, Receiver<Vec<u8>>) {
    let listener = TcpListener::bind("127.0.0.1:0").unwrap();
    let address = listener.local_addr().unwrap();
    let (sender, receiver) = mpsc::channel();
    thread::spawn(move || {
        let (mut stream, _) = listener.accept().unwrap();
        let mut request = Vec::new();
        let mut buffer = [0_u8; 4096];
        let expected_bytes = loop {
            let read = stream.read(&mut buffer).unwrap();
            assert_ne!(read, 0, "request ended before its headers");
            request.extend_from_slice(&buffer[..read]);
            let Some(header_end) = request.windows(4).position(|bytes| bytes == b"\r\n\r\n") else {
                continue;
            };
            let headers = std::str::from_utf8(&request[..header_end]).unwrap();
            let content_length = headers
                .lines()
                .find_map(|line| {
                    line.strip_prefix("content-length: ")
                        .or_else(|| line.strip_prefix("Content-Length: "))
                })
                .unwrap()
                .parse::<usize>()
                .unwrap();
            break header_end + 4 + content_length;
        };
        while request.len() < expected_bytes {
            let read = stream.read(&mut buffer).unwrap();
            assert_ne!(read, 0, "request ended before its body");
            request.extend_from_slice(&buffer[..read]);
        }
        sender.send(request).unwrap();
        std::io::Write::write_all(&mut stream, &response).unwrap();
    });
    (format!("http://{address}"), receiver)
}

#[test]
fn transport_rejects_redirects() {
    let origin = serve_once(
        b"HTTP/1.1 302 Found\r\nLocation: https://example.test/\r\nContent-Length: 0\r\n\r\n"
            .to_vec(),
    );
    let client = BackendAccountClient::loopback(&origin).unwrap();
    assert_eq!(client.providers(), Err(AccountError::Unavailable));
}

#[test]
fn transport_rejects_oversized_responses() {
    let body = vec![b'x'; MAX_JSON_BYTES + 1];
    let header = format!(
        "HTTP/1.1 200 OK\r\nContent-Length: {}\r\nContent-Type: application/json\r\n\r\n",
        body.len()
    );
    let mut response = header.into_bytes();
    response.extend(body);
    let origin = serve_once(response);
    let client = BackendAccountClient::loopback(&origin).unwrap();
    assert_eq!(client.providers(), Err(AccountError::Unavailable));
}

fn clipboard_request(method: &str, path: &str, body: Option<&str>) -> HttpRequest {
    HttpRequest {
        method: method.into(),
        path: path.into(),
        body: body.map(str::to_owned),
    }
}

#[test]
fn clipboard_transport_hands_error_responses_to_the_driver_with_the_token() {
    let body = r#"{"error":{"code":"clipboard_key_conflict","message":"conflict"}}"#;
    let (origin, captured) = serve_once_and_capture(
        format!(
            "HTTP/1.1 409 Conflict\r\nContent-Length: {}\r\nContent-Type: application/json\r\n\r\n{body}",
            body.len()
        )
        .into_bytes(),
    );
    let client = BackendAccountClient::loopback(&origin).unwrap();
    let response = client
        .clipboard_e2e(
            &clipboard_request(
                "POST",
                "/v1/users/me/clipboard",
                Some(r#"{"ciphertext":"v1.x","key_id":"k","dedup":"d"}"#),
            ),
            &token(b'a'),
        )
        .unwrap();
    assert_eq!(response.status, 409);
    assert_eq!(response.body, body);
    let request = String::from_utf8(captured.recv().unwrap())
        .unwrap()
        .to_lowercase();
    assert!(request.starts_with("post /v1/users/me/clipboard http/1.1\r\n"));
    assert!(request.contains(&format!("authorization: bearer {}\r\n", token(b'a'))));
    assert!(request.ends_with(r#"{"ciphertext":"v1.x","key_id":"k","dedup":"d"}"#));
}

#[test]
fn clipboard_transport_fits_a_full_page_of_ciphertext_but_stays_bounded() {
    let page = |bytes: usize| {
        let body = "x".repeat(bytes);
        format!(
            "HTTP/1.1 200 OK\r\nContent-Length: {}\r\nContent-Type: application/json\r\n\r\n{body}",
            body.len()
        )
        .into_bytes()
    };
    let list = clipboard_request("GET", "/v1/users/me/clipboard", None);
    // 50 条、每条 16384 个字符的密文再加上其余字段，超过其他账号请求的 1 MiB。
    let full = MAX_JSON_BYTES + 512 * 1024;
    let client = BackendAccountClient::loopback(&serve_once(page(full))).unwrap();
    assert_eq!(
        client
            .clipboard_e2e(&list, &token(b'a'))
            .unwrap()
            .body
            .len(),
        full
    );
    let client = BackendAccountClient::loopback(&serve_once(page(
        super::clipboard::MAX_CLIPBOARD_RESPONSE_BYTES + 1,
    )))
    .unwrap();
    assert_eq!(
        client.clipboard_e2e(&list, &token(b'a')),
        Err(AccountError::Unavailable)
    );
}

#[test]
fn clipboard_transport_only_sends_clipboard_paths() {
    let client = BackendAccountClient::loopback("http://127.0.0.1:9").unwrap();
    for (method, path) in [
        ("GET", "/v1/users/me/profile"),
        ("GET", "/v1/users/me/clipboardx"),
        ("GET", "/v1/users/me/clipboard/../profile"),
        ("PATCH", "/v1/users/me/clipboard"),
        ("GET", "https://example.test/v1/users/me/clipboard"),
    ] {
        assert_eq!(
            client.clipboard_e2e(&clipboard_request(method, path, None), &token(b'a')),
            Err(AccountError::Invalid),
            "{method} {path}"
        );
    }
}

#[test]
fn restores_dictionary_snapshot_only_after_a_new_cloud_revision() {
    let body = serde_json::json!({ "revision": 8, "reset": true }).to_string();
    let response = format!(
        "HTTP/1.1 200 OK\r\nContent-Length: {}\r\nContent-Type: application/json\r\n\r\n{}",
        body.len(),
        body
    );
    let client = BackendAccountClient::loopback(&serve_once(response.into_bytes())).unwrap();
    let result = client
        .restore_dictionary_snapshot(b"{\"type\":\"header\"}\n", 7, &token(b'a'))
        .unwrap();
    assert_eq!(
        result,
        AccountDictionarySnapshotRestore {
            revision: 8,
            reset: true
        }
    );

    let body = serde_json::json!({ "revision": 8, "reset": false }).to_string();
    let response = format!(
        "HTTP/1.1 200 OK\r\nContent-Length: {}\r\nContent-Type: application/json\r\n\r\n{}",
        body.len(),
        body
    );
    let client = BackendAccountClient::loopback(&serve_once(response.into_bytes())).unwrap();
    assert_eq!(
        client.restore_dictionary_snapshot(b"snapshot", 7, &token(b'a')),
        Err(AccountError::Unavailable)
    );
}

#[test]
fn streams_dictionary_snapshot_file_with_exact_body_and_media_type() {
    let body = serde_json::json!({ "revision": 8, "reset": true }).to_string();
    let response = format!(
        "HTTP/1.1 200 OK\r\nContent-Length: {}\r\nContent-Type: application/json\r\n\r\n{}",
        body.len(),
        body
    );
    let (origin, request) = serve_once_and_capture(response.into_bytes());
    let directory = tempfile::tempdir().unwrap();
    let snapshot = directory.path().join("fixture.ndjson");
    let contents = b"{\"type\":\"header\"}\n{\"type\":\"footer\"}\n";
    std::fs::write(&snapshot, contents).unwrap();

    let client = BackendAccountClient::loopback(&origin).unwrap();
    assert_eq!(
        client
            .restore_dictionary_snapshot_file(&snapshot, 7, &token(b'a'))
            .unwrap(),
        AccountDictionarySnapshotRestore {
            revision: 8,
            reset: true,
        }
    );

    let request = request.recv().unwrap();
    let header_end = request
        .windows(4)
        .position(|bytes| bytes == b"\r\n\r\n")
        .unwrap();
    let headers = std::str::from_utf8(&request[..header_end]).unwrap();
    assert!(headers.starts_with("PUT /v1/users/me/dictionary/snapshot?revision=7 HTTP/1.1\r\n"));
    assert!(headers.contains("content-type: application/x-ndjson\r\n"));
    assert!(headers.contains(&format!("content-length: {}\r\n", contents.len())));
    assert_eq!(&request[header_end + 4..], contents);
}

#[cfg(unix)]
#[test]
fn dictionary_snapshot_to_file_rejects_symlinked_parent() {
    use std::os::unix::fs::symlink;

    let directory = tempfile::tempdir().unwrap();
    let target = tempfile::tempdir().unwrap();
    let linked = directory.path().join("linked");
    symlink(target.path(), &linked).unwrap();
    let destination = linked.join("snapshot.ndjson");
    let client = BackendAccountClient::loopback("http://127.0.0.1:9").unwrap();

    assert_eq!(
        client.dictionary_snapshot_to_file(&destination, &token(b'a')),
        Err(AccountError::Invalid)
    );
    assert!(!target.path().join("snapshot.ndjson").exists());
}

#[test]
fn dictionary_snapshot_file_restore_validates_file_and_revision_bounds() {
    let directory = tempfile::tempdir().unwrap();
    let empty = directory.path().join("empty.ndjson");
    std::fs::write(&empty, []).unwrap();
    let oversized = directory.path().join("oversized.ndjson");
    std::fs::File::create(&oversized)
        .unwrap()
        .set_len(MAX_DICTIONARY_SNAPSHOT_BYTES as u64 + 1)
        .unwrap();
    let client = BackendAccountClient::loopback("http://127.0.0.1:9").unwrap();

    for path in [
        Path::new("relative.ndjson"),
        empty.as_path(),
        oversized.as_path(),
    ] {
        assert_eq!(
            client.restore_dictionary_snapshot_file(path, 7, &token(b'a')),
            Err(AccountError::Invalid)
        );
    }
    assert_eq!(
        client.restore_dictionary_snapshot_file(&empty, -1, &token(b'a')),
        Err(AccountError::Invalid)
    );
    assert_eq!(
        client.restore_dictionary_snapshot_file(&empty, 7, "short"),
        Err(AccountError::Invalid)
    );
}

#[cfg(unix)]
#[test]
fn dictionary_snapshot_file_restore_rejects_symlink() {
    use std::os::unix::fs::symlink;

    let directory = tempfile::tempdir().unwrap();
    let target = directory.path().join("target.ndjson");
    std::fs::write(&target, b"synthetic snapshot\n").unwrap();
    let link = directory.path().join("link.ndjson");
    symlink(&target, &link).unwrap();
    let client = BackendAccountClient::loopback("http://127.0.0.1:9").unwrap();

    assert_eq!(
        client.restore_dictionary_snapshot_file(&link, 7, &token(b'a')),
        Err(AccountError::Invalid)
    );
}

#[cfg(unix)]
#[test]
fn dictionary_snapshot_file_restore_rejects_symlinked_parent() {
    use std::os::unix::fs::symlink;

    let directory = tempfile::tempdir().unwrap();
    let target = tempfile::tempdir().unwrap();
    let linked = directory.path().join("linked");
    symlink(target.path(), &linked).unwrap();
    let snapshot = linked.join("snapshot.ndjson");
    std::fs::write(
        target.path().join("snapshot.ndjson"),
        b"synthetic snapshot\n",
    )
    .unwrap();
    let client = BackendAccountClient::loopback("http://127.0.0.1:9").unwrap();

    assert_eq!(
        client.restore_dictionary_snapshot_file(&snapshot, 7, &token(b'a')),
        Err(AccountError::Invalid)
    );
}

#[test]
fn dictionary_snapshot_file_restore_rejects_nonadvancing_response() {
    let body = serde_json::json!({ "revision": 7, "reset": true }).to_string();
    let response = format!(
        "HTTP/1.1 200 OK\r\nContent-Length: {}\r\nContent-Type: application/json\r\n\r\n{}",
        body.len(),
        body
    );
    let directory = tempfile::tempdir().unwrap();
    let snapshot = directory.path().join("fixture.ndjson");
    std::fs::write(&snapshot, b"fixture\n").unwrap();
    let client = BackendAccountClient::loopback(&serve_once(response.into_bytes())).unwrap();

    assert_eq!(
        client.restore_dictionary_snapshot_file(&snapshot, 7, &token(b'a')),
        Err(AccountError::Unavailable)
    );
}

#[test]
fn dictionary_snapshot_restore_requires_json_response_media_type() {
    let body = serde_json::json!({ "revision": 8, "reset": true }).to_string();
    let response = format!(
        "HTTP/1.1 200 OK\r\nContent-Length: {}\r\nContent-Type: text/plain\r\n\r\n{}",
        body.len(),
        body
    );
    let client = BackendAccountClient::loopback(&serve_once(response.into_bytes())).unwrap();

    assert_eq!(
        client.restore_dictionary_snapshot(b"fixture\n", 7, &token(b'a')),
        Err(AccountError::Unavailable)
    );
}

#[test]
fn account_dictionary_transport_maps_flattened_responses() {
    let id = "0123456789abcdef".repeat(4);
    let page_body = serde_json::json!({
        "entries": [{
            "id": id,
            "kind": "pinyin",
            "code": "ni",
            "word": "fixture",
            "weight": 1,
            "revision": 2
        }],
        "has_more": false,
        "offset": 0
    })
    .to_string();
    let response = format!(
        "HTTP/1.1 200 OK\r\nContent-Length: {}\r\nContent-Type: application/json\r\n\r\n{}",
        page_body.len(),
        page_body
    );
    let client = BackendAccountClient::loopback(&serve_once(response.into_bytes())).unwrap();
    let page = client
        .dictionary(DictionaryKind::Pinyin, "fixture", 0, &token(b'a'))
        .unwrap();
    assert_eq!(page.entries[0].word, "fixture");
    assert_eq!(page.entries[0].revision, 2);

    let change_body = serde_json::json!({
        "revision": 3,
        "previous": null,
        "replacement": {
            "id": "fedcba9876543210fedcba9876543210fedcba9876543210fedcba9876543210",
            "kind": "pinyin",
            "code": "ni",
            "word": "fixture",
            "weight": 1,
            "revision": 3
        }
    })
    .to_string();
    let response = format!(
        "HTTP/1.1 200 OK\r\nContent-Length: {}\r\nContent-Type: application/json\r\n\r\n{}",
        change_body.len(),
        change_body
    );
    let client = BackendAccountClient::loopback(&serve_once(response.into_bytes())).unwrap();
    let change = client
        .add_dictionary(DictionaryKind::Pinyin, "ni", "fixture", 1, &token(b'a'))
        .unwrap();
    assert_eq!(change.revision, 3);
    assert_eq!(change.replacement.unwrap().id.len(), 64);

    let export = b"ni\tfixture\t1\n".to_vec();
    let response = format!(
        "HTTP/1.1 200 OK\r\nContent-Length: {}\r\nContent-Type: text/plain\r\n\r\n",
        export.len()
    )
    .into_bytes()
    .into_iter()
    .chain(export)
    .collect();
    let client = BackendAccountClient::loopback(&serve_once(response)).unwrap();
    let exported = client
        .export_dictionary(DictionaryKind::Pinyin, "standard", &token(b'a'))
        .unwrap();
    assert_eq!(exported.text, "ni\tfixture\t1\n");
    assert_eq!(exported.filename, "dictionary-pinyin.tsv");

    let catalog_body = serde_json::json!({
        "entries": [{
            "kind": "pinyin",
            "code": "ni'hao",
            "word": "你好",
            "weight": 100000
        }],
        "offset": 0,
        "has_more": false,
        "revision": 42,
        "normalized": "ni'hao"
    })
    .to_string();
    let response = format!(
        "HTTP/1.1 200 OK\r\nContent-Length: {}\r\nContent-Type: application/json\r\n\r\n{}",
        catalog_body.len(),
        catalog_body
    );
    let client = BackendAccountClient::loopback(&serve_once(response.into_bytes())).unwrap();
    let catalog = client
        .dictionary_catalog(
            DictionaryKind::Pinyin,
            "nihc",
            0,
            "shuangpin",
            "xiaohe",
            &token(b'a'),
        )
        .unwrap();
    assert_eq!(catalog.revision, 42);
    assert_eq!(catalog.normalized, "ni'hao");

    let change_body = serde_json::json!({
        "revision": 43,
        "previous": null,
        "replacement": null
    })
    .to_string();
    let response = format!(
        "HTTP/1.1 200 OK\r\nContent-Length: {}\r\nContent-Type: application/json\r\n\r\n{}",
        change_body.len(),
        change_body
    );
    let client = BackendAccountClient::loopback(&serve_once(response.into_bytes())).unwrap();
    let change = client
        .edit_dictionary_catalog(DictionaryKind::Pinyin, "ni", "你", 42, None, &token(b'a'))
        .unwrap();
    assert_eq!(change.revision, 43);

    let changes_body = serde_json::json!({
        "changes": [{
            "revision": 44,
            "previous": null,
            "replacement": null
        }],
        "next": 44,
        "has_more": false
    })
    .to_string();
    let response = format!(
        "HTTP/1.1 200 OK\r\nContent-Length: {}\r\nContent-Type: application/json\r\n\r\n{}",
        changes_body.len(),
        changes_body
    );
    let client = BackendAccountClient::loopback(&serve_once(response.into_bytes())).unwrap();
    let changes = client.dictionary_changes(43, 1, &token(b'a')).unwrap();
    assert_eq!(changes.next, 44);
    assert!(!changes.has_more);

    // 更新的版本加的词库种类（用不存在的 `wubi2030` 代表）这一版不认识：那一侧读成没有，改动和修订号照常保留，认识的那一侧照常读出。
    let entry = |kind: &str, revision: i64| {
        serde_json::json!({
            "id": "a".repeat(64),
            "kind": kind,
            "code": "ent",
            "word": "力",
            "weight": 10,
            "revision": revision,
        })
    };
    let changes_body = serde_json::json!({
        "changes": [
            {"revision": 44, "previous": null, "replacement": entry("wubi2030", 44)},
            {"revision": 45, "previous": entry("wubi2030", 44), "replacement": entry("wubi", 45)},
        ],
        "next": 45,
        "has_more": false
    })
    .to_string();
    let response = format!(
        "HTTP/1.1 200 OK\r\nContent-Length: {}\r\nContent-Type: application/json\r\n\r\n{}",
        changes_body.len(),
        changes_body
    );
    let client = BackendAccountClient::loopback(&serve_once(response.into_bytes())).unwrap();
    let changes = client.dictionary_changes(43, 2, &token(b'a')).unwrap();
    assert_eq!(changes.next, 45);
    assert_eq!(changes.changes.len(), 2);
    assert_eq!(changes.changes[0].revision, 44);
    assert_eq!(changes.changes[0].replacement, None);
    assert_eq!(changes.changes[1].previous, None);
    assert_eq!(
        changes.changes[1]
            .replacement
            .as_ref()
            .map(|entry| entry.kind),
        Some(DictionaryKind::Wubi)
    );
    // 种类不是字符串仍是不合规的响应。
    let malformed = serde_json::json!({
        "changes": [{"revision": 44, "previous": null, "replacement": entry("wubi", 44)}],
        "next": 44,
        "has_more": false
    })
    .to_string()
    .replace(r#""kind":"wubi""#, r#""kind":7"#);
    let response = format!(
        "HTTP/1.1 200 OK\r\nContent-Length: {}\r\nContent-Type: application/json\r\n\r\n{}",
        malformed.len(),
        malformed
    );
    let client = BackendAccountClient::loopback(&serve_once(response.into_bytes())).unwrap();
    assert!(client.dictionary_changes(43, 1, &token(b'a')).is_err());

    let snapshot = b"{\"type\":\"header\"}\n".to_vec();
    let response = format!(
        "HTTP/1.1 200 OK\r\nContent-Length: {}\r\nContent-Type: application/x-ndjson\r\n\r\n",
        snapshot.len()
    )
    .into_bytes()
    .into_iter()
    .chain(snapshot)
    .collect();
    let client = BackendAccountClient::loopback(&serve_once(response)).unwrap();
    assert_eq!(
        client.dictionary_snapshot(&token(b'a')).unwrap(),
        b"{\"type\":\"header\"}\n"
    );

    let snapshot = b"streamed snapshot\n".to_vec();
    let response = format!(
        "HTTP/1.1 200 OK\r\nContent-Length: {}\r\nContent-Type: application/x-ndjson\r\n\r\n",
        snapshot.len()
    )
    .into_bytes()
    .into_iter()
    .chain(snapshot.clone())
    .collect();
    let client = BackendAccountClient::loopback(&serve_once(response)).unwrap();
    let directory = tempfile::tempdir().unwrap();
    let destination = directory.path().join("snapshot.ndjson");
    let size = client
        .dictionary_snapshot_to_file(&destination, &token(b'a'))
        .unwrap();
    assert_eq!(size, snapshot.len() as u64);
    assert_eq!(std::fs::read(destination).unwrap(), snapshot);

    let invalid_changes = serde_json::json!({
        "changes": [{"revision": 44, "previous": null, "replacement": null}],
        "next": 43,
        "has_more": false
    })
    .to_string();
    let response = format!(
        "HTTP/1.1 200 OK\r\nContent-Length: {}\r\nContent-Type: application/json\r\n\r\n{}",
        invalid_changes.len(),
        invalid_changes
    );
    let client = BackendAccountClient::loopback(&serve_once(response.into_bytes())).unwrap();
    assert_eq!(
        client.dictionary_changes(43, 1, &token(b'a')),
        Err(AccountError::Unavailable)
    );
    assert_eq!(
        client.dictionary_changes(-1, 1, &token(b'a')),
        Err(AccountError::Invalid)
    );
}

#[test]
fn validates_candidate_transport_boundaries() {
    let query = AccountCandidateQuery {
        text: "nihc".into(),
        kind: "pinyin".into(),
        scheme: "shuangpin".into(),
        profile: "xiaohe".into(),
        limit: 100,
    };
    assert!(validate_candidate_query(&query).is_ok());
    assert!(validate_candidate_query(&AccountCandidateQuery {
        text: "".into(),
        ..query.clone()
    })
    .is_err());
    assert!(validate_ranking_arguments(&query, 42, "pin", 1, 1).is_ok());
    assert!(validate_ranking_arguments(
        &AccountCandidateQuery {
            kind: "quick".into(),
            ..query.clone()
        },
        42,
        "pin",
        1,
        1
    )
    .is_err());
    assert!(validate_candidate_value(&query, "nihc", "你好").is_ok());
    assert!(validate_candidate_value(&query, "", "你好").is_err());
}

#[test]
fn account_candidate_transport_maps_canonical_and_fixed_state() {
    let candidate_body = serde_json::json!({
        "candidates": [{
            "code": "nihc",
            "word": "你好",
            "weight": 10,
            "canonical_pinyin": "ni'hao"
        }],
        "context": "server:context",
        "revision": 42
    })
    .to_string();
    let response = format!(
        "HTTP/1.1 200 OK\r\nContent-Length: {}\r\nContent-Type: application/json\r\n\r\n{}",
        candidate_body.len(),
        candidate_body
    );
    let client = BackendAccountClient::loopback(&serve_once(response.into_bytes())).unwrap();
    let query = AccountCandidateQuery {
        text: "nihc".into(),
        kind: "pinyin".into(),
        scheme: "shuangpin".into(),
        profile: "xiaohe".into(),
        limit: 100,
    };
    let candidates = client.personal_candidates(&query, &token(b'a')).unwrap();
    assert_eq!(candidates.candidates[0].mutation_code(), "ni'hao");

    let ranking_body = serde_json::json!({
        "revision": 43,
        "changed": true,
        "selection": { "count": 0 }
    })
    .to_string();
    let response = format!(
        "HTTP/1.1 200 OK\r\nContent-Length: {}\r\nContent-Type: application/json\r\n\r\n{}",
        ranking_body.len(),
        ranking_body
    );
    let client = BackendAccountClient::loopback(&serve_once(response.into_bytes())).unwrap();
    let ranking = client
        .rank_candidate(
            &query,
            "ni'hao",
            "你好",
            42,
            "pin",
            1,
            1,
            false,
            &token(b'a'),
        )
        .unwrap();
    assert!(ranking.changed);
    assert_eq!(ranking.revision, 43);

    let positions_body = serde_json::json!({
        "positions": [{
            "context": "server:context",
            "code": "ni'hao",
            "word": "你好",
            "position": 1
        }],
        "offset": 0,
        "has_more": false
    })
    .to_string();
    let response = format!(
        "HTTP/1.1 200 OK\r\nContent-Length: {}\r\nContent-Type: application/json\r\n\r\n{}",
        positions_body.len(),
        positions_body
    );
    let client = BackendAccountClient::loopback(&serve_once(response.into_bytes())).unwrap();
    let positions = client
        .fixed_positions("server:context", 0, &token(b'a'))
        .unwrap();
    assert_eq!(positions.positions[0].position, 1);

    let revision_body = r#"{"revision":44}"#;
    let response = format!(
        "HTTP/1.1 200 OK\r\nContent-Length: {}\r\nContent-Type: application/json\r\n\r\n{}",
        revision_body.len(),
        revision_body
    );
    let client = BackendAccountClient::loopback(&serve_once(response.into_bytes())).unwrap();
    let revision = client
        .set_fixed_position("server:context", "ni'hao", "你好", None, 43, &token(b'a'))
        .unwrap();
    assert_eq!(revision.revision, 44);
}

#[test]
fn google_target_accepts_only_the_loopback_callback() {
    for target in [
        "http://127.0.0.1:1024/callback",
        "http://127.0.0.1:53682/callback",
        "http://127.0.0.1:65535/callback",
        "http://[::1]:49152/callback",
    ] {
        assert_eq!(
            validate_provider_target("google", target),
            Ok(()),
            "{target}"
        );
    }
    for target in [
        "",
        "http://127.0.0.1/callback",
        "http://127.0.0.1:1023/callback",
        "http://127.0.0.1:65536/callback",
        "http://127.0.0.1:080/callback",
        "http://127.0.0.1:+8080/callback",
        "http://127.0.0.1:8080/callback/",
        "http://127.0.0.1:8080/callback?next=1",
        "http://127.0.0.1:8080/callback#fragment",
        "http://127.0.0.1:8080/other",
        "http://localhost:8080/callback",
        "http://127.0.0.2:8080/callback",
        "http://user@127.0.0.1:8080/callback",
        "https://127.0.0.1:8080/callback",
        " http://127.0.0.1:8080/callback",
    ] {
        assert_eq!(
            validate_provider_target("google", target),
            Err(AccountError::Invalid),
            "{target}"
        );
    }
    assert_eq!(
        validate_provider_target("email", "http://127.0.0.1:8080/callback"),
        Ok(())
    );
    assert_eq!(
        validate_provider_target("apple", "http://127.0.0.1:8080/callback"),
        Err(AccountError::Invalid)
    );
}

#[test]
fn google_authorization_url_must_redirect_to_this_listener() {
    let target = "http://127.0.0.1:53682/callback";
    let url = google_authorization_url(target, GOOGLE_FIXTURE_STATE);
    assert_eq!(
        google::google_authorization_state(&url, target).as_deref(),
        Ok(GOOGLE_FIXTURE_STATE)
    );
    assert_eq!(
        google::google_authorization_state(&url, "http://127.0.0.1:53683/callback"),
        Err(AccountError::Unavailable)
    );
    for url in [
        google_authorization_url(target, GOOGLE_FIXTURE_STATE)
            .replace("accounts.google.com", "accounts.google.com.evil.test"),
        google_authorization_url(target, GOOGLE_FIXTURE_STATE).replace("https://", "http://"),
        google_authorization_url(target, GOOGLE_FIXTURE_STATE)
            .replace("accounts.google.com/", "accounts.google.com:8443/"),
        google_authorization_url(target, GOOGLE_FIXTURE_STATE) + "#fragment",
        google_authorization_url(target, GOOGLE_FIXTURE_STATE) + "&state=second",
        google_authorization_url(target, ""),
        google_authorization_url(target, GOOGLE_FIXTURE_STATE).replace("state=", "other="),
        google_authorization_url(target, GOOGLE_FIXTURE_STATE) + "&x=\"quoted\"",
        "https://evil.test/o/oauth2/v2/auth?state=fixture".into(),
    ] {
        assert_eq!(
            google::google_authorization_state(&url, target),
            Err(AccountError::Unavailable),
            "{url}"
        );
    }
}

#[test]
fn google_callback_requires_the_path_and_matching_state() {
    use google::{parse_google_callback, GoogleCallback};
    let state = GOOGLE_FIXTURE_STATE;
    assert_eq!(
        parse_google_callback(
            &format!("GET /callback?state={state}&code=4%2F0Afixture&scope=openid HTTP/1.1\r\nHost: 127.0.0.1\r\n\r\n"),
            state
        ),
        GoogleCallback::Code("4/0Afixture".into())
    );
    assert_eq!(
        parse_google_callback(
            &format!("GET /callback?error=access_denied&state={state} HTTP/1.1\r\n\r\n"),
            state
        ),
        GoogleCallback::Failed(AccountError::Cancelled)
    );
    assert_eq!(
        parse_google_callback(
            &format!("GET /callback?state={state} HTTP/1.1\r\n\r\n"),
            state
        ),
        GoogleCallback::Failed(AccountError::Unavailable)
    );
    assert_eq!(
        parse_google_callback(
            &format!("GET /callback?state={state}&code=bad%20code HTTP/1.1\r\n\r\n"),
            state
        ),
        GoogleCallback::Failed(AccountError::Unavailable)
    );
    for head in [
        "GET /favicon.ico HTTP/1.1\r\n\r\n".to_string(),
        format!("GET /callback/extra?state={state}&code=fixture HTTP/1.1\r\n\r\n"),
        format!("POST /callback?state={state}&code=fixture HTTP/1.1\r\n\r\n"),
        "GET /callback?state=other-state&code=fixture HTTP/1.1\r\n\r\n".to_string(),
        "GET /callback?state=other-state&error=access_denied HTTP/1.1\r\n\r\n".to_string(),
        "GET /callback?code=fixture HTTP/1.1\r\n\r\n".to_string(),
        format!("GET /callback?state={state}&state={state}&code=fixture HTTP/1.1\r\n\r\n"),
        format!("GET http://127.0.0.1/callback?state={state}&code=fixture HTTP/1.1\r\n\r\n"),
        String::new(),
        "garbage".to_string(),
    ] {
        assert_eq!(
            parse_google_callback(&head, state),
            GoogleCallback::Ignored,
            "{head}"
        );
    }
}

fn browser_request(target: &str, path_and_query: &str) -> String {
    let address = target
        .strip_prefix("http://")
        .and_then(|rest| rest.strip_suffix("/callback"))
        .unwrap()
        .to_string();
    let mut stream = std::net::TcpStream::connect(address).unwrap();
    std::io::Write::write_all(
        &mut stream,
        format!("GET {path_and_query} HTTP/1.1\r\nHost: 127.0.0.1\r\n\r\n").as_bytes(),
    )
    .unwrap();
    let mut response = String::new();
    stream.read_to_string(&mut response).unwrap();
    response
}

#[test]
fn google_sign_in_waits_for_the_matching_loopback_redirect() {
    let storage = MemoryStorage::default();
    let api = FakeApi::new();
    let session = BackendAccountSession::new(api.clone(), storage.clone());
    let signed_in = session
        .sign_in_google_with_browser(|url| {
            let parsed = Url::parse(url).unwrap();
            let target = parsed
                .query_pairs()
                .find(|(key, _)| key == "redirect_uri")
                .unwrap()
                .1
                .into_owned();
            thread::spawn(move || {
                let favicon = browser_request(&target, "/favicon.ico");
                assert!(favicon.starts_with("HTTP/1.1 404 "));
                let forged = browser_request(&target, "/callback?state=forged&code=attacker");
                assert!(forged.starts_with("HTTP/1.1 404 "));
                let page = browser_request(
                    &target,
                    &format!("/callback?state={GOOGLE_FIXTURE_STATE}&code=4%2F0Afixture-code"),
                );
                assert!(page.starts_with("HTTP/1.1 200 OK\r\n"));
                assert!(page.contains("Content-Type: text/html; charset=utf-8"));
                assert!(page.contains("已收到 Google 授权"));
                assert!(page.contains("请回到水杉输入法"));
                assert!(!page.contains("{{"), "every template placeholder is filled");
                // The page is self-contained: no script runs and nothing is fetched.
                assert!(page.contains("Content-Security-Policy: default-src 'none';"));
                assert!(!page.contains("<script"));
                // The code has not been exchanged yet, so the page must not claim success.
                assert!(!page.contains("登录已完成"));
                assert!(!page.contains("4/0Afixture-code"));
            });
            Ok(())
        })
        .unwrap();
    assert_eq!(signed_in, user());
    assert_eq!(
        api.logins.lock().unwrap().as_slice(),
        [(
            "fixture-challenge".to_string(),
            "4/0Afixture-code".to_string()
        )]
    );
    assert!(storage.load().unwrap().is_some());
}

#[test]
fn google_sign_in_treats_denial_and_timeout_as_cancellation() {
    let api = FakeApi::new();
    let session = BackendAccountSession::new(api.clone(), MemoryStorage::default());
    let denied = session.sign_in_google_with_browser(|url| {
        let parsed = Url::parse(url).unwrap();
        let target = parsed
            .query_pairs()
            .find(|(key, _)| key == "redirect_uri")
            .unwrap()
            .1
            .into_owned();
        thread::spawn(move || {
            let page = browser_request(
                &target,
                &format!("/callback?error=access_denied&state={GOOGLE_FIXTURE_STATE}"),
            );
            assert!(page.contains("已取消"));
        });
        Ok(())
    });
    assert_eq!(denied, Err(AccountError::Cancelled));

    let timed_out = session.sign_in_google_with_timeout(|_| Ok(()), Duration::from_millis(200));
    assert_eq!(timed_out, Err(AccountError::Cancelled));

    let unopened = session.sign_in_google_with_browser(|_| Err(AccountError::Unavailable));
    assert_eq!(unopened, Err(AccountError::Unavailable));
    assert!(api.logins.lock().unwrap().is_empty());
}

#[test]
fn google_sign_in_can_be_cancelled_while_waiting_for_the_browser() {
    let api = FakeApi::new();
    let session = BackendAccountSession::new(api.clone(), MemoryStorage::default());
    let (opened, browser_opened) = mpsc::channel();
    let started = std::time::Instant::now();
    let result = thread::scope(|scope| {
        let session = &session;
        scope.spawn(move || {
            browser_opened.recv().unwrap();
            thread::sleep(Duration::from_millis(200));
            session.cancel_google_sign_in();
        });
        session.sign_in_google_with_browser(|_| {
            opened.send(()).unwrap();
            Ok(())
        })
    });
    assert_eq!(result, Err(AccountError::Cancelled));
    assert!(started.elapsed() < Duration::from_secs(10));
    assert!(api.logins.lock().unwrap().is_empty());
    // Cancelling with nothing in progress is harmless and does not poison the next sign-in.
    session.cancel_google_sign_in();
    let timed_out = session.sign_in_google_with_timeout(|_| Ok(()), Duration::from_millis(200));
    assert_eq!(timed_out, Err(AccountError::Cancelled));
}

#[test]
fn google_wait_leaves_room_for_the_backend_before_the_challenge_expires() {
    use google::google_callback_window;
    assert_eq!(
        google_callback_window(300, GOOGLE_SIGN_IN_TIMEOUT),
        Some(Duration::from_secs(270))
    );
    assert_eq!(
        google_callback_window(3600, GOOGLE_SIGN_IN_TIMEOUT),
        Some(GOOGLE_SIGN_IN_TIMEOUT)
    );
    assert_eq!(
        google_callback_window(300, Duration::from_millis(200)),
        Some(Duration::from_millis(200))
    );
    assert_eq!(google_callback_window(30, GOOGLE_SIGN_IN_TIMEOUT), None);
    assert_eq!(google_callback_window(1, GOOGLE_SIGN_IN_TIMEOUT), None);
}

#[test]
fn a_trickling_loopback_client_cannot_hold_the_listener_past_its_budget() {
    use google::receive_google_callback;
    let listener = TcpListener::bind("127.0.0.1:0").unwrap();
    let address = listener.local_addr().unwrap();
    let stop = Arc::new(AtomicBool::new(false));
    let trickle = {
        let stop = Arc::clone(&stop);
        thread::spawn(move || {
            let mut stream = std::net::TcpStream::connect(address).unwrap();
            while !stop.load(Ordering::SeqCst) {
                if std::io::Write::write_all(&mut stream, b"G").is_err() {
                    break;
                }
                thread::sleep(Duration::from_millis(50));
            }
        })
    };
    let started = std::time::Instant::now();
    let result = receive_google_callback(
        &listener,
        GOOGLE_FIXTURE_STATE,
        started + Duration::from_millis(500),
        &AtomicBool::new(false),
    );
    let elapsed = started.elapsed();
    stop.store(true, Ordering::SeqCst);
    trickle.join().unwrap();
    assert_eq!(result, Err(AccountError::Cancelled));
    assert!(elapsed < Duration::from_secs(2), "{elapsed:?}");
}

#[test]
fn backend_login_forwards_a_google_authorization_code() {
    let body = serde_json::to_string(&tokens(b'a', b'b', 900)).unwrap();
    let response = format!(
        "HTTP/1.1 200 OK\r\nContent-Length: {}\r\nContent-Type: application/json\r\n\r\n{}",
        body.len(),
        body
    );
    let (origin, request) = serve_once_and_capture(response.into_bytes());
    let client = BackendAccountClient::loopback(&origin).unwrap();
    client
        .login("fixture-challenge", "4/0Afixture-code")
        .unwrap();
    let request = String::from_utf8(request.recv().unwrap()).unwrap();
    assert!(request.starts_with("POST /v1/auth/login "));
    assert!(request
        .ends_with(r#"{"challenge_id":"fixture-challenge","credential":"4/0Afixture-code"}"#));
}

#[test]
fn avatar_urls_only_reach_the_bucket_and_google() {
    for url in [
        "https://media.msime.app/avatars/abc.jpg",
        "https://lh3.googleusercontent.com/a/person=s96-c",
        "https://googleusercontent.com/a",
    ] {
        assert!(account_avatar_url_allowed(url), "{url}");
    }
    for url in [
        "http://media.msime.app/avatars/abc.jpg",
        "https://media.msime.app:8443/avatars/abc.jpg",
        "https://user@media.msime.app/avatars/abc.jpg",
        "https://evilgoogleusercontent.com/a",
        "https://msime.app/avatars/abc.jpg",
        "https://example.test/a.png",
        "not a url",
    ] {
        assert!(!account_avatar_url_allowed(url), "{url}");
    }
    assert!(account_avatar_is_uploaded(
        "https://media.msime.app/avatars/abc.jpg"
    ));
    assert!(!account_avatar_is_uploaded(
        "https://lh3.googleusercontent.com/a/person=s96-c"
    ));
}

#[test]
fn avatar_uploads_are_read_by_their_contents() {
    let directory = tempfile::tempdir().unwrap();
    let png = directory.path().join("picked.png");
    std::fs::write(&png, b"\x89PNG\r\n\x1a\nrest-of-png").unwrap();
    // A JPEG named .png is still a JPEG: the bytes decide, not the name.
    let jpeg = directory.path().join("photo.png");
    std::fs::write(&jpeg, [0xff, 0xd8, 0xff, 0xe0, 1, 2, 3]).unwrap();
    assert_eq!(
        read_account_avatar_upload(&png).unwrap().content_type,
        "image/png"
    );
    assert_eq!(
        read_account_avatar_upload(&jpeg).unwrap().content_type,
        "image/jpeg"
    );
    let gif = directory.path().join("anim.gif");
    std::fs::write(&gif, b"GIF89a....").unwrap();
    let webp = directory.path().join("still.webp");
    std::fs::write(&webp, b"RIFF\0\0\0\0WEBPVP8 ").unwrap();
    let large = directory.path().join("large.png");
    let mut oversized = b"\x89PNG\r\n\x1a\n".to_vec();
    oversized.resize(MAX_ACCOUNT_AVATAR_UPLOAD_BYTES as usize + 1, 0);
    std::fs::write(&large, oversized).unwrap();
    let empty = directory.path().join("empty.png");
    std::fs::write(&empty, b"").unwrap();
    for path in [&gif, &webp, &large, &empty, directory.path()] {
        assert_eq!(
            read_account_avatar_upload(path),
            Err(AccountError::Invalid),
            "{path:?}"
        );
    }
    // A symlink needs privileges on Windows; the symlink cases run on unix only.
    #[cfg(unix)]
    {
        let link = directory.path().join("link.png");
        msime_path_trust::untrusted_symlink(&png, &link).unwrap();
        let outside = tempfile::tempdir().unwrap();
        let outside_png = outside.path().join("outside.png");
        std::fs::write(&outside_png, b"\x89PNG\r\n\x1a\nexternal").unwrap();
        let linked_parent = directory.path().join("linked-parent");
        msime_path_trust::untrusted_symlink(outside.path(), &linked_parent).unwrap();
        let nested_link = linked_parent.join("outside.png");
        assert_eq!(
            read_account_avatar_upload(&link),
            Err(AccountError::Invalid)
        );
        assert_eq!(
            read_account_avatar_upload(&nested_link),
            Err(AccountError::Invalid)
        );
    }
    assert_eq!(
        read_account_avatar_upload(Path::new("relative.png")),
        Err(AccountError::Invalid)
    );
}

#[test]
fn avatar_upload_sends_the_image_itself_and_removal_deletes() {
    let image = AccountAvatarImage {
        content_type: "image/png",
        bytes: b"\x89PNG\r\n\x1a\nsynthetic".to_vec(),
    };
    let body = r#"{"user":{"id":"u","display_name":"n","created_at":"c"},"identities":[]}"#;
    let response = format!(
        "HTTP/1.1 200 OK\r\nContent-Length: {}\r\nContent-Type: application/json\r\n\r\n{}",
        body.len(),
        body
    );
    let (origin, request) = serve_once_and_capture(response.into_bytes());
    let client = BackendAccountClient::loopback(&origin).unwrap();
    client.upload_avatar(&image, &token(b'a')).unwrap();
    let request = request.recv().unwrap();
    let text = String::from_utf8_lossy(&request).to_lowercase();
    assert!(
        text.starts_with("put /v1/users/me/avatar http/1.1\r\n"),
        "{text}"
    );
    assert!(text.contains("\r\ncontent-type: image/png\r\n"));
    assert!(text.contains(&format!("\r\nauthorization: bearer {}\r\n", token(b'a'))));
    assert!(request.ends_with(&image.bytes));

    // Refused locally before any request: a GIF, an empty body and an oversized one.
    for bad in [
        AccountAvatarImage {
            content_type: "image/gif",
            bytes: b"GIF89a".to_vec(),
        },
        AccountAvatarImage {
            content_type: "image/png",
            bytes: Vec::new(),
        },
        AccountAvatarImage {
            content_type: "image/jpeg",
            bytes: vec![0; MAX_ACCOUNT_AVATAR_UPLOAD_BYTES as usize + 1],
        },
    ] {
        assert_eq!(
            client.upload_avatar(&bad, &token(b'a')),
            Err(AccountError::Invalid)
        );
    }

    // A DELETE has no body and so no Content-Length, which `serve_once_and_capture` expects; reading up to the end of the headers is enough here.
    let listener = TcpListener::bind("127.0.0.1:0").unwrap();
    let origin = format!("http://{}", listener.local_addr().unwrap());
    let (sender, received) = mpsc::channel();
    thread::spawn(move || {
        let (mut stream, _) = listener.accept().unwrap();
        let mut request = Vec::new();
        let mut buffer = [0_u8; 1024];
        while !request.windows(4).any(|bytes| bytes == b"\r\n\r\n") {
            let read = stream.read(&mut buffer).unwrap();
            assert_ne!(read, 0, "request ended before its headers");
            request.extend_from_slice(&buffer[..read]);
        }
        sender.send(request).unwrap();
        std::io::Write::write_all(
            &mut stream,
            b"HTTP/1.1 204 No Content\r\nContent-Length: 0\r\n\r\n",
        )
        .unwrap();
    });
    let client = BackendAccountClient::loopback(&origin).unwrap();
    client.delete_avatar(&token(b'b')).unwrap();
    let request = String::from_utf8(received.recv().unwrap()).unwrap();
    assert!(
        request.starts_with("DELETE /v1/users/me/avatar HTTP/1.1\r\n"),
        "{request}"
    );
}

#[test]
fn user_profile_fields_are_optional_and_bounded() {
    // A session saved before the fields existed still loads.
    let old: AccountUser =
        serde_json::from_str(r#"{"id":"u","display_name":"n","created_at":"c"}"#).unwrap();
    assert_eq!((old.email, old.avatar_url), (None, None));
    let current: AccountUser = serde_json::from_str(
        r#"{"id":"u","display_name":"n","created_at":"c","email":"a@example.test","avatar_url":"https://media.msime.app/avatars/x.jpg"}"#,
    )
    .unwrap();
    assert_eq!(current.email.as_deref(), Some("a@example.test"));
    // Absent fields stay absent when the session is written back.
    let written = serde_json::to_value(user()).unwrap();
    assert!(written.get("email").is_none() && written.get("avatar_url").is_none());
    let mut long = user();
    long.avatar_url = Some(format!("https://media.msime.app/{}", "a".repeat(2048)));
    assert_eq!(validate_user(&long), Err(AccountError::Invalid));
    let image = AccountAvatarImage {
        content_type: "image/jpeg",
        bytes: vec![1, 2, 3],
    };
    assert_eq!(image.data_url(), "data:image/jpeg;base64,AQID");
}

/// The backend's refresh contract: each refresh token works once, and presenting a spent one revokes the session (`msime-cloud` `Store.Refresh`).
#[derive(Clone)]
struct RotatingBackend {
    state: Arc<Mutex<RotatingState>>,
    /// Runs inside `refresh` before it answers, standing in for another process that writes the store without taking the lock.
    during_refresh: Option<Arc<dyn Fn() + Send + Sync>>,
}

struct RotatingState {
    current: Option<String>,
    next: u8,
    refreshes: usize,
    revoked: bool,
}

impl RotatingBackend {
    fn new(refresh_token: &str) -> Self {
        Self {
            state: Arc::new(Mutex::new(RotatingState {
                current: Some(refresh_token.into()),
                next: 0,
                refreshes: 0,
                revoked: false,
            })),
            during_refresh: None,
        }
    }
}

impl AccountApi for RotatingBackend {
    fn providers(&self) -> Result<HashMap<String, bool>, AccountError> {
        Ok(HashMap::new())
    }

    fn challenge(&self, _provider: &str, _target: &str) -> Result<AccountChallenge, AccountError> {
        Err(AccountError::Unavailable)
    }

    fn login(&self, _challenge: &str, _credential: &str) -> Result<AccountTokens, AccountError> {
        Err(AccountError::Unavailable)
    }

    fn refresh(&self, refresh_token: &str) -> Result<AccountTokens, AccountError> {
        if let Some(hook) = &self.during_refresh {
            hook();
        }
        let mut state = self.state.lock().unwrap();
        state.refreshes += 1;
        if state.current.as_deref() != Some(refresh_token) {
            state.current = None;
            state.revoked = true;
            return Err(AccountError::Unauthorized);
        }
        const HEX: &[u8; 16] = b"0123456789abcdef";
        let access = HEX[usize::from(state.next % 16)];
        let refresh = HEX[usize::from((state.next + 8) % 16)];
        state.next += 1;
        state.current = Some(token(refresh));
        Ok(tokens(access, refresh, 900))
    }

    fn profile(&self, _access_token: &str) -> Result<AccountProfile, AccountError> {
        Err(AccountError::Unavailable)
    }

    fn rename(&self, _display_name: &str, _access_token: &str) -> Result<(), AccountError> {
        Err(AccountError::Unavailable)
    }

    fn logout(&self, _access_token: &str, _all: bool) -> Result<(), AccountError> {
        Ok(())
    }

    fn delete_account(&self, _access_token: &str) -> Result<(), AccountError> {
        Err(AccountError::Unavailable)
    }
}

fn expired_session() -> SavedAccountSession {
    SavedAccountSession {
        tokens: tokens(b'a', b'b', 900),
        expires_at_unix_ms: 1,
        session_id: None,
    }
}

fn session_file(directory: &Path) -> FileAccountSessionStorage {
    FileAccountSessionStorage::new(directory, AccountSessionFileLayout::Apple)
}

#[test]
fn a_session_shared_through_the_file_is_not_refreshed_from_a_spent_token() {
    let directory = tempfile::tempdir().unwrap();
    session_file(directory.path())
        .save(&expired_session())
        .unwrap();
    let backend = RotatingBackend::new(&token(b'b'));
    // The settings app and the input method, each with its own copy of the session in memory.
    let settings = BackendAccountSession::new(backend.clone(), session_file(directory.path()));
    let input_method = BackendAccountSession::new(backend.clone(), session_file(directory.path()));
    assert!(settings.status().unwrap().is_some());

    let rotated = input_method.access_token(None).unwrap();
    // Before the fix the settings app refreshed from the token the input method had already spent, the backend revoked the session, and the settings app deleted it.
    assert_eq!(settings.access_token(None).unwrap(), rotated);

    let state = backend.state.lock().unwrap();
    assert_eq!(state.refreshes, 1);
    assert!(!state.revoked);
    drop(state);
    assert!(session_file(directory.path()).load().unwrap().is_some());
}

#[test]
fn a_rejected_refresh_keeps_a_session_another_process_saved_meanwhile() {
    let directory = tempfile::tempdir().unwrap();
    session_file(directory.path())
        .save(&expired_session())
        .unwrap();
    let mut backend = RotatingBackend::new(&token(b'f'));
    let other = directory.path().to_path_buf();
    backend.during_refresh = Some(Arc::new(move || {
        session_file(&other)
            .save(&SavedAccountSession {
                tokens: tokens(b'c', b'f', 900),
                expires_at_unix_ms: valid_future_expiry(),
                session_id: None,
            })
            .unwrap();
    }));
    let session = BackendAccountSession::new(backend, session_file(directory.path()));

    assert_eq!(session.access_token(None).unwrap(), token(b'c'));
    let kept = session_file(directory.path()).load().unwrap().unwrap();
    assert_eq!(kept.tokens.refresh_token, token(b'f'));
}

#[test]
fn signing_out_in_one_process_signs_out_the_other() {
    let directory = tempfile::tempdir().unwrap();
    session_file(directory.path())
        .save(&expired_session())
        .unwrap();
    let backend = RotatingBackend::new(&token(b'b'));
    let settings = BackendAccountSession::new(backend.clone(), session_file(directory.path()));
    let input_method = BackendAccountSession::new(backend, session_file(directory.path()));
    assert!(settings.status().unwrap().is_some());

    input_method.forget().unwrap();
    assert!(settings.status().unwrap().is_none());
    assert!(matches!(
        settings.access_token(None),
        Err(AccountError::Unauthorized)
    ));
}

#[test]
fn session_file_layouts_round_trip_and_read_each_other() {
    let directory = tempfile::tempdir().unwrap();
    let session = SavedAccountSession {
        tokens: tokens(b'a', b'b', 900),
        expires_at_unix_ms: 1_790_000_000_123,
        session_id: Some(uuid::Uuid::nil()),
    };
    let apple = session_file(directory.path());
    apple.save(&session).unwrap();
    let text = std::fs::read_to_string(directory.path().join(ACCOUNT_SESSION_FILE)).unwrap();
    let value: serde_json::Value = serde_json::from_str(&text).unwrap();
    assert!(value.get("expiresAt").is_some());
    assert!(value.get("expires_at_unix_ms").is_none());
    assert_eq!(
        value.get("sessionID").and_then(|id| id.as_str()),
        Some("00000000-0000-0000-0000-000000000000")
    );

    let native = FileAccountSessionStorage::new(directory.path(), AccountSessionFileLayout::Native);
    let read_from_apple = native.load().unwrap().unwrap();
    assert_eq!(
        read_from_apple.expires_at_unix_ms,
        session.expires_at_unix_ms
    );
    assert_eq!(read_from_apple.session_id, session.session_id);
    native.save(&session).unwrap();
    let read_from_native = apple.load().unwrap().unwrap();
    assert_eq!(
        read_from_native.expires_at_unix_ms,
        session.expires_at_unix_ms
    );
    assert_eq!(read_from_native.session_id, session.session_id);
}

#[test]
fn legacy_apple_session_gets_one_id_shared_by_both_processes() {
    let directory = tempfile::tempdir().unwrap();
    let storage = session_file(directory.path());
    storage
        .save(&SavedAccountSession {
            tokens: tokens(b'a', b'b', 900),
            expires_at_unix_ms: valid_future_expiry(),
            session_id: None,
        })
        .unwrap();
    let first = BackendAccountSession::new(FakeApi::new(), storage.clone());
    let second = BackendAccountSession::new(FakeApi::new(), storage.clone());

    let _ = first.credentials(None, None).unwrap();
    let id = storage.load().unwrap().unwrap().session_id;
    assert!(id.is_some());
    let _ = second.credentials(None, None).unwrap();
    assert_eq!(storage.load().unwrap().unwrap().session_id, id);
}

#[cfg(unix)]
#[test]
fn session_file_is_owner_only_and_a_widened_one_is_refused() {
    use std::os::unix::fs::PermissionsExt;
    let root = tempfile::tempdir().unwrap();
    let directory = root.path().join("state");
    let storage = session_file(&directory);
    storage.save(&expired_session()).unwrap();
    let file = directory.join(ACCOUNT_SESSION_FILE);
    let mode = |path: &Path| std::fs::metadata(path).unwrap().permissions().mode() & 0o777;
    assert_eq!(mode(&directory), 0o700);
    assert_eq!(mode(&file), 0o600);

    std::fs::set_permissions(&file, std::fs::Permissions::from_mode(0o644)).unwrap();
    assert!(matches!(storage.load(), Err(AccountError::Storage)));
}

#[test]
fn oversized_session_file_is_refused() {
    let directory = tempfile::tempdir().unwrap();
    let storage = session_file(directory.path());
    storage.save(&expired_session()).unwrap();
    std::fs::write(
        directory.path().join(ACCOUNT_SESSION_FILE),
        vec![b' '; 64 * 1024 + 1],
    )
    .unwrap();
    assert!(matches!(storage.load(), Err(AccountError::Storage)));
}

#[test]
fn moderation_refusals_are_told_apart_by_the_error_code() {
    for (status, code, expected) in [
        (
            "422 Unprocessable Entity",
            "blocked_content",
            AccountError::BlockedContent,
        ),
        (
            "400 Bad Request",
            "blocked_content",
            AccountError::BlockedContent,
        ),
        (
            "503 Service Unavailable",
            "screening_unavailable",
            AccountError::ScreeningUnavailable,
        ),
        ("403 Forbidden", "account_banned", AccountError::Banned),
        ("403 Forbidden", "forbidden", AccountError::Forbidden),
        (
            "503 Service Unavailable",
            "auth_unavailable",
            AccountError::Unavailable,
        ),
    ] {
        let body = format!(r#"{{"error":{{"code":"{code}","message":"{code}"}}}}"#);
        let response = format!(
            "HTTP/1.1 {status}\r\nContent-Type: application/json\r\nRetry-After: 30\r\nContent-Length: {}\r\nConnection: close\r\n\r\n{body}",
            body.len()
        );
        let client = BackendAccountClient::loopback(&serve_once(response.into_bytes())).unwrap();
        let result = client.json::<serde_json::Value, ()>(
            Method::POST,
            "/v1/community/resources",
            Some(&token(b'a')),
            None,
        );
        assert_eq!(result, Err(expected.clone()), "{status} {code}");
    }
    // A body that is not the server's error document falls back to the status.
    let response =
        b"HTTP/1.1 422 Unprocessable Entity\r\nContent-Length: 2\r\nConnection: close\r\n\r\nno"
            .to_vec();
    let client = BackendAccountClient::loopback(&serve_once(response)).unwrap();
    assert_eq!(
        client.json::<serde_json::Value, ()>(Method::GET, "/v1/community/skins", None, None),
        Err(AccountError::Unavailable)
    );
    assert_eq!(
        AccountError::BlockedContent.code(),
        "account_blocked_content"
    );
    assert_eq!(
        AccountError::ScreeningUnavailable.code(),
        "account_screening_unavailable"
    );
    assert_eq!(AccountError::Banned.code(), "account_banned");
}

#[test]
fn google_loopback_plan_checks_the_target_and_the_url_before_a_host_opens_it() {
    let target = google_loopback_target(53682);
    assert_eq!(target, "http://127.0.0.1:53682/callback");
    let url = google_authorization_url(&target, GOOGLE_FIXTURE_STATE);
    assert_eq!(
        google_loopback_plan(&url, &target, 600),
        Ok(GoogleLoopbackPlan {
            state: GOOGLE_FIXTURE_STATE.into(),
            wait: GOOGLE_SIGN_IN_TIMEOUT,
        })
    );
    // 等待时长扣掉提交授权码的余量，不超过 challenge 的寿命。
    assert_eq!(
        google_loopback_plan(&url, &target, 90).map(|plan| plan.wait),
        Ok(Duration::from_secs(60))
    );
    assert_eq!(
        google_loopback_plan(&url, &target, 30),
        Err(AccountError::Unavailable)
    );
    // 链接指向别的监听，或回跳地址不是回环形状，都不打开。
    assert_eq!(
        google_loopback_plan(&url, &google_loopback_target(53683), 600),
        Err(AccountError::Unavailable)
    );
    let foreign = "http://192.168.1.2:53682/callback";
    assert_eq!(
        google_loopback_plan(
            &google_authorization_url(foreign, GOOGLE_FIXTURE_STATE),
            foreign,
            600
        ),
        Err(AccountError::Unavailable)
    );
}

#[test]
fn google_loopback_reply_answers_the_browser_with_the_same_page_as_the_desktop_listener() {
    let state = GOOGLE_FIXTURE_STATE;
    let code = google_loopback_reply(
        Some(&format!(
            "GET /callback?state={state}&code=4%2F0Afixture HTTP/1.1\r\nHost: 127.0.0.1\r\n\r\n"
        )),
        state,
        None,
    );
    assert_eq!(code.outcome, GoogleCallback::Code("4/0Afixture".into()));
    assert!(code.response.starts_with("HTTP/1.1 200 OK\r\n"));
    assert!(code.response.contains("已收到 Google 授权"));
    let (head, body) = code.response.split_once("\r\n\r\n").unwrap();
    assert!(head.contains(&format!("Content-Length: {}\r\n", body.len())));
    assert!(head.contains("Content-Security-Policy: default-src 'none'"));

    let denied = google_loopback_reply(
        Some(&format!(
            "GET /callback?state={state}&error=access_denied HTTP/1.1\r\n\r\n"
        )),
        state,
        None,
    );
    assert_eq!(
        denied.outcome,
        GoogleCallback::Failed(AccountError::Cancelled)
    );
    assert!(denied.response.contains("已取消 Google 登录"));

    // 别的路径、别的 state、没读完整的请求头，都不是回跳：回 404，继续等。
    for head in [
        Some("GET /favicon.ico HTTP/1.1\r\n\r\n".to_owned()),
        Some("GET /callback?state=other&code=x HTTP/1.1\r\n\r\n".to_owned()),
        None,
    ] {
        let reply = google_loopback_reply(head.as_deref(), state, None);
        assert_eq!(reply.outcome, GoogleCallback::Ignored);
        assert!(reply.response.starts_with("HTTP/1.1 404 Not Found\r\n"));
    }
    // 桌面不传返回链接，页面上没有回到应用的按钮。
    assert!(!code.response.contains("class=\"return\""));
}

// 手机上浏览器占满屏幕：宿主给了能拉回应用的链接时，回跳页多一个「回到水杉输入法」按钮；链接不合格时不画按钮，回跳照常完成。
#[test]
fn google_loopback_reply_offers_a_way_back_to_the_app_when_the_host_has_one() {
    let state = GOOGLE_FIXTURE_STATE;
    let head = format!("GET /callback?state={state}&code=4%2F0Afixture HTTP/1.1\r\n\r\n");
    let reply = google_loopback_reply(Some(&head), state, Some("msime://auth/google"));
    assert_eq!(reply.outcome, GoogleCallback::Code("4/0Afixture".into()));
    assert!(reply
        .response
        .contains("<a class=\"return\" href=\"msime://auth/google\">回到水杉输入法</a>"));
    let (head_part, body) = reply.response.split_once("\r\n\r\n").unwrap();
    assert!(head_part.contains(&format!("Content-Length: {}\r\n", body.len())));

    let denied = format!("GET /callback?state={state}&error=access_denied HTTP/1.1\r\n\r\n");
    let reply = google_loopback_reply(Some(&denied), state, Some("msime://auth/google"));
    assert!(reply.response.contains("回到水杉输入法"));

    // 一个不是回跳的请求回 404，不给按钮。
    let stray = google_loopback_reply(
        Some("GET /favicon.ico HTTP/1.1\r\n\r\n"),
        state,
        Some("msime://auth/google"),
    );
    assert!(!stray.response.contains("class=\"return\""));

    for link in [
        "https://example.com/",
        "http://127.0.0.1/",
        "javascript:alert(1)",
        "data://text/html",
        "msime://auth/\"><script>",
        "msime://auth google",
        "Msime://auth",
        "://auth",
        "msime:auth",
    ] {
        let reply = google_loopback_reply(Some(&head), state, Some(link));
        assert!(!reply.response.contains("class=\"return\""), "{link}");
        assert_eq!(reply.outcome, GoogleCallback::Code("4/0Afixture".into()));
    }
    let long = format!("msime://{}", "a".repeat(130));
    assert!(!google_loopback_reply(Some(&head), state, Some(&long))
        .response
        .contains("class=\"return\""));
}

#[test]
fn desktop_settings_sync_uploads_input_keys_and_applies_only_for_the_reading_user() {
    let storage = MemoryStorage::default();
    installed(&storage, valid_future_expiry());
    let api = FakeApi::new();
    let uploads = Arc::clone(&api.put_preferences_started);
    let session = BackendAccountSession::new(api, storage);
    let root = tempfile::tempdir().unwrap();
    let store = crate::preferences::PreferencesStore::new(root.path());
    let edition = Some(crate::edition::Edition::full());

    // 本机的 input.* 键合并进云端文档，别的平台的键原样保留。
    let uploaded = settings_sync::upload_desktop_settings(&session, &store, edition).unwrap();
    assert!(uploads.load(Ordering::SeqCst));
    assert_eq!(uploaded.revision, 43);
    assert!(uploaded.settings.contains_key("input.schema"));
    // 字段表没有收录的键（比如服务端还没加的 `input.quote_style`、`input.bracket_style`）上传前被过滤掉，不报错。
    assert!(!uploaded.settings.contains_key("input.quote_style"));
    assert!(!uploaded.settings.contains_key("input.bracket_style"));
    assert_eq!(
        uploaded.settings.get("platform.ios.nine_key"),
        Some(&AccountPreferenceValue::Boolean(true))
    );

    // 页面下载时是另一个账号：取消，不读本机偏好。
    let cloud = session.preferences().unwrap();
    assert_eq!(
        settings_sync::prepare_desktop_settings_apply(
            &session,
            &store,
            edition,
            "another-user",
            cloud.clone(),
        )
        .unwrap_err(),
        AccountError::Cancelled
    );
    let (revision, applied) = settings_sync::prepare_desktop_settings_apply(
        &session,
        &store,
        edition,
        "fixture-user",
        cloud,
    )
    .unwrap();
    assert_eq!(revision, store.load().unwrap().revision);
    assert!(applied.validate().is_ok());
}

/// 本机的偏好文档出自更新的版本（降级、从每日构建退回正式版）：文本编辑排列里有本版本不认识的动作、重复的动作，启用了本版本没有的触屏方案。设置同步照常上传和应用，写回时更新的版本的方案仍在，不认识的动作丢掉。
#[test]
fn desktop_settings_sync_works_on_a_document_from_a_newer_version() {
    let storage = MemoryStorage::default();
    installed(&storage, valid_future_expiry());
    let session = BackendAccountSession::new(FakeApi::new(), storage);
    let root = tempfile::tempdir().unwrap();
    let store = crate::preferences::PreferencesStore::new(root.path());
    let edition = Some(crate::edition::Edition::full());
    let mut preferences = serde_json::to_value(crate::preferences::Preferences::default()).unwrap();
    preferences["touch_text_edit_button_order"] =
        serde_json::json!(["select_word", "delete", "delete", "copy"]);
    preferences["touch_keyboard_schemes"] =
        serde_json::json!({"enabled": ["quanpin", "future_scheme"], "selected": "quanpin"});
    std::fs::write(
        root.path().join("preferences.json"),
        serde_json::to_vec(
            &serde_json::json!({"format_version": 1, "revision": 4, "preferences": preferences}),
        )
        .unwrap(),
    )
    .unwrap();

    settings_sync::upload_desktop_settings(&session, &store, edition).unwrap();
    let cloud = session.preferences().unwrap();
    let (revision, applied) = settings_sync::prepare_desktop_settings_apply(
        &session,
        &store,
        edition,
        "fixture-user",
        cloud,
    )
    .unwrap();
    assert_eq!(revision, 4);
    applied.validate().unwrap();
    let mut changed = applied;
    changed.candidate_page_size = 7;
    store.save(revision, changed).unwrap();
    let written: serde_json::Value =
        serde_json::from_slice(&std::fs::read(root.path().join("preferences.json")).unwrap())
            .unwrap();
    assert_eq!(
        written["preferences"]["touch_keyboard_schemes"]["enabled"],
        serde_json::json!(["quanpin", "future_scheme"])
    );
    assert_eq!(
        written["preferences"]["touch_text_edit_button_order"],
        serde_json::json!([
            "delete",
            "copy",
            "paste",
            "select_all",
            "cut",
            "space",
            "number_pad",
            "select_line"
        ])
    );
}

#[test]
fn client_agents_follow_the_shape_the_backend_parses() {
    for agent in [
        "msime-ios/1.4.0",
        "msime-android/1.4.0-beta.2+7 (Pixel 8; Android 15; edition=full)",
        "msime-macos/1.0 ()",
        "msime-harmony/0.9_1 (Mate 60; HarmonyOS 5)",
    ] {
        assert!(valid_client_agent(agent), "{agent}");
        assert!(
            BackendAccountClient::with_user_agent(agent).is_ok(),
            "{agent}"
        );
    }
    for agent in [
        "",
        "MSIME/Android",
        "msime-web/1.0",
        "msime-ios/",
        "msime-ios",
        "msime-IOS/1.0",
        "msime-ios/1.0 beta",
        "msime-ios/1.0  (iPhone)",
        "msime-ios/1.0 (iPhone",
        "msime-ios/1.0 (a)(b)",
        "msime-ios/1.0 (a) tail",
        "msime-ios/1.0 (iPhone\u{7})",
        "msime-ios/1.0 (iPhone 15 \u{4e2d})",
        "msime-ios/1.0/2",
    ] {
        assert!(!valid_client_agent(agent), "{agent:?}");
    }
    let version = "1".repeat(32);
    assert!(valid_client_agent(&format!("msime-linux/{version}")));
    assert!(!valid_client_agent(&format!("msime-linux/{version}1")));
    let detail = "x".repeat(256 - "msime-linux/1 ()".len());
    assert!(valid_client_agent(&format!("msime-linux/1 ({detail})")));
    assert!(!valid_client_agent(&format!("msime-linux/1 ({detail}x)")));
    assert_eq!(
        BackendAccountClient::with_user_agent("MSIME/Android").err(),
        Some(AccountError::Invalid)
    );
}

#[test]
fn the_host_agent_is_sent_and_the_default_stays_the_old_one() {
    fn agent_of(client: impl FnOnce(&str) -> BackendAccountClient) -> String {
        let listener = TcpListener::bind("127.0.0.1:0").unwrap();
        let origin = format!("http://{}", listener.local_addr().unwrap());
        let server = thread::spawn(move || {
            let (mut stream, _) = listener.accept().unwrap();
            let mut request = Vec::new();
            let mut buffer = [0_u8; 4096];
            while !request.windows(4).any(|bytes| bytes == b"\r\n\r\n") {
                let read = stream.read(&mut buffer).unwrap();
                assert_ne!(read, 0);
                request.extend_from_slice(&buffer[..read]);
            }
            std::io::Write::write_all(
                &mut stream,
                b"HTTP/1.1 503 Service Unavailable\r\nContent-Length: 0\r\n\r\n",
            )
            .unwrap();
            String::from_utf8(request).unwrap()
        });
        let _ = client(&origin).providers();
        let request = server.join().unwrap();
        request
            .lines()
            .find_map(|line| {
                let (name, value) = line.split_once(':')?;
                name.eq_ignore_ascii_case("user-agent")
                    .then(|| value.trim().to_owned())
            })
            .unwrap()
    }
    assert_eq!(
        agent_of(|origin| BackendAccountClient::loopback(origin).unwrap()),
        "MSIME/Android"
    );
    assert_eq!(
        agent_of(|origin| {
            BackendAccountClient::loopback_with_agent(origin, "msime-ios/1.4.0 (iPhone; iOS 18)")
                .unwrap()
        }),
        "msime-ios/1.4.0 (iPhone; iOS 18)"
    );
}
