//! owner 模式只交出停用类别，文件格式与原子写盘属于管理端。

use super::*;

pub(crate) fn adopt_owner_health(root: &Path, exists: bool) {
    if !running() {
        return;
    }
    let mut registry = lock(&REGISTRY);
    if registry.adopted.insert(root.to_owned()) && exists {
        registry.dirty.insert(root.to_owned());
    }
}

struct Publication {
    root: PathBuf,
    saved: bool,
}

impl Drop for Publication {
    fn drop(&mut self) {
        let mut registry = lock(&REGISTRY);
        registry.publishing.remove(&self.root);
        if !self.saved {
            registry.dirty.insert(self.root.clone());
        }
    }
}

pub(crate) fn flush_owner_health(root: &Path, write: impl FnOnce(&[u8]) -> bool) -> bool {
    let active = running();
    let publication_root = root.to_owned();
    let records = {
        let mut registry = lock(&REGISTRY);
        if registry.publishing.contains(root) {
            return false;
        }
        if (!active && !registry.adopted.contains(root)) || !registry.dirty.contains(root) {
            return true;
        }
        let mut records: Vec<_> = registry
            .entries
            .values()
            .filter(|health| health.root == root)
            .filter_map(|health| {
                let (trip, _) = lock(&health.state).disabled?;
                Some(json!({"id":health.id,"hash":health.hash,"disabled":trip.as_str()}))
            })
            .collect();
        records.sort_by(|a, b| {
            (a["id"].as_str(), a["hash"].as_str()).cmp(&(b["id"].as_str(), b["hash"].as_str()))
        });
        registry.publishing.insert(root.to_owned());
        registry.dirty.remove(root);
        records
    };
    let mut publication = Publication {
        root: publication_root,
        saved: false,
    };
    let Ok(bytes) = serde_json::to_vec(&records) else {
        return false;
    };
    publication.saved = write(&bytes);
    publication.saved
}

#[cfg(all(test, feature = "scripts-test-support"))]
mod tests {
    use super::*;
    use std::sync::atomic::AtomicU64;

    static NEXT: AtomicU64 = AtomicU64::new(0);

    fn domain() -> PathBuf {
        TEST_SWITCH.with(|switch| switch.set(Some(true)));
        PathBuf::from(format!(
            "/synthetic-health-{}",
            NEXT.fetch_add(1, Ordering::Relaxed)
        ))
    }

    #[test]
    fn owner_health_adopts_only_an_active_process_once_and_never_publishes_counts() {
        let root = domain();
        TEST_SWITCH.with(|switch| switch.set(Some(false)));
        adopt_owner_health(&root, true);
        assert!(flush_owner_health(&root, |_| panic!(
            "disabled process published"
        )));
        TEST_SWITCH.with(|switch| switch.set(Some(true)));
        adopt_owner_health(&root, true);
        TEST_SWITCH.with(|switch| switch.set(Some(false)));
        assert!(flush_owner_health(&root, |bytes| {
            assert_eq!(bytes, b"[]");
            true
        }));
        TEST_SWITCH.with(|switch| switch.set(Some(true)));
        adopt_owner_health(&root, true);
        let healthy = health(&root, "healthy", "hash");
        healthy.record(None, false);
        assert!(flush_owner_health(&root, |_| panic!(
            "unchanged or successful delivery published"
        )));
        let absent = domain();
        adopt_owner_health(&absent, false);
        assert!(flush_owner_health(&absent, |_| panic!(
            "missing file was created"
        )));
        TEST_SWITCH.with(|switch| switch.set(None));
    }

    #[test]
    fn owner_health_retries_and_preserves_changes_during_an_in_flight_write() {
        let root = domain();
        for (id, hash, trip) in [
            ("z", "1", Trip::Slow),
            ("a", "2", Trip::Init),
            ("a", "1", Trip::Invalid),
            ("b", "1", Trip::Failed),
        ] {
            health(&root, id, hash).disable(trip, "synthetic-detail");
        }
        health(&domain(), "other-domain", "hash").disable(Trip::Init, "synthetic-detail");
        let mut first = Vec::new();
        assert!(!flush_owner_health(&root, |bytes| {
            first = bytes.to_vec();
            false
        }));
        assert_eq!(
            serde_json::from_slice::<serde_json::Value>(&first).unwrap(),
            json!([
                {"id":"a","hash":"1","disabled":"invalid"},
                {"id":"a","hash":"2","disabled":"init"},
                {"id":"b","hash":"1","disabled":"failed"},
                {"id":"z","hash":"1","disabled":"slow"}
            ])
        );
        assert!(flush_owner_health(&root, |bytes| {
            assert_eq!(bytes, first);
            assert!(!flush_owner_health(&root, |_| panic!(
                "parallel publication overtook the first"
            )));
            health(&root, "new", "hash").disable(Trip::Init, "synthetic-detail");
            true
        }));
        assert!(flush_owner_health(&root, |bytes| {
            let records: Vec<serde_json::Value> = serde_json::from_slice(bytes).unwrap();
            assert_eq!(records.len(), 5);
            assert_eq!(records[3]["id"], "new");
            true
        }));
        assert!(flush_owner_health(&root, |_| panic!(
            "unchanged health published"
        )));
        TEST_SWITCH.with(|switch| switch.set(None));
    }

    #[test]
    fn owner_health_unwind_and_revision_recovery_keep_the_pending_publication() {
        let root = domain();
        observe_revision(&root, 0, 1);
        health(&root, "synthetic", "hash").disable(Trip::Init, "synthetic-detail");
        assert!(
            std::panic::catch_unwind(|| flush_owner_health(&root, |_| panic!("synthetic write")))
                .is_err()
        );
        assert!(flush_owner_health(&root, |bytes| {
            assert_ne!(bytes, b"[]");
            true
        }));
        observe_revision(&root, 0, 2);
        assert!(flush_owner_health(&root, |bytes| {
            assert_eq!(bytes, b"[]");
            true
        }));
        assert!(flush_owner_health(&root, |_| panic!(
            "same revision published twice"
        )));
        TEST_SWITCH.with(|switch| switch.set(None));
    }
}
