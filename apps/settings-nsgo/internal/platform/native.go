package platform

// Names on the mobile host channel (design section 2.6, "移动端 native host channel"): the Go app calls the iOS or Android app that embeds it. These are not Rust's host.call ops, which travel the other way.
const (
	// NativeMsimeCall carries one msime_client_call on Android: {method, params: string} -> envelope string. Java must always reply.
	NativeMsimeCall = "msime.call"
	// NativeSessionStore registers the account session store in the main process on demand: -> {session_store: u53}.
	NativeSessionStore = "native.session_store"
	// NativeOpenIMESettings opens the system's keyboard or input method settings.
	NativeOpenIMESettings = "native.open_ime_settings"
	// NativeShowIMEPicker shows Android's input method picker.
	NativeShowIMEPicker = "native.show_ime_picker"
	// NativeIMEStatus reports whether the keyboard is enabled and selected.
	NativeIMEStatus = "native.ime_status"
	// NativeAuthenticate asks for the system's device authentication (biometrics or the device credential): {title, reason} -> {authenticated: bool, unavailable?: bool}. unavailable is true when the device has no authentication it can offer; a dismissed or failed prompt is authenticated false.
	NativeAuthenticate = "native.authenticate"
	// NativeSetAppIcon reads or switches the iOS app icon. Without data (null) it only reads; with {name} it calls setAlternateIconName, name "" meaning the primary icon. Both answer {supported: bool, name: string} with the alternate icon the system holds afterwards ("" for the primary one), and a failed switch adds error, its localized description.
	NativeSetAppIcon = "native.set_app_icon"
	// NativeOpenLegacy opens the host's own settings page for a route: {route}.
	NativeOpenLegacy = "native.open_legacy"
	// NativeClose closes the NSGo settings.
	NativeClose = "native.close"
	// NativeBackupExport is the export half of Android's local backup (LocalBackup, ExportDirectory), through the storage access framework, by {operation}: "directory" -> {saved: bool, name: string, available: bool}, the remembered export folder; "choose_directory" opens the folder picker and remembers the choice -> {chosen: bool, name: string}, chosen false when the user backed out, or {picker_unavailable: true}; "clear_directory" forgets the folder and releases its grant -> {}; "export" writes the backup into the remembered folder, or into a document the user creates under LocalBackup.defaultName when there is none -> {cancelled: true} when the user backed out of that, else {to_directory: bool, message?: string}, message being LocalBackup's result sentence and absent when the export failed. A failure to remember or forget the folder rejects the call.
	NativeBackupExport = "native.backup_export"
	// NativeBackupImport is the restore half of Android's local backup, by {operation}: "prepare" opens the document picker for a zip (application/zip, application/x-zip-compressed, application/octet-stream) and runs LocalBackup.prepare -> {cancelled: true}, {prepared: false} when the file could not be read, or {prepared: true, token: string, compatibility: "ok"|"not_a_backup"|"newer_format"|"damaged", app, app_version, created_at: string, phrases, words, learning: number}; "restore" {token} runs LocalBackup.restore on the prepared copy -> {message?: string}, absent when the restore failed; "discard" {token} deletes the prepared copy -> {}. A token is good for one restore or discard.
	NativeBackupImport = "native.backup_import"
	// NativePickContacts reads Android's phone contacts for the mention list, asking for READ_CONTACTS first when it is not granted -> {granted: false} when the user refused, else {granted: true, contacts: [{name, phone}]}: the rows of ContactsContract.CommonDataKinds.Phone in the order of their display names (COLLATE LOCALIZED), names and numbers as the system holds them. The page trims, skips blank names, keeps the first number of a name and stops at 1000 names. A query that fails rejects the call.
	NativePickContacts = "native.pick_contacts"
	// NativeCommonPhrasesSeed runs Android's CommonPhrasesStore.load in the main process before the phrases page reads the list: on the first read of an empty list, with cloud sync off, it adds the starter phrases once and records them in CommonPhrases.seeded, so the device keeps them out of sync until the user adopts one -> {}.
	NativeCommonPhrasesSeed = "native.common_phrases_seed"
	// NativeCommonPhrasesChanged tells the host that the phrases page changed the common phrases: {adopt: [string]}. The host marks the phrases section dirty for cloud sync (Android SyncSignals.markDirty(PHRASES), iOS CloudSyncState.markDirty(.phrases)), and Android adopts the listed texts out of its starter record (CommonPhrasesStore.adoptStarters), as CommonPhrasesStore does after its own writes -> {}.
	NativeCommonPhrasesChanged = "native.common_phrases_changed"
	// NativeSignedOut tells the host that Rust has ended this device's account session (a device page removed this device): the host clears what it keeps of the sign-in itself, as Android's SignIn.signOut does (cloud sync state, the account binding, pending snapshots, credential state) -> {}.
	NativeSignedOut = "native.signed_out"
	// NativeMigrateKeyLayout runs Android's KeyLayoutStyleMigration.migrate in the main process: it moves the device's five old layout settings (long space layout, number row, both nine-key sidebar tables, nine-key swipe) into the shared preferences through msime_client_migrate_android_key_layout under its own lock and then deletes them -> {migrated: bool}. The key layout page asks for it before it reads the preferences, as the Java page does.
	NativeMigrateKeyLayout = "native.migrate_key_layout"
	// NativePreferencesSaved is a post (core.Scope.PostHost, nothing to answer) the shell sends after each save of the user's edits to the shared preferences: {revision: string}, the document's revision afterwards in decimal. The host marks the settings section changed for its cloud sync, as its own settings pages do after a write (iOS CloudSyncState.markDirty(.settings)); a host without a handler drops it.
	NativePreferencesSaved = "native.preferences_saved"
	// EventRoute is the host event that pushes a new route: data is the route string.
	EventRoute = "route"
)
