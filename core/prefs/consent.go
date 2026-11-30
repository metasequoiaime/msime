package prefs

import (
	"bytes"
)

// The store's entry points for the continuing usage reporting consent: LoadedUsageReportingConsent (crates/client-core/src/preferences.rs:4385-4390) and PreferencesStore::usage_reporting_consent, usage_reporting_consent_reusing and with_usage_reporting_consent (:4613-4676). The consent value and its lenient reading are preferences_consent.go (reporting_consent.rs:8-49); a new consent is storeNewUsageReportingConsent (UsageReportingConsent::new, reporting_consent.rs:15-29), which saveLocked calls whenever reporting is turned on.
//
// Persisted state: inventory entry preferences, <state_root>/preferences.json read under, and when the history starts written through saveLocked under, the exclusive lock of <state_root>/preferences.lock.

// LoadedUsageReportingConsent is LoadedUsageReportingConsent (preferences.rs:4385-4390), what UsageReportingConsentReusing read: the consent, and the document bytes and network section it was read from. Bytes are kept only when the document had settled the consent (off, or on with an epoch), so the next call with the same bytes reuses it.
type LoadedUsageReportingConsent struct {
	bytes   []byte
	present bool
	network NetworkPreferences
	Consent *UsageReportingConsent
}

// UsageReportingConsent is PreferencesStore::usage_reporting_consent (preferences.rs:4613-4620): the continuing consent read under the preferences lock. The first use starts the history at the current time (the document is saved with a new consent); it cannot vouch for earlier diagnostics. Off is nil; a read or write failure stays an error. Load neither starts nor advances the history.
func (s *PreferencesStore) UsageReportingConsent() (*UsageReportingConsent, error) {
	loaded, err := s.UsageReportingConsentReusing(nil)
	if err != nil {
		return nil, err
	}
	return loaded.Consent, nil
}

// UsageReportingConsentReusing is PreferencesStore::usage_reporting_consent_reusing (preferences.rs:4622-4664): UsageReportingConsent, except that while the document's bytes equal those previous was read from, previous itself is returned without decoding or validating again, for the observer that polls the consent every few hundred milliseconds. The bytes are still compared under the preferences lock, so a withdrawal shows at the next read. Starting the history (on without an epoch) or a missing document takes the full path and keeps no bytes, so the next call decodes again. Pass the result to the next call.
func (s *PreferencesStore) UsageReportingConsentReusing(previous *LoadedUsageReportingConsent) (*LoadedUsageReportingConsent, error) {
	guard, err := s.lock()
	if err != nil {
		return nil, err
	}
	defer guard.Release()
	data, present, err := s.readDocumentBytes()
	if err != nil {
		return nil, err
	}
	if previous != nil && present && previous.present && bytes.Equal(previous.bytes, data) {
		s.installNetworkPreferences(previous.network)
		return previous, nil
	}
	current, unknown, err := s.decodeDocument(data, present)
	if err != nil {
		return nil, err
	}
	network := current.Preferences.Network
	if !current.Preferences.UsageReporting {
		return &LoadedUsageReportingConsent{bytes: data, present: present, network: network}, nil
	}
	if consent := current.Preferences.UsageReportingConsent; consent != nil {
		settled := *consent
		return &LoadedUsageReportingConsent{bytes: data, present: present, network: network, Consent: &settled}, nil
	}
	saved, err := s.saveLocked(current, unknown, current.Revision, current.Preferences, true, false)
	if err != nil {
		return nil, err
	}
	return &LoadedUsageReportingConsent{network: network, Consent: saved.Preferences.UsageReportingConsent}, nil
}

// WithUsageReportingConsent is PreferencesStore::with_usage_reporting_consent (preferences.rs:4666-4676): operation runs under the preferences lock with the switch and the consent the document holds, so a local action is checked against the consent in one transaction. It never starts the history and never takes a read failure for off (the error is returned and operation does not run). operation may take the telemetry queue lock; it must not go to the network or run from a fault handler.
func (s *PreferencesStore) WithUsageReportingConsent(operation func(enabled bool, consent *UsageReportingConsent)) error {
	guard, err := s.lock()
	if err != nil {
		return err
	}
	defer guard.Release()
	snapshot, err := s.readLocked()
	if err != nil {
		return err
	}
	operation(snapshot.Preferences.UsageReporting, snapshot.Preferences.UsageReportingConsent)
	return nil
}
