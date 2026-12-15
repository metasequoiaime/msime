//! 偏好文档的局部事务；复用完整保存的校验、迁移和原子写入。

use super::{
    deserialize_keeping_unknown, document_for_disk, newer_list_values, Preferences,
    PreferencesError, PreferencesSnapshot, PreferencesStore, QuanpinPreferences,
    UnknownPreferenceField,
};
use serde_json::{json, Value};

impl PreferencesStore {
    /// 在偏好锁内合并局部字段。`null` 删除键，数组整体替换；未知键只能沿用盘上已有的值。
    pub fn apply_patch(
        &self,
        expected_revision: u64,
        patch: &serde_json::Value,
    ) -> Result<PreferencesSnapshot, PreferencesError> {
        self.apply_patch_locked(expected_revision, patch, false)
    }

    /// 写一个全拼纠错开关，同时保留其它开关在当前修订下的有效值。
    pub fn apply_quanpin_autocorrect_patch(
        &self,
        expected_revision: u64,
        patch: &Value,
    ) -> Result<PreferencesSnapshot, PreferencesError> {
        self.apply_patch_locked(expected_revision, patch, true)
    }

    fn apply_patch_locked(
        &self,
        expected_revision: u64,
        patch: &Value,
        preserve_quanpin_autocorrect: bool,
    ) -> Result<PreferencesSnapshot, PreferencesError> {
        if !patch.is_object() {
            return Err(PreferencesError::InvalidPatch);
        }
        let _lock = self.lock()?;
        let (current, unknown) = self.read_locked_keeping_unknown()?;
        if current.revision != expected_revision {
            return Err(PreferencesError::Conflict);
        }
        let expanded;
        let patch = if preserve_quanpin_autocorrect {
            expanded = quanpin_autocorrect_patch(&current.preferences.quanpin, patch)?;
            &expanded
        } else {
            patch
        };
        let (next, retained_unknown, removed_unknown) = prepare_patch(&current, &unknown, patch)?;
        self.save_locked(
            current,
            &retained_unknown,
            expected_revision,
            next,
            false,
            removed_unknown,
        )
    }
}

/// 明确修改旧开关时，保留漏打和多打各自原先的有效值。这一步只在通过修订号检查后执行。
fn quanpin_autocorrect_patch(
    current: &QuanpinPreferences,
    patch: &Value,
) -> Result<Value, PreferencesError> {
    let fields = patch
        .as_object()
        .filter(|object| object.len() == 1)
        .and_then(|object| object.get("quanpin"))
        .and_then(Value::as_object)
        .filter(|object| object.len() == 1)
        .ok_or(PreferencesError::InvalidPatch)?;
    let (key, value) = fields.iter().next().ok_or(PreferencesError::InvalidPatch)?;
    if !value.is_boolean() {
        return Err(PreferencesError::InvalidPatch);
    }
    let mut fields = fields.clone();
    match key.as_str() {
        "autocorrect_neighbor" | "autocorrect_transposition" => {
            if current.autocorrect_missing.is_none() {
                fields.insert(
                    "autocorrect_missing".into(),
                    json!(current.autocorrect_missing_enabled()),
                );
            }
            if current.autocorrect_extra.is_none() {
                fields.insert(
                    "autocorrect_extra".into(),
                    json!(current.autocorrect_extra_enabled()),
                );
            }
        }
        "autocorrect_missing" | "autocorrect_extra" => {}
        _ => return Err(PreferencesError::InvalidPatch),
    }
    Ok(json!({"quanpin": fields}))
}

/// 预检和锁内应用共用的规则；这里只构造结果，不接触磁盘。
pub(super) fn prepare_patch(
    current: &PreferencesSnapshot,
    unknown: &[UnknownPreferenceField],
    patch: &serde_json::Value,
) -> Result<(Preferences, Vec<UnknownPreferenceField>, bool), PreferencesError> {
    if !patch.is_object() {
        return Err(PreferencesError::InvalidPatch);
    }
    let mut document = document_for_disk(current, unknown)?;
    let preferences = document
        .get_mut("preferences")
        .ok_or(PreferencesError::InvalidPatch)?;
    let (_, original_unknown) = deserialize_keeping_unknown::<Preferences>(preferences, &[])?;
    merge_preferences_patch(preferences, patch);
    let (next, patched_unknown) = deserialize_keeping_unknown::<Preferences>(preferences, &[])?;
    if patched_unknown != original_unknown {
        return Err(PreferencesError::InvalidPatch);
    }
    if newer_list_values(preferences)
        .iter()
        .any(|field| patch_replaces_path(patch, &field.path))
    {
        return Err(PreferencesError::InvalidPatch);
    }
    next.validate()?;
    let retained_unknown: Vec<UnknownPreferenceField> = unknown
        .iter()
        .filter(|field| !field.elements || !patch_replaces_path(patch, &field.path))
        .cloned()
        .collect();
    let removed_unknown = retained_unknown.len() != unknown.len();
    Ok((next, retained_unknown, removed_unknown))
}

/// JSON Merge Patch 的对象递归合并规则。`null` 删除成员，其他值替换成员。
fn merge_preferences_patch(target: &mut serde_json::Value, patch: &serde_json::Value) {
    let serde_json::Value::Object(changes) = patch else {
        *target = patch.clone();
        return;
    };
    if !target.is_object() {
        *target = serde_json::json!({});
    }
    let fields = target.as_object_mut().expect("target is an object");
    for (key, value) in changes {
        if value.is_null() {
            fields.remove(key);
        } else {
            merge_preferences_patch(
                fields.entry(key.clone()).or_insert(serde_json::Value::Null),
                value,
            );
        }
    }
}

/// 数组补丁替换整个列表，不能把旧版本不认识的列表元素再接回去。
fn patch_replaces_path(patch: &serde_json::Value, path: &[String]) -> bool {
    let mut node = patch;
    for segment in path {
        let serde_json::Value::Object(fields) = node else {
            return true;
        };
        let Some(next) = fields.get(segment) else {
            return false;
        };
        node = next;
    }
    !node.is_object()
}
