//! 只限制宿主文档约定为对象的结构位置；仍从原文反序列化，不能吞掉结构字段重复键。

use super::{HostJson, StandaloneError};
use serde_json::{Map, Value};

fn object_field(
    value: &Map<String, Value>,
    field: &str,
    nullable: bool,
) -> Result<(), StandaloneError> {
    if let Some(value) = value.get(field) {
        if !value.is_object() && !(nullable && value.is_null()) {
            return Err(StandaloneError::Invalid(format!(
                "{field} must be an object"
            )));
        }
    }
    Ok(())
}

pub(super) fn read(bytes: &[u8]) -> Result<HostJson, StandaloneError> {
    let value: Value = serde_json::from_slice(bytes)
        .map_err(|error| StandaloneError::Invalid(error.to_string()))?;
    let object = value
        .as_object()
        .ok_or_else(|| StandaloneError::Invalid("host_json must be an object".into()))?;
    for field in ["paths", "host", "resolved"] {
        object_field(object, field, false)?;
    }
    for field in ["spool", "typing_effect"] {
        object_field(object, field, true)?;
    }
    if let Some(resolved) = object.get("resolved").and_then(Value::as_object) {
        for field in ["language_dictionaries", "collocation_models"] {
            object_field(resolved, field, false)?;
        }
    }
    drop(value);
    serde_json::from_slice(bytes).map_err(|error| StandaloneError::Invalid(error.to_string()))
}
